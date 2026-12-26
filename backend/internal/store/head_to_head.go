package store

import (
	"context"
	"fmt"
)

// Pair is the record between two players: the games both were at, and how
// many Name finished ahead in, behind in, and level.
type Pair struct {
	Name, Other                string
	Games, Wins, Losses, Draws int
}

// HeadToHead returns the players' stored names in the order asked, and the
// record of each two of them in the games the run rated in a format, 0 for
// all; two who never met have 0 games.
func (r *RatingsReader) HeadToHead(ctx context.Context, run int64, asked []string, format int) ([]string, []Pair, error) {
	names := make([]string, len(asked))
	ids := make([]int64, len(asked))
	for i, name := range asked {
		who, err := r.resolve(ctx, run, name)
		if err != nil {
			return nil, nil, err
		}
		names[i], ids[i] = who.Name, who.ID
	}
	rows, err := r.pool.Query(ctx, `
		WITH chosen AS (SELECT id, ord::int FROM unnest($2::bigint[]) WITH ORDINALITY AS t(id, ord)),
		met AS (
			SELECT least(a.ord, b.ord) AS first, greatest(a.ord, b.ord) AS second,
				CASE WHEN a.ord < b.ord THEN m.outcome_a ELSE 1 - m.outcome_a END AS outcome
			FROM pairwise_matches m JOIN chosen a ON a.id = m.player_a JOIN chosen b ON b.id = m.player_b
			WHERE m.run_id = $1 AND m.player_a = ANY($2) AND m.player_b = ANY($2) AND ($3 = 0 OR m.player_count = $3)
		)
		SELECT x.ord, y.ord, count(met.outcome), count(*) FILTER (WHERE outcome = 1),
			count(*) FILTER (WHERE outcome = 0), count(*) FILTER (WHERE outcome = 0.5)
		FROM chosen x JOIN chosen y ON x.ord < y.ord LEFT JOIN met ON met.first = x.ord AND met.second = y.ord
		GROUP BY x.ord, y.ord ORDER BY x.ord, y.ord`, run, ids, format)
	if err != nil {
		return nil, nil, fmt.Errorf("reading players' records against each other in run %d: %w", run, err)
	}
	defer rows.Close()
	var pairs []Pair
	for rows.Next() {
		var p Pair
		var first, second int
		if err := rows.Scan(&first, &second, &p.Games, &p.Wins, &p.Losses, &p.Draws); err != nil {
			return nil, nil, fmt.Errorf("reading players' records against each other in run %d: %w", run, err)
		}
		p.Name, p.Other = names[first-1], names[second-1]
		pairs = append(pairs, p)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("reading players' records against each other in run %d: %w", run, err)
	}
	return names, pairs, nil
}
