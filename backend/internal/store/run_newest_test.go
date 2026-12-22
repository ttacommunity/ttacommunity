//go:build integration

package store

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// addRunOf adds a run with status to a ranking.
func addRunOf(t *testing.T, pool *pgxpool.Pool, ranking, status string) int64 {
	t.Helper()
	run := addRun(t, pool, status, time.Time{})
	exec(t, pool, "moving the run to the ranking", "UPDATE rating_runs SET ranking_id = (SELECT ranking_id FROM rankings WHERE slug = $2) WHERE run_id = $1", run, ranking)
	return run
}

func TestNewestRunIsTheRankingsLastRunWhateverItsStatus(t *testing.T) {
	pool, b := catalogue(t)
	ctx := context.Background()
	ranking := b.n("snails")
	exec(t, pool, "adding a ranking", "INSERT INTO rankings (slug, name) VALUES ($1, $1)", ranking)
	if run, status, err := NewestRun(ctx, pool, ranking); err != nil || run != 0 || status != "" {
		t.Fatalf("NewestRun of a ranking never rated = %d, %q, %v; want no run", run, status, err)
	}
	addRunOf(t, pool, ranking, "complete")
	second := addRunOf(t, pool, ranking, "failed")

	run, status, err := NewestRun(ctx, pool, ranking)

	if err != nil || run != second || status != "failed" {
		t.Errorf("NewestRun after a complete run and then a failed one = %d, %q, %v; want the second, run %d, failed", run, status, err, second)
	}
	if _, _, err := NewestRun(ctx, pool, "no_such_ranking"); !errors.Is(err, ErrRankingNotFound) {
		t.Errorf("NewestRun of an unknown ranking = %v, want ErrRankingNotFound", err)
	}
}

func TestPublishNewRunPublishesOnlyANewRunThatCompleted(t *testing.T) {
	tests := []struct {
		name    string
		status  string // of the run the engine left; "" when it left none
		want    error
		wantNow string
	}{
		{"the engine left no run", "", ErrNoNewRun, "the run before"},
		{"the engine's run failed", "failed", ErrRunNotComplete, "the run before"},
		{"the engine's run completed", "complete", nil, "the new run, audited"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool, b := catalogue(t)
			ctx := context.Background()
			ranking := b.n("snails")
			exec(t, pool, "adding a ranking", "INSERT INTO rankings (slug, name) VALUES ($1, $1)", ranking)
			before := addRunOf(t, pool, ranking, "complete")
			exec(t, pool, "publishing the run before", "INSERT INTO current_run (ranking_id, run_id) SELECT ranking_id, run_id FROM rating_runs WHERE run_id = $1", before)
			if tt.status != "" {
				addRunOf(t, pool, ranking, tt.status)
			}

			_, err := PublishNewRun(ctx, pool, ranking, before)

			now := rowsOf(t, pool, fmt.Sprintf(`
				SELECT CASE WHEN c.run_id = %d THEN 'the run before' ELSE 'the new run' END ||
				       CASE WHEN EXISTS (SELECT 1 FROM admin_audit a WHERE a.action = 'run.publish' AND a.target = c.run_id::text) THEN ', audited' ELSE '' END
				FROM current_run c JOIN rankings k USING (ranking_id) WHERE k.slug = '%s'`, before, ranking))
			if !errors.Is(err, tt.want) || len(now) != 1 || now[0] != tt.wantNow {
				t.Errorf("PublishNewRun = %v, and the site shows %v; want %v, showing %q", err, now, tt.want, tt.wantNow)
			}
		})
	}
}

func TestPublishNewRunQueuesNoNewsOfACommunityRun(t *testing.T) {
	pool := alone(t) // publishes runs of the community ranking, which every shared test reads
	ctx := context.Background()
	news := func(run int64) []string {
		return rowsOf(t, pool, fmt.Sprintf("SELECT kind FROM notification_outbox WHERE published_run_id = %d ORDER BY 1", run))
	}
	byAdmin := addRun(t, pool, "complete", time.Time{})
	if err := NewAdminStore(pool).Publish(ctx, byAdmin); err != nil || len(news(byAdmin)) == 0 {
		t.Fatalf("an admin's publish = %v with news %v, want its news queued", err, news(byAdmin))
	}
	bySync := addRun(t, pool, "complete", time.Time{})

	run, err := PublishNewRun(ctx, pool, "community", byAdmin)

	if err != nil || run != bySync || len(news(bySync)) != 0 {
		t.Errorf("PublishNewRun = run %d, %v, with news %v; want run %d published and no news of it", run, err, news(bySync), bySync)
	}
}
