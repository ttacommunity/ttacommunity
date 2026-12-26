//go:build integration

package store

import (
	"context"
	"errors"
	"math/rand/v2"
	"testing"
	"time"

	"ttacommunity/backend/internal/cge"
)

// cgeGamesFixture is reportsFixture's round one with its games made on CGE at liveBlitz and a 5-minute ready
// window, and a mock CGE on clock whose codes are the test's own.
func cgeGamesFixture(t *testing.T, clock *time.Time) (*AdminStore, *PlayerStore, []int64, built, *cge.MockClient) {
	t.Helper()
	a, p, _, _, matches, b := reportsFixture(t)
	if err := a.SetBlitzGames(context.Background(), b.slug, "2026", BlitzGameSettings{Speed: "liveBlitz", CardSet: "mix", Rules: "digital", ReadyMinutes: 5}); err != nil {
		t.Fatalf("SetBlitzGames: %v", err)
	}
	mock := cge.NewMockClient(func() time.Time { return *clock })
	mock.CodePrefix(b.code("C"))
	return a, p, matches, b, mock
}

// ready says the named player ("ann" or "bob") is ready for match's next game at.
func ready(t *testing.T, p *PlayerStore, b built, who string, match int64, at time.Time) bool {
	t.Helper()
	starting, err := p.ReadyForBlitzGame(context.Background(), tokenHash(b.n(who)), b.slug, "2026", match, at)
	if err != nil {
		t.Fatalf("ReadyForBlitzGame(%s): %v", who, err)
	}
	return starting
}

// runGames runs the games step at now, its lots drawn from a fixed seed.
func runGames(t *testing.T, a *AdminStore, mock *cge.MockClient, now time.Time) BlitzGamesRun {
	t.Helper()
	run, err := a.RunBlitzGames(context.Background(), mock, now, rand.New(rand.NewPCG(1, 2)))
	if err != nil {
		t.Fatalf("RunBlitzGames: %v", err)
	}
	return run
}

// madeGame is the one game mock holds.
func madeGame(t *testing.T, mock *cge.MockClient) cge.ManagedGame {
	t.Helper()
	codes := mock.Codes()
	if len(codes) != 1 {
		t.Fatalf("CGE's games = %q, want one", codes)
	}
	g, err := mock.GetGame(context.Background(), codes[0])
	if err != nil {
		t.Fatalf("GetGame: %v", err)
	}
	return g
}

func TestAGameStartsAMinuteAfterBothPlayersAreReadyAndRecordsItsResult(t *testing.T) {
	alone(t) // the games step acts on every due game
	clock := reportsAt
	a, p, matches, b, mock := cgeGamesFixture(t, &clock)
	ctx := context.Background()
	if ready(t, p, b, "ann", matches[0], reportsAt) {
		t.Fatalf("Ann alone ready: starting, want waiting for Bob")
	}
	if !ready(t, p, b, "bob", matches[0], reportsAt.Add(2*time.Minute)) {
		t.Fatalf("Bob ready two minutes later: not starting, want starting")
	}
	clock = reportsAt.Add(2*time.Minute + 50*time.Second)
	if run := runGames(t, a, mock, clock); run.Started != 0 || len(mock.Codes()) != 0 {
		t.Errorf("50 seconds into the countdown: %+v, CGE's games %q; want none made yet", run, mock.Codes())
	}
	clock = reportsAt.Add(3*time.Minute + time.Second)
	if run := runGames(t, a, mock, clock); run.Started != 1 {
		t.Fatalf("after the countdown: %+v, want 1 started", run)
	}
	g := madeGame(t, mock)
	if g.State != "running" || g.Settings.Speed != "liveBlitz" || len(g.Players) != 2 {
		t.Fatalf("CGE's game = %+v, want a running liveBlitz game of two", g)
	}
	firstPlayer := g.Players[0].Player.Login
	finished, resigned, score := "finished", "resigned", 120
	clock = clock.Add(40 * time.Minute)
	if err := mock.FinishGame(g.Code, []cge.ManagedGamePlayer{
		{Seat: 1, Player: g.Players[0].Player, Result: &finished, Score: &score},
		{Seat: 2, Player: g.Players[1].Player, Result: &resigned},
	}); err != nil {
		t.Fatalf("FinishGame: %v", err)
	}
	if run := runGames(t, a, mock, clock); run.Recorded != 1 {
		t.Fatalf("after CGE's game finished: %+v, want 1 recorded", run)
	}
	var winner, shareCode, nameA string
	var positionA int
	if err := a.pool.QueryRow(ctx, `
		SELECT CASE mg.result WHEN 'a' THEN ma.tta_name ELSE mb.tta_name END, g.share_code, ma.tta_name,
		       (SELECT st.starting_position FROM seats st WHERE st.game_id = g.game_id AND st.seat = 1)
		FROM blitz_match_games mg JOIN games g USING (game_id) JOIN blitz_matches bm USING (match_id)
		JOIN blitz_entries xa ON xa.entry_id = bm.entry_a JOIN members ma ON ma.member_id = xa.member_id
		JOIN blitz_entries xb ON xb.entry_id = bm.entry_b JOIN members mb ON mb.member_id = xb.member_id
		WHERE mg.match_id = $1 AND mg.number = 1 AND bm.result IS NOT NULL`, matches[0]).Scan(&winner, &shareCode, &nameA, &positionA); err != nil {
		t.Fatalf("reading the recorded game: %v", err)
	}
	wantA := 1
	if nameA == firstPlayer {
		wantA = 0
	}
	if winner != firstPlayer || shareCode != g.Code || positionA != wantA {
		t.Errorf("recorded: winner %q, share code %q, side A's starting position %d; want %q, %q, %d", winner, shareCode, positionA, firstPlayer, g.Code, wantA)
	}
}

func TestAPlayersReadyLapsesAfterTheReadyWindow(t *testing.T) {
	clock := reportsAt
	_, p, matches, b, _ := cgeGamesFixture(t, &clock)
	ready(t, p, b, "ann", matches[0], reportsAt)
	if ready(t, p, b, "bob", matches[0], reportsAt.Add(6*time.Minute)) {
		t.Errorf("Bob ready 6 minutes after Ann, with a 5-minute window: starting, want waiting")
	}
	if !ready(t, p, b, "ann", matches[0], reportsAt.Add(7*time.Minute)) {
		t.Errorf("Ann ready again a minute after Bob: not starting, want starting")
	}
}

func TestReadyIsRefused(t *testing.T) {
	tests := []struct {
		name   string
		match  int
		before func(t *testing.T, a *AdminStore, p *PlayerStore, matches []int64, b built)
		want   error
	}{
		{name: "games not made on CGE", before: func(t *testing.T, a *AdminStore, _ *PlayerStore, _ []int64, b built) {
			if err := a.SetBlitzGames(context.Background(), b.slug, "2026", DefaultBlitzGames); err != nil {
				t.Fatalf("SetBlitzGames: %v", err)
			}
		}, want: ErrNoBlitzCGEGames},
		{name: "someone else's match", match: 1, want: ErrNotYourMatch},
		{name: "the game is starting", before: func(t *testing.T, _ *AdminStore, p *PlayerStore, matches []int64, b built) {
			ready(t, p, b, "ann", matches[0], reportsAt.Add(-time.Minute))
			ready(t, p, b, "bob", matches[0], reportsAt.Add(-time.Minute))
		}, want: ErrBlitzGameStarted},
		{name: "an organiser decided the match", before: func(t *testing.T, a *AdminStore, _ *PlayerStore, matches []int64, b built) {
			if err := a.RecordBlitzRuling(context.Background(), b.slug, "2026", matches[0], "a", "ruled"); err != nil {
				t.Fatalf("RecordBlitzRuling: %v", err)
			}
		}, want: ErrBlitzGameNotNeeded},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clock := reportsAt
			a, p, matches, b, _ := cgeGamesFixture(t, &clock)
			if tt.before != nil {
				tt.before(t, a, p, matches, b)
			}
			_, err := p.ReadyForBlitzGame(context.Background(), tokenHash(b.n("ann")), b.slug, "2026", matches[tt.match], reportsAt)
			if !errors.Is(err, tt.want) {
				t.Errorf("ReadyForBlitzGame = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestGameTwoOfAMatchSeatsFirstWhoeverWentSecondInGameOne(t *testing.T) {
	tests := []struct {
		name       string
		annsTurn   int
		wantSeated []string
	}{
		{"Ann went first in game 1", 1, []string{"Bob", "Ann"}},
		{"Bob went first in game 1", 2, []string{"Ann", "Bob"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			alone(t) // the games step acts on every due game
			clock := reportsAt
			a, p, matches, b, mock := cgeGamesFixture(t, &clock)
			ctx := context.Background()
			exec(t, db(t), "agreeing best of 3", "UPDATE blitz_matches SET games = 3 WHERE match_id = $1", matches[0])
			game1 := BlitzGame{ShareCode: b.code("G1"), A: finished(50, tt.annsTurn), B: finished(40, 3-tt.annsTurn), Finished: finishedAt}
			if err := a.RecordBlitzGame(ctx, b.slug, "2026", matches[0], 1, game1); err != nil {
				t.Fatalf("RecordBlitzGame(game 1): %v", err)
			}
			ready(t, p, b, "ann", matches[0], reportsAt)
			ready(t, p, b, "bob", matches[0], reportsAt)
			clock = reportsAt.Add(2 * time.Minute)
			if run := runGames(t, a, mock, clock); run.Started != 1 {
				t.Fatalf("games step: %+v, want game 2 started", run)
			}
			g := madeGame(t, mock)
			got := []string{b.plain(g.Players[0].Player.Login), b.plain(g.Players[1].Player.Login)}
			if got[0] != tt.wantSeated[0] || got[1] != tt.wantSeated[1] {
				t.Errorf("game 2's seats = %q, want %q", got, tt.wantSeated)
			}
		})
	}
}

func TestAGameCGERefusesFailsAndItsPlayersCanBeReadyAgain(t *testing.T) {
	alone(t) // the games step acts on every due game
	clock := reportsAt
	a, p, matches, b, mock := cgeGamesFixture(t, &clock)
	mock.BlockPlayer(b.n("Ann"), "player_not_found")
	ready(t, p, b, "ann", matches[0], reportsAt)
	ready(t, p, b, "bob", matches[0], reportsAt)
	clock = reportsAt.Add(2 * time.Minute)
	if run := runGames(t, a, mock, clock); run.Failed != 1 {
		t.Fatalf("games step: %+v, want 1 failed", run)
	}
	if ready(t, p, b, "ann", matches[0], clock) {
		t.Errorf("Ann ready after the failure: starting, want waiting for Bob again")
	}
	var attempt int
	var state string
	if err := a.pool.QueryRow(context.Background(), "SELECT attempt, state FROM blitz_cge_games WHERE match_id = $1 AND number = 1", matches[0]).Scan(&attempt, &state); err != nil {
		t.Fatalf("reading the game: %v", err)
	}
	if attempt != 2 || state != "ready" {
		t.Errorf("the game after the failure: attempt %d, %s; want attempt 2, ready", attempt, state)
	}
}

func TestGameSettingsTheDatabaseRefuses(t *testing.T) {
	tests := []struct {
		name string
		set  BlitzGameSettings
	}{
		{"an unknown speed", BlitzGameSettings{Speed: "asyncLong", CardSet: "mix", Rules: "digital", ReadyMinutes: 5}},
		{"an unknown card set", BlitzGameSettings{Speed: "liveBlitz", CardSet: "mine", Rules: "digital", ReadyMinutes: 5}},
		{"no ready window", BlitzGameSettings{Speed: "liveBlitz", CardSet: "mix", Rules: "digital", ReadyMinutes: 0}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, _, _, b := blitzWithEntrants(t)
			if err := a.SetBlitzGames(context.Background(), b.slug, "2026", tt.set); !errors.Is(err, ErrBadBlitzGameSettings) {
				t.Errorf("SetBlitzGames(%+v) = %v, want ErrBadBlitzGameSettings", tt.set, err)
			}
		})
	}
}

func TestAGameDecidedByHandDuringItsCountdownIsNotMadeOnCGE(t *testing.T) {
	alone(t) // the games step acts on every due game
	clock := reportsAt
	a, p, matches, b, mock := cgeGamesFixture(t, &clock)
	ready(t, p, b, "ann", matches[0], reportsAt)
	ready(t, p, b, "bob", matches[0], reportsAt)
	if err := a.RecordBlitzGame(context.Background(), b.slug, "2026", matches[0], 1, reported(b.code("HAND"))); err != nil {
		t.Fatalf("RecordBlitzGame: %v", err)
	}
	clock = reportsAt.Add(2 * time.Minute)
	if run := runGames(t, a, mock, clock); run.Started != 0 || len(mock.Codes()) != 0 {
		t.Errorf("games step: %+v, CGE's games %q; want none made for a game already recorded", run, mock.Codes())
	}
}

func TestAnOrganisersRulingStandsWhenTheMatchsCGEGameFinishes(t *testing.T) {
	alone(t) // the games step acts on every due game
	clock := reportsAt
	a, p, matches, b, mock := cgeGamesFixture(t, &clock)
	ctx := context.Background()
	ready(t, p, b, "ann", matches[0], reportsAt)
	ready(t, p, b, "bob", matches[0], reportsAt)
	clock = reportsAt.Add(2 * time.Minute)
	runGames(t, a, mock, clock)
	g := madeGame(t, mock)
	if err := a.RecordBlitzRuling(ctx, b.slug, "2026", matches[0], "b", "ruled"); err != nil {
		t.Fatalf("RecordBlitzRuling: %v", err)
	}
	finished, score := "finished", 100
	clock = clock.Add(30 * time.Minute)
	if err := mock.FinishGame(g.Code, []cge.ManagedGamePlayer{
		{Seat: 1, Player: g.Players[0].Player, Result: &finished, Score: &score},
		{Seat: 2, Player: g.Players[1].Player, Result: &finished, Score: new(int)},
	}); err != nil {
		t.Fatalf("FinishGame: %v", err)
	}
	runGames(t, a, mock, clock)
	var result, ruling string
	if err := a.pool.QueryRow(ctx, "SELECT result, ruling FROM blitz_matches WHERE match_id = $1", matches[0]).Scan(&result, &ruling); err != nil {
		t.Fatalf("reading the match: %v", err)
	}
	if result != "b" || ruling != "ruled" {
		t.Errorf("the match after CGE's game finished = %s, ruled %q; want b, ruled \"ruled\"", result, ruling)
	}
}
