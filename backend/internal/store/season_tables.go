// A season's tables, for the Tournaments page: the standings of each group of a league, or the points tables a run
// worked out for a tournament that adds points up.
package store

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
)

// SeasonTables is a season's tables: Groups', or Teams' where it is played by named teams. Stages are the stages to choose from, in the order played, a stage's parts
// before it and "" for the whole season last, and Stage the one Groups are of; a league's season has none.
type SeasonTables struct {
	Groups []GroupTable
	Stages []string
	Stage  string
	// ByMatches is whether Points are matches won, and Places how many of a pool get through, 0 for no pool.
	ByMatches bool
	Places    int
	Teams     []TeamTable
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

// SeasonTables returns the tables of a season of the shown tournament slug in a published run: those of stage, or of
// the last stage when nil, where it has points tables, else its league's. It returns ErrRunNotFound for a run not
// published, and ErrTournamentNotFound for a season or stage without tables.
func (r *RatingsReader) SeasonTables(ctx context.Context, run int64, slug, season string, stage *string) (SeasonTables, error) {
	if err := r.requirePublished(ctx, run); err != nil {
		return SeasonTables{}, err
	}
	if got, err := r.teamTables(ctx, run, slug, season, stage); err == nil || !errors.Is(err, ErrTournamentNotFound) {
		return got, err
	}
	var points bool
	if err := r.pool.QueryRow(ctx, "SELECT EXISTS (SELECT FROM series WHERE slug = $1 AND points_tables IS NOT NULL)", slug).Scan(&points); err != nil {
		return SeasonTables{}, fmt.Errorf("reading %s's tables: %w", slug, err)
	}
	if points {
		return r.pointsTables(ctx, run, slug, season, stage)
	}
	if stage != nil {
		return SeasonTables{}, ErrTournamentNotFound
	}
	groups, err := r.leagueTables(ctx, run, slug, season)
	return SeasonTables{Groups: groups}, err
}

// seasonsWithTables returns the labels of each tournament's seasons that SeasonTables has tables of in a run, by slug.
func (r *RatingsReader) seasonsWithTables(ctx context.Context, run int64, slugs []string) (map[string][]string, error) {
	rows, err := r.pool.Query(ctx, `
		WITH league AS MATERIALIZED (
			SELECT DISTINCT series, season::text AS season FROM tournament_standings WHERE run_id = $1 AND series = ANY($2)),
		pointed AS MATERIALIZED (SELECT DISTINCT tournament_id FROM points_tables WHERE run_id = $1),
		teamed AS MATERIALIZED (SELECT DISTINCT tournament_id FROM team_tables WHERE run_id = $1)
		SELECT t.slug, se.label FROM series t JOIN tournaments se USING (series_id)
		WHERE t.slug = ANY($2) AND CASE WHEN se.tournament_id IN (SELECT tournament_id FROM teamed) THEN true
			WHEN t.points_tables IS NOT NULL THEN se.tournament_id IN (SELECT tournament_id FROM pointed)
			ELSE t.results_rules IS DISTINCT FROM 'worlds' AND (t.slug, split_part(se.label, ' (', 1)) IN (SELECT series, season FROM league) END`, run, slugs)
	if err != nil {
		return nil, fmt.Errorf("reading the seasons with tables: %w", err)
	}
	got := map[string][]string{}
	var slug, season string
	_, err = pgx.ForEachRow(rows, []any{&slug, &season}, func() error {
		got[slug] = append(got[slug], season)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("reading the seasons with tables: %w", err)
	}
	return got, nil
}

// pointsTables returns the points tables of a season's stage, the last when nil: each group in place order, the top
// one first. The season's podium, where the stage ends it, leads the group its winner is in.
func (r *RatingsReader) pointsTables(ctx context.Context, run int64, slug, season string, stage *string) (SeasonTables, error) {
	fail := func(err error) (SeasonTables, error) {
		return SeasonTables{}, fmt.Errorf("reading %s's points tables: %w", slug, err)
	}
	var tournament int64
	var got SeasonTables
	var stages []*int64
	var parts []*string
	err := r.pool.QueryRow(ctx, `
		SELECT se.tournament_id, r.rank_by = 'matches', x.stages, x.parts, x.labels
		FROM series t JOIN tournaments se USING (series_id) JOIN rulesets r ON r.ruleset_id = coalesce(se.ruleset_id, t.ruleset_id)
		CROSS JOIN LATERAL (
			SELECT array_agg(p.stage_id ORDER BY sp.first_game, st.cge_stage_number, st.stage_id, p.part) AS stages,
				array_agg(p.part ORDER BY sp.first_game, st.cge_stage_number, st.stage_id, p.part) AS parts,
				array_agg(coalesce(p.part, st.label, '') ORDER BY sp.first_game, st.cge_stage_number, st.stage_id, p.part) AS labels
			FROM (SELECT DISTINCT stage_id, part FROM points_tables WHERE run_id = $1 AND tournament_id = se.tournament_id) p
			LEFT JOIN stages st USING (stage_id) LEFT JOIN catalogue_spans sp ON sp.run_id = $1 AND sp.stage_id = p.stage_id) x
		WHERE t.slug = $2 AND se.label = $3 AND NOT t.is_group AND x.stages IS NOT NULL AND `+shownSeries,
		run, slug, season).Scan(&tournament, &got.ByMatches, &stages, &parts, &got.Stages)
	if errors.Is(err, pgx.ErrNoRows) {
		return SeasonTables{}, ErrTournamentNotFound
	}
	if err != nil {
		return fail(err)
	}
	at := len(stages) - 1
	if stage != nil {
		if at = slices.Index(got.Stages, *stage); at < 0 {
			return SeasonTables{}, ErrTournamentNotFound
		}
	}
	got.Stage = got.Stages[at]
	if stages[at] == nil {
		got.ByMatches = false
	} else if parts[at] == nil {
		if err := r.pool.QueryRow(ctx, "SELECT coalesce((SELECT places FROM stage_pools WHERE stage_id = $1), 0)", *stages[at]).Scan(&got.Places); err != nil {
			return fail(err)
		}
	}
	rows, err := r.pool.Query(ctx, `
		SELECT coalesce(gr.name, ''), coalesce(gr.group_id, 0), x.finished, `+shownPlayer("p")+`, x.place, x.points, x.games, x.placings, x.table_size,
			coalesce(x.standing, '')
		FROM points_tables x JOIN players p USING (player_id) LEFT JOIN groups gr USING (group_id)
		WHERE x.run_id = $1 AND x.tournament_id = $2 AND x.stage_id IS NOT DISTINCT FROM $3 AND x.part IS NOT DISTINCT FROM $4
		ORDER BY gr.cge_group NULLS LAST, length(gr.name), gr.name, gr.group_id, x.place, p.name`, run, tournament, stages[at], parts[at])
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
	if parts[at] != nil {
		return got, nil
	}
	if stages[at] != nil {
		var later bool
		err := r.pool.QueryRow(ctx, `
			SELECT EXISTS (SELECT FROM catalogue_spans o JOIN stages l ON l.stage_id = o.stage_id
				WHERE o.run_id = $1 AND l.tournament_id = st.tournament_id
				AND (o.first_game, coalesce(l.cge_stage_number, 0), l.stage_id) > (sp.first_game, coalesce(st.cge_stage_number, 0), st.stage_id))
			FROM stages st JOIN catalogue_spans sp ON sp.run_id = $1 AND sp.stage_id = st.stage_id WHERE st.stage_id = $2`, run, *stages[at]).Scan(&later)
		if err != nil {
			return fail(err)
		}
		if later {
			return got, nil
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
	return got, nil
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
// order, the podium's order in the top division.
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
		return nil, ErrTournamentNotFound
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
