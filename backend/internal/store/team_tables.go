// A season's team tables, for the Tournaments page: the teams a run placed by their players' points.
package store

import (
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
)

// TeamTable is the teams of a group, or of the groups they are spread over. Division is a league's, and Top whether
// its places are the podium.
type TeamTable struct {
	Name, Division string
	Top, Finished  bool
	Rows           []TeamRow
}

// TeamRow is a team's line in a table: its place on the season's podium is Medal, 0 for none, and Ruling why the
// organisers put it there among level teams, "" without one.
type TeamRow struct {
	Name    string
	Place   int
	Points  float64
	Medal   int
	Ruling  string
	Players []TeamPlayer
}

// TeamPlayer is a player of a team, with their points and whether those count for it.
type TeamPlayer struct {
	Name    string
	Points  float64
	Counted bool
}

// teamTables returns the team tables of a season of the shown tournament slug: of stage, or the last when nil, and
// for a season of one stage with no name every table, by division. The season's podium is that of the last stage's
// first table. It returns ErrTournamentNotFound for a season or stage with none.
func (r *RatingsReader) teamTables(ctx context.Context, run int64, slug, season string, stage *string) (SeasonTables, error) {
	fail := func(err error) (SeasonTables, error) {
		return SeasonTables{}, fmt.Errorf("reading %s's team tables: %w", slug, err)
	}
	rows, err := r.pool.Query(ctx, `
		SELECT st.stage_id, st.label FROM series t JOIN tournaments se USING (series_id) JOIN stages st USING (tournament_id)
		WHERE t.slug = $2 AND se.label = $3 AND NOT t.is_group AND `+shownSeries+`
		  AND EXISTS (SELECT FROM team_tables x WHERE x.run_id = $1 AND x.stage_id = st.stage_id)
		ORDER BY st.cge_stage_number NULLS FIRST, st.stage_id`, run, slug, season)
	if err != nil {
		return fail(err)
	}
	var ids []int64
	var labels []string
	var id int64
	var label string
	if _, err = pgx.ForEachRow(rows, []any{&id, &label}, func() error {
		ids, labels = append(ids, id), append(labels, label)
		return nil
	}); err != nil {
		return fail(err)
	}
	at := len(ids) - 1
	if stage != nil {
		at = slices.Index(labels, *stage)
	}
	if at < 0 {
		return SeasonTables{}, ErrTournamentNotFound
	}
	got := SeasonTables{Stages: labels, Stage: labels[at]}
	league := len(labels) == 1 && labels[0] == ""
	if league {
		got.Stages = nil
	}
	rows, err = r.pool.Query(ctx, `
		SELECT x.group_id, x.name, CASE WHEN $3 THEN regexp_replace(x.name, '\s*[0-9]+$', '') ELSE '' END,
			x.finished, m.name, x.place, x.points, coalesce(ru.reason, ''),
			coalesce((SELECT min(d.place) FROM tournament_derived_podiums d WHERE $4 AND d.run_id = $1 AND d.series = $5 AND d.season = $6
				AND d.source = 'team_points' AND d.player_id = ANY(x.player_ids)), 0),
			ARRAY(SELECT `+shownPlayer("p")+` FROM unnest(x.player_ids) WITH ORDINALITY u (player_id, n) JOIN players p USING (player_id) ORDER BY u.n),
			x.player_points, st.team_scorers
		FROM team_tables x JOIN teams m USING (team_id) JOIN stages st ON st.stage_id = x.stage_id JOIN groups gr ON gr.group_id = x.group_id
		LEFT JOIN team_rulings ru ON ru.team_id = x.team_id AND ru.stage_id = x.stage_id
		WHERE x.run_id = $1 AND x.stage_id = $2
		ORDER BY gr.cge_group NULLS LAST, x.group_id, x.place, m.name`, run, ids[at], league, at == len(ids)-1, slug, season)
	if err != nil {
		return fail(err)
	}
	var t TeamTable
	var x TeamRow
	var group, last int64
	var names []string
	var points []float64
	var scorers int
	_, err = pgx.ForEachRow(rows, []any{&group, &t.Name, &t.Division, &t.Finished, &x.Name, &x.Place, &x.Points, &x.Ruling, &x.Medal, &names, &points, &scorers}, func() error {
		if len(got.Teams) == 0 || group != last {
			got.Teams, last = append(got.Teams, t), group
		}
		x.Players = make([]TeamPlayer, len(names))
		for i := range names {
			x.Players[i] = TeamPlayer{Name: names[i], Points: points[i], Counted: i < scorers}
		}
		into := &got.Teams[len(got.Teams)-1]
		into.Rows = append(into.Rows, x)
		into.Top = into.Top || x.Medal > 0
		return nil
	})
	if err != nil {
		return fail(err)
	}
	return got, nil
}
