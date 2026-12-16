package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"ttacommunity/backend/internal/cge"
	"ttacommunity/backend/internal/store"
)

// cgeSource is what a sync reads of CGE's API: cge.App's.
type cgeSource interface {
	Tournaments(ctx context.Context, since time.Time) ([]cge.TournamentRef, error)
	Tournament(ctx context.Context, id int) (cge.Tournament, error)
	Stages(ctx context.Context, id int) ([]cge.StageRef, error)
	Stage(ctx context.Context, id, number int) (cge.Stage, error)
	StageGames(ctx context.Context, id, number int) ([]cge.GameGroup, error)
	Requests() int
}

// cgeFetched is what one sync read of CGE's API: the tournaments changed since Since, each with the stages that
// could have changed, how many stages it left out, and what it cost.
type cgeFetched struct {
	Since         time.Time
	Tournaments   []cgeTournament
	StagesLeftOut int
	Requests      int
	Took          time.Duration
}

// cgeTournament is a tournament's detail with the stages read of it.
type cgeTournament struct {
	cge.Tournament
	Stages []cgeStage
}

// cgeStage is a stage's groups and standings with its games.
type cgeStage struct {
	cge.Stage
	Games []cge.GameGroup
}

// fetchTournaments reads the tournaments changed since a time (every one for the zero time) from src: each one's detail
// and list of stages, then the standings and games of every stage but those that finished before since, which
// cannot have changed. It stops at the first failure.
func fetchTournaments(ctx context.Context, src cgeSource, since time.Time) (cgeFetched, error) {
	got := cgeFetched{Since: since}
	list, err := src.Tournaments(ctx, since)
	if err != nil {
		return cgeFetched{}, err
	}
	for _, ref := range list {
		detail, err := src.Tournament(ctx, ref.ID)
		if err != nil {
			return cgeFetched{}, err
		}
		stages, err := src.Stages(ctx, ref.ID)
		if err != nil {
			return cgeFetched{}, err
		}
		t := cgeTournament{Tournament: detail}
		for _, s := range stages {
			if s.FinishedAt != nil && s.FinishedAt.Before(since) {
				got.StagesLeftOut++
				continue
			}
			stage, err := src.Stage(ctx, ref.ID, s.Number)
			if err != nil {
				return cgeFetched{}, err
			}
			games, err := src.StageGames(ctx, ref.ID, s.Number)
			if err != nil {
				return cgeFetched{}, err
			}
			t.Stages = append(t.Stages, cgeStage{Stage: stage, Games: games})
		}
		got.Tournaments = append(got.Tournaments, t)
	}
	got.Requests = src.Requests()
	return got, nil
}

// cgeTally counts what a sync read: its tournaments' ids, stages and games (by state, and those finished), the
// share codes of its games, its players by CGE's id and how many of them are deleted accounts, the logins of the
// rest (sorted) and the seats without any account.
type cgeTally struct {
	Tournaments        []int
	Stages, Games      int
	Finished           int
	States             map[string]int
	Codes, Logins      []string
	Players, Deleted   int
	SeatsWithoutPlayer int
}

// tallyCGE counts what f holds. A player is counted once, by CGE's id; organisers and moderators are not players.
func tallyCGE(f cgeFetched) cgeTally {
	tally := cgeTally{States: map[string]int{}}
	logins := map[string]string{}
	meet := func(p cge.Player) {
		logins[p.ID] = p.Login
	}
	for _, t := range f.Tournaments {
		tally.Tournaments = append(tally.Tournaments, t.ID)
		tally.Stages += len(t.Stages)
		for _, s := range t.Stages {
			for _, g := range s.Groups {
				for _, row := range g.Standings {
					meet(row.Player)
				}
				for _, p := range g.Players {
					meet(p)
				}
			}
			for _, group := range s.Games {
				for _, g := range group.Games {
					tally.Games++
					tally.States[g.State]++
					if g.State == "finished" {
						tally.Finished++
					}
					if g.ShareCode != "" {
						tally.Codes = append(tally.Codes, g.ShareCode)
					}
					for _, seat := range g.Players {
						if seat.Player == nil {
							tally.SeatsWithoutPlayer++
							continue
						}
						meet(*seat.Player)
					}
				}
			}
		}
	}
	slices.Sort(tally.Tournaments)
	slices.Sort(tally.Codes)
	tally.Players = len(logins)
	for _, login := range logins {
		if login == "" {
			tally.Deleted++
			continue
		}
		tally.Logins = append(tally.Logins, login)
	}
	slices.Sort(tally.Logins)
	return tally
}

// writeCGESummary writes what a sync read and what of it the database does not hold. Players' logins and
// tournaments' ids are listed only with names: without it the summary holds counts alone.
func writeCGESummary(w io.Writer, f cgeFetched, tally cgeTally, gaps store.CGEAPIGaps, names bool) {
	since := "every tournament shared with us"
	if !f.Since.IsZero() {
		since = "tournaments changed since " + f.Since.UTC().Format(time.RFC3339)
	}
	fmt.Fprintf(w, "CGE's API, %s\n", since)
	fmt.Fprintf(w, "  cost         %d requests in %s\n", f.Requests, f.Took.Round(time.Second))
	fmt.Fprintf(w, "  tournaments  %d: %d new to us, %d run on this site (a load leaves those out)\n",
		len(tally.Tournaments), len(gaps.NewTournaments), len(gaps.RunHere))
	fmt.Fprintf(w, "  stages       %d read, %d finished earlier and left out\n", tally.Stages, f.StagesLeftOut)
	var states []string
	for _, state := range slices.Sorted(maps.Keys(tally.States)) {
		states = append(states, fmt.Sprintf("%s %d", state, tally.States[state]))
	}
	fmt.Fprintf(w, "  games        %d: %s\n", tally.Games, cmp.Or(strings.Join(states, ", "), "none"))
	fmt.Fprintf(w, "  share codes  %d games carry one (%d games finished): %d are of no game of ours\n",
		len(tally.Codes), tally.Finished, len(gaps.NewCodes))
	fmt.Fprintf(w, "  players      %d by CGE's id, %d of them deleted accounts; %d seats have no account\n",
		tally.Players, tally.Deleted, tally.SeatsWithoutPlayer)
	fmt.Fprintf(w, "  logins       %d: %d match no account of ours, %d match several\n",
		len(tally.Logins), len(gaps.NoAccount), len(gaps.SeveralAccounts))
	if !names {
		return
	}
	fmt.Fprintf(w, "\ntournaments new to us: %v\n", gaps.NewTournaments)
	fmt.Fprintf(w, "tournaments run on this site: %v\n", gaps.RunHere)
	fmt.Fprintf(w, "logins of no account: %s\n", strings.Join(gaps.NoAccount, ", "))
	fmt.Fprintf(w, "logins of several accounts: %s\n", strings.Join(gaps.SeveralAccounts, ", "))
}

// loadInput is what f read, as the store loads it: each tournament's stages with their games by group.
func loadInput(f cgeFetched) []store.CGEAPITournament {
	var in []store.CGEAPITournament
	for _, t := range f.Tournaments {
		loaded := store.CGEAPITournament{Tournament: t.Tournament}
		for _, s := range t.Stages {
			loaded.Stages = append(loaded.Stages, store.CGEAPIStage{StageRef: s.StageRef, Settings: s.Settings, Groups: s.Games})
		}
		in = append(in, loaded)
	}
	return in
}

// writeCGELoad writes what a load of the answer wrote, or with a dry run would write. The games held back are
// listed, by tournament, stage, group and name, only with names.
func writeCGELoad(w io.Writer, plan store.CGEAPIPlan, got store.CGEAPIApplied, apply, names bool) {
	if apply {
		fmt.Fprintf(w, "\nloaded as import batch %d\n", got.BatchID)
	} else {
		fmt.Fprint(w, "\na load would write (nothing is written without -apply)\n")
	}
	fmt.Fprintf(w, "  matched      %d games of ours: %d took CGE's state or result\n", got.Matched, got.Updated)
	fmt.Fprintf(w, "  added        %d games, in %d new groups, %d new hidden series; %d tournaments new to the catalogue\n",
		got.Added, got.GroupsAdded, got.SeriesAdded, got.TournamentsAdded)
	held := 0
	var reasons []string
	for _, reason := range slices.Sorted(maps.Keys(got.Held)) {
		held += got.Held[reason]
		reasons = append(reasons, fmt.Sprintf("%d %s", got.Held[reason], reason))
	}
	fmt.Fprintf(w, "  held back    %d games: %s\n", held, cmp.Or(strings.Join(reasons, "; "), "none"))
	fmt.Fprintf(w, "  unplaced     %d games of a league season we cannot tell from its other stages\n", got.Unplaced)
	fmt.Fprintf(w, "  CGE's ids    %d learned for our players\n", got.IDsLearned)
	fmt.Fprintf(w, "  players      %d added for logins no player had\n", got.PlayersAdded)
	fmt.Fprintf(w, "  settings     %d stages took CGE's settings\n", got.SettingsWritten)
	if !names {
		return
	}
	fmt.Fprint(w, "\ngames held back:\n")
	for _, g := range plan.Games {
		if g.Held != "" {
			fmt.Fprintf(w, "  tournament %d, stage %d, %s, %s: %s\n", g.Tournament, g.Stage, g.Group, g.Game.Name, g.Held)
		}
	}
}

// parseSince reads -since: a day (2026-11-03, from 00:00 UTC) or a time with its zone (RFC 3339); nothing is the
// zero time.
func parseSince(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	if day, err := time.Parse(time.DateOnly, s); err == nil {
		return day, nil
	}
	at, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("-since %q is neither a day (2026-11-03) nor a time with its zone (2026-11-03T18:00:00Z)", s)
	}
	return at.UTC(), nil
}

// wait pauses for d, or until ctx ends.
func wait(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// runCGEAPI fetches the tournaments changed since a time from CGE's API, as the application of CGE_CLIENT_ID and
// CGE_CLIENT_SECRET, loads them and writes the summary to w. Without apply the load is rolled back, and a database
// whose schema is behind the code is refused; with it, the pending migrations are applied first.
func runCGEAPI(w io.Writer, since time.Time, names, apply bool, now func() time.Time) error {
	id, secret := os.Getenv("CGE_CLIENT_ID"), os.Getenv("CGE_CLIENT_SECRET")
	if id == "" || secret == "" {
		return errors.New("CGE_CLIENT_ID and CGE_CLIENT_SECRET are not both set")
	}
	app, err := cge.NewApp(cge.Config{ClientID: id, ClientSecret: secret}, &http.Client{Timeout: 2 * time.Minute}, wait)
	if err != nil {
		return err
	}
	with := withCurrentRatings
	if apply {
		with = withRatings
	}
	return with(func(ctx context.Context, pool *pgxpool.Pool) error {
		return loadTournaments(ctx, w, app, pool, since, names, apply, now)
	})
}

// loadTournaments fetches the tournaments changed since a time from src, compares them with pool's database,
// loads them (rolled back without apply) and writes the summary to w.
func loadTournaments(ctx context.Context, w io.Writer, src cgeSource, pool *pgxpool.Pool, since time.Time, names, apply bool, now func() time.Time) error {
	start := now()
	fetched, err := fetchTournaments(ctx, src, since)
	if err != nil {
		return fmt.Errorf("after %d requests: %w", src.Requests(), err)
	}
	fetched.Took = now().Sub(start)
	tally := tallyCGE(fetched)
	gaps, err := store.CGEAPIKnown(ctx, pool, tally.Tournaments, tally.Logins, tally.Codes)
	if err != nil {
		return err
	}
	writeCGESummary(w, fetched, tally, gaps, names)
	in := loadInput(fetched)
	plan, err := store.PlanCGEAPI(ctx, pool, in)
	if err != nil {
		return err
	}
	load := store.DryRunCGEAPI
	if apply {
		load = store.ApplyCGEAPI
	}
	got, err := load(ctx, pool, in, plan, now())
	if err != nil {
		return err
	}
	writeCGELoad(w, plan, got, apply, names)
	return nil
}
