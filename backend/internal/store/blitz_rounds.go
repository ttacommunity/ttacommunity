// Blitz rounds: a draft round made from a pairing, its matches changed by hand, published, or deleted while a
// draft; and an edition's rounds read for admin (all) and the site (published).
package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// BlitzMatch is one pairing of a round, by entrant ids; B is nil for the bye. Slot is a knockout match's place in
// the bracket (nil in a Swiss round): the winners of slots 2k and 2k+1 meet in slot k of the next round. SeedA
// and SeedB are a knockout match's players' seeds, their places in the Swiss standings when the knockout began;
// a drawn knockout game sends the higher seed through. Result
// is how it ended ("" for not yet): a, b, draw or double_loss, from the played Game (whose first seat is A) or
// from a Ruling, the organisers' reason, which may overrule a game.
type BlitzMatch struct {
	ID    int64
	A     int64
	B     *int64
	Slot  *int
	SeedA *int
	SeedB *int
	// Chosen is who the player of a stepladder's bye chose to meet in the next round; nil for nobody.
	Chosen *int64
	// ThirdPlace marks the final round's match between the semi-finals' losers.
	ThirdPlace bool
	Result     string
	GameID     *int64
	Game       *BlitzGame
	Ruling     string
	DecidedAt  *time.Time
	// BestOf is the games the match is played as, 1 or 3 (agreed); ProposedBy, the entrant proposing three, waiting
	// for the opponent. Games are its games so far in order, the first also given as GameID and Game.
	BestOf     int
	ProposedBy *int64
	Games      []BlitzMatchGame
	// Live is the match's game on CGE while it counts down to its start or is played; nil otherwise.
	Live *BlitzLiveGame
	// AgreedTime is when its players agreed to play it; nil for none. Time is the latest proposal with its message,
	// read for admin only; nil for none or on the public pages.
	AgreedTime *time.Time
	Time       *BlitzMatchTime
}

// BlitzLiveGame is a match's game on CGE between both players' ready and its result: its number, its state
// (counting, prepared or running), and its Age once known ("" before). Its code is shown once it is finished.
type BlitzLiveGame struct {
	Number     int
	State, Age string
}

// BlitzMatchGame is one game of a match: its number from 1, the game as recorded, and its own result (a, b or draw).
type BlitzMatchGame struct {
	Number int
	GameID int64
	Game   BlitzGame
	Result string
}

// BlitzRound is one round of an edition: its number, kind (swiss or knockout), the method ("" for a knockout round)
// and seed that paired it, when it was published (nil for a draft), the deadline to play by and the zone it was set
// in (nil and "" until set) and its matches in the order made.
type BlitzRound struct {
	ID           int64
	Number       int
	Kind, Method string
	// Order is the order a Swiss round was paired by (rating, lot or random); "" for a knockout round.
	Order        string
	Seed         int64
	PublishedAt  *time.Time
	Deadline     *time.Time
	DeadlineZone string
	// BestOf is 3 when a knockout round's matches may be best of 3, else 1.
	BestOf  int
	Matches []BlitzMatch
}

// ErrNoBlitzRound means no round of the edition has that id.
var ErrNoBlitzRound = errors.New("no such round")

// ErrBlitzDraftExists means a round is still a draft: it is published or deleted before the next is made.
var ErrBlitzDraftExists = errors.New("a round is still a draft: publish or delete it first")

// ErrBlitzRoundNotLast means only the latest round can be deleted.
var ErrBlitzRoundNotLast = errors.New("only the latest round can be deleted")

// ErrBadBlitzMatch means a match names someone who does not play the round (not an entrant of the edition, dropped,
// or skipping it), or one twice.
var ErrBadBlitzMatch = errors.New("not playing this round (dropped or skipping it), or paired twice")

// ErrBlitzRepeat means a match pairs two entrants who have met in another round.
var ErrBlitzRepeat = errors.New("they have met before")

// ErrBlitzRoundIncomplete means an active entrant not skipping the round is in no match of the round being published.
var ErrBlitzRoundIncomplete = errors.New("not paired")

// ErrBlitzHidden means a round is published only while the site shows its tournament.
var ErrBlitzHidden = errors.New("the tournament is hidden on the site: show it (Tournaments, Shown) before publishing a round")

// ErrBlitzKnockoutFixed means a knockout round follows the bracket: it is deleted and paired again, never changed
// by hand.
var ErrBlitzKnockoutFixed = errors.New("a knockout round follows the bracket: delete it and pair again")

// ErrBlitzFinished means the edition's final has a winner: there is no next round.
var ErrBlitzFinished = errors.New("the edition is finished")

// ErrBlitzEntrantPlayed means an entrant who has played cannot be removed: drop them instead.
var ErrBlitzEntrantPlayed = errors.New("the entrant has played: drop them instead of removing them")

// ErrBlitzEntrantInKnockout means an entrant in a knockout match still to play cannot be removed: the bracket needs
// them. The round is deleted and paired again instead.
var ErrBlitzEntrantInKnockout = errors.New("the entrant is in a knockout match: delete that round to take them out")

// ErrBlitzNotKnockout means a player was replaced in a Swiss round: a Swiss round is paired again instead.
var ErrBlitzNotKnockout = errors.New("only a knockout player is replaced: pair a Swiss round again instead")

// ErrBlitzNotDropped means a player was replaced who has not dropped.
var ErrBlitzNotDropped = errors.New("only a player who dropped is replaced: drop them first")

// ErrBlitzEntrantNotPlayed means an entrant who has not played cannot be dropped: remove them instead.
var ErrBlitzEntrantNotPlayed = errors.New("the entrant has not played yet: remove them instead (unpair them first)")

// blitzRounds reads an edition's rounds with their matches, every round or the published ones only.
func blitzRounds(ctx context.Context, db conn, public bool, slug, edition string) ([]BlitzRound, error) {
	rows, err := db.Query(ctx, `
		SELECT r.round_id, r.number, r.kind, coalesce(r.method, ''), coalesce(r.pairing_order, ''), r.seed, r.published_at, r.deadline, coalesce(r.deadline_zone, ''), r.best_of
		FROM blitz_rounds r JOIN tournaments t USING (tournament_id) JOIN series s USING (series_id)
		WHERE s.slug = $1 AND t.label = $2 AND (r.published_at IS NOT NULL OR NOT $3)
		ORDER BY r.number`, slug, edition, public)
	if err != nil {
		return nil, fmt.Errorf("reading %s %s's rounds: %w", slug, edition, err)
	}
	rounds, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (BlitzRound, error) {
		r := BlitzRound{Matches: []BlitzMatch{}}
		return r, row.Scan(&r.ID, &r.Number, &r.Kind, &r.Method, &r.Order, &r.Seed, &r.PublishedAt, &r.Deadline, &r.DeadlineZone, &r.BestOf)
	})
	if err != nil {
		return nil, fmt.Errorf("reading %s %s's rounds: %w", slug, edition, err)
	}
	if len(rounds) == 0 {
		return []BlitzRound{}, nil
	}
	ids := make([]int64, len(rounds))
	for i, r := range rounds {
		ids[i] = r.ID
	}
	games, err := blitzMatchGames(ctx, db, ids)
	if err != nil {
		return nil, fmt.Errorf("reading %s %s's games: %w", slug, edition, err)
	}
	matches, err := db.Query(ctx, `
		SELECT m.round_id, m.match_id, m.entry_a, m.entry_b, m.slot, m.seed_a, m.seed_b, m.third_place, coalesce(m.result, ''), m.ruling, m.decided_at, m.games, m.proposed_by,
		       cg.number, coalesce(cg.state, ''), coalesce(cg.age, ''), m.chosen, mt.starts_at
		FROM blitz_matches m
		LEFT JOIN blitz_match_times mt ON mt.match_id = m.match_id AND mt.agreed_at IS NOT NULL
		LEFT JOIN LATERAL (SELECT g.number, g.state, g.age FROM blitz_cge_games g
		                   WHERE g.match_id = m.match_id AND g.state IN ('counting', 'prepared', 'running') ORDER BY g.number DESC LIMIT 1) cg ON true
		WHERE m.round_id = ANY($1) ORDER BY m.match_id`, ids)
	if err != nil {
		return nil, fmt.Errorf("reading %s %s's matches: %w", slug, edition, err)
	}
	var roundID int64
	var m BlitzMatch
	var liveNumber *int
	var live BlitzLiveGame
	if _, err := pgx.ForEachRow(matches, []any{&roundID, &m.ID, &m.A, &m.B, &m.Slot, &m.SeedA, &m.SeedB, &m.ThirdPlace, &m.Result, &m.Ruling, &m.DecidedAt,
		&m.BestOf, &m.ProposedBy, &liveNumber, &live.State, &live.Age, &m.Chosen, &m.AgreedTime}, func() error {
		m.Live = nil
		if liveNumber != nil {
			m.Live = &BlitzLiveGame{Number: *liveNumber, State: live.State, Age: live.Age}
		}
		i := slices.IndexFunc(rounds, func(r BlitzRound) bool { return r.ID == roundID })
		rounds[i].Matches = append(rounds[i].Matches, matchWithGames(m, games[m.ID]))
		return nil
	}); err != nil {
		return nil, fmt.Errorf("reading %s %s's matches: %w", slug, edition, err)
	}
	if public {
		return rounds, nil
	}
	times, err := blitzMatchTimes(ctx, db, ids)
	if err != nil {
		return nil, fmt.Errorf("reading %s %s's match times: %w", slug, edition, err)
	}
	for i := range rounds {
		for j := range rounds[i].Matches {
			if t, ok := times[rounds[i].Matches[j].ID]; ok {
				rounds[i].Matches[j].Time = &t
			}
		}
	}
	return rounds, nil
}

// blitzMatchGames reads the games of the rounds' matches, by match id, each match's in order.
func blitzMatchGames(ctx context.Context, db conn, rounds []int64) (map[int64][]BlitzMatchGame, error) {
	rows, err := db.Query(ctx, `
		SELECT bg.match_id, bg.number, bg.game_id, bg.result,
		       coalesce(g.share_code, ''), coalesce(g.finished_at, g.date::timestamp AT TIME ZONE 'UTC'),
		       coalesce(sa.culture, 0), sa.outcome, coalesce(sa.starting_position + 1, 0),
		       coalesce(sb.culture, 0), sb.outcome, coalesce(sb.starting_position + 1, 0)
		FROM blitz_match_games bg JOIN blitz_matches m USING (match_id) JOIN games g ON g.game_id = bg.game_id
		JOIN seats sa ON sa.game_id = bg.game_id AND sa.seat = 1 JOIN seats sb ON sb.game_id = bg.game_id AND sb.seat = 2
		WHERE m.round_id = ANY($1) ORDER BY bg.match_id, bg.number`, rounds)
	if err != nil {
		return nil, err
	}
	out := map[int64][]BlitzMatchGame{}
	var match int64
	var g BlitzMatchGame
	if _, err := pgx.ForEachRow(rows, []any{&match, &g.Number, &g.GameID, &g.Result,
		&g.Game.ShareCode, &g.Game.Finished, &g.Game.A.Culture, &g.Game.A.Outcome, &g.Game.A.Turn,
		&g.Game.B.Culture, &g.Game.B.Outcome, &g.Game.B.Turn}, func() error {
		out[match] = append(out[match], g)
		return nil
	}); err != nil {
		return nil, err
	}
	return out, nil
}

// blitzRoundOf finds a round of the edition and returns its kind (swiss or knockout) and number, or ErrNoBlitzRound.
func blitzRoundOf(ctx context.Context, tx pgx.Tx, edID, roundID int64) (kind string, number int, err error) {
	err = tx.QueryRow(ctx, "SELECT kind, number FROM blitz_rounds WHERE round_id = $1 AND tournament_id = $2", roundID, edID).Scan(&kind, &number)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", 0, ErrNoBlitzRound
	}
	if err != nil {
		return "", 0, fmt.Errorf("finding round %d: %w", roundID, err)
	}
	return kind, number, nil
}

// blitzEntrantsOf reads an edition's entrants' names by id, and which play the Swiss round skipped (0 for none):
// the active ones not skipping it.
func blitzEntrantsOf(ctx context.Context, tx pgx.Tx, edID int64, skipped int) (names map[int64]string, plays map[int64]bool, err error) {
	rows, err := tx.Query(ctx, `
		SELECT x.entry_id, m.tta_name, x.status = 'active' AND NOT EXISTS (SELECT 1 FROM blitz_skips s WHERE s.entry_id = x.entry_id AND s.number = $2)
		FROM blitz_entries x JOIN members m USING (member_id) WHERE x.tournament_id = $1 ORDER BY x.joined_at, x.entry_id`, edID, skipped)
	if err != nil {
		return nil, nil, fmt.Errorf("reading the entrants: %w", err)
	}
	names, plays = map[int64]string{}, map[int64]bool{}
	var id int64
	var name string
	var playing bool
	if _, err := pgx.ForEachRow(rows, []any{&id, &name, &playing}, func() error {
		names[id], plays[id] = name, playing
		return nil
	}); err != nil {
		return nil, nil, fmt.Errorf("reading the entrants: %w", err)
	}
	return names, plays, nil
}

// matchKey identifies a pairing by its two sides, the bye's second as 0.
func matchKey(m BlitzMatch) [2]int64 {
	if m.B == nil {
		return [2]int64{m.A, 0}
	}
	return [2]int64{m.A, *m.B}
}

// checkBlitzMatches refuses matches of round number that name anyone but an active entrant once. A Swiss round (kind
// swiss) is also refused an entrant skipping it, a pair met in another round of the edition and, with complete, an
// active entrant left out who is not skipping it; a knockout round's matches each need a slot and their players'
// seeds, and may repeat a pairing.
func checkBlitzMatches(ctx context.Context, tx pgx.Tx, edID, roundID int64, number int, kind string, matches []BlitzMatch, complete bool) error {
	knockout := kind == "knockout"
	skipped := number
	if knockout {
		skipped = 0
	}
	names, active, err := blitzEntrantsOf(ctx, tx, edID, skipped)
	if err != nil {
		return fmt.Errorf("checking a round: %w", err)
	}
	met := map[[2]int64]bool{}
	pairs, err := tx.Query(ctx, `
		SELECT least(entry_a, entry_b), greatest(entry_a, entry_b) FROM blitz_matches m JOIN blitz_rounds r USING (round_id)
		WHERE r.tournament_id = $1 AND r.round_id <> $2 AND entry_b IS NOT NULL`, edID, roundID)
	if err != nil {
		return fmt.Errorf("checking a round: %w", err)
	}
	var lo, hi int64
	if _, err := pgx.ForEachRow(pairs, []any{&lo, &hi}, func() error {
		met[[2]int64{lo, hi}] = true
		return nil
	}); err != nil {
		return fmt.Errorf("checking a round: %w", err)
	}
	return checkMatches(matches, knockout, complete, names, active, met)
}

// insertBlitzMatches adds matches to a round and returns them with their ids.
func insertBlitzMatches(ctx context.Context, tx pgx.Tx, roundID int64, matches []BlitzMatch) ([]BlitzMatch, error) {
	out := make([]BlitzMatch, 0, len(matches))
	for _, m := range matches {
		var id int64
		if err := tx.QueryRow(ctx, "INSERT INTO blitz_matches (round_id, entry_a, entry_b, slot, seed_a, seed_b, third_place) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING match_id",
			roundID, m.A, m.B, m.Slot, m.SeedA, m.SeedB, m.ThirdPlace).Scan(&id); err != nil {
			return nil, fmt.Errorf("adding a match to round %d: %w", roundID, err)
		}
		out = append(out, BlitzMatch{ID: id, A: m.A, B: m.B, Slot: m.Slot, SeedA: m.SeedA, SeedB: m.SeedB, ThirdPlace: m.ThirdPlace, BestOf: 1, Games: []BlitzMatchGame{}})
	}
	return out, nil
}

// AddBlitzRound makes the edition's next round as a draft, from r's kind (swiss when empty), criteria, seed and
// matches (a Swiss round may leave entrants unpaired until it is published); a knockout round offers best of 3 when the
// knockout round before it does. It returns the round with its ids, number and games, or ErrBlitzDraftExists,
// ErrBlitzRoundUndecided, ErrBlitzFinished, ErrBadBlitzMatch or ErrBlitzRepeat.
func (a *AdminStore) AddBlitzRound(ctx context.Context, slug, edition string, r BlitzRound) (BlitzRound, error) {
	if r.Kind == "" {
		r.Kind = "swiss"
	}
	err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		edID, err := blitzEditionID(ctx, tx, slug, edition)
		if err != nil {
			return err
		}
		// Taken as players signing up take it, so no one enters while round 1 is paired.
		if _, err := tx.Exec(ctx, "SELECT 1 FROM tournaments WHERE tournament_id = $1 FOR UPDATE", edID); err != nil {
			return fmt.Errorf("adding a round to %s %s: %w", slug, edition, err)
		}
		var draft bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM blitz_rounds WHERE tournament_id = $1 AND published_at IS NULL)", edID).Scan(&draft); err != nil {
			return fmt.Errorf("adding a round to %s %s: %w", slug, edition, err)
		}
		if draft {
			return ErrBlitzDraftExists
		}
		if err := blitzResultsIn(ctx, tx, edID); err != nil {
			return err
		}
		if champion, err := blitzChampion(ctx, tx, edID); err != nil {
			return err
		} else if champion != nil {
			return ErrBlitzFinished
		}
		if err := tx.QueryRow(ctx, "SELECT coalesce(max(number), 0) + 1 FROM blitz_rounds WHERE tournament_id = $1", edID).Scan(&r.Number); err != nil {
			return fmt.Errorf("adding a round to %s %s: %w", slug, edition, err)
		}
		if err := checkBlitzMatches(ctx, tx, edID, 0, r.Number, r.Kind, r.Matches, false); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO blitz_rounds (tournament_id, number, kind, method, pairing_order, seed, best_of)
			SELECT $1, $2, $3, nullif($4, ''), nullif($5, ''), $6,
			       CASE WHEN $3 = 'knockout' THEN coalesce((
			           SELECT best_of FROM blitz_rounds WHERE tournament_id = $1 AND kind = 'knockout' ORDER BY number DESC LIMIT 1), 1)
			       ELSE 1 END
			RETURNING round_id, best_of`, edID, r.Number, r.Kind, r.Method, r.Order, r.Seed).Scan(&r.ID, &r.BestOf); err != nil {
			return fmt.Errorf("adding a round to %s %s: %w", slug, edition, err)
		}
		if r.Kind == "knockout" {
			// Only Swiss rounds are skipped: a skip of a round the format has since made the knockout's is void.
			if _, err := tx.Exec(ctx, `
				DELETE FROM blitz_skips s USING blitz_entries x
				WHERE s.entry_id = x.entry_id AND x.tournament_id = $1 AND s.number >= $2`, edID, r.Number); err != nil {
				return fmt.Errorf("adding a round to %s %s: %w", slug, edition, err)
			}
		}
		r.Matches, err = insertBlitzMatches(ctx, tx, r.ID, r.Matches)
		return err
	})
	if err != nil {
		return BlitzRound{}, err
	}
	r.BestOf = 1
	return r, nil
}

// SetBlitzRoundMatches replaces a Swiss round's matches, checked as AddBlitzRound checks them, and a published
// round's as PublishBlitzRound does (ErrBlitzRoundIncomplete names who is left out). A match with a result stays
// as it is: the new matches must include it, else ErrBlitzMatchDecided names it. A knockout round is
// ErrBlitzKnockoutFixed.
func (a *AdminStore) SetBlitzRoundMatches(ctx context.Context, slug, edition string, roundID int64, matches []BlitzMatch) error {
	return a.inBlitzEdition(ctx, slug, edition, func(tx pgx.Tx, edID int64) error {
		kind, number, err := blitzRoundOf(ctx, tx, edID, roundID)
		if err != nil {
			return err
		}
		if kind == "knockout" {
			return ErrBlitzKnockoutFixed
		}
		var published bool
		if err := tx.QueryRow(ctx, "SELECT published_at IS NOT NULL FROM blitz_rounds WHERE round_id = $1", roundID).Scan(&published); err != nil {
			return fmt.Errorf("replacing round %d's matches: %w", roundID, err)
		}
		if err := checkBlitzMatches(ctx, tx, edID, roundID, number, kind, matches, published); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "SELECT match_id, entry_a, entry_b FROM blitz_matches WHERE round_id = $1 AND result IS NOT NULL ORDER BY match_id", roundID)
		if err != nil {
			return fmt.Errorf("replacing round %d's matches: %w", roundID, err)
		}
		decided, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (BlitzMatch, error) {
			var m BlitzMatch
			return m, row.Scan(&m.ID, &m.A, &m.B)
		})
		if err != nil {
			return fmt.Errorf("replacing round %d's matches: %w", roundID, err)
		}
		fresh, lost := freshMatches(matches, decided)
		if lost != nil {
			names, _, err := blitzEntrantsOf(ctx, tx, edID, 0)
			if err != nil {
				return err
			}
			return fmt.Errorf("%w: %s and %s", ErrBlitzMatchDecided, names[lost.A], names[*lost.B])
		}
		if _, err := tx.Exec(ctx, "DELETE FROM blitz_matches WHERE round_id = $1 AND result IS NULL", roundID); err != nil {
			return fmt.Errorf("replacing round %d's matches: %w", roundID, err)
		}
		_, err = insertBlitzMatches(ctx, tx, roundID, fresh)
		return err
	})
}

// PublishBlitzRound makes a round public: a Swiss round once every active entrant not skipping it is in it exactly
// once and no pair is a repeat; a knockout round as the bracket made it; either only while the site shows the
// tournament (ErrBlitzHidden). Its news is queued, with a deadline its games' threads, and the closing of threads of
// games it no longer has. Publishing again changes nothing.
func (a *AdminStore) PublishBlitzRound(ctx context.Context, slug, edition string, roundID int64) error {
	return a.inBlitzEdition(ctx, slug, edition, func(tx pgx.Tx, edID int64) error {
		kind, number, err := blitzRoundOf(ctx, tx, edID, roundID)
		if err != nil {
			return err
		}
		var shown bool
		if err := tx.QueryRow(ctx, "SELECT visible FROM series WHERE slug = $1", slug).Scan(&shown); err != nil {
			return fmt.Errorf("publishing round %d: %w", roundID, err)
		}
		if !shown {
			return ErrBlitzHidden
		}
		rows, err := tx.Query(ctx, "SELECT match_id, entry_a, entry_b, slot, seed_a, seed_b FROM blitz_matches WHERE round_id = $1 ORDER BY match_id", roundID)
		if err != nil {
			return fmt.Errorf("publishing round %d: %w", roundID, err)
		}
		matches, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (BlitzMatch, error) {
			var m BlitzMatch
			return m, row.Scan(&m.ID, &m.A, &m.B, &m.Slot, &m.SeedA, &m.SeedB)
		})
		if err != nil {
			return fmt.Errorf("publishing round %d: %w", roundID, err)
		}
		if err := checkBlitzMatches(ctx, tx, edID, roundID, number, kind, matches, true); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, "UPDATE blitz_rounds SET published_at = now() WHERE round_id = $1 AND published_at IS NULL", roundID)
		if err != nil {
			return fmt.Errorf("publishing round %d: %w", roundID, err)
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
		if err := queueRoundNews(ctx, tx, edID, roundID, number, matches); err != nil {
			return err
		}
		if err := queueRoundThreads(ctx, tx, roundID); err != nil {
			return err
		}
		return queueReplacedThreads(ctx, tx, roundID)
	})
}

// roundPairs is a round's games and byes in one order, whatever order they were made in: what a round's post is
// compared by.
func roundPairs(matches []BlitzMatch) string {
	pairs := make([]string, len(matches))
	for i, m := range matches {
		if m.B == nil {
			pairs[i] = fmt.Sprintf("bye %d", m.A)
			continue
		}
		pairs[i] = fmt.Sprintf("%d %d", min(m.A, *m.B), max(m.A, *m.B))
	}
	slices.Sort(pairs)
	return strings.Join(pairs, ", ")
}

// queueRoundNews queues the news of round number of edition edID, just published with matches, unless the round
// of that number was last posted with the same games.
func queueRoundNews(ctx context.Context, tx pgx.Tx, edID, roundID int64, number int, matches []BlitzMatch) error {
	if _, err := tx.Exec(ctx, `INSERT INTO notification_outbox (kind, round_id, round_pairs, created_at, next_at)
		SELECT 'blitz_round', $1, $2, now(), now()
		WHERE NOT EXISTS (SELECT 1 FROM blitz_round_posts WHERE tournament_id = $3 AND number = $4 AND pairs = $2)`,
		roundID, roundPairs(matches), edID, number); err != nil {
		return fmt.Errorf("queueing round %d's news: %w", roundID, err)
	}
	return nil
}

// DeleteBlitzRound removes the edition's latest round and its matches, published or not (a wrong pairing is
// replaced before anyone plays), or returns ErrBlitzRoundNotLast for an earlier one and ErrBlitzRoundPlayed
// for one with a result.
func (a *AdminStore) DeleteBlitzRound(ctx context.Context, slug, edition string, roundID int64) error {
	return a.inBlitzEdition(ctx, slug, edition, func(tx pgx.Tx, edID int64) error {
		if _, _, err := blitzRoundOf(ctx, tx, edID, roundID); err != nil {
			return err
		}
		var last int64
		if err := tx.QueryRow(ctx, "SELECT round_id FROM blitz_rounds WHERE tournament_id = $1 ORDER BY number DESC LIMIT 1", edID).Scan(&last); err != nil {
			return fmt.Errorf("deleting round %d: %w", roundID, err)
		}
		if last != roundID {
			return ErrBlitzRoundNotLast
		}
		var played bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM blitz_matches WHERE round_id = $1 AND result IS NOT NULL)", roundID).Scan(&played); err != nil {
			return fmt.Errorf("deleting round %d: %w", roundID, err)
		}
		if played {
			return ErrBlitzRoundPlayed
		}
		if _, err := tx.Exec(ctx, "DELETE FROM blitz_rounds WHERE round_id = $1", roundID); err != nil {
			return fmt.Errorf("deleting round %d: %w", roundID, err)
		}
		// The starting ranks are fixed with round 1, so they go with the last round.
		for _, q := range []string{
			"UPDATE blitz_entries SET starting_rank = NULL WHERE tournament_id = $1 AND NOT EXISTS (SELECT 1 FROM blitz_rounds WHERE tournament_id = $1)",
			"UPDATE blitz_editions SET ranks_fixed_by = NULL WHERE tournament_id = $1 AND NOT EXISTS (SELECT 1 FROM blitz_rounds WHERE tournament_id = $1)",
		} {
			if _, err := tx.Exec(ctx, q, edID); err != nil {
				return fmt.Errorf("deleting round %d: %w", roundID, err)
			}
		}
		return nil
	})
}

// ReplaceBlitzPlayer puts in, an active entrant not in the round, in the place of out, a player who dropped, in a
// knockout match without a result or a game, keeping out's slot and seed and dropping any proposal or choice of opponent. It returns ErrNoBlitzEdition, ErrNoBlitzRound,
// ErrNoBlitzMatch, ErrBlitzNotKnockout, ErrBlitzMatchDecided, ErrBlitzNotDropped, or ErrBadBlitzMatch naming
// whom it cannot take.
func (a *AdminStore) ReplaceBlitzPlayer(ctx context.Context, slug, edition string, roundID, matchID, out, in int64) error {
	return a.inBlitzEdition(ctx, slug, edition, func(tx pgx.Tx, edID int64) error {
		kind, _, err := blitzRoundOf(ctx, tx, edID, roundID)
		if err != nil {
			return err
		}
		if kind != "knockout" {
			return ErrBlitzNotKnockout
		}
		var m replaceable
		err = tx.QueryRow(ctx, `SELECT entry_a, entry_b, result, EXISTS (SELECT 1 FROM blitz_match_games g WHERE g.match_id = m.match_id)
			FROM blitz_matches m WHERE match_id = $1 AND round_id = $2 FOR UPDATE OF m`,
			matchID, roundID).Scan(&m.a, &m.b, &m.result, &m.played)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoBlitzMatch
		}
		if err != nil {
			return fmt.Errorf("replacing a player of match %d: %w", matchID, err)
		}
		var outStatus string
		if err := tx.QueryRow(ctx, "SELECT status FROM blitz_entries WHERE entry_id = $1", out).Scan(&outStatus); err != nil {
			return fmt.Errorf("replacing a player of match %d: %w", matchID, err)
		}
		if err := replacementRefusal(m, out, outStatus); err != nil {
			return err
		}
		var name string
		var takes bool
		err = tx.QueryRow(ctx, `
			SELECT m.tta_name, e.status = 'active' AND NOT EXISTS (SELECT 1 FROM blitz_matches x WHERE x.round_id = $3 AND (x.entry_a = $1 OR x.entry_b = $1))
			FROM blitz_entries e JOIN members m USING (member_id) WHERE e.entry_id = $1 AND e.tournament_id = $2`, in, edID, roundID).Scan(&name, &takes)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: entrant %d", ErrBadBlitzMatch, in)
		}
		if err != nil {
			return fmt.Errorf("replacing a player of match %d: %w", matchID, err)
		}
		if !takes {
			return fmt.Errorf("%w: %s", ErrBadBlitzMatch, name)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE blitz_matches SET entry_a = CASE WHEN entry_a = $2 THEN $3 ELSE entry_a END,
			                         entry_b = CASE WHEN entry_b = $2 THEN $3 ELSE entry_b END,
			                         proposed_by = NULL, chosen = NULL
			WHERE match_id = $1`, matchID, out, in); err != nil {
			return fmt.Errorf("replacing a player of match %d: %w", matchID, err)
		}
		if _, err := tx.Exec(ctx, "DELETE FROM blitz_match_times WHERE match_id = $1", matchID); err != nil {
			return fmt.Errorf("replacing a player of match %d: %w", matchID, err)
		}
		return nil
	})
}

// matchWithGames returns the match read as m with its games, the first game also as the match's own GameID and Game,
// every pointer its own copy (m's are reused for the next row).
func matchWithGames(m BlitzMatch, games []BlitzMatchGame) BlitzMatch {
	got := BlitzMatch{ID: m.ID, A: m.A, ThirdPlace: m.ThirdPlace, Result: m.Result, Ruling: m.Ruling, BestOf: m.BestOf, Games: games, Live: m.Live,
		AgreedTime: m.AgreedTime}
	if got.Games == nil {
		got.Games = []BlitzMatchGame{}
	}
	if m.B != nil {
		got.B = new(*m.B)
	}
	if m.Slot != nil {
		got.Slot, got.SeedA = new(*m.Slot), new(*m.SeedA)
	}
	if m.SeedB != nil {
		got.SeedB = new(*m.SeedB)
	}
	if m.Chosen != nil {
		got.Chosen = new(*m.Chosen)
	}
	if m.ProposedBy != nil {
		got.ProposedBy = new(*m.ProposedBy)
	}
	if m.DecidedAt != nil {
		got.DecidedAt = new(*m.DecidedAt)
	}
	if len(got.Games) > 0 && got.Games[0].Number == 1 {
		first := got.Games[0]
		got.GameID, got.Game = new(first.GameID), new(first.Game)
	}
	return got
}

// checkMatches refuses matches that name anyone but an entrant who plays the round (plays), or one twice; a
// Swiss round's pair that met in another round (met, by lower id first) and, when complete, a player left out; a
// knockout match without a slot and its players' seeds (a stepladder's bye has one player). names names entrants in the errors.
func checkMatches(matches []BlitzMatch, knockout, complete bool, names map[int64]string, plays map[int64]bool, met map[[2]int64]bool) error {
	who := func(id int64) string {
		if n, ok := names[id]; ok {
			return n
		}
		return fmt.Sprintf("entrant %d", id)
	}
	seen := map[int64]bool{}
	take := func(id int64) error {
		if !plays[id] {
			return fmt.Errorf("%w: %s", ErrBadBlitzMatch, who(id))
		}
		if seen[id] {
			return fmt.Errorf("%w: %s twice", ErrBadBlitzMatch, who(id))
		}
		seen[id] = true
		return nil
	}
	for _, m := range matches {
		if err := take(m.A); err != nil {
			return err
		}
		if knockout && (m.Slot == nil || m.SeedA == nil || (m.B == nil) != (m.SeedB == nil)) {
			return fmt.Errorf("%w: a knockout match needs a slot and its players' seeds: %s", ErrBadBlitzMatch, who(m.A))
		}
		if m.B == nil {
			continue
		}
		if err := take(*m.B); err != nil {
			return err
		}
		if !knockout && met[[2]int64{min(m.A, *m.B), max(m.A, *m.B)}] {
			return fmt.Errorf("%w: %s and %s", ErrBlitzRepeat, who(m.A), who(*m.B))
		}
	}
	if complete && !knockout {
		var missing []string
		for id, on := range plays {
			if on && !seen[id] {
				missing = append(missing, names[id])
			}
		}
		if len(missing) > 0 {
			slices.Sort(missing)
			return fmt.Errorf("%w: %s", ErrBlitzRoundIncomplete, strings.Join(missing, ", "))
		}
	}
	return nil
}

// freshMatches returns the matches given that are not already decided, to add; and a decided match the given
// matches leave out (nil when they keep every one), which may not be replaced.
func freshMatches(given, decided []BlitzMatch) (fresh []BlitzMatch, lost *BlitzMatch) {
	asked := map[[2]int64]bool{}
	for _, m := range given {
		asked[matchKey(m)] = true
	}
	kept := map[[2]int64]bool{}
	for i, m := range decided {
		if !asked[matchKey(m)] {
			return nil, &decided[i]
		}
		kept[matchKey(m)] = true
	}
	for _, m := range given {
		if !kept[matchKey(m)] {
			fresh = append(fresh, m)
		}
	}
	return fresh, nil
}

// replaceable is a knockout match a dropped player may be replaced in: its sides, result and whether it has a game.
type replaceable struct {
	a      int64
	b      *int64
	result *string
	played bool
}

// replacementRefusal refuses replacing out in m when m has a result or a game, out is not in it, or out (whose
// entry is outStatus) has not dropped.
func replacementRefusal(m replaceable, out int64, outStatus string) error {
	if m.result != nil || m.played {
		return ErrBlitzMatchDecided
	}
	if out != m.a && (m.b == nil || out != *m.b) {
		return fmt.Errorf("%w: the player replaced is not in the match", ErrBadBlitzMatch)
	}
	if outStatus != "dropped" {
		return ErrBlitzNotDropped
	}
	return nil
}
