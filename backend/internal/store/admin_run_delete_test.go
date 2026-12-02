//go:build integration

package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// withRatings gives a run a few result rows, so deleting it has something to remove and sizing something to count.
func withRatings(t *testing.T, pool *pgxpool.Pool, run int64, n int) {
	t.Helper()
	for i := range n {
		if _, err := pool.Exec(context.Background(), `
			INSERT INTO player_ratings (run_id, model_type, player_count, player_id, rating, rd, sigma, c_rating, rank,
			                            games_played, opponents_count, wins, losses, draws, win_rate)
			VALUES ($1, 'glicko2', 0, $2, 1500, 50, 0.06, 1350, $3, 1, 1, 1, 0, 0, 1)`, run, playerID(t, pool, "player"+string(rune('a'+i))), i+1); err != nil {
			t.Fatalf("adding ratings: %v", err)
		}
	}
}

func TestProtectingARunKeepsItFromDeletion(t *testing.T) {
	pool := migrated(t) // the admin's list of runs is every run in the database
	ctx := context.Background()
	a := NewAdminStore(asAdminLogin(t, pool))
	run := addRun(t, pool, "complete", time.Time{})
	marked := addRun(t, pool, "complete", time.Time{})
	current := addRun(t, pool, "complete", time.Date(2026, 9, 27, 4, 0, 0, 0, time.UTC))
	makeCurrent(t, pool, current)
	listed := func(id int64) AdminRun {
		t.Helper()
		runs, err := a.Runs(ctx)
		if err != nil {
			t.Fatalf("Runs: %v", err)
		}
		for _, r := range runs {
			if r.ID == id {
				return r
			}
		}
		t.Fatalf("run %d not in %+v", id, runs)
		return AdminRun{}
	}

	if r := listed(run); r.Protected || r.Deleting {
		t.Errorf("a new run = %+v, want neither protected nor deleting", r)
	}
	if err := a.SetRunProtected(ctx, run, true); err != nil {
		t.Fatalf("SetRunProtected: %v", err)
	}
	if err := a.StartDeleteRun(ctx, run, false); !errors.Is(err, ErrRunProtected) {
		t.Errorf("StartDeleteRun of a protected run = %v, want ErrRunProtected", err)
	}
	if err := a.SetRunProtected(ctx, run, false); err != nil {
		t.Fatalf("unprotecting: %v", err)
	}
	if err := a.StartDeleteRun(ctx, run, false); err != nil {
		t.Errorf("StartDeleteRun once unprotected = %v, want nil", err)
	}
	if r := listed(run); !r.Deleting || r.Protected {
		t.Errorf("run = %+v, want it marked deleting", r)
	}

	if err := a.StartDeleteRun(ctx, marked, false); err != nil {
		t.Fatalf("StartDeleteRun: %v", err)
	}
	if err := a.SetRunProtected(ctx, marked, true); err != nil {
		t.Fatalf("protecting a run marked for deletion: %v", err)
	}
	// Protecting it unmarks it, so the background delete finds nothing to do.
	if err := a.DeleteRun(ctx, marked); !errors.Is(err, ErrRunNotDeleting) {
		t.Errorf("DeleteRun of a run protected after marking = %v, want ErrRunNotDeleting", err)
	}
	if r := listed(marked); r.Deleting {
		t.Errorf("run protected after marking = %+v, want it kept and no longer deleting", r)
	}

	if err := a.StartDeleteRun(ctx, current, false); !errors.Is(err, ErrRunCurrent) {
		t.Errorf("deleting the current run = %v, want ErrRunCurrent", err)
	}
	for name, err := range map[string]error{
		"SetRunProtected": a.SetRunProtected(ctx, 999, true),
		"StartDeleteRun":  a.StartDeleteRun(ctx, 999, false),
	} {
		if !errors.Is(err, ErrRunNotFound) {
			t.Errorf("%s of no run = %v, want ErrRunNotFound", name, err)
		}
	}
}

func TestDeleteRunRemovesTheRunAndItsResults(t *testing.T) {
	pool := migrated(t) // deleting a run drops its partitions of every run table
	ctx := context.Background()
	a := NewAdminStore(asAdminLogin(t, pool))
	keep := addRun(t, pool, "complete", time.Time{})
	gone := addRun(t, pool, "complete", time.Time{})
	later := addRun(t, pool, "complete", time.Time{})
	withRatings(t, pool, keep, 2)
	withRatings(t, pool, gone, 3)

	if err := a.DeleteRun(ctx, gone); !errors.Is(err, ErrRunNotDeleting) {
		t.Errorf("DeleteRun before StartDeleteRun = %v, want ErrRunNotDeleting", err)
	}
	for _, run := range []int64{later, gone} {
		if err := a.StartDeleteRun(ctx, run, false); err != nil {
			t.Fatalf("StartDeleteRun(%d): %v", run, err)
		}
	}
	if marked, err := a.RunsMarkedForDeletion(ctx); err != nil || len(marked) != 2 || marked[0] != gone || marked[1] != later {
		t.Errorf("RunsMarkedForDeletion = %v, %v; want the oldest first, [%d %d]", marked, err, gone, later)
	}
	if n := len(runPartitions(t, pool, gone)); n == 0 {
		t.Fatalf("run %d has no partitions before deleting: nothing to prove", gone)
	}
	if err := a.DeleteRun(ctx, gone); err != nil {
		t.Fatalf("DeleteRun: %v", err)
	}
	var runs, ratingsKept, ratingsGone int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM rating_runs WHERE run_id = ANY($3)),
		(SELECT count(*) FROM player_ratings WHERE run_id = $1), (SELECT count(*) FROM player_ratings WHERE run_id = $2)`,
		keep, gone, []int64{keep, gone, later}).Scan(&runs, &ratingsKept, &ratingsGone); err != nil {
		t.Fatal(err)
	}
	if runs != 2 || ratingsKept != 2 || ratingsGone != 0 {
		t.Errorf("after deleting: %d of the 3 runs, %d kept ratings, %d of the deleted run's; want 2, 2, 0", runs, ratingsKept, ratingsGone)
	}
	if left := runPartitions(t, pool, gone); len(left) != 0 {
		t.Errorf("the deleted run's partitions left = %v, want none", left)
	}
	if kept := runPartitions(t, pool, keep); len(kept) == 0 {
		t.Errorf("the kept run's partitions = none, want them kept")
	}
}

// runPartitions lists the partitions that hold run's rows.
func runPartitions(t *testing.T, pool *pgxpool.Pool, run int64) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT c.relname::text FROM pg_class c
		WHERE c.relispartition AND pg_get_expr(c.relpartbound, c.oid) = format('FOR VALUES IN (%L)', $1::bigint)`, run)
	if err != nil {
		t.Fatalf("listing run %d's partitions: %v", run, err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("listing run %d's partitions: %v", run, err)
	}
	return names
}

func TestDeleteRunThatMustWaitForALockSaysItIsBusyAndKeepsTheRunMarked(t *testing.T) {
	pool := migrated(t) // deleting a run drops its partitions of every run table
	ctx := context.Background()
	cfg := asAdminLogin(t, pool).Config().Copy()
	setRole := cfg.AfterConnect
	cfg.AfterConnect = func(ctx context.Context, c *pgx.Conn) error {
		if err := setRole(ctx, c); err != nil {
			return err
		}
		_, err := c.Exec(ctx, "SET lock_timeout = '200ms'")
		return err
	}
	impatient, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("opening an admin pool that waits 200 ms for a lock: %v", err)
	}
	t.Cleanup(impatient.Close)
	a := NewAdminStore(impatient)
	run := addRun(t, pool, "complete", time.Time{})
	if err := a.StartDeleteRun(ctx, run, false); err != nil {
		t.Fatalf("StartDeleteRun: %v", err)
	}

	holder, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := holder.Exec(ctx, "SELECT 1 FROM rating_runs WHERE run_id = $1 FOR UPDATE", run); err != nil {
		t.Fatalf("locking the run: %v", err)
	}
	if err := a.DeleteRun(ctx, run); !errors.Is(err, ErrRunBusy) {
		t.Errorf("DeleteRun while the run is locked = %v, want %v", err, ErrRunBusy)
	}
	if marked, err := a.RunsMarkedForDeletion(ctx); err != nil || len(marked) != 1 || marked[0] != run {
		t.Errorf("RunsMarkedForDeletion after a busy delete = %v, %v; want [%d]", marked, err, run)
	}
	if err := holder.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.DeleteRun(ctx, run); err != nil {
		t.Errorf("DeleteRun once the lock is gone = %v, want nil", err)
	}
}
