// CGE's own names for games, where a group's numbers here are not CGE's.
package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// cgeNames returns CGE's name for each of the games ids that sits in a group where a game's number differs from the
// one its CGE name ends with, as when one group here holds several of CGE's, each counted from 1. Games shown by
// their number alone are left out.
func cgeNames(ctx context.Context, db conn, ids []int64) (map[int64]string, error) {
	rows, err := db.Query(ctx, `
		WITH asked AS MATERIALIZED (SELECT game_id, group_id, cge_name FROM games WHERE game_id = ANY($1)),
		-- Each group is checked once, not once for each of its games asked for.
		differing AS MATERIALIZED (
			SELECT DISTINCT d.group_id FROM games d
			WHERE d.group_id = ANY(ARRAY(SELECT DISTINCT group_id FROM asked))
			  AND d.state NOT IN ('replaced', 'removed')
			  AND ltrim(substring(d.cge_name FROM '[Gg]ame ([0-9]+)$'), '0') <> d.game_number::text)
		SELECT a.game_id, a.cge_name FROM asked a JOIN differing USING (group_id) WHERE a.cge_name IS NOT NULL`, ids)
	if err != nil {
		return nil, fmt.Errorf("reading CGE's names for games: %w", err)
	}
	names := map[int64]string{}
	var id int64
	var name string
	if _, err := pgx.ForEachRow(rows, []any{&id, &name}, func() error {
		names[id] = name
		return nil
	}); err != nil {
		return nil, fmt.Errorf("reading CGE's names for games: %w", err)
	}
	return names, nil
}
