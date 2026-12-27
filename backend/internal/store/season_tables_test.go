//go:build integration

package store

import (
	"context"
	"errors"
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
	groups, err := reader.SeasonTables(context.Background(), run, league, "1")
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

	groups, err := NewRatingsReader(asReader(t, pool)).SeasonTables(context.Background(), run, league, "1")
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

		groups, err := NewRatingsReader(asReader(t, pool)).SeasonTables(context.Background(), run, league, "1")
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

	groups, err := NewRatingsReader(asReader(t, pool)).SeasonTables(context.Background(), run, league, "1")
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
	if _, err := NewRatingsReader(asReader(t, pool)).SeasonTables(context.Background(), run, league, "1"); !errors.Is(err, ErrTournamentNotFound) {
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
