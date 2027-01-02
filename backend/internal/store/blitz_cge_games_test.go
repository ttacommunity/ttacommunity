//go:build integration

package store

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"ttacommunity/backend/internal/cge"
)

// cgeGamesFixture is blitzPlayers's round one and a mock CGE on clock whose codes are the test's own.
func cgeGamesFixture(t *testing.T, clock *time.Time) (*AdminStore, *PlayerStore, []int64, built, *cge.MockClient) {
	t.Helper()
	a, p, _, _, matches, b := blitzPlayers(t)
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
	clock := playersAt
	a, p, matches, b, mock := cgeGamesFixture(t, &clock)
	ctx := context.Background()
	if ready(t, p, b, "ann", matches[0], playersAt) {
		t.Fatalf("Ann alone ready: starting, want waiting for Bob")
	}
	if !ready(t, p, b, "bob", matches[0], playersAt.Add(2*time.Minute)) {
		t.Fatalf("Bob ready two minutes later: not starting, want starting")
	}
	clock = playersAt.Add(2*time.Minute + 50*time.Second)
	if run := runGames(t, a, mock, clock); run.Started != 0 || len(mock.Codes()) != 0 {
		t.Errorf("50 seconds into the countdown: %+v, CGE's games %q; want none made yet", run, mock.Codes())
	}
	clock = playersAt.Add(3*time.Minute + time.Second)
	if run := runGames(t, a, mock, clock); run.Started != 1 {
		t.Fatalf("after the countdown: %+v, want 1 started", run)
	}
	g := madeGame(t, mock)
	if g.State != "running" || len(g.Players) != 2 {
		t.Fatalf("CGE's game = %+v, want a running game of two", g)
	}
	if s := g.Settings; s.Speed != "superBlitz" || s.CardSet != "mix" || s.Rules != "digital" || s.CustomReserveSeconds != nil {
		t.Errorf("CGE's game settings = %+v, want Pulse's: superBlitz, mix, digital, the speed's own reserve", s)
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
	clock := playersAt
	_, p, matches, b, _ := cgeGamesFixture(t, &clock)
	ready(t, p, b, "ann", matches[0], playersAt)
	if ready(t, p, b, "bob", matches[0], playersAt.Add(6*time.Minute)) {
		t.Errorf("Bob ready 6 minutes after Ann, with a 5-minute window: starting, want waiting")
	}
	if !ready(t, p, b, "ann", matches[0], playersAt.Add(7*time.Minute)) {
		t.Errorf("Ann ready again a minute after Bob: not starting, want starting")
	}
}

func TestReadyIsRefused(t *testing.T) {
	tests := []struct {
		name    string
		token   string
		edition string
		match   int // index into the round's matches; -1 for one that does not exist
		before  func(t *testing.T, a *AdminStore, p *PlayerStore, matches []int64, b built)
		want    error
	}{
		{name: "signed out", token: "nobody", want: ErrNoSession},
		{name: "not linked", token: "cy", before: func(t *testing.T, _ *AdminStore, p *PlayerStore, _ []int64, b built) {
			addSignedIn(t, p.pool, discordID(b.id("100000000000000009"), b.n("cy"), b.n("Cy")), b.n("cy"))
		}, want: ErrNotLinked},
		{name: "banned", before: func(t *testing.T, a *AdminStore, _ *PlayerStore, _ []int64, b built) {
			if _, err := a.pool.Exec(context.Background(), "UPDATE members SET banned = true, banned_at = now(), ban_reason = 'cheating' WHERE tta_name = $1", b.n("Ann")); err != nil {
				t.Fatalf("banning Ann: %v", err)
			}
		}, want: ErrMemberBanned},
		{name: "another edition", edition: "2025", want: ErrNoBlitzEdition},
		{name: "no such match", match: -1, want: ErrNoBlitzMatch},
		{name: "the next round is paired", before: func(t *testing.T, a *AdminStore, _ *PlayerStore, matches []int64, b built) {
			for _, m := range matches {
				if err := a.RecordBlitzRuling(context.Background(), b.slug, "2026", m, "a", "ruled"); err != nil {
					t.Fatalf("RecordBlitzRuling: %v", err)
				}
			}
			if _, err := a.AddBlitzRound(context.Background(), b.slug, "2026", BlitzRound{Method: "dutch", Order: "rating", Seed: 8}); err != nil {
				t.Fatalf("AddBlitzRound(2): %v", err)
			}
		}, want: ErrBlitzRoundClosed},
		{name: "someone else's match", match: 1, want: ErrNotYourMatch},
		{name: "the game is starting", before: func(t *testing.T, _ *AdminStore, p *PlayerStore, matches []int64, b built) {
			ready(t, p, b, "ann", matches[0], playersAt.Add(-time.Minute))
			ready(t, p, b, "bob", matches[0], playersAt.Add(-time.Minute))
		}, want: ErrBlitzGameStarted},
		{name: "an organiser decided the match", before: func(t *testing.T, a *AdminStore, _ *PlayerStore, matches []int64, b built) {
			if err := a.RecordBlitzRuling(context.Background(), b.slug, "2026", matches[0], "a", "ruled"); err != nil {
				t.Fatalf("RecordBlitzRuling: %v", err)
			}
		}, want: ErrBlitzGameNotNeeded},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clock := playersAt
			a, p, matches, b, _ := cgeGamesFixture(t, &clock)
			if tt.before != nil {
				tt.before(t, a, p, matches, b)
			}
			token, edition, match := b.n("ann"), "2026", int64(-1)
			if tt.token != "" {
				token = b.n(tt.token)
			}
			if tt.edition != "" {
				edition = tt.edition
			}
			if tt.match >= 0 {
				match = matches[tt.match]
			}
			_, err := p.ReadyForBlitzGame(context.Background(), tokenHash(token), b.slug, edition, match, playersAt)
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
			clock := playersAt
			a, p, matches, b, mock := cgeGamesFixture(t, &clock)
			ctx := context.Background()
			exec(t, db(t), "agreeing best of 3", "UPDATE blitz_matches SET games = 3 WHERE match_id = $1", matches[0])
			game1 := BlitzGame{ShareCode: b.code("G1"), A: finished(50, tt.annsTurn), B: finished(40, 3-tt.annsTurn), Finished: finishedAt}
			if err := a.RecordBlitzGame(ctx, b.slug, "2026", matches[0], 1, game1); err != nil {
				t.Fatalf("RecordBlitzGame(game 1): %v", err)
			}
			ready(t, p, b, "ann", matches[0], playersAt)
			ready(t, p, b, "bob", matches[0], playersAt)
			clock = playersAt.Add(2 * time.Minute)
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
	clock := playersAt
	a, p, matches, b, mock := cgeGamesFixture(t, &clock)
	mock.BlockPlayer(b.n("Ann"), "player_not_found")
	ready(t, p, b, "ann", matches[0], playersAt)
	ready(t, p, b, "bob", matches[0], playersAt)
	clock = playersAt.Add(2 * time.Minute)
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

func TestAGameDecidedByHandDuringItsCountdownIsNotMadeOnCGE(t *testing.T) {
	alone(t) // the games step acts on every due game
	clock := playersAt
	a, p, matches, b, mock := cgeGamesFixture(t, &clock)
	ready(t, p, b, "ann", matches[0], playersAt)
	ready(t, p, b, "bob", matches[0], playersAt)
	if err := a.RecordBlitzGame(context.Background(), b.slug, "2026", matches[0], 1, aGame(b.code("HAND"))); err != nil {
		t.Fatalf("RecordBlitzGame: %v", err)
	}
	clock = playersAt.Add(2 * time.Minute)
	if run := runGames(t, a, mock, clock); run.Started != 0 || len(mock.Codes()) != 0 {
		t.Errorf("games step: %+v, CGE's games %q; want none made for a game already recorded", run, mock.Codes())
	}
}

func TestAnOrganisersRulingStandsWhenTheMatchsCGEGameFinishes(t *testing.T) {
	alone(t) // the games step acts on every due game
	clock := playersAt
	a, p, matches, b, mock := cgeGamesFixture(t, &clock)
	ctx := context.Background()
	ready(t, p, b, "ann", matches[0], playersAt)
	ready(t, p, b, "bob", matches[0], playersAt)
	clock = playersAt.Add(2 * time.Minute)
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

func TestTheSiteSeesAReadyUntilItLapsesAndWhenTheGameStarts(t *testing.T) {
	clock := playersAt
	a, p, matches, b, _ := cgeGamesFixture(t, &clock)
	reader := NewRatingsReader(asRole(t, a.pool.(*pgxpool.Pool), "ratings_read"))
	ctx := context.Background()
	read := func(at time.Time) *BlitzCGEGame {
		t.Helper()
		g, err := reader.BlitzCGEGame(ctx, matches[0], at)
		if err != nil {
			t.Fatalf("BlitzCGEGame: %v", err)
		}
		return g
	}
	if g := read(playersAt); g != nil {
		t.Fatalf("before anyone is ready: %+v, want none", g)
	}
	ready(t, p, b, "ann", matches[0], playersAt)
	if g := read(playersAt.Add(2 * time.Minute)); g == nil || g.ReadyUntilA == nil || !g.ReadyUntilA.Equal(playersAt.Add(5*time.Minute)) || g.ReadyUntilB != nil {
		t.Errorf("two minutes after Ann's ready: %+v, want Ann ready until %v and Bob not", g, playersAt.Add(5*time.Minute))
	}
	if g := read(playersAt.Add(6 * time.Minute)); g == nil || g.ReadyUntilA != nil || g.State != "ready" {
		t.Errorf("after Ann's ready lapsed: %+v, want game 1 ready with nobody's ready shown", g)
	}
	ready(t, p, b, "ann", matches[0], playersAt.Add(7*time.Minute))
	ready(t, p, b, "bob", matches[0], playersAt.Add(8*time.Minute))
	if g := read(playersAt.Add(8 * time.Minute)); g == nil || g.State != "counting" || g.StartsAt == nil || !g.StartsAt.Equal(playersAt.Add(9*time.Minute)) {
		t.Errorf("both ready: %+v, want counting to %v", g, playersAt.Add(9*time.Minute))
	}
}

func TestTheOrganisersHearOfEachGameCGERecords(t *testing.T) {
	alone(t) // the games step acts on every due game, and the outbox sends every due notification
	clock := playersAt
	a, p, matches, b, mock := cgeGamesFixture(t, &clock)
	admin := NewAdminStore(asAdminLogin(t, a.pool.(*pgxpool.Pool)))
	endpoint(t, admin, "Organisers", 1, "blitz_report")
	ready(t, p, b, "ann", matches[0], playersAt)
	ready(t, p, b, "bob", matches[0], playersAt)
	clock = playersAt.Add(time.Minute + time.Second)
	runGames(t, a, mock, clock)
	g := madeGame(t, mock)
	finished, resigned, score := "finished", "resigned", 120
	if err := mock.FinishGame(g.Code, []cge.ManagedGamePlayer{
		{Seat: 1, Player: g.Players[0].Player, Result: &finished, Score: &score},
		{Seat: 2, Player: g.Players[1].Player, Result: &resigned},
	}); err != nil {
		t.Fatalf("FinishGame: %v", err)
	}
	clock = clock.Add(30 * time.Minute)
	if run := runGames(t, a, mock, clock); run.Recorded != 1 {
		t.Fatalf("after CGE's game finished: %+v, want 1 recorded", run)
	}
	winner := "a"
	if g.Players[0].Player.Login == b.n("bob") {
		winner = "b"
	}
	want := []string{fmt.Sprintf(`blitz_report us_open/2026 "US Open" round=1 Ann v Bob result=%s`, winner)}
	if got := sent(t, admin, clock); !slices.Equal(got, want) {
		t.Errorf("sent = %q, want %q", got, want)
	}
}

func TestThePlayersWhoChoseAlertsAreToldOnceWhenTheirGameIsStarting(t *testing.T) {
	alone(t) // the claim takes every game counting down
	clock := playersAt
	a, p, matches, b, _ := cgeGamesFixture(t, &clock)
	ctx := context.Background()
	var annID, bobID int64
	if err := a.pool.QueryRow(ctx, `SELECT xa.member_id, xb.member_id FROM blitz_matches bm JOIN blitz_entries xa ON xa.entry_id = bm.entry_a
		JOIN blitz_entries xb ON xb.entry_id = bm.entry_b WHERE bm.match_id = $1`, matches[0]).Scan(&annID, &bobID); err != nil {
		t.Fatalf("reading the match's members: %v", err)
	}
	if _, err := db(t).Exec(ctx, "UPDATE accounts SET blitz_push = true, language = 'fr' WHERE member_id = $1", annID); err != nil {
		t.Fatalf("Ann's preferences: %v", err)
	}
	if _, err := a.pool.Exec(ctx, "INSERT INTO push_subscriptions (member_id, endpoint, p256dh, auth) VALUES ($1, $2, 'key', 'auth')",
		annID, "https://push.example.test/"+b.n("ann")); err != nil {
		t.Fatalf("Ann's device: %v", err)
	}
	claim := func(at time.Time) []BlitzAlert {
		t.Helper()
		alerts, err := a.ClaimBlitzStartingAlerts(ctx, at)
		if err != nil {
			t.Fatalf("ClaimBlitzStartingAlerts: %v", err)
		}
		return alerts
	}
	ready(t, p, b, "ann", matches[0], playersAt)
	if got := claim(playersAt); len(got) != 0 {
		t.Errorf("Ann alone ready: told %+v, want nobody", got)
	}
	ready(t, p, b, "bob", matches[0], playersAt.Add(time.Minute))
	got := claim(playersAt.Add(time.Minute))
	if len(got) != 1 || got[0].MemberID != annID || len(got[0].PushTargets) != 1 || got[0].Round != 1 || got[0].Slug != b.slug || got[0].Edition != "2026" {
		t.Errorf("both ready: told %+v, want Ann alone, on her device, of round 1 of %s 2026", got, b.slug)
	}
	if len(got) == 1 && got[0].Language != "fr" {
		t.Errorf("Ann is told in %q, want fr, her account's language", got[0].Language)
	}
	if got := claim(playersAt.Add(time.Minute + 10*time.Second)); len(got) != 0 {
		t.Errorf("told again: %+v, want nobody", got)
	}
}

func TestAPlayerWhoChoseAlertsIsToldOnceWhenTheirOpponentIsReady(t *testing.T) {
	alone(t) // the claim takes every game with one player ready
	clock := playersAt
	a, p, matches, b, _ := cgeGamesFixture(t, &clock)
	ctx := context.Background()
	var annID int64
	if err := a.pool.QueryRow(ctx, `SELECT xa.member_id FROM blitz_matches bm JOIN blitz_entries xa ON xa.entry_id = bm.entry_a
		WHERE bm.match_id = $1`, matches[0]).Scan(&annID); err != nil {
		t.Fatalf("reading Ann's member: %v", err)
	}
	if _, err := a.pool.Exec(ctx, "UPDATE accounts SET blitz_push = true WHERE member_id = $1", annID); err != nil {
		t.Fatalf("Ann's preferences: %v", err)
	}
	if _, err := a.pool.Exec(ctx, "INSERT INTO push_subscriptions (member_id, endpoint, p256dh, auth) VALUES ($1, $2, 'key', 'auth')",
		annID, "https://push.example.test/"+b.n("ann")); err != nil {
		t.Fatalf("Ann's device: %v", err)
	}
	claim := func(at time.Time) []BlitzAlert {
		t.Helper()
		alerts, err := a.ClaimBlitzReadyAlerts(ctx, at)
		if err != nil {
			t.Fatalf("ClaimBlitzReadyAlerts: %v", err)
		}
		return alerts
	}
	ready(t, p, b, "bob", matches[0], playersAt)
	got := claim(playersAt)
	if len(got) != 1 || got[0].MemberID != annID || got[0].Opponent != b.n("Bob") || len(got[0].PushTargets) != 1 || got[0].Minutes != 5 {
		t.Errorf("Bob ready: told %+v, want Ann, on her device, that %s is ready for 5 minutes", got, b.n("Bob"))
	}
	ready(t, p, b, "bob", matches[0], playersAt.Add(time.Minute))
	if got := claim(playersAt.Add(time.Minute)); len(got) != 0 {
		t.Errorf("Bob ready again inside his window: told %+v, want nobody", got)
	}
	ready(t, p, b, "bob", matches[0], playersAt.Add(10*time.Minute))
	if got := claim(playersAt.Add(10 * time.Minute)); len(got) != 1 {
		t.Errorf("Bob ready again after his window lapsed: told %+v, want Ann", got)
	}
	ready(t, p, b, "ann", matches[0], playersAt.Add(11*time.Minute))
	if got := claim(playersAt.Add(11 * time.Minute)); len(got) != 0 {
		t.Errorf("both ready: told %+v, want nobody", got)
	}
}

func TestAMatchAnOrganiserResetsIsPlayedAgainAsANewGameOnCGE(t *testing.T) {
	alone(t) // the games step acts on every due game
	clock := playersAt
	a, p, matches, b, mock := cgeGamesFixture(t, &clock)
	ctx := context.Background()
	ready(t, p, b, "ann", matches[0], playersAt)
	ready(t, p, b, "bob", matches[0], playersAt)
	clock = playersAt.Add(time.Minute + time.Second)
	runGames(t, a, mock, clock)
	first := madeGame(t, mock)
	finished, score := "finished", 120
	if err := mock.FinishGame(first.Code, []cge.ManagedGamePlayer{
		{Seat: 1, Player: first.Players[0].Player, Result: &finished, Score: &score},
		{Seat: 2, Player: first.Players[1].Player, Result: &finished, Score: &score},
	}); err != nil {
		t.Fatalf("FinishGame: %v", err)
	}
	clock = clock.Add(30 * time.Minute)
	if run := runGames(t, a, mock, clock); run.Recorded != 1 {
		t.Fatalf("after CGE's game finished: %+v, want 1 recorded", run)
	}
	if err := a.ResetBlitzResult(ctx, b.slug, "2026", matches[0]); err != nil {
		t.Fatalf("ResetBlitzResult: %v", err)
	}
	starting, err := p.ReadyForBlitzGame(ctx, tokenHash(b.n("ann")), b.slug, "2026", matches[0], clock)
	if err != nil {
		t.Fatalf("Ann ready after the reset: %v, want ready", err)
	}
	if starting || !ready(t, p, b, "bob", matches[0], clock) {
		t.Fatalf("after the reset, both ready: not starting, want starting")
	}
	clock = clock.Add(time.Minute + time.Second)
	if run := runGames(t, a, mock, clock); run.Started != 1 || len(mock.Codes()) != 2 {
		t.Errorf("after the countdown: %+v, CGE's games %q; want a second game started", run, mock.Codes())
	}
}

func TestAGameTheDatabaseRefusesLeavesTheOtherGamesToStart(t *testing.T) {
	alone(t) // the games step acts on every due game
	clock := playersAt
	a, p, matches, b, mock := cgeGamesFixture(t, &clock)
	ctx := context.Background()
	ready(t, p, b, "ann", matches[0], playersAt)
	ready(t, p, b, "bob", matches[0], playersAt)
	// Another game holds the code CGE gives Ann v Bob's, so recording it fails; Cy v Dee's is due after it.
	if _, err := a.pool.Exec(ctx, `INSERT INTO blitz_cge_games (match_id, number, state, starts_at, code, first) VALUES
		($1, 3, 'failed', $2, $3, 'a'), ($1, 1, 'counting', $4, NULL, NULL)`,
		matches[1], playersAt, b.code("C")+"MOCK0001", playersAt.Add(time.Minute+time.Second)); err != nil {
		t.Fatalf("Cy v Dee's games: %v", err)
	}
	clock = playersAt.Add(2 * time.Minute)
	run, err := a.RunBlitzGames(ctx, mock, clock, rand.New(rand.NewPCG(1, 2)))
	if err != nil || run.Started != 1 {
		t.Fatalf("RunBlitzGames = %+v, %v; want Cy v Dee's game started", run, err)
	}
	var state string
	if err := a.pool.QueryRow(ctx, "SELECT state FROM blitz_cge_games WHERE match_id = $1 AND number = 1", matches[1]).Scan(&state); err != nil || state != "running" {
		t.Errorf("Cy v Dee's game: %q, %v; want running", state, err)
	}
}

func TestTheSiteShowsAMatchsGameWhileItStartsAndIsPlayed(t *testing.T) {
	alone(t) // the games step acts on every due game
	clock := playersAt
	a, p, matches, b, mock := cgeGamesFixture(t, &clock)
	reader := NewRatingsReader(asRole(t, a.pool.(*pgxpool.Pool), "ratings_read"))
	live := func() *BlitzLiveGame {
		t.Helper()
		ed, err := reader.BlitzEdition(context.Background(), b.slug, "2026")
		if err != nil {
			t.Fatalf("BlitzEdition: %v", err)
		}
		for _, m := range ed.Rounds[0].Matches {
			if m.ID == matches[0] {
				return m.Live
			}
		}
		t.Fatalf("the edition has no match %d", matches[0])
		return nil
	}
	ready(t, p, b, "ann", matches[0], playersAt)
	if g := live(); g != nil {
		t.Errorf("Ann alone ready: %+v, want nothing shown", g)
	}
	ready(t, p, b, "bob", matches[0], playersAt)
	if g := live(); g == nil || g.State != "counting" {
		t.Errorf("both ready: %+v, want counting", g)
	}
	clock = playersAt.Add(time.Minute + time.Second)
	runGames(t, a, mock, clock)
	made := madeGame(t, mock)
	if g := live(); g == nil || g.State != "running" || g.Number != 1 {
		t.Errorf("being played: %+v, want game 1 running", g)
	}
	finished, score := "finished", 120
	if err := mock.FinishGame(made.Code, []cge.ManagedGamePlayer{
		{Seat: 1, Player: made.Players[0].Player, Result: &finished, Score: &score},
		{Seat: 2, Player: made.Players[1].Player, Result: &finished, Score: &score},
	}); err != nil {
		t.Fatalf("FinishGame: %v", err)
	}
	runGames(t, a, mock, clock.Add(30*time.Minute))
	if g := live(); g != nil {
		t.Errorf("recorded: %+v, want nothing shown", g)
	}
}

func TestTheOrganisersHearOfEachGameThatFailsAndWhy(t *testing.T) {
	tests := []struct {
		name string
		// before is done before both players say they are ready, prepare after.
		before, prepare func(t *testing.T, a *AdminStore, mock *cge.MockClient, b built, match int64)
		runAt           time.Duration
		want            []string
	}{
		{"CGE refuses it", nil, func(_ *testing.T, _ *AdminStore, mock *cge.MockClient, b built, _ int64) {
			mock.BlockPlayer(b.n("Ann"), "player_not_found")
		}, 2 * time.Minute, []string{`blitz_game_failed us_open/2026 "US Open" round=1 Ann v Bob game=0 failure=refused`}},
		{"not made within five minutes of its start", nil, nil,
			time.Minute + blitzStartLimit + time.Second, []string{`blitz_game_failed us_open/2026 "US Open" round=1 Ann v Bob game=0 failure=late`}},
		{"game 2 of a best of 3, refused", func(t *testing.T, a *AdminStore, mock *cge.MockClient, b built, match int64) {
			exec(t, db(t), "agreeing best of 3", "UPDATE blitz_matches SET games = 3 WHERE match_id = $1", match)
			game1 := BlitzGame{ShareCode: b.code("G1"), A: finished(50, 1), B: finished(40, 2), Finished: finishedAt}
			if err := a.RecordBlitzGame(context.Background(), b.slug, "2026", match, 1, game1); err != nil {
				t.Fatalf("RecordBlitzGame(game 1): %v", err)
			}
			mock.BlockPlayer(b.n("Ann"), "player_not_found")
		}, nil, 2 * time.Minute, []string{`blitz_game_failed us_open/2026 "US Open" round=1 Ann v Bob game=2 failure=refused`}},
		{"no longer needed, decided by hand", nil, func(t *testing.T, a *AdminStore, _ *cge.MockClient, b built, match int64) {
			if err := a.RecordBlitzGame(context.Background(), b.slug, "2026", match, 1, aGame(b.code("HAND"))); err != nil {
				t.Fatalf("RecordBlitzGame: %v", err)
			}
		}, 2 * time.Minute, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			alone(t) // the games step acts on every due game, and the outbox sends every due notification
			clock := playersAt
			a, p, matches, b, mock := cgeGamesFixture(t, &clock)
			admin := NewAdminStore(asAdminLogin(t, a.pool.(*pgxpool.Pool)))
			endpoint(t, admin, "Organisers", 1, "blitz_game_failed")
			if tt.before != nil {
				tt.before(t, a, mock, b, matches[0])
			}
			ready(t, p, b, "ann", matches[0], playersAt)
			ready(t, p, b, "bob", matches[0], playersAt)
			if tt.prepare != nil {
				tt.prepare(t, a, mock, b, matches[0])
			}
			clock = playersAt.Add(tt.runAt)
			if run := runGames(t, a, mock, clock); run.Failed != 1 {
				t.Fatalf("games step: %+v, want the game marked failed", run)
			}
			got := sent(t, admin, clock)
			if !slices.Equal(got, tt.want) {
				t.Errorf("sent = %q, want %q", got, tt.want)
			}
			if again := sent(t, admin, clock.Add(time.Hour)); len(again) != 0 {
				t.Errorf("sent again = %q, want each failure posted once", again)
			}
		})
	}
}
