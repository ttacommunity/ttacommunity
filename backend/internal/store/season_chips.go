// A season's chips, for a tournament played for them, as a run counted them.
package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// SeasonChips is the stages a season played for chips has had so far, in order, with every player's chips.
type SeasonChips struct {
	Stages  []ChipStage
	Players []ChipPlayer
}

// ChipStage is a stage by CGE's number for it, and whether it is over.
type ChipStage struct {
	Number   int
	Label    string
	Finished bool
}

// ChipPlayer is a player's chips, those in play included; nil when a table's stake was not known. Stage is the last
// they were in, and Place their place in the latest (nil for one not in it). InPlay and Pot are nil once their game
// is over, and Out is why they are not in the next stage, nil for one still in. After is their chips after each
// stage, nil for one not over or that they were not in. List is their figures in the run's monthly ratings.
type ChipPlayer struct {
	Name        string
	Stage       int
	Place       *int
	Chips       *float64
	InPlay, Pot *int
	Cashback    float64
	Out         *string
	After       []*float64
	List        *ListFigures
}

// SeasonChips returns the chips of a season of the shown tournament slug in a published run: the players of the
// latest stage by place, then those out before it, the last to go out first. A hidden player is left out. It returns
// ErrRunNotFound for a run not published, and ErrTournamentNotFound for a season not played for chips.
func (r *RatingsReader) SeasonChips(ctx context.Context, run int64, slug, season string) (SeasonChips, error) {
	if err := r.requirePublished(ctx, run); err != nil {
		return SeasonChips{}, err
	}
	fail := func(err error) (SeasonChips, error) {
		return SeasonChips{}, fmt.Errorf("reading %s's chips: %w", slug, err)
	}
	var id int64
	err := r.pool.QueryRow(ctx, `SELECT se.tournament_id FROM tournaments se JOIN series t USING (series_id)
		WHERE t.slug = $1 AND se.label = $2 AND `+shownSeries, slug, season).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return SeasonChips{}, ErrTournamentNotFound
	}
	if err != nil {
		return fail(err)
	}
	rows, err := r.pool.Query(ctx, `
		SELECT st.cge_stage_number, st.label, bool_and(c.finished) FROM chip_counts c JOIN stages st USING (stage_id)
		WHERE c.run_id = $1 AND c.tournament_id = $2 GROUP BY 1, 2 ORDER BY 1`, run, id)
	if err != nil {
		return fail(err)
	}
	var got SeasonChips
	if got.Stages, err = pgx.CollectRows(rows, pgx.RowToStructByPos[ChipStage]); err != nil {
		return fail(err)
	}
	if len(got.Stages) == 0 {
		return SeasonChips{}, ErrTournamentNotFound
	}
	rows, err = r.pool.Query(ctx, `
		WITH lines AS MATERIALIZED (
			SELECT c.*, st.cge_stage_number AS n FROM chip_counts c JOIN stages st USING (stage_id)
			WHERE c.run_id = $1 AND c.tournament_id = $2
		), latest AS (SELECT DISTINCT ON (player_id) * FROM lines ORDER BY player_id, n DESC),
		after AS (SELECT player_id, jsonb_object_agg(n, chips) FILTER (WHERE finished) AS chips FROM lines GROUP BY 1)
		SELECT p.name, l.n, CASE WHEN l.n = $3 THEN l.place END, l.chips, l.in_play, l.pot, l.cashback, l.out, coalesce(a.chips, '{}'),
			w.rating, w.rd, w.c_rating, w.rank
		FROM latest l JOIN after a USING (player_id) JOIN players p USING (player_id)
		LEFT JOIN rating_windows w ON w.run_id = $1 AND w.model_type = 'glicko2_daneo' AND w.player_count = 0
			AND w.delta_window = 'list' AND w.player_id = p.player_id
		WHERE `+notHiddenPlayer+`
		ORDER BY l.n DESC, l.place NULLS LAST, w.rank NULLS LAST, lower(p.name)`, run, id, got.Stages[len(got.Stages)-1].Number)
	if err != nil {
		return fail(err)
	}
	got.Players, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (ChipPlayer, error) {
		var p ChipPlayer
		var after map[int]*float64
		var rating, rd, c *float64
		var rank *int
		err := row.Scan(&p.Name, &p.Stage, &p.Place, &p.Chips, &p.InPlay, &p.Pot, &p.Cashback, &p.Out, &after, &rating, &rd, &c, &rank)
		for _, s := range got.Stages {
			p.After = append(p.After, after[s.Number])
		}
		if rank != nil {
			p.List = &ListFigures{Rating: *rating, RD: *rd, CRating: *c, Rank: *rank}
		}
		return p, err
	})
	if err != nil {
		return fail(err)
	}
	return got, nil
}
