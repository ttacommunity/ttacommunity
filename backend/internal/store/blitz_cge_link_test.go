//go:build integration

package store

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

// cgeNamed is each choice's name, of those the test made (its own CGE ids), in their order.
func cgeNamed(b built, choices []CGEChoice) []string {
	var names []string
	for _, c := range choices {
		if c.Tournament >= b.num(0) && c.Tournament < b.num(0)+10_000 {
			names = append(names, b.plain(c.Name))
		}
	}
	return names
}

func TestAnEditionIsOfferedTheCGETournamentsItCanTake(t *testing.T) {
	_, a, b := blitzFixture(t)
	ctx := context.Background()
	writeSignUps(t, db(t), signInAt, b.num(1), b.n("Open"), "preparing", listedStage(1, "preparing"))
	writeSignUps(t, db(t), signInAt, b.num(2), b.n("Finished"), "finished", listedStage(1, "finished"))
	writeSignUps(t, db(t), signInAt, b.num(3), b.n("Last year's"), "running", listedStage(1, "running"))
	writeSignUps(t, db(t), signInAt, b.num(4), b.n("Linked here"), "running", listedStage(1, "running"))
	writeSignUps(t, db(t), signInAt, b.num(6), b.n("Filed under worlds"), "running", listedStage(1, "running"))
	exec(t, db(t), "filing a CGE tournament's games under worlds", `INSERT INTO cge_tournaments (cge_tournament, name, status, series_id)
		SELECT $1, 'Filed under worlds', 'running', series_id FROM series WHERE slug = $2`, b.num(6), b.n("worlds"))
	if err := a.LinkBlitzCGE(ctx, b.slug, "2025", new(b.num(3))); err != nil {
		t.Fatalf("LinkBlitzCGE(2025): %v", err)
	}
	if err := a.LinkBlitzCGE(ctx, b.slug, "2026", new(b.num(4))); err != nil {
		t.Fatalf("LinkBlitzCGE(2026): %v", err)
	}
	writeSignUps(t, db(t), signInAt.Add(time.Hour), b.num(4), b.n("Linked here"), "finished", listedStage(1, "finished"))
	linked, choices, err := a.BlitzCGEChoices(ctx, b.slug, "2026")
	if err != nil {
		t.Fatalf("BlitzCGEChoices: %v", err)
	}
	if want := []string{"Linked here", "Open"}; !slices.Equal(cgeNamed(b, choices), want) {
		t.Errorf("choices = %q, want %q", cgeNamed(b, choices), want)
	}
	if linked == nil || *linked != b.num(4) {
		t.Errorf("linked = %v, want %d", linked, b.num(4))
	}
}

func TestLinkingAnEditionToCGEMovesItOffItsLastTournament(t *testing.T) {
	_, a, b := blitzFixture(t)
	ctx := context.Background()
	writeSignUps(t, db(t), signInAt, b.num(1), b.n("First"), "preparing", listedStage(1, "preparing"))
	writeSignUps(t, db(t), signInAt, b.num(2), b.n("Second"), "preparing", listedStage(1, "preparing"))
	for _, cge := range []*int{new(b.num(1)), new(b.num(2))} {
		if err := a.LinkBlitzCGE(ctx, b.slug, "2026", cge); err != nil {
			t.Fatalf("LinkBlitzCGE(%d): %v", *cge, err)
		}
	}
	var linked []int
	rows, err := a.pool.Query(ctx, `SELECT c.cge_tournament FROM cge_tournaments c JOIN tournaments t USING (tournament_id)
		JOIN series s ON s.series_id = t.series_id AND s.series_id = c.series_id WHERE s.slug = $1 AND t.label = '2026' ORDER BY 1`, b.slug)
	if err != nil {
		t.Fatalf("reading the links: %v", err)
	}
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			t.Fatalf("reading a link: %v", err)
		}
		linked = append(linked, id)
	}
	if want := []int{b.num(2)}; !slices.Equal(linked, want) {
		t.Errorf("linked to %v, want %v", linked, want)
	}
	if err := a.LinkBlitzCGE(ctx, b.slug, "2026", nil); err != nil {
		t.Fatalf("LinkBlitzCGE(none): %v", err)
	}
	if got, _, err := a.BlitzCGEChoices(ctx, b.slug, "2026"); err != nil || got != nil {
		t.Errorf("after unlinking, linked = %v (%v), want none", got, err)
	}
}

func TestAnEditionIsNotLinkedToCGEOutsideItsChoicesOrOnceItHasARound(t *testing.T) {
	tests := []struct {
		name  string
		round bool
		cge   func(b built) int
		want  error
	}{
		{"a finished tournament", false, func(b built) int { return b.num(2) }, ErrNotACGEChoice},
		{"one linked to another edition", false, func(b built) int { return b.num(3) }, ErrNotACGEChoice},
		{"one whose sign-ups were never read", false, func(b built) int { return b.num(9) }, ErrNotACGEChoice},
		{"an edition with a round", true, func(b built) int { return b.num(1) }, ErrBlitzCGELinkLocked},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, a, b := blitzFixture(t)
			ctx := context.Background()
			writeSignUps(t, db(t), signInAt, b.num(1), b.n("Open"), "preparing", listedStage(1, "preparing"))
			writeSignUps(t, db(t), signInAt, b.num(2), b.n("Finished"), "finished", listedStage(1, "finished"))
			writeSignUps(t, db(t), signInAt, b.num(3), b.n("Last year's"), "running", listedStage(1, "running"))
			if err := a.LinkBlitzCGE(ctx, b.slug, "2025", new(b.num(3))); err != nil {
				t.Fatalf("LinkBlitzCGE(2025): %v", err)
			}
			if tt.round {
				exec(t, db(t), "making the edition", "INSERT INTO blitz_editions (tournament_id, swiss_rounds, knockout_size) VALUES ($1, 3, 0)", usOpen2026(t, b, a))
				exec(t, db(t), "pairing round 1", "INSERT INTO blitz_rounds (tournament_id, number, method, pairing_order, seed) VALUES ($1, 1, 'dutch', 'rating', 7)",
					usOpen2026(t, b, a))
			}
			if err := a.LinkBlitzCGE(ctx, b.slug, "2026", new(tt.cge(b))); !errors.Is(err, tt.want) {
				t.Errorf("LinkBlitzCGE = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestATournamentCGEListedOnlyInItsSignUpsCanBeLinked(t *testing.T) {
	_, a, b := blitzFixture(t)
	ctx := context.Background()
	writeSignUps(t, db(t), signInAt, b.num(1), b.n("New today"), "preparing", listedStage(1, "preparing"))
	if err := a.LinkBlitzCGE(ctx, b.slug, "2026", new(b.num(1))); err != nil {
		t.Fatalf("LinkBlitzCGE: %v", err)
	}
	var got int64
	if err := a.pool.QueryRow(ctx, "SELECT blitz_cge_tournament($1)", usOpen2026(t, b, a)).Scan(&got); err != nil || got != int64(b.num(1)) {
		t.Errorf("the edition's CGE tournament = %d (%v), want %d", got, err, b.num(1))
	}
}
