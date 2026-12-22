//go:build integration

package store

import (
	"context"
	"errors"
	"maps"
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

func TestTheNewestSyncShowsItsStepAndOnlyItKeepsALog(t *testing.T) {
	pool := alone(t) // reads the newest sync of all, which other tests' syncs would be
	ctx := context.Background()
	if _, found, err := NewestCGESync(ctx, pool); err != nil || found {
		t.Fatalf("NewestCGESync before any sync = found %v, %v; want none", found, err)
	}
	first, err := StartCGESync(ctx, pool, time.Date(2026, 12, 15, 1, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("StartCGESync: %v", err)
	}
	step := CGESyncStep{Number: 1, Of: 5, Name: "Fetching from CGE", Done: 12, Total: 30}
	if err := SetCGESyncStep(ctx, pool, first, step); err != nil {
		t.Fatalf("SetCGESyncStep: %v", err)
	}
	for _, line := range []string{"fetched\n", "loaded\n"} {
		if err := AppendCGESyncLog(ctx, pool, first, line); err != nil {
			t.Fatalf("AppendCGESyncLog: %v", err)
		}
	}

	got, found, err := NewestCGESync(ctx, pool)
	if err != nil || !found || got.Status != "running" || got.Step != step || got.Log != "fetched\nloaded\n" {
		t.Errorf("NewestCGESync = %+v, found %v, %v; want it running at %+v with both log lines", got, found, err, step)
	}

	if err := FinishCGESync(ctx, pool, first, time.Date(2026, 12, 15, 1, 7, 0, 0, time.UTC), true); err != nil {
		t.Fatalf("FinishCGESync: %v", err)
	}
	if _, err := StartCGESync(ctx, pool, time.Date(2026, 12, 16, 1, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("StartCGESync: %v", err)
	}
	var kept int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM cge_syncs WHERE log <> ''").Scan(&kept); err != nil || kept != 0 {
		t.Errorf("%d syncs keep a log after a new one started (%v), want the earlier one's cleared", kept, err)
	}
}

func TestRunStepReadsHowFarARankingsRunningRunIs(t *testing.T) {
	pool := alone(t) // reads the community ranking's running run, which other tests make too
	ctx := context.Background()
	if _, _, ok, err := RunStep(ctx, pool, "community"); err != nil || ok {
		t.Fatalf("RunStep with no run going = ok %v, %v; want none", ok, err)
	}
	run := addRun(t, pool, "running", time.Time{})
	exec(t, pool, "reporting the run's progress", "INSERT INTO run_progress (run_id, line) VALUES ($1, '[9/31] titles | elapsed 1m02s')", run)

	done, total, ok, err := RunStep(ctx, pool, "community")
	if err != nil || !ok || done != 9 || total != 31 {
		t.Errorf("RunStep = %d of %d, ok %v, %v; want 9 of 31", done, total, ok, err)
	}
}

func TestCGETournamentSyncsAreWhenEachTournamentWasLastLoaded(t *testing.T) {
	pool := alone(t) // reads the whole table
	ctx := context.Background()
	at := func(day int) time.Time { return time.Date(2031, 3, day, 0, 0, 0, 0, time.UTC) }
	steps := []struct {
		name   string
		loaded []int
		on     int
		want   map[int]time.Time
	}{
		{"before any load", nil, 1, map[int]time.Time{}},
		{"two tournaments loaded on day 1", []int{42, 7}, 1, map[int]time.Time{42: at(1), 7: at(1)}},
		{"one of them and a new one loaded on day 3", []int{7, 99}, 3, map[int]time.Time{42: at(1), 7: at(3), 99: at(3)}},
	}
	for _, step := range steps {
		if err := NoteCGETournamentSyncs(ctx, pool, step.loaded, at(step.on)); err != nil {
			t.Fatalf("%s: NoteCGETournamentSyncs: %v", step.name, err)
		}
		got, err := CGETournamentSyncs(ctx, pool)
		if err != nil {
			t.Fatalf("%s: CGETournamentSyncs: %v", step.name, err)
		}
		if !maps.EqualFunc(got, step.want, time.Time.Equal) {
			t.Errorf("%s: last loads = %v, want %v", step.name, got, step.want)
		}
	}
}
