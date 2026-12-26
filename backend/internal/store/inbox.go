// Admin's inbox: how many of each kind of thing wait for an admin or organiser, worked out from what is open now.
package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// InboxItem is one kind of thing waiting in admin's inbox and how many of it are open.
type InboxItem struct {
	Kind  string
	Count int
}

// Inbox returns each kind with something open, by kind's name: a kind with nothing open is left out.
func (a *AdminStore) Inbox(ctx context.Context) ([]InboxItem, error) {
	rows, err := a.pool.Query(ctx, `
		SELECT kind, n FROM (
			SELECT 'pulse_pact_reports' AS kind, count(*)::int AS n FROM pulse_pact_reports WHERE state = 'open'
			UNION ALL SELECT 'feedback', count(*)::int FROM feedback WHERE state = 'open'
		) waiting
		WHERE n > 0
		ORDER BY kind`)
	if err != nil {
		return nil, fmt.Errorf("reading the inbox: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (InboxItem, error) {
		var i InboxItem
		return i, r.Scan(&i.Kind, &i.Count)
	})
	if err != nil {
		return nil, fmt.Errorf("reading the inbox: %w", err)
	}
	return items, nil
}
