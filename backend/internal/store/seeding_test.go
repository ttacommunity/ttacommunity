//go:build integration

package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// toSeed reads the players named on admin's login, on 27 December 2026.
func toSeed(t *testing.T, pool *pgxpool.Pool, tournament string, names ...string) SeedingPlayers {
	t.Helper()
	got, err := NewAdminStore(asAdminLogin(t, pool)).SeedingPlayers(context.Background(), names, tournament, time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("SeedingPlayers: %v", err)
	}
	return got
}

func TestSeedingFindsThePlayerANameMeans(t *testing.T) {
	pool := shared(t)
	b := build(pool, "seeding")
	ann, bob, cy, gone := b.n("Ann"), b.n("Bob"), b.n("Cy"), b.n("Gone")
	addPlayers(t, pool, ann, bob, cy, gone)
	for name, player := range map[string]string{b.n("Bobby"): bob, ann: cy} {
		exec(t, pool, "adding a former name", `INSERT INTO player_names (player_id, name, first_seen, last_seen, source)
			VALUES ($1, $2, '2020-01-01', '2021-01-01', 'games') ON CONFLICT DO NOTHING`, playerID(t, pool, player), name)
	}
	addAccounts(t, pool, cgeAccount{CGEUser: int64(b.num(1)), Player: gone, Banned: true})
	tests := []struct {
		name, given, want string
		known             bool
	}{
		{"in another case", strings.ToUpper(ann), ann, true},
		{"a former name", b.n("Bobby"), bob, true},
		{"nobody's name", b.n("Zed"), b.n("Zed"), false},
		{"a banned player's name", gone, gone, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := toSeed(t, pool, "", tt.given).Players
			if len(got) != 1 || got[0].Name != tt.want || got[0].Given != tt.given || got[0].Known != tt.known {
				t.Errorf("naming %q = %+v, want %s, known %t", tt.given, got, tt.want, tt.known)
			}
		})
	}
}

func TestSeedingTakesEachPlayerOnceInTheOrderGiven(t *testing.T) {
	pool := shared(t)
	b := build(pool, "seeding")
	ann, bob, zed := b.n("Ann"), b.n("Bob"), b.n("Zed")
	addPlayers(t, pool, ann, bob)
	again := []string{strings.ToUpper(ann), strings.ToLower(zed)}
	got := toSeed(t, pool, "", zed, ann, again[0], bob, again[1])
	var names []string
	for _, p := range got.Players {
		names = append(names, p.Name)
	}
	if want := []string{zed, ann, bob}; !slices.Equal(names, want) {
		t.Errorf("the players = %q, want %q", names, want)
	}
	if !slices.Equal(got.Repeated, again) {
		t.Errorf("named again = %q, want %q", got.Repeated, again)
	}
}

// Its own database: the current run is one for everyone.
func TestSeedingRanksByTheOfficialRatings(t *testing.T) {
	pool := alone(t)
	addPlayers(t, pool, "Ann", "Bob", "Cy")
	if got := toSeed(t, pool, "", "Ann"); got.RatingsMonth != nil || got.Players[0].Rank != nil {
		t.Errorf("with no official ratings = %+v, want no month and no rank", got)
	}
	run := publishedRun(t, pool)
	startedAt(t, pool, run, time.Date(2026, 12, 5, 3, 0, 0, 0, time.UTC))
	for i, name := range []string{"Bob", "Ann"} {
		addWindow(t, pool, run, "glicko2_daneo", 0, "list", name, "2026-11-30", i+1, float64(2000-i))
	}
	makeCurrent(t, pool, run)
	got := toSeed(t, pool, "", "Ann", "Bob", "Cy")
	if got.RatingsMonth == nil || got.RatingsMonth.Format(time.DateOnly) != "2026-12-01" {
		t.Errorf("the ratings' month = %v, want December 2026", got.RatingsMonth)
	}
	var ranks []int
	for _, p := range got.Players {
		if p.Rank == nil {
			ranks = append(ranks, 0)
		} else {
			ranks = append(ranks, *p.Rank)
		}
	}
	if want := []int{2, 1, 0}; !slices.Equal(ranks, want) {
		t.Errorf("the ranks (0 for none) = %v, want %v", ranks, want)
	}
}

// playSeeded adds a game of the player in a season of the series.
func playSeeded(t *testing.T, pool *pgxpool.Pool, series, player, season, date, state, outcome string) {
	t.Helper()
	exec(t, pool, "adding a game", `
		WITH se AS (INSERT INTO tournaments (series_id, label) SELECT series_id, $2 FROM series WHERE slug = $1
		            ON CONFLICT (series_id, label) DO UPDATE SET label = excluded.label RETURNING tournament_id),
		     st AS (INSERT INTO stages (tournament_id, label) SELECT tournament_id, $3 || $6 FROM se RETURNING stage_id),
		     gr AS (INSERT INTO groups (stage_id, name) SELECT stage_id, 'group' FROM st RETURNING group_id),
		     ba AS (INSERT INTO import_batches (source) VALUES ('load') RETURNING batch_id),
		     ga AS (INSERT INTO games (batch_id, source_file, source_line, name, date, state, group_id)
		            SELECT batch_id, 'test', 1, $1 || $3 || $6, $3::date, $4, group_id FROM ba, gr RETURNING game_id)
		INSERT INTO seats (game_id, seat, player_id, culture, place, outcome)
		SELECT game_id, 1, player_id, 0, 1, $5 FROM ga, players WHERE name = $6`, series, season, date, state, outcome, player)
}
func TestSeedingCountsTimeouts(t *testing.T) {
	pool := shared(t)
	b := build(pool, "seeding")
	league, ann, bob := b.n("wimbledon"), b.n("Ann"), b.n("Bob")
	addSeries(t, pool, league)
	addPlayers(t, pool, ann, bob)
	play := func(player, season, date, state, outcome string) {
		playSeeded(t, pool, league, player, season, date, state, outcome)
	}
	play(ann, "8", "2024-02-01", "played", "timed_out")
	play(ann, "9", "2025-02-01", "played", "finished")
	play(ann, "9", "2025-12-26", "played", "timed_out")
	play(ann, "10", "2026-02-02", "played", "finished")
	play(ann, "10", "2026-02-03", "replaced", "timed_out")
	play(bob, "9", "2025-02-01", "played", "timed_out")
	play(bob, "10", "2026-02-01", "played", "timed_out")
	play(bob, "10", "2026-02-02", "played", "timed_out")
	said := func(tournament string) []string {
		var text []string
		for _, p := range toSeed(t, pool, tournament, ann, bob, b.n("Zed")).Players {
			text = append(text, fmt.Sprintf("%d of %d %v", p.TimedOut, p.Games, p.Timeouts))
		}
		return text
	}
	if got, want := said(league), []string{"0 of 1 [{Wimbledon 9 1 true} {Wimbledon 8 1 false}]", "2 of 2 [{Wimbledon 10 2 true} {Wimbledon 9 1 true}]", "0 of 0 []"}; !slices.Equal(got, want) {
		t.Errorf("the timeouts = %v, want %v", got, want)
	}
	if got, want := said(""), []string{"0 of 1 []", "2 of 2 [{Wimbledon 10 2 false}]", "0 of 0 []"}; !slices.Equal(got, want) {
		t.Errorf("the timeouts of no tournament = %v, want %v", got, want)
	}
	if _, err := NewAdminStore(asAdminLogin(t, pool)).SeedingPlayers(context.Background(), []string{ann}, b.n("nope"), signInAt); !errors.Is(err, ErrNoTournament) {
		t.Errorf("an unknown tournament = %v, want ErrNoTournament", err)
	}
}

func TestSeedingListsTheSeasonsAPlayerTimedOutIn(t *testing.T) {
	pool := shared(t)
	b := build(pool, "seeding")
	open, cup, ann := b.n("intermezzo"), b.n("wimbledon"), b.n("Ann")
	addSeries(t, pool, open)
	addSeries(t, pool, cup)
	addPlayers(t, pool, ann)
	playSeeded(t, pool, open, ann, "2023", "2023-02-01", "played", "timed_out")
	playSeeded(t, pool, open, ann, "2024", "2024-02-01", "played", "timed_out")
	playSeeded(t, pool, open, ann, "2025", "2025-02-01", "played", "timed_out")
	playSeeded(t, pool, cup, ann, "3", "2026-05-01", "played", "timed_out")
	playSeeded(t, pool, cup, ann, "4", "2026-06-01", "played", "timed_out")
	playSeeded(t, pool, open, ann, "2025", "2025-02-02", "played", "finished")
	p := toSeed(t, pool, open, ann).Players[0]
	got := p.Timeouts
	want := []SeededTimeouts{{"Wimbledon", "4", 1, false}, {"Wimbledon", "3", 1, false}, {"Intermezzo", "2025", 1, true}, {"Intermezzo", "2024", 1, true}, {"Intermezzo", "2023", 1, false}}
	if !slices.Equal(got, want) {
		t.Errorf("the timeouts = %v, want the last 12 months' and every season of the tournament asked for, newest first: %v", got, want)
	}
	if p.TournamentTimedOut != 3 || p.TournamentGames != 4 {
		t.Errorf("in the tournament = %d of %d, want 3 of 4", p.TournamentTimedOut, p.TournamentGames)
	}
	if p := toSeed(t, pool, "", ann).Players[0]; p.TournamentGames != 0 {
		t.Errorf("with no tournament = %d games in it, want 0", p.TournamentGames)
	}
}

func TestSeedingAStagesSignUpsTakesThoseWhoJoinedByCGEsID(t *testing.T) {
	pool := shared(t)
	b := build(pool, "seedsignups")
	ann, bob := b.n("Ann"), b.n("Bob")
	addPlayers(t, pool, ann, bob)
	annID, bobID := cgeIDFrom(ann, "").Subject, cgeIDFrom(bob, "").Subject
	for name, id := range map[string]string{ann: annID, bob: bobID} {
		exec(t, pool, "giving a player CGE's id", `
			WITH ba AS (INSERT INTO import_batches (source) VALUES ('load') RETURNING batch_id)
			INSERT INTO cge_ids (cge_id, player_id, batch_id) SELECT $2, player_id, batch_id FROM players, ba WHERE name = $1`, name, id)
	}
	at := time.Date(2026, 12, 20, 1, 0, 0, 0, time.UTC)
	writeSignUps(t, pool, at, b.num(71), "Winter Cup", "preparing", listedStage(1, "finished"), readStage(2, "preparing",
		signedUp(bobID, b.n("Bob_On_CGE"), "invited", 1), signedUp(b.id("new"), b.n("Newcomer"), "joined", 2),
		signedUp(annID, b.n("Renamed_On_CGE"), "joined", 3), signedUp(b.id("w"), b.n("Waiting"), "waiting", 4),
		signedUp(b.id("d"), b.n("Declined"), "declined", 5)))
	a := NewAdminStore(asAdminLogin(t, pool))
	got, found, err := a.SeedingSignUps(context.Background(), b.num(71), 2, "", time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC))
	if err != nil || !found {
		t.Fatalf("SeedingSignUps = found %v, %v", found, err)
	}
	type seeded struct {
		name, given string
		known       bool
	}
	var players []seeded
	for _, p := range got.Players {
		players = append(players, seeded{p.Name, p.Given, p.Known})
		if p.Rank != nil {
			t.Errorf("%s has rank %d, want none: no run ranks them", p.Name, *p.Rank)
		}
	}
	want := []seeded{{b.n("Newcomer"), b.n("Newcomer"), false}, {ann, b.n("Renamed_On_CGE"), true}}
	if !slices.Equal(players, want) {
		t.Errorf("seeded = %+v, want %+v: those who joined, in CGE's order, ours by CGE's id under our name", players, want)
	}
	for _, stage := range []int{1, 3} {
		if _, found, err := a.SeedingSignUps(context.Background(), b.num(71), stage, "", at); err != nil || found {
			t.Errorf("stage %d, whose players were never read = found %v, %v; want not found", stage, found, err)
		}
	}
}
