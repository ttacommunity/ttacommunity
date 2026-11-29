//go:build integration

package store

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// withWinChance records run's seat offsets for 2 and 3 players and Glicko-D's 3-player exponents, as the engine does.
func withWinChance(t *testing.T, pool *pgxpool.Pool, run int64) {
	t.Helper()
	for _, q := range []string{
		"INSERT INTO winchance_seats VALUES ($1, 2, '{0.04,-0.04}'), ($1, 3, '{0.02,0.01,-0.03}')",
		`INSERT INTO winchance_exponents (run_id, model_type, player_count, form, exponents, fit_games, held_out_games)
			VALUES ($1, 'glicko2_daneo', 3, 'free', '{1.2,0.77}', 900, 270)`,
	} {
		if _, err := pool.Exec(context.Background(), q, run); err != nil {
			t.Fatalf("recording run %d's win-chance inputs: %v", run, err)
		}
	}
}

func TestWinChanceInputsReadTheRunsSeatOffsetsAndExponents(t *testing.T) {
	pool := migrated(t)
	run := publishedRun(t, pool)
	withWinChance(t, pool, run)
	r := NewRatingsReader(asReader(t, pool))
	tests := []struct {
		name               string
		model              string
		format             int
		offsets, exponents []float64
	}{
		{name: "3 players", model: "glicko2_daneo", format: 3, offsets: []float64{0.02, 0.01, -0.03}, exponents: []float64{1.2, 0.77}},
		{name: "2 players have no exponents", model: "glicko2_daneo", format: 2, offsets: []float64{0.04, -0.04}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := r.WinChanceInputs(context.Background(), run, tt.model, tt.format)
			if err != nil {
				t.Fatalf("WinChanceInputs(%s, %d): %v", tt.model, tt.format, err)
			}
			if !slices.Equal(got.SeatOffsets, tt.offsets) || !slices.Equal(got.Exponents, tt.exponents) {
				t.Errorf("WinChanceInputs(%s, %d) = %v, %v, want %v, %v", tt.model, tt.format, got.SeatOffsets, got.Exponents, tt.offsets, tt.exponents)
			}
		})
	}
}

func TestWinChanceInputsRefuseARunWithoutThem(t *testing.T) {
	pool := migrated(t)
	fitted := publishedRun(t, pool)
	withWinChance(t, pool, fitted)
	unfitted := publishedRun(t, pool)
	unpublished := addRun(t, pool, "complete", time.Time{})
	withWinChance(t, pool, unpublished)
	r := NewRatingsReader(asReader(t, pool))
	tests := []struct {
		name   string
		run    int64
		model  string
		format int
		want   error
	}{
		{name: "a run from before the fit", run: unfitted, model: "glicko2_daneo", format: 2, want: ErrNoWinChance},
		{name: "a format without exponents", run: fitted, model: "glicko2_daneo", format: 4, want: ErrNoWinChance},
		{name: "a model without exponents", run: fitted, model: "glicko2_daneo_softer", format: 3, want: ErrNoWinChance},
		{name: "an unpublished run", run: unpublished, model: "glicko2_daneo", format: 3, want: ErrRunNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := r.WinChanceInputs(context.Background(), tt.run, tt.model, tt.format)
			if !errors.Is(err, tt.want) {
				t.Errorf("WinChanceInputs(%d, %s, %d) error = %v, want %v", tt.run, tt.model, tt.format, err, tt.want)
			}
		})
	}
}

func TestMigration111sDownTakesTheWinChanceTablesAwayAndUpGivesEveryRunAPartition(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	var run int64
	if err := pool.QueryRow(ctx, "INSERT INTO rating_runs (engine_version, input_fingerprint) VALUES ('v1', 'f1') RETURNING run_id").Scan(&run); err != nil {
		t.Fatalf("adding a run: %v", err)
	}
	tables := []string{"winchance_seats", "winchance_exponents"}
	migrateTo(t, pool, 110, true)
	for _, table := range tables {
		if got := rowsOf(t, pool, "SELECT coalesce(to_regclass('"+table+"')::text, 'none')"); !slices.Equal(got, []string{"none"}) {
			t.Errorf("at 110, %s = %q, want none", table, got)
		}
	}
	migrateTo(t, pool, 111, false)
	for _, table := range tables {
		got := rowsOf(t, pool, `SELECT c.relname FROM pg_inherits i JOIN pg_class c ON c.oid = i.inhrelid
			WHERE i.inhparent = to_regclass('`+table+`') ORDER BY 1`)
		if want := []string{table + "_run" + strconv.FormatInt(run, 10)}; !slices.Equal(got, want) {
			t.Errorf("up again: %s partitions %q, want %q", table, got, want)
		}
	}
}
