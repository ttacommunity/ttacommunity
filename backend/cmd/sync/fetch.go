// A sync fetches the tournaments shared with our application from CGE's API and loads them.
package main

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"maps"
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
// had not finished before Played, how many stages it left out, and what it cost.
type cgeFetched struct {
	Since, Played time.Time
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

// fetchTournaments reads from src the tournaments changed since since (every one for the zero time), each with
// the stages not finished before played. It lists every tournament's stages first, so it knows how many it will
// read, and calls read (when not nil) with how many it has read of them as it goes.
func fetchTournaments(ctx context.Context, src cgeSource, since, played time.Time, read func(done, total int)) (cgeFetched, error) {
	got := cgeFetched{Since: since, Played: played}
	list, err := src.Tournaments(ctx, since)
	if err != nil {
		return cgeFetched{}, err
	}
	toRead := make([][]cge.StageRef, len(list))
	total := 0
	for i, ref := range list {
		detail, err := src.Tournament(ctx, ref.ID)
		if err != nil {
			return cgeFetched{}, err
		}
		stages, err := src.Stages(ctx, ref.ID)
		if err != nil {
			return cgeFetched{}, err
		}
		for _, s := range stages {
			if s.FinishedAt != nil && s.FinishedAt.Before(played) {
				got.StagesLeftOut++
				continue
			}
			toRead[i] = append(toRead[i], s)
		}
		total += len(toRead[i])
		got.Tournaments = append(got.Tournaments, cgeTournament{Tournament: detail})
	}
	done := 0
	for i, ref := range list {
		for _, s := range toRead[i] {
			stage, err := src.Stage(ctx, ref.ID, s.Number)
			if err != nil {
				return cgeFetched{}, err
			}
			games, err := src.StageGames(ctx, ref.ID, s.Number)
			if err != nil {
				return cgeFetched{}, err
			}
			got.Tournaments[i].Stages = append(got.Tournaments[i].Stages, cgeStage{Stage: stage, Games: games})
			done++
			if read != nil {
				read(done, total)
			}
		}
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
	// DeletedIDs are CGE's ids of the players with no login, sorted: deleted accounts.
	DeletedIDs []string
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
	for id, login := range logins {
		if login == "" {
			tally.Deleted++
			tally.DeletedIDs = append(tally.DeletedIDs, id)
			continue
		}
		tally.Logins = append(tally.Logins, login)
	}
	slices.Sort(tally.Logins)
	slices.Sort(tally.DeletedIDs)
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
	leftOut := "every stage of each"
	if !f.Played.IsZero() {
		leftOut = fmt.Sprintf("%d left out that finished before %s", f.StagesLeftOut, f.Played.UTC().Format(time.RFC3339))
	}
	fmt.Fprintf(w, "  stages       %d read, %s\n", tally.Stages, leftOut)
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

// loadInput is what f read, as the store loads it: each tournament's stages with their games and standings by
// group; a stage read with no groups hands on an empty list, not none.
func loadInput(f cgeFetched) []store.CGEAPITournament {
	var in []store.CGEAPITournament
	for _, t := range f.Tournaments {
		loaded := store.CGEAPITournament{Tournament: t.Tournament}
		for _, s := range t.Stages {
			loaded.Stages = append(loaded.Stages, store.CGEAPIStage{StageRef: s.StageRef, Settings: s.Settings, Groups: s.Games,
				Standings: append([]cge.Group{}, s.Groups...)})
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
	fmt.Fprintf(w, "  standings    %d rows of CGE's group standings; %d left out, their player unknown\n", got.StandingsWritten, got.StandingsLeftOut)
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

// loadTournaments fetches the tournaments changed since a time from src, with their stages not finished before
// played, compares them with pool's database, loads them (rolled back without apply) and writes the summary to w.
// It returns what the load wrote, or without apply would write, and CGE's ids of the deleted accounts it read.
func loadTournaments(ctx context.Context, w *progress, src cgeSource, pool *pgxpool.Pool, since, played time.Time, names, apply bool, now func() time.Time) (store.CGEAPIApplied, []string, error) {
	start := now()
	w.start(ctx, stepFetch)
	fetched, err := fetchTournaments(ctx, src, since, played, func(done, total int) { w.at(ctx, done, total) })
	if err != nil {
		return store.CGEAPIApplied{}, nil, fmt.Errorf("after %d requests: %w", src.Requests(), err)
	}
	fetched.Took = now().Sub(start)
	tally := tallyCGE(fetched)
	gaps, err := store.CGEAPIKnown(ctx, pool, tally.Tournaments, tally.Logins, tally.Codes)
	if err != nil {
		return store.CGEAPIApplied{}, nil, err
	}
	writeCGESummary(w, fetched, tally, gaps, names)
	w.start(ctx, stepLoad)
	in := loadInput(fetched)
	plan, err := store.PlanCGEAPI(ctx, pool, in)
	if err != nil {
		return store.CGEAPIApplied{}, nil, err
	}
	load := store.DryRunCGEAPI
	if apply {
		load = store.ApplyCGEAPI
	}
	got, err := load(ctx, pool, in, plan, now())
	if err != nil {
		return store.CGEAPIApplied{}, nil, err
	}
	writeCGELoad(w, plan, got, apply, names)
	return got, tally.DeletedIDs, nil
}
