// A season's groups, for the Tournaments page: the standings of each group of a league, the points tables a run worked
// out for a tournament that adds points up, or the games of a group with neither.
package store

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
)

// SeasonTables is a season's groups: Groups those with a table, Teams the tables of one played by named teams, and Games
// the groups without a table. Stages are the stages to choose from, in the order played, a stage's parts before it and ""
// for the whole season last, and Stage the one these are of; a league played in one stage has none.
type SeasonTables struct {
	Groups []GroupTable
	Teams  []TeamTable
	Games  []GameGroup
	Stages []string
	Stage  string
	// ByMatches is whether Points are matches won, and Places how many of a pool get through, 0 for no pool.
	ByMatches bool
	Places    int
}

// GroupTable is the standings of one group of a season.
type GroupTable struct {
	Name, Division string
	// Top is whether its places are the podium, and Tiebreaker whether it only settles places of other groups.
	Top, Tiebreaker bool
	Finished        bool
	Rows            []TableRow
}

// TableRow is a player's line in a group's table.
type TableRow struct {
	Name string
	// Place is nil for a player of a running group with no finished game.
	Place  *int
	Points float64
	Games  int
	// Placings counts the games finished first, second, third and last at the table; TableSize is the most players one had.
	Placings  [4]int
	TableSize int
	// Medal is their place on the season's podium, 0 for none.
	Medal int
	// Standing is through, contending or out in a pool's second part, final or rounds in a whole season's table that ends
	// in a final, "" for none.
	Standing string
}

// stageChoice is a stage of a season to choose: its id, nil for the whole season, and the part of it, nil for all of it.
type stageChoice struct {
	label   string
	stage   *int64
	part    *string
	running bool
}

// SeasonTables returns the groups of a season of the shown tournament slug in a published run: those of stage, or when
// nil of the last stage being played, else of the last. It returns ErrRunNotFound for a run not published, and
// ErrTournamentNotFound for a season or stage without players.
func (r *RatingsReader) SeasonTables(ctx context.Context, run int64, slug, season string, stage *string) (SeasonTables, error) {
	if err := r.requirePublished(ctx, run); err != nil {
		return SeasonTables{}, err
	}
	fail := func(err error) (SeasonTables, error) {
		return SeasonTables{}, fmt.Errorf("reading %s's tables: %w", slug, err)
	}
	var tournament int64
	var teams, points bool
	err := r.pool.QueryRow(ctx, `
		SELECT se.tournament_id, EXISTS (SELECT FROM team_tables x WHERE x.run_id = $1 AND x.tournament_id = se.tournament_id), t.points_tables IS NOT NULL
		FROM series t JOIN tournaments se USING (series_id) WHERE t.slug = $2 AND se.label = $3 AND NOT t.is_group AND `+shownSeries,
		run, slug, season).Scan(&tournament, &teams, &points)
	if errors.Is(err, pgx.ErrNoRows) {
		return SeasonTables{}, ErrTournamentNotFound
	}
	if err != nil {
		return fail(err)
	}
	points = points && !teams
	choices, err := r.stageChoices(ctx, run, tournament, points)
	if err != nil {
		return fail(err)
	}
	at := chosenStage(choices, stage)
	if at < 0 {
		return SeasonTables{}, ErrTournamentNotFound
	}
	chosen := choices[at]
	got := SeasonTables{Stage: chosen.label}
	for _, c := range choices {
		got.Stages = append(got.Stages, c.label)
	}
	switch {
	case teams:
		got.Teams, err = r.teamTables(ctx, run, slug, season, *chosen.stage)
	case points:
		err = r.pointsTables(ctx, run, slug, season, tournament, chosen, &got)
	case chosen.label == "":
		got.Groups, err = r.leagueTables(ctx, run, slug, season)
	}
	if err != nil {
		return SeasonTables{}, err
	}
	if !points && len(choices) == 1 && chosen.label == "" && len(got.Groups)+len(got.Teams) > 0 {
		got.Stages = nil
	}
	if chosen.stage != nil && chosen.part == nil && len(got.Teams) == 0 {
		var tabled []string
		if !points {
			for _, g := range got.Groups {
				tabled = append(tabled, g.Name)
			}
		}
		if got.Games, err = r.gameGroups(ctx, run, *chosen.stage, tabled); err != nil {
			return fail(err)
		}
	}
	return got, nil
}

// stageChoices returns the stages of a season with players, in the order played, and with points those its points
// tables add: a stage's parts before it, and the whole season last. A league's main stage, without a label, is last too.
func (r *RatingsReader) stageChoices(ctx context.Context, run, tournament int64, points bool) ([]stageChoice, error) {
	rows, err := r.pool.Query(ctx, `
		WITH choice AS (
			SELECT stage_id, part FROM points_tables WHERE $3 AND run_id = $1 AND tournament_id = $2
			UNION SELECT st.stage_id, NULL FROM stages st WHERE st.tournament_id = $2 AND `+peopledStage+`)
		SELECT coalesce(c.part, st.label, '') AS label, c.stage_id, c.part, c.part IS NULL AND coalesce(st.cge_state = 'running', false)
		FROM choice c LEFT JOIN stages st USING (stage_id) LEFT JOIN catalogue_spans sp ON sp.run_id = $1 AND sp.stage_id = c.stage_id
		ORDER BY coalesce(c.part, st.label, '') = '', sp.first_game, st.cge_stage_number, c.stage_id, c.part`, run, tournament, points)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (stageChoice, error) {
		var c stageChoice
		return c, row.Scan(&c.label, &c.stage, &c.part, &c.running)
	})
}

// chosenStage returns the index of the choice labelled stage, or when nil of the last running, else the last; -1 for none.
func chosenStage(choices []stageChoice, stage *string) int {
	if stage != nil {
		return slices.IndexFunc(choices, func(c stageChoice) bool { return c.label == *stage })
	}
	for i, c := range slices.Backward(choices) {
		if c.running {
			return i
		}
	}
	return len(choices) - 1
}

// seasonsWithTables returns the labels of each tournament's seasons that SeasonTables has groups of, by slug.
func (r *RatingsReader) seasonsWithTables(ctx context.Context, slugs []string) (map[string][]string, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT t.slug, se.label FROM series t JOIN tournaments se USING (series_id)
		WHERE t.slug = ANY($1) AND EXISTS (SELECT FROM stages st WHERE st.tournament_id = se.tournament_id AND `+peopledStage+`)`, slugs)
	if err != nil {
		return nil, fmt.Errorf("reading the seasons with groups: %w", err)
	}
	got := map[string][]string{}
	var slug, season string
	_, err = pgx.ForEachRow(rows, []any{&slug, &season}, func() error {
		got[slug] = append(got[slug], season)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("reading the seasons with groups: %w", err)
	}
	return got, nil
}

// pointsTables gives got the points tables of a stage chosen: each group in place order, the top one first. The
// season's podium, where the stage ends it, leads the group its winner is in.
func (r *RatingsReader) pointsTables(ctx context.Context, run int64, slug, season string, tournament int64, chosen stageChoice, got *SeasonTables) error {
	fail := func(err error) error { return fmt.Errorf("reading %s's points tables: %w", slug, err) }
	if chosen.stage != nil {
		err := r.pool.QueryRow(ctx, `
			SELECT coalesce(r.rank_by = 'matches', false), CASE WHEN $3 THEN coalesce((SELECT places FROM stage_pools WHERE stage_id = $2), 0) ELSE 0 END
			FROM tournaments se JOIN series t USING (series_id) LEFT JOIN rulesets r ON r.ruleset_id = coalesce(se.ruleset_id, t.ruleset_id)
			WHERE se.tournament_id = $1`, tournament, *chosen.stage, chosen.part == nil).Scan(&got.ByMatches, &got.Places)
		if err != nil {
			return fail(err)
		}
	}
	rows, err := r.pool.Query(ctx, `
		SELECT coalesce(gr.name, ''), coalesce(gr.group_id, 0), x.finished, `+shownPlayer("p")+`, x.place, x.points, x.games, x.placings, x.table_size,
			coalesce(x.standing, '')
		FROM points_tables x JOIN players p USING (player_id) LEFT JOIN groups gr USING (group_id)
		WHERE x.run_id = $1 AND x.tournament_id = $2 AND x.stage_id IS NOT DISTINCT FROM $3 AND x.part IS NOT DISTINCT FROM $4
		ORDER BY gr.cge_group NULLS LAST, length(gr.name), gr.name, gr.group_id, x.place, p.name`, run, tournament, chosen.stage, chosen.part)
	if err != nil {
		return fail(err)
	}
	var g GroupTable
	var x TableRow
	var id, group int64
	var placings []int
	_, err = pgx.ForEachRow(rows, []any{&g.Name, &id, &g.Finished, &x.Name, &x.Place, &x.Points, &x.Games, &placings, &x.TableSize, &x.Standing}, func() error {
		if len(got.Groups) == 0 || id != group {
			got.Groups, group = append(got.Groups, g), id
		}
		x.Placings = [4]int(placings)
		into := &got.Groups[len(got.Groups)-1]
		into.Rows = append(into.Rows, x)
		return nil
	})
	if err != nil {
		return fail(err)
	}
	if chosen.part != nil || len(got.Groups) == 0 {
		return nil
	}
	if chosen.stage != nil {
		var later bool
		err := r.pool.QueryRow(ctx, `
			SELECT EXISTS (SELECT FROM catalogue_spans o JOIN stages l ON l.stage_id = o.stage_id
				WHERE o.run_id = $1 AND l.tournament_id = st.tournament_id
				AND (o.first_game, coalesce(l.cge_stage_number, 0), l.stage_id) > (sp.first_game, coalesce(st.cge_stage_number, 0), st.stage_id))
			FROM stages st JOIN catalogue_spans sp ON sp.run_id = $1 AND sp.stage_id = st.stage_id WHERE st.stage_id = $2`, run, *chosen.stage).Scan(&later)
		if err != nil {
			return fail(err)
		}
		if later {
			return nil
		}
	}
	seasons, _, err := r.seasonsWithPodiums(ctx, run, []string{slug})
	if err != nil {
		return fail(err)
	}
	for i := range got.Groups {
		if rows := got.Groups[i].Rows; slices.ContainsFunc(rows, func(x TableRow) bool { return medalIn(seasons[slug], season, x.Name) == 1 }) {
			addMedals(rows, seasons[slug], season)
			got.Groups[i].Top = true
			followPodium(rows)
		}
	}
	return nil
}

// followPodium gives the rows with a medal its place, and the others none of the places the medals fill.
func followPodium(rows []TableRow) {
	medals := 0
	for i := range rows {
		if rows[i].Medal > 0 {
			medals++
			rows[i].Place = ptrTo(rows[i].Medal)
		} else if rows[i].Place != nil && *rows[i].Place <= medals {
			rows[i].Place = ptrTo(medals + 1)
		}
	}
}

// leagueTables returns the tables of a league's season: the highest division first and tiebreakers last, each in place
// order, the podium's order in the top division; none for a season without standings.
func (r *RatingsReader) leagueTables(ctx context.Context, run int64, slug, season string) ([]GroupTable, error) {
	rows, err := r.pool.Query(ctx, `
		WITH standing AS MATERIALIZED (
			SELECT * FROM tournament_standings WHERE run_id = $1 AND series = $2 AND ($3 = season::text OR starts_with($3, season || ' ('))),
		seat AS (
			SELECT x.group_label, s.player_id, s.place, count(*) OVER (PARTITION BY s.game_id) AS size,
				max(s.place) OVER (PARTITION BY s.game_id) AS last
			FROM tournament_games x JOIN games g ON g.game_id = x.match_id JOIN seats s USING (game_id)
			WHERE x.run_id = $1 AND x.series = $2 AND x.season = (SELECT min(season) FROM standing) AND NOT x.tiebreak AND g.state = 'played'),
		played AS (
			SELECT group_label, player_id, count(*) FILTER (WHERE place = 1) AS firsts, count(*) FILTER (WHERE place = 2 AND place < last) AS seconds,
				count(*) FILTER (WHERE place > 2 AND place < last) AS thirds, count(*) FILTER (WHERE place > 1 AND place = last) AS lasts, max(size) AS size
			FROM seat GROUP BY group_label, player_id),
		member AS (
			SELECT DISTINCT d.division, d.group_label, m.player_id
			FROM standing d JOIN series t ON t.slug = d.series JOIN tournaments se ON se.series_id = t.series_id AND se.label = $3
			JOIN stages st USING (tournament_id) JOIN groups gr ON gr.stage_id = st.stage_id AND gr.name = d.group_label
			JOIN group_members m USING (group_id)
			WHERE NOT d.finished AND NOT EXISTS (SELECT 1 FROM standing o WHERE o.group_label = d.group_label AND o.player_id = m.player_id)),
		line AS (
			SELECT division, group_label, player_id, place, points, games, finished FROM standing
			UNION ALL SELECT division, group_label, player_id, NULL, 0, 0, false FROM member)
		SELECT l.group_label, l.division, l.division = ANY(t.top_divisions), NOT l.division = ANY(t.divisions), l.finished,
			`+shownPlayer("p")+`, l.place, l.points, l.games,
			coalesce(y.firsts, 0), coalesce(y.seconds, 0), coalesce(y.thirds, 0), coalesce(y.lasts, 0), coalesce(y.size, 0)
		FROM line l JOIN series t ON t.slug = $2 JOIN players p USING (player_id) LEFT JOIN played y USING (group_label, player_id)
		WHERE NOT t.is_group AND `+shownSeries+`
		ORDER BY array_position(t.divisions, l.division) NULLS LAST, l.division, length(l.group_label), l.group_label, l.place NULLS LAST, p.name`, run, slug, season)
	if err != nil {
		return nil, fmt.Errorf("reading %s's tables: %w", slug, err)
	}
	var groups []GroupTable
	var g GroupTable
	var x TableRow
	_, err = pgx.ForEachRow(rows, []any{&g.Name, &g.Division, &g.Top, &g.Tiebreaker, &g.Finished, &x.Name, &x.Place, &x.Points, &x.Games,
		&x.Placings[0], &x.Placings[1], &x.Placings[2], &x.Placings[3], &x.TableSize}, func() error {
		if len(groups) == 0 || groups[len(groups)-1].Name != g.Name {
			groups = append(groups, g)
		}
		last := &groups[len(groups)-1]
		last.Rows = append(last.Rows, x)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("reading %s's tables: %w", slug, err)
	}
	if len(groups) == 0 {
		return nil, nil
	}
	seasons, _, err := r.seasonsWithPodiums(ctx, run, []string{slug})
	if err != nil {
		return nil, fmt.Errorf("reading %s's podiums: %w", slug, err)
	}
	for _, g := range groups {
		if g.Top {
			addMedals(g.Rows, seasons[slug], season)
		}
	}
	return groups, nil
}

// addMedals gives rows their medals in t's season and puts those with one first, in the podium's order.
func addMedals(rows []TableRow, t *CatalogueTournament, season string) {
	for i := range rows {
		if rows[i].Name != DeletedPlayer {
			rows[i].Medal = medalIn(t, season, rows[i].Name)
		}
	}
	slices.SortStableFunc(rows, func(a, b TableRow) int {
		if a.Medal == 0 || b.Medal == 0 {
			return btoi(a.Medal == 0) - btoi(b.Medal == 0)
		}
		return cmp.Compare(a.Medal, b.Medal)
	})
}
