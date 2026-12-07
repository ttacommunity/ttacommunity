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

func TestCatalogueBestScoresNameEachGameAsItsStageIsNamedNow(t *testing.T) {
	pool, b := catalogue(t)
	run := publishedRun(t, pool)
	ctx := context.Background()
	addSampleGames(t, pool, game{b.n("Wimbledon 2026 Stage 1 - group 1 game 1"), b.n("wimbledon"), "2026", "Stage 1", "group 1", 1, day("2026-07-01")})
	setSeats(t, pool, b.n("%game 1"), Seat{b.n("ann"), 120}, Seat{b.n("bob"), 80})
	withSpans(t, pool, run)
	r := NewRatingsReader(asReader(t, pool))
	if _, err := r.CatalogueTournament(ctx, run, b.n("wimbledon")); err != nil {
		t.Fatalf("CatalogueTournament: %v", err)
	}

	exec(t, pool, "renaming the stage", `UPDATE stages st SET label = 'Qualification' FROM tournaments se JOIN series s USING (series_id)
		WHERE se.tournament_id = st.tournament_id AND s.slug = $1`, b.n("wimbledon"))
	got, err := r.CatalogueTournament(ctx, run, b.n("wimbledon"))
	if err != nil {
		t.Fatalf("CatalogueTournament again: %v", err)
	}
	if len(got.GameRecords) != 1 || got.GameRecords[0].Place.Stage != "Qualification" {
		t.Errorf("game records = %+v, want the game in stage Qualification once renamed", got.GameRecords)
	}
}
