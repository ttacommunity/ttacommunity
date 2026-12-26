// Blitz results: a match decided by a played game, written as a game with two seats under the edition's
// "Round N" stage so the tournament's page shows it at once, or by the organisers' ruling, which may overrule
// a game. The admin login writes games and never deletes one (CheckLimits).
package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// BlitzSide is one player's side of a played game: the culture, how it ended (finished, resigned or timed_out),
// and their turn (1 for the player who went first; 0 when unknown).
type BlitzSide struct {
	Culture float64
	Outcome string
	Turn    int
}

// BlitzGame is a played game as recorded: the share code ("" for none), each side as the match names them, and when
// it finished.
type BlitzGame struct {
	ShareCode string
	A, B      BlitzSide
	Finished  time.Time
}

// ErrNoBlitzMatch means no match of the edition has that id.
var ErrNoBlitzMatch = errors.New("no such match")

// ErrNoBlitzGame means a game a match does not take: beyond its agreed games, or before the game ahead of it.
var ErrNoBlitzGame = errors.New("the match has no such game: a match is one game unless its players agree to best of 3, and its games come in order")

// ErrBlitzGameNotNeeded means a game after the match's games decided it.
var ErrBlitzGameNotNeeded = errors.New("the match is already decided: it needs no more games")

// ErrBlitzBye means a result was recorded on a bye.
var ErrBlitzBye = errors.New("a bye has no result")

// ErrBadBlitzGame means a game outside what can be recorded.
var ErrBadBlitzGame = errors.New("a game has a share code of at most 32 characters (or none), each player's culture (0 or more), " +
	"outcome (finished, resigned or timed_out) and turn (1 for who went first, each turn once), at least one of them finished, " +
	"and the day it was played")

// ErrBadBlitzRuling means a ruling outside what can be recorded.
var ErrBadBlitzRuling = errors.New("a ruling is a, b, draw or double_loss, with a reason of at most 1000 characters")

// ErrBlitzRoundUndecided means a match of an earlier round has no result yet, so the next round cannot be made.
var ErrBlitzRoundUndecided = errors.New("waiting for results")

// ErrBlitzKnockoutWinner means a ruling on a knockout match that names no winner: someone has to go through.
var ErrBlitzKnockoutWinner = errors.New("a knockout match needs a winner: rule for one player")

// ErrBlitzMatchDecided means a round's matches were replaced without a match that has a result: it stays.
var ErrBlitzMatchDecided = errors.New("a match with a result stays")

// ErrBlitzRoundPlayed means a round with a result cannot be deleted.
var ErrBlitzRoundPlayed = errors.New("a round with a result cannot be deleted")

// BlitzShareCodeError means the share code is already on another game: that one.
type BlitzShareCodeError struct{ GameID int64 }

func (e *BlitzShareCodeError) Error() string {
	return fmt.Sprintf("the share code is already on game %d", e.GameID)
}

var blitzResults = []string{"a", "b", "draw", "double_loss"}

// resolvesReports resolves the players' reports of match $1's games, if any, as an organiser's game or ruling does.
const resolvesReports = "UPDATE blitz_match_games SET report = 'resolved' WHERE match_id = $1 AND report IS NOT NULL"

var blitzOutcomes = []string{"finished", "resigned", "timed_out"}

// validBlitzGame trims the share code and puts it in capitals ("" for none), and reports whether the game is within
// bounds, its players' turns 1 to N, each once.
func validBlitzGame(g *BlitzGame) bool {
	g.ShareCode = typedCode(g.ShareCode)
	if utf8.RuneCountInString(g.ShareCode) > 32 || g.Finished.IsZero() {
		return false
	}
	sides := []BlitzSide{g.A, g.B}
	turns := make([]int, len(sides))
	for i, s := range sides {
		if s.Culture < 0 || !slices.Contains(blitzOutcomes, s.Outcome) {
			return false
		}
		turns[i] = s.Turn
	}
	slices.Sort(turns)
	for i, t := range turns {
		if t != i+1 {
			return false
		}
	}
	return g.A.Outcome == "finished" || g.B.Outcome == "finished"
}

// blitzOutcome decides a game: the higher culture wins and equal cultures draw; a resigned or timed-out player
// loses with culture 0. It returns the result and each side as recorded, with its place.
func blitzOutcome(g BlitzGame) (result string, a, b BlitzSide, placeA, placeB int) {
	a, b = g.A, g.B
	if a.Outcome != "finished" {
		a.Culture = 0
	}
	if b.Outcome != "finished" {
		b.Culture = 0
	}
	switch {
	case a.Outcome != "finished", b.Outcome == "finished" && b.Culture > a.Culture:
		return "b", a, b, 2, 1
	case b.Outcome != "finished", a.Culture > b.Culture:
		return "a", a, b, 1, 2
	}
	return "draw", a, b, 1, 1
}

// blitzMatchRow is a match as recording a result needs it: its round and the round's kind, each side's entry,
// name, player (none for a member we have not linked), CGE account and knockout seed, and its agreed games.
type blitzMatchRow struct {
	Round      int
	Kind       string
	SeedA      *int
	SeedB      *int
	A          int64
	B          *int64
	NameA      string
	NameB      string
	PlayerA    *int64
	PlayerB    *int64
	CGEUserA   *int32
	CGEUserB   *int32
	Games      int
	SeriesName string
}

// pairedMatchOf finds a match of the edition with two players, or returns ErrNoBlitzMatch, or ErrBlitzBye for a bye.
func pairedMatchOf(ctx context.Context, tx pgx.Tx, edID, matchID int64) (blitzMatchRow, error) {
	m, err := blitzMatchOf(ctx, tx, edID, matchID)
	if err == nil && m.B == nil {
		return m, ErrBlitzBye
	}
	return m, err
}

// blitzMatchOf finds a match of the edition, or returns ErrNoBlitzMatch.
func blitzMatchOf(ctx context.Context, tx pgx.Tx, edID, matchID int64) (blitzMatchRow, error) {
	var m blitzMatchRow
	err := tx.QueryRow(ctx, `
		SELECT r.number, r.kind, m.seed_a, m.seed_b, m.entry_a, m.entry_b, ma.tta_name, coalesce(mb.tta_name, ''),
		       ma.player_id, mb.player_id, ma.cge_user, mb.cge_user, m.games, s.name
		FROM blitz_matches m JOIN blitz_rounds r USING (round_id)
		JOIN tournaments t USING (tournament_id) JOIN series s USING (series_id)
		JOIN blitz_entries a ON a.entry_id = m.entry_a JOIN members ma ON ma.member_id = a.member_id
		LEFT JOIN blitz_entries b ON b.entry_id = m.entry_b LEFT JOIN members mb ON mb.member_id = b.member_id
		WHERE m.match_id = $1 AND r.tournament_id = $2`, matchID, edID).Scan(&m.Round, &m.Kind, &m.SeedA, &m.SeedB, &m.A, &m.B, &m.NameA, &m.NameB, &m.PlayerA, &m.PlayerB, &m.CGEUserA, &m.CGEUserB,
		&m.Games, &m.SeriesName)
	if errors.Is(err, pgx.ErrNoRows) {
		return m, ErrNoBlitzMatch
	}
	if err != nil {
		return m, fmt.Errorf("finding match %d: %w", matchID, err)
	}
	return m, nil
}

// blitzResultsIn returns ErrBlitzRoundUndecided, naming the players, when a match of the edition has no result,
// or a knockout match no winner.
func blitzResultsIn(ctx context.Context, tx pgx.Tx, edID int64) error {
	rows, err := tx.Query(ctx, `
		SELECT ma.tta_name || ' v ' || mb.tta_name || CASE WHEN m.result IS NULL THEN '' ELSE ' (no winner yet)' END
		FROM blitz_matches m JOIN blitz_rounds r USING (round_id)
		JOIN blitz_entries a ON a.entry_id = m.entry_a JOIN members ma ON ma.member_id = a.member_id
		JOIN blitz_entries b ON b.entry_id = m.entry_b JOIN members mb ON mb.member_id = b.member_id
		WHERE r.tournament_id = $1 AND (m.result IS NULL OR (r.kind = 'knockout' AND m.result NOT IN ('a', 'b')))
		ORDER BY r.number, m.match_id`, edID)
	if err != nil {
		return fmt.Errorf("checking for results: %w", err)
	}
	open, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return fmt.Errorf("checking for results: %w", err)
	}
	if len(open) > 0 {
		return fmt.Errorf("%w: %s", ErrBlitzRoundUndecided, strings.Join(open, ", "))
	}
	return nil
}

// blitzPlayer returns a side's player: its member's, else the ratings' player of the member's name, without
// case, adding one for a name they do not know.
func blitzPlayer(ctx context.Context, tx pgx.Tx, player *int64, name string) (int64, error) {
	if player != nil {
		return *player, nil
	}
	if _, err := tx.Exec(ctx, "INSERT INTO players (name) SELECT $1 WHERE NOT EXISTS (SELECT 1 FROM players WHERE lower(name) = lower($1))", name); err != nil {
		return 0, fmt.Errorf("adding a player: %w", err)
	}
	var id int64
	if err := tx.QueryRow(ctx, "SELECT player_id FROM players WHERE lower(name) = lower($1) ORDER BY player_id LIMIT 1", name).Scan(&id); err != nil {
		return 0, fmt.Errorf("finding a player: %w", err)
	}
	return id, nil
}

// blitzRoundGroup finds the group the round's games sit in, under the edition's stage "Round N", making both
// when the round has none yet.
func blitzRoundGroup(ctx context.Context, tx pgx.Tx, edID int64, round int) (int64, error) {
	label := fmt.Sprintf("Round %d", round)
	var stageID, groupID int64
	if _, err := tx.Exec(ctx, "INSERT INTO stages (tournament_id, label) VALUES ($1, $2) ON CONFLICT (tournament_id, label) DO NOTHING", edID, label); err != nil {
		return 0, fmt.Errorf("adding stage %s: %w", label, err)
	}
	if err := tx.QueryRow(ctx, "SELECT stage_id FROM stages WHERE tournament_id = $1 AND label = $2", edID, label).Scan(&stageID); err != nil {
		return 0, fmt.Errorf("finding stage %s: %w", label, err)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO groups (stage_id, name) VALUES ($1, '') ON CONFLICT DO NOTHING", stageID); err != nil {
		return 0, fmt.Errorf("adding %s's group: %w", label, err)
	}
	if err := tx.QueryRow(ctx, "SELECT group_id FROM groups WHERE stage_id = $1 AND name = '' AND cge_tournament IS NULL", stageID).Scan(&groupID); err != nil {
		return 0, fmt.Errorf("finding %s's group: %w", label, err)
	}
	return groupID, nil
}

// RecordBlitzGame records game number of a match, or corrects the one it has (no duplicate), and sets the match's
// result from its games (blitz_match_result), clearing any ruling or proposal. It returns ErrNoBlitzEdition,
// ErrNoBlitzMatch, ErrBlitzBye, ErrBadBlitzGame, ErrNoBlitzGame, ErrBlitzGameNotNeeded, or a *BlitzShareCodeError for a
// code on another game.
func (a *AdminStore) RecordBlitzGame(ctx context.Context, slug, edition string, matchID int64, number int, g BlitzGame) error {
	if !validBlitzGame(&g) {
		return ErrBadBlitzGame
	}
	return a.inBlitzEdition(ctx, slug, edition, func(tx pgx.Tx, edID int64) error {
		return recordBlitzGame(ctx, tx, edID, edition, matchID, number, g)
	})
}

// recordBlitzGame records the valid game g as game number of match matchID of edition edID (labelled edition) in tx,
// as RecordBlitzGame does.
func recordBlitzGame(ctx context.Context, tx pgx.Tx, edID int64, edition string, matchID int64, number int, g BlitzGame) error {
	result, sideA, sideB, placeA, placeB := blitzOutcome(g)
	m, err := pairedMatchOf(ctx, tx, edID, matchID)
	if err != nil {
		return err
	}
	var open string
	if err := tx.QueryRow(ctx, "SELECT blitz_game_open($1, $2)", matchID, number).Scan(&open); err != nil {
		return fmt.Errorf("checking the game: %w", err)
	}
	if err := gameOpenRefusal(open); err != nil {
		return err
	}
	var gameID *int64
	if err := tx.QueryRow(ctx, "SELECT game_id FROM blitz_match_games WHERE match_id = $1 AND number = $2", matchID, number).Scan(&gameID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("finding the game: %w", err)
	}
	var other int64
	switch err := tx.QueryRow(ctx, "SELECT game_id FROM games WHERE share_code = nullif($1, '') AND game_id IS DISTINCT FROM $2", g.ShareCode, gameID).Scan(&other); {
	case err == nil:
		return &BlitzShareCodeError{GameID: other}
	case !errors.Is(err, pgx.ErrNoRows):
		return fmt.Errorf("checking the share code: %w", err)
	}
	playerA, err := blitzPlayer(ctx, tx, m.PlayerA, m.NameA)
	if err != nil {
		return err
	}
	playerB, err := blitzPlayer(ctx, tx, m.PlayerB, m.NameB)
	if err != nil {
		return err
	}
	groupID, err := blitzRoundGroup(ctx, tx, edID, m.Round)
	if err != nil {
		return err
	}
	name, source := blitzGameName(m.SeriesName, edition, m.Round, m.Games, number, matchID)
	// A game's day is its finish's day in UTC, as for the games CGE's data brings.
	date := g.Finished.UTC().Truncate(24 * time.Hour)
	seats := []struct {
		player int64
		cge    *int32
		side   BlitzSide
		place  int
	}{{playerA, m.CGEUserA, sideA, placeA}, {playerB, m.CGEUserB, sideB, placeB}}
	if gameID == nil {
		var batch int64
		if err := tx.QueryRow(ctx, "INSERT INTO import_batches (source) VALUES ('admin') RETURNING batch_id").Scan(&batch); err != nil {
			return fmt.Errorf("recording a game: %w", err)
		}
		gameID = new(int64)
		if err := tx.QueryRow(ctx, `
			INSERT INTO games (batch_id, source_file, source_line, name, date, finished_at, share_code, state, group_id)
			VALUES ($1, $2, 0, $3, $4, $5, nullif($6, ''), 'played', $7) RETURNING game_id`,
			batch, source, name, date, g.Finished, g.ShareCode, groupID).Scan(gameID); err != nil {
			return fmt.Errorf("recording a game: %w", err)
		}
		for seat, s := range seats {
			if _, err := tx.Exec(ctx, `
				INSERT INTO seats (game_id, seat, player_id, outcome, culture, place, starting_position, cge_user)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
				*gameID, seat+1, s.player, s.side.Outcome, s.side.Culture, s.place, s.side.Turn-1, s.cge); err != nil {
				return fmt.Errorf("recording a game's seats: %w", err)
			}
		}
	} else {
		if _, err := tx.Exec(ctx, "UPDATE games SET share_code = nullif($2, ''), date = $3, finished_at = $4, name = $5, group_id = $6 WHERE game_id = $1",
			*gameID, g.ShareCode, date, g.Finished, name, groupID); err != nil {
			return fmt.Errorf("correcting a game: %w", err)
		}
		for seat, s := range seats {
			if _, err := tx.Exec(ctx, `
				UPDATE seats SET player_id = $3, outcome = $4, culture = $5, place = $6, starting_position = $7, cge_user = $8
				WHERE game_id = $1 AND seat = $2`,
				*gameID, seat+1, s.player, s.side.Outcome, s.side.Culture, s.place, s.side.Turn-1, s.cge); err != nil {
				return fmt.Errorf("correcting a game's seats: %w", err)
			}
		}
	}
	if _, err := tx.Exec(ctx, "INSERT INTO group_members (group_id, player_id) VALUES ($1, $2), ($1, $3) ON CONFLICT DO NOTHING", groupID, playerA, playerB); err != nil {
		return fmt.Errorf("recording a game's players: %w", err)
	}
	if _, err := tx.Exec(ctx, "UPDATE blitz_match_games SET report = 'resolved' WHERE match_id = $1 AND number = $2 AND report IS NOT NULL", matchID, number); err != nil {
		return fmt.Errorf("recording a result: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO blitz_match_games (match_id, number, game_id, result) VALUES ($1, $2, $3, $4)
		ON CONFLICT (match_id, number) DO UPDATE SET result = excluded.result`, matchID, number, *gameID, result); err != nil {
		return fmt.Errorf("recording a result: %w", err)
	}
	if _, err := tx.Exec(ctx, "UPDATE blitz_matches SET ruling = '', proposed_by = NULL WHERE match_id = $1", matchID); err != nil {
		return fmt.Errorf("recording a result: %w", err)
	}
	if _, err := tx.Exec(ctx, "SELECT blitz_match_result($1, now())", matchID); err != nil {
		return fmt.Errorf("recording a result: %w", err)
	}
	return nil
}

// RecordBlitzRuling decides a match by the organisers' ruling (a, b, draw or double_loss; a or b in the knockout)
// with its reason; a game the match has stays. It returns ErrNoBlitzEdition, ErrNoBlitzMatch, ErrBlitzBye,
// ErrBadBlitzRuling or ErrBlitzKnockoutWinner.
func (a *AdminStore) RecordBlitzRuling(ctx context.Context, slug, edition string, matchID int64, result, reason string) error {
	reason, err := checkRuling(result, reason)
	if err != nil {
		return err
	}
	return a.inBlitzEdition(ctx, slug, edition, func(tx pgx.Tx, edID int64) error {
		m, err := pairedMatchOf(ctx, tx, edID, matchID)
		if err != nil {
			return err
		}
		if err := knockoutRulingRefusal(m.Kind, result); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE blitz_matches SET result = $2, ruling = $3, decided_at = now(), proposed_by = NULL WHERE match_id = $1",
			matchID, result, reason); err != nil {
			return fmt.Errorf("recording a ruling: %w", err)
		}
		if _, err := tx.Exec(ctx, resolvesReports, matchID); err != nil {
			return fmt.Errorf("recording a ruling: %w", err)
		}
		return nil
	})
}

// gameOpenRefusal turns blitz_game_open's answer into the error it means: no such game of the match, or one its
// match does not need; nil when the game may be recorded.
func gameOpenRefusal(open string) error {
	switch open {
	case "no-game":
		return ErrNoBlitzGame
	case "not-needed":
		return ErrBlitzGameNotNeeded
	}
	return nil
}

// blitzGameName names game number of a match (matchID) of round in series' edition, its number shown when the match
// is played over more than one game, and the source it is recorded from.
func blitzGameName(series, edition string, round, games, number int, matchID int64) (name, source string) {
	name, source = fmt.Sprintf("%s %s Round %d", series, edition, round), fmt.Sprintf("blitz match %d", matchID)
	if games > 1 {
		name += fmt.Sprintf(" Game %d", number)
	}
	if number > 1 {
		source += fmt.Sprintf(" game %d", number)
	}
	return name, source
}

// checkRuling returns a ruling's reason trimmed, or ErrBadBlitzRuling for a result not a, b, draw or double_loss, or
// a reason that is empty or over 1,000 characters.
func checkRuling(result, reason string) (string, error) {
	reason = strings.TrimSpace(reason)
	if !slices.Contains(blitzResults, result) || reason == "" || utf8.RuneCountInString(reason) > 1000 {
		return "", ErrBadBlitzRuling
	}
	return reason, nil
}

// knockoutRulingRefusal refuses a knockout match's ruling that names no winner.
func knockoutRulingRefusal(kind, result string) error {
	if kind == "knockout" && result != "a" && result != "b" {
		return ErrBlitzKnockoutWinner
	}
	return nil
}
