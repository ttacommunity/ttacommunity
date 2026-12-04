// How many games and players each season and stage of a tournament holds, for admin's seasons card.
package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// SeasonCount is how many games a season holds, how many of them were played, and how many players are in them,
// across its stages (a season without stages has one, unnamed), and each stage's.
type SeasonCount struct {
	Season                   string
	Games, Finished, Players int
	Stages                   []StageCount
}

// StageCount is one stage's number (CGE's, else the last number in its label, else 0), how many games it holds and
// how many of them were played, and how many players are in them.
type StageCount struct {
	Stage                    string
	Number                   int
	Games, Finished, Players int
}

// SeasonCounts returns each season of the tournament slug with its games and players, and each stage's, in label
// order; ErrNoTournament when there is no such tournament.
func (a *AdminStore) SeasonCounts(ctx context.Context, slug string) ([]SeasonCount, error) {
	var id int64
	if err := a.pool.QueryRow(ctx, "SELECT series_id FROM series WHERE slug = $1", slug).Scan(&id); errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoTournament
	} else if err != nil {
		return nil, fmt.Errorf("counting %s's games: %w", slug, err)
	}
	rows, err := a.pool.Query(ctx, `
		WITH st AS (SELECT s.stage_id, s.label, t.label AS season, t.tournament_id,
		                   coalesce(s.cge_stage_number, substring(s.label FROM '([0-9]+)[^0-9]*$')::int, 0) AS number
		            FROM stages s JOIN tournaments t USING (tournament_id) WHERE t.series_id = $1),
		-- Each stage's games, then each game's seats, by index (OFFSET 0 keeps them so): joined plainly, a series of
		-- many small seasons has every game and seat read.
		g AS MATERIALIZED (SELECT st.stage_id, x.game_id, x.state FROM st CROSS JOIN LATERAL
		      (SELECT g.game_id, g.state FROM groups gr JOIN games g USING (group_id) WHERE gr.stage_id = st.stage_id OFFSET 0) x),
		sp AS (SELECT DISTINCT g.stage_id, x.player_id FROM g CROSS JOIN LATERAL
		       (SELECT s.player_id FROM seats s WHERE s.game_id = g.game_id OFFSET 0) x),
		gc AS (SELECT stage_id, count(*)::int AS games, (count(*) FILTER (WHERE state = 'played'))::int AS finished
		       FROM g GROUP BY stage_id),
		pc AS (SELECT stage_id, count(*)::int AS players FROM sp GROUP BY stage_id),
		season AS (SELECT st.tournament_id, count(DISTINCT sp.player_id)::int AS players FROM sp JOIN st USING (stage_id) GROUP BY 1)
		SELECT st.season, st.label, st.number, coalesce(gc.games, 0), coalesce(gc.finished, 0), coalesce(pc.players, 0),
		       coalesce(sn.players, 0)
		FROM st LEFT JOIN gc USING (stage_id) LEFT JOIN pc USING (stage_id) LEFT JOIN season sn USING (tournament_id)
		ORDER BY st.season, st.stage_id`, id)
	if err != nil {
		return nil, fmt.Errorf("counting %s's games: %w", slug, err)
	}
	var out []SeasonCount
	var r stageCountRow
	if _, err := pgx.ForEachRow(rows, []any{&r.season, &r.stage.Stage, &r.stage.Number, &r.stage.Games, &r.stage.Finished, &r.stage.Players, &r.seasonPlayers}, func() error {
		out = addStageCount(out, r)
		return nil
	}); err != nil {
		return nil, fmt.Errorf("counting %s's games: %w", slug, err)
	}
	return out, nil
}

// stageCountRow is one stage's counts, with its season and the season's players.
type stageCountRow struct {
	season        string
	seasonPlayers int
	stage         StageCount
}

// addStageCount adds a stage's counts to out, starting its season when it is not the last one there, and adding its
// games and finished games to the season's.
func addStageCount(out []SeasonCount, r stageCountRow) []SeasonCount {
	if len(out) == 0 || out[len(out)-1].Season != r.season {
		out = append(out, SeasonCount{Season: r.season, Players: r.seasonPlayers, Stages: []StageCount{}})
	}
	c := &out[len(out)-1]
	c.Games += r.stage.Games
	c.Finished += r.stage.Finished
	c.Stages = append(c.Stages, r.stage)
	return out
}
