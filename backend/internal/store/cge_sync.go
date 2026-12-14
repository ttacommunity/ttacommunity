// The record of each sync with CGE's API, and the lock that lets one run at a time.

package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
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
		end, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if _, err := conn.Exec(end, "SELECT pg_advisory_unlock(hashtext('cge_syncs'))"); err != nil {
			// Closing the connection releases the lock too, once the server notices.
			_ = conn.Hijack().Close(end)
			return
		}
		conn.Release()
	}, nil
}

// LastCGESync returns when the newest sync that completed started (the zero time when none has), and whether
// the newest sync of all did not complete: what it loaded may not be rated yet.
func LastCGESync(ctx context.Context, pool *pgxpool.Pool) (time.Time, bool, error) {
	var last *time.Time
	var owed bool
	if err := pool.QueryRow(ctx, `
		SELECT (SELECT max(started_at) FROM cge_syncs WHERE status = 'complete'),
		       coalesce((SELECT status <> 'complete' FROM cge_syncs ORDER BY sync_id DESC LIMIT 1), false)`).Scan(&last, &owed); err != nil {
		return time.Time{}, false, fmt.Errorf("reading the last sync with CGE's API: %w", err)
	}
	if last == nil {
		return time.Time{}, owed, nil
	}
	return last.UTC(), owed, nil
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

// NewestRun returns a ranking's newest run and its status, whether or not it is published: 0 and "" when the
// ranking has none. It returns ErrRankingNotFound.
func NewestRun(ctx context.Context, pool *pgxpool.Pool, ranking string) (int64, string, error) {
	var run *int64
	var status *string
	err := pool.QueryRow(ctx, `
		SELECT r.run_id, r.status FROM rankings k
		LEFT JOIN LATERAL (SELECT run_id, status FROM rating_runs WHERE ranking_id = k.ranking_id ORDER BY run_id DESC LIMIT 1) r ON true
		WHERE k.slug = $1`, ranking).Scan(&run, &status)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return 0, "", ErrRankingNotFound
	case err != nil:
		return 0, "", fmt.Errorf("reading the newest run of %s: %w", ranking, err)
	case run == nil:
		return 0, "", nil
	}
	return *run, *status, nil
}

// ErrNoNewRun means a ranking's newest run is the one it had before the engine ran.
var ErrNoNewRun = errors.New("the engine left no new run")

// PublishNewRun publishes a ranking's newest run, as an admin's publish does, with an audit entry, and returns
// it. before is the ranking's newest run before the engine ran: it returns ErrNoNewRun when that is still the
// newest, and ErrRunNotComplete when the new run did not complete.
func PublishNewRun(ctx context.Context, pool *pgxpool.Pool, ranking string, before int64) (int64, error) {
	run, status, err := NewestRun(ctx, pool, ranking)
	switch {
	case err != nil:
		return 0, err
	case run == before:
		return 0, ErrNoNewRun
	}
	err = NewAdminStore(pool).InTx(ctx, func(tx *AdminStore) error {
		if err := tx.Publish(ctx, run); err != nil {
			return err
		}
		return tx.Audit(ctx, "", "run.publish", fmt.Sprint(run), map[string]any{"by": "sync"})
	})
	if err != nil {
		return run, fmt.Errorf("publishing run %d, which ended %s: %w", run, status, err)
	}
	return run, nil
}
