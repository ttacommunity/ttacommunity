// Command load is the ratings database's data job: it applies migrations, loads CGE's extract, and exports, backs
// up and restores the inputs, with the timed jobs beside them, one subcommand each.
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
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"ttacommunity/backend/internal/backup"
	"ttacommunity/backend/internal/configbackup"
	"ttacommunity/backend/internal/store"
)

// A command is one of load's subcommands: its name, its arguments as usage shows them, what it does, and how it
// runs. run parses its own flags from fs and returns errUsage for a wrong command line.
type command struct {
	name, args, about string
	run               func(fs *flag.FlagSet, args []string) error
}

// errUsage is a command line its command cannot run: load prints the command's usage and exits 64. errBadFlag is
// a flag the command does not know or cannot read: the flag package has printed it, and load exits 2.
var (
	errUsage   = errors.New("usage")
	errBadFlag = errors.New("bad flag")
)

var commands = []command{
	{"migrate", "", "only apply the ratings migrations, and load nothing", func(fs *flag.FlagSet, args []string) error {
		if err := parse(fs, args, 0); err != nil {
			return err
		}
		return withRatings(func(context.Context, *pgxpool.Pool) error {
			fmt.Println("ratings migrations applied")
			return nil
		})
	}},
	{"export", "<directory>", "write every input table to the directory (new or empty), one CSV each, with a manifest", func(fs *flag.FlagSet, args []string) error {
		if err := parse(fs, args, 1); err != nil {
			return err
		}
		return exportTo(fs.Arg(0), store.Export)
	}},
	{"backup", "<directory>", "write every input table but sign-in secrets to the directory (new or empty), one CSV each, with a manifest: it holds personal data", func(fs *flag.FlagSet, args []string) error {
		if err := parse(fs, args, 1); err != nil {
			return err
		}
		return exportTo(fs.Arg(0), store.Backup)
	}},
	{"backup-to", "<directory>", "write a backup, zipped and encrypted with age to BACKUP_AGE_RECIPIENT, to the directory as <time>.zip.age, for the backup job to upload", func(fs *flag.FlagSet, args []string) error {
		if err := parse(fs, args, 1); err != nil {
			return err
		}
		return backupToDir(fs.Arg(0), time.Now())
	}},
	{"backup-config-to", "<directory>", "write the namespace's Secrets and the Cloudflare settings of BACKUP_CONFIG_ZONE (read with CLOUDFLARE_API_TOKEN), each as JSON encrypted with age to BACKUP_AGE_RECIPIENT, to secrets/<time>.json.age and cloudflare/<time>.json.age under the directory, for the backup-config job to upload; touches no database", func(fs *flag.FlagSet, args []string) error {
		if err := parse(fs, args, 1); err != nil {
			return err
		}
		return backupConfigToDir(fs.Arg(0), time.Now())
	}},
	{"restore", "<directory>", "load an export or a backup from the directory into a new database, after applying the migrations", func(fs *flag.FlagSet, args []string) error {
		if err := parse(fs, args, 1); err != nil {
			return err
		}
		return restoreFrom(fs.Arg(0))
	}},
	{"add-admin", "-name <name> -role admin|organiser <Discord id>", "add or update the admin with the Discord id", func(fs *flag.FlagSet, args []string) error {
		name := fs.String("name", "", "the admin's name as admin shows it")
		role := fs.String("role", "", "admin or organiser")
		if err := parse(fs, args, 1); err != nil {
			return err
		}
		if *name == "" || *role == "" {
			return errUsage
		}
		return addAdmin(store.Admin{DiscordID: fs.Arg(0), Name: *name, Role: *role})
	}},
	{"cge-extract", "[-pairs <file>] [-apply] [-json] <directory>", "load a delivery of CGE's extract from the directory and sum up what it changes; it writes only with -apply, and without it refuses a database whose schema is behind the code", func(fs *flag.FlagSet, args []string) error {
		pairs := fs.String("pairs", "", "a CSV (share_code, game_id, reason) of CGE games matched to ours by hand")
		apply := fs.Bool("apply", false, "write the load (without it, the load is rolled back)")
		asJSON := fs.Bool("json", false, "write the summary as JSON")
		if err := parse(fs, args, 1); err != nil {
			return err
		}
		return loadCGEExtract(os.Stdout, fs.Arg(0), *pairs, *apply, *asJSON)
	}},
	{"cge-api", "[-since <day or time>] [-names] [-apply]", "load the tournaments shared with our application from CGE's API, those changed since the day or time (all without it), and sum up what it read and what the load changes: games matched to ours, added and held back, and the requests it took. It writes only with -apply, and without it refuses a database whose schema is behind the code; needs CGE_CLIENT_ID and CGE_CLIENT_SECRET", func(fs *flag.FlagSet, args []string) error {
		since := fs.String("since", "", "a day (2026-11-03) or a time with its zone (2026-11-03T18:00:00Z)")
		names := fs.Bool("names", false, "list the tournaments and players' logins the database lacks and the games held back, not only count them")
		apply := fs.Bool("apply", false, "write the load (without it, the load is rolled back)")
		if err := parse(fs, args, 0); err != nil {
			return err
		}
		from, err := parseSince(*since)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return errUsage
		}
		return runCGEAPI(os.Stdout, from, *names, *apply, time.Now)
	}},
	{"cge-deleted", "[-since <day or time>] [-apply]", "ask CGE's API which players deleted their CGE account since the day or time (the last 90 days without it) and anonymise what we keep about each: their CGE sign-in, member, names and earlier names, keeping their games and results. It writes only with -apply, and names no one; needs CGE_CLIENT_ID and CGE_CLIENT_SECRET", func(fs *flag.FlagSet, args []string) error {
		since := fs.String("since", "", "a day (2026-11-03) or a time with its zone (2026-11-03T18:00:00Z)")
		apply := fs.Bool("apply", false, "write the changes (without it, they are rolled back)")
		if err := parse(fs, args, 0); err != nil {
			return err
		}
		from, err := parseSince(*since)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return errUsage
		}
		return runCGEDeleted(os.Stdout, from, *apply, time.Now)
	}},
	{"challenges", "<JSON file>", "replace the challenges with the JSON list (web/site/src/data/challenges.json)", func(fs *flag.FlagSet, args []string) error {
		if err := parse(fs, args, 1); err != nil {
			return err
		}
		return loadChallenges(fs.Arg(0))
	}},
	{"challenge-entries", "<JSON file>", "replace every entry imported from the old challenges site with its JSON list of entries", func(fs *flag.FlagSet, args []string) error {
		if err := parse(fs, args, 1); err != nil {
			return err
		}
		return importChallengeEntries(fs.Arg(0))
	}},
	{"challenge-weeks", "<JSON file>", "replace every week of the weekly challenge with the old site's weekly.json", func(fs *flag.FlagSet, args []string) error {
		if err := parse(fs, args, 1); err != nil {
			return err
		}
		return loadChallengeWeeks(fs.Arg(0))
	}},
	{"movies", "[-channel UC…]", "the Movies job: read every channel's videos again (only -channel's when given), renew its subscription to YouTube's pushes, then drop the videos YouTube no longer shows and read the details still missing; needs RATINGS_ADMIN_DATABASE_URL, YOUTUBE_API_KEY, MOVIES_HUB_SECRET and API_ORIGIN, and applies no migration", func(fs *flag.FlagSet, args []string) error {
		only := fs.String("channel", "", "one linked channel's id, to do that channel alone")
		if err := parse(fs, args, 0); err != nil {
			return err
		}
		return runMovies(time.Now(), *only)
	}},
	{"feeds", "", "the feeds job: read each RSS and Atom feed not paused and queue its new posts for the api to post to Discord; a feed's first read after it is added or resumed posts nothing. Needs RATINGS_ADMIN_DATABASE_URL, and applies no migration", func(fs *flag.FlagSet, args []string) error {
		if err := parse(fs, args, 0); err != nil {
			return err
		}
		return runFeeds(time.Now())
	}},
	{"input-tables", "", "print the tables that hold inputs, one per line, and touch no database", func(fs *flag.FlagSet, args []string) error {
		if err := parse(fs, args, 0); err != nil {
			return err
		}
		writeInputTables(os.Stdout)
		return nil
	}},
}

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

// run runs the command args name and returns load's exit status: 64 for a missing or unknown command or a wrong
// command line, 2 for a bad flag, 1 for a failed command. It writes usage and errors to stderr.
func run(args []string, stderr io.Writer) int {
	i := slices.IndexFunc(commands, func(c command) bool { return len(args) > 0 && c.name == args[0] })
	if i < 0 {
		usage(stderr)
		return 64
	}
	c := commands[i]
	fs := flag.NewFlagSet("load "+c.name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintf(stderr, "usage: load %s %s\n%s\n", c.name, c.args, c.about)
		fs.PrintDefaults()
	}
	switch err := c.run(fs, args[1:]); {
	case err == nil:
		return 0
	case errors.Is(err, flag.ErrHelp):
		return 0
	case errors.Is(err, errUsage):
		fs.Usage()
		return 64
	case errors.Is(err, errBadFlag):
		return 2
	default:
		fmt.Fprintln(stderr, "load:", err)
		return 1
	}
}

// usage writes every command's command line to w.
func usage(w io.Writer) {
	for i, c := range commands {
		prefix := "       "
		if i == 0 {
			prefix = "usage: "
		}
		fmt.Fprintln(w, strings.TrimRight(prefix+"load "+c.name+" "+c.args, " "))
	}
	fmt.Fprintln(w, "The database is RATINGS_DATABASE_URL. load <command> -h says what a command does.")
}

// parseFlags parses args into fs: a bad flag is errBadFlag, and -h is flag.ErrHelp.
func parseFlags(fs *flag.FlagSet, args []string) error {
	err := fs.Parse(args)
	if err != nil && !errors.Is(err, flag.ErrHelp) {
		return errBadFlag
	}
	return err
}

// parse is parseFlags, refusing with errUsage any count of arguments but n.
func parse(fs *flag.FlagSet, args []string, n int) error {
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if fs.NArg() != n {
		return errUsage
	}
	return nil
}

// exportTo writes the ratings database's inputs to dir with write (store.Export or store.Backup) and reports each table's rows.
func exportTo(dir string, write func(context.Context, *pgxpool.Pool, string) (store.Manifest, error)) error {
	return withPool(func(ctx context.Context, pool *pgxpool.Pool) error {
		m, err := write(ctx, pool, dir)
		if err != nil {
			return err
		}
		fmt.Printf("wrote schema version %d to %s:\n", m.SchemaVersion, dir)
		for _, t := range m.Tables {
			fmt.Printf("  %s: %d\n", t.Table, t.Rows)
		}
		return nil
	})
}

// backupToDir writes a backup taken at now, encrypted to BACKUP_AGE_RECIPIENT, to dir (backup.Write), and reports
// its file, size and each table's rows.
func backupToDir(dir string, now time.Time) error {
	r, err := backup.RecipientFrom(os.Getenv)
	if err != nil {
		return err
	}
	return withPool(func(ctx context.Context, pool *pgxpool.Pool) error {
		var m store.Manifest
		path, size, err := backup.Write(dir, backup.Name(now), r, func(w io.Writer) error {
			var err error
			m, err = store.BackupZip(ctx, pool, w)
			return err
		})
		if err != nil {
			return err
		}
		fmt.Printf("backed up schema version %d to %s (%d bytes, encrypted):\n", m.SchemaVersion, path, size)
		for _, t := range m.Tables {
			fmt.Printf("  %s: %d\n", t.Table, t.Rows)
		}
		return nil
	})
}

// serviceAccountDir is where Kubernetes mounts a pod's token and the cluster's CA.
const serviceAccountDir = "/var/run/secrets/kubernetes.io/serviceaccount"

// backupConfigToDir writes the namespace's Secrets and the Cloudflare settings, each encrypted to
// BACKUP_AGE_RECIPIENT, to dir/secrets and dir/cloudflare as <time>.json.age, and reports each file and size.
// It refuses to start outside a cluster or without CLOUDFLARE_API_TOKEN and BACKUP_CONFIG_ZONE.
func backupConfigToDir(dir string, now time.Time) error {
	r, err := backup.RecipientFrom(os.Getenv)
	if err != nil {
		return err
	}
	cluster, err := configbackup.ClusterFrom(os.Getenv, serviceAccountDir)
	if err != nil {
		return err
	}
	account := configbackup.Account{API: "https://api.cloudflare.com/client/v4", Token: os.Getenv("CLOUDFLARE_API_TOKEN"), Zone: os.Getenv("BACKUP_CONFIG_ZONE"), Client: &http.Client{Timeout: 60 * time.Second}}
	if account.Token == "" || account.Zone == "" {
		return errors.New("CLOUDFLARE_API_TOKEN and BACKUP_CONFIG_ZONE must both be set")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	for _, part := range []struct {
		name string
		read func(context.Context) ([]byte, error)
	}{
		{"secrets", func(ctx context.Context) ([]byte, error) { return configbackup.Secrets(ctx, cluster) }},
		{"cloudflare", func(ctx context.Context) ([]byte, error) { return configbackup.Cloudflare(ctx, account) }},
	} {
		doc, err := part.read(ctx)
		if err != nil {
			return fmt.Errorf("backing up %s: %w", part.name, err)
		}
		sub := filepath.Join(dir, part.name)
		if err := os.MkdirAll(sub, 0o755); err != nil {
			return fmt.Errorf("backing up %s: %w", part.name, err)
		}
		path, size, err := backup.Write(sub, backup.Stamp(now)+".json.age", r, func(w io.Writer) error {
			_, err := w.Write(doc)
			return err
		})
		if err != nil {
			return fmt.Errorf("backing up %s: %w", part.name, err)
		}
		fmt.Printf("backed up %s to %s (%d bytes, encrypted)\n", part.name, path, size)
	}
	return nil
}

// restoreFrom applies the migrations, then loads the export in dir into the
// database, which must hold no inputs and no runs. Run the engine after it.
func restoreFrom(dir string) error {
	return withRatings(func(ctx context.Context, pool *pgxpool.Pool) error {
		if err := store.Restore(ctx, pool, dir); err != nil {
			return err
		}
		fmt.Println("restored from", dir, "- run the engine to compute ratings")
		return nil
	})
}

// addAdmin adds or updates the admin a, after applying any pending migration.
func addAdmin(a store.Admin) error {
	return withRatings(func(ctx context.Context, pool *pgxpool.Pool) error {
		if err := store.AddAdmin(ctx, pool, a); err != nil {
			return err
		}
		fmt.Printf("%s is now %s\n", a.Name, a.Role)
		return nil
	})
}

// withPool opens RATINGS_DATABASE_URL and calls f with it, stopping on an interrupt.
func withPool(f func(context.Context, *pgxpool.Pool) error) error {
	dbURL := os.Getenv("RATINGS_DATABASE_URL")
	if dbURL == "" {
		return fmt.Errorf("RATINGS_DATABASE_URL is not set")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		return fmt.Errorf("opening the ratings database: %w", err)
	}
	defer pool.Close()
	if err := store.WaitForDatabase(ctx, pool); err != nil {
		return err
	}
	return f(ctx, pool)
}

// withRatings opens the ratings database, applies any pending migration, and
// runs fn with it.
func withRatings(fn func(context.Context, *pgxpool.Pool) error) error {
	return withPool(func(ctx context.Context, pool *pgxpool.Pool) error {
		if err := store.MigrateRatings(ctx, pool); err != nil {
			return err
		}
		return fn(ctx, pool)
	})
}

// withCurrentRatings opens the ratings database and runs fn with it, refusing (behindForDryRun) when a migration is
// pending: it applies none.
func withCurrentRatings(fn func(context.Context, *pgxpool.Pool) error) error {
	return withPool(func(ctx context.Context, pool *pgxpool.Pool) error {
		pending, err := store.PendingRatingsMigrations(ctx, pool)
		if err != nil {
			return err
		}
		if err := behindForDryRun(pending); err != nil {
			return err
		}
		return fn(ctx, pool)
	})
}

// writeInputTables writes the tables that hold inputs, one per line: store.ExportTables, store.NotExported, then
// store.SchemaTables. Every other table but goose's holds a run's results.
func writeInputTables(w io.Writer) {
	for _, t := range slices.Concat(store.ExportTables, store.NotExported, store.SchemaTables) {
		fmt.Fprintln(w, t)
	}
}
