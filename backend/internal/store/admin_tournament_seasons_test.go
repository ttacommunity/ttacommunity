//go:build integration

package store

import (
	"context"
	"errors"
	"testing"
)

func TestAddSeasonAddsAnEmptySeasonAndRemoveSeasonOnlyAnEmptyOne(t *testing.T) {
	pool, b := catalogue(t)
	ctx := context.Background()
	addSampleGames(t, pool, game{b.n("International S2 g1"), b.n("international"), "2", "", "g1", 0, day("2017-10-06")})
	a := NewAdminStore(asAdminLogin(t, pool))

	if err := a.AddSeason(ctx, b.n("international"), "1"); err != nil {
		t.Fatalf("AddSeason: %v", err)
	}
	if err := a.AddSeason(ctx, b.n("international"), "Season 1"); !errors.Is(err, ErrSeasonExists) {
		t.Errorf(`AddSeason("Season 1") after "1" = %v, want ErrSeasonExists: the site adds "Season" itself`, err)
	}
	if err := a.AddSeason(ctx, "no_such", "1"); !errors.Is(err, ErrNoTournament) {
		t.Errorf("AddSeason(no_such) = %v, want ErrNoTournament", err)
	}
	if err := a.SetNote(ctx, b.n("international"), "1", "", "Before the app."); err != nil {
		t.Errorf("a note on the new season: %v", err)
	}
	if err := a.RemoveSeason(ctx, b.n("international"), "2"); !errors.Is(err, ErrSeasonHasGames) {
		t.Errorf("RemoveSeason(2, with games) = %v, want ErrSeasonHasGames", err)
	}
	if err := a.RemoveSeason(ctx, b.n("international"), "1"); err != nil {
		t.Errorf("RemoveSeason(1): %v", err)
	}
	if err := a.RemoveSeason(ctx, b.n("international"), "1"); !errors.Is(err, ErrNoTournament) {
		t.Errorf("RemoveSeason(1) twice = %v, want ErrNoTournament", err)
	}
}

func TestASeasonKeepsThePointsForEachRoundMissedBeforeJoining(t *testing.T) {
	pool, b := catalogue(t)
	ctx := context.Background()
	addSampleGames(t, pool, game{b.n("French S2 g1"), b.n("international"), "2", "", "g1", 0, day("2017-10-06")})
	a := NewAdminStore(asAdminLogin(t, pool))

	if err := a.SetSeasonMissedRoundPoints(ctx, b.n("international"), "2", 4); err != nil {
		t.Fatalf("SetSeasonMissedRoundPoints(4): %v", err)
	}
	if err := a.SetSeasonMissedRoundPoints(ctx, b.n("international"), "2", -1); !errors.Is(err, ErrBadMissedRoundPoints) {
		t.Errorf("SetSeasonMissedRoundPoints(-1) = %v, want ErrBadMissedRoundPoints", err)
	}
	if err := a.SetSeasonMissedRoundPoints(ctx, b.n("international"), "9", 4); !errors.Is(err, ErrNoTournament) {
		t.Errorf("SetSeasonMissedRoundPoints(season 9) = %v, want ErrNoTournament", err)
	}
	got, err := a.Tournament(ctx, b.n("international"))
	if err != nil {
		t.Fatalf("Tournament: %v", err)
	}
	found := false
	for _, se := range got.Seasons {
		found = found || se.Label == "2"
		if se.Label == "2" && se.MissedRoundPoints != 4 {
			t.Errorf("season 2's points for a missed round = %g, want 4, the refused -1 changing nothing", se.MissedRoundPoints)
		}
	}
	if !found {
		t.Errorf("Tournament's seasons = %+v, want season 2 among them", got.Seasons)
	}
}
