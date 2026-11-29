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
}

// WinChanceInputs returns run's win-chance inputs for format and model, ErrRunNotFound when run is not published,
// or ErrNoWinChance when the run recorded none.
func (r *RatingsReader) WinChanceInputs(ctx context.Context, run int64, model string, format int) (WinChanceInputs, error) {
	if err := r.requirePublished(ctx, run); err != nil {
		return WinChanceInputs{}, err
	}
	var in WinChanceInputs
	err := r.pool.QueryRow(ctx, `
		SELECT s.seat_offsets, e.exponents
		FROM winchance_seats s
		LEFT JOIN winchance_exponents e ON e.run_id = s.run_id AND e.player_count = s.player_count AND e.model_type = $3
		WHERE s.run_id = $1 AND s.player_count = $2`, run, format, model).Scan(&in.SeatOffsets, &in.Exponents)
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
