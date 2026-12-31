//go:build integration

package store

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// linkCGE gives the player of that name CGE's id id.
func linkCGE(t *testing.T, pool *pgxpool.Pool, name, id string) {
	t.Helper()
	exec(t, pool, "giving a player CGE's id", `
		WITH ba AS (INSERT INTO import_batches (source) VALUES ('load') RETURNING batch_id)
		INSERT INTO cge_ids (cge_id, player_id, batch_id) SELECT $2, player_id, batch_id FROM players, ba WHERE name = $1`, name, id)
}

func TestCurrentTournamentsAreThoseNotOverWithTheirLatestStage(t *testing.T) {
	pool := shared(t)
	b := build(pool, "current")
	at := time.Date(2031, 2, 1, 1, 0, 0, 0, time.UTC)
	places := 8
	taking := readStage(2, "preparing", signedUp(b.id("1"), b.n("ann"), "joined", 1), signedUp(b.id("2"), b.n("bob"), "joined", 1),
		signedUp(b.id("3"), b.n("cat"), "waiting", 1), signedUp(b.id("4"), b.n("dan"), "invited", 1))
	taking.Places = &places
	done := listedStage(1, "finished")
	done.FinishedAt = &at
	writeSignUps(t, pool, at, b.num(81), "Winter Cup", "preparing", done, taking, listedStage(3, "planned"))
	writeSignUps(t, pool, at, b.num(82), "Old League", "between_stages", done)
	writeSignUps(t, pool, at, b.num(83), "Past Cup", "finished", done)

	all, err := NewRatingsReader(asReader(t, pool)).CurrentTournaments(context.Background())
	if err != nil {
		t.Fatalf("CurrentTournaments: %v", err)
	}
	got := map[int]CurrentTournament{}
	for _, c := range all {
		got[c.CGETournament] = c
	}
	c := got[b.num(81)]
	if c.Stage == nil || *c.Stage != 2 || c.Joined == nil || *c.Joined != 2 || c.Waiting == nil || *c.Waiting != 1 || c.Places == nil || *c.Places != 8 {
		t.Errorf("the one taking players = %+v, want stage 2 with 2 joined, 1 waiting and 8 places", c)
	}
	if c := got[b.num(82)]; c.Joined != nil || c.LastFinishedAt == nil || !c.LastFinishedAt.Equal(at) {
		t.Errorf("the one between stages = %+v, want no count, its players never read, and its last stage finished at %v", c, at)
	}
	if _, listed := got[b.num(83)]; listed {
		t.Error("a finished tournament is listed")
	}
}

func TestACurrentTournamentsPlayersAreThoseJoinedByRatingThenThoseWaiting(t *testing.T) {
	// alone: it sets the current run, which every test reads.
	pool := alone(t)
	b := build(pool, "current")
	for _, n := range []string{"Ann", "Bob", "Hid"} {
		addPlayers(t, pool, n)
		linkCGE(t, pool, n, cgeIDFrom(n, "").Subject)
	}
	hideAccount(t, pool, "Hid", "deleted")
	run := publishedRun(t, pool)
	startedAt(t, pool, run, time.Date(2026, 12, 5, 3, 0, 0, 0, time.UTC))
	addWindow(t, pool, run, "glicko2_daneo", 0, "list", "Bob", "2026-11-30", 1, 2000)
	addWindow(t, pool, run, "glicko2_daneo", 0, "list", "Ann", "2026-11-30", 2, 1900)
	makeCurrent(t, pool, run)
	writeSignUps(t, pool, time.Date(2026, 12, 20, 1, 0, 0, 0, time.UTC), 91, "Winter Cup", "preparing", readStage(1, "preparing",
		signedUp(b.id("z"), "Zoe", "waiting", 1), signedUp(b.id("new"), "Newcomer", "joined", 2),
		signedUp(cgeIDFrom("Ann", "").Subject, "Ann_On_CGE", "joined", 3), signedUp(cgeIDFrom("Bob", "").Subject, "Bob", "joined", 4),
		signedUp(cgeIDFrom("Hid", "").Subject, "Hid", "joined", 5), signedUp(b.id("gone"), "", "joined", 6),
		signedUp(b.id("a"), "Abe", "waiting", 7), signedUp(b.id("i"), "Ivy", "invited", 8),
		signedUp(b.id("d"), "Dot", "declined", 9), signedUp(b.id("x"), "Xan", "blocked", 9)))

	r := NewRatingsReader(asReader(t, pool))
	got, found, err := r.CurrentTournament(context.Background(), 91)
	if err != nil || !found {
		t.Fatalf("CurrentTournament = found %v, %v", found, err)
	}
	var players []string
	for _, p := range got.Players {
		s := p.Name
		if p.List != nil {
			s += " rated"
		}
		if p.Known {
			s += " known"
		}
		if p.Waiting {
			s += " waiting"
		}
		players = append(players, s)
	}
	if want := []string{"Bob rated known", "Ann rated known", "Newcomer", "Zoe waiting", "Abe waiting"}; !slices.Equal(players, want) {
		t.Errorf("players = %q, want %q", players, want)
	}
	if got.RatingsMonth == nil || got.RatingsMonth.Format(time.DateOnly) != "2026-12-01" {
		t.Errorf("the ratings' month = %v, want December 2026", got.RatingsMonth)
	}
	if _, found, err := r.CurrentTournament(context.Background(), 92); err != nil || found {
		t.Errorf("a tournament CGE does not list = found %v, %v; want not found", found, err)
	}
}
