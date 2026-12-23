//go:build integration

package store

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"
)

func TestAdminReplayCodesFilters(t *testing.T) {
	ctx := context.Background()
	pool := shared(t)
	r := NewRatingsReader(pool)
	p := NewPlayerStore(pool)

	ensurePlayers(t, pool, "rc_p1", "rc_p2", "rc_p3", "rc_p4")
	var p1ID, p2ID, p3ID, p4ID int64
	for name, dst := range map[string]*int64{"rc_p1": &p1ID, "rc_p2": &p2ID, "rc_p3": &p3ID, "rc_p4": &p4ID} {
		if err := pool.QueryRow(ctx, "SELECT player_id FROM players WHERE name = $1", name).Scan(dst); err != nil {
			t.Fatal(err)
		}
	}

	var batchID, parentID, childID, teamID int64
	if err := pool.QueryRow(ctx, `INSERT INTO import_batches (source) VALUES ('load') RETURNING batch_id`).Scan(&batchID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO series (slug, name, kind, is_group) VALUES ('rc_parent', 'RC Parent Group', 'group', true) RETURNING series_id`).Scan(&parentID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO series (slug, name, kind, parent_id) VALUES ('rc_league', 'RC League', 'league', $1) RETURNING series_id`, parentID).Scan(&childID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO series (slug, name, kind) VALUES ('rc_team', 'RC Team Cup', 'cup') RETURNING series_id`).Scan(&teamID); err != nil {
		t.Fatal(err)
	}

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
	leagueGroup := makeGroup(childID, "2026")
	teamGroup := makeGroup(teamID, "2025")

	addGame := func(name, code, date, state string, rated bool, groupID int64, players ...int64) int64 {
		t.Helper()
		var codePtr *string
		if code != "" {
			codePtr = &code
		}
		var gid int64
		if err := pool.QueryRow(ctx, `
			INSERT INTO games (batch_id, source_file, source_line, name, share_code, date, state, glicko_eligible, group_id)
			VALUES ($1, 'test', 1, $2, $3, $4, $5, $6, $7)
			RETURNING game_id`, batchID, name, codePtr, date, state, rated, groupID).Scan(&gid); err != nil {
			t.Fatal(err)
		}
		for i, pid := range players {
			exec(t, pool, "adding seat", `
				INSERT INTO seats (game_id, seat, player_id, culture, place, outcome)
				VALUES ($1, $2, $3, 100, $2, 'finished')`, gid, i+1, pid)
		}
		return gid
	}

	addGame("rc 2p rated", "rccode2p", "2026-06-01", "played", true, leagueGroup, p1ID, p2ID)
	addGame("rc 4p ffa", "RCCODE4F", "2026-07-01", "played", true, leagueGroup, p1ID, p2ID, p3ID, p4ID)
	addGame("rc 4p team", "RCCODE4T", "2025-08-01", "played", false, teamGroup, p1ID, p2ID, p3ID, p4ID)
	loggedID := addGame("rc logged", "RCCODELG", "2026-09-01", "played", true, leagueGroup, p1ID, p2ID)
	addGame("rc no code", "", "2026-10-01", "played", true, leagueGroup, p1ID, p2ID)
	addGame("rc unplayed", "RCCODEUP", "2026-10-02", "never_played", true, leagueGroup, p1ID, p2ID)

	if err := p.SaveGameCards(ctx, 0, 0, true, loggedID, []SeatCardsInput{{Seat: 1, Leaders: []string{"homer"}}}); err != nil {
		t.Fatal(err)
	}

	from := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 9, 15, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name   string
		filter ReplayCodesFilter
		want   []string
	}{
		{"unlogged by default under parent group", ReplayCodesFilter{Series: "rc_parent"}, []string{"RCCODE4F", "RCCODE2P"}},
		{"logged only under parent group", ReplayCodesFilter{Series: "rc_parent", CardsLogged: "logged"}, []string{"RCCODELG"}},
		{"all under parent group", ReplayCodesFilter{Series: "rc_parent", CardsLogged: "all"}, []string{"RCCODELG", "RCCODE4F", "RCCODE2P"}},
		{"oldest first", ReplayCodesFilter{Series: "rc_league", CardsLogged: "all", Order: "oldest"}, []string{"RCCODE2P", "RCCODE4F", "RCCODELG"}},
		{"limit caps returned list", ReplayCodesFilter{Series: "rc_league", CardsLogged: "all", Limit: 2}, []string{"RCCODELG", "RCCODE4F"}},
		{"2p format", ReplayCodesFilter{Player: "RC_P1", Format: "2p", CardsLogged: "all"}, []string{"RCCODELG", "RCCODE2P"}},
		{"4p ffa excludes team", ReplayCodesFilter{Player: "rc_p3", Format: "4p_ffa", CardsLogged: "all"}, []string{"RCCODE4F"}},
		{"2v2 selects team", ReplayCodesFilter{Player: "rc_p3", Format: "2v2", CardsLogged: "all"}, []string{"RCCODE4T"}},
		{"rated filter", ReplayCodesFilter{Series: "rc_team", Rated: "rated", CardsLogged: "all"}, []string{}},
		{"unrated filter", ReplayCodesFilter{Series: "rc_team", Rated: "unrated", CardsLogged: "all"}, []string{"RCCODE4T"}},
		{"year filter", ReplayCodesFilter{Player: "rc_p1", Year: 2025, CardsLogged: "all"}, []string{"RCCODE4T"}},
		{"date range", ReplayCodesFilter{Player: "rc_p1", From: &from, To: &to, CardsLogged: "all"}, []string{"RCCODELG", "RCCODE4F"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := r.AdminReplayCodesList(ctx, tc.filter)
			if err != nil {
				t.Fatalf("AdminReplayCodesList: %v", err)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("got = %q, want %q", got, tc.want)
			}
		})
	}

	preview, err := r.AdminReplayCodesPreview(ctx, ReplayCodesFilter{Series: "rc_league", CardsLogged: "all", Limit: 2})
	if err != nil {
		t.Fatalf("AdminReplayCodesPreview: %v", err)
	}
	if preview.TotalMatching != 3 || preview.ReturnedCount != 2 || len(preview.Sample) != 2 {
		t.Fatalf("preview counts/sample = (%d, %d, %d), want (3, 2, 2)", preview.TotalMatching, preview.ReturnedCount, len(preview.Sample))
	}
	if !preview.Sample[0].CardsLogged || preview.Sample[0].ShareCode != "RCCODELG" {
		t.Errorf("sample[0] = %+v, want logged RCCODELG", preview.Sample[0])
	}
	if !slices.ContainsFunc(preview.AvailableSeries, func(o CardStatsSeriesOption) bool { return o.Slug == "rc_league" && o.Games == 3 }) {
		t.Errorf("AvailableSeries missing rc_league with 3 games: %+v", preview.AvailableSeries)
	}
	if !slices.Contains(preview.AvailableYears, 2026) {
		t.Errorf("AvailableYears missing 2026: %v", preview.AvailableYears)
	}
}

// alone(t) because current_run is global to the database.
func TestAdminReplayCodesTierFilter(t *testing.T) {
	ctx := context.Background()
	pool := alone(t)
	r := NewRatingsReader(pool)

	run := publishedRun(t, pool)
	makeCurrent(t, pool, run)

	for i := 1; i <= 15; i++ {
		name := fmt.Sprintf("rct_%02d", i)
		rank := i
		addRating(t, pool, run, "glicko2_daneo", 0, name, &rank, float64(2000-i*10))
	}
	rank16 := 16
	addRating(t, pool, run, "glicko2_daneo", 0, "rct_low", &rank16, 1200)

	var batchID int64
	if err := pool.QueryRow(ctx, `INSERT INTO import_batches (source) VALUES ('load') RETURNING batch_id`).Scan(&batchID); err != nil {
		t.Fatal(err)
	}
	add2P := func(code, a, b string) {
		t.Helper()
		var gid int64
		if err := pool.QueryRow(ctx, `
			INSERT INTO games (batch_id, source_file, source_line, name, share_code, date, state, glicko_eligible)
			VALUES ($1, 'test', 1, $2, $2, '2026-06-01', 'played', true)
			RETURNING game_id`, batchID, code).Scan(&gid); err != nil {
			t.Fatal(err)
		}
		exec(t, pool, "seats", `
			INSERT INTO seats (game_id, seat, player_id, culture, place, outcome)
			VALUES ($1, 1, $2, 200, 1, 'finished'), ($1, 2, $3, 180, 2, 'finished')`,
			gid, playerID(t, pool, a), playerID(t, pool, b))
	}
	add2P("RCTTOP", "rct_01", "rct_02")
	add2P("RCTLOW", "rct_01", "rct_low")

	got, err := r.AdminReplayCodesList(ctx, ReplayCodesFilter{Tier: "top_15"})
	if err != nil {
		t.Fatalf("AdminReplayCodesList top_15: %v", err)
	}
	if !slices.Equal(got, []string{"RCTTOP"}) {
		t.Errorf("got = %q, want [RCTTOP]", got)
	}
}
