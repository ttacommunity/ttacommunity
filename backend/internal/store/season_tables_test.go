//go:build integration

package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// standing is a player's row in a league group's standings.
type standing struct {
	Division, Group, Player string
	Place                   int
	Finished                bool
}

// addStandings makes league a league with the divisions Gold, on top, and Silver, and adds its season 1 standings.
func addStandings(t *testing.T, pool *pgxpool.Pool, run int64, league string, rows ...standing) {
	t.Helper()
	exec(t, pool, "ordering the divisions", `UPDATE series SET kind = 'league', divisions = '{Gold,Silver}', division_tiers = '{1,2}', top_divisions = '{Gold}' WHERE slug = $1`, league)
	for _, r := range rows {
		ensurePlayers(t, pool, r.Player)
		exec(t, pool, "adding a standing", `
			INSERT INTO tournament_standings (run_id, series, season, division, group_label, place, points, games, placings, finished, player_id)
			SELECT $1, $2, 1, $3, $4, $5, 3, 1, '{1}', $6, player_id FROM players WHERE name = $7`,
			run, league, r.Division, r.Group, r.Place, r.Finished, r.Player)
	}
}

func TestSeasonTablesGiveThePlaceAndPlacingsOfThePlayersResults(t *testing.T) {
	pool := shared(t)
	b := build(pool, "tables match results")
	run := publishedRun(t, pool)
	league, ann, bob, cat := b.n("duel_curve"), b.n("ann"), b.n("bob"), b.n("cat")
	addSampleGames(t, pool, game{b.n("g"), league, "1", "", "Silver 1", 1, day("2024-01-05")})
	setSeats(t, pool, b.n("g"), Seat{ann, 9}, Seat{bob, 7}, Seat{cat, 5})
	addStandings(t, pool, run, league, standing{"Silver", "Silver 1", ann, 1, true}, standing{"Silver", "Silver 1", bob, 2, true}, standing{"Silver", "Silver 1", cat, 3, true})
	exec(t, pool, "counting the game", `
		INSERT INTO tournament_games (run_id, match_id, series, season, name_season, division, group_label, division_source)
		SELECT $1, game_id, $2, 1, 1, 'Silver', 'Silver 1', 'name' FROM games WHERE name = $3`, run, league, b.n("g"))
	withSpans(t, pool, run)

	reader := NewRatingsReader(asReader(t, pool))
	tables, err := reader.SeasonTables(context.Background(), run, league, "1", nil)
	groups := tables.Groups
	if err != nil || len(groups) != 1 || len(groups[0].Rows) != 3 {
		t.Fatalf("SeasonTables = %+v, %v; want 1 group of 3", groups, err)
	}
	for _, row := range groups[0].Rows {
		_, results, err := reader.PlayerResults(context.Background(), run, row.Name)
		if err != nil || len(results) != 1 {
			t.Fatalf("PlayerResults(%s) = %+v, %v; want 1", row.Name, results, err)
		}
		if r := results[0]; !samePtr(row.Place, r.Place) || row.Placings != r.Placings || row.TableSize != r.TableSize {
			t.Errorf("%s = place %v, %v of %d; their results say %v, %v of %d", row.Name, orNone(row.Place), row.Placings, row.TableSize, orNone(r.Place), r.Placings, r.TableSize)
		}
	}
}

func TestSeasonTablesListTheHighestDivisionFirstAndTiebreakersLast(t *testing.T) {
	pool := shared(t)
	b := build(pool, "tables order")
	run := publishedRun(t, pool)
	league := b.n("duel_curve")
	addSampleGames(t, pool, game{b.n("g"), league, "1", "", "Gold", 1, day("2024-01-05")})
	addStandings(t, pool, run, league,
		standing{"Best Silver", "Best Silver", b.n("a"), 1, true}, standing{"Silver", "Silver 10", b.n("b"), 1, true},
		standing{"Silver", "Silver 9", b.n("c"), 1, true}, standing{"Gold", "Gold", b.n("d"), 1, true})
	withSpans(t, pool, run)

	tables, err := NewRatingsReader(asReader(t, pool)).SeasonTables(context.Background(), run, league, "1", nil)
	groups := tables.Groups
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, g := range groups {
		got = append(got, g.Name)
		if g.Tiebreaker != (g.Name == "Best Silver") || g.Top != (g.Name == "Gold") {
			t.Errorf("%s = tiebreaker %v, top %v", g.Name, g.Tiebreaker, g.Top)
		}
	}
	if s := joined(got, func(s string) string { return s }); s != joined([]string{"Gold", "Silver 9", "Silver 10", "Best Silver"}, func(s string) string { return s }) {
		t.Errorf("groups = %v, want Gold, Silver 9, Silver 10, Best Silver", got)
	}
}

func TestARunningGroupListsItsPlayersWithoutAGameLast(t *testing.T) {
	for _, finished := range []bool{false, true} {
		pool := shared(t)
		b := build(pool, "tables running")
		run := publishedRun(t, pool)
		league, ann, bob := b.n("duel_curve"), b.n("ann"), b.n("bob")
		addSampleGames(t, pool, game{b.n("g"), league, "1", "", "Silver 1", 1, day("2024-01-05")})
		addStandings(t, pool, run, league, standing{"Silver", "Silver 1", ann, 1, finished})
		ensurePlayers(t, pool, bob)
		exec(t, pool, "removing the sample's members", `
			DELETE FROM group_members WHERE group_id IN (SELECT group_id FROM groups JOIN stages USING (stage_id) JOIN tournaments USING (tournament_id)
				JOIN series s USING (series_id) WHERE s.slug = $1)`, league)
		exec(t, pool, "adding a member", `
			INSERT INTO group_members (group_id, player_id)
			SELECT gr.group_id, p.player_id FROM groups gr JOIN stages USING (stage_id) JOIN tournaments USING (tournament_id) JOIN series s USING (series_id), players p
			WHERE s.slug = $1 AND p.name = $2`, league, bob)
		withSpans(t, pool, run)

		tables, err := NewRatingsReader(asReader(t, pool)).SeasonTables(context.Background(), run, league, "1", nil)
		groups := tables.Groups
		if err != nil || len(groups) != 1 {
			t.Fatalf("SeasonTables = %+v, %v; want 1 group", groups, err)
		}
		rows := groups[0].Rows
		if finished && len(rows) != 1 {
			t.Errorf("a finished group = %+v, want only %s", rows, ann)
		}
		if !finished && (len(rows) != 2 || rows[1].Name != bob || rows[1].Place != nil || rows[1].Games != 0) {
			t.Errorf("a running group = %+v, want %s last, without a place", rows, bob)
		}
	}
}

func TestTheTopDivisionIsOrderedByItsPodium(t *testing.T) {
	pool := shared(t)
	b := build(pool, "tables podium")
	run := publishedRun(t, pool)
	league, ann, bob := b.n("duel_curve"), b.n("ann"), b.n("bob")
	addSampleGames(t, pool, game{b.n("g"), league, "1", "", "Gold", 1, day("2024-01-05")})
	addStandings(t, pool, run, league, standing{"Gold", "Gold", ann, 1, true}, standing{"Gold", "Gold", bob, 2, true})
	addPodiums(t, pool, podium{Cup: league, Season: "1", Place: 1, Player: bob, Source: "sheet", Finished: day("2024-02-01")},
		podium{Cup: league, Season: "1", Place: 2, Player: ann, Source: "sheet", Finished: day("2024-02-01")})
	withSpans(t, pool, run)

	tables, err := NewRatingsReader(asReader(t, pool)).SeasonTables(context.Background(), run, league, "1", nil)
	groups := tables.Groups
	if err != nil || len(groups) != 1 || len(groups[0].Rows) != 2 {
		t.Fatalf("SeasonTables = %+v, %v; want 1 group of 2", groups, err)
	}
	if rows := groups[0].Rows; rows[0].Name != bob || rows[0].Medal != 1 || rows[1].Medal != 2 {
		t.Errorf("rows = %+v, want %s first with gold and %s second with silver", rows, bob, ann)
	}
}

func TestSeasonTablesNeedASeasonWithStandings(t *testing.T) {
	pool := shared(t)
	b := build(pool, "tables none")
	run := publishedRun(t, pool)
	league := b.n("duel_curve")
	addSampleGames(t, pool, game{b.n("g"), league, "1", "", "Gold", 1, day("2024-01-05")})
	withSpans(t, pool, run)
	if _, err := NewRatingsReader(asReader(t, pool)).SeasonTables(context.Background(), run, league, "1", nil); !errors.Is(err, ErrTournamentNotFound) {
		t.Errorf("SeasonTables = %v, want ErrTournamentNotFound", err)
	}
}

func TestATournamentSaysWhichSeasonsHaveTables(t *testing.T) {
	pool := shared(t)
	b := build(pool, "tables said")
	run := publishedRun(t, pool)
	league := b.n("duel_curve")
	addSampleGames(t, pool, game{b.n("g"), league, "1", "", "Gold", 1, day("2024-01-05")}, game{b.n("h"), league, "2", "", "Gold", 1, day("2024-04-05")})
	addStandings(t, pool, run, league, standing{"Gold", "Gold", b.n("ann"), 1, true})
	withSpans(t, pool, run)

	got, err := NewRatingsReader(asReader(t, pool)).CatalogueTournament(context.Background(), run, league)
	if err != nil || len(got.Seasons) != 2 {
		t.Fatalf("CatalogueTournament = %+v, %v; want 2 seasons", got.Seasons, err)
	}
	for _, s := range got.Seasons {
		if want := s.Label == "1"; s.Tables != want {
			t.Errorf("season %s has tables = %v, want %v", s.Label, s.Tables, want)
		}
	}
}

// addPointsTable gives a stage's group (its games' tournament 1 season) a table in run, its players in place order.
func addPointsTable(t *testing.T, pool *pgxpool.Pool, run int64, slug, stage, group, standing string, places map[string]int) {
	t.Helper()
	exec(t, pool, "setting points tables", "UPDATE series SET points_tables = 'groups' WHERE slug = $1", slug)
	for name, place := range places {
		ensurePlayers(t, pool, name)
		exec(t, pool, "adding a line", `
			INSERT INTO points_tables (run_id, tournament_id, stage_id, group_id, player_id, place, points, games, placings, table_size, standing, finished)
			SELECT $1, tournament_id, stage_id, group_id, player_id, $5, 10 - $5, 2, '{1,0,0,1}', 3, nullif($6, ''), true
			FROM series JOIN tournaments USING (series_id) JOIN stages x USING (tournament_id) JOIN groups gr USING (stage_id), players p
			WHERE slug = $2 AND x.label = $3 AND gr.name = $4 AND p.name = $7`, run, slug, stage, group, place, standing, name)
	}
}

func TestSeasonTablesGiveOneStagesPointsTables(t *testing.T) {
	pool := shared(t)
	b := build(pool, "points tables")
	run := publishedRun(t, pool)
	cup, ann, bob, cat := b.n("duel_curve"), b.n("ann"), b.n("bob"), b.n("cat")
	addSampleGames(t, pool,
		game{b.n("g1"), cup, "1", "Early", "A", 1, day("2024-01-05")},
		game{b.n("g2"), cup, "1", "Late", "B", 2, day("2024-02-05")})
	exec(t, pool, "giving a ruleset", "UPDATE series SET ruleset_id = (SELECT min(ruleset_id) FROM rulesets WHERE rank_by = 'points') WHERE slug = $1", cup)
	addPointsTable(t, pool, run, cup, "Early", "A", "", map[string]int{ann: 1, bob: 2, cat: 2})
	addPointsTable(t, pool, run, cup, "Late", "B", "through", map[string]int{bob: 1, ann: 2})
	withSpans(t, pool, run)
	reader := NewRatingsReader(asReader(t, pool))

	tests := []struct {
		name  string
		stage *string
		want  string
	}{
		{"the last stage unless asked", nil, "Late B: 1 bob through, 2 ann through"},
		{"the stage asked for, level players sharing a place", ptr("Early"), "Early A: 1 ann , 2 bob , 2 cat "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := reader.SeasonTables(context.Background(), run, cup, "1", tt.stage)
			if err != nil || len(got.Groups) != 1 || !slices.Equal(got.Stages, []string{"Early", "Late"}) {
				t.Fatalf("SeasonTables = %+v, %v; want one group and both stages, the first played first", got, err)
			}
			var rows []string
			for _, x := range got.Groups[0].Rows {
				rows = append(rows, fmt.Sprintf("%d %s %s", *x.Place, map[string]string{ann: "ann", bob: "bob", cat: "cat"}[x.Name], x.Standing))
			}
			if line := got.Stage + " " + got.Groups[0].Name + ": " + strings.Join(rows, ", "); line != tt.want {
				t.Errorf("got = %q, want %q", line, tt.want)
			}
		})
	}
	if _, err := reader.SeasonTables(context.Background(), run, cup, "1", ptr("Never")); !errors.Is(err, ErrTournamentNotFound) {
		t.Errorf("SeasonTables of an unknown stage = %v, want ErrTournamentNotFound", err)
	}
}

func TestAStageBeforeTheFinalKeepsItsOwnOrder(t *testing.T) {
	pool := shared(t)
	b := build(pool, "own order")
	run := publishedRun(t, pool)
	cup, ann, bob := b.n("duel_curve"), b.n("ann"), b.n("bob")
	addSampleGames(t, pool, game{b.n("g1"), cup, "1", "Groups", "A", 1, day("2024-01-05")}, game{b.n("g2"), cup, "1", "Final", "B", 1, day("2024-03-05")})
	exec(t, pool, "giving a ruleset", "UPDATE series SET ruleset_id = (SELECT min(ruleset_id) FROM rulesets WHERE rank_by = 'points') WHERE slug = $1", cup)
	addPointsTable(t, pool, run, cup, "Groups", "A", "", map[string]int{ann: 1, bob: 2})
	withSpans(t, pool, run)
	exec(t, pool, "a final bob won", `INSERT INTO tournament_derived_podiums (run_id, series, season, place, player_id, finished, source)
		SELECT $1, $2, '1', 1, player_id, '2024-03-05', 'final' FROM players WHERE name = $3`, run, cup, bob)

	got, err := NewRatingsReader(asReader(t, pool)).SeasonTables(context.Background(), run, cup, "1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if rows := got.Groups[0].Rows; rows[0].Name != ann || rows[1].Medal != 0 {
		t.Errorf("rows = %+v; want ann first and no medals, as the final came later", rows)
	}
}

func TestSeasonTablesGiveAWholeSeasonAfterItsStages(t *testing.T) {
	pool := shared(t)
	b := build(pool, "whole season")
	run := publishedRun(t, pool)
	cup, ann, bob := b.n("duel_curve"), b.n("ann"), b.n("bob")
	addSampleGames(t, pool, game{b.n("g1"), cup, "1", "Final", "A", 1, day("2024-01-05")})
	exec(t, pool, "giving a ruleset", `WITH r AS (INSERT INTO rulesets (name, podium, rank_by) VALUES ($2, 'top_group', 'matches') RETURNING ruleset_id)
		UPDATE series SET ruleset_id = r.ruleset_id FROM r WHERE slug = $1`, cup, b.n("matches won"))
	addPointsTable(t, pool, run, cup, "Final", "A", "", map[string]int{ann: 1, bob: 2})
	exec(t, pool, "adding the whole season", `
		INSERT INTO points_tables (run_id, tournament_id, player_id, place, points, games, placings, table_size, standing, finished)
		SELECT run_id, tournament_id, player_id, place, 5, 9, placings, 2, 'final', true FROM points_tables
		WHERE run_id = $1 AND tournament_id = (SELECT tournament_id FROM tournaments JOIN series USING (series_id) WHERE slug = $2)`, run, cup)
	withSpans(t, pool, run)
	reader := NewRatingsReader(asReader(t, pool))

	for _, tt := range []struct {
		name  string
		stage *string
		want  string
	}{
		{"the whole season unless asked, by points", nil, `"" of ["Final" ""], by matches false: 5 final`},
		{"its final, by matches won", ptr("Final"), `"Final" of ["Final" ""], by matches true: 9 `},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := reader.SeasonTables(context.Background(), run, cup, "1", tt.stage)
			if err != nil || len(got.Groups) != 1 {
				t.Fatalf("SeasonTables = %+v, %v; want one table", got, err)
			}
			first := got.Groups[0].Rows[0]
			if line := fmt.Sprintf("%q of %q, by matches %v: %v %s", got.Stage, got.Stages, got.ByMatches, first.Points, first.Standing); line != tt.want {
				t.Errorf("got = %s, want %s", line, tt.want)
			}
		})
	}
}

func TestAPoolsPartsAreStagesToChooseBeforeIt(t *testing.T) {
	pool := shared(t)
	b := build(pool, "pool parts")
	run := publishedRun(t, pool)
	cup, ann := b.n("duel_curve"), b.n("ann")
	addSampleGames(t, pool, game{b.n("g1"), cup, "1", "Opening", "A", 1, day("2024-01-05")}, game{b.n("g2"), cup, "1", "Next", "B", 1, day("2024-02-05")})
	exec(t, pool, "giving a ruleset", "UPDATE series SET ruleset_id = (SELECT min(ruleset_id) FROM rulesets WHERE rank_by = 'points') WHERE slug = $1", cup)
	addPointsTable(t, pool, run, cup, "Opening", "A", "through", map[string]int{ann: 1})
	exec(t, pool, "making the stage a pool", `INSERT INTO stage_pools (stage_id, first_part, second_part, skip_points, first_places, places, timeouts)
		SELECT stage_id, 'Part A', 'Part B', 9, 3, 2, 3 FROM points_tables JOIN tournaments USING (tournament_id) JOIN series USING (series_id) WHERE run_id = $1 AND slug = $2`, run, cup)
	exec(t, pool, "adding its parts", `
		INSERT INTO points_tables (run_id, tournament_id, stage_id, group_id, part, player_id, place, points, games, placings, table_size, finished)
		SELECT run_id, tournament_id, stage_id, group_id, v.part, player_id, 1, v.points, 1, placings, 3, true
		FROM points_tables JOIN tournaments USING (tournament_id) JOIN series USING (series_id), (VALUES ('Part B', 4), ('Part A', 5)) v (part, points)
		WHERE run_id = $1 AND slug = $2`, run, cup)
	addPointsTable(t, pool, run, cup, "Next", "B", "", map[string]int{ann: 1})
	withSpans(t, pool, run)

	for stage, want := range map[string]string{"Part A": "5 of 0 places", "Part B": "4 of 0 places", "Opening": "9 through of 2 places"} {
		got, err := NewRatingsReader(asReader(t, pool)).SeasonTables(context.Background(), run, cup, "1", ptr(stage))
		if err != nil || len(got.Groups) != 1 || len(got.Groups[0].Rows) != 1 || !slices.Equal(got.Stages, []string{"Part A", "Part B", "Opening", "Next"}) {
			t.Fatalf("SeasonTables of %s = %+v, %v; want one line, and the parts before their stage", stage, got, err)
		}
		x := got.Groups[0].Rows[0]
		if line := strings.Join(strings.Fields(fmt.Sprintf("%v %s of %d places", x.Points, x.Standing, got.Places)), " "); line != want {
			t.Errorf("%s: got = %q, want %q", stage, line, want)
		}
	}
}

func TestSeasonsWithTables(t *testing.T) {
	pool := shared(t)
	b := build(pool, "seasons with tables")
	run := publishedRun(t, pool)
	league, cup := b.n("duel_curve"), b.n("wimbledon")
	addSampleGames(t, pool, game{b.n("g1"), league, "1 (2024)", "", "Gold 1", 1, day("2024-01-05")}, game{b.n("g2"), league, "2", "", "Gold 1", 1, day("2024-03-05")},
		game{b.n("g3"), cup, "1", "Early", "A", 1, day("2024-01-05")}, game{b.n("g4"), cup, "2", "Early", "A", 1, day("2024-04-05")})
	addStandings(t, pool, run, league, standing{"Gold", "Gold 1", b.n("ann"), 1, true})
	exec(t, pool, "tabling a season", `UPDATE series SET points_tables = 'groups' WHERE slug = $1`, cup)
	exec(t, pool, "adding a line", `
		INSERT INTO points_tables (run_id, tournament_id, player_id, place, points, games, placings, table_size, finished)
		SELECT $1, tournament_id, 1, 1, 1, 1, '{1,0,0,0}', 2, true FROM tournaments JOIN series USING (series_id) WHERE slug = $2 AND label = '1'`, run, cup)
	reader := NewRatingsReader(asReader(t, pool))
	read := func() string {
		got, err := reader.seasonsWithTables(context.Background(), run, []string{league, cup})
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprintf("league %q, cup %q", got[league], got[cup])
	}

	if got, want := read(), `league ["1 (2024)"], cup ["1"]`; got != want {
		t.Errorf("got = %s, want %s", got, want)
	}
	exec(t, pool, "turning the tables off", "UPDATE series SET points_tables = NULL WHERE slug = $1", cup)
	if got, want := read(), `league ["1 (2024)"], cup []`; got != want {
		t.Errorf("with the cup's tables off, got = %s, want %s", got, want)
	}
}
