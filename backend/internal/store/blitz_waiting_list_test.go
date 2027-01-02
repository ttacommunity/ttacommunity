//go:build integration

package store

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

// cgePlayer signs name in as token by Discord, links the account to the member name (made when there is none) and
// gives it a CGE sign-in, as a player who may enter.
func cgePlayer(t *testing.T, a *AdminStore, p *PlayerStore, b built, name, discord string) string {
	t.Helper()
	token := b.n(name + "-token")
	approved(t, a, p, addSignedIn(t, p.pool, discordID(b.id(discord), token, b.n(name)), token), b.n(name))
	signsInWithCGE(t, db(t), b.n(name))
	return token
}

// limitSignUps opens us_open 2026's sign-ups at signInAt with no closing time and a limit of players.
func limitSignUps(t *testing.T, b built, a *AdminStore, players int) {
	t.Helper()
	if err := a.SetSignUps(context.Background(), b.slug, "2026", SignUps{Open: true, Limit: &players}, signInAt); err != nil {
		t.Fatalf("SetSignUps(limit %d): %v", players, err)
	}
}

// signUpAs signs the player of token up at signUpAt, failing the test on an error, and returns the answer.
func signUpAs(t *testing.T, p *PlayerStore, b built, token string) string {
	t.Helper()
	got, err := p.SignUp(context.Background(), tokenHash(token), b.slug, "2026", "", signUpAt)
	if err != nil {
		t.Fatalf("SignUp(%s): %v", token, err)
	}
	return got
}

// waitingNames is us_open 2026's waiting list as admin reads it, by name in order.
func waitingNames(t *testing.T, b built, a *AdminStore) []string {
	t.Helper()
	list, err := a.WaitingList(context.Background(), b.slug, "2026")
	if err != nil {
		t.Fatalf("WaitingList: %v", err)
	}
	var names []string
	for _, w := range list {
		names = append(names, b.plain(w.Name))
	}
	return names
}

func TestNobodyEntersWithoutACGESignIn(t *testing.T) {
	t.Parallel()
	t.Run("a player signing up", func(t *testing.T) {
		a, p, reader, _, b := signUpsFixture(t)
		openSignUps(t, b, a, nil)
		token := b.n("ivy-token")
		approved(t, a, p, addSignedIn(t, p.pool, discordID(b.id("100000000000000007"), token, b.n("Ivy")), token), b.n("Ivy"))
		if _, err := p.SignUp(context.Background(), tokenHash(token), b.slug, "2026", "", signUpAt); !errors.Is(err, ErrNoCGESignIn) {
			t.Errorf("SignUp without a CGE sign-in = %v, want %v", err, ErrNoCGESignIn)
		}
		if entered(t, b, reader, b.n("Ivy")) {
			t.Errorf("Ivy is entered without a CGE sign-in, want not")
		}
	})

	t.Run("an unlinked player giving a name", func(t *testing.T) {
		a, p, _, _, b := signUpsFixture(t)
		openSignUps(t, b, a, nil)
		token := b.n("newcomer-token")
		addSignedIn(t, p.pool, discordID(b.id("100000000000000009"), token, b.n("Newcomer")), token)
		if _, err := p.SignUp(context.Background(), tokenHash(token), b.slug, "2026", b.n("Newcomer"), signUpAt); !errors.Is(err, ErrNoCGESignIn) {
			t.Errorf("SignUp without a CGE sign-in = %v, want %v", err, ErrNoCGESignIn)
		}
	})

	t.Run("an admin adding them", func(t *testing.T) {
		a, _, _, _, b := signUpsFixture(t)
		_, err := a.AddBlitzEntrants(context.Background(), b.slug, "2026", []BlitzEntrant{{Name: b.n("Eve")}, {Name: b.n("Ivy"), Zone: "UTC"}})
		var refused *BlitzNoCGEError
		if !errors.As(err, &refused) || !errors.Is(err, ErrNoCGESignIn) {
			t.Fatalf("AddBlitzEntrants(Eve with a CGE sign-in, Ivy new) = %v, want a *BlitzNoCGEError", err)
		}
		if got := len(refused.Names); got != 1 || b.plain(refused.Names[0]) != "Ivy" {
			t.Errorf("refused names = %q, want [Ivy]", refused.Names)
		}
	})
}

func TestOnceTheLimitIsReachedSignUpsJoinTheWaitingList(t *testing.T) {
	t.Parallel()
	t.Run("once the limit is reached sign-ups join the waiting list", func(t *testing.T) {
		a, p, reader, _, b := signUpsFixture(t)
		ctx := context.Background()
		limitSignUps(t, b, a, 5)
		ivy := cgePlayer(t, a, p, b, "Ivy", "100000000000000007")
		zed := cgePlayer(t, a, p, b, "Zed", "100000000000000008")
		if got, err := p.SignUp(ctx, tokenHash(b.n("uma")), b.slug, "2026", b.n("Uma"), signUpAt); err != nil || got != "pending" {
			t.Fatalf("SignUp(Uma, unlinked) = %q, %v; want pending", got, err)
		}
		for _, s := range []struct{ token, want string }{{b.n("eve"), "entered"}, {ivy, "waiting"}, {zed, "waiting"}, {ivy, "waiting"}} {
			if got := signUpAs(t, p, b, s.token); got != s.want {
				t.Errorf("SignUp(%s) = %q, want %q", b.plain(s.token), got, s.want)
			}
		}
		if !entered(t, b, reader, b.n("Eve")) || entered(t, b, reader, b.n("Ivy")) {
			t.Errorf("entered: Eve %v, Ivy %v; want Eve only, the fifth player", entered(t, b, reader, b.n("Eve")), entered(t, b, reader, b.n("Ivy")))
		}
		if got, want := waitingNames(t, b, a), []string{"Ivy", "Zed"}; !slices.Equal(got, want) {
			t.Errorf("waiting list = %q, want %q", got, want)
		}
		if place, ok, err := p.MyWaitingPlace(ctx, tokenHash(zed), b.slug, "2026", signUpAt); err != nil || !ok || place != 2 {
			t.Errorf("MyWaitingPlace(Zed) = %d, %v, %v; want 2", place, ok, err)
		}
		state, err := a.SignUpsOf(ctx, b.slug, "2026")
		if err != nil || state.WaitingList != 2 || state.Waiting != 1 {
			t.Errorf("SignUpsOf = %+v, %v; want 2 on the waiting list, 1 waiting for a link", state, err)
		}
	})
}

func TestAPlaceGivenUpBeforeRoundOneGoesToTheFirstWaitingPlayer(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		giveUp  func(t *testing.T, a *AdminStore, p *PlayerStore, b built, ids []int64)
		leaving string
	}{
		{"a player withdrawing", func(t *testing.T, _ *AdminStore, p *PlayerStore, b built, _ []int64) {
			if err := p.WithdrawSignUp(context.Background(), tokenHash(b.n("eve")), b.slug, "2026", signUpAt); err != nil {
				t.Fatalf("WithdrawSignUp(Eve): %v", err)
			}
		}, "Eve"},
		{"an admin removing an entrant", func(t *testing.T, a *AdminStore, _ *PlayerStore, b built, ids []int64) {
			if err := a.RemoveBlitzEntrant(context.Background(), b.slug, "2026", ids[0], signUpAt); err != nil {
				t.Fatalf("RemoveBlitzEntrant(Ann): %v", err)
			}
		}, "Ann"},
		{"the limit raised", func(t *testing.T, a *AdminStore, _ *PlayerStore, b built, _ []int64) { limitSignUps(t, b, a, 6) }, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, p, reader, ids, b := signUpsFixture(t)
			limitSignUps(t, b, a, 5)
			ivy := cgePlayer(t, a, p, b, "Ivy", "100000000000000007")
			zed := cgePlayer(t, a, p, b, "Zed", "100000000000000008")
			for _, token := range []string{b.n("eve"), ivy, zed} {
				signUpAs(t, p, b, token)
			}
			tt.giveUp(t, a, p, b, ids)
			if !entered(t, b, reader, b.n("Ivy")) {
				t.Errorf("Ivy, first on the waiting list, is not entered")
			}
			if tt.leaving != "" && entered(t, b, reader, b.n(tt.leaving)) {
				t.Errorf("%s is still entered", tt.leaving)
			}
			if got, want := waitingNames(t, b, a), []string{"Zed"}; !slices.Equal(got, want) {
				t.Errorf("waiting list = %q, want %q", got, want)
			}
		})
	}
}

func TestTheWaitingListTakesPlayersUntilThreeDaysBeforeRoundOnesDeadline(t *testing.T) {
	t.Parallel()
	days := func(n int) *time.Time { return new(signUpAt.Add(time.Duration(n) * 24 * time.Hour)) }
	tests := []struct {
		name     string
		limit    bool
		round1   bool
		deadline *time.Time
		round2   bool
		want     error
	}{
		{"round 1 not paired", true, false, nil, false, nil},
		{"round 1's deadline four days away", true, true, days(4), false, nil},
		{"round 1's deadline two days away", true, true, days(2), false, ErrSignUpsClosed},
		{"round 1 without a deadline", true, true, nil, false, nil},
		{"round 2 paired", true, true, nil, true, ErrSignUpsClosed},
		{"no limit: no waiting list", false, true, nil, false, ErrSignUpsClosed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, p, _, ids, b := signUpsFixture(t)
			ctx := context.Background()
			if tt.limit {
				limitSignUps(t, b, a, 4)
			} else {
				openSignUps(t, b, a, nil)
			}
			if tt.round1 {
				pairRoundOne(t, b, a, ids)
			}
			if tt.deadline != nil {
				exec(t, db(t), "setting round 1's deadline", "UPDATE blitz_rounds SET deadline = $2, deadline_zone = 'UTC' WHERE tournament_id = $1 AND number = 1",
					usOpen2026(t, b, a), tt.deadline)
			}
			if tt.round2 {
				exec(t, db(t), "adding round 2", "INSERT INTO blitz_rounds (tournament_id, number, method, pairing_order, seed) VALUES ($1, 2, 'dutch', 'rating', 7)",
					usOpen2026(t, b, a))
			}
			got, err := p.SignUp(ctx, tokenHash(b.n("eve")), b.slug, "2026", "", signUpAt)
			if !errors.Is(err, tt.want) {
				t.Fatalf("SignUp = %q, %v; want %v", got, err, tt.want)
			}
			if tt.want == nil && got != "waiting" {
				t.Errorf("SignUp = %q, want waiting", got)
			}
		})
	}
}

func TestASwapPutsAWaitingPlayerInAnEntrantsRoundOneMatch(t *testing.T) {
	t.Parallel()
	t.Run("a swap puts a waiting player in an entrant's round 1 match", func(t *testing.T) {
		a, p, reader, ids, b := signUpsFixture(t)
		ctx := context.Background()
		limitSignUps(t, b, a, 4)
		ivy := cgePlayer(t, a, p, b, "Ivy", "100000000000000007")
		signUpAs(t, p, b, ivy)
		pairRoundOne(t, b, a, ids)
		list, err := a.WaitingList(ctx, b.slug, "2026")
		if err != nil || len(list) != 1 {
			t.Fatalf("WaitingList = %+v, %v; want Ivy", list, err)
		}
		before, err := a.BlitzEdition(ctx, b.slug, "2026")
		if err != nil {
			t.Fatalf("BlitzEdition: %v", err)
		}
		proposeTime(t, before.Rounds[0].Matches[0].ID, ids[1])
		if err := a.SwapInWaiting(ctx, b.slug, "2026", ids[0], list[0].MemberID, signUpAt); err != nil {
			t.Fatalf("SwapInWaiting(Ann out, Ivy in): %v", err)
		}
		ed, err := a.BlitzEdition(ctx, b.slug, "2026")
		if err != nil {
			t.Fatalf("BlitzEdition: %v", err)
		}
		name := map[int64]string{}
		for _, e := range ed.Entrants {
			name[e.ID] = b.plain(e.Name)
		}
		m := ed.Rounds[0].Matches[0]
		if got := name[m.A] + " v " + name[*m.B]; got != "Ivy v "+b.plain(b.n("Bob")) {
			t.Errorf("round 1's first match = %q, want Ivy v Bob", got)
		}
		if m.Time != nil {
			t.Errorf("the time Bob proposed to Ann = %+v after Ivy took Ann's place, want none", m.Time)
		}
		if entered(t, b, reader, b.n("Ann")) {
			t.Errorf("Ann is still entered after being swapped out")
		}
		if got := waitingNames(t, b, a); len(got) != 0 {
			t.Errorf("waiting list = %q, want none", got)
		}
	})
}

func TestASwapIsRefusedWhenItShouldNotHappen(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setUp func(t *testing.T, a *AdminStore, b built, ids []int64)
		out   int
		want  error
	}{
		{"before round 1 is paired", func(*testing.T, *AdminStore, built, []int64) {}, 0, ErrSwapsClosed},
		{"within three days of round 1's deadline", func(t *testing.T, a *AdminStore, b built, ids []int64) {
			pairRoundOne(t, b, a, ids)
			exec(t, db(t), "setting round 1's deadline", "UPDATE blitz_rounds SET deadline = $2, deadline_zone = 'UTC' WHERE tournament_id = $1 AND number = 1",
				usOpen2026(t, b, a), signUpAt.Add(48*time.Hour))
		}, 0, ErrSwapsClosed},
		{"an entrant whose game has a result", func(t *testing.T, a *AdminStore, b built, ids []int64) {
			pairRoundOne(t, b, a, ids)
			exec(t, db(t), "deciding Ann's match", "UPDATE blitz_matches SET result = 'a', decided_at = now(), ruling = 'agreed' WHERE entry_a = $1", ids[0])
		}, 0, ErrBlitzEntrantPlayed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, p, _, ids, b := signUpsFixture(t)
			limitSignUps(t, b, a, 4)
			signUpAs(t, p, b, cgePlayer(t, a, p, b, "Ivy", "100000000000000007"))
			list, err := a.WaitingList(context.Background(), b.slug, "2026")
			if err != nil || len(list) != 1 {
				t.Fatalf("WaitingList = %+v, %v; want Ivy", list, err)
			}
			tt.setUp(t, a, b, ids)
			if err := a.SwapInWaiting(context.Background(), b.slug, "2026", ids[tt.out], list[0].MemberID, signUpAt); !errors.Is(err, tt.want) {
				t.Errorf("SwapInWaiting = %v, want %v", err, tt.want)
			}
			if got := waitingNames(t, b, a); len(got) != 1 {
				t.Errorf("waiting list = %q, want Ivy still on it", got)
			}
		})
	}
}

func TestASwapInAPublishedRoundOneQueuesTheNewPairsThread(t *testing.T) {
	t.Parallel()
	t.Run("a swap in a published round 1 queues the new pair's thread", func(t *testing.T) {
		a, p, _, ids, b := signUpsFixture(t)
		ctx := context.Background()
		limitSignUps(t, b, a, 4)
		signUpAs(t, p, b, cgePlayer(t, a, p, b, "Ivy", "100000000000000007"))
		pairRoundOne(t, b, a, ids)
		exec(t, db(t), "publishing round 1", "UPDATE blitz_rounds SET published_at = $2, deadline = $3, deadline_zone = 'UTC' WHERE tournament_id = $1 AND number = 1",
			usOpen2026(t, b, a), signUpAt, signUpAt.Add(7*24*time.Hour))
		exec(t, db(t), "adding an endpoint taking threads", `INSERT INTO notification_endpoints (name, kind, url, channel_id, events, created_at)
			VALUES ($1, 'bot_channel', '', '100000000000000001', ARRAY['blitz_threads'], now())`, b.n("threads"))
		t.Cleanup(func() {
			exec(t, db(t), "removing the endpoint", "DELETE FROM notification_endpoints WHERE name = $1", b.n("threads"))
		})
		list, err := a.WaitingList(ctx, b.slug, "2026")
		if err != nil || len(list) != 1 {
			t.Fatalf("WaitingList = %+v, %v; want Ivy", list, err)
		}
		if err := a.SwapInWaiting(ctx, b.slug, "2026", ids[0], list[0].MemberID, signUpAt); err != nil {
			t.Fatalf("SwapInWaiting: %v", err)
		}
		var queued int
		if err := db(t).QueryRow(ctx, `SELECT count(*) FROM notification_outbox o JOIN blitz_matches m USING (match_id) JOIN blitz_entries e ON e.entry_id = m.entry_a
			WHERE o.kind = 'blitz_thread' AND e.tournament_id = $1 AND e.member_id = $2`, usOpen2026(t, b, a), list[0].MemberID).Scan(&queued); err != nil {
			t.Fatalf("reading the outbox: %v", err)
		}
		if queued != 1 {
			t.Errorf("blitz_thread notices for Ivy's match = %d, want 1", queued)
		}
	})
}

func TestAnEntrantWithdrawsOnlyUntilRoundOneIsPaired(t *testing.T) {
	t.Parallel()
	t.Run("an entrant withdraws only until round 1 is paired", func(t *testing.T) {
		a, p, reader, ids, b := signUpsFixture(t)
		limitSignUps(t, b, a, 5)
		signUpAs(t, p, b, b.n("eve"))
		pairRoundOne(t, b, a, ids)
		if err := p.WithdrawSignUp(context.Background(), tokenHash(b.n("eve")), b.slug, "2026", signUpAt); !errors.Is(err, ErrWithdrawPaired) {
			t.Errorf("WithdrawSignUp once round 1 is paired = %v, want %v", err, ErrWithdrawPaired)
		}
		if !entered(t, b, reader, b.n("Eve")) {
			t.Errorf("Eve is no longer entered, want her still in")
		}
	})
}

func TestTheThreadOfAGameAnEntrantLeavesIsClosed(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		leave func(t *testing.T, a *AdminStore, b built, ids []int64, ivy int64)
	}{
		{"an entrant removed", func(t *testing.T, a *AdminStore, b built, ids []int64, _ int64) {
			if err := a.RemoveBlitzEntrant(context.Background(), b.slug, "2026", ids[0], signUpAt); err != nil {
				t.Fatalf("RemoveBlitzEntrant: %v", err)
			}
		}},
		{"an entrant swapped out", func(t *testing.T, a *AdminStore, b built, ids []int64, ivy int64) {
			if err := a.SwapInWaiting(context.Background(), b.slug, "2026", ids[0], ivy, signUpAt); err != nil {
				t.Fatalf("SwapInWaiting: %v", err)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, p, _, ids, b := signUpsFixture(t)
			ctx := context.Background()
			limitSignUps(t, b, a, 4)
			signUpAs(t, p, b, cgePlayer(t, a, p, b, "Ivy", "100000000000000007"))
			pairRoundOne(t, b, a, ids)
			ed := usOpen2026(t, b, a)
			exec(t, db(t), "publishing round 1", "UPDATE blitz_rounds SET published_at = $2, deadline = $3, deadline_zone = 'UTC' WHERE tournament_id = $1 AND number = 1",
				ed, signUpAt, signUpAt.Add(7*24*time.Hour))
			var endpoint, round int64
			if err := db(t).QueryRow(ctx, `INSERT INTO notification_endpoints (name, kind, url, channel_id, events, created_at)
				VALUES ($1, 'bot_channel', '', '100000000000000001', ARRAY['blitz_threads'], now()) RETURNING endpoint_id`, b.n("threads")).Scan(&endpoint); err != nil {
				t.Fatalf("adding an endpoint: %v", err)
			}
			t.Cleanup(func() {
				exec(t, db(t), "removing the endpoint", "DELETE FROM notification_endpoints WHERE endpoint_id = $1", endpoint)
			})
			exec(t, db(t), "giving Ann and Bob's game a thread", `INSERT INTO blitz_discord_threads (tournament_id, number, entry_low, entry_high, endpoint_id, thread_id, made_at, posted_at)
				VALUES ($1, 1, least($2::bigint, $3::bigint), greatest($2::bigint, $3::bigint), $4, '100000000000000002', $5, $5)`, ed, ids[0], ids[1], endpoint, signUpAt)
			if err := db(t).QueryRow(ctx, "SELECT round_id FROM blitz_rounds WHERE tournament_id = $1 AND number = 1", ed).Scan(&round); err != nil {
				t.Fatalf("reading round 1: %v", err)
			}
			list, err := a.WaitingList(ctx, b.slug, "2026")
			if err != nil || len(list) != 1 {
				t.Fatalf("WaitingList = %+v, %v; want Ivy", list, err)
			}
			tt.leave(t, a, b, ids, list[0].MemberID)
			threads, err := a.ReplacedBlitzThreads(ctx, round, endpoint)
			if err != nil || !slices.Equal(threads, []string{"100000000000000002"}) {
				t.Errorf("ReplacedBlitzThreads = %q, %v; want Ann and Bob's thread", threads, err)
			}
			var queued int
			if err := db(t).QueryRow(ctx, "SELECT count(*) FROM notification_outbox WHERE kind = 'blitz_replaced' AND round_id = $1", round).Scan(&queued); err != nil {
				t.Fatalf("reading the outbox: %v", err)
			}
			if queued != 1 {
				t.Errorf("blitz_replaced notices for round 1 = %d, want 1", queued)
			}
		})
	}
}
