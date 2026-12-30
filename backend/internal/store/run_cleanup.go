// Deleting old rating runs, so the runs a daily sync writes do not pile up.

package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// OldRuns returns the runs a clean-up deletes, oldest first: every run that has keep newer complete runs of its
// ranking (a failed run keeps no other from staying), is not protected, is not a ranking's current run, is not running, and is not one a run still held
// copied its ratings from (it goes once that copy has).
func OldRuns(ctx context.Context, pool *pgxpool.Pool, keep int) ([]int64, error) {
	rows, err := pool.Query(ctx, `
		SELECT run_id FROM (
		    SELECT r.run_id, r.protected, r.status, count(*) FILTER (WHERE r.status = 'complete') OVER (
		               PARTITION BY r.ranking_id ORDER BY r.run_id DESC ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING) AS newer,
		           EXISTS (SELECT 1 FROM current_run c WHERE c.run_id = r.run_id) AS current
		    FROM rating_runs r) x
		WHERE newer >= $1 AND NOT protected AND NOT current AND status <> 'running'
		  AND NOT EXISTS (SELECT 1 FROM rating_runs c WHERE c.copied_from = x.run_id)
		ORDER BY run_id`, keep)
	if err != nil {
		return nil, fmt.Errorf("listing old runs: %w", err)
	}
	runs, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, fmt.Errorf("listing old runs: %w", err)
	}
	return runs, nil
}

// DeleteOldRuns deletes OldRuns, each with an audit entry, as deleting a run in admin does. It returns the runs
// deleted, and those whose tables were busy or that were protected or published meanwhile: these stay.
func DeleteOldRuns(ctx context.Context, pool *pgxpool.Pool, keep int) (deleted, left []int64, err error) {
	runs, err := OldRuns(ctx, pool, keep)
	if err != nil {
		return nil, nil, err
	}
	admin := NewAdminStore(pool)
	for _, run := range runs {
		err := admin.StartDeleteRun(ctx, run, true)
		if err == nil {
			err = admin.DeleteRun(ctx, run)
		}
		switch {
		case errors.Is(err, ErrRunBusy), errors.Is(err, ErrRunProtected), errors.Is(err, ErrRunCurrent), errors.Is(err, ErrRunRunning):
			left = append(left, run)
			continue
		case err != nil:
			return deleted, left, err
		}
		if err := admin.Audit(ctx, "", "run.delete", fmt.Sprint(run), map[string]any{"by": "sync"}); err != nil {
			return deleted, left, err
		}
		deleted = append(deleted, run)
	}
	return deleted, left, nil
}
