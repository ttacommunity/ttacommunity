//go:build integration

package store

import (
	"context"
	"testing"
)

func TestGamePlacesReadEachGamesPlaceFromTheCatalogue(t *testing.T) {
	pool, b := catalogue(t)
	ctx := context.Background()
	addSampleGames(t, pool,
		game{b.n("SB 1 g4"), b.n("slow_burn"), "1 (2024)", "Stage 12", "group 1", 4, day("2025-03-01")},
		game{b.n("SB 2 g1"), b.n("slow_burn"), "2 (2026)", "Stage 1", "group 1", 1, day("2026-09-01")},
		game{b.n("SC g"), b.n("survivors_cup"), "2026", "", "Finals", 0, day("2026-05-01")},
	)
	ids := map[string]int64{}
	rows, err := pool.Query(ctx, "SELECT name, game_id FROM games WHERE name = ANY($1)", []string{b.n("SB 1 g4"), b.n("SC g")})
	if err != nil {
		t.Fatalf("reading game ids: %v", err)
	}
	for rows.Next() {
		var name string
		var id int64
		if err := rows.Scan(&name, &id); err != nil {
			t.Fatalf("reading game ids: %v", err)
		}
		ids[b.plain(name)] = id
	}

	got, err := NewRatingsReader(asReader(t, pool)).gamePlaces(ctx, []int64{ids["SB 1 g4"], ids["SC g"]})
	if err != nil {
		t.Fatalf("gamePlaces: %v", err)
	}
	want := map[string]GamePlace{
		"SB 1 g4": {Tournament: b.n("slow_burn"), TournamentName: "Slow Burn", SeasonWord: "Edition", Season: "1 (2024)",
			Stage: "Stage 12", Group: "group 1", Number: 4},
		"SC g": {Tournament: b.n("survivors_cup"), TournamentName: "Survivors Cup", Season: "2026", OnlySeason: true,
			Group: "Finals"},
	}
	for name, w := range want {
		if p := got[ids[name]]; p != w {
			t.Errorf("gamePlaces()[%s] = %+v, want %+v", name, p, w)
		}
	}
	if len(got) != len(want) {
		t.Errorf("gamePlaces() read %d games, want %d", len(got), len(want))
	}
}
