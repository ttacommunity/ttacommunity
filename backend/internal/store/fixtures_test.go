//go:build integration

package store

// The test harness: the database the tests share, a private copy for a test that needs one, the logins, and builders
// for unique names, runs, players and placed games.

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// shared returns a pool on the database the package's tests share. A test adds its own rows, named by unique, names
// or the id helpers below, and checks only those, so tests never see each other's data.
func shared(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if _, again := parallel.LoadOrStore(t, true); !again {
		t.Parallel()
	}
	if template.once.Do(func() { template.name, template.err = migrateTemplate() }); template.err != nil {
		t.Fatalf("migrating the template database: %v", template.err)
	}
	if sharedDB.once.Do(func() { sharedDB.name, sharedDB.pool, sharedDB.err = copyOf(template.name) }); sharedDB.err != nil {
		t.Fatalf("copying the shared database: %v", sharedDB.err)
	}
	return sharedDB.pool
}

// alone gives the test a private copy of the migrated database, for a test that reads or changes every row of a table
// (every due notification, every member): the builders it calls then build there. Its caller says why.
func alone(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := migrated(t)
	private.Store(t, pool)
	t.Cleanup(func() { private.Delete(t) })
	return pool
}

// private holds the pool of each test that called alone.
var private sync.Map

// db returns the pool a test builds in: its private copy if it called alone, else the shared database.
func db(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if p, ok := private.Load(t); ok {
		return p.(*pgxpool.Pool)
	}
	return shared(t)
}

// migrated returns a pool on a private copy of the migrated database, for a test that needs a database to itself:
// its caller says why in one line.
func migrated(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if _, again := parallel.LoadOrStore(t, true); !again {
		t.Parallel()
	}
	if template.once.Do(func() { template.name, template.err = migrateTemplate() }); template.err != nil {
		t.Fatalf("migrating the template database: %v", template.err)
	}
	return newDBFrom(t, template.name)
}

// sharedDB is the one database shared tests use, copied from the template once per run, with its login pools.
var sharedDB struct {
	once  sync.Once
	name  string
	pool  *pgxpool.Pool
	err   error
	mu    sync.Mutex
	roles map[string]*pgxpool.Pool
}

// testDBName names a throwaway database of a kind (test, template or shared) with the time it is made, by which a
// later run knows one a killed run left behind.
func testDBName(kind string) string {
	return fmt.Sprintf("ratings_%s_%d_%s", kind, time.Now().Unix(), rand.Text()[:12])
}

var testDBNames = regexp.MustCompile(`^ratings_(?:test|template|shared)_(\d+)_[A-Z0-9]+$`)

// leftOver says whether name is a throwaway database made over an hour before now: no run takes that long.
func leftOver(name string, now time.Time) bool {
	m := testDBNames.FindStringSubmatch(name)
	if m == nil {
		return false
	}
	made, err := strconv.ParseInt(m[1], 10, 64)
	return err == nil && now.Sub(time.Unix(made, 0)) > time.Hour
}

// dropLeftOver drops the throwaway databases on admin's server that leftOver names.
func dropLeftOver(ctx context.Context, admin *pgx.Conn, now time.Time) error {
	rows, err := admin.Query(ctx, `SELECT datname FROM pg_database WHERE datname LIKE 'ratings\_%'`)
	if err != nil {
		return fmt.Errorf("listing the test server's databases: %w", err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return fmt.Errorf("listing the test server's databases: %w", err)
	}
	for _, name := range names {
		if !leftOver(name, now) {
			continue
		}
		// Another run may be dropping it at this moment.
		if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); err != nil {
			return fmt.Errorf("dropping %s, left by a run that was killed: %w", name, err)
		}
	}
	return nil
}

// copyOf creates a database from template and opens a pool on it.
func copyOf(template string) (string, *pgxpool.Pool, error) {
	ctx := context.Background()
	base, err := url.Parse(os.Getenv("TEST_DATABASE_URL"))
	if err != nil || base.Host == "" {
		return "", nil, fmt.Errorf("TEST_DATABASE_URL is not set or not a URL: integration tests need a database")
	}
	admin, err := pgx.Connect(ctx, base.String())
	if err != nil {
		return "", nil, fmt.Errorf("connecting to the test server: %w", err)
	}
	defer admin.Close(ctx)
	name := testDBName("shared")
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()+" TEMPLATE "+pgx.Identifier{template}.Sanitize()); err != nil {
		return "", nil, fmt.Errorf("creating %s: %w", name, err)
	}
	base.Path = "/" + name
	cfg, err := pgxpool.ParseConfig(base.String())
	if err != nil {
		return name, nil, err
	}
	cfg.MaxConns = 32
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	return name, pool, err
}

// uniqueN numbers what unique, names and the id helpers hand out.
var uniqueN atomic.Int64

// unique returns name with a number no other call in this run gets.
func unique(name string) string {
	return fmt.Sprintf("%s_%05d", name, uniqueN.Add(1))
}

// names returns a function giving every name one suffix of the test's own, so the names keep their case and order
// against each other while no other test has them.
func names() func(string) string {
	n := uniqueN.Add(1)
	return func(name string) string { return fmt.Sprintf("%s_%05d", name, n) }
}

// built is what a builder made for one test: the slug of its series, and its names, ids and codes, which no other
// test has.
type built struct {
	slug string
	n    func(string) string // the test's own form of a name or email address; "" stays ""
	id   func(string) string // the test's own 18-digit id for an invented id, one each
	code func(string) string // the test's own share code for a code, one each
	num  func(int) int       // the test's own id number for an invented one (a CGE tournament's), one each
	// plain takes the test's own forms of names and codes out of text read back, so a check can be written as given
	plain func(string) string
}

// build returns the names, ids and codes of a new test in pool's database, its series named from slug: in the shared
// database each made the test's own, in a private copy each as given.
func build(pool *pgxpool.Pool, slug string) built {
	if pool != sharedDB.pool {
		same := func(s string) string { return s }
		return built{slug: slug, n: same, id: same, code: same, plain: same, num: func(n int) int { return n }}
	}
	k := uniqueN.Add(1)
	suffix, letters := fmt.Sprintf("_%05d", k), ""
	for i, v := 0, k; i < 5; i, v = i+1, v/26 {
		letters = string(rune('A'+v%26)) + letters
	}
	return built{
		slug: slug + suffix,
		n: func(name string) string {
			if name == "" {
				return ""
			}
			if local, domain, ok := strings.Cut(name, "@"); ok && strings.TrimSpace(local) != "" && strings.Contains(domain, ".") {
				return local + suffix + "@" + domain
			}
			return name + suffix
		},
		id:   func(id string) string { return fmt.Sprintf("1%05d%012s", k, id[max(0, len(id)-12):]) },
		code: func(code string) string { return code + letters },
		num:  func(n int) int { return 10_000_000 + int(k)*10_000 + n%10_000 },
		plain: func(s string) string {
			return strings.ReplaceAll(strings.ReplaceAll(s, suffix, ""), letters, "")
		},
	}
}

// snowflake returns an invented Discord id, 18 digits, no other test uses.
func snowflake() string {
	return fmt.Sprintf("1%017d", uniqueN.Add(1))
}

// cgeUser returns an invented CGE account id no other test uses.
func cgeUser() int64 {
	return 9_000_000 + uniqueN.Add(1)
}

// parallel holds the tests already marked parallel, as a test that asks for two databases may mark itself only once.
var parallel sync.Map

// template is one migrated database per test run, which migrated copies: much faster than migrating each time.
var template struct {
	once sync.Once
	name string
	err  error
}

// migrateTemplate creates and migrates the template database, closing every connection to it so it can be copied.
func migrateTemplate() (string, error) {
	ctx := context.Background()
	base, err := url.Parse(os.Getenv("TEST_DATABASE_URL"))
	if err != nil || base.Host == "" {
		return "", fmt.Errorf("TEST_DATABASE_URL is not set or not a URL: integration tests need a database")
	}
	admin, err := pgx.Connect(ctx, base.String())
	if err != nil {
		return "", fmt.Errorf("connecting to the test server: %w", err)
	}
	defer admin.Close(ctx)
	if os.Getenv("TEST_DATABASE_THROWAWAY") == "1" {
		if err := skipFlushes(ctx, admin); err != nil {
			return "", err
		}
	}
	if err := dropLeftOver(ctx, admin, time.Now()); err != nil {
		return "", err
	}
	name := testDBName("template")
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		return "", fmt.Errorf("creating %s: %w", name, err)
	}
	base.Path = "/" + name
	pool, err := pgxpool.New(ctx, base.String())
	if err != nil {
		return name, fmt.Errorf("opening %s: %w", name, err)
	}
	defer pool.Close()
	if err := MigrateRatings(ctx, pool); err != nil {
		return name, fmt.Errorf("MigrateRatings: %w", err)
	}
	// Accounts' ids start far from logins', so a test mixing the two up fails.
	if _, err := pool.Exec(ctx, "SELECT setval(pg_get_serial_sequence('accounts', 'account_id'), 1000)"); err != nil {
		return name, fmt.Errorf("moving accounts' ids on: %w", err)
	}
	return name, nil
}

// skipFlushes turns off the server's flushes to disk, which make each test's CREATE and DROP DATABASE slow.
// Only for a server thrown away after the run, as CI's is: a crash can corrupt it
// (https://www.postgresql.org/docs/current/non-durability.html).
func skipFlushes(ctx context.Context, admin *pgx.Conn) error {
	for _, stmt := range []string{"ALTER SYSTEM SET fsync = off", "ALTER SYSTEM SET full_page_writes = off", "ALTER SYSTEM SET synchronous_commit = off", "SELECT pg_reload_conf()"} {
		if _, err := admin.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("%s: %w", stmt, err)
		}
	}
	return nil
}

// TestMain drops the shared and template databases once every test has run.
func TestMain(m *testing.M) {
	code := m.Run()
	for _, p := range sharedDB.roles {
		p.Close()
	}
	if sharedDB.pool != nil {
		sharedDB.pool.Close()
	}
	if admin, err := pgx.Connect(context.Background(), os.Getenv("TEST_DATABASE_URL")); err == nil {
		for _, name := range []string{sharedDB.name, template.name} {
			if name == "" {
				continue
			}
			if _, err := admin.Exec(context.Background(), "DROP DATABASE "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); err != nil {
				fmt.Fprintf(os.Stderr, "dropping %s: %v\n", name, err)
				code = 1
			}
		}
		admin.Close(context.Background())
	}
	os.Exit(code)
}

// rowsOf runs query, which selects one text column, and returns its rows.
func rowsOf(t *testing.T, pool *pgxpool.Pool, query string) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), query)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return got
}

// asReader returns a pool on pool's database whose connections act as ratings_read.
func asReader(t *testing.T, pool *pgxpool.Pool) *pgxpool.Pool {
	t.Helper()
	return asRole(t, pool, "ratings_read")
}

// asBackupLogin returns a pool on the same database acting as ratings_backup, as the backup job's login does.
func asBackupLogin(t *testing.T, pool *pgxpool.Pool) *pgxpool.Pool {
	t.Helper()
	return asRole(t, pool, "ratings_backup")
}

// asAdminLogin returns a pool on the same database acting as ratings_admin, as the API's admin login does.
func asAdminLogin(t *testing.T, pool *pgxpool.Pool) *pgxpool.Pool {
	t.Helper()
	return asRole(t, pool, "ratings_admin")
}

// asPlayerLogin returns a pool on the same database acting as ratings_player, as the API's player login does.
func asPlayerLogin(t *testing.T, pool *pgxpool.Pool) *pgxpool.Pool {
	t.Helper()
	return asRole(t, pool, "ratings_player")
}

// asRole returns a pool on pool's database whose connections act as role: on the shared database, one pool per role
// for the whole run; on a private copy, one closed when the test ends.
func asRole(t *testing.T, pool *pgxpool.Pool, role string) *pgxpool.Pool {
	t.Helper()
	if pool == sharedDB.pool {
		sharedDB.mu.Lock()
		defer sharedDB.mu.Unlock()
		if p, ok := sharedDB.roles[role]; ok {
			return p
		}
	}
	cfg := pool.Config().Copy()
	cfg.MaxConns = min(cfg.MaxConns, 8)
	cfg.AfterConnect = func(ctx context.Context, c *pgx.Conn) error {
		_, err := c.Exec(ctx, "SET ROLE "+role)
		return err
	}
	p, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatalf("opening a %s pool: %v", role, err)
	}
	if pool != sharedDB.pool {
		t.Cleanup(p.Close)
		return p
	}
	if sharedDB.roles == nil {
		sharedDB.roles = map[string]*pgxpool.Pool{}
	}
	sharedDB.roles[role] = p
	return p
}

// makingRun lets one test at a time make a run in the shared database: attaching two runs' partitions at once deadlocks.
var makingRun sync.Mutex

// addRun inserts a run with status, published at publishedAt unless it is zero.
func addRun(t *testing.T, pool *pgxpool.Pool, status string, publishedAt time.Time) int64 {
	t.Helper()
	var published *time.Time
	if !publishedAt.IsZero() {
		published = &publishedAt
	}
	insert := "INSERT INTO rating_runs (engine_version, input_fingerprint, status, published_at) VALUES ('v1', 'f1', $1, $2) RETURNING run_id"
	var id int64
	if pool != sharedDB.pool {
		if err := pool.QueryRow(context.Background(), insert, status, published).Scan(&id); err != nil {
			t.Fatalf("inserting a %s run: %v", status, err)
		}
		return id
	}
	makingRun.Lock()
	defer makingRun.Unlock()
	// Attaching a run's partitions locks the tables they reference; taking those locks first, or none, keeps a test
	// writing them from deadlocking with it.
	for {
		err := pgx.BeginFunc(context.Background(), pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(context.Background(), "LOCK TABLE rating_runs, games, players IN SHARE ROW EXCLUSIVE MODE NOWAIT"); err != nil {
				return err
			}
			return tx.QueryRow(context.Background(), insert, status, published).Scan(&id)
		})
		if pgErr := (*pgconn.PgError)(nil); errors.As(err, &pgErr) && pgErr.Code == "55P03" {
			time.Sleep(5 * time.Millisecond)
			continue
		}
		if err != nil {
			t.Fatalf("inserting a %s run: %v", status, err)
		}
		return id
	}
}

func publishedRun(t *testing.T, pool *pgxpool.Pool) int64 {
	t.Helper()
	return addRun(t, pool, "complete", time.Date(2026, 9, 27, 4, 0, 0, 0, time.UTC))
}

// withSpans records run's catalogue spans from the games placed so far, as the engine does in a run.
func withSpans(t *testing.T, pool *pgxpool.Pool, run int64) {
	t.Helper()
	ctx := context.Background()
	if _, err := pool.Exec(ctx, "DELETE FROM catalogue_spans WHERE run_id = $1", run); err != nil {
		t.Fatalf("clearing run %d's catalogue spans: %v", run, err)
	}
	if _, err := pool.Exec(ctx, "SELECT derive_catalogue_spans($1)", run); err != nil {
		t.Fatalf("deriving run %d's catalogue spans: %v", run, err)
	}
}

func makeCurrent(t *testing.T, pool *pgxpool.Pool, run int64) {
	t.Helper()
	_, err := pool.Exec(context.Background(),
		"INSERT INTO current_run (run_id) VALUES ($1) ON CONFLICT (ranking_id) DO UPDATE SET run_id = excluded.run_id", run)
	if err != nil {
		t.Fatalf("making run %d current: %v", run, err)
	}
}

func addPlayers(t *testing.T, pool *pgxpool.Pool, names ...string) {
	t.Helper()
	for _, n := range names {
		if _, err := pool.Exec(context.Background(), "INSERT INTO players (name) VALUES ($1)", n); err != nil {
			t.Fatalf("adding player %s: %v", n, err)
		}
	}
}

// hideAccount gives the player name a CGE account marked how, "deleted" or "banned", which hides them on the site.
func hideAccount(t *testing.T, pool *pgxpool.Pool, name, how string) {
	t.Helper()
	tag, err := pool.Exec(context.Background(), `
		INSERT INTO player_accounts (cge_user, player_id, name, deleted, banned)
		SELECT $3, player_id, name, $2 = 'deleted', $2 = 'banned'
		FROM players WHERE name = $1`, name, how, cgeUser())
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("marking %s's account %s: %v (%d rows)", name, how, err, tag.RowsAffected())
	}
}

// playerID returns the id of the player named name, adding the player first when there is none, as a run's rows
// name players the games hold.
func playerID(t *testing.T, pool *pgxpool.Pool, name string) int64 {
	t.Helper()
	var id int64
	err := pool.QueryRow(context.Background(), `
		WITH added AS (INSERT INTO players (name) VALUES ($1) ON CONFLICT (name) DO NOTHING RETURNING player_id)
		SELECT player_id FROM added UNION ALL SELECT player_id FROM players WHERE name = $1`, name).Scan(&id)
	if err != nil {
		t.Fatalf("finding player %s: %v", name, err)
	}
	return id
}

func addRating(t *testing.T, pool *pgxpool.Pool, run int64, model string, format int, name string, rank *int, cRating float64) {
	t.Helper()
	ctx := context.Background()
	id := playerID(t, pool, name)
	_, err := pool.Exec(ctx, `
		INSERT INTO player_ratings (run_id, model_type, player_count, player_id, rating, rd, sigma, c_rating, rank,
			rank_delta, games_played, opponents_count, wins, losses, draws, win_rate, last_played)
		VALUES ($1, $2, $3, $4, $5::float8 + 100, 50, 0.06, $5::float8, $6, -2, 12, 9, 7, 4, 1, 58.3, '2025-02-17')`,
		run, model, format, id, cRating, rank)
	if err != nil {
		t.Fatalf("inserting %s's rating in run %d: %v", name, run, err)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO rating_history (run_id, model_type, player_count, player_id, period_date, rating, rd, c_rating)
		VALUES ($1, $2, $3, $4, '2025-01-01', $5::float8 + 100, 50, $5::float8)
		ON CONFLICT (run_id, model_type, player_count, player_id, period_date) DO NOTHING`,
		run, model, format, id, cRating)
	if err != nil {
		t.Fatalf("inserting %s's rating history in run %d: %v", name, run, err)
	}
}

// setSeats replaces the seats of every game named like pattern (SQL LIKE), adding players as needed; each
// seat's place follows its score, and its culture is the score, or 0 below 0.
func setSeats(t *testing.T, pool *pgxpool.Pool, pattern string, seats ...Seat) {
	t.Helper()
	ctx := context.Background()
	var names []string
	var scores []float64
	for _, s := range seats {
		names, scores = append(names, s.Name), append(scores, s.Score)
	}
	steps := []struct {
		q    string
		args []any
	}{
		{"DELETE FROM seats WHERE game_id IN (SELECT game_id FROM games WHERE name LIKE $1)", []any{pattern}},
		{"INSERT INTO players (name) SELECT unnest($1::text[]) ON CONFLICT (name) DO NOTHING", []any{names}},
		{`INSERT INTO seats (game_id, seat, player_id, culture, recorded_score, place)
		  SELECT g.game_id, s.seat, p.player_id, greatest(s.score, 0), s.score,
		         rank() OVER (PARTITION BY g.game_id ORDER BY s.score DESC)
		  FROM games g CROSS JOIN unnest($2::text[], $3::float8[]) WITH ORDINALITY AS s(name, score, seat)
		  JOIN players p ON p.name = s.name WHERE g.name LIKE $1`, []any{pattern, names, scores}},
	}
	for _, step := range steps {
		if _, err := pool.Exec(ctx, step.q, step.args...); err != nil {
			t.Fatalf("setting the seats of %s: %v\n%s", pattern, err, step.q)
		}
	}
}
