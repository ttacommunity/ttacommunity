// Unit tests of who goes first in a blitz game made on CGE, and of how CGE's finished game becomes a match's game:
// no database.
package store

import (
	"math/rand/v2"
	"testing"
	"time"

	"ttacommunity/backend/internal/cge"
)

func TestGameTwoSwapsWhoWentFirstInGameOne(t *testing.T) {
	tests := []struct {
		name         string
		firstOfGame1 string
		want         string
	}{
		{"a went first in game 1", "a", "b"},
		{"b went first in game 1", "b", "a"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for seed := range uint64(20) {
				if got := blitzFirst(2, tt.firstOfGame1, rand.New(rand.NewPCG(seed, seed))); got != tt.want {
					t.Fatalf("blitzFirst(2, %q) = %q, want %q", tt.firstOfGame1, got, tt.want)
				}
			}
		})
	}
}

func TestGamesOneAndThreeGoFirstByLot(t *testing.T) {
	tests := []struct {
		name         string
		number       int
		firstOfGame1 string
	}{
		{"game 1", 1, ""},
		{"game 3", 3, "a"},
		{"game 2 when game 1 does not say", 2, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rng := rand.New(rand.NewPCG(1, 2))
			seen := map[string]bool{}
			for range 50 {
				seen[blitzFirst(tt.number, tt.firstOfGame1, rng)] = true
			}
			if !seen["a"] || !seen["b"] {
				t.Errorf("blitzFirst(%d, %q) over 50 lots = %v, want both a and b", tt.number, tt.firstOfGame1, seen)
			}
		})
	}
}

func TestAFinishedCGEGameBecomesTheMatchsGame(t *testing.T) {
	done := time.Date(2026, 12, 26, 3, 0, 0, 0, time.UTC)
	result := func(s string) *string { return &s }
	score := func(n int) *int { return &n }
	seats := []cge.ManagedGamePlayer{
		{Seat: 1, Result: result("finished"), Score: score(150)},
		{Seat: 2, Result: result("resigned"), Score: score(-9)},
	}
	tests := []struct {
		name  string
		first string
		wantA BlitzSide
		wantB BlitzSide
	}{
		{"a in seat 1", "a", BlitzSide{Culture: 150, Outcome: "finished", Turn: 1}, BlitzSide{Culture: 0, Outcome: "resigned", Turn: 2}},
		{"b in seat 1", "b", BlitzSide{Culture: 0, Outcome: "resigned", Turn: 2}, BlitzSide{Culture: 150, Outcome: "finished", Turn: 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := blitzGameOf(cge.ManagedGame{Code: "KALOBE", State: "finished", FinishedAt: &done, Players: seats}, tt.first)
			if !ok || got.A != tt.wantA || got.B != tt.wantB || got.ShareCode != "KALOBE" || !got.Finished.Equal(done) {
				t.Errorf("blitzGameOf = %+v, %v; want A %+v, B %+v, code KALOBE, finished %v", got, ok, tt.wantA, tt.wantB, done)
			}
		})
	}
}

func TestACGEGameWithoutEachPlayersResultIsNotRecorded(t *testing.T) {
	done := time.Date(2026, 12, 26, 3, 0, 0, 0, time.UTC)
	finished := "finished"
	score := 150
	seat1 := cge.ManagedGamePlayer{Seat: 1, Result: &finished, Score: &score}
	tests := []struct {
		name string
		g    cge.ManagedGame
	}{
		{"one player", cge.ManagedGame{FinishedAt: &done, Players: []cge.ManagedGamePlayer{seat1}}},
		{"a player without a result", cge.ManagedGame{FinishedAt: &done, Players: []cge.ManagedGamePlayer{seat1, {Seat: 2}}}},
		{"no finish time", cge.ManagedGame{Players: []cge.ManagedGamePlayer{seat1, {Seat: 2, Result: &finished, Score: &score}}}},
		{"two in one seat", cge.ManagedGame{FinishedAt: &done, Players: []cge.ManagedGamePlayer{seat1, seat1}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, ok := blitzGameOf(tt.g, "a"); ok {
				t.Errorf("blitzGameOf = %+v, true; want false", got)
			}
		})
	}
}
