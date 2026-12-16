//go:build integration

package store

import (
	"context"
	"testing"
)

func TestPlayerSeatsCountsTheGamesRatedUnratedOrBoth(t *testing.T) {
	pool := shared(t)
	b := build(pool, "seats")
	ctx := context.Background()
	run := publishedRun(t, pool)
	addGame(t, pool, run, "2025-01-01", "Cup", Seat{b.n("ann"), 9}, Seat{b.n("bob"), 5})
	addGame(t, pool, 0, "2025-01-02", "Friendly", Seat{b.n("ann"), 3}, Seat{b.n("bob"), 7})
	exec(t, pool, "adding the run's seat stats", `
		INSERT INTO player_seat_stats (run_id, player_id, player_count, seat, games, culture_games, wins, draws, avg_culture, p1, p2, p3, p4)
		VALUES ($1, $2, 2, 1, 5, 5, 5, 0, 9, 5, 0, 0, 0)`, run, playerID(t, pool, b.n("ann")))
	r := NewRatingsReader(asReader(t, pool))

	tests := []struct {
		name           string
		rated, unrated bool
		games, wins    int
	}{
		{name: "rated only: the run's stats", rated: true, games: 5, wins: 5},
		{name: "unrated only: the games the run did not rate", unrated: true, games: 1, wins: 0},
		{name: "both: every played game", rated: true, unrated: true, games: 2, wins: 1},
		{name: "neither: no games", games: 0, wins: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := r.PlayerSeats(ctx, run, b.n("ann"), tt.rated, tt.unrated)
			if err != nil {
				t.Fatalf("PlayerSeats(rated %v, unrated %v): %v", tt.rated, tt.unrated, err)
			}
			if got.Overall.TotalGames != tt.games || got.Overall.TotalWins != tt.wins {
				t.Errorf("PlayerSeats(rated %v, unrated %v) = %d games, %d wins; want %d, %d",
					tt.rated, tt.unrated, got.Overall.TotalGames, got.Overall.TotalWins, tt.games, tt.wins)
			}
		})
	}
}

func TestSeatStatsAverageCultureOnlyOverFullGames(t *testing.T) {
	pool := shared(t)
	b := build(pool, "seat culture")
	ctx := context.Background()
	run := publishedRun(t, pool)
	ann, bob := b.n("ann"), b.n("bob")
	addGame(t, pool, run, "2025-01-01", "Cup", Seat{ann, 9}, Seat{bob, 5})
	placings := addGame(t, pool, run, "2025-01-02", "Old cup", Seat{ann, 2}, Seat{bob, 1})
	exec(t, pool, "recording only the placings", "UPDATE seats SET outcome = 'placing_only', culture = 0 WHERE game_id = $1", placings)
	early := addGame(t, pool, run, "2025-01-03", "Cup", Seat{ann, 50}, Seat{bob, 0})
	exec(t, pool, "recording how the games ended", `UPDATE seats SET outcome = CASE WHEN game_id = $1 AND player_id = $2 THEN 'resigned' ELSE 'finished' END
		WHERE outcome IS NULL AND game_id IN (SELECT game_id FROM seats WHERE player_id = $3)`, early, playerID(t, pool, bob), playerID(t, pool, ann))
	exec(t, pool, "deriving the run's seat stats", "SELECT derive_player_seat_stats($1)", run)
	r := NewRatingsReader(asReader(t, pool))

	for _, tt := range []struct {
		name           string
		rated, unrated bool
	}{
		{name: "the run's stats, as derived", rated: true},
		{name: "every game, counted on asking", rated: true, unrated: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := r.PlayerSeats(ctx, run, ann, tt.rated, tt.unrated)
			if err != nil {
				t.Fatalf("PlayerSeats: %v", err)
			}
			seat := got.Groups[0].Seats[0]
			if seat.Games != 3 || seat.AvgCulture == nil || *seat.AvgCulture != 9 {
				t.Errorf("seat 1 = %d games, culture %s; want 3 games, culture 9 from the one full game", seat.Games, cultureText(seat.AvgCulture))
			}
		})
	}
}
