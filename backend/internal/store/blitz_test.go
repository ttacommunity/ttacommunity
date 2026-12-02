//go:build integration

package store

import (
	"context"
	"errors"
	"testing"
	"ttacommunity/backend/internal/blitz"

	"github.com/jackc/pgx/v5/pgxpool"
)

func blitzFixture(t *testing.T) (*pgxpool.Pool, *AdminStore, built) {
	t.Helper()
	return blitzIn(t, db(t))
}

// blitzIn builds, in pool's database, a Blitz series of the test's own with editions 2026 and 2025, a series worlds
// (edition 2025, not Blitz) and a player Bob, all named by the built it returns, and an admin store on it.
func blitzIn(t *testing.T, pool *pgxpool.Pool) (*pgxpool.Pool, *AdminStore, built) {
	t.Helper()
	b := build(pool, "us_open")
	ctx := context.Background()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO series (slug, name) VALUES ($1, $2), ($3, $4)`, []any{b.slug, b.n("US Open"), b.n("worlds"), b.n("World Championship")}},
		{`INSERT INTO tournaments (series_id, label) SELECT series_id, l FROM series, unnest(ARRAY['2026', '2025']) l WHERE slug = $1`, []any{b.slug}},
		{`INSERT INTO tournaments (series_id, label) SELECT series_id, '2025' FROM series WHERE slug = $1`, []any{b.n("worlds")}},
		{`INSERT INTO players (name) VALUES ($1)`, []any{b.n("Bob")}},
	} {
		if _, err := pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatalf("filling: %v", err)
		}
	}
	a := NewAdminStore(asAdminLogin(t, pool))
	on := true
	if err := a.SetTournament(ctx, b.slug, TournamentSettings{Blitz: &on}); err != nil {
		t.Fatalf("SetTournament(blitz): %v", err)
	}
	return pool, a, b
}

func TestAnEditionScoresByThePointsLastSet(t *testing.T) {
	t.Parallel()
	t.Run("an edition scores by the points last set", func(t *testing.T) {
		a, reader, _, b := blitzWithEntrants(t)
		ctx := context.Background()
		points := func(edition string) blitz.Scoring {
			t.Helper()
			ed, err := a.BlitzEdition(ctx, b.slug, edition)
			if err != nil {
				t.Fatalf("BlitzEdition(%s): %v", edition, err)
			}
			return ed.Points
		}
		if got := points("2025"); got != blitz.FIDEScoring {
			t.Errorf("points of an edition never set up = %+v, want FIDE's", got)
		}
		if got := points("2026"); got != blitz.FIDEScoring {
			t.Errorf("points of an edition with entrants = %+v, want FIDE's", got)
		}
		ours := blitz.Scoring{Win: 3, Draw: 1.5, Loss: 0.5, ForfeitWin: 2, ForfeitLoss: 0, Bye: 2.5, Skip: 10}
		if err := a.SetBlitzPoints(ctx, b.slug, "2026", ours); err != nil {
			t.Fatalf("SetBlitzPoints: %v", err)
		}
		if got := points("2026"); got != ours {
			t.Errorf("points for admin = %+v, want %+v", got, ours)
		}
		if ed, err := reader.BlitzEdition(ctx, b.slug, "2026"); err != nil || ed.Points != ours {
			t.Errorf("points for the site = %+v, %v; want %+v", ed.Points, err, ours)
		}
		if err := a.SetBlitzPoints(ctx, b.slug, "2027", ours); !errors.Is(err, ErrNoBlitzEdition) {
			t.Errorf("SetBlitzPoints(an unknown edition) = %v, want ErrNoBlitzEdition", err)
		}
	})

	t.Run("the points lock once the knockout has a round", func(t *testing.T) {
		a, _, ids, b := blitzWithEntrants(t)
		ctx := context.Background()
		if err := a.SetBlitzFormat(ctx, b.slug, "2026", BlitzFormat{SwissRounds: 1, KnockoutSize: 4}); err != nil {
			t.Fatalf("SetBlitzFormat: %v", err)
		}
		swiss, err := a.AddBlitzRound(ctx, b.slug, "2026", BlitzRound{Method: "dutch", Order: "rating", Seed: 1, Matches: []BlitzMatch{{A: ids[0], B: &ids[1]}, {A: ids[2], B: &ids[3]}}})
		if err != nil {
			t.Fatalf("AddBlitzRound(swiss): %v", err)
		}
		if err := a.PublishBlitzRound(ctx, b.slug, "2026", swiss.ID); err != nil {
			t.Fatalf("PublishBlitzRound(swiss): %v", err)
		}
		for _, m := range swiss.Matches {
			if err := a.RecordBlitzRuling(ctx, b.slug, "2026", m.ID, "a", "ruled"); err != nil {
				t.Fatalf("RecordBlitzRuling(swiss): %v", err)
			}
		}
		ko := func(a, b int64, slot, seedA, seedB int) BlitzMatch {
			return BlitzMatch{A: a, B: &b, Slot: new(slot), SeedA: new(seedA), SeedB: new(seedB)}
		}
		semi, err := a.AddBlitzRound(ctx, b.slug, "2026", BlitzRound{Kind: "knockout", Seed: 2, Matches: []BlitzMatch{ko(ids[0], ids[3], 0, 1, 4), ko(ids[2], ids[1], 1, 2, 3)}})
		if err != nil {
			t.Fatalf("AddBlitzRound(semi-finals): %v", err)
		}
		ours := blitz.Scoring{Win: 3, Draw: 1, ForfeitWin: 3, Bye: 3}
		if err := a.SetBlitzPoints(ctx, b.slug, "2026", ours); !errors.Is(err, ErrBlitzPointsLocked) {
			t.Errorf("SetBlitzPoints with the knockout paired = %v, want ErrBlitzPointsLocked", err)
		}
		if err := a.DeleteBlitzRound(ctx, b.slug, "2026", semi.ID); err != nil {
			t.Fatalf("DeleteBlitzRound(semi-finals): %v", err)
		}
		if err := a.SetBlitzPoints(ctx, b.slug, "2026", ours); err != nil {
			t.Errorf("SetBlitzPoints once the knockout is deleted = %v, want nil", err)
		}
	})
}
