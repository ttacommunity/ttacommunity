package store

import (
	"testing"
	"time"
)

// BenchmarkComputeCardElo1000Games times card Elo over 1,000 two-player games, 8 leaders among them. Run it by hand:
// go test -run '^$' -bench ComputeCardElo ./internal/store
func BenchmarkComputeCardElo1000Games(b *testing.B) {
	d := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	ratings := synthRatings([]int64{1, 2}, 2, "2026-06-01", nil)
	leaders := []string{"moses", "homer", "aristotle", "cleopatra", "boudica", "hammurabi", "julius_caesar", "alexander_the_great"}
	var seats []cardStatsSeatRow
	for i := 1; i <= 1000; i++ {
		l1 := leaders[i%len(leaders)]
		l2 := leaders[(i*3+1)%len(leaders)]
		p1, p2 := 1, 2
		if i%3 == 0 {
			p1, p2 = 2, 1
		}
		seats = append(seats, make2PGame(int64(i), d, 1, 2, p1, p2, []string{l1}, nil, []string{l2}, nil)...)
	}
	for b.Loop() {
		if computeCardElo(CardStatsFilter{}, seats, ratings, nil) == nil {
			b.Fatal("expected estimates, got nil")
		}
	}
}
