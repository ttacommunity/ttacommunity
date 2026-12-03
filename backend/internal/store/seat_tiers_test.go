//go:build integration

// Tests of the seat analysis' skill tiers, which the database holds: which tier a table's average falls in, what
// the table refuses, and how the seat analysis reads them.
package store

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// tierRows reads seat_tiers, highest first.
func tierRows(t *testing.T, ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}) []SeatTierBand {
	t.Helper()
	rows, err := q.Query(ctx, "SELECT tier, min_rating FROM seat_tiers ORDER BY min_rating DESC NULLS LAST")
	if err != nil {
		t.Fatalf("reading seat_tiers: %v", err)
	}
	bands, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (SeatTierBand, error) {
		var b SeatTierBand
		return b, row.Scan(&b.Tier, &b.MinRating)
	})
	if err != nil {
		t.Fatalf("reading seat_tiers: %v", err)
	}
	return bands
}

func TestSeatCountsPutEachGameInTheTierFromItsLowestAverage(t *testing.T) {
	pool := shared(t)
	ctx := context.Background()
	b := build(pool, "seat tiers")
	run := publishedRun(t, pool)
	bands := tierRows(t, ctx, pool)
	if len(bands) < 2 || bands[len(bands)-1].MinRating != nil {
		t.Fatalf("seat_tiers = %+v, want tiers above a lowest one with no lowest rating", bands)
	}
	// A two-player game for each average: each tier's lowest, and just below it, in the tier below.
	want := map[string]int{}
	game := func(avg float64, tier string) {
		ann, bob := b.n(fmt.Sprintf("Ann %v", avg)), b.n(fmt.Sprintf("Bob %v", avg))
		addGame(t, pool, run, "2025-06-01", b.n("Cup"), Seat{ann, 9}, Seat{bob, 5})
		addHistoryWithRD(t, pool, run, "glicko2_daneo", 0, ann, "2025-05-01", avg+0.25, 30)
		addHistoryWithRD(t, pool, run, "glicko2_daneo", 0, bob, "2025-05-01", avg-0.25, 30)
		want[tier] += 2
	}
	for i, band := range bands[:len(bands)-1] {
		game(float64(*band.MinRating), band.Tier)
		game(float64(*band.MinRating)-0.01, bands[i+1].Tier)
	}
	if _, err := pool.Exec(ctx, "SELECT derive_seat_tier_stats($1)", run); err != nil {
		t.Fatalf("derive_seat_tier_stats(%d): %v", run, err)
	}

	rows, err := pool.Query(ctx, "SELECT tier, sum(seats)::int FROM seat_tier_stats WHERE run_id = $1 GROUP BY tier", run)
	if err != nil {
		t.Fatalf("reading run %d's seat counts: %v", run, err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowToStructByPos[struct {
		Tier  string
		Seats int
	}])
	if err != nil {
		t.Fatalf("reading run %d's seat counts: %v", run, err)
	}
	seats := map[string]int{}
	for _, g := range got {
		seats[g.Tier] = g.Seats
	}
	if !maps.Equal(seats, want) {
		t.Errorf("seats by tier = %v, want %v: a tier holds its lowest average, and below it is the tier below", seats, want)
	}
}

func TestSeatTiersRefuse(t *testing.T) {
	pool := shared(t)
	ctx := context.Background()
	run := publishedRun(t, pool)
	for _, tt := range []struct {
		name, sql string
		args      []any
		code      string
	}{
		{"a second lowest tier", "INSERT INTO seat_tiers (tier, name, icon) VALUES ('novice', 'Novice', '🐣')", nil, "23505"},
		{"two tiers from one rating", "INSERT INTO seat_tiers (tier, name, icon, min_rating) SELECT 'legend', 'Legend', '🌟', min_rating FROM seat_tiers WHERE min_rating IS NOT NULL LIMIT 1", nil, "23505"},
		{"a tier without an icon", "INSERT INTO seat_tiers (tier, name, icon, min_rating) VALUES ('legend', 'Legend', NULL, 99999)", nil, "23502"},
		{"seat counts for a tier there is none of", "INSERT INTO seat_tier_stats (run_id, tier, player_count, seat, place, seats, outright_wins, draws, win_shares) VALUES ($1, 'legend', 2, 1, 1, 1, 1, 0, 1)", []any{run}, "23503"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, tt.sql, tt.args...)
				if err == nil {
					return errors.New("accepted")
				}
				return err
			})
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != tt.code {
				t.Errorf("%s: err = %v, want SQLSTATE %s", tt.name, err, tt.code)
			}
		})
	}
}

func TestSeatAnalysisNamesEveryTierWithTheAveragesItHolds(t *testing.T) {
	pool := shared(t)
	ctx := context.Background()
	run := publishedRun(t, pool)
	r := NewRatingsReader(asReader(t, pool))
	want := tierRows(t, ctx, pool)

	got, err := r.SeatAnalysis(ctx, run, 0, "all")
	if err != nil {
		t.Fatalf("SeatAnalysis(all): %v", err)
	}
	if len(got.Tiers) != len(want) {
		t.Fatalf("SeatAnalysis(all) tiers = %+v, want every tier of %+v", got.Tiers, want)
	}
	var above *int
	for i, b := range got.Tiers {
		if b.Tier != want[i].Tier || b.Name == "" || b.Icon == "" || !samePtr(b.MinRating, want[i].MinRating) || !samePtr(b.BelowRating, above) {
			t.Errorf("tier %d = %+v, want %s with a name and icon, from %v to below %v", i, b, want[i].Tier, ptrText(want[i].MinRating), ptrText(above))
		}
		above = want[i].MinRating
	}
	if _, err := r.SeatAnalysis(ctx, run, 0, want[0].Tier); err != nil {
		t.Errorf("SeatAnalysis(%s) = %v, want an answer", want[0].Tier, err)
	}
}

func TestSeatAnalysisRefusesATierThereIsNoneOf(t *testing.T) {
	pool := shared(t)
	r := NewRatingsReader(asReader(t, pool))
	if _, err := r.SeatAnalysis(context.Background(), publishedRun(t, pool), 0, "legend"); !errors.Is(err, ErrUnknownTier) {
		t.Errorf("SeatAnalysis(legend) = %v, want ErrUnknownTier", err)
	}
}

func samePtr(a, b *int) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }

func ptrText(p *int) any {
	if p == nil {
		return "none"
	}
	return *p
}
