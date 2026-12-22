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
