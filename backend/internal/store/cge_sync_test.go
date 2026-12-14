//go:build integration

package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestLastCGESyncIsWhenTheNewestSyncThatCompletedStarted(t *testing.T) {
	pool := alone(t) // reads the newest row of the whole table
	ctx := context.Background()
	at := func(day int) time.Time { return time.Date(2031, 3, day, 0, 0, 0, 0, time.UTC) }
	if last, err := LastCGESync(ctx, pool); err != nil || !last.IsZero() {
		t.Fatalf("LastCGESync before any sync = %v, %v; want the zero time", last, err)
	}
	for _, s := range []struct {
		day      int
		finished bool
		ok       bool
	}{{1, true, true}, {2, true, true}, {3, true, false}, {4, false, false}} {
		id, err := StartCGESync(ctx, pool, at(s.day))
		if err != nil {
			t.Fatalf("StartCGESync: %v", err)
		}
		if s.finished {
			if err := FinishCGESync(ctx, pool, id, at(s.day).Add(time.Hour), s.ok); err != nil {
				t.Fatalf("FinishCGESync: %v", err)
			}
		}
	}

	last, err := LastCGESync(ctx, pool)

	if err != nil || !last.Equal(at(2)) {
		t.Errorf("LastCGESync after syncs that completed on days 1 and 2, failed on 3 and still run on 4 = %v, %v; want day 2's start", last, err)
	}
}

func TestLockCGESyncRefusesASecondSyncUntilTheFirstEnds(t *testing.T) {
	pool := alone(t) // the lock is the database's, one for every sync
	ctx := context.Background()
	release, err := LockCGESync(ctx, pool)
	if err != nil {
		t.Fatalf("LockCGESync: %v", err)
	}

	held, second := LockCGESync(ctx, pool)
	if second == nil {
		held()
	}
	release()
	again, third := LockCGESync(ctx, pool)

	if !errors.Is(second, ErrSyncGoing) || third != nil {
		t.Errorf("a second sync while one is going = %v, and one after it ended = %v; want ErrSyncGoing, then none", second, third)
	}
	if third == nil {
		again()
	}
}
