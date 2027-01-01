//go:build integration

package store

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"ttacommunity/backend/internal/cge"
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

func TestAPlayersCurrentTournamentsAreThoseWhoseLatestStageTheyAreIn(t *testing.T) {
	pool := shared(t)
	b := build(pool, "mine")
	ann := b.n("Ann")
	addPlayers(t, pool, ann)
	held, signsInWith := cgeIDFrom(ann, "").Subject, cgeIDFrom(b.n("Other"), "").Subject
	linkCGE(t, pool, ann, held)
	account := addSignedIn(t, pool, Identity{Provider: "cge", Subject: signsInWith, Username: b.n("Other")}, b.n("token"))
	without := addSignedIn(t, pool, Identity{Provider: "discord", Username: b.n("NoCGE")}, b.n("token2"))
	at := time.Date(2031, 2, 1, 1, 0, 0, 0, time.UTC)
	in := func(id, status string) CGESignUpStage {
		return readStage(1, "preparing", signedUp(id, b.n("x"), status, 1))
	}
	writeSignUps(t, pool, at, b.num(71), "Joined as our player", "preparing", in(held, "joined"))
	writeSignUps(t, pool, at, b.num(72), "Waiting by sign-in", "preparing", in(signsInWith, "waiting"))
	writeSignUps(t, pool, at, b.num(73), "Declined", "preparing", in(held, "declined"))
	writeSignUps(t, pool, at, b.num(74), "Over", "finished", in(held, "joined"))
	writeSignUps(t, pool, at, b.num(75), "In an earlier stage only", "preparing", in(held, "joined"), listedStage(2, "preparing"))
	writeSignUps(t, pool, at, b.num(76), "Someone else's", "preparing", in(b.id("z"), "joined"))

	p := NewPlayerStore(asPlayerLogin(t, pool))
	id, err := p.OwnCGEID(context.Background(), account.ID)
	if err != nil || id != signsInWith {
		t.Fatalf("OwnCGEID = %q, %v; want the id they sign in with", id, err)
	}
	if id, err := p.OwnCGEID(context.Background(), without.ID); err != nil || id != "" {
		t.Errorf("OwnCGEID with no CGE sign-in = %q, %v; want none", id, err)
	}
	var player int64
	if err := pool.QueryRow(context.Background(), "SELECT player_id FROM players WHERE name = $1", ann).Scan(&player); err != nil {
		t.Fatal(err)
	}
	r := NewRatingsReader(asReader(t, pool))
	got, err := r.CurrentTournamentsOf(context.Background(), player, id)
	if err != nil {
		t.Fatalf("CurrentTournamentsOf: %v", err)
	}
	if want := []OwnCurrentTournament{{b.num(71), false, ""}, {b.num(72), true, ""}}; !slices.Equal(got, want) {
		t.Errorf("their tournaments = %+v, want %+v", got, want)
	}
	if got, err := r.CurrentTournamentsOf(context.Background(), 0, ""); err != nil || len(got) != 0 {
		t.Errorf("for nobody known = %+v, %v; want none", got, err)
	}
}

func TestACurrentTournamentIsBetweenStagesUntilItsNextOneTakesSignUps(t *testing.T) {
	pool := shared(t)
	b := build(pool, "at")
	at := time.Date(2031, 2, 1, 1, 0, 0, 0, time.UTC)
	ann := signedUp(b.id("1"), b.n("ann"), "joined", 1)
	played := readStage(1, "finished", ann)
	writeSignUps(t, pool, at, b.num(61), "Next not open", "preparing", played, readStage(2, "preparing"))
	writeSignUps(t, pool, at, b.num(62), "Next a knockout round", "preparing", played, readStage(2, "preparing", ann, signedUp(b.id("2"), b.n("bob"), "not_participating", 1)))
	writeSignUps(t, pool, at, b.num(63), "Next taking sign-ups", "preparing", played, readStage(2, "preparing", signedUp(b.id("2"), b.n("bob"), "invited", 1)))
	writeSignUps(t, pool, at, b.num(64), "First, nobody yet", "preparing", readStage(1, "preparing"))

	r := NewRatingsReader(asReader(t, pool))
	all, err := r.CurrentTournaments(context.Background())
	if err != nil {
		t.Fatalf("CurrentTournaments: %v", err)
	}
	type where struct {
		state string
		stage int
	}
	got := map[int]where{}
	for _, c := range all {
		if c.Stage != nil {
			got[c.CGETournament] = where{c.State, *c.Stage}
		}
	}
	for n, want := range map[int]where{61: {"between_stages", 1}, 62: {"between_stages", 2}, 63: {"preparing", 2}, 64: {"preparing", 1}} {
		if got[b.num(n)] != want {
			t.Errorf("tournament %d = %+v, want %+v", n, got[b.num(n)], want)
		}
	}
	own, err := r.CurrentTournamentsOf(context.Background(), 0, b.id("1"))
	if want := []OwnCurrentTournament{{b.num(61), false, ""}, {b.num(62), false, ""}}; err != nil || !slices.Equal(own, want) {
		t.Errorf("the player of stage 1 is in %+v, %v; want %+v", own, err, want)
	}
}

func TestACurrentTournamentsSeasonIsOursOfItsStage(t *testing.T) {
	pool := shared(t)
	b := build(pool, "seasons")
	at := time.Date(2031, 2, 1, 1, 0, 0, 0, time.UTC)
	add := func(slug string, visible bool, cge int, seasons, stages []string, numbers []int) {
		exec(t, pool, "adding "+slug, `
			WITH se AS (INSERT INTO series (slug, name, original_name, kind, visible, tournament_noun) VALUES ($1, $1, $1, 'cup', $2, 'Edition') RETURNING series_id),
			n AS (INSERT INTO tournaments (series_id, label) SELECT DISTINCT series_id, l FROM se, unnest($3::text[]) l RETURNING tournament_id, label)
			INSERT INTO stages (tournament_id, label, cge_tournament, cge_stage_number)
			SELECT n.tournament_id, x.stage, $6, x.number FROM unnest($3::text[], $4::text[], $5::int[]) x (season, stage, number) JOIN n ON n.label = x.season`,
			slug, visible, seasons, stages, numbers, cge)
		writeSignUps(t, pool, at, cge, slug, "running", readStage(1, "finished"), readStage(2, "running"))
	}
	add(b.n("league"), true, b.num(51), []string{"31", "32"}, []string{"", ""}, []int{1, 2})
	add(b.n("cup"), true, b.num(52), []string{"2031", "2031"}, []string{"Round 1", "Round 2"}, []int{1, 2})
	add(b.n("hidden"), false, b.num(53), []string{"1"}, []string{""}, []int{2})
	writeSignUps(t, pool, at, b.num(54), "Not held here", "running", readStage(2, "running"))

	all, err := NewRatingsReader(asReader(t, pool)).CurrentTournaments(context.Background())
	if err != nil {
		t.Fatalf("CurrentTournaments: %v", err)
	}
	got := map[int]CurrentSeason{}
	for _, c := range all {
		if c.Season != nil {
			got[c.CGETournament] = *c.Season
		}
	}
	for n, want := range map[int]CurrentSeason{
		51: {Label: "32", SeasonName: "Edition", StagesAreSeasons: true},
		52: {Label: "2031", SeasonName: "Edition", Stage: "Round 2", Only: true},
		53: {},
		54: {},
	} {
		if got[b.num(n)] != want {
			t.Errorf("tournament %d's season = %+v, want %+v", n, got[b.num(n)], want)
		}
	}
}

func TestAKnockoutsEliminatedPlayersFollowThoseStillIn(t *testing.T) {
	pool := shared(t)
	b := build(pool, "knockout")
	at := time.Date(2031, 2, 1, 1, 0, 0, 0, time.UTC)
	names := []string{b.n("Ann"), b.n("Bob"), b.n("Cat")}
	addPlayers(t, pool, names...)
	ann, bob, cat := cgeIDFrom(names[0], "").Subject, cgeIDFrom(names[1], "").Subject, cgeIDFrom(names[2], "").Subject
	for i, id := range []string{ann, bob, cat} {
		linkCGE(t, pool, names[i], id)
	}
	in := func(id string) cge.StagePlayer { return signedUp(id, b.n("x"), "joined", 1) }
	add := func(cgeID int, podium string) {
		exec(t, pool, "adding a cup decided by "+podium, `
			WITH r AS (INSERT INTO rulesets (name, podium) VALUES ($1, $2) RETURNING ruleset_id),
			se AS (INSERT INTO series (slug, name, original_name, kind, visible, ruleset_id) SELECT $1, $1, $1, 'cup', true, ruleset_id FROM r RETURNING series_id),
			n AS (INSERT INTO tournaments (series_id, label) SELECT series_id, '1' FROM se RETURNING tournament_id)
			INSERT INTO stages (tournament_id, label, cge_tournament, cge_stage_number) SELECT tournament_id, 'Stage ' || i, $3, i FROM n, generate_series(1, 3) i`,
			b.n(podium), podium, cgeID)
		writeSignUps(t, pool, at, cgeID, podium, "running", readStage(1, "finished", in(ann), in(bob), in(cat)), readStage(2, "finished", in(ann), in(cat)),
			readStage(3, "running", in(ann)))
	}
	add(b.num(41), "final_stage")
	add(b.num(42), "all_stages")

	r := NewRatingsReader(asReader(t, pool))
	for id, want := range map[int][]string{41: {names[0] + " ", names[2] + " Stage 2", names[1] + " Stage 1"}, 42: {names[0] + " "}} {
		c, _, err := r.CurrentTournament(context.Background(), b.num(id))
		if err != nil {
			t.Fatalf("CurrentTournament(%d): %v", id, err)
		}
		var got []string
		for _, p := range c.Players {
			got = append(got, p.Name+" "+p.EliminatedIn)
		}
		if !slices.Equal(got, want) {
			t.Errorf("tournament %d's players = %q, want %q", id, got, want)
		}
	}
}
