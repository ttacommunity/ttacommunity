//go:build integration

package store

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"ttacommunity/backend/internal/cge"
)

// signedUp is a stage's player as CGE's API gives one, with the status since 1 January 2031 plus day days.
func signedUp(id, login, status string, day int) cge.StagePlayer {
	return cge.StagePlayer{Player: cge.Player{ID: id, Login: login}, Status: status,
		ChangedAt: time.Date(2031, 1, 1+day, 0, 0, 0, 0, time.UTC)}
}

// readStage is a stage whose players were read; listedStage one that was only listed.
func readStage(n int, state string, players ...cge.StagePlayer) CGESignUpStage {
	return CGESignUpStage{Number: n, State: state, Read: true, Players: players}
}

func listedStage(n int, state string) CGESignUpStage { return CGESignUpStage{Number: n, State: state} }

// writeSignUps writes one tournament's read at at.
func writeSignUps(t *testing.T, pool *pgxpool.Pool, at time.Time, id int, name, state string, stages ...CGESignUpStage) {
	t.Helper()
	in := []CGESignUps{{Tournament: id, Name: name, State: state, Stages: stages}}
	if err := WriteCGESignUps(context.Background(), pool, in, nil, at); err != nil {
		t.Fatalf("WriteCGESignUps: %v", err)
	}
}

// heldSignUps are a stage's players held, in their order, each as "login status MM-DD".
func heldSignUps(t *testing.T, pool *pgxpool.Pool, tournament, stage int) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT login || ' ' || status || ' ' || to_char(changed_at AT TIME ZONE 'UTC', 'MM-DD')
		FROM cge_sign_ups WHERE cge_tournament = $1 AND stage_number = $2 ORDER BY place`, tournament, stage)
	if err != nil {
		t.Fatalf("reading the sign-ups: %v", err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("reading the sign-ups: %v", err)
	}
	return got
}

func TestAReadOfAStagesPlayersReplacesThemInCGEsOrder(t *testing.T) {
	pool := db(t)
	b := build(pool, "signups")
	first, second := time.Date(2031, 2, 1, 1, 0, 0, 0, time.UTC), time.Date(2031, 2, 2, 1, 0, 0, 0, time.UTC)
	writeSignUps(t, pool, first, b.num(61), "Summer Cup", "preparing", readStage(1, "preparing",
		signedUp(b.id("1"), b.n("ann"), "joined", 1), signedUp(b.id("2"), b.n("bob"), "joined", 2), signedUp(b.id("3"), b.n("cat"), "waiting", 3)))
	writeSignUps(t, pool, second, b.num(61), "Summer Cup", "preparing", readStage(1, "preparing",
		signedUp(b.id("3"), b.n("cat"), "joined", 5), signedUp(b.id("4"), b.n("dan"), "waiting", 4), signedUp(b.id("2"), "", "waiting", 6)))

	got := heldSignUps(t, pool, b.num(61), 1)
	if want := []string{b.n("cat") + " joined 01-06", b.n("dan") + " waiting 01-05", " waiting 01-07"}; !slices.Equal(got, want) {
		t.Errorf("the stage's players = %q, want %q: the second read's, in its order", got, want)
	}
}

func TestAStageListedWithoutItsPlayersKeepsThoseHeld(t *testing.T) {
	pool := db(t)
	b := build(pool, "signups")
	at := time.Date(2031, 2, 1, 1, 0, 0, 0, time.UTC)
	writeSignUps(t, pool, at, b.num(62), "League", "running", readStage(1, "running", signedUp(b.id("1"), b.n("ann"), "joined", 1)))
	writeSignUps(t, pool, at.Add(time.Hour), b.num(62), "League", "preparing", listedStage(1, "finished"), listedStage(2, "preparing"))

	if got, want := heldSignUps(t, pool, b.num(62), 1), []string{b.n("ann") + " joined 01-02"}; !slices.Equal(got, want) {
		t.Errorf("stage 1's players after it was only listed = %q, want %q", got, want)
	}
	held, err := CGESignUpsHeld(context.Background(), pool)
	if err != nil {
		t.Fatalf("CGESignUpsHeld: %v", err)
	}
	want := map[int]CGESignUpStageHeld{1: {State: "finished", PlayersRead: true}, 2: {State: "preparing"}}
	if h := held[b.num(62)]; !h.ReadAt.Equal(at.Add(time.Hour)) || !maps.Equal(h.Stages, want) {
		t.Errorf("held of the tournament = %+v, want read at %v with stages %+v", h, at.Add(time.Hour), want)
	}
}

func TestAdminListsATournamentWithItsLatestStagePastPlanning(t *testing.T) {
	pool := db(t)
	b := build(pool, "signups")
	at := time.Date(2031, 2, 1, 1, 0, 0, 0, time.UTC)
	writeSignUps(t, pool, at, b.num(63), b.n("Autumn Cup"), "between_stages",
		readStage(1, "finished", signedUp(b.id("1"), b.n("ann"), "joined", 1)),
		readStage(2, "preparing", signedUp(b.id("1"), b.n("ann"), "joined", 1), signedUp(b.id("2"), b.n("bob"), "joined", 2), signedUp(b.id("3"), b.n("cat"), "declined", 3)),
		listedStage(3, "planned"))
	all, err := (&AdminStore{pool: pool}).CGESignUpTournaments(context.Background())
	if err != nil {
		t.Fatalf("CGESignUpTournaments: %v", err)
	}
	i := slices.IndexFunc(all, func(row CGESignUpTournament) bool { return row.Tournament == b.num(63) })
	if i < 0 {
		t.Fatalf("the tournament is not listed")
	}
	got := all[i]
	if got.Name != b.n("Autumn Cup") || got.State != "between_stages" || !got.ReadAt.Equal(at) || got.Stages != 2 {
		t.Errorf("the tournament = %+v, want Autumn Cup, between stages, read at %v, 2 stages past planning", got, at)
	}
	if l := got.Latest; l == nil || l.Stage != 2 || l.State != "preparing" || l.PlayersReadAt == nil || !maps.Equal(l.Players, map[string]int{"joined": 2, "declined": 1}) {
		t.Errorf("its latest stage = %+v, want stage 2, preparing, read, with 2 joined and 1 declined", l)
	}
}

func TestAdminListsATournamentsStagesTheLatestFirst(t *testing.T) {
	pool := db(t)
	b := build(pool, "signups")
	at := time.Date(2031, 2, 1, 1, 0, 0, 0, time.UTC)
	writeSignUps(t, pool, at, b.num(64), "Old League", "running", listedStage(1, "finished"),
		readStage(2, "running", signedUp(b.id("1"), b.n("ann"), "joined", 1), signedUp(b.id("2"), b.n("bob"), "not_participating", 2)))
	a := &AdminStore{pool: pool}
	tournament, stages, found, err := a.CGESignUpStages(context.Background(), b.num(64))
	if err != nil || !found {
		t.Fatalf("CGESignUpStages = found %v, %v", found, err)
	}
	if tournament.Name != "Old League" || tournament.State != "running" || len(stages) != 2 {
		t.Fatalf("got %+v with stages %+v, want Old League, running, with 2 stages", tournament, stages)
	}
	if s := stages[0]; s.Stage != 2 || s.PlayersReadAt == nil || !maps.Equal(s.Players, map[string]int{"joined": 1, "not_participating": 1}) {
		t.Errorf("first stage = %+v, want stage 2, read, with 1 joined and 1 not taking part", s)
	}
	if s := stages[1]; s.Stage != 1 || s.State != "finished" || s.PlayersReadAt != nil || len(s.Players) != 0 {
		t.Errorf("second stage = %+v, want stage 1, finished, its players never read", s)
	}
	if _, _, found, err := a.CGESignUpStages(context.Background(), b.num(65)); err != nil || found {
		t.Errorf("a tournament never read = found %v, %v; want not found", found, err)
	}
}

func TestAdminListsAStagesPlayersWithOurPlayerOfEachCGEAccount(t *testing.T) {
	pool := db(t)
	b := build(pool, "signups")
	ensurePlayers(t, pool, b.n("ann"))
	known := cgeIDFrom(b.n("ann"), "").Subject
	exec(t, pool, "giving ann CGE's id", `
		WITH ba AS (INSERT INTO import_batches (source) VALUES ('load') RETURNING batch_id)
		INSERT INTO cge_ids (cge_id, player_id, batch_id) SELECT $2, player_id, batch_id FROM players, ba WHERE name = $1`, b.n("ann"), known)
	at := time.Date(2031, 2, 1, 1, 0, 0, 0, time.UTC)
	writeSignUps(t, pool, at, b.num(66), "Spring Cup", "preparing", listedStage(1, "finished"),
		readStage(2, "preparing", signedUp(b.id("9"), b.n("Newcomer"), "joined", 1), signedUp(known, b.n("Ann_On_CGE"), "waiting", 2)))
	a := &AdminStore{pool: pool}
	list, found, err := a.CGESignUpPlayers(context.Background(), b.num(66), 2, at)
	if err != nil || !found {
		t.Fatalf("CGESignUpPlayers = found %v, %v", found, err)
	}
	got := list.Players
	want := []CGESignUpPlayer{
		{Login: b.n("Newcomer"), Status: "joined", ChangedAt: time.Date(2031, 1, 2, 0, 0, 0, 0, time.UTC)},
		{Login: b.n("Ann_On_CGE"), Player: b.n("ann"), Status: "waiting", ChangedAt: time.Date(2031, 1, 3, 0, 0, 0, 0, time.UTC)},
	}
	if !slices.EqualFunc(got, want, func(x, y CGESignUpPlayer) bool {
		return x.Login == y.Login && x.Player == y.Player && x.Status == y.Status && x.ChangedAt.Equal(y.ChangedAt)
	}) {
		t.Errorf("the stage's players = %+v, want %+v", got, want)
	}
	for _, stage := range []int{1, 3} {
		if _, found, err := a.CGESignUpPlayers(context.Background(), b.num(66), stage, at); err != nil || found {
			t.Errorf("stage %d, whose players were never read = found %v, %v; want not found", stage, found, err)
		}
	}
}

func TestAStagesPlayersCarryTheirTimeoutsWhereverTheyStand(t *testing.T) {
	pool := shared(t)
	b := build(pool, "signuptimeouts")
	league, cup, ann, bob := b.n("wimbledon"), b.n("intermezzo"), b.n("Ann"), b.n("Bob")
	addSeries(t, pool, league, cup)
	addPlayers(t, pool, ann, bob)
	ids := map[string]string{ann: cgeIDFrom(ann, "").Subject, bob: cgeIDFrom(bob, "").Subject}
	for name, id := range ids {
		exec(t, pool, "giving a player CGE's id", `
			WITH ba AS (INSERT INTO import_batches (source) VALUES ('load') RETURNING batch_id)
			INSERT INTO cge_ids (cge_id, player_id, batch_id) SELECT $2, player_id, batch_id FROM players, ba WHERE name = $1`, name, id)
	}
	playSeeded(t, pool, league, ann, "8", "2024-02-01", "played", "timed_out")
	playSeeded(t, pool, league, ann, "9", "2026-02-01", "played", "finished")
	playSeeded(t, pool, cup, bob, "3", "2026-05-01", "played", "timed_out")
	exec(t, pool, "linking CGE's tournament to ours", `INSERT INTO cge_tournaments (cge_tournament, name, status, series_id)
		SELECT $1, 'League', 'running', series_id FROM series WHERE slug = $2`, b.num(72), league)
	at := time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)
	for _, id := range []int{b.num(72), b.num(73)} {
		writeSignUps(t, pool, at, id, "League", "preparing", readStage(1, "preparing",
			signedUp(ids[ann], ann, "joined", 1), signedUp(ids[bob], bob, "waiting", 2), signedUp(b.id("new"), b.n("New"), "waiting", 3)))
	}
	tests := []struct {
		name       string
		tournament int
		series     string
		want       []string
	}{
		{"linked to ours", b.num(72), "Wimbledon",
			[]string{"0 of 1, there 1 of 2 [{Wimbledon 8 1 true}]", "1 of 1, there 0 of 0 [{Intermezzo 3 1 false}]", "0 of 0, there 0 of 0 []"}},
		{"linked to none", b.num(73), "",
			[]string{"0 of 1, there 0 of 0 []", "1 of 1, there 0 of 0 [{Intermezzo 3 1 false}]", "0 of 0, there 0 of 0 []"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			list, _, err := NewAdminStore(asAdminLogin(t, pool)).CGESignUpPlayers(context.Background(), tt.tournament, 1, at)
			if err != nil {
				t.Fatalf("CGESignUpPlayers: %v", err)
			}
			var got []string
			for _, p := range list.Players {
				got = append(got, fmt.Sprintf("%d of %d, there %d of %d %v", p.TimedOut, p.Games, p.TournamentTimedOut, p.TournamentGames, p.Timeouts))
			}
			if list.Series != tt.series || !slices.Equal(got, tt.want) {
				t.Errorf("series %q, timeouts %q; want %q, %q", list.Series, got, tt.series, tt.want)
			}
		})
	}
}

func TestAStagesStartAndFinishAreKeptAsCGEGivesThem(t *testing.T) {
	pool := db(t)
	b := build(pool, "signups")
	day := func(d int) *time.Time { at := time.Date(2031, 3, d, 12, 0, 0, 0, time.UTC); return &at }
	writeSignUps(t, pool, *day(20), b.num(67), "Dated League", "between_stages",
		CGESignUpStage{Number: 1, State: "finished", StartedAt: day(1), FinishedAt: day(5)},
		CGESignUpStage{Number: 2, State: "finished", StartedAt: day(6), FinishedAt: day(9)},
		CGESignUpStage{Number: 3, State: "preparing"})
	a := &AdminStore{pool: pool}
	tournament, stages, found, err := a.CGESignUpStages(context.Background(), b.num(67))
	if err != nil || !found || len(stages) != 3 {
		t.Fatalf("CGESignUpStages = %+v, found %v, %v; want 3 stages", stages, found, err)
	}
	if s := stages[2]; s.StartedAt == nil || !s.StartedAt.Equal(*day(1)) || s.FinishedAt == nil || !s.FinishedAt.Equal(*day(5)) {
		t.Errorf("stage 1 ran from %v to %v, want %v to %v", s.StartedAt, s.FinishedAt, day(1), day(5))
	}
	if s := stages[0]; s.StartedAt != nil || s.FinishedAt != nil {
		t.Errorf("stage 3, which has not started, ran from %v to %v, want neither", s.StartedAt, s.FinishedAt)
	}
	if tournament.LastFinishedAt == nil || !tournament.LastFinishedAt.Equal(*day(9)) {
		t.Errorf("the tournament's last finish = %v, want %v, its latest stage's to finish", tournament.LastFinishedAt, day(9))
	}
	all, err := a.CGESignUpTournaments(context.Background())
	if err != nil {
		t.Fatalf("CGESignUpTournaments: %v", err)
	}
	i := slices.IndexFunc(all, func(row CGESignUpTournament) bool { return row.Tournament == b.num(67) })
	if i < 0 || all[i].LastFinishedAt == nil || !all[i].LastFinishedAt.Equal(*day(9)) {
		t.Errorf("the list has the tournament's last finish as %+v, want %v", all, day(9))
	}
}

func TestATournamentKeepsWhenCGEWasLastAskedOfIt(t *testing.T) {
	pool := db(t)
	b := build(pool, "signups")
	read, asked := time.Date(2031, 2, 1, 1, 0, 0, 0, time.UTC), time.Date(2031, 2, 2, 1, 0, 0, 0, time.UTC)
	writeSignUps(t, pool, read, b.num(68), "Quiet Cup", "preparing", listedStage(1, "preparing"))
	a := &AdminStore{pool: pool}
	got, _, _, err := a.CGESignUpStages(context.Background(), b.num(68))
	if err != nil || !got.AskedAt.Equal(read) {
		t.Fatalf("after a read, CGE was last asked at %v, %v; want %v", got.AskedAt, err, read)
	}
	if err := WriteCGESignUps(context.Background(), pool, nil, []int{b.num(68)}, asked); err != nil {
		t.Fatalf("WriteCGESignUps: %v", err)
	}
	got, _, _, err = a.CGESignUpStages(context.Background(), b.num(68))
	if err != nil || !got.AskedAt.Equal(asked) || !got.ReadAt.Equal(read) {
		t.Errorf("after CGE listed it unchanged: asked at %v, read at %v, %v; want asked at %v, still read at %v", got.AskedAt, got.ReadAt, err, asked, read)
	}
}
