package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// CGEAPIGaps is what of CGE's API answer we do not hold yet, each list sorted: the tournaments not in our
// catalogue, those of seasons run on this site (which a load leaves out), the logins no CGE account that is not
// deleted has as its name, those several have, and the share codes of no game of ours.
type CGEAPIGaps struct {
	NewTournaments, RunHere    []int
	NoAccount, SeveralAccounts []string
	NewCodes                   []string
}

// CGEAPIKnown compares CGE tournament ids, players' logins (in any case) and games' share codes with what the
// database holds, writing nothing.
func CGEAPIKnown(ctx context.Context, pool *pgxpool.Pool, tournaments []int, logins, codes []string) (CGEAPIGaps, error) {
	var got CGEAPIGaps
	var err error
	if got.NewTournaments, err = collect[int](ctx, pool, `
		SELECT x FROM unnest($1::int[]) AS x
		WHERE NOT EXISTS (SELECT FROM cge_tournaments c WHERE c.cge_tournament = x) ORDER BY x`, tournaments); err != nil {
		return CGEAPIGaps{}, fmt.Errorf("reading the CGE tournaments we hold: %w", err)
	}
	if got.RunHere, err = collect[int](ctx, pool, `
		SELECT c.cge_tournament FROM cge_tournaments c JOIN tournaments t USING (tournament_id)
		WHERE t.run_here AND c.cge_tournament = ANY($1::int[]) ORDER BY 1`, tournaments); err != nil {
		return CGEAPIGaps{}, fmt.Errorf("reading the CGE tournaments run on this site: %w", err)
	}
	accounts := `
		SELECT x FROM unnest($1::text[]) AS x LEFT JOIN player_accounts a ON lower(a.name) = lower(x) AND NOT a.deleted
		GROUP BY x HAVING count(a.cge_user) %s ORDER BY x`
	if got.NoAccount, err = collect[string](ctx, pool, fmt.Sprintf(accounts, "= 0"), logins); err != nil {
		return CGEAPIGaps{}, fmt.Errorf("reading the accounts of the logins: %w", err)
	}
	if got.SeveralAccounts, err = collect[string](ctx, pool, fmt.Sprintf(accounts, "> 1"), logins); err != nil {
		return CGEAPIGaps{}, fmt.Errorf("reading the accounts of the logins: %w", err)
	}
	if got.NewCodes, err = collect[string](ctx, pool, `
		SELECT x FROM unnest($1::text[]) AS x
		WHERE NOT EXISTS (SELECT FROM games g WHERE g.share_code = x) ORDER BY x`, codes); err != nil {
		return CGEAPIGaps{}, fmt.Errorf("reading the share codes we hold: %w", err)
	}
	return got, nil
}

// collect runs a query of one column and one list argument, and returns the column.
func collect[T any](ctx context.Context, pool *pgxpool.Pool, query string, list any) ([]T, error) {
	rows, err := pool.Query(ctx, query, list)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[T])
}
