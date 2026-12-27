//go:build integration

package store

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
	"ttacommunity/backend/internal/cgeextract"
)

func extractSeat(session, tournament, player int, name, code string, culture float64) cgeextract.Seat {
	return cgeextract.Seat{SessionID: session, TournamentID: tournament, PlayerID: player, PlayerName: name,
		ShareCode: code, State: "finished", FinishStatus: cgeextract.Finished, Score: &culture}
}

func TestPlanCGEExtractLeavesOutOurGamesFromBeforeCGEsData(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, date  string
		wantMatched int
	}{
		{"a game from CGE's first day may be CGE's", "2020-04-15", 1},
		{"a game from before it is not", "2020-04-14", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool, b := catalogue(t)
			ctx := context.Background()
			addSampleGames(t, pool, game{b.n("Intermezzo S24 - Bronze 1 game 1"), b.n("intermezzo"), "24", "", "Bronze 1", 1, day(tt.date)})
			setSeats(t, pool, b.n("Intermezzo S24 - Bronze 1 game 1"), Seat{b.n("ann"), 200}, Seat{b.n("bob"), 150})
			x := cgeextract.Extract{Seats: []cgeextract.Seat{
				extractSeat(100, 19, int(cgeUser()), b.n("ann"), b.code("CODEAAAA"), 200), extractSeat(100, 19, int(cgeUser()), b.n("bob"), b.code("CODEAAAA"), 150)}}

			plan, err := PlanCGEExtract(ctx, pool, x, nil)
			if err != nil {
				t.Fatalf("PlanCGEExtract: %v", err)
			}
			if len(plan.Matching.Matched) != tt.wantMatched || len(plan.Matching.HeldBack) != 0 {
				t.Errorf("our game of %s: matched %v, held back %v; want %d matched, none held back", tt.date,
					plan.Matching.Matched, plan.Matching.HeldBack, tt.wantMatched)
			}
		})
	}
}

// extractOf builds an extract's seats: CGE tournament t, stage 5 (number 19), group 70 "Bronze 1" unless t is
// another tournament; standing 0 is none.
func extractOf(t int, session int, code string, seats ...cgeextract.Seat) []cgeextract.Seat {
	finished := time.Date(2024, 2, 3, 21, 0, 0, 0, time.UTC)
	for i := range seats {
		seats[i].TournamentID, seats[i].SessionID, seats[i].ShareCode, seats[i].State = t, session, code, "finished"
		seats[i].StageID, seats[i].StageNumber, seats[i].GroupID, seats[i].GroupName = 5, 19, 70, "Bronze 1"
		seats[i].FinishedAt, seats[i].PlayersInGame, seats[i].StartingPosition = &finished, len(seats), i
		if t != 19 {
			seats[i].StageID, seats[i].StageNumber, seats[i].GroupID, seats[i].GroupName = 9, 1, 90, "Final"
		}
	}
	return seats
}

func cgeDone(player int, name string, standing int, culture float64) cgeextract.Seat {
	return cgeextract.Seat{PlayerID: player, PlayerName: name, FinishStatus: cgeextract.Finished, Standing: &standing, Score: &culture}
}

func cgeGone(player int, name string) cgeextract.Seat {
	return cgeextract.Seat{PlayerID: player, PlayerName: name, FinishStatus: cgeextract.TimedOut}
}

func TestApplyCGEExtractKeepsAndCountsWhatCGENoLongerLists(t *testing.T) {
	pool := migrated(t) // applies an extract to every game
	ctx := context.Background()
	load := func(moderators []string, special map[int]cgeextract.Special) CGEApplied {
		t.Helper()
		x := cgeextract.Extract{Seats: extractOf(999, 200, "CODEDDDD", cgeDone(5, "eve", 1, 100), cgeDone(6, "fay", 2, 50)),
			Tournaments: map[int]cgeextract.Tournament{999: {ID: 999, Name: "Snail Cup", OrganiserID: 5, Moderators: moderators}}}
		plan, err := PlanCGEExtract(ctx, pool, x, nil)
		if err != nil {
			t.Fatalf("PlanCGEExtract: %v", err)
		}
		got, err := ApplyCGEExtract(ctx, pool, plan, CGEInput{Extract: x, Special: special})
		if err != nil {
			t.Fatalf("ApplyCGEExtract: %v", err)
		}
		return got
	}
	load([]string{"fay"}, map[int]cgeextract.Special{200: {Rules: "Tabletop", CardSet: "Random Mix"}})
	if got := load([]string{"fay"}, nil); len(got.RulesKept) != 0 {
		t.Errorf("with no special rules file, games' rules kept = %v, want none counted", got.RulesKept)
	}
	got := load(nil, map[int]cgeextract.Special{})

	held := rowsOf(t, pool, `SELECT 'moderator ' || cge_user FROM cge_tournament_moderators WHERE cge_tournament = 999
		UNION ALL SELECT 'rules ' || rules || ' ' || card_set FROM games WHERE share_code = 'CODEDDDD' ORDER BY 1`)
	if want := []string{"moderator 6", "rules Tabletop Random Mix"}; !slices.Equal(held, want) {
		t.Errorf("held after CGE stopped listing them = %q, want %q", held, want)
	}
	if want := map[int]int{999: 1}; !maps.Equal(got.ModeratorsKept, want) || !maps.Equal(got.RulesKept, want) {
		t.Errorf("moderators kept %v, games' rules kept %v; want %v each", got.ModeratorsKept, got.RulesKept, want)
	}
}

func TestPlanCGEExtractLeavesOutTheGamesOfASeasonRunOnThisSite(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		runHere     bool
		wantStages  string
		wantGames   int
		wantLeftOut int
		wantPenalty string
		wantNew     string
	}{
		{"a season CGE runs takes its stages, games and settings, a stage the load makes included", false, "Round 1, Stage 1", 1, 0, "-1", "-2"},
		{"a season run on this site takes CGE's page only", true, "Round 1", 0, 1, "none", "none"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool := migrated(t) // applies an extract to every game
			ctx := context.Background()
			for _, q := range []string{
				`INSERT INTO series (slug, name) VALUES ('lantern_open', 'Lantern Open')`,
				fmt.Sprintf(`INSERT INTO tournaments (series_id, label, run_here) SELECT series_id, '2031', %t FROM series WHERE slug = 'lantern_open'`, tt.runHere),
				`INSERT INTO stages (tournament_id, label, cge_tournament, cge_stage_number)
				 SELECT tournament_id, 'Round 1', 7001, 2 FROM tournaments WHERE label = '2031'`,
				`INSERT INTO cge_tournaments (cge_tournament, name, status, series_id, tournament_id)
				 SELECT 7001, 'Lantern Open', 'Stage 1 of 11', series_id, tournament_id FROM tournaments WHERE label = '2031'`,
			} {
				if _, err := pool.Exec(ctx, q); err != nil {
					t.Fatalf("%s: %v", q, err)
				}
			}
			x := cgeextract.Extract{
				Seats:       extractOf(7001, 300, "CODEGGGG", cgeDone(5, "eve", 1, 100), cgeDone(6, "fay", 2, 50)),
				Tournaments: map[int]cgeextract.Tournament{7001: {ID: 7001, Name: "Lantern Open", OrganiserID: 5}},
			}
			plan, err := PlanCGEExtract(ctx, pool, x, nil)
			if err != nil {
				t.Fatalf("PlanCGEExtract: %v", err)
			}
			if plan.RunHere != tt.wantLeftOut {
				t.Errorf("games left out = %d, want %d", plan.RunHere, tt.wantLeftOut)
			}
			in := CGEInput{Extract: x, Stages: []cgeextract.StageSettings{
				{TournamentID: 7001, StageID: 9, StageNumber: 1, TimeoutPenalty: -2},
				{TournamentID: 7001, StageID: 10, StageNumber: 2, TimeoutPenalty: -1}}}
			if _, err := ApplyCGEExtract(ctx, pool, plan, in); err != nil {
				t.Fatalf("ApplyCGEExtract: %v", err)
			}
			var stages, page string
			penalty := func(stage string) string {
				t.Helper()
				var got string
				if err := pool.QueryRow(ctx, `SELECT coalesce((SELECT s.timeout_penalty::text FROM settings s
					JOIN stages st USING (stage_id) WHERE st.label = $1), 'none')`, stage).Scan(&got); err != nil {
					t.Fatal(err)
				}
				return got
			}
			if got := penalty("Round 1"); got != tt.wantPenalty {
				t.Errorf("Round 1's time-out penalty from CGE = %s, want %s", got, tt.wantPenalty)
			}
			if got := penalty("Stage 1"); got != tt.wantNew {
				t.Errorf("the time-out penalty from CGE of the stage the load made = %s, want %s", got, tt.wantNew)
			}
			var games int
			if err := pool.QueryRow(ctx, `SELECT string_agg(st.label, ', ' ORDER BY st.label) FROM stages st
				JOIN tournaments t USING (tournament_id) WHERE t.label = '2031'`).Scan(&stages); err != nil {
				t.Fatal(err)
			}
			if stages != tt.wantStages {
				t.Errorf("stages = %q, want %q", stages, tt.wantStages)
			}
			if err := pool.QueryRow(ctx, "SELECT count(*) FROM games WHERE share_code = 'CODEGGGG'").Scan(&games); err != nil {
				t.Fatal(err)
			}
			if games != tt.wantGames {
				t.Errorf("games added = %d, want %d", games, tt.wantGames)
			}
			if err := pool.QueryRow(ctx, `SELECT c.name || ', ' || c.status || ', ' || t.label FROM cge_tournaments c
				JOIN tournaments t USING (tournament_id) WHERE c.cge_tournament = 7001`).Scan(&page); err != nil {
				t.Fatal(err)
			}
			if page != "Lantern Open, Stage 1 of 11, 2031" {
				t.Errorf("CGE's page = %q, want it kept and linked to 2031 either way", page)
			}
		})
	}
}

func TestApplyCGEExtractNamesANewStageOrSeasonAsItsSiblings(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, setup string
		stage       int
		want        string
	}{
		{"a round after a named stage and a round", `
			INSERT INTO tournaments (series_id, label) SELECT series_id, '2031' FROM series WHERE slug = 'lantern_open';
			INSERT INTO stages (tournament_id, label, cge_tournament, cge_stage_number)
			SELECT t.tournament_id, x.label, 7001, x.n FROM tournaments t, (VALUES ('Qualification', 1), ('Round 1', 2)) AS x(label, n) WHERE t.label = '2031';
			INSERT INTO cge_tournaments (cge_tournament, name, status, series_id, tournament_id)
			SELECT 7001, 'Lantern Open', 'running', series_id, tournament_id FROM tournaments WHERE label = '2031'`,
			3, "2031: Qualification, Round 1, Round 2"},
		{"another CGE tournament's stage of the same number", `
			INSERT INTO tournaments (series_id, label) SELECT series_id, '2031' FROM series WHERE slug = 'lantern_open';
			INSERT INTO stages (tournament_id, label, cge_tournament, cge_stage_number) SELECT tournament_id, 'Stage 1', 7002, 1 FROM tournaments WHERE label = '2031';
			INSERT INTO cge_tournaments (cge_tournament, name, status, series_id, tournament_id)
			SELECT 7001, 'Lantern Open', 'running', series_id, tournament_id FROM tournaments WHERE label = '2031'`,
			1, "2031: Stage 1, Stage 1 (Lantern Open)"},
		{"a league's next season after one labelled with its year", `
			INSERT INTO tournaments (series_id, label) SELECT series_id, '4 (2026)' FROM series WHERE slug = 'lantern_open';
			INSERT INTO stages (tournament_id, label, cge_tournament, cge_stage_number) SELECT tournament_id, '', 7001, 4 FROM tournaments WHERE label = '4 (2026)';
			INSERT INTO cge_tournaments (cge_tournament, name, status, series_id) SELECT 7001, 'Lantern Open', 'running', series_id FROM series WHERE slug = 'lantern_open'`,
			5, "4 (2026): , 5: "},
		{"the next season of a CGE tournament that runs only a league's tiebreaks", `
			INSERT INTO tournaments (series_id, label) SELECT series_id, x.label FROM series, (VALUES ('4'), ('5')) AS x(label) WHERE slug = 'lantern_open';
			INSERT INTO stages (tournament_id, label, cge_tournament, cge_stage_number) SELECT tournament_id, '', 7000, label::int FROM tournaments WHERE label IN ('4', '5');
			INSERT INTO stages (tournament_id, label, cge_tournament, cge_stage_number) SELECT tournament_id, '2-way tiebreak', 7001, 4 FROM tournaments WHERE label = '4';
			INSERT INTO cge_tournaments (cge_tournament, name, status, series_id) SELECT 7001, 'Lantern Open', 'running', series_id FROM series WHERE slug = 'lantern_open'`,
			5, "4: , 2-way tiebreak, 5: , 2-way tiebreak"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool := migrated(t) // applies an extract to every game
			ctx := context.Background()
			if _, err := pool.Exec(ctx, `INSERT INTO series (slug, name) VALUES ('lantern_open', 'Lantern Open')`); err != nil {
				t.Fatal(err)
			}
			for _, q := range strings.Split(tt.setup, ";") {
				if _, err := pool.Exec(ctx, q); err != nil {
					t.Fatalf("%s: %v", q, err)
				}
			}
			seats := extractOf(7001, 300, "CODEGGGG", cgeDone(5, "eve", 1, 100), cgeDone(6, "fay", 2, 50))
			for i := range seats {
				seats[i].StageID, seats[i].StageNumber = 100+tt.stage, tt.stage
			}
			x := cgeextract.Extract{Seats: seats, Tournaments: map[int]cgeextract.Tournament{7001: {ID: 7001, Name: "Lantern Open", OrganiserID: 5}}}
			plan, err := PlanCGEExtract(ctx, pool, x, nil)
			if err != nil {
				t.Fatalf("PlanCGEExtract: %v", err)
			}
			if _, err := ApplyCGEExtract(ctx, pool, plan, CGEInput{Extract: x}); err != nil {
				t.Fatalf("ApplyCGEExtract: %v", err)
			}
			var got string
			if err := pool.QueryRow(ctx, `SELECT string_agg(se.label || ': ' || st.labels, ', ' ORDER BY se.label) FROM tournaments se
				JOIN series s USING (series_id), LATERAL (SELECT string_agg(label, ', ' ORDER BY label) AS labels FROM stages WHERE tournament_id = se.tournament_id) st
				WHERE s.slug = 'lantern_open'`).Scan(&got); err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("seasons and stages = %q, want %q", got, tt.want)
			}
		})
	}
}
