// Blitz games made on CGE: an edition's game settings, a player saying they are ready, and the step that creates,
// starts and follows the games and records each result.
package store

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"ttacommunity/backend/internal/cge"
)

// BlitzGameSettings is how an edition's games are made on CGE: its speed ("" while players make them themselves),
// card set, rules, reserve in seconds (nil for the speed's own), and how many minutes a player's ready lasts.
type BlitzGameSettings struct {
	Speed, CardSet, Rules string
	ReserveSeconds        *int
	ReadyMinutes          int
}

// DefaultBlitzGames is an edition's game settings until admin sets them: players make their games themselves.
var DefaultBlitzGames = BlitzGameSettings{CardSet: "mix", Rules: "digital", ReadyMinutes: 5}

// ErrBadBlitzGameSettings means game settings the database refuses.
var ErrBadBlitzGameSettings = errors.New("games on CGE take a speed (superBlitz, liveBlitz, liveStandard or liveRelaxed) or none, " +
	"a card set (original, rebalanced, expansion or mix), rules (digital or boardgame), a reserve of 60 to 86,400 seconds or none, " +
	"and a ready window of 1 to 60 minutes")

// ErrNoBlitzCGEGames means a player said they were ready in an edition whose games are not made on CGE.
var ErrNoBlitzCGEGames = errors.New("this tournament's games are not made here: agree a time with your opponent")

// ErrBlitzGameStarted means a player said they were ready for a game already starting or being played.
var ErrBlitzGameStarted = errors.New("this game is already starting")

// SetBlitzGames sets how an edition's games are made on CGE, or returns ErrBadBlitzGameSettings or ErrNoBlitzEdition.
// A game already starting keeps the settings it started with.
func (a *AdminStore) SetBlitzGames(ctx context.Context, slug, edition string, g BlitzGameSettings) error {
	err := a.inBlitzEdition(ctx, slug, edition, func(tx pgx.Tx, id int64) error {
		_, err := tx.Exec(ctx, `
			UPDATE blitz_editions SET cge_speed = nullif($2, ''), cge_card_set = $3, cge_rules = $4, cge_reserve_seconds = $5, ready_minutes = $6
			WHERE tournament_id = $1`, id, g.Speed, g.CardSet, g.Rules, g.ReserveSeconds, g.ReadyMinutes)
		return err
	})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23514" {
		return ErrBadBlitzGameSettings
	}
	if err != nil && !errors.Is(err, ErrNoBlitzEdition) {
		return fmt.Errorf("setting %s %s's games: %w", slug, edition, err)
	}
	return err
}

// ReadyForBlitzGame says the player whose session hashes to tokenHash is ready, at now, for the next game of their
// match matchID in the shown edition. It reports whether the game is now starting (both players are ready), or
// returns ErrNoSession, ErrNotLinked, ErrMemberBanned, ErrNoBlitzEdition, ErrNoBlitzMatch, ErrNotYourMatch,
// ErrBlitzBye, ErrBlitzRoundClosed, ErrNoBlitzCGEGames, ErrBlitzGameNotNeeded or ErrBlitzGameStarted.
func (s *PlayerStore) ReadyForBlitzGame(ctx context.Context, tokenHash []byte, slug, edition string, matchID int64, now time.Time) (bool, error) {
	var got string
	if err := s.pool.QueryRow(ctx, "SELECT blitz_ready($1, $2, $3, $4, $5)", tokenHash, now, slug, edition, matchID).Scan(&got); err != nil {
		return false, fmt.Errorf("saying a player is ready: %w", err)
	}
	if got == "ready" {
		return false, nil
	}
	return got == "starting", answerError(got, "starting")
}

// The advisory lock that lets one api at a time talk to CGE about blitz games, how many games a run starts at most,
// and how long after its countdown a game CGE has not started is given up.
const (
	blitzGamesLockID int64 = 747202614
	blitzStartsARun        = 3
	blitzStartLimit        = 5 * time.Minute
)

// BlitzGamesRun is what a run of the games step did: games started, failed, followed and recorded, and how long CGE
// asked us to wait (0 when it did not).
type BlitzGamesRun struct {
	Started, Failed, Updated, Recorded int
	Wait                               time.Duration
}

// RunBlitzGames creates and starts on CGE the games whose countdown has ended, with rng to pick who goes first, then
// follows the games being played and records each one that finishes. Only one api at a time runs it; with no games
// client it does nothing.
func (a *AdminStore) RunBlitzGames(ctx context.Context, games cge.GamesClient, now time.Time, rng *rand.Rand) (BlitzGamesRun, error) {
	var run BlitzGamesRun
	if games == nil {
		return run, nil
	}
	now = now.UTC()
	err := a.InTx(ctx, func(lock *AdminStore) error {
		var locked bool
		if err := lock.pool.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock($1)`, blitzGamesLockID).Scan(&locked); err != nil || !locked {
			return err
		}
		if err := a.startBlitzGames(ctx, games, now, rng, &run); err != nil {
			return err
		}
		if run.Wait > 0 {
			return nil
		}
		return a.followBlitzGames(ctx, games, now, &run)
	})
	return run, err
}

// dueBlitzGame is a game whose countdown has ended: its match, number and attempt, its code and first player once
// created, when it was due, the edition's settings, the names it is made under, its players' usernames, and who
// went first in the match's game 1 ("" when not known), and whether the match still needs the game: nobody
// recorded it or decided the match meanwhile.
type dueBlitzGame struct {
	match           int64
	number, attempt int
	code, first     *string
	startsAt        time.Time
	settings        BlitzGameSettings
	series, edition string
	round, games    int
	loginA, loginB  *string
	firstOfGame1    string
	needed          bool
}

// startBlitzGames creates and starts the games that are due, a few a run.
func (a *AdminStore) startBlitzGames(ctx context.Context, games cge.GamesClient, now time.Time, rng *rand.Rand, run *BlitzGamesRun) error {
	rows, err := a.pool.Query(ctx, `
		SELECT g.match_id, g.number, g.attempt, g.code, g.first, g.starts_at,
		       coalesce(e.cge_speed, ''), e.cge_card_set, e.cge_rules, e.cge_reserve_seconds, s.name, t.label, r.number, bm.games, ma.tta_name, mb.tta_name,
		       coalesce((SELECT CASE st.starting_position WHEN 0 THEN 'a' WHEN 1 THEN 'b' END
		                 FROM blitz_match_games mg JOIN seats st ON st.game_id = mg.game_id AND st.seat = 1
		                 WHERE mg.match_id = g.match_id AND mg.number = 1), ''),
		       bm.ruling = '' AND bm.result IS NULL AND NOT EXISTS (SELECT 1 FROM blitz_match_games mg WHERE mg.match_id = g.match_id AND mg.number = g.number)
		FROM blitz_cge_games g JOIN blitz_matches bm USING (match_id) JOIN blitz_rounds r USING (round_id)
		JOIN blitz_editions e ON e.tournament_id = r.tournament_id JOIN tournaments t ON t.tournament_id = r.tournament_id
		JOIN series s ON s.series_id = t.series_id
		JOIN blitz_entries xa ON xa.entry_id = bm.entry_a LEFT JOIN members ma ON ma.member_id = xa.member_id
		JOIN blitz_entries xb ON xb.entry_id = bm.entry_b LEFT JOIN members mb ON mb.member_id = xb.member_id
		WHERE g.state IN ('counting', 'prepared') AND g.starts_at <= $1
		ORDER BY g.starts_at, g.match_id LIMIT $2`, now, blitzStartsARun)
	if err != nil {
		return fmt.Errorf("reading due blitz games: %w", err)
	}
	due, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (dueBlitzGame, error) {
		var d dueBlitzGame
		return d, r.Scan(&d.match, &d.number, &d.attempt, &d.code, &d.first, &d.startsAt, &d.settings.Speed, &d.settings.CardSet, &d.settings.Rules,
			&d.settings.ReserveSeconds, &d.series, &d.edition, &d.round, &d.games, &d.loginA, &d.loginB, &d.firstOfGame1, &d.needed)
	})
	if err != nil {
		return fmt.Errorf("reading due blitz games: %w", err)
	}
	for _, d := range due {
		reference := fmt.Sprintf("blitz-%d-%d-%d", d.match, d.number, d.attempt)
		if !d.needed || now.Sub(d.startsAt) > blitzStartLimit || d.settings.Speed == "" || d.loginA == nil || d.loginB == nil {
			if d.code != nil {
				if _, err := games.CancelGame(ctx, *d.code); err != nil && !cgeRefused(err, http.StatusConflict, http.StatusNotFound) {
					slog.Warn("blitz: cancelling an unstarted game failed", "reference", reference, "err", cgeFault(err))
					continue
				}
			}
			if err := a.failBlitzGame(ctx, d.match, d.number, d.attempt); err != nil {
				slog.Warn("blitz: a game was not marked failed", "reference", reference, "err", err)
				continue
			}
			run.Failed++
			continue
		}
		if d.code == nil {
			first := blitzFirst(d.number, d.firstOfGame1, rng)
			players := []string{*d.loginA, *d.loginB}
			if first == "b" {
				players = []string{*d.loginB, *d.loginA}
			}
			name, _ := blitzGameName(d.series, d.edition, d.round, d.games, d.number, d.match)
			game, err := games.CreateGame(ctx, cge.CreateGameRequest{Players: players, Speed: d.settings.Speed, CardSet: d.settings.CardSet,
				Rules: d.settings.Rules, CustomReserveSeconds: d.settings.ReserveSeconds, Name: name, Reference: reference})
			switch {
			case cgeRefused(err, http.StatusTooManyRequests):
				run.Wait = cgeWait(err)
				return nil
			case cgeRefused(err, http.StatusUnprocessableEntity, http.StatusBadRequest):
				slog.Warn("blitz: CGE refused a game", "reference", reference, "err", cgeFault(err))
				if err := a.failBlitzGame(ctx, d.match, d.number, d.attempt); err != nil {
					slog.Warn("blitz: a game was not marked failed", "reference", reference, "err", err)
					continue
				}
				run.Failed++
				continue
			case err != nil:
				slog.Warn("blitz: creating a game failed, to try again", "reference", reference, "err", cgeFault(err))
				continue
			}
			if _, err := a.pool.Exec(ctx, `UPDATE blitz_cge_games SET code = $4, first = $5, state = 'prepared' WHERE match_id = $1 AND number = $2 AND attempt = $3`,
				d.match, d.number, d.attempt, game.Code, first); err != nil {
				// Left as it is, the game would be made again under its reference each run: CGE's game is cancelled, and
				// the attempt fails.
				slog.Warn("blitz: a game's code was not recorded", "reference", reference, "err", err)
				if _, err := games.CancelGame(ctx, game.Code); err != nil {
					slog.Warn("blitz: cancelling an unrecorded game failed", "reference", reference, "err", cgeFault(err))
				}
				if err := a.failBlitzGame(ctx, d.match, d.number, d.attempt); err != nil {
					slog.Warn("blitz: a game was not marked failed", "reference", reference, "err", err)
					continue
				}
				run.Failed++
				continue
			}
			d.code = &game.Code
		}
		started, err := games.StartGame(ctx, *d.code)
		switch {
		case cgeRefused(err, http.StatusTooManyRequests):
			run.Wait = cgeWait(err)
			return nil
		case err != nil && !cgeRefused(err, http.StatusConflict):
			slog.Warn("blitz: starting a game failed, to try again", "reference", reference, "err", cgeFault(err))
			continue
		}
		at := now
		if started.StartedAt != nil {
			at = *started.StartedAt
		}
		if _, err := a.pool.Exec(ctx, `UPDATE blitz_cge_games SET state = 'running', started_at = $4 WHERE match_id = $1 AND number = $2 AND attempt = $3 AND state = 'prepared'`,
			d.match, d.number, d.attempt, at); err != nil {
			slog.Warn("blitz: a started game was not recorded, to try again", "reference", reference, "err", err)
			continue
		}
		run.Started++
	}
	return nil
}

// failBlitzGame marks attempt of a match's game as failed, so its players can be ready for it again.
func (a *AdminStore) failBlitzGame(ctx context.Context, match int64, number, attempt int) error {
	if _, err := a.pool.Exec(ctx, `UPDATE blitz_cge_games SET state = 'failed' WHERE match_id = $1 AND number = $2 AND attempt = $3`, match, number, attempt); err != nil {
		return fmt.Errorf("marking a blitz game failed: %w", err)
	}
	return nil
}

// blitzFirst is who goes first in game number of a match, "a" or "b": in game 2 the player who did not in game 1
// (firstOfGame1, "" when not known), otherwise either, by rng.
func blitzFirst(number int, firstOfGame1 string, rng *rand.Rand) string {
	switch {
	case number == 2 && firstOfGame1 == "a":
		return "b"
	case number == 2 && firstOfGame1 == "b":
		return "a"
	case rng.IntN(2) == 0:
		return "a"
	}
	return "b"
}

// followBlitzGames reads from CGE the games being played, records how far each got, and records the result of
// each that finished: one CGE could not record stays finished for an organiser to enter by hand.
func (a *AdminStore) followBlitzGames(ctx context.Context, games cge.GamesClient, now time.Time, run *BlitzGamesRun) error {
	rows, err := a.pool.Query(ctx, `
		SELECT g.match_id, g.number, g.attempt, g.code, g.state, coalesce(g.age, ''), g.first, g.starts_at, r.tournament_id, t.label
		FROM blitz_cge_games g JOIN blitz_matches bm USING (match_id) JOIN blitz_rounds r USING (round_id)
		JOIN tournaments t ON t.tournament_id = r.tournament_id
		WHERE g.state IN ('prepared', 'running') ORDER BY g.starts_at`)
	if err != nil {
		return fmt.Errorf("reading blitz games being played: %w", err)
	}
	type playing struct {
		match           int64
		number, attempt int
		code, state     string
		age, first      string
		startsAt        time.Time
		edID            int64
		edition         string
	}
	open, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (playing, error) {
		var p playing
		return p, r.Scan(&p.match, &p.number, &p.attempt, &p.code, &p.state, &p.age, &p.first, &p.startsAt, &p.edID, &p.edition)
	})
	if err != nil || len(open) == 0 {
		return err
	}
	changed, err := games.ListGames(ctx, open[0].startsAt.Add(-time.Minute))
	if cgeRefused(err, http.StatusTooManyRequests) {
		run.Wait = cgeWait(err)
		return nil
	}
	if err != nil {
		return fmt.Errorf("listing CGE's games: %s", cgeFault(err))
	}
	byCode := make(map[string]cge.ManagedGame, len(changed))
	for _, g := range changed {
		byCode[strings.ToUpper(g.Code)] = g
	}
	for _, p := range open {
		g, ok := byCode[strings.ToUpper(p.code)]
		age := ""
		if ok && g.Age != nil {
			age = *g.Age
		}
		if !ok || g.State == "prepared" || (g.State == p.state && age == p.age) {
			continue
		}
		state := g.State
		if state != "running" && state != "finished" {
			state = "failed"
		}
		err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `
				UPDATE blitz_cge_games SET state = $4, started_at = coalesce($5, started_at), finished_at = $6, age = nullif($7, '')
				WHERE match_id = $1 AND number = $2 AND attempt = $3`, p.match, p.number, p.attempt, state, g.StartedAt, g.FinishedAt, age); err != nil {
				return fmt.Errorf("recording a blitz game's state: %w", err)
			}
			if state != "finished" {
				return nil
			}
			game, ok := blitzGameOf(g, p.first)
			if !ok {
				slog.Warn("blitz: a finished game has no result to record", "game_code", p.code)
				return nil
			}
			if err := recordCGEBlitzGame(ctx, tx, p.edID, p.edition, p.match, p.number, game, now); err != nil {
				slog.Warn("blitz: a finished game was not recorded", "game_code", p.code, "err", err)
				return nil
			}
			run.Recorded++
			return nil
		})
		if err != nil {
			return err
		}
		run.Updated++
	}
	return nil
}

// errBlitzRuled means a game made on CGE finished after an organiser ruled on its match: the ruling stands.
var errBlitzRuled = errors.New("an organiser ruled on the match")

// recordCGEBlitzGame records game in tx as recordBlitzGame does, inside a savepoint, so a game the match no longer
// takes leaves the rest of tx standing, and tells the organisers at now. An organiser's ruling on the match stands
// (errBlitzRuled).
func recordCGEBlitzGame(ctx context.Context, tx pgx.Tx, edID int64, edition string, match int64, number int, game BlitzGame, now time.Time) error {
	return pgx.BeginFunc(ctx, tx, func(sp pgx.Tx) error {
		var ruled bool
		if err := sp.QueryRow(ctx, "SELECT ruling <> '' FROM blitz_matches WHERE match_id = $1 FOR UPDATE", match).Scan(&ruled); err != nil {
			return fmt.Errorf("reading the match's ruling: %w", err)
		}
		if ruled {
			return errBlitzRuled
		}
		if err := recordBlitzGame(ctx, sp, edID, edition, match, number, game); err != nil {
			return err
		}
		return queueBlitzNotification(ctx, sp, "blitz_report", match, number, now)
	})
}

// blitzGameOf is CGE's finished two-player game g as a match records it, with first ("a" or "b") the side in seat 1,
// which goes first; false when g does not say how each player finished.
func blitzGameOf(g cge.ManagedGame, first string) (BlitzGame, bool) {
	if len(g.Players) != 2 || g.FinishedAt == nil {
		return BlitzGame{}, false
	}
	sides := map[bool]BlitzSide{}
	for _, p := range g.Players {
		if p.Result == nil || (p.Seat != 1 && p.Seat != 2) {
			return BlitzGame{}, false
		}
		culture := 0.0
		if *p.Result == "finished" && p.Score != nil {
			culture = float64(*p.Score)
		}
		sides[(p.Seat == 1) == (first == "a")] = BlitzSide{Culture: culture, Outcome: *p.Result, Turn: p.Seat}
	}
	out := BlitzGame{ShareCode: g.Code, A: sides[true], B: sides[false], Finished: *g.FinishedAt}
	if len(sides) != 2 || !validBlitzGame(&out) {
		return BlitzGame{}, false
	}
	return out, true
}

// BlitzCGEGame is where the latest game of a match made on CGE stands: its number and state (ready, counting,
// prepared, running, finished or failed), until when each side's ready lasts (nil for none, or lapsed), when it
// starts once both are ready, who goes first ("a", "b", "" before it is made) and how far it got.
type BlitzCGEGame struct {
	Number                   int
	State                    string
	ReadyUntilA, ReadyUntilB *time.Time
	StartsAt                 *time.Time
	First, Age               string
}

// BlitzCGEGame reads, at now, where match's latest game made on CGE stands, nil before either player said they
// were ready for one.
func (r *RatingsReader) BlitzCGEGame(ctx context.Context, match int64, now time.Time) (*BlitzCGEGame, error) {
	var g BlitzCGEGame
	err := r.pool.QueryRow(ctx, `
		SELECT g.number, g.state,
		       CASE WHEN g.state = 'ready' AND g.ready_a + make_interval(mins => e.ready_minutes) > $2 THEN g.ready_a + make_interval(mins => e.ready_minutes) END,
		       CASE WHEN g.state = 'ready' AND g.ready_b + make_interval(mins => e.ready_minutes) > $2 THEN g.ready_b + make_interval(mins => e.ready_minutes) END,
		       g.starts_at, coalesce(g.first, ''), coalesce(g.age, '')
		FROM blitz_cge_games g JOIN blitz_matches bm USING (match_id) JOIN blitz_rounds r USING (round_id)
		JOIN blitz_editions e ON e.tournament_id = r.tournament_id
		WHERE g.match_id = $1 ORDER BY g.number DESC LIMIT 1`, match, now).Scan(&g.Number, &g.State, &g.ReadyUntilA, &g.ReadyUntilB, &g.StartsAt, &g.First, &g.Age)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading match %d's game on CGE: %w", match, err)
	}
	return &g, nil
}
