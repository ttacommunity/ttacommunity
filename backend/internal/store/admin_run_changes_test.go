//go:build integration

package store

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// twoRuns adds two complete runs that are never published: the one compared against, then the one compared.
func twoRuns(t *testing.T, pool *pgxpool.Pool) (before, after int64) {
	t.Helper()
	return addRun(t, pool, "complete", time.Time{}), addRun(t, pool, "complete", time.Time{})
}

// setRunGames records how many games a run rated, in all formats and in the formats given (player count to games).
func setRunGames(t *testing.T, pool *pgxpool.Pool, run int64, games int, formats map[int]int) {
	t.Helper()
	exec(t, pool, "setting a run's games", "UPDATE rating_runs SET games = $2 WHERE run_id = $1", run, games)
	for format, n := range formats {
		exec(t, pool, "adding a format's games", "INSERT INTO run_format_counts (run_id, player_count, games, pairs) VALUES ($1, $2, $3, $3)", run, format, n)
	}
}

func TestRunChangesFindEachSectionsDifferenceAndNoOther(t *testing.T) {
	pool := shared(t)
	tests := []struct {
		name    string
		differ  func(t *testing.T, before, after int64, name func(string) string)
		section string
		want    []RunChange
	}{
		{
			name: "a format's games",
			differ: func(t *testing.T, before, after int64, _ func(string) string) {
				setRunGames(t, pool, before, 30, map[int]int{2: 10, 3: 20})
				setRunGames(t, pool, after, 30, map[int]int{2: 10, 3: 21})
			},
			section: "counts",
			want:    []RunChange{{Where: "3-Player", What: "games", Before: ptr("20"), After: ptr("21")}},
		},
		{
			name: "the games of all formats",
			differ: func(t *testing.T, before, after int64, _ func(string) string) {
				setRunGames(t, pool, before, 30, nil)
				setRunGames(t, pool, after, 31, nil)
			},
			section: "counts",
			want:    []RunChange{{Where: "All Formats", What: "games", Before: ptr("30"), After: ptr("31")}},
		},
		{
			name: "a format's players, and one rated in a format only one run has",
			differ: func(t *testing.T, before, after int64, name func(string) string) {
				ensurePlayers(t, pool, name("Ann"), name("Bea"))
				addRating(t, pool, before, changesModel, 2, name("Ann"), nil, 1500)
				addRating(t, pool, after, changesModel, 2, name("Ann"), nil, 1500)
				addRating(t, pool, after, changesModel, 2, name("Bea"), nil, 1500)
				addRating(t, pool, after, changesModel, 4, name("Bea"), nil, 1500)
			},
			section: "counts",
			want: []RunChange{
				{Where: "2-Player (Duel)", What: "players", Before: ptr("1"), After: ptr("2")},
				{Where: "4-Player", What: "players", After: ptr("1")},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before, after := twoRuns(t, pool)
			tt.differ(t, before, after, names())
			c, err := NewAdminStore(asAdminLogin(t, pool)).RunChanges(context.Background(), after, before)
			if err != nil {
				t.Fatalf("RunChanges(%d, %d): %v", after, before, err)
			}
			found := false
			for _, s := range c.Sections {
				if s.Section != tt.section {
					if s.Total != 0 || len(s.Rows) != 0 {
						t.Errorf("section %s = %d changes %+v, want none", s.Section, s.Total, s.Rows)
					}
					continue
				}
				found = true
				if s.Total != len(tt.want) || !sameChanges(s.Rows, tt.want) {
					t.Errorf("section %s = %d changes %s, want %s", s.Section, s.Total, showChanges(s.Rows), showChanges(tt.want))
				}
			}
			if !found {
				t.Errorf("sections %+v have no %s", c.Sections, tt.section)
			}
		})
	}
}

func TestARunComparedWithItselfChangesNothing(t *testing.T) {
	pool := shared(t)
	name := names()
	run := addRun(t, pool, "complete", time.Time{})
	setRunGames(t, pool, run, 30, map[int]int{2: 10, 3: 20})
	ensurePlayers(t, pool, name("Ann"))
	addRating(t, pool, run, changesModel, 0, name("Ann"), nil, 1500)
	addRating(t, pool, run, changesModel, 2, name("Ann"), nil, 1500)

	c, err := NewAdminStore(asAdminLogin(t, pool)).RunChanges(context.Background(), run, run)
	if err != nil {
		t.Fatalf("RunChanges(%d, %d): %v", run, run, err)
	}
	if c.New != 0 || c.Gone != 0 || c.Moved1 != 0 || len(c.Biggest) != 0 {
		t.Errorf("ratings: %d new, %d gone, %d moved, biggest %+v, want no change", c.New, c.Gone, c.Moved1, c.Biggest)
	}
	if len(c.Sections) == 0 {
		t.Fatal("no sections, want every section with no changes")
	}
	for _, s := range c.Sections {
		if s.Total != 0 || len(s.Rows) != 0 {
			t.Errorf("section %s = %d changes %s, want none", s.Section, s.Total, showChanges(s.Rows))
		}
	}
}

func sameChanges(got, want []RunChange) bool {
	return showChanges(got) == showChanges(want)
}

// showChanges writes changes out to compare and report, a missing value as "none".
func showChanges(cs []RunChange) string {
	value := func(v *string) string {
		if v == nil {
			return "none"
		}
		return *v
	}
	s := ""
	for _, c := range cs {
		s += "[" + c.Player + " | " + c.Where + " | " + c.What + " | " + value(c.Before) + " -> " + value(c.After) + "] "
	}
	return s
}
