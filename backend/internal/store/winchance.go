// Win-chance inputs: the seat offsets and per-place exponents a run's engine fitted for a format and model.
package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// ErrNoWinChance is returned for a published run whose engine recorded no win-chance inputs for a format or model.
var ErrNoWinChance = errors.New("this run has no win chances: it was computed before they were added")

// WinChanceInputs are what a run's win chances for one format and model are computed from: each seat's offset and,
// for 3 and 4 players, each place's exponent but the last's, in Glicko-2 units. Exponents is nil for 2 players.
type WinChanceInputs struct {
	SeatOffsets []float64
	Exponents   []float64
	FormBeta    float64
	FormK       float64
}

// WinChanceInputs returns run's win-chance inputs for format and model, ErrRunNotFound when run is not published,
// or ErrNoWinChance when the run recorded none.
func (r *RatingsReader) WinChanceInputs(ctx context.Context, run int64, model string, format int) (WinChanceInputs, error) {
	if err := r.requirePublished(ctx, run); err != nil {
		return WinChanceInputs{}, err
	}
	var in WinChanceInputs
	err := r.pool.QueryRow(ctx, `
		SELECT s.seat_offsets, e.exponents, coalesce(fp.beta, 0), coalesce(fp.k, 10)
		FROM winchance_seats s
		LEFT JOIN winchance_exponents e ON e.run_id = s.run_id AND e.player_count = s.player_count AND e.model_type = $3
		LEFT JOIN winchance_form_params fp ON fp.run_id = s.run_id AND fp.player_count = s.player_count AND fp.model_type = $3
		WHERE s.run_id = $1 AND s.player_count = $2`, run, format, model).Scan(&in.SeatOffsets, &in.Exponents, &in.FormBeta, &in.FormK)
	if errors.Is(err, pgx.ErrNoRows) {
		return WinChanceInputs{}, ErrNoWinChance
	}
	if err != nil {
		return WinChanceInputs{}, fmt.Errorf("reading run %d's win-chance inputs: %w", run, err)
	}
	if format > 2 && in.Exponents == nil {
		return WinChanceInputs{}, ErrNoWinChance
	}
	return in, nil
}

// SharedGames summarizes played games where all selected players appeared together.
type SharedGames struct {
	FormatGames int
	TotalGames  int
	Players     []SharedPlayerStats
}

// SharedPlayerStats holds one player's place counts in FormatGames shared games.
type SharedPlayerStats struct {
	Name   string
	Games  int
	Places []int
}

// SharedGames returns the actual rated-game counts and per-place finishes where all named
// players met, in the same order as names.
func (r *RatingsReader) SharedGames(ctx context.Context, run int64, names []string) (SharedGames, error) {
	n := len(names)
	out := SharedGames{Players: make([]SharedPlayerStats, n)}
	if n < 2 || n > 4 {
		return out, nil
	}
	ids := make([]int64, n)
	for i, name := range names {
		who, err := r.resolve(ctx, run, name)
		if err != nil {
			return SharedGames{}, err
		}
		ids[i] = who.ID
		out.Players[i] = SharedPlayerStats{
			Name:   who.Name,
			Places: make([]int, n),
		}
	}

	rows, err := r.pool.Query(ctx, `
		WITH target AS (
			SELECT player_id, ord::int AS idx
			FROM unnest($1::bigint[]) WITH ORDINALITY AS t(player_id, ord)
		),
		shared AS (
			SELECT s.game_id
			FROM seats s
			JOIN target t ON t.player_id = s.player_id
			JOIN games g ON g.game_id = s.game_id AND g.state = 'played'
			WHERE EXISTS (SELECT 1 FROM pairwise_matches pm WHERE pm.run_id = $3 AND pm.match_id = s.game_id)
			GROUP BY s.game_id
			HAVING count(DISTINCT s.player_id) = $2
		),
		sized AS (
			SELECT sh.game_id,
				(SELECT count(*)::int FROM seats c WHERE c.game_id = sh.game_id) AS table_size
			FROM shared sh
		)
		SELECT sz.game_id, sz.table_size, t.idx, s.place
		FROM sized sz
		JOIN seats s ON s.game_id = sz.game_id
		JOIN target t ON t.player_id = s.player_id`, ids, n, run)
	if err != nil {
		return SharedGames{}, fmt.Errorf("reading shared games in run %d: %w", run, err)
	}
	seenAll := map[int64]bool{}
	seenFormat := map[int64]bool{}
	var gameID int64
	var tableSize, idx, place int
	_, err = pgx.ForEachRow(rows, []any{&gameID, &tableSize, &idx, &place}, func() error {
		seenAll[gameID] = true
		if tableSize != n || idx < 1 || idx > n {
			return nil
		}
		seenFormat[gameID] = true
		p := &out.Players[idx-1]
		p.Games++
		if place >= 1 && place <= n {
			p.Places[place-1]++
		}
		return nil
	})
	if err != nil {
		return SharedGames{}, fmt.Errorf("reading shared games in run %d: %w", run, err)
	}
	out.TotalGames = len(seenAll)
	out.FormatGames = len(seenFormat)
	return out, nil
}

// PairwiseRecord summarizes all played games where players[A] and players[B] met.
type PairwiseRecord struct {
	A, B   int
	Games  int
	ScoreA float64
}

// PairwiseRecords returns rated head-to-head records for every pair among names.
func (r *RatingsReader) PairwiseRecords(ctx context.Context, run int64, names []string) ([]PairwiseRecord, error) {
	n := len(names)
	if n < 2 || n > 4 {
		return nil, nil
	}
	ids := make([]int64, n)
	for i, name := range names {
		who, err := r.resolve(ctx, run, name)
		if err != nil {
			return nil, err
		}
		ids[i] = who.ID
	}
	rows, err := r.pool.Query(ctx, `
		WITH target AS (
			SELECT player_id, ord::int AS idx
			FROM unnest($2::bigint[]) WITH ORDINALITY AS t(player_id, ord)
		)
		SELECT t1.idx - 1, t2.idx - 1, count(*)::int,
			sum(CASE WHEN pm.player_a = t1.player_id THEN pm.outcome_a ELSE 1.0 - pm.outcome_a END)::double precision
		FROM target t1
		JOIN target t2 ON t1.idx < t2.idx
		JOIN pairwise_matches pm ON pm.run_id = $1 AND pm.player_count = $3
			AND ((pm.player_a = t1.player_id AND pm.player_b = t2.player_id)
			  OR (pm.player_a = t2.player_id AND pm.player_b = t1.player_id))
		GROUP BY t1.idx, t2.idx
		ORDER BY t1.idx, t2.idx`, run, ids, n)
	if err != nil {
		return nil, fmt.Errorf("reading pairwise records in run %d: %w", run, err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (PairwiseRecord, error) {
		var rec PairwiseRecord
		err := row.Scan(&rec.A, &rec.B, &rec.Games, &rec.ScoreA)
		return rec, err
	})
}

// PlayerForm is one player's 60-day exponentially decayed residual sum and weight.
type PlayerForm struct {
	Sum    float64
	Weight float64
}

// PlayerForms returns each named player's 60-day recent form in run, model and format, in the same order as names.
func (r *RatingsReader) PlayerForms(ctx context.Context, run int64, model string, format int, names []string) ([]PlayerForm, error) {
	n := len(names)
	out := make([]PlayerForm, n)
	if n < 2 || n > 4 {
		return out, nil
	}
	ids := make([]int64, n)
	for i, name := range names {
		who, err := r.resolve(ctx, run, name)
		if err != nil {
			return nil, err
		}
		ids[i] = who.ID
	}
	rows, err := r.pool.Query(ctx, `
		SELECT t.idx - 1, f.form_sum, f.form_weight
		FROM unnest($4::bigint[]) WITH ORDINALITY AS t(player_id, idx)
		JOIN player_winchance_form f ON f.run_id = $1 AND f.model_type = $2 AND f.player_count = $3 AND f.player_id = t.player_id`,
		run, model, format, ids)
	if err != nil {
		return nil, fmt.Errorf("reading player forms in run %d: %w", run, err)
	}
	var idx int
	var sum, weight float64
	_, err = pgx.ForEachRow(rows, []any{&idx, &sum, &weight}, func() error {
		if idx >= 0 && idx < n {
			out[idx] = PlayerForm{Sum: sum, Weight: weight}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("reading player forms in run %d: %w", run, err)
	}
	return out, nil
}
