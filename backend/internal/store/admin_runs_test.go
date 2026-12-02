//go:build integration

package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestPublishMakesACompleteRunCurrentAndRefusesOthers(t *testing.T) {
	pool := migrated(t) // one run is current in the database
	ctx := context.Background()
	a := NewAdminStore(asAdminLogin(t, pool))
	first := addRun(t, pool, "complete", time.Date(2026, 9, 27, 4, 0, 0, 0, time.UTC))
	makeCurrent(t, pool, first)
	second := addRun(t, pool, "complete", time.Time{})
	running := addRun(t, pool, "running", time.Time{})
	failed := addRun(t, pool, "failed", time.Time{})

	if err := a.Publish(ctx, second); err != nil {
		t.Fatalf("Publish(%d): %v", second, err)
	}
	runs, _ := a.Runs(ctx)
	for _, r := range runs {
		if (r.ID == second) != r.Current || (r.ID == second && r.PublishedAt == nil) {
			t.Errorf("after publishing %d, run %+v", second, r)
		}
	}
	if err := a.Publish(ctx, first); err != nil {
		t.Errorf("rolling back to %d: %v", first, err)
	}
	for _, id := range []int64{running, failed} {
		if err := a.Publish(ctx, id); !errors.Is(err, ErrRunNotComplete) {
			t.Errorf("Publish(%d) = %v, want ErrRunNotComplete", id, err)
		}
	}
	if err := a.Publish(ctx, 9999); !errors.Is(err, ErrRunNotFound) {
		t.Errorf("Publish(9999) = %v, want ErrRunNotFound", err)
	}
}
