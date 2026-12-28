//go:build integration

package store

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

func TestASeasonsSortDatePlacesItInsteadOfItsFirstGame(t *testing.T) {
	pool := shared(t)
	run := publishedRun(t, pool)
	tests := []struct {
		name     string
		sortDate string // "" leaves it unset
		want     []string
	}{
		{"by their first games when none is set", "", []string{"1", "Play Off", "2"}},
		{"a sort date after a later season's first game", "2025-06-01", []string{"1", "2", "Play Off"}},
		{"a sort date before every first game", "2023-01-01", []string{"Play Off", "1", "2"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := build(pool, "sortdate")
			slug := b.n("wimbledon")
			addSampleGames(t, pool,
				game{b.n("Wimbledon 1 game"), slug, "1", "Stage 1", "group 1", 1, day("2024-03-01")},
				game{b.n("Wimbledon Play Off game"), slug, "Play Off", "Stage 1", "group 1", 1, day("2024-06-01")},
				game{b.n("Wimbledon 2 game"), slug, "2", "Stage 1", "group 1", 1, day("2025-03-01")})
			setShown(t, pool, slug, true)
			ctx := context.Background()
			if tt.sortDate != "" {
				d := day(tt.sortDate)
				if err := NewAdminStore(asAdminLogin(t, pool)).SetSeasonSortDate(ctx, slug, "Play Off", &d); err != nil {
					t.Fatalf("SetSeasonSortDate: %v", err)
				}
			}
			withOwnSpans(t, pool, run, b)

			got, err := NewRatingsReader(asReader(t, pool)).CatalogueTournament(ctx, run, slug)
			if err != nil {
				t.Fatalf("CatalogueTournament: %v", err)
			}
			var labels []string
			for _, s := range got.Seasons {
				labels = append(labels, s.Label)
			}
			if !slices.Equal(labels, tt.want) {
				t.Errorf("seasons = %q, want %q", labels, tt.want)
			}
		})
	}
}

func TestAdminSetsAndClearsOnlyItsSeasonsSortDate(t *testing.T) {
	pool := shared(t)
	b := build(pool, "sortdate")
	slug := b.n("wimbledon")
	addSampleGames(t, pool,
		game{b.n("Wimbledon 1 game"), slug, "1", "Stage 1", "group 1", 1, day("2024-03-01")},
		game{b.n("Wimbledon 2 game"), slug, "2", "Stage 1", "group 1", 1, day("2025-03-01")})
	ctx := context.Background()
	a := NewAdminStore(asAdminLogin(t, pool))
	shown := func(season string) string {
		t.Helper()
		got, err := a.Tournament(ctx, slug)
		if err != nil {
			t.Fatalf("Tournament: %v", err)
		}
		for _, se := range got.Seasons {
			if se.Label == season {
				return dayOrNone(se.SortDate) + " first " + dayOrNone(se.FirstGame)
			}
		}
		t.Fatalf("season %s not in admin's tournament", season)
		return ""
	}
	d := day("2025-06-01")
	if err := a.SetSeasonSortDate(ctx, slug, "1", &d); err != nil {
		t.Fatalf("setting: %v", err)
	}
	if got1, got2 := shown("1"), shown("2"); got1 != "2025-06-01 first 2024-03-01" || got2 != "none first 2025-03-01" {
		t.Errorf("after setting season 1: 1 = %s, 2 = %s, want 2025-06-01 and none, each with its first game", got1, got2)
	}
	if err := a.SetSeasonSortDate(ctx, slug, "1", nil); err != nil {
		t.Fatalf("clearing: %v", err)
	}
	if got := shown("1"); got != "none first 2024-03-01" {
		t.Errorf("after clearing season 1: %s, want none", got)
	}
	if err := a.SetSeasonSortDate(ctx, slug, "3", &d); !errors.Is(err, ErrNoTournament) {
		t.Errorf("a season that does not exist: err = %v, want ErrNoTournament", err)
	}
}

// dayOrNone is d as a date, or "none" for nil.
func dayOrNone(d *time.Time) string {
	if d == nil {
		return "none"
	}
	return d.Format(time.DateOnly)
}
