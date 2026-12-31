// Command sync keeps the ratings database up to date with CGE: it fetches the tournaments shared with our
// application from CGE's API and loads them, anonymises the players who deleted their CGE account, and reads
// the players of CGE's stages.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"ttacommunity/backend/internal/cge"
	"ttacommunity/backend/internal/enginejob"
	"ttacommunity/backend/internal/store"
)

// options are a sync's flags.
type options struct {
	since        time.Time
	all          bool
	names, apply bool
	rankings     []string
	keep         int
	// signUps reads the sign-ups alone; errs takes an error the sync goes on after.
	signUps bool
	ask     signUpsAsk
	errs    io.Writer
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run reads the flags in args and syncs, writing the summary to stdout and errors to stderr. It returns the exit
// status: 2 for a bad command line, 1 for a failed sync.
func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("sync", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprint(stderr, "usage: sync [-all] [-since <day or time>] [-names] [-apply]\n       sync -sign-ups [-tournament <id> [-stage <number>]] [-apply]\n"+
			"Fetch the tournaments shared with our application from CGE's API, those changed since the last sync, and load them;\n"+
			"then anonymise the players who deleted their CGE account. When the load changed a game or a stage's settings, or gave a group CGE's id,\n"+
			"rate each ranking with the engine and publish the run. Then delete the old runs, and last list CGE's stages and read the players of those taking players.\n"+
			"With -sign-ups it reads those players alone; with -tournament, of that one of CGE's tournaments, and with -stage of\n"+
			"that one stage, finished or not. It writes only with -apply.\n"+
			"Needs RATINGS_DATABASE_URL, CGE_CLIENT_ID and CGE_CLIENT_SECRET; and to rate, ENGINE_CRONJOB (in the cluster)\n"+
			"or ENGINE_DIR (the engine's folder, to run it here with uv).\n")
		fs.PrintDefaults()
	}
	o := options{errs: stderr}
	fs.BoolVar(&o.signUps, "sign-ups", false, "read only the players of CGE's stages: no game is loaded and nothing is rated")
	fs.IntVar(&o.ask.tournament, "tournament", 0, "with -sign-ups: read only this tournament, by CGE's id, changed or not")
	fs.IntVar(&o.ask.stage, "stage", 0, "with -sign-ups and -tournament: read the players of this stage, by its number, whatever its state")
	since := fs.String("since", "", "read what changed since a day (2026-11-03) or a time with its zone (2026-11-03T18:00:00Z), not since the last sync")
	fs.BoolVar(&o.all, "all", false, "list every tournament again, not only those changed: the daily sync, for what CGE does not report as a change")
	fs.BoolVar(&o.names, "names", false, "list the tournaments and players' logins the database lacks and the games held back, not only count them")
	fs.BoolVar(&o.apply, "apply", false, "write the sync (without it, every change is rolled back)")
	fs.IntVar(&o.keep, "keep", 2, "after the sync, delete every run but each ranking's newest so many complete ones, the protected, the current and the running ones; 0 deletes none")
	rankings := fs.String("rankings", strings.Join(enginejob.Rankings, ","), "the rankings to rate after a load that changed something, separated by commas; \"\" rates none")
	err := fs.Parse(args)
	if err == nil && fs.NArg() > 0 {
		err = fmt.Errorf("unexpected argument %q", fs.Arg(0))
		fmt.Fprintln(stderr, err)
	}
	if err == nil {
		if o.since, err = parseSince(*since); err != nil {
			fmt.Fprintln(stderr, err)
		}
	}
	if err == nil {
		if o.rankings, err = parseRankings(*rankings); err != nil {
			fmt.Fprintln(stderr, err)
		}
	}
	if err == nil && (o.ask.tournament < 0 || o.ask.stage < 0 || o.ask.tournament != 0 && !o.signUps || o.ask.stage != 0 && o.ask.tournament == 0) {
		err = errors.New("-tournament goes with -sign-ups, and -stage with -tournament; both are numbers from 1")
		fmt.Fprintln(stderr, err)
	}
	if err == nil && o.keep < 0 {
		err = errors.New("-keep is below 0")
		fmt.Fprintln(stderr, err)
	}
	switch {
	case errors.Is(err, flag.ErrHelp):
		return 0
	case err != nil:
		return 2
	}
	if err := syncFromEnv(stdout, o, time.Now); err != nil {
		fmt.Fprintln(stderr, "sync:", err)
		return 1
	}
	return 0
}

// syncFromEnv syncs the database of RATINGS_DATABASE_URL as CGE's application of CGE_CLIENT_ID and
// CGE_CLIENT_SECRET. It ends early on SIGINT or SIGTERM.
func syncFromEnv(w io.Writer, o options, now func() time.Time) error {
	dbURL, id, secret := os.Getenv("RATINGS_DATABASE_URL"), os.Getenv("CGE_CLIENT_ID"), os.Getenv("CGE_CLIENT_SECRET")
	if dbURL == "" || id == "" || secret == "" {
		return errors.New("RATINGS_DATABASE_URL, CGE_CLIENT_ID and CGE_CLIENT_SECRET are not all set")
	}
	eng, err := engineFromEnv(w)
	if err != nil {
		return err
	}
	if eng == nil && o.apply && len(o.rankings) > 0 && !o.signUps {
		return errors.New("neither ENGINE_CRONJOB nor ENGINE_DIR is set, so no ranking can be rated: set one, or pass -rankings \"\"")
	}
	app, err := cge.NewApp(cge.Config{ClientID: id, ClientSecret: secret}, &http.Client{Timeout: 2 * time.Minute}, wait)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		return errors.New("opening the ratings database: its address is not one Postgres reads")
	}
	defer pool.Close()
	if err := store.WaitForDatabase(ctx, pool); err != nil {
		return err
	}
	return syncCGE(ctx, w, app, eng, pool, o, now)
}

// cgeAPI is what a sync reads of CGE's API: cge.App's.
type cgeAPI interface {
	cgeSource
	deletedSource
	signUpsSource
}

// syncCGE syncs pool's database with src and writes the summary to w. It refuses a database whose schema is
// behind the code, and a second sync while one is going. With o.apply it records the sync, complete or failed;
// one of the sign-ups alone (o.signUps) is not recorded, so the next sync still reads what changed since the last.
func syncCGE(ctx context.Context, w io.Writer, src cgeAPI, eng engine, pool *pgxpool.Pool, o options, now func() time.Time) error {
	pending, err := store.PendingRatingsMigrations(ctx, pool)
	if err != nil {
		return err
	}
	if len(pending) > 0 {
		return fmt.Errorf("the database's schema is behind this code (%d migrations not applied): apply them first", len(pending))
	}
	if o.signUps {
		if o.apply {
			release, err := store.LockCGESync(ctx, pool)
			if err != nil {
				return err
			}
			defer release()
		}
		if err := signUps(ctx, w, src, pool, o.ask, o.apply, now); err != nil {
			return fmt.Errorf("reading sign-ups: %w", err)
		}
		return nil
	}
	last, owed, err := store.LastCGESync(ctx, pool)
	if err != nil {
		return err
	}
	since, asked := sinces(last, o.since, o.all)
	if !o.apply {
		return steps(ctx, &progress{out: w}, src, eng, pool, since, asked, owed, o, now)
	}
	release, err := store.LockCGESync(ctx, pool)
	if err != nil {
		return err
	}
	defer release()
	id, err := store.StartCGESync(ctx, pool, now())
	if err != nil {
		return err
	}
	p := &progress{out: w, pool: pool, id: id}
	err = steps(ctx, p, src, eng, pool, since, asked, owed, o, now)
	if err != nil {
		// The error itself may name hosts or logins, so it stays in the job's own output.
		fmt.Fprintln(p, "the sync failed at this step: the job's log has the error")
	}
	// The sync's end is recorded even when the sync was stopped.
	end, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	return errors.Join(err, store.FinishCGESync(end, pool, id, now(), err == nil))
}

// steps runs a sync's steps in order, stopping at the first that fails (but the sign-ups, read last, whose
// failure it only reports), writing its summary to w and recording each step there as it starts. owed means the last sync did not complete, so what it loaded is rated now
// whatever this one loads.
func steps(ctx context.Context, w *progress, src cgeAPI, eng engine, pool *pgxpool.Pool, since, asked time.Time, owed bool, o options, now func() time.Time) error {
	loaded, gone, err := loadTournaments(ctx, w, src, pool, since, asked, o.names, o.apply, now)
	if err != nil {
		return fmt.Errorf("fetching tournaments: %w", err)
	}
	w.start(ctx, stepAnonymise)
	if err := anonymiseDeleted(ctx, w, src, pool, gone, o.apply, now); err != nil {
		return fmt.Errorf("anonymising deleted players: %w", err)
	}
	switch why := notRated(o.rankings, owed, loaded); {
	case why != "":
		fmt.Fprintln(w, "no ranking is rated:", why)
	case !o.apply:
		fmt.Fprintf(w, "the engine would rate %s and the runs be published (nothing is rated without -apply)\n", strings.Join(o.rankings, ", "))
	default:
		w.start(ctx, stepRate)
		if err := rate(ctx, w, eng, pool, o.rankings); err != nil {
			return err
		}
	}
	w.start(ctx, stepCleanUp)
	if err := cleanUp(ctx, w, pool, o.keep, o.apply); err != nil {
		return fmt.Errorf("deleting old runs: %w", err)
	}
	w.start(ctx, stepSignUps)
	if err := signUps(ctx, w, src, pool, signUpsAsk{}, o.apply, now); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("reading sign-ups: %w", err)
		}
		// The games are loaded and rated by now: the sync completes, and the next one reads the sign-ups again.
		fmt.Fprintln(w, "the sign-ups were not read: the job's log has the error")
		if o.errs != nil {
			fmt.Fprintln(o.errs, "sync: reading sign-ups:", err)
		}
	}
	return nil
}

// sinces returns the two times a sync asks CGE from: the tournaments changed since the first (every one for the
// zero time): when the last sync started, or the time asked for; all lists every tournament. The second is the
// time asked for, which stands in for when each tournament was last loaded; the zero time when none was.
func sinces(last, asked time.Time, all bool) (since, from time.Time) {
	if !asked.IsZero() {
		last = asked
	}
	if all {
		return time.Time{}, asked
	}
	return last, asked
}
