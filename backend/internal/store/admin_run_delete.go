// Protecting rating runs from deletion, and deleting the rest.

package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// The reasons a run cannot be deleted.
var (
	ErrRunProtected   = errors.New("the run is protected")
	ErrRunCurrent     = errors.New("the run is the one the site shows")
	ErrRunRunning     = errors.New("the run is still running")
	ErrRunNotDeleting = errors.New("the run is not marked for deletion")
	// ErrRunBusy means the delete met a lock it could not take, such as the engine's while it writes a new run:
	// the run stays marked, to delete again.
	ErrRunBusy = errors.New("the run's tables are busy; it stays marked, to delete again")
)

// SetRunProtected protects a run from deletion, or stops protecting it. Protecting a run marked for
// deletion keeps it. It returns ErrRunNotFound.
func (a *AdminStore) SetRunProtected(ctx context.Context, run int64, protected bool) error {
	tag, err := a.pool.Exec(ctx, `
		UPDATE rating_runs SET protected = $2, deleting = deleting AND NOT $2
		WHERE run_id = $1`, run, protected)
	if err != nil {
		return fmt.Errorf("protecting run %d: %w", run, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrRunNotFound
	}
	return nil
}

// StartDeleteRun marks a run for deletion, for DeleteRun to remove. It refuses a protected run, the current
// one, and a running one while the engine is going (one the engine left running can go). It returns
// ErrRunNotFound, ErrRunProtected, ErrRunCurrent or ErrRunRunning.
func (a *AdminStore) StartDeleteRun(ctx context.Context, run int64, engineGoing bool) error {
	return pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		if err := deletable(ctx, tx, run, engineGoing); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE rating_runs SET deleting = true WHERE run_id = $1", run); err != nil {
			return fmt.Errorf("marking run %d for deletion: %w", run, err)
		}
		return nil
	})
}

// DeleteRun removes a run marked for deletion, and every result of it, in one transaction. It checks
// again, as the run may have been protected or published since it was marked; a run that can no longer
// go is unmarked. It returns ErrRunNotDeleting, ErrRunProtected, ErrRunCurrent, or ErrRunBusy when it
// deadlocked or could not take a lock.
func (a *AdminStore) DeleteRun(ctx context.Context, run int64) error {
	err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		var deleting bool
		err := tx.QueryRow(ctx, "SELECT deleting FROM rating_runs WHERE run_id = $1 FOR UPDATE", run).Scan(&deleting)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && !deleting) {
			return ErrRunNotDeleting
		}
		if err != nil {
			return fmt.Errorf("deleting run %d: %w", run, err)
		}
		if err := deletable(ctx, tx, run, false); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "SELECT delete_run($1)", run); err != nil {
			return fmt.Errorf("deleting run %d: %w", run, err)
		}
		return nil
	})
	if busy := runBusy(err); busy != err {
		return busy
	}
	if unmarksRun(err) {
		if _, uerr := a.pool.Exec(ctx, "UPDATE rating_runs SET deleting = false WHERE run_id = $1", run); uerr != nil {
			return errors.Join(err, fmt.Errorf("unmarking run %d: %w", run, uerr))
		}
	}
	return err
}

// RunsMarkedForDeletion returns the runs marked for deletion and not yet deleted, oldest first.
func (a *AdminStore) RunsMarkedForDeletion(ctx context.Context) ([]int64, error) {
	rows, err := a.pool.Query(ctx, "SELECT run_id FROM rating_runs WHERE deleting ORDER BY run_id")
	if err != nil {
		return nil, fmt.Errorf("listing runs marked for deletion: %w", err)
	}
	runs, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, fmt.Errorf("listing runs marked for deletion: %w", err)
	}
	return runs, nil
}

// deletable returns why a run cannot be deleted, or nil.
func deletable(ctx context.Context, tx pgx.Tx, run int64, engineGoing bool) error {
	var status string
	var protected, current bool
	err := tx.QueryRow(ctx, `
		SELECT status, protected, EXISTS (SELECT 1 FROM current_run c WHERE c.run_id = r.run_id)
		FROM rating_runs r WHERE run_id = $1`, run).Scan(&status, &protected, &current)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return ErrRunNotFound
	case err != nil:
		return fmt.Errorf("checking run %d: %w", run, err)
	}
	return deleteRefusal(status, protected, current, engineGoing)
}

// deleteRefusal refuses deleting a protected run, the current one, or one running while the engine runs (one left
// running with no engine crashed, and may go).
func deleteRefusal(status string, protected, current, engineGoing bool) error {
	switch {
	case protected:
		return ErrRunProtected
	case current:
		return ErrRunCurrent
	case status == "running" && engineGoing:
		return ErrRunRunning
	}
	return nil
}

// runBusy turns a deadlock or a lock not granted into ErrRunBusy; any other error is returned as it is.
func runBusy(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && (pg.Code == "40P01" || pg.Code == "55P03") {
		return ErrRunBusy
	}
	return err
}

// unmarksRun reports whether a deletion refused with err takes the run's mark away: it became protected or current.
func unmarksRun(err error) bool {
	return errors.Is(err, ErrRunProtected) || errors.Is(err, ErrRunCurrent)
}
