package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"ttacommunity/backend/internal/enginejob"
	"ttacommunity/backend/internal/store"
)

// fakeJobs is the cluster's engine Jobs: a start fails with startErr, and each ask whether one is going takes the
// next answer of going (none left: not going).
type fakeJobs struct {
	startErr error
	going    []bool
	goingErr error
	started  [][]string
	asked    int
}

func (f *fakeJobs) StartWith(_ context.Context, args ...string) (string, error) {
	f.started = append(f.started, args)
	return "engine-1", f.startErr
}

func (f *fakeJobs) Going(context.Context) (bool, error) {
	f.asked++
	if f.goingErr != nil || len(f.going) == 0 {
		return false, f.goingErr
	}
	going := f.going[0]
	f.going = f.going[1:]
	return going, nil
}

func TestJobEngineStartsARunOfTheRankingAndWaitsUntilItEnds(t *testing.T) {
	jobs := &fakeJobs{going: []bool{true, true, false}}
	var waited []time.Duration
	e := jobEngine{jobs: jobs, every: 15 * time.Second, wait: func(_ context.Context, d time.Duration) error {
		waited = append(waited, d)
		return nil
	}}

	err := e.Rate(context.Background(), "community")

	if err != nil || len(jobs.started) != 1 || !slices.Equal(jobs.started[0], []string{"--ranking", "community"}) {
		t.Errorf("Rate(community) = %v after starting %v, want one run started with --ranking community", err, jobs.started)
	}
	if jobs.asked != 3 || len(waited) != 3 {
		t.Errorf("asked whether the run was going %d times with %d waits, want 3 of each: until it had ended", jobs.asked, len(waited))
	}
}

func TestJobEngineFailsWhenTheRunCannotBeStartedOrWatched(t *testing.T) {
	stopped, stop := context.WithCancel(context.Background())
	stop()
	tests := []struct {
		name string
		ctx  context.Context
		jobs *fakeJobs
		want error
	}{
		{"a run is already going", context.Background(), &fakeJobs{startErr: enginejob.ErrRunning}, enginejob.ErrRunning},
		{"the cluster does not answer", context.Background(), &fakeJobs{goingErr: errors.New("no answer")}, nil},
		{"the sync is stopped while waiting", stopped, &fakeJobs{going: []bool{true}}, context.Canceled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := jobEngine{jobs: tt.jobs, every: time.Second, wait: func(ctx context.Context, _ time.Duration) error { return ctx.Err() }}
			err := e.Rate(tt.ctx, "community")
			if err == nil || (tt.want != nil && !errors.Is(err, tt.want)) {
				t.Errorf("Rate = %v, want an error (%v)", err, tt.want)
			}
		})
	}
}

func TestLocalEngineRunsItsCommandForTheRanking(t *testing.T) {
	tests := []struct {
		name    string
		command []string
		wantErr bool
		wantOut string
	}{
		{"the command succeeds", []string{"go", "env", "GOOS", "--"}, false, ""},
		{"the command fails, having been given the ranking", []string{"go", "help"}, true, "--ranking community"},
		{"the command is not installed", []string{"no-such-engine-command"}, true, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out strings.Builder
			e := localEngine{dir: t.TempDir(), command: tt.command, out: &out}
			err := e.Rate(context.Background(), "community")
			if (err != nil) != tt.wantErr || !strings.Contains(out.String(), tt.wantOut) {
				t.Errorf("Rate with %v = %v printing %q, want error %v and output holding %q", tt.command, err, out.String(), tt.wantErr, tt.wantOut)
			}
		})
	}
}

func TestRateEachTriesEveryRankingAndReportsTheOnesThatFailed(t *testing.T) {
	broken := errors.New("broken")
	var tried []string

	err := rateEach(context.Background(), []string{"snails", "slugs", "worms"}, func(ranking string) error {
		tried = append(tried, ranking)
		if ranking == "snails" {
			return broken
		}
		return nil
	})

	if !slices.Equal(tried, []string{"snails", "slugs", "worms"}) {
		t.Errorf("rated %v, want all three, in order, though the first failed", tried)
	}
	if !errors.Is(err, broken) || !strings.Contains(err.Error(), "snails") || strings.Contains(err.Error(), "slugs") {
		t.Errorf("err = %v, want it to name snails alone and why it failed", err)
	}
}

func TestRateEachStartsNoMoreOnceTheSyncIsStopped(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	var tried []string

	err := rateEach(ctx, []string{"snails", "slugs"}, func(ranking string) error {
		tried = append(tried, ranking)
		stop()
		return ctx.Err()
	})

	if !slices.Equal(tried, []string{"snails"}) || !errors.Is(err, context.Canceled) {
		t.Errorf("rated %v with %v, want only snails, and the stop reported", tried, err)
	}
}

func TestNotRated(t *testing.T) {
	community := []string{"community"}
	tests := []struct {
		name     string
		rankings []string
		owed     bool
		got      store.CGEAPIApplied
		want     bool
	}{
		{"nothing written", community, false, store.CGEAPIApplied{Matched: 4, IDsLearned: 2}, true},
		{"a game added", community, false, store.CGEAPIApplied{Added: 1}, false},
		{"a game took CGE's state or result", community, false, store.CGEAPIApplied{Updated: 1}, false},
		{"a stage's settings changed", community, false, store.CGEAPIApplied{SettingsWritten: 1}, false},
		{"a group took CGE's id", community, false, store.CGEAPIApplied{GroupsLinked: 1}, false},
		{"nothing written, but the sync before did not complete", community, true, store.CGEAPIApplied{}, false},
		{"a game added, no ranking asked for", nil, false, store.CGEAPIApplied{Added: 1}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := notRated(tt.rankings, tt.owed, tt.got); (got != "") != tt.want {
				t.Errorf("notRated(%v, owed %v, %+v) = %q, want a reason: %v", tt.rankings, tt.owed, tt.got, got, tt.want)
			}
		})
	}
}

func TestParseRankings(t *testing.T) {
	tests := []struct {
		name, in string
		want     []string
		wantErr  bool
	}{
		{"several, in the order given", "community, superblitz", []string{"community", "superblitz"}, false},
		{"none: no ranking is rated", "", nil, false},
		{"not a ranking's name", "community,--make-current", nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseRankings(tt.in)
			if !slices.Equal(got, tt.want) || (err != nil) != tt.wantErr {
				t.Errorf("parseRankings(%q) = %v, %v; want %v, error %v", tt.in, got, err, tt.want, tt.wantErr)
			}
		})
	}
}
