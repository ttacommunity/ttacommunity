//go:build integration

package store

import (
	"context"
	"errors"
	"testing"
)

func TestATournamentIsRatedInOneTrackAtMost(t *testing.T) {
	pool, b := catalogue(t)
	ctx := context.Background()
	addSampleGames(t, pool, game{b.n("Wimbledon 2024 Stage 1 - group 1 game 1"), b.n("wimbledon"), "2024", "Stage 1", "group 1", 1, day("2024-07-01")})
	a := NewAdminStore(asAdminLogin(t, pool))
	yes, no := true, false
	tracks := func() (bool, bool) {
		t.Helper()
		w := adminTournament(t, a, b.n("wimbledon"))
		return w.Rated, w.SuperBlitzRated
	}
	if std, sb := tracks(); !std || sb {
		t.Fatalf("before: rated = %v, superblitz = %v, want standard only", std, sb)
	}

	if err := a.SetTournament(ctx, b.n("wimbledon"), TournamentSettings{SuperBlitzRated: &yes}); !errors.Is(err, ErrTwoRatedTracks) {
		t.Errorf("SetTournament(superblitz too) = %v, want ErrTwoRatedTracks", err)
	}
	if std, sb := tracks(); !std || sb {
		t.Errorf("after the refusal: rated = %v, superblitz = %v, want standard only", std, sb)
	}

	if err := a.SetTournament(ctx, b.n("wimbledon"), TournamentSettings{Rated: &no, SuperBlitzRated: &yes}); err != nil {
		t.Fatalf("SetTournament(standard to superblitz): %v", err)
	}
	if std, sb := tracks(); std || !sb {
		t.Errorf("after the switch: rated = %v, superblitz = %v, want superblitz only", std, sb)
	}
	if err := a.SetTournament(ctx, b.n("wimbledon"), TournamentSettings{Rated: &yes, SuperBlitzRated: &no}); err != nil {
		t.Fatalf("SetTournament(superblitz to standard): %v", err)
	}
	if std, sb := tracks(); !std || sb {
		t.Errorf("after switching back: rated = %v, superblitz = %v, want standard only", std, sb)
	}
}

func TestEveryPodiumSourceIsSaved(t *testing.T) {
	pool, b := catalogue(t)
	ctx := context.Background()
	addSampleGames(t, pool, game{b.n("Wimbledon 2024 Stage 1 - group 1 game 1"), b.n("wimbledon"), "2024", "Stage 1", "group 1", 1, day("2024-07-01")})
	a := NewAdminStore(asAdminLogin(t, pool))
	for _, source := range []string{"top_divisions", "final_stage", "top_group", "all_stages", "recorded", "none"} {
		if err := a.SetTournament(ctx, b.n("wimbledon"), TournamentSettings{PodiumSource: &source}); err != nil {
			t.Errorf("SetTournament(podium source %q): %v", source, err)
			continue
		}
		if got := adminTournament(t, a, b.n("wimbledon")).PodiumSource; got != source {
			t.Errorf("podium source = %q after saving %q", got, source)
		}
	}
}
