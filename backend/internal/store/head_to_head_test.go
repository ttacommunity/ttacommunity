//go:build integration

package store

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func TestHeadToHeadCountsEachPairsRatedGames(t *testing.T) {
	pool := shared(t)
	b := build(pool, "head to head")
	run := publishedRun(t, pool)
	ann, bob, cat, dan := b.n("ann"), b.n("bob"), b.n("cat"), b.n("dan")
	addGame(t, pool, run, "2025-01-01", "Cup", Seat{ann, 9}, Seat{bob, 5}, Seat{cat, 3})
	addGame(t, pool, run, "2025-01-02", "Cup", Seat{bob, 9}, Seat{ann, 5})
	addGame(t, pool, run, "2025-01-03", "Cup", Seat{ann, 9}, Seat{bob, 5})
	addPlayers(t, pool, dan)
	r := NewRatingsReader(asReader(t, pool))

	tests := []struct {
		name   string
		format int
		want   []Pair
	}{
		{"every format", 0, []Pair{{bob, ann, 3, 1, 2, 0}, {bob, dan, 0, 0, 0, 0}, {ann, dan, 0, 0, 0, 0}}},
		{"duels", 2, []Pair{{bob, ann, 2, 1, 1, 0}, {bob, dan, 0, 0, 0, 0}, {ann, dan, 0, 0, 0, 0}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			names, got, err := r.HeadToHead(context.Background(), run, []string{bob, ann, dan}, tt.format)
			if err != nil || !slices.Equal(names, []string{bob, ann, dan}) || !slices.Equal(got, tt.want) {
				t.Errorf("HeadToHead = %q, %+v, %v; want %+v", names, got, err, tt.want)
			}
		})
	}
	if _, _, err := r.HeadToHead(context.Background(), run, []string{ann, b.n("nobody")}, 0); !errors.Is(err, ErrPlayerNotFound) {
		t.Errorf("HeadToHead with an unknown player: err = %v, want ErrPlayerNotFound", err)
	}
}
