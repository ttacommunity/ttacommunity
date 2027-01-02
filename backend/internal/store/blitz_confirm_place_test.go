//go:build integration

package store

import (
	"context"
	"crypto/md5"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"ttacommunity/backend/internal/cge"
)

// cgeIDOf is the CGE id signsInWithCGE gives name's sign-in.
func cgeIDOf(name string) string { return fmt.Sprintf("%x", md5.Sum([]byte(name))) }

// linkToCGE links us_open 2026 to CGE's tournament cgeTournament and writes its first stage as read at signInAt
// with players, or only listed when players is nil.
func linkToCGE(t *testing.T, b built, a *AdminStore, cgeTournament int, players []cge.StagePlayer) {
	t.Helper()
	exec(t, db(t), "linking us_open 2026 to CGE", `INSERT INTO cge_tournaments (cge_tournament, name, status, tournament_id, series_id)
		SELECT $1, 'US Open', 'preparing', t.tournament_id, t.series_id FROM tournaments t WHERE t.tournament_id = $2`,
		cgeTournament, usOpen2026(t, b, a))
	stage := listedStage(1, "preparing")
	if players != nil {
		stage = readStage(1, "preparing", players...)
	}
	writeSignUps(t, db(t), signInAt, cgeTournament, "US Open", "preparing", stage)
}

func TestConfirmingAPlaceFollowsWhereCGEHasThePlayer(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		players func(b built) []cge.StagePlayer
		want    string
		entered bool
	}{
		{"joined on CGE, though the edition's own limit is reached", func(b built) []cge.StagePlayer {
			return []cge.StagePlayer{signedUp(cgeIDOf(b.n("Eve")), b.n("eve"), "joined", 1)}
		}, "entered", true},
		{"waiting on CGE", func(b built) []cge.StagePlayer {
			return []cge.StagePlayer{signedUp(cgeIDOf(b.n("Eve")), b.n("eve"), "waiting", 1)}
		}, "waiting", false},
		{"asked to join, not accepted yet", func(b built) []cge.StagePlayer {
			return []cge.StagePlayer{signedUp(cgeIDOf(b.n("Eve")), b.n("eve"), "requested", 1)}
		}, "cge-requested", false},
		{"invited, not accepted yet", func(b built) []cge.StagePlayer {
			return []cge.StagePlayer{signedUp(cgeIDOf(b.n("Eve")), b.n("eve"), "invited", 1)}
		}, "cge-invited", false},
		{"declined", func(b built) []cge.StagePlayer {
			return []cge.StagePlayer{signedUp(cgeIDOf(b.n("Eve")), b.n("eve"), "declined", 1)}
		}, "cge-none", false},
		{"not in the stage", func(b built) []cge.StagePlayer {
			return []cge.StagePlayer{signedUp(b.id("9"), b.n("zed"), "joined", 1)}
		}, "cge-none", false},
		{"the stage's players never read", func(built) []cge.StagePlayer { return nil }, "cge-unread", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, p, reader, _, b := signUpsFixture(t)
			ctx := context.Background()
			limit := 4
			if err := a.SetSignUps(ctx, b.slug, "2026", SignUps{Open: true, Limit: &limit}, signInAt); err != nil {
				t.Fatalf("SetSignUps: %v", err)
			}
			linkToCGE(t, b, a, b.num(71), tt.players(b))
			got, err := p.SignUp(ctx, tokenHash(b.n("eve")), b.slug, "2026", "", signUpAt)
			if err != nil || got != tt.want {
				t.Errorf("confirming = %q, %v; want %q", got, err, tt.want)
			}
			if in := entered(t, b, reader, b.n("Eve")); in != tt.entered {
				t.Errorf("Eve entered = %v, want %v", in, tt.entered)
			}
		})
	}
}

func TestAPlayerWaitingOnCGEIsEnteredOnceCGEGivesThemAPlace(t *testing.T) {
	a, p, reader, _, b := signUpsFixture(t)
	ctx := context.Background()
	openSignUps(t, b, a, nil)
	linkToCGE(t, b, a, b.num(72), []cge.StagePlayer{signedUp(cgeIDOf(b.n("Eve")), b.n("eve"), "waiting", 1)})
	if got, err := p.SignUp(ctx, tokenHash(b.n("eve")), b.slug, "2026", "", signUpAt); err != nil || got != "waiting" {
		t.Fatalf("confirming while waiting = %q, %v; want waiting", got, err)
	}
	if err := a.SetSignUps(ctx, b.slug, "2026", SignUps{Open: true}, signUpAt); err != nil {
		t.Fatalf("SetSignUps(no limit): %v", err)
	}
	if entered(t, b, reader, b.n("Eve")) {
		t.Fatal("Eve entered from the waiting list by our own filling, want her waiting until CGE gives her a place")
	}
	writeSignUps(t, db(t), signUpAt, b.num(72), "US Open", "preparing", readStage(1, "preparing", signedUp(cgeIDOf(b.n("Eve")), b.n("eve"), "joined", 2)))
	if got, err := p.SignUp(ctx, tokenHash(b.n("eve")), b.slug, "2026", "", signUpAt); err != nil || got != "entered" {
		t.Errorf("confirming once joined = %q, %v; want entered", got, err)
	}
	if place, ok, err := p.MyWaitingPlace(ctx, tokenHash(b.n("eve")), b.slug, "2026", signUpAt); err != nil || ok {
		t.Errorf("Eve's waiting place = %d, %v, %v; want none once entered", place, ok, err)
	}
}

func TestTheApiSavesAStagesPlayersOnlyForAStageCGEListed(t *testing.T) {
	a, _, _, _, b := signUpsFixture(t)
	ctx := context.Background()
	if _, ok, err := a.BlitzCGEStage(ctx, b.slug, "2026"); err != nil || ok {
		t.Errorf("BlitzCGEStage before the link = %v, %v; want none", ok, err)
	}
	linkToCGE(t, b, a, b.num(73), nil)
	at := signUpAt.Add(time.Minute)
	st, ok, err := a.BlitzCGEStage(ctx, b.slug, "2026")
	if err != nil || !ok || st.Tournament != b.num(73) || !st.Listed || st.ReadAt != nil {
		t.Fatalf("BlitzCGEStage = %+v, %v, %v; want tournament %d, listed, never read", st, ok, err, b.num(73))
	}
	saved, err := a.SaveCGEStagePlayers(ctx, b.num(73), 1, []cge.StagePlayer{signedUp(b.id("1"), b.n("ann"), "joined", 1)}, at)
	if err != nil || !saved {
		t.Fatalf("SaveCGEStagePlayers(stage 1) = %v, %v; want saved", saved, err)
	}
	if got := heldSignUps(t, db(t), b.num(73), 1); len(got) != 1 {
		t.Errorf("stage 1's players = %q, want Ann's", got)
	}
	if st, _, _ := a.BlitzCGEStage(ctx, b.slug, "2026"); st.ReadAt == nil || !st.ReadAt.Equal(at) {
		t.Errorf("stage 1 read at %v, want %v", st.ReadAt, at)
	}
	if saved, err := a.SaveCGEStagePlayers(ctx, b.num(73), 2, nil, at); err != nil || saved {
		t.Errorf("SaveCGEStagePlayers(stage 2, never listed) = %v, %v; want nothing saved", saved, err)
	}
}

func TestEachReadOfCGEMovesConfirmedPlayersAsCGEHasThemUntilRound1IsPaired(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		before, then string
		paired       bool
		wantEntered  bool
		wantWaiting  bool
	}{
		{"still joined", "joined", "joined", false, true, false},
		{"left on CGE", "joined", "not_participating", false, false, false},
		{"gone from the stage", "joined", "", false, false, false},
		{"moved back to CGE's waiting list", "joined", "waiting", false, false, true},
		{"given a place on CGE", "waiting", "joined", false, true, false},
		{"gone from CGE's waiting list", "waiting", "declined", false, false, false},
		{"left on CGE once round 1 is paired", "joined", "not_participating", true, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, p, reader, _, b := signUpsFixture(t)
			ctx := context.Background()
			openSignUps(t, b, a, nil)
			linkToCGE(t, b, a, b.num(74), []cge.StagePlayer{signedUp(cgeIDOf(b.n("Eve")), b.n("eve"), tt.before, 1)})
			if _, err := p.SignUp(ctx, tokenHash(b.n("eve")), b.slug, "2026", "", signUpAt); err != nil {
				t.Fatalf("confirming: %v", err)
			}
			if tt.paired {
				exec(t, db(t), "pairing round 1", "INSERT INTO blitz_rounds (tournament_id, number, method, pairing_order, seed) VALUES ($1, 1, 'dutch', 'rating', 7)",
					usOpen2026(t, b, a))
			}
			var players []cge.StagePlayer
			if tt.then != "" {
				players = append(players, signedUp(cgeIDOf(b.n("Eve")), b.n("eve"), tt.then, 2))
			}
			writeSignUps(t, db(t), signUpAt.Add(time.Hour), b.num(74), "US Open", "preparing", readStage(1, "preparing", players...))
			if in := entered(t, b, reader, b.n("Eve")); in != tt.wantEntered {
				t.Errorf("Eve entered = %v, want %v", in, tt.wantEntered)
			}
			if _, waiting, err := p.MyWaitingPlace(ctx, tokenHash(b.n("eve")), b.slug, "2026", signUpAt); err != nil || waiting != tt.wantWaiting {
				t.Errorf("Eve waiting = %v, %v; want %v", waiting, err, tt.wantWaiting)
			}
		})
	}
}

func TestTheApisReadOfAStageMovesConfirmedPlayersToo(t *testing.T) {
	a, p, reader, _, b := signUpsFixture(t)
	ctx := context.Background()
	openSignUps(t, b, a, nil)
	linkToCGE(t, b, a, b.num(75), []cge.StagePlayer{signedUp(cgeIDOf(b.n("Eve")), b.n("eve"), "joined", 1)})
	if _, err := p.SignUp(ctx, tokenHash(b.n("eve")), b.slug, "2026", "", signUpAt); err != nil {
		t.Fatalf("confirming: %v", err)
	}
	admin := NewAdminStore(asAdminLogin(t, a.pool.(*pgxpool.Pool)))
	if _, err := admin.SaveCGEStagePlayers(ctx, b.num(75), 1, nil, signUpAt.Add(time.Hour)); err != nil {
		t.Fatalf("SaveCGEStagePlayers: %v", err)
	}
	if entered(t, b, reader, b.n("Eve")) {
		t.Error("Eve entered after CGE stopped listing her, want her out")
	}
}

func TestAWithdrawalOnTheSiteFromAnEditionOnCGETellsTheOrganisers(t *testing.T) {
	tests := []struct {
		name   string
		cge    string // Eve's status on CGE; empty for an edition not on CGE
		notice bool
	}{
		{"entered from CGE", "joined", true},
		{"on CGE's waiting list", "waiting", true},
		{"an edition not on CGE", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			alone(t) // sends every due notification
			a, p, _, _, b := signUpsFixture(t)
			ctx := context.Background()
			admin := NewAdminStore(asAdminLogin(t, a.pool.(*pgxpool.Pool)))
			endpoint(t, admin, "Organisers", 1, "blitz_withdrawal")
			openSignUps(t, b, a, nil)
			if tt.cge != "" {
				linkToCGE(t, b, a, b.num(76), []cge.StagePlayer{signedUp(cgeIDOf(b.n("Eve")), b.n("eve"), tt.cge, 1)})
			}
			if _, err := p.SignUp(ctx, tokenHash(b.n("eve")), b.slug, "2026", "", signUpAt); err != nil {
				t.Fatalf("signing up: %v", err)
			}
			sent(t, admin, signUpAt)
			if err := p.WithdrawSignUp(ctx, tokenHash(b.n("eve")), b.slug, "2026", signUpAt); err != nil {
				t.Fatalf("WithdrawSignUp: %v", err)
			}
			var want []string
			if tt.notice {
				want = []string{fmt.Sprintf("blitz_withdrawal %s/2026 %q name=%s cge=%d", b.slug, "US Open", b.n("Eve"), b.num(76))}
			}
			if got := sent(t, admin, signUpAt.Add(time.Minute)); !slices.Equal(got, want) {
				t.Errorf("sent %q, want %q", got, want)
			}
		})
	}
}

func TestAdminSeesWhoJoinedOnCGEWithoutConfirmingTheirPlace(t *testing.T) {
	a, p, _, _, b := signUpsFixture(t)
	ctx := context.Background()
	openSignUps(t, b, a, nil)
	linkToCGE(t, b, a, b.num(77), []cge.StagePlayer{
		signedUp(cgeIDOf(b.n("Eve")), b.n("eve"), "joined", 1),
		signedUp(cgeIDOf(b.n("Zed")), b.n("zed"), "joined", 2),
		signedUp(cgeIDOf(b.n("Uma")), b.n("uma"), "joined", 3),
		signedUp(cgeIDOf(b.n("Vic")), b.n("vic"), "waiting", 4),
	})
	if _, err := p.SignUp(ctx, tokenHash(b.n("eve")), b.slug, "2026", "", signUpAt); err != nil {
		t.Fatalf("Eve confirming: %v", err)
	}
	admin := NewAdminStore(asAdminLogin(t, a.pool.(*pgxpool.Pool)))
	got, err := admin.UnconfirmedOnCGE(ctx, b.slug, "2026")
	want := []UnconfirmedPlayer{{Login: b.n("zed"), SignsIn: false}, {Login: b.n("uma"), SignsIn: true}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("UnconfirmedOnCGE = %+v, %v; want %+v", got, err, want)
	}
}
