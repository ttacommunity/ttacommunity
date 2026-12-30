// After a load that changed something, a sync rates each ranking with the rating engine and publishes the run.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"ttacommunity/backend/internal/enginejob"
	"ttacommunity/backend/internal/store"
)

// engine rates a ranking: it runs the rating engine for it, which writes a new run, and returns when it ended.
type engine interface {
	Rate(ctx context.Context, ranking string) error
}

// jobStarter is what a sync uses of the cluster's engine Jobs: enginejob.Starter's.
type jobStarter interface {
	StartWith(ctx context.Context, args ...string) (string, error)
	Going(ctx context.Context) (bool, error)
}

// jobEngine runs the engine as a Job of the cluster's engine CronJob, asking every so often whether it ended.
type jobEngine struct {
	jobs  jobStarter
	every time.Duration
	wait  func(context.Context, time.Duration) error
}

// Rate starts a Job for ranking and waits until none of the engine's Jobs is going. It returns
// enginejob.ErrRunning when one was going already.
func (e jobEngine) Rate(ctx context.Context, ranking string) error {
	if _, err := e.jobs.StartWith(ctx, "--ranking", ranking); err != nil {
		return err
	}
	for {
		if err := e.wait(ctx, e.every); err != nil {
			return err
		}
		going, err := e.jobs.Going(ctx)
		if err != nil {
			return err
		}
		if !going {
			return nil
		}
	}
}

// localEngine runs the engine as a command on this machine, in dir, writing what it prints to out.
type localEngine struct {
	dir     string
	command []string
	out     io.Writer
}

// localCommand runs the engine from its folder with uv, as a developer does by hand.
var localCommand = []string{"uv", "run", "--frozen", "python", "-m", "tta_ratings_engine.run"}

// Rate runs the command for ranking and waits for it to end.
func (e localEngine) Rate(ctx context.Context, ranking string) error {
	cmd := exec.CommandContext(ctx, e.command[0], append(e.command[1:len(e.command):len(e.command)], "--ranking", ranking)...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = e.dir, e.out, e.out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("running the engine in %s: %w", e.dir, err)
	}
	return nil
}

// engineFromEnv returns how this sync runs the engine: as a Job of the CronJob ENGINE_CRONJOB names, in a cluster,
// else as a command in the folder ENGINE_DIR names. With neither it returns nil.
func engineFromEnv(out io.Writer) (engine, error) {
	if cj := os.Getenv("ENGINE_CRONJOB"); cj != "" {
		starter, err := enginejob.InCluster(cj)
		if err != nil {
			return nil, fmt.Errorf("ENGINE_CRONJOB is set: %w", err)
		}
		return jobEngine{jobs: starter, every: 15 * time.Second, wait: wait}, nil
	}
	if dir := os.Getenv("ENGINE_DIR"); dir != "" {
		return localEngine{dir: dir, command: localCommand, out: out}, nil
	}
	return nil, nil
}

var rankingSlug = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// parseRankings reads -rankings: rankings' names, separated by commas; nothing is none.
func parseRankings(s string) ([]string, error) {
	var rankings []string
	for _, r := range strings.Split(s, ",") {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		if !rankingSlug.MatchString(r) {
			return nil, fmt.Errorf("-rankings: %q is not a ranking's name", r)
		}
		rankings = append(rankings, r)
	}
	return rankings, nil
}

// notRated says why a sync rates no ranking, or "" when it rates them: it rates when the load changed what the
// engine reads (a game added, a game's state or result, a stage's settings), or when owed: the sync before did
// not complete, so what it loaded may not be rated yet.
func notRated(rankings []string, owed bool, got store.CGEAPIApplied) string {
	switch {
	case len(rankings) == 0:
		return "none was asked for"
	case !owed && got.Added+got.Updated+got.SettingsWritten+got.GroupsLinked == 0:
		return "the load changed no game, no stage's settings and no group's CGE id"
	}
	return ""
}

// rate rates each ranking with eng and publishes the run it wrote, with no news of it, writing a line for each
// to w. A ranking whose engine fails or leaves no complete run does not keep the others from being rated.
func rate(ctx context.Context, w *progress, eng engine, pool *pgxpool.Pool, rankings []string) error {
	admin := store.NewAdminStore(pool)
	prewarm := func(run int64) {
		if _, err := admin.PrewarmPlayerPages(ctx, run); err != nil && !errors.Is(err, context.Canceled) {
			fmt.Fprintf(w, "  run %d's player pages were not prewarmed; they load as they are visited\n", run)
		}
	}
	published := map[string]int64{}
	err := rateEach(ctx, rankings, func(ranking string) error {
		before, _, err := store.NewestRun(ctx, pool, ranking)
		if err != nil {
			return err
		}
		stop := w.watchRun(ctx, ranking, runWatchEvery)
		err = eng.Rate(ctx, ranking)
		stop()
		if err != nil {
			return err
		}
		run, err := store.PublishNewRun(ctx, pool, ranking, before)
		if err != nil {
			return err
		}
		published[ranking] = run
		fmt.Fprintf(w, "rated %s: run %d, published\n", ranking, run)
		prewarm(run)
		return nil
	})
	// The later runs evicted the first ranking's pages, the most read.
	if first := published[rankings[0]]; first != 0 && len(rankings) > 1 {
		prewarm(first)
	}
	return err
}

// rateEach calls one for each ranking in order, going on when one fails but not once ctx has ended. It returns
// every failure, each naming its ranking.
func rateEach(ctx context.Context, rankings []string, one func(ranking string) error) error {
	var failed []error
	for _, ranking := range rankings {
		if err := one(ranking); err != nil {
			failed = append(failed, fmt.Errorf("rating %s: %w", ranking, err))
		}
		if ctx.Err() != nil {
			break
		}
	}
	return errors.Join(failed...)
}

// runWatchEvery is how often a sync reads how far the engine's run is.
const runWatchEvery = 5 * time.Second

// cleanUp deletes the old runs, keeping each ranking's keep newest complete ones (none is deleted when keep is 0), and writes
// how many to w. Without apply it only counts them.
func cleanUp(ctx context.Context, w io.Writer, pool *pgxpool.Pool, keep int, apply bool) error {
	if keep == 0 {
		fmt.Fprintln(w, "no old run is deleted: -keep is 0")
		return nil
	}
	if !apply {
		old, err := store.OldRuns(ctx, pool, keep)
		if err != nil {
			return err
		}
		fmt.Fprintf(w, "%d old runs would be deleted, keeping each ranking's newest %d complete (nothing is deleted without -apply)\n", len(old), keep)
		return nil
	}
	deleted, left, err := store.DeleteOldRuns(ctx, pool, keep)
	fmt.Fprintf(w, "%d old runs deleted, keeping each ranking's newest %d complete; %d could not go now and stay\n", len(deleted), keep, len(left))
	return err
}
