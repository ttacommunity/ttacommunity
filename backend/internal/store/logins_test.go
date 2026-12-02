//go:build integration

package store

import (
	"context"
	"errors"
	"slices"
	"testing"
)

// accountsOf returns the accounts with ids, in the order Accounts lists them.
func accountsOf(t *testing.T, a *AdminStore, ids ...int64) []AccountRow {
	t.Helper()
	all, err := a.Accounts(context.Background())
	if err != nil {
		t.Fatalf("Accounts: %v", err)
	}
	var got []AccountRow
	for _, r := range all {
		if slices.Contains(ids, r.ID) {
			got = append(got, r)
		}
	}
	return got
}

// memberID returns the id of the member named name, failing the test when there is none.
func memberID(t *testing.T, a *AdminStore, name string) int64 {
	t.Helper()
	members, err := a.Members(context.Background())
	if err != nil {
		t.Fatalf("Members: %v", err)
	}
	for _, m := range members {
		if m.Name == name {
			return m.ID
		}
	}
	t.Fatalf("no member named %s", name)
	return 0
}

// pendingRequest returns the id of the pending request of l's account, failing the test when it has none.
func pendingRequest(t *testing.T, a *AdminStore, l Account) int64 {
	t.Helper()
	for _, r := range accountsOf(t, a, l.ID) {
		if r.ID == l.ID && r.Request != nil {
			return r.Request.ID
		}
	}
	t.Fatalf("account %d has no pending request", l.ID)
	return 0
}

// approved has l's account ask for name, and approves it.
func approved(t *testing.T, a *AdminStore, p *PlayerStore, l Account, name string) {
	t.Helper()
	if err := p.RequestLink(context.Background(), l.ID, name, signInAt); err != nil {
		t.Fatalf("RequestLink(%s): %v", name, err)
	}
	if _, err := a.ApproveLink(context.Background(), pendingRequest(t, a, l), signInAt); err != nil {
		t.Fatalf("ApproveLink(%s): %v", name, err)
	}
}

func TestApprovingARequestLinksTheMemberItNames(t *testing.T) {
	t.Parallel()
	t.Run("approving a request links the member it names", func(t *testing.T) {
		tests := []struct {
			name, asked string
			wantMember  string
			wantCreated bool
		}{
			{"a member, in another case", "ANN", "ann", false},
			{"a name only the ratings know", "bob", "Bob", true},
			{"a name nobody knows yet", "Newcomer", "Newcomer", true},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				_, a, p, b := playersFixture(t)
				ctx := context.Background()
				if _, err := a.AddMember(ctx, Member{Name: b.n("ann"), Zone: "UTC"}); err != nil {
					t.Fatalf("AddMember: %v", err)
				}
				l := signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("token"))
				asked, wantMember := b.n(tt.asked), b.n(tt.wantMember)
				if err := p.RequestLink(ctx, l.ID, asked, signInAt); err != nil {
					t.Fatalf("RequestLink: %v", err)
				}
				got, err := a.ApproveLink(ctx, pendingRequest(t, a, l), signInAt)
				if err != nil {
					t.Fatalf("ApproveLink: %v", err)
				}
				if got.Member != wantMember || got.Created != tt.wantCreated {
					t.Errorf("ApproveLink(%s) = %+v, want member %s, created %v", asked, got, wantMember, tt.wantCreated)
				}
				now, err := p.Session(ctx, tokenHash(b.n("token")), signInAt)
				if err != nil {
					t.Fatalf("Session: %v", err)
				}
				if now.Member != nil && got.MemberID != now.Member.ID {
					t.Errorf("ApproveLink(%s) member id = %d, want the linked member's, %d", asked, got.MemberID, now.Member.ID)
				}
				if now.Member == nil || now.Member.Name != wantMember || now.Request == nil || now.Request.Status != "approved" {
					t.Errorf("after approval, member %+v and request %+v, want %s and approved", now.Member, now.Request, wantMember)
				}
			})
		}
	})

	t.Run("approving links a banned member", func(t *testing.T) {
		_, a, p, b := playersFixture(t)
		ctx := context.Background()
		ann, err := a.AddMember(ctx, Member{Name: b.n("ann"), Zone: "UTC"})
		if err != nil {
			t.Fatalf("AddMember: %v", err)
		}
		if err := a.BanMember(ctx, ann, "test"); err != nil {
			t.Fatalf("BanMember: %v", err)
		}
		l := signedIn(t, p, discordID(b.id("100000000000000002"), b.n("player_two"), ""), b.n("token"))
		approved(t, a, p, l, b.n("ann"))
		if got := signedIn(t, p, discordID(b.id("100000000000000002"), b.n("player_two"), ""), b.n("again")); got.Member == nil || got.Member.ID != ann || !got.Banned {
			t.Errorf("after approving: member %+v, banned %v, want ann, banned", got.Member, got.Banned)
		}
	})
}

func TestApprovingIsRefused(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(t *testing.T, a *AdminStore, p *PlayerStore, l Account, b built) int64 // returns the request to approve
		want  error
	}{
		{"a request already decided", func(t *testing.T, a *AdminStore, p *PlayerStore, l Account, _ built) int64 {
			r := pendingRequest(t, a, l)
			if err := a.RefuseLink(context.Background(), r, "", signInAt); err != nil {
				t.Fatalf("RefuseLink: %v", err)
			}
			return r
		}, ErrNoRequest},
		{"a request that does not exist", func(*testing.T, *AdminStore, *PlayerStore, Account, built) int64 { return -1 }, ErrNoRequest},
		{"a member linked to another account", func(t *testing.T, a *AdminStore, p *PlayerStore, l Account, b built) int64 {
			other := signedIn(t, p, discordID(b.id("100000000000000009"), b.n("other_account"), ""), b.n("other"))
			approved(t, a, p, other, b.n("ann"))
			return pendingRequest(t, a, l)
		}, ErrMemberHasAccount},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, a, p, b := playersFixture(t)
			ctx := context.Background()
			if _, err := a.AddMember(ctx, Member{Name: b.n("ann"), Zone: "UTC"}); err != nil {
				t.Fatalf("AddMember: %v", err)
			}
			l := signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("token"))
			if err := p.RequestLink(ctx, l.ID, b.n("ann"), signInAt); err != nil {
				t.Fatalf("RequestLink: %v", err)
			}
			if _, err := a.ApproveLink(ctx, tt.setup(t, a, p, l, b), signInAt); !errors.Is(err, tt.want) {
				t.Errorf("ApproveLink = %v, want %v", err, tt.want)
			}
			if now, err := p.Session(ctx, tokenHash(b.n("token")), signInAt); err != nil || now.Member != nil {
				t.Errorf("after a refused approval, member %+v (err %v), want none", now.Member, err)
			}
		})
	}
}

func TestUnlinkingKeepsTheSignInAndRemovingEndsIt(t *testing.T) {
	pool, a, p, b := playersFixture(t)
	ctx := context.Background()
	if _, err := a.AddMember(ctx, Member{Name: b.n("ann"), DiscordName: b.n("player_one"), Zone: "UTC"}); err != nil {
		t.Fatalf("AddMember: %v", err)
	}
	l := signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("token"))
	if err := a.UnlinkAccount(ctx, l.ID); err != nil {
		t.Fatalf("UnlinkAccount: %v", err)
	}
	if got, err := p.Session(ctx, tokenHash(b.n("token")), signInAt); err != nil || got.Member != nil {
		t.Errorf("after unlinking, member %+v (err %v), want signed in with none", got.Member, err)
	}
	if again := signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("again")); again.Member != nil {
		t.Errorf("signing in after an unlink linked %+v again by Discord name, want none", again.Member)
	}
	if err := a.RemoveAccount(ctx, l.ID); err != nil {
		t.Fatalf("RemoveAccount: %v", err)
	}
	if _, err := p.Session(ctx, tokenHash(b.n("token")), signInAt); !errors.Is(err, ErrNoSession) {
		t.Errorf("after removing, Session = %v, want ErrNoSession", err)
	}
	var accounts int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM accounts WHERE account_id = $1", l.ID).Scan(&accounts); err != nil || accounts != 0 {
		t.Errorf("accounts left after removing it = %d (%v), want 0", accounts, err)
	}
	for name, err := range map[string]error{"unlink": a.UnlinkAccount(ctx, l.ID), "remove": a.RemoveAccount(ctx, l.ID)} {
		if !errors.Is(err, ErrNoAccount) {
			t.Errorf("%s a removed account = %v, want ErrNoAccount", name, err)
		}
	}
}

func TestAskingForAUsernameLinkedToAnotherAccountIsRefused(t *testing.T) {
	t.Parallel()
	t.Run("asking for a username linked to another account is refused", func(t *testing.T) {
		tests := []struct {
			name, linked, asked string
		}{
			{"the member's username, in another case", "ann", "ANN"},
			{"the ratings name of a member added by approval", "bob", "Bob"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				_, a, p, b := playersFixture(t)
				ctx := context.Background()
				if _, err := a.AddMember(ctx, Member{Name: b.n("ann"), Zone: "UTC"}); err != nil {
					t.Fatalf("AddMember: %v", err)
				}
				approved(t, a, p, signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("first")), b.n(tt.linked))
				second := emailSignedIn(t, p, b.n("player@example.test"), b.n("second"))
				if err := p.RequestLink(ctx, second.ID, b.n(tt.asked), signInAt); !errors.Is(err, ErrNameLinked) {
					t.Errorf("RequestLink(%s) = %v, want ErrNameLinked", tt.asked, err)
				}
				if got, _ := p.Session(ctx, tokenHash(b.n("second")), signInAt); got.Request != nil {
					t.Errorf("a refused ask left request %+v, want none", got.Request)
				}
			})
		}
	})

	t.Run("asking for a username no account holds is accepted", func(t *testing.T) {
		_, a, p, b := playersFixture(t)
		ctx := context.Background()
		if _, err := a.AddMember(ctx, Member{Name: b.n("ann"), Zone: "UTC"}); err != nil {
			t.Fatalf("AddMember: %v", err)
		}
		l := emailSignedIn(t, p, b.n("player@example.test"), b.n("token"))
		for _, name := range []string{b.n("ann"), b.n("bob"), b.n("Newcomer")} {
			if err := p.RequestLink(ctx, l.ID, name, signInAt); err != nil {
				t.Errorf("RequestLink(%s) = %v, want it waiting", name, err)
			}
		}
	})
}
