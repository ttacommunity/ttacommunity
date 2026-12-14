//go:build integration

package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestLastCGESyncIsWhenTheNewestSyncThatCompletedStartedAndWhetherOneSinceDidNot(t *testing.T) {
	pool := alone(t) // reads the newest row of the whole table
	ctx := context.Background()
	at := func(day int) time.Time { return time.Date(2031, 3, day, 0, 0, 0, 0, time.UTC) }
	sync := func(day int, finished, ok bool) {
		t.Helper()
		id, err := StartCGESync(ctx, pool, at(day))
		if err == nil && finished {
			err = FinishCGESync(ctx, pool, id, at(day).Add(time.Hour), ok)
		}
		if err != nil {
			t.Fatalf("recording day %d's sync: %v", day, err)
		}
	}
	steps := []struct {
		name     string
		add      func()
		want     time.Time
		wantOwed bool
	}{
		{"before any sync", func() {}, time.Time{}, false},
		{"after syncs completed on days 1 and 2", func() { sync(1, true, true); sync(2, true, true) }, at(2), false},
		{"after day 3's failed", func() { sync(3, true, false) }, at(2), true},
		{"after day 4's died while running", func() { sync(4, false, false) }, at(2), true},
		{"after day 5's completed", func() { sync(5, true, true) }, at(5), false},
	}
	for _, step := range steps {
		step.add()
		last, owed, err := LastCGESync(ctx, pool)
		if err != nil || !last.Equal(step.want) || owed != step.wantOwed {
			t.Errorf("LastCGESync %s = %v, owed %v, %v; want %v, owed %v", step.name, last, owed, err, step.want, step.wantOwed)
		}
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
