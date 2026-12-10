//go:build integration

package store

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pressly/goose/v3"
)

// migrateRatingsDown rolls every ratings migration back.
func migrateRatingsDown(ctx context.Context, pool *pgxpool.Pool) error {
	return withRatingsMigrations(pool, func(p *goose.Provider) error {
		if _, err := p.DownTo(ctx, 0); err != nil {
			return fmt.Errorf("migrating the ratings database down: %w", err)
		}
		return nil
	})
}

// newDB creates an empty database for one test and drops it afterwards.
func newDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return newDBFrom(t, "")
}

// newDBFrom creates a database for one test, a copy of template when it is named, and drops it afterwards.
func newDBFrom(t *testing.T, template string) *pgxpool.Pool {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		t.Fatal("TEST_DATABASE_URL is not set: integration tests need a database")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatalf("connecting to the test server: %v", err)
	}
	t.Cleanup(func() { admin.Close(context.Background()) })

	name := testDBName("test")
	create := "CREATE DATABASE " + pgx.Identifier{name}.Sanitize()
	if template != "" {
		create += " TEMPLATE " + pgx.Identifier{template}.Sanitize()
	}
	if _, err := admin.Exec(ctx, create); err != nil {
		t.Fatalf("creating %s: %v", name, err)
	}
	u, err := url.Parse(base)
	if err != nil {
		t.Fatalf("parsing TEST_DATABASE_URL: %v", err)
	}
	u.Path = "/" + name
	// A few connections each, so many tests in parallel stay within the server's limit.
	q := u.Query()
	q.Set("pool_max_conns", "4")
	u.RawQuery = q.Encode()
	pool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatalf("opening %s: %v", name, err)
	}
	t.Cleanup(func() {
		pool.Close()
		if _, err := admin.Exec(context.Background(), "DROP DATABASE "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); err != nil {
			t.Errorf("dropping %s: %v", name, err)
		}
	})
	return pool
}

func tables(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(),
		"SELECT table_name FROM information_schema.tables WHERE table_schema = 'public' AND table_name <> 'goose_db_version' ORDER BY 1")
	if err != nil {
		t.Fatalf("listing tables: %v", err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("listing tables: %v", err)
	}
	return names
}

func TestMigrationsGoDownAndUpAgain(t *testing.T) {
	pool := migrated(t) // migrates its own database down and up
	ctx := context.Background()
	up := tables(t, pool)
	if !slices.Contains(up, "games") || !slices.Contains(up, "rating_runs") {
		t.Fatalf("after up: tables = %q, want games and rating_runs among them", up)
	}

	if err := migrateRatingsDown(ctx, pool); err != nil {
		t.Fatalf("migrating down: %v", err)
	}
	if got := tables(t, pool); len(got) != 0 {
		t.Errorf("after down: tables = %q, want none", got)
	}
	// Up again from four migrators at once, as several api pods start: each must wait, and all apply it once.
	errs := make(chan error, 4)
	for range 4 {
		go func() { errs <- MigrateRatings(ctx, pool) }()
	}
	for range 4 {
		if err := <-errs; err != nil {
			t.Errorf("migrating up again alongside others: %v", err)
		}
	}
	if got := tables(t, pool); !slices.Equal(got, up) {
		t.Errorf("up again: tables = %q, want those after up, %q", got, up)
	}
}

func TestOnlyACompleteRunCanBeCurrent(t *testing.T) {
	pool := migrated(t) // one run is current in the database
	ctx := context.Background()
	newRun := func(status string) int64 {
		var id int64
		err := pool.QueryRow(ctx,
			"INSERT INTO rating_runs (engine_version, input_fingerprint, status) VALUES ('v1', 'f1', $1) RETURNING run_id",
			status).Scan(&id)
		if err != nil {
			t.Fatalf("inserting a %s run: %v", status, err)
		}
		return id
	}
	running, failed, complete, other := newRun("running"), newRun("failed"), newRun("complete"), newRun("complete")

	for _, id := range []int64{running, failed} {
		if _, err := pool.Exec(ctx, "INSERT INTO current_run (run_id) VALUES ($1)", id); err == nil {
			t.Errorf("run %d, not complete: made current, want refused", id)
		}
	}
	if _, err := pool.Exec(ctx, "INSERT INTO current_run (run_id) VALUES ($1)", complete); err != nil {
		t.Fatalf("making complete run %d current: %v", complete, err)
	}
	if _, err := pool.Exec(ctx, "INSERT INTO current_run (run_id) VALUES ($1)", other); err == nil {
		t.Errorf("a second current_run row was accepted, want refused")
	}
	if _, err := pool.Exec(ctx, "UPDATE rating_runs SET status = 'failed' WHERE run_id = $1", complete); err == nil {
		t.Errorf("the current run left 'complete', want refused")
	}
	if _, err := pool.Exec(ctx, "UPDATE current_run SET run_id = $1", other); err != nil {
		t.Errorf("moving current_run to run %d: %v", other, err)
	}
}

func TestEverySecurityDefinerFunctionSearchesTheTemporarySchemaLast(t *testing.T) {
	pool := shared(t)
	got := rowsOf(t, pool, `
		SELECT p.oid::regprocedure::text || ' ' || coalesce(array_to_string(p.proconfig, ','), 'no search_path')
		FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
		WHERE n.nspname = 'public' AND p.prosecdef AND NOT coalesce('search_path=public, pg_temp' = ANY (p.proconfig), false)
		ORDER BY 1`)
	if len(got) > 0 {
		t.Errorf("SECURITY DEFINER functions without search_path public, pg_temp: %q", got)
	}
}

// runTables lists the tables whose rows are a run's results: those deleted with their run, partitions left out.
func runTables(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT conrelid::regclass::text FROM pg_constraint
		WHERE confrelid = 'rating_runs'::regclass AND contype = 'f' AND confdeltype = 'c' AND conparentid = 0
		ORDER BY 1`)
	if err != nil {
		t.Fatalf("listing run tables: %v", err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("listing run tables: %v", err)
	}
	return names
}

func TestEveryRunTableIsPartitionedByRun(t *testing.T) {
	pool := shared(t)
	tables := runTables(t, pool)
	if len(tables) < 20 {
		t.Fatalf("run tables = %v, want the 21 or more a run writes", tables)
	}
	for _, table := range tables {
		var key string
		err := pool.QueryRow(context.Background(), `
			SELECT p.partstrat::text || ' ' || a.attname FROM pg_partitioned_table p
			JOIN pg_attribute a ON a.attrelid = p.partrelid AND a.attnum = p.partattrs[0]
			WHERE p.partrelid = $1::regclass`, table).Scan(&key)
		if err != nil || key != "l run_id" {
			t.Errorf("%s: partition key %q, %v; want a list of run_id", table, key, err)
		}
	}
}

func TestPendingRatingsMigrationsListsWithoutApplying(t *testing.T) {
	pool := migrated(t) // rolls its own database back one migration
	ctx := context.Background()
	var latest, before int64
	err := withRatingsMigrations(pool, func(p *goose.Provider) error {
		var err error
		if latest, err = p.GetDBVersion(ctx); err != nil {
			return err
		}
		if _, err = p.Down(ctx); err != nil {
			return err
		}
		before, err = p.GetDBVersion(ctx)
		return err
	})
	if err != nil {
		t.Fatalf("rolling back the latest migration: %v", err)
	}

	got, err := PendingRatingsMigrations(ctx, pool)
	if err != nil {
		t.Fatalf("PendingRatingsMigrations: %v", err)
	}
	if !slices.Equal(got, []int64{latest}) {
		t.Errorf("PendingRatingsMigrations = %v, want [%d]", got, latest)
	}
	var now int64
	if err := pool.QueryRow(ctx, "SELECT max(version_id) FROM goose_db_version WHERE is_applied").Scan(&now); err != nil {
		t.Fatalf("reading the schema version: %v", err)
	}
	if now != before || now == latest {
		t.Errorf("schema version after PendingRatingsMigrations = %d, want %d (nothing applied)", now, before)
	}

	if err := MigrateRatings(ctx, pool); err != nil {
		t.Fatalf("MigrateRatings: %v", err)
	}
	if got, err := PendingRatingsMigrations(ctx, pool); err != nil || len(got) != 0 {
		t.Errorf("PendingRatingsMigrations at the latest = %v, %v; want none", got, err)
	}
}

func TestPendingRatingsMigrationsLeavesAnEmptyDatabaseEmpty(t *testing.T) {
	pool := newDB(t)
	ctx := context.Background()
	got, err := PendingRatingsMigrations(ctx, pool)
	if err != nil || len(got) == 0 || got[0] != 1 {
		t.Fatalf("PendingRatingsMigrations on an empty database = %v, %v; want every migration, from 1", got, err)
	}
	var tables int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM pg_tables WHERE schemaname = 'public'").Scan(&tables); err != nil {
		t.Fatalf("counting tables: %v", err)
	}
	if tables != 0 {
		t.Errorf("an empty database has %d tables after PendingRatingsMigrations, want 0", tables)
	}
}
