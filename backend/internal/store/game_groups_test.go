//go:build integration

package store

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestAStageGivesItsGroupsWithoutATable(t *testing.T) {
	pool := shared(t)
	b := build(pool, "groups without a table")
	run := publishedRun(t, pool)
	cup, ann, bob, cat := b.n("duel_curve"), b.n("ann"), b.n("bob"), b.n("cat")
	addSampleGames(t, pool,
		game{b.n("g1"), cup, "1", "Early", "A", 1, day("2024-01-05")}, game{b.n("g2"), cup, "1", "Early", "B", 1, day("2024-01-05")},
		game{b.n("g3"), cup, "1", "Early", "C", 1, day("2024-01-06")}, game{b.n("g4"), cup, "1", "Early", "D", 1, day("2024-01-06")},
		game{b.n("g5"), cup, "1", "Late", "E", 1, day("2024-02-05")})
	setSeats(t, pool, b.n("g2"), Seat{ann, 90}, Seat{bob, 70}, Seat{cat, 0})
	setOutcome(t, pool, b.n("g2"), cat, "resigned")
	setSeats(t, pool, b.n("g3"), Seat{ann, 9}, Seat{bob, 7})
	setGameState(t, pool, b.n("g3"), "running")
	setGameState(t, pool, b.n("g4"), "never_played")
	hideAccount(t, pool, bob, "deleted")
	addPointsTable(t, pool, run, cup, "Early", "A", "", map[string]int{ann: 1})
	exec(t, pool, "leaving the groups' players to their games", `DELETE FROM group_members WHERE group_id IN (SELECT group_id FROM groups JOIN stages USING (stage_id)
		JOIN tournaments USING (tournament_id) JOIN series USING (series_id) WHERE slug = $1)`, cup)
	withSpans(t, pool, run)

	got, err := NewRatingsReader(asReader(t, pool)).SeasonTables(context.Background(), run, cup, "1", ptr("Early"))
	if err != nil {
		t.Fatal(err)
	}

	var lines []string
	for _, g := range got.Games {
		var seats []string
		for _, s := range g.Games[0].Seats {
			score := "no score"
			if s.Score != nil {
				score = fmt.Sprint(*s.Score)
			}
			place := "-"
			if s.Place != nil {
				place = fmt.Sprint(*s.Place)
			}
			seats = append(seats, strings.TrimSpace(fmt.Sprintf("%s %s %s %s", place, b.plain(s.Name), score, s.Outcome)))
		}
		lines = append(lines, fmt.Sprintf("%s %s: %s", g.Name, g.Status, strings.Join(seats, ", ")))
	}
	want := []string{"B finished: 1 ann 90, 2 Deleted player 70, 3 cat no score resigned", "C running: - Deleted player no score, - ann no score"}
	if !slices.Equal(lines, want) {
		t.Errorf("groups = %q, want %q: A has a table and D was never played", lines, want)
	}
	if len(got.Groups) != 1 || got.Groups[0].Name != "A" || !slices.Equal(got.Stages, []string{"Early", "Late"}) {
		t.Errorf("tables = %+v of stages %q, want A's, and both stages to choose", got.Groups, got.Stages)
	}
}

func TestALeaguesGamesInItsTablesAreNotListedAgain(t *testing.T) {
	pool := shared(t)
	b := build(pool, "league one group")
	run := publishedRun(t, pool)
	league := b.n("duel_curve")
	addSampleGames(t, pool, game{b.n("g1"), league, "1", "", "", 1, day("2024-01-05")}, game{b.n("g2"), league, "1", "", "Gold 2", 1, day("2024-01-06")})
	addStandings(t, pool, run, league, standing{"Gold", "Gold 1", b.n("ann"), 1, true})
	exec(t, pool, "counting a game of the group without a name", `
		INSERT INTO tournament_games (run_id, match_id, series, season, name_season, division, group_label, division_source)
		SELECT $1, game_id, $2, 1, 1, 'Gold', 'Gold 1', 'name' FROM games WHERE name = $3`, run, league, b.n("g1"))
	withSpans(t, pool, run)

	got, err := NewRatingsReader(asReader(t, pool)).SeasonTables(context.Background(), run, league, "1", nil)
	if err != nil || len(got.Groups) != 1 {
		t.Fatalf("SeasonTables = %+v, %v; want Gold 1's table", got, err)
	}
	if len(got.Games) != 1 || got.Games[0].Name != "Gold 2" {
		t.Errorf("groups without a table = %+v, want only Gold 2: Gold 1's table has the other's games", got.Games)
	}
}

func TestALeaguesTiebreakStagesAreChosenBeforeItsTables(t *testing.T) {
	pool := shared(t)
	b := build(pool, "league tiebreaks")
	run := publishedRun(t, pool)
	league := b.n("duel_curve")
	addSampleGames(t, pool, game{b.n("g1"), league, "1", "", "Gold", 1, day("2024-01-05")}, game{b.n("g2"), league, "1", "Tiebreak", "Best Gold", 1, day("2024-02-05")})
	addStandings(t, pool, run, league, standing{"Gold", "Gold", b.n("ann"), 1, true})
	withSpans(t, pool, run)

	for stage, want := range map[string]string{"": "tables 1, games 0", "Tiebreak": "tables 0, games 1"} {
		got, err := NewRatingsReader(asReader(t, pool)).SeasonTables(context.Background(), run, league, "1", &stage)
		if err != nil || !slices.Equal(got.Stages, []string{"Tiebreak", ""}) {
			t.Fatalf("SeasonTables of %q = %+v, %v; want its tables last to choose", stage, got, err)
		}
		if line := fmt.Sprintf("tables %d, games %d", len(got.Groups), len(got.Games)); line != want {
			t.Errorf("stage %q: got = %s, want %s", stage, line, want)
		}
	}
}
