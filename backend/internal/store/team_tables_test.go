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

// addTeamTable gives a stage's group (its games' tournament 1 season) a table in run named table: a team a place, with
// its players, whose points fall from 6. The stage counts one player a team.
func addTeamTable(t *testing.T, pool *pgxpool.Pool, run int64, slug, stage, group, table string, teams ...[]string) {
	t.Helper()
	exec(t, pool, "counting a player a team", `UPDATE stages x SET team_scorers = 1 FROM tournaments JOIN series USING (series_id)
		WHERE x.tournament_id = tournaments.tournament_id AND slug = $1`, slug)
	for i, players := range teams {
		ensurePlayers(t, pool, players[1:]...)
		exec(t, pool, "adding a team", `
			WITH g AS (SELECT tournament_id, stage_id, group_id FROM series JOIN tournaments USING (series_id) JOIN stages x USING (tournament_id)
				JOIN groups gr USING (stage_id) WHERE slug = $2 AND x.label = $3 AND gr.name = $4),
			m AS (INSERT INTO teams (tournament_id, name) SELECT tournament_id, $5 FROM g
				ON CONFLICT (tournament_id, name) DO UPDATE SET name = excluded.name RETURNING team_id)
			INSERT INTO team_tables (run_id, tournament_id, stage_id, group_id, name, team_id, place, points, player_ids, player_points, finished)
			SELECT $1, tournament_id, stage_id, group_id, $6, team_id, $7, 6, x.ids, x.points, true FROM g, m,
				(SELECT array_agg(player_id ORDER BY n) AS ids, array_agg(7.0 - n ORDER BY n) AS points
				 FROM unnest($8::text[]) WITH ORDINALITY u (name, n) JOIN players USING (name)) x`,
			run, slug, stage, group, players[0], table, i+1, players[1:])
	}
}

func teamsIn(tables []TeamTable) string {
	var got []string
	for _, t := range tables {
		for _, r := range t.Rows {
			got = append(got, fmt.Sprintf("%s/%s %d %s", t.Division, t.Name, r.Place, r.Name))
		}
	}
	return strings.Join(got, ", ")
}

func TestALeaguesTeamTablesComeTogetherByDivision(t *testing.T) {
	pool := shared(t)
	b := build(pool, "team league")
	run := publishedRun(t, pool)
	league, ann, bob, cat := b.n("duel_curve"), b.n("ann"), b.n("bob"), b.n("cat")
	addSampleGames(t, pool, game{b.n("g1"), league, "1", "", "Oak A", 1, day("2024-01-05")}, game{b.n("g2"), league, "1", "", "Elm 1A", 1, day("2024-01-05")})
	exec(t, pool, "numbering the groups", `UPDATE groups gr SET cge_group = gr.group_id + CASE gr.name WHEN 'Oak A' THEN 1000000000 ELSE 1500000000 END
		FROM stages JOIN tournaments USING (tournament_id) JOIN series USING (series_id) WHERE gr.stage_id = stages.stage_id AND slug = $1`, league)
	addTeamTable(t, pool, run, league, "", "Oak A", "Oak", []string{"Red", ann, bob}, []string{"Blue", cat})
	addTeamTable(t, pool, run, league, "", "Elm 1A", "Elm 1", []string{"Green", b.n("dan")})
	exec(t, pool, "a podium", `INSERT INTO tournament_derived_podiums (run_id, series, season, place, player_id, finished, source)
		SELECT $1, $2, '1', 1, player_id, '2024-01-05', 'team_points' FROM players WHERE name = ANY($3)`, run, league, []string{ann, bob})
	exec(t, pool, "a ruling", `INSERT INTO team_rulings (team_id, stage_id, place, reason) SELECT team_id, stage_id, 2, 'drew lots'
		FROM teams JOIN stages USING (tournament_id) JOIN tournaments USING (tournament_id) JOIN series USING (series_id) WHERE slug = $1 AND teams.name = 'Blue'`, league)
	withSpans(t, pool, run)
	reader := NewRatingsReader(asReader(t, pool))

	got, err := reader.SeasonTables(context.Background(), run, league, "1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := "Oak/Oak 1 Red, Oak/Oak 2 Blue, Elm/Elm 1 1 Green"; teamsIn(got.Teams) != want || len(got.Stages) != 0 {
		t.Fatalf("teams = %q, stages %q; want %q and no stages", teamsIn(got.Teams), got.Stages, want)
	}
	red, blue := got.Teams[0].Rows[0], got.Teams[0].Rows[1]
	if want := []TeamPlayer{{ann, 6, true}, {bob, 5, false}}; !slices.Equal(red.Players, want) {
		t.Errorf("Red's players = %+v, want %+v: only the best counts", red.Players, want)
	}
	if red.Medal != 1 || blue.Medal != 0 || !got.Teams[0].Top || got.Teams[1].Top {
		t.Errorf("medals %d and %d, top %v and %v; want gold for Red, in the only top table", red.Medal, blue.Medal, got.Teams[0].Top, got.Teams[1].Top)
	}
	if blue.Ruling != "drew lots" {
		t.Errorf("Blue's ruling = %q, want its reason", blue.Ruling)
	}
	c, err := reader.CatalogueTournament(context.Background(), run, league)
	if err != nil || len(c.Seasons) != 1 || !c.Seasons[0].Tables {
		t.Errorf("seasons = %+v, %v; want one with tables", c.Seasons, err)
	}
}

func TestACupsTeamTablesComeAStageAtATime(t *testing.T) {
	pool := shared(t)
	b := build(pool, "team cup")
	run := publishedRun(t, pool)
	cup, ann, bob := b.n("duel_curve"), b.n("ann"), b.n("bob")
	addSampleGames(t, pool, game{b.n("g1"), cup, "1", "Quads", "Quad 1", 1, day("2024-01-05")}, game{b.n("g2"), cup, "1", "Final", "Final", 1, day("2024-02-05")})
	exec(t, pool, "numbering the stages", `UPDATE stages x SET cge_tournament = x.tournament_id + 1000000, cge_stage_number = CASE x.label WHEN 'Quads' THEN 1 ELSE 2 END
		FROM tournaments se JOIN series USING (series_id) WHERE se.tournament_id = x.tournament_id AND slug = $1`, cup)
	addTeamTable(t, pool, run, cup, "Quads", "Quad 1", "Quad 1", []string{"Blue", bob}, []string{"Red", ann})
	addTeamTable(t, pool, run, cup, "Final", "Final", "Final", []string{"Red", ann}, []string{"Blue", bob})
	exec(t, pool, "a podium", `INSERT INTO tournament_derived_podiums (run_id, series, season, place, player_id, finished, source)
		SELECT $1, $2, '1', 1, player_id, '2024-02-05', 'team_points' FROM players WHERE name = $3`, run, cup, ann)
	reader := NewRatingsReader(asReader(t, pool))

	tests := []struct {
		name  string
		stage *string
		want  string
		top   bool
	}{
		{"the last stage unless asked, with the podium", nil, "/Final 1 Red, /Final 2 Blue", true},
		{"the stage asked for, with no medals", ptr("Quads"), "/Quad 1 1 Blue, /Quad 1 2 Red", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := reader.SeasonTables(context.Background(), run, cup, "1", tt.stage)
			if err != nil || !slices.Equal(got.Stages, []string{"Quads", "Final"}) || teamsIn(got.Teams) != tt.want || got.Teams[0].Top != tt.top {
				t.Errorf("SeasonTables = %+v, %v; want %q, top %v, and both stages in order", got, err, tt.want, tt.top)
			}
		})
	}
	if _, err := reader.SeasonTables(context.Background(), run, cup, "1", ptr("Never")); !errors.Is(err, ErrTournamentNotFound) {
		t.Errorf("SeasonTables of an unknown stage = %v, want ErrTournamentNotFound", err)
	}
}
