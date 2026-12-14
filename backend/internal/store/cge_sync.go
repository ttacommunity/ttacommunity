// The record of each sync with CGE's API, and the lock that lets one run at a time.

package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrSyncGoing means another sync with CGE's API has not ended yet.
var ErrSyncGoing = errors.New("a sync with CGE's API is already going")

// LockCGESync takes the database's lock for syncing with CGE's API, and returns what releases it; a sync that
// dies releases it too. It returns ErrSyncGoing while another holds it.
func LockCGESync(ctx context.Context, pool *pgxpool.Pool) (func(), error) {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return nil, fmt.Errorf("locking the sync with CGE's API: %w", err)
	}
	var mine bool
	if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock(hashtext('cge_syncs'))").Scan(&mine); err != nil || !mine {
		conn.Release()
		if err != nil {
			return nil, fmt.Errorf("locking the sync with CGE's API: %w", err)
		}
		return nil, ErrSyncGoing
	}
	return func() {
		// Closing the connection releases the lock whatever state the connection is in.
		_ = conn.Hijack().Close(context.WithoutCancel(ctx))
	}, nil
}

// LastCGESync returns when the newest sync that completed started, or the zero time when none has.
func LastCGESync(ctx context.Context, pool *pgxpool.Pool) (time.Time, error) {
	var last *time.Time
	if err := pool.QueryRow(ctx, "SELECT max(started_at) FROM cge_syncs WHERE status = 'complete'").Scan(&last); err != nil {
		return time.Time{}, fmt.Errorf("reading the last sync with CGE's API: %w", err)
	}
	if last == nil {
		return time.Time{}, nil
	}
	return last.UTC(), nil
}

// StartCGESync records a sync starting at now and returns its id.
func StartCGESync(ctx context.Context, pool *pgxpool.Pool, now time.Time) (int64, error) {
	var id int64
	if err := pool.QueryRow(ctx, "INSERT INTO cge_syncs (started_at) VALUES ($1) RETURNING sync_id", now).Scan(&id); err != nil {
		return 0, fmt.Errorf("recording the sync with CGE's API: %w", err)
	}
	return id, nil
}

// FinishCGESync records that a sync ended at now: complete when ok, failed otherwise.
func FinishCGESync(ctx context.Context, pool *pgxpool.Pool, id int64, now time.Time, ok bool) error {
	status := "failed"
	if ok {
		status = "complete"
	}
	if _, err := pool.Exec(ctx, "UPDATE cge_syncs SET finished_at = $2, status = $3 WHERE sync_id = $1", id, now, status); err != nil {
		return fmt.Errorf("recording the end of the sync with CGE's API: %w", err)
	}
	return nil
}
