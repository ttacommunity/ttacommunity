// How far CGE says a group, a stage or a season has got, from what the sync holds of its groups.
package store

import (
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
)

// CGEProgress is how far CGE says a group, a stage or a season has got: its state in CGE's own word, as the last
// sync read it, with its games by CGE's state.
type CGEProgress struct {
	State                                  string
	Prepared, Running, Cancelled, Finished int
}

// add adds o's games to p's.
func (p *CGEProgress) add(o CGEProgress) {
	p.Prepared, p.Running, p.Cancelled, p.Finished = p.Prepared+o.Prepared, p.Running+o.Running, p.Cancelled+o.Cancelled, p.Finished+o.Finished
}

// in returns p as the progress of something in state, nil for no state: no sync has read it.
func (p CGEProgress) in(state *string) *CGEProgress {
	if state == nil {
		return nil
	}
	p.State = *state
	return &p
}

// groupGames is the SQL columns of the games, by CGE's state, of the groups aliased gr.
const groupGames = `coalesce(sum(gr.games_prepared), 0), coalesce(sum(gr.games_running), 0), coalesce(sum(gr.games_cancelled), 0), coalesce(sum(gr.games_finished), 0)`

// games returns where a row's groupGames columns go.
func (p *CGEProgress) games() []any {
	return []any{&p.Prepared, &p.Running, &p.Cancelled, &p.Finished}
}

// PoolOver is the most players a group names: a group of more is a pool, which gives only how many it has.
const PoolOver = 12

// StageGroup is a group of a stage: its progress (nil for one no sync has read), how many players it has, and
// them in name order, one with a deleted or banned CGE account as DeletedPlayer; none for a pool (PoolOver).
type StageGroup struct {
	Name        string
	Progress    *CGEProgress
	Players     []string
	PlayerCount int
}

// CatalogueStageGroups returns the groups, in name order, of the stage labelled stage of season of the shown
// tournament slug, one whose games have not started included. It returns ErrRunNotFound for a run not published,
// and ErrTournamentNotFound for a hidden or unknown tournament, season or stage.
func (r *RatingsReader) CatalogueStageGroups(ctx context.Context, run int64, slug, season, stage string) ([]StageGroup, error) {
	if err := r.requirePublished(ctx, run); err != nil {
		return nil, err
	}
	var id int64
	err := r.pool.QueryRow(ctx, `SELECT st.stage_id FROM stages st JOIN tournaments se USING (tournament_id) JOIN series t USING (series_id)
		WHERE t.slug = $1 AND se.label = $2 AND st.label = $3 AND NOT t.is_group AND `+shownSeries, slug, season, stage).Scan(&id)
	if err == pgx.ErrNoRows {
		return nil, ErrTournamentNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("finding %s's stage: %w", slug, err)
	}
	rows, err := r.pool.Query(ctx, `
		SELECT gr.name, gr.cge_state, `+groupGames+`, coalesce((
			SELECT array_agg(x.name ORDER BY x.name) FROM (
				SELECT `+shownPlayer("p")+` AS name FROM group_members m JOIN players p USING (player_id) WHERE m.group_id = gr.group_id) x), '{}')
		FROM groups gr WHERE gr.stage_id = $1 GROUP BY gr.group_id, gr.name, gr.cge_state ORDER BY gr.name, gr.group_id`, id)
	if err != nil {
		return nil, fmt.Errorf("reading %s's groups: %w", slug, err)
	}
	groups, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (StageGroup, error) {
		var g StageGroup
		var games CGEProgress
		var state *string
		err := row.Scan(append([]any{&g.Name, &state}, append(games.games(), &g.Players)...)...)
		g.Progress, g.PlayerCount = games.in(state), len(g.Players)
		if g.PlayerCount > PoolOver {
			g.Players = []string{}
		}
		return g, err
	})
	if err != nil {
		return nil, fmt.Errorf("reading %s's groups: %w", slug, err)
	}
	return groups, nil
}

// addProgress gives each season of the tournament slug (with ids, in the same order) and each of its stages CGE's
// state for it and its groups' games. A season's state, current stage and number of stages are those of the one
// CGE tournament that is the season, else its state is its only stage's. A stage with no played game, which the
// run's spans lack, is added when a sync has read it.
func (r *RatingsReader) addProgress(ctx context.Context, slug string, seasons []CatalogueSeason, ids []int64) error {
	at := make(map[int64]int, len(ids))
	for i, id := range ids {
		at[id] = i
	}
	rows, err := r.pool.Query(ctx, `
		SELECT st.tournament_id, st.label, st.cge_state, `+groupGames+`
		FROM stages st JOIN tournaments se USING (tournament_id) JOIN series t USING (series_id) LEFT JOIN groups gr USING (stage_id)
		WHERE t.slug = $1 GROUP BY st.stage_id, st.tournament_id, st.label, st.cge_state ORDER BY st.stage_id`, slug)
	if err != nil {
		return err
	}
	var season int64
	var label string
	var state *string
	var games CGEProgress
	total := make([]CGEProgress, len(seasons))
	only := make([]*string, len(seasons))
	count := make([]int, len(seasons))
	_, err = pgx.ForEachRow(rows, append([]any{&season, &label, &state}, games.games()...), func() error {
		i, ok := at[season]
		if !ok {
			return nil
		}
		count[i]++
		only[i] = state
		if state == nil {
			return nil
		}
		total[i].add(games)
		stages := seasons[i].Stages
		j := slices.IndexFunc(stages, func(s CatalogueStage) bool { return s.Label == label })
		if j < 0 {
			stages, j = append(stages, CatalogueStage{Label: label}), len(stages)
		}
		stages[j].Progress = games.in(state)
		seasons[i].Stages = stages
		return nil
	})
	if err != nil {
		return err
	}
	for i := range seasons {
		if count[i] == 1 {
			seasons[i].Progress = total[i].in(only[i])
		}
	}
	rows, err = r.pool.Query(ctx, `
		SELECT c.tournament_id, min(c.cge_state), min(c.current_stage), min(c.stages_total)
		FROM cge_tournaments c JOIN tournaments se USING (tournament_id) JOIN series t ON t.series_id = se.series_id
		WHERE t.slug = $1 GROUP BY c.tournament_id HAVING count(*) = 1`, slug)
	if err != nil {
		return err
	}
	var current, stages *int
	_, err = pgx.ForEachRow(rows, []any{&season, &state, &current, &stages}, func() error {
		if i, ok := at[season]; ok {
			seasons[i].Progress, seasons[i].CurrentStage, seasons[i].StagesTotal = total[i].in(state), current, stages
		}
		return nil
	})
	return err
}
