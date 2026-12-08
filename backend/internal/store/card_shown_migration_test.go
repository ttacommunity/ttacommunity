//go:build integration

package store

import (
	"context"
	"testing"

	"github.com/pressly/goose/v3"
)

// Deleted before the merge: a migration on main never goes down again.
func TestCardOnEveryTournamentIsOnForWrittenCardsAndSurvivesDownAndUp(t *testing.T) {
	pool := newDB(t) // migrates by version, so it needs a database of its own
	ctx := context.Background()
	to := func(v int64) {
		t.Helper()
		err := withRatingsMigrations(pool, func(p *goose.Provider) error {
			if cur, err := p.GetDBVersion(ctx); err == nil && cur > v {
				_, err = p.DownTo(ctx, v)
				return err
			}
			_, err := p.UpTo(ctx, v)
			return err
		})
		if err != nil {
			t.Fatalf("migrating to %d: %v", v, err)
		}
	}
	to(116)
	exec(t, pool, "adding two tournaments, one with a card", `
		INSERT INTO series (slug, name) VALUES ('carded', 'Carded'), ('bare', 'Bare');
		INSERT INTO tournament_cards (tournament, tagline) VALUES ('carded', 'A card');`)
	for _, step := range []int64{118, 116, 118} {
		to(step)
		if step != 118 {
			continue
		}
		for slug, want := range map[string]bool{"carded": true, "bare": false} {
			var got bool
			if err := pool.QueryRow(ctx, "SELECT card_shown FROM series WHERE slug = $1", slug).Scan(&got); err != nil {
				t.Fatalf("reading %s: %v", slug, err)
			}
			if got != want {
				t.Errorf("%s card_shown = %v, want %v", slug, got, want)
			}
		}
	}
}
