// Who is out of a knockout still going on, and in which stage they went out.
package store

import (
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
)

// stagePlayed is a stage of a CGE tournament with the players who were in it: its number there, and our season and
// label of it.
type stagePlayed struct {
	Number  int
	Season  int64
	Label   string
	Players []int64
}

// wentOut is the stage a player went out of a knockout in: its number on CGE, and our label of it.
type wentOut struct {
	Number int
	Label  string
}

// eliminatedBefore returns where each player no longer in a knockout went out, given who is in the stage it is at,
// whether that stage has started, and the stages before it, oldest first. Until it starts, everyone in the last one
// counts as still in: those through to the next join it one by one. It looks back a stage at a time for as long as
// everyone in a stage was in the one before, in one season: new players mean another knockout began, or that the
// tournament is not one.
func eliminatedBefore(at []int64, started bool, before []stagePlayed) map[int64]wentOut {
	out, next := map[int64]wentOut{}, at
	in := make(map[int64]bool, len(at))
	for _, p := range at {
		in[p] = true
	}
	for i := len(before) - 1; i >= 0 && len(next) > 0; i-- {
		st := before[i]
		was := make(map[int64]bool, len(st.Players))
		for _, p := range st.Players {
			was[p] = true
		}
		if st.Season != before[len(before)-1].Season || slices.ContainsFunc(next, func(p int64) bool { return !was[p] }) {
			break
		}
		if i == len(before)-1 && !started {
			in = was
		}
		for _, p := range st.Players {
			if _, later := out[p]; !later && !in[p] {
				out[p] = wentOut{st.Number, st.Label}
			}
		}
		next = st.Players
	}
	return out
}

// querier is what reads rows: a pool or a transaction.
type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// eliminated returns, for each of the current tournaments given by CGE's id, who is out of it (eliminatedBefore), by
// our player. Only one whose season's rules give it to the last stage's winner can have any, and only when everyone
// in the stage it is at is a player of ours.
func eliminated(ctx context.Context, q querier, cgeTournaments []int) (map[int]map[int64]wentOut, error) {
	rows, err := q.Query(ctx, `
		WITH at AS (
			SELECT t.cge_tournament, s.stage_number, s.cge_state NOT IN ('planned', 'preparing') AS started FROM cge_sign_up_tournaments t JOIN LATERAL `+stageAt+` s ON true
			WHERE t.cge_tournament = ANY($1) AND t.cge_state <> 'finished' AND s.players_read_at IS NOT NULL
		), still AS (
			SELECT a.cge_tournament, array_agg(i.player_id) AS players
			FROM at a JOIN cge_sign_ups u USING (cge_tournament, stage_number) LEFT JOIN cge_ids i USING (cge_id)
			WHERE u.status IN ('joined', 'waiting')
			GROUP BY 1 HAVING count(*) = count(i.player_id)
		), ours AS (
			SELECT cge_tournament, cge_stage_number AS n, stage_id FROM stages WHERE cge_tournament = ANY($1)
			UNION SELECT cge_tournament, cge_stage_number, stage_id FROM groups WHERE cge_tournament = ANY($1)
		), played AS (
			SELECT gr.cge_tournament, gr.cge_stage_number AS n, s.player_id
			FROM groups gr JOIN games g USING (group_id) JOIN seats s USING (game_id) WHERE gr.cge_tournament = ANY($1)
			UNION SELECT u.cge_tournament, u.stage_number, i.player_id
			FROM cge_sign_ups u JOIN cge_ids i USING (cge_id) WHERE u.cge_tournament = ANY($1) AND u.status = 'joined'
		)
		SELECT a.cge_tournament, a.started, still.players, o.n, se.tournament_id, st.label, (SELECT array_agg(p.player_id) FROM played p WHERE p.cge_tournament = o.cge_tournament AND p.n = o.n)
		FROM at a JOIN still USING (cge_tournament)
		JOIN (SELECT DISTINCT ON (cge_tournament, n) * FROM ours ORDER BY cge_tournament, n, stage_id) o ON o.cge_tournament = a.cge_tournament AND o.n < a.stage_number
		JOIN stages st USING (stage_id) JOIN tournaments se USING (tournament_id) JOIN series sr USING (series_id)
		JOIN rulesets r ON r.ruleset_id = coalesce(se.ruleset_id, sr.ruleset_id) AND r.podium = 'final_stage'
		ORDER BY a.cge_tournament, o.n`, cgeTournaments)
	if err != nil {
		return nil, fmt.Errorf("reading the stages played: %w", err)
	}
	still, begun, before := map[int][]int64{}, map[int]bool{}, map[int][]stagePlayed{}
	var id int
	var started bool
	var in []int64
	var st stagePlayed
	if _, err := pgx.ForEachRow(rows, []any{&id, &started, &in, &st.Number, &st.Season, &st.Label, &st.Players}, func() error {
		still[id], begun[id] = slices.Clone(in), started
		before[id] = append(before[id], stagePlayed{st.Number, st.Season, st.Label, slices.Clone(st.Players)})
		return nil
	}); err != nil {
		return nil, fmt.Errorf("reading the stages played: %w", err)
	}
	out := map[int]map[int64]wentOut{}
	for id, stages := range before {
		out[id] = eliminatedBefore(still[id], begun[id], stages)
	}
	return out, nil
}
