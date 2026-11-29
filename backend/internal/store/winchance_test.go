//go:build integration

package store

import (
	"context"
	"slices"
	"strconv"
	"testing"
)

func TestMigration111sDownTakesTheWinChanceTablesAwayAndUpGivesEveryRunAPartition(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	var run int64
	if err := pool.QueryRow(ctx, "INSERT INTO rating_runs (engine_version, input_fingerprint) VALUES ('v1', 'f1') RETURNING run_id").Scan(&run); err != nil {
		t.Fatalf("adding a run: %v", err)
	}
	tables := []string{"winchance_seats", "winchance_exponents"}
	migrateTo(t, pool, 110, true)
	for _, table := range tables {
		if got := rowsOf(t, pool, "SELECT coalesce(to_regclass('"+table+"')::text, 'none')"); !slices.Equal(got, []string{"none"}) {
			t.Errorf("at 110, %s = %q, want none", table, got)
		}
	}
	migrateTo(t, pool, 111, false)
	for _, table := range tables {
		got := rowsOf(t, pool, `SELECT c.relname FROM pg_inherits i JOIN pg_class c ON c.oid = i.inhrelid
			WHERE i.inhparent = to_regclass('`+table+`') ORDER BY 1`)
		if want := []string{table + "_run" + strconv.FormatInt(run, 10)}; !slices.Equal(got, want) {
			t.Errorf("up again: %s partitions %q, want %q", table, got, want)
		}
	}
}
