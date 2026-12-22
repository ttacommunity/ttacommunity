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

// CGETournamentSyncs returns when each of CGE's tournaments was last loaded by a sync: when that sync began reading.
func CGETournamentSyncs(ctx context.Context, pool *pgxpool.Pool) (map[int]time.Time, error) {
	rows, err := pool.Query(ctx, "SELECT cge_tournament, synced_at FROM cge_tournament_syncs")
	if err != nil {
		return nil, fmt.Errorf("reading when CGE's tournaments were last loaded: %w", err)
	}
	loaded := map[int]time.Time{}
	var id int
	var at time.Time
	if _, err := pgx.ForEachRow(rows, []any{&id, &at}, func() error {
		loaded[id] = at.UTC()
		return nil
	}); err != nil {
		return nil, fmt.Errorf("reading when CGE's tournaments were last loaded: %w", err)
	}
	return loaded, nil
}

// NoteCGETournamentSyncs records that a sync which began reading at a time loaded CGE's tournaments ids.
func NoteCGETournamentSyncs(ctx context.Context, pool *pgxpool.Pool, ids []int, at time.Time) error {
	if _, err := pool.Exec(ctx, `
		INSERT INTO cge_tournament_syncs (cge_tournament, synced_at) SELECT unnest($1::int[]), $2
		ON CONFLICT (cge_tournament) DO UPDATE SET synced_at = excluded.synced_at`, ids, at); err != nil {
		return fmt.Errorf("recording when CGE's tournaments were loaded: %w", err)
	}
	return nil
}

// StartCGESync records a sync starting at now and returns its id. Only the newest sync keeps a log, so the
// earlier ones' are cleared.
func StartCGESync(ctx context.Context, pool *pgxpool.Pool, now time.Time) (int64, error) {
	var id int64
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "UPDATE cge_syncs SET log = '' WHERE log <> ''"); err != nil {
			return err
		}
		return tx.QueryRow(ctx, "INSERT INTO cge_syncs (started_at) VALUES ($1) RETURNING sync_id", now).Scan(&id)
	})
	if err != nil {
		return 0, fmt.Errorf("recording the sync with CGE's API: %w", err)
	}
	return id, nil
}

// CGESyncStep is where a sync is: its step's number among Of and its name, and how far through it, Done of
// Total (Total 0 for a step that is one action).
type CGESyncStep struct {
	Number, Of  int
	Name        string
	Done, Total int
}

// SetCGESyncStep records the step a sync is on and how far through it.
func SetCGESyncStep(ctx context.Context, pool *pgxpool.Pool, id int64, s CGESyncStep) error {
	_, err := pool.Exec(ctx, "UPDATE cge_syncs SET step_number = $2, steps = $3, step = $4, done = $5, total = $6 WHERE sync_id = $1",
		id, s.Number, s.Of, s.Name, s.Done, s.Total)
	if err != nil {
		return fmt.Errorf("recording the sync's step: %w", err)
	}
	return nil
}

// AppendCGESyncLog adds text to what a sync has written so far.
func AppendCGESyncLog(ctx context.Context, pool *pgxpool.Pool, id int64, text string) error {
	if _, err := pool.Exec(ctx, "UPDATE cge_syncs SET log = log || $2 WHERE sync_id = $1", id, text); err != nil {
		return fmt.Errorf("recording the sync's log: %w", err)
	}
	return nil
}

// CGESyncState is the newest sync as admin shows it: when it started and ended, its status (running, complete
// or failed), the step it is on or ended at, and its log.
type CGESyncState struct {
	StartedAt  time.Time
	FinishedAt *time.Time
	Status     string
	Step       CGESyncStep
	Log        string
}

// NewestCGESync returns the newest sync, and false when none was ever recorded.
func NewestCGESync(ctx context.Context, pool interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}) (CGESyncState, bool, error) {
	var s CGESyncState
	err := pool.QueryRow(ctx, `
		SELECT started_at, finished_at, status, step_number, steps, step, done, total, log
		FROM cge_syncs ORDER BY sync_id DESC LIMIT 1`).
		Scan(&s.StartedAt, &s.FinishedAt, &s.Status, &s.Step.Number, &s.Step.Of, &s.Step.Name, &s.Step.Done, &s.Step.Total, &s.Log)
	if errors.Is(err, pgx.ErrNoRows) {
		return CGESyncState{}, false, nil
	}
	if err != nil {
		return CGESyncState{}, false, fmt.Errorf("reading the newest sync with CGE's API: %w", err)
	}
	return s, true, nil
}

// RunStep returns how far a ranking's running run is, as the engine reports it ("[9/31] …"): its step and how
// many there are, or false when no run of it is going or it has reported none yet.
func RunStep(ctx context.Context, pool *pgxpool.Pool, ranking string) (done, total int, ok bool, err error) {
	var line string
	err = pool.QueryRow(ctx, `
		SELECT p.line FROM run_progress p
		JOIN rating_runs r USING (run_id) JOIN rankings k USING (ranking_id)
		WHERE k.slug = $1 AND r.status = 'running'
		ORDER BY r.run_id DESC LIMIT 1`, ranking).Scan(&line)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, false, nil
	}
	if err != nil {
		return 0, 0, false, fmt.Errorf("reading %s's run progress: %w", ranking, err)
	}
	if _, err := fmt.Sscanf(line, "[%d/%d]", &done, &total); err != nil {
		return 0, 0, false, nil
	}
	return done, total, true, nil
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

// PublishNewRun publishes a ranking's newest run, queueing no news of it, with an audit entry, and returns it. before is the ranking's newest run before the engine ran: it returns ErrNoNewRun when that is still the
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
		if err := tx.PublishQuietly(ctx, run); err != nil {
			return err
		}
		return tx.Audit(ctx, "", "run.publish", fmt.Sprint(run), map[string]any{"by": "sync"})
	})
	if err != nil {
		return run, fmt.Errorf("publishing run %d, which ended %s: %w", run, status, err)
	}
	return run, nil
}

// NewestCGESync returns the newest sync with CGE's API recorded, and false when none ever was.
func (a *AdminStore) NewestCGESync(ctx context.Context) (CGESyncState, bool, error) {
	return NewestCGESync(ctx, a.pool)
}
