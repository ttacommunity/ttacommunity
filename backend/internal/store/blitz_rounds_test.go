//go:build integration

package store

import (
	"context"
	"fmt"
	"testing"
)

// blitzWithEntrants is blitzFixture with Ann, Bob, Cy and Dee entered in us_open 2026, returning their ids.
func blitzWithEntrants(t *testing.T) (*AdminStore, *RatingsReader, []int64, built) {
	t.Helper()
	pool, a, b := blitzFixture(t)
	ids, err := a.AddBlitzEntrants(context.Background(), b.slug, "2026", []BlitzEntrant{
		{Name: b.n("Ann"), Zone: "UTC"}, {Name: b.n("Bob"), Zone: "UTC"}, {Name: b.n("Cy"), Zone: "UTC"}, {Name: b.n("Dee"), Zone: "UTC"},
	})
	if err != nil {
		t.Fatalf("AddBlitzEntrants: %v", err)
	}
	shown := true
	if err := a.SetTournament(context.Background(), b.slug, TournamentSettings{Visible: &shown}); err != nil {
		t.Fatalf("SetTournament(visible): %v", err)
	}
	return a, NewRatingsReader(asReader(t, pool)), ids, b
}

// markDropped marks an entrant dropped directly, for a test of what a dropped entrant does rather than of dropping.
func markDropped(t *testing.T, a *AdminStore, id int64) {
	t.Helper()
	if _, err := a.pool.Exec(context.Background(), "UPDATE blitz_entries SET status = 'dropped' WHERE entry_id = $1", id); err != nil {
		t.Fatalf("marking entrant %d dropped: %v", id, err)
	}
}

func roundLines(rounds []BlitzRound) []string {
	var out []string
	for _, r := range rounds {
		line := fmt.Sprintf("round %d %s published=%v:", r.Number, r.Kind, r.PublishedAt != nil)
		for _, m := range r.Matches {
			if m.B == nil {
				line += fmt.Sprintf(" bye:%d", m.A)
			} else {
				line += fmt.Sprintf(" %d-%d", m.A, *m.B)
			}
		}
		out = append(out, line)
	}
	return out
}
