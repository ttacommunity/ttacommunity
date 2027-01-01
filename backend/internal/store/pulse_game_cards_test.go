//go:build integration

package store

import (
	"context"
	"slices"
	"testing"
)

// alone(t) because card stats and replay code dropdowns scan Pulse matches across the database.
func TestPulseImportCardStatsAndReplayCodes(t *testing.T) {
	ctx := context.Background()
	pool := alone(t)
	r := NewRatingsReader(pool)
	a := NewAdminStore(pool)

	ensurePlayers(t, pool, "pgc_p1", "pgc_p2", "pgc_p3", "pgc_p4")
	p1 := playerID(t, pool, "pgc_p1")
	p2 := playerID(t, pool, "pgc_p2")
	p3 := playerID(t, pool, "pgc_p3")
	p4 := playerID(t, pool, "pgc_p4")

	var batchID, stdSeriesID, sbSeriesID int64
	if err := pool.QueryRow(ctx, `INSERT INTO import_batches (source) VALUES ('load') RETURNING batch_id`).Scan(&batchID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO series (slug, name, kind) VALUES ('pgc_std', 'PGC Standard', 'cup') RETURNING series_id`).Scan(&stdSeriesID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO series (slug, name, kind) VALUES ('pgc_sb', 'PGC SuperBlitz', 'cup') RETURNING series_id`).Scan(&sbSeriesID); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, "mark pgc_sb as superblitz", `INSERT INTO ranking_series (ranking_id, series_id) SELECT ranking_id, $1 FROM rankings WHERE slug = 'superblitz'`, sbSeriesID)

	makeGroup := func(seriesID int64, label string) int64 {
		t.Helper()
		var tID, sID, gID int64
		if err := pool.QueryRow(ctx, `INSERT INTO tournaments (series_id, label) VALUES ($1, $2) RETURNING tournament_id`, seriesID, label).Scan(&tID); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `INSERT INTO stages (tournament_id, label) VALUES ($1, '') RETURNING stage_id`, tID).Scan(&sID); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `INSERT INTO groups (stage_id, name) VALUES ($1, '') RETURNING group_id`, sID).Scan(&gID); err != nil {
			t.Fatal(err)
		}
		return gID
	}
	stdGroup := makeGroup(stdSeriesID, "2026")
	sbGroup := makeGroup(sbSeriesID, "2026")

	addGame := func(name, code, date string, groupID int64, rated bool) {
		t.Helper()
		var gid int64
		if err := pool.QueryRow(ctx, `
			INSERT INTO games (batch_id, source_file, source_line, name, share_code, date, state, glicko_eligible, group_id)
			VALUES ($1, 'test', 1, $2, $3, $4::date, 'played', $5, $6)
			RETURNING game_id`, batchID, name, code, date, rated, groupID).Scan(&gid); err != nil {
			t.Fatal(err)
		}
		exec(t, pool, "seats", `
			INSERT INTO seats (game_id, seat, player_id, culture, place, outcome)
			VALUES ($1, 1, $2, 200, 1, 'finished'), ($1, 2, $3, 180, 2, 'finished')`, gid, p1, p2)
	}
	addGame("std game", "PGCSTD01", "2026-03-01", stdGroup, true)
	addGame("sb game", "PGCSB001", "2026-04-01", sbGroup, true)

	var sbSeasonID, stdSeasonID, sbSlotID, stdSlotID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO pulse_seasons (slug, name, starts_at, ends_at, speed)
		VALUES ('pgc-sb-season', 'PGC SB Season', '2026-01-01', '2026-12-31', 'superBlitz')
		RETURNING season_id`).Scan(&sbSeasonID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO pulse_seasons (slug, name, starts_at, ends_at, speed)
		VALUES ('pgc-std-season', 'PGC Std Season', '2025-01-01', '2025-12-31', 'liveStandard')
		RETURNING season_id`).Scan(&stdSeasonID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO pulse_slots (season_id, starts_at) VALUES ($1, '2026-05-01T12:00:00Z') RETURNING slot_id`, sbSeasonID).Scan(&sbSlotID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO pulse_slots (season_id, starts_at) VALUES ($1, '2025-05-01T12:00:00Z') RETURNING slot_id`, stdSeasonID).Scan(&stdSlotID); err != nil {
		t.Fatal(err)
	}

	var pulseSBMatchID, pulse2v2MatchID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO pulse_matches (season_id, slot_id, mode, reference, cge_game_code, game_name, state, finished_at)
		VALUES ($1, $2, '1v1', 'pgc-ref-1', 'PGCPLSSB', 'Pulse SB Duel', 'finished', '2026-05-01T13:00:00Z')
		RETURNING match_id`, sbSeasonID, sbSlotID).Scan(&pulseSBMatchID); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, "pulse sb players", `
		INSERT INTO pulse_match_players (match_id, seat, player_id, result, standing, score)
		VALUES ($1, 1, $2, 'finished', 1, 210), ($1, 2, $3, 'finished', 2, 175)`, pulseSBMatchID, p1, p2)

	if err := pool.QueryRow(ctx, `
		INSERT INTO pulse_matches (season_id, slot_id, mode, reference, cge_game_code, game_name, state, finished_at)
		VALUES ($1, $2, '2v2', 'pgc-ref-2', 'PGCPLS22', 'TTA Pulse 2v2 Match', 'finished', '2025-05-01T13:00:00Z')
		RETURNING match_id`, stdSeasonID, stdSlotID).Scan(&pulse2v2MatchID); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, "pulse 2v2 players", `
		INSERT INTO pulse_match_players (match_id, seat, player_id, team, result, standing, score)
		VALUES ($1, 1, $2, 1, 'finished', 1, 190),
		       ($1, 2, $3, 2, 'finished', 2, 140),
		       ($1, 3, $4, 1, 'finished', 3, 160),
		       ($1, 4, $5, 2, 'finished', 4, 120)`, pulse2v2MatchID, p1, p2, p3, p4)

	// 1. Replay codes before import: verify time filter and Pulse series filter.
	rcTests := []struct {
		name   string
		filter ReplayCodesFilter
		want   []string
	}{
		{"all unlogged newest first", ReplayCodesFilter{}, []string{"PGCPLSSB", "PGCSB001", "PGCSTD01", "PGCPLS22"}},
		{"superblitz only", ReplayCodesFilter{Time: "superblitz"}, []string{"PGCPLSSB", "PGCSB001"}},
		{"rest only", ReplayCodesFilter{Time: "rest"}, []string{"PGCSTD01", "PGCPLS22"}},
		{"pulse series only", ReplayCodesFilter{Series: "pulse"}, []string{"PGCPLSSB", "PGCPLS22"}},
		{"pulse superblitz", ReplayCodesFilter{Series: "pulse", Time: "superblitz"}, []string{"PGCPLSSB"}},
		{"pulse 2v2", ReplayCodesFilter{Series: "pulse", Format: "2v2"}, []string{"PGCPLS22"}},
		{"rated includes pulse", ReplayCodesFilter{Series: "pulse", Rated: "rated"}, []string{"PGCPLSSB", "PGCPLS22"}},
		{"unrated excludes pulse", ReplayCodesFilter{Series: "pulse", Rated: "unrated"}, []string{}},
	}
	for _, tc := range rcTests {
		t.Run("replay_codes/"+tc.name, func(t *testing.T) {
			got, err := r.AdminReplayCodesList(ctx, tc.filter)
			if err != nil {
				t.Fatalf("AdminReplayCodesList: %v", err)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("got = %q, want %q", got, tc.want)
			}
		})
	}

	preview, err := r.AdminReplayCodesPreview(ctx, ReplayCodesFilter{})
	if err != nil {
		t.Fatalf("AdminReplayCodesPreview: %v", err)
	}
	if !slices.ContainsFunc(preview.AvailableSeries, func(o CardStatsSeriesOption) bool {
		return o.Slug == PulseSeriesSlug && o.Name == PulseSeriesName && o.Games == 2
	}) {
		t.Errorf("AvailableSeries missing TTA Pulse (2): %+v", preview.AvailableSeries)
	}
	if !slices.Equal(preview.AvailableYears, []int{2026, 2025}) {
		t.Errorf("AvailableYears = %v, want [2026 2025]", preview.AvailableYears)
	}

	// 2. Bulk JSON import spanning both games and pulse_matches.
	seat1, seat2, seat3, seat4 := 1, 2, 3, 4
	importBatch := []ImportGameCardsInput{
		{
			ShareCode: "PGCSTD01",
			SeatCount: 2,
			Placements: []ImportPlacementInput{
				{Placement: 1, Seat: &seat1, PlayerName: "pgc_p1", Leaders: []string{"homer"}},
				{Placement: 2, Seat: &seat2, PlayerName: "pgc_p2", Leaders: []string{"julius_caesar"}},
			},
		},
		{
			ShareCode: "PGCPLSSB",
			SeatCount: 2,
			Placements: []ImportPlacementInput{
				{Placement: 1, Seat: &seat1, PlayerName: "pgc_p1", Leaders: []string{"homer"}, Wonders: []string{"pyramids"}},
				{Placement: 2, Seat: &seat2, PlayerName: "pgc_p2", Leaders: []string{"aristotle"}},
			},
		},
		{
			ShareCode: "PGCPLS22",
			SeatCount: 4,
			Placements: []ImportPlacementInput{
				{Placement: 1, Seat: &seat1, PlayerName: "pgc_p1", Leaders: []string{"homer"}},
				{Placement: 2, Seat: &seat2, PlayerName: "pgc_p2", Leaders: []string{"moses"}},
				{Placement: 3, Seat: &seat3, PlayerName: "pgc_p3", Leaders: []string{"aristotle"}},
				{Placement: 4, Seat: &seat4, PlayerName: "pgc_p4", Leaders: []string{"julius_caesar"}},
			},
		},
	}

	dry, err := a.ImportGameCards(ctx, importBatch, true, false)
	if err != nil {
		t.Fatalf("dry-run ImportGameCards: %v", err)
	}
	if dry.MatchedGames != 3 || dry.ImportedGames != 3 || dry.UnmatchedGames != 0 {
		t.Fatalf("dry-run result = %+v, want matched=3 imported=3 unmatched=0", dry)
	}

	committed, err := a.ImportGameCards(ctx, importBatch, false, false)
	if err != nil {
		t.Fatalf("commit ImportGameCards: %v", err)
	}
	if committed.ImportedGames != 3 || committed.SeatsImported != 8 {
		t.Fatalf("commit result = %+v, want imported=3 seats=8", committed)
	}

	skipped, err := a.ImportGameCards(ctx, importBatch, true, false)
	if err != nil {
		t.Fatalf("re-import dry-run: %v", err)
	}
	if skipped.SkippedExisting != 3 || skipped.ImportedGames != 0 {
		t.Fatalf("re-import skip result = %+v, want skipped=3 imported=0", skipped)
	}

	// 3. Replay codes now mark the Pulse matches as logged.
	unloggedAfter, err := r.AdminReplayCodesList(ctx, ReplayCodesFilter{CardsLogged: "unlogged"})
	if err != nil {
		t.Fatalf("AdminReplayCodesList unlogged after import: %v", err)
	}
	if !slices.Equal(unloggedAfter, []string{"PGCSB001"}) {
		t.Errorf("unlogged after import = %q, want [PGCSB001]", unloggedAfter)
	}

	// 4. CardStats and CardDetail include Pulse and filter cleanly by series, time, format, rated.
	allStats, err := r.CardStats(ctx, CardStatsFilter{})
	if err != nil {
		t.Fatalf("CardStats all: %v", err)
	}
	if allStats.LoggedGames != 3 {
		t.Errorf("all LoggedGames = %d, want 3", allStats.LoggedGames)
	}
	if !slices.ContainsFunc(allStats.AvailableSeries, func(o CardStatsSeriesOption) bool {
		return o.Slug == PulseSeriesSlug && o.Name == PulseSeriesName && o.Games == 2
	}) {
		t.Errorf("CardStats AvailableSeries missing TTA Pulse (2): %+v", allStats.AvailableSeries)
	}
	if !slices.Equal(allStats.AvailableYears, []int{2026, 2025}) {
		t.Errorf("CardStats AvailableYears = %v, want [2026 2025]", allStats.AvailableYears)
	}

	statCases := []struct {
		name      string
		filter    CardStatsFilter
		wantGames int
	}{
		{"pulse series", CardStatsFilter{Series: "pulse"}, 2},
		{"pulse superblitz", CardStatsFilter{Series: "pulse", Time: "superblitz"}, 1},
		{"pulse rest", CardStatsFilter{Series: "pulse", Time: "rest"}, 1},
		{"pulse 2v2", CardStatsFilter{Series: "pulse", Format: "2v2"}, 1},
		{"rated includes pulse", CardStatsFilter{Rated: "rated"}, 3},
		{"unrated excludes pulse", CardStatsFilter{Rated: "unrated"}, 0},
		{"superblitz overall", CardStatsFilter{Time: "superblitz"}, 1},
		{"rest overall", CardStatsFilter{Time: "rest"}, 2},
	}
	for _, tc := range statCases {
		t.Run("card_stats/"+tc.name, func(t *testing.T) {
			got, err := r.CardStats(ctx, tc.filter)
			if err != nil {
				t.Fatalf("CardStats: %v", err)
			}
			if got.LoggedGames != tc.wantGames {
				t.Errorf("LoggedGames = %d, want %d", got.LoggedGames, tc.wantGames)
			}
		})
	}

	detail, err := r.CardDetail(ctx, "homer", nil, CardStatsFilter{Series: "pulse"}, 1)
	if err != nil {
		t.Fatalf("CardDetail homer (pulse): %v", err)
	}
	if detail.Stats.Appearances != 2 || detail.Games.Total != 2 {
		t.Fatalf("CardDetail homer pulse = apps:%d total:%d, want 2, 2", detail.Stats.Appearances, detail.Games.Total)
	}
	if detail.Games.Items[0].GameID >= 0 || !detail.Games.Items[0].SuperBlitz {
		t.Errorf("newest pulse detail game = %+v, want negative GameID and SuperBlitz=true", detail.Games.Items[0])
	}
}
