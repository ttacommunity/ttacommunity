//go:build integration

package store

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// withMonthOfGames adds a run whose last game is 2026-11-03, ratings before and in the month, and games: a duel in
// the month, a trio in it with cy timing out, a duel before the month, and a duel with a player rated only since.
func withMonthOfGames(t *testing.T) (*RatingsReader, *pgxpool.Pool, int64, built) {
	t.Helper()
	pool := shared(t)
	b := build(pool, "upsets")
	ctx := context.Background()
	run := publishedRun(t, pool)
	if _, err := pool.Exec(ctx, "UPDATE rating_runs SET last_game = '2026-11-03' WHERE run_id = $1", run); err != nil {
		t.Fatalf("setting the run's last game: %v", err)
	}
	addPlayers(t, pool, b.n("ann"), b.n("bob"), b.n("cy"), b.n("dee"))
	addGame(t, pool, run, "2026-10-20", b.n("Duel"), Seat{b.n("bob"), 9}, Seat{b.n("ann"), 5})
	addGame(t, pool, run, "2026-11-02", b.n("Trio"), Seat{b.n("bob"), 9}, Seat{b.n("ann"), 5}, Seat{b.n("cy"), 1})
	setOutcome(t, pool, b.n("Trio"), b.n("cy"), "timed_out")
	addGame(t, pool, run, "2026-10-01", b.n("Old duel"), Seat{b.n("bob"), 9}, Seat{b.n("ann"), 5})
	addGame(t, pool, run, "2026-10-25", b.n("Newcomer"), Seat{b.n("dee"), 9}, Seat{b.n("ann"), 5})
	for _, h := range []struct {
		format       int
		name, period string
		rating, rd   float64
	}{
		{2, b.n("ann"), "2026-09-30", 1900, 50}, {2, b.n("bob"), "2026-09-30", 1500, 80},
		{2, b.n("ann"), "2026-10-31", 1850, 49}, {2, b.n("bob"), "2026-10-31", 1560, 79}, {2, b.n("dee"), "2026-10-31", 1700, 200},
		{3, b.n("ann"), "2026-10-31", 1800, 60}, {3, b.n("bob"), "2026-10-31", 1600, 70}, {3, b.n("cy"), "2026-10-31", 1700, 90},
	} {
		addHistoryWithRD(t, pool, run, "glicko2_daneo", h.format, h.name, h.period, h.rating, h.rd)
	}
	addHistoryWithRD(t, pool, run, "glicko2_std", 2, b.n("ann"), "2026-09-30", 1000, 50)
	return NewRatingsReader(asReader(t, pool)), pool, run, b
}

// pairsOf writes each pair as "game name-other rating/rd vs rating/rd score timed-out".
func pairsOf(pairs []UpsetPair) []string {
	var got []string
	for _, p := range pairs {
		got = append(got, fmt.Sprintf("%s %s-%s %.0f/%.0f vs %.0f/%.0f %.1f %v", p.Tournament, p.Name, p.Other,
			p.Rating, p.RD, p.OtherRating, p.OtherRD, p.Score, p.TimedOut))
	}
	slices.Sort(got)
	return got
}

func TestAMonthsPlayedCountsItsRatedGamesAndPlayers(t *testing.T) {
	r, pool, run, b := withMonthOfGames(t)
	addGame(t, pool, run, "2026-10-31", b.n("Unrated"), Seat{b.n("cy"), 9}, Seat{b.n("ann"), 5})
	exec(t, pool, "making a game unrated", `UPDATE pairwise_matches SET glicko_eligible = false WHERE run_id = $1 AND date = '2026-10-31'`, run)
	games, players, err := r.MonthPlayed(context.Background(), run, day("2026-10-01"), day("2026-10-31"))
	if err != nil || games != 3 || players != 3 {
		t.Errorf("MonthPlayed(October) = %d games, %d players, %v; want 3 rated games by ann, bob and dee", games, players, err)
	}
	if games, players, err = r.MonthPlayed(context.Background(), run, day("2026-11-01"), day("2026-11-30")); err != nil || games != 1 || players != 3 {
		t.Errorf("MonthPlayed(November) = %d games, %d players, %v; want the trio once, by its 3", games, players, err)
	}
}
