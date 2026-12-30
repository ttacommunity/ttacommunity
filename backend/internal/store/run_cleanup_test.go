//go:build integration

package store

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"
)

func TestDeleteOldRunsKeepsEachRankingsNewestAndProtectedCurrentAndRunningRuns(t *testing.T) {
	pool := alone(t) // deletes runs of every ranking
	ctx := context.Background()
	exec(t, pool, "adding a ranking", "INSERT INTO rankings (slug, name) VALUES ('snails', 'Snails')")
	other := addRunOf(t, pool, "snails", "complete")
	running := addRun(t, pool, "running", time.Time{})
	protected := addRun(t, pool, "complete", time.Time{})
	current := addRun(t, pool, "complete", time.Time{})
	old := addRun(t, pool, "failed", time.Time{})
	newest := []int64{addRun(t, pool, "complete", time.Time{}), addRun(t, pool, "complete", time.Time{})}
	exec(t, pool, "protecting a run", "UPDATE rating_runs SET protected = true WHERE run_id = $1", protected)
	exec(t, pool, "publishing a run", "INSERT INTO current_run (ranking_id, run_id) SELECT ranking_id, run_id FROM rating_runs WHERE run_id = $1", current)

	would, err := OldRuns(ctx, pool, 2)
	deleted, busy, derr := DeleteOldRuns(ctx, pool, 2)

	if err != nil || derr != nil || !slices.Equal(would, []int64{old}) || !slices.Equal(deleted, []int64{old}) || len(busy) != 0 {
		t.Errorf("OldRuns = %v (%v) and DeleteOldRuns deleted %v, busy %v (%v); want only run %d, the one old run nothing keeps", would, err, deleted, busy, derr, old)
	}
	left := rowsOf(t, pool, "SELECT run_id::text FROM rating_runs ORDER BY run_id")
	want := []string{fmt.Sprint(other), fmt.Sprint(running), fmt.Sprint(protected), fmt.Sprint(current), fmt.Sprint(newest[0]), fmt.Sprint(newest[1])}
	if !slices.Equal(left, want) {
		t.Errorf("runs left = %v, want %v: another ranking's only run, a running, a protected and the current one, and the 2 newest", left, want)
	}
	audited := rowsOf(t, pool, fmt.Sprintf("SELECT detail->>'by' FROM admin_audit WHERE action = 'run.delete' AND target = '%d'", old))
	if !slices.Equal(audited, []string{"sync"}) {
		t.Errorf("the delete's audit entries = %v, want one, by the sync", audited)
	}
}

func TestDeleteOldRunsCountsOnlyCompleteRunsAsKept(t *testing.T) {
	pool := alone(t) // deletes runs of every ranking
	ctx := context.Background()
	old := addRun(t, pool, "complete", time.Time{})
	kept := []int64{addRun(t, pool, "complete", time.Time{}), addRun(t, pool, "failed", time.Time{}), addRun(t, pool, "complete", time.Time{}), addRun(t, pool, "failed", time.Time{})}

	deleted, _, err := DeleteOldRuns(ctx, pool, 2)

	if err != nil || !slices.Equal(deleted, []int64{old}) {
		t.Errorf("DeleteOldRuns keeping 2 deleted %v (%v), want only run %d: of runs %v, 2 are complete and the failed ones are as new", deleted, err, old, kept)
	}
}

func TestDeleteOldRunsLeavesARunAKeptRunWasCopiedFrom(t *testing.T) {
	pool := alone(t) // deletes runs of every ranking
	ctx := context.Background()
	source := addRun(t, pool, "complete", time.Time{})
	old := addRun(t, pool, "complete", time.Time{})
	copied := addRun(t, pool, "complete", time.Time{})
	exec(t, pool, "copying the newest run's ratings from the oldest", "UPDATE rating_runs SET copied_from = $2 WHERE run_id = $1", copied, source)

	would, err := OldRuns(ctx, pool, 1)
	deleted, left, derr := DeleteOldRuns(ctx, pool, 1)

	if err != nil || derr != nil || !slices.Equal(would, []int64{old}) || !slices.Equal(deleted, []int64{old}) || len(left) != 0 {
		t.Errorf("OldRuns = %v (%v), DeleteOldRuns deleted %v, left %v (%v); want only run %d: run %d is what the kept run %d was copied from",
			would, err, deleted, left, derr, old, source, copied)
	}
}
