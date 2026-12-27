// A league season's tables: the standings of each of its groups, for the Tournaments page.
package store

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
)

// GroupTable is the standings of one group of a league's season.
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
}

// SeasonTables returns the tables of a season of the shown tournament slug in a published run: the highest division
// first and tiebreakers last, each in place order, the podium's order in the top division. It returns
// ErrRunNotFound for a run not published, and ErrTournamentNotFound for a season without standings.
func (r *RatingsReader) SeasonTables(ctx context.Context, run int64, slug, season string) ([]GroupTable, error) {
	if err := r.requirePublished(ctx, run); err != nil {
		return nil, err
	}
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
