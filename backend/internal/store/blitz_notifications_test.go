//go:build integration

package store

import (
	"context"
	"testing"
)

func TestAPlayerSavesTheirBlitzNotifications(t *testing.T) {
	p := NewPlayerStore(asPlayerLogin(t, db(t)))
	ctx := context.Background()
	b := build(db(t), "notifications")
	account := addSignedIn(t, p.pool, discordID(snowflake(), b.n("saver"), b.n("Saver")), b.n("saver")).ID
	got, err := p.BlitzNotifications(ctx, account)
	if err != nil {
		t.Fatalf("BlitzNotifications: %v", err)
	}
	if got != (BlitzNotifications{Push: true}) {
		t.Errorf("a new account's = %+v, want devices alone", got)
	}
	on, off := true, false
	if got, err = p.SetBlitzNotifications(ctx, account, BlitzNotificationsChange{Email: &on, Push: &off}); err != nil {
		t.Fatalf("SetBlitzNotifications: %v", err)
	}
	if got != (BlitzNotifications{Email: true}) {
		t.Errorf("after turning email on and devices off = %+v, want email alone", got)
	}
}

func TestAnEmailsTokenTurnsOffItsAccountsBlitzEmailsAlone(t *testing.T) {
	p := NewPlayerStore(asPlayerLogin(t, db(t)))
	ctx := context.Background()
	b := build(db(t), "unsubscribe")
	mine := addSignedIn(t, p.pool, discordID(snowflake(), b.n("mine"), b.n("Mine")), b.n("mine")).ID
	other := addSignedIn(t, p.pool, discordID(snowflake(), b.n("other"), b.n("Other")), b.n("other")).ID
	if _, err := db(t).Exec(ctx, "UPDATE accounts SET blitz_email = true WHERE account_id IN ($1, $2)", mine, other); err != nil {
		t.Fatalf("turning blitz emails on: %v", err)
	}
	var token string
	if err := db(t).QueryRow(ctx, "SELECT unsubscribe_token::text FROM accounts WHERE account_id = $1", mine).Scan(&token); err != nil {
		t.Fatalf("reading the token: %v", err)
	}
	for _, tc := range []struct{ name, token string }{{"not a token", "nonsense"}, {"a token nobody has", "00000000-0000-4000-8000-000000000000"}} {
		if ok, err := p.UnsubscribeBlitzEmails(ctx, tc.token); err != nil || ok {
			t.Errorf("UnsubscribeBlitzEmails(%s) = %v, %v, want false", tc.name, ok, err)
		}
	}
	if ok, err := p.UnsubscribeBlitzEmails(ctx, token); err != nil || !ok {
		t.Fatalf("UnsubscribeBlitzEmails(the account's token) = %v, %v, want true", ok, err)
	}
	for _, tc := range []struct {
		name    string
		account int64
		want    bool
	}{{"the token's account", mine, false}, {"another account", other, true}} {
		got, err := p.BlitzNotifications(ctx, tc.account)
		if err != nil {
			t.Fatalf("BlitzNotifications(%s): %v", tc.name, err)
		}
		if got.Email != tc.want {
			t.Errorf("%s's blitz email = %v, want %v", tc.name, got.Email, tc.want)
		}
	}
}
