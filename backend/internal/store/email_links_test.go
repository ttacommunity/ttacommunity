//go:build integration

package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

// emailSignedIn sends address a sign-in link and opens it with a session for token, failing the test on an error.
// Tests on the shared database make a few links each, all on signInAt's day: a later day would forget other tests'
// links, and many would reach the limit of 90 a day.
func emailSignedIn(t *testing.T, p *PlayerStore, address, token string) Account {
	t.Helper()
	ctx := context.Background()
	if err := p.NewEmailLink(ctx, address, nil, "/account/", tokenHash("link-"+token), signInAt); err != nil {
		t.Fatalf("NewEmailLink(%s): %v", address, err)
	}
	if _, err := p.UseEmailLink(ctx, tokenHash("link-"+token), tokenHash(token), signInAt); err != nil {
		t.Fatalf("UseEmailLink(%s): %v", address, err)
	}
	l, err := p.Session(ctx, tokenHash(token), signInAt)
	if err != nil {
		t.Fatalf("Session after signing %s in: %v", address, err)
	}
	return l
}

func TestAnEmailedLinkSignsInOnceWithinTheHour(t *testing.T) {
	t.Parallel()
	t.Run("an emailed link signs in once within the hour", func(t *testing.T) {
		_, _, p, b := playersFixture(t)
		ctx := context.Background()
		if err := p.NewEmailLink(ctx, b.n("player@example.test"), nil, "/ratings/player/?name=ann", tokenHash(b.n("link")), signInAt); err != nil {
			t.Fatalf("NewEmailLink: %v", err)
		}
		got, err := p.UseEmailLink(ctx, tokenHash(b.n("link")), tokenHash(b.n("session")), signInAt.Add(59*time.Minute))
		if err != nil || !got.First || got.Added || got.Back != "/ratings/player/?name=ann" {
			t.Errorf("UseEmailLink = %+v, %v; want a first sign-in back to the player page", got, err)
		}
		l, err := p.Session(ctx, tokenHash(b.n("session")), signInAt.Add(time.Hour))
		if err != nil || l.Provider != "email" || l.Username != b.n("player@example.test") || l.Member != nil {
			t.Errorf("the session = %+v, %v; want an unlinked email sign-in as player@example.test", l, err)
		}
		if _, err := p.UseEmailLink(ctx, tokenHash(b.n("link")), tokenHash(b.n("again")), signInAt.Add(time.Hour)); !errors.Is(err, ErrLinkNotValid) {
			t.Errorf("using the link again = %v, want ErrLinkNotValid", err)
		}
		again := emailSignedIn(t, p, b.n("Player@Example.test"), b.n("later"))
		if again.ID != l.ID {
			t.Errorf("signing in again by email: account %d, want %d", again.ID, l.ID)
		}
	})

	t.Run("an emailed link is refused", func(t *testing.T) {
		tests := []struct {
			name  string
			setup func(t *testing.T, p *PlayerStore, b built)
			token string
			at    time.Time
		}{
			{"after an hour", nil, "link", signInAt.Add(time.Hour)},
			{"once a newer one is sent", func(t *testing.T, p *PlayerStore, b built) {
				if err := p.NewEmailLink(context.Background(), b.n("player@example.test"), nil, "/account/", tokenHash(b.n("newer")), signInAt.Add(time.Minute)); err != nil {
					t.Fatalf("NewEmailLink: %v", err)
				}
			}, "link", signInAt.Add(2 * time.Minute)},
			{"that was never sent", nil, "unknown", signInAt},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				_, _, p, b := playersFixture(t)
				if err := p.NewEmailLink(context.Background(), b.n("player@example.test"), nil, "/account/", tokenHash(b.n("link")), signInAt); err != nil {
					t.Fatalf("NewEmailLink: %v", err)
				}
				if tt.setup != nil {
					tt.setup(t, p, b)
				}
				if _, err := p.UseEmailLink(context.Background(), tokenHash(tt.token), tokenHash(b.n("session")), tt.at); !errors.Is(err, ErrLinkNotValid) {
					t.Errorf("UseEmailLink = %v, want ErrLinkNotValid", err)
				}
			})
		}
	})
}

func TestEmailedLinksAreLimitedToFiveADayPerAddress(t *testing.T) {
	t.Parallel()
	t.Run("emailed links are limited to five a day per address", func(t *testing.T) {
		_, _, p, b := playersFixture(t)
		ctx := context.Background()
		send := func(n int, at time.Time) error {
			return p.NewEmailLink(ctx, b.n("player@example.test"), nil, "/account/", tokenHash(fmt.Sprint("link-", n)), at)
		}
		for i := range 5 {
			if err := send(i, signInAt.Add(time.Duration(i)*time.Minute)); err != nil {
				t.Fatalf("link %d: %v", i+1, err)
			}
		}
		if err := send(5, signInAt.Add(time.Hour)); !errors.Is(err, ErrTooManyLinks) {
			t.Errorf("a sixth link within a day = %v, want ErrTooManyLinks", err)
		}
		if err := send(6, signInAt.Add(24*time.Hour+time.Second)); err != nil {
			t.Errorf("a link a day after the first = %v, want nil", err)
		}
	})

	t.Run("emailed links are limited to ninety a day", func(t *testing.T) {
		alone(t) // the limit counts everyone's links
		_, _, p, _ := playersFixture(t)
		ctx := context.Background()
		send := func(n int) error {
			return p.NewEmailLink(ctx, fmt.Sprintf("player%d@example.test", n), nil, "/account/", tokenHash(fmt.Sprint("link-", n)), signInAt)
		}
		for i := range 90 {
			if err := send(i); err != nil {
				t.Fatalf("link %d: %v", i+1, err)
			}
		}
		if err := send(90); !errors.Is(err, ErrTooManyLinks) {
			t.Errorf("the 91st link in a day = %v, want ErrTooManyLinks", err)
		}
	})

	t.Run("old emailed links are forgotten after two days", func(t *testing.T) {
		alone(t) // forgetting old links forgets everyone's
		pool, _, p, b := playersFixture(t)
		ctx := context.Background()
		if err := p.NewEmailLink(ctx, b.n("player@example.test"), nil, "/account/", tokenHash(b.n("old")), signInAt); err != nil {
			t.Fatalf("NewEmailLink: %v", err)
		}
		if err := p.NewEmailLink(ctx, b.n("other@example.test"), nil, "/account/", tokenHash(b.n("new")), signInAt.Add(48*time.Hour)); err != nil {
			t.Fatalf("NewEmailLink: %v", err)
		}
		if got := rowsOf(t, pool, "SELECT address FROM email_links"); len(got) != 1 || got[0] != b.n("other@example.test") {
			t.Errorf("links kept = %q, want only the newer address", got)
		}
	})
}

func TestAnEmailSignInLinksTheOneMemberWhoseEmailMatches(t *testing.T) {
	t.Parallel()
	t.Run("an email sign in links the one member whose email matches", func(t *testing.T) {
		tests := []struct {
			name    string
			members []Member
			setup   func(t *testing.T, a *AdminStore, p *PlayerStore, b built)
			want    string
		}{
			{"the same address in another case", []Member{{Name: "ann", Email: " Player@Example.test"}}, nil, "ann"},
			{"no member with that address", []Member{{Name: "ann", Email: "someone@example.test"}}, nil, ""},
			{"two members with that address", []Member{{Name: "ann", Email: "player@example.test"}, {Name: "cat", Email: "player@example.test"}}, nil, ""},
			{"another account is linked to the member", []Member{{Name: "ann", Email: "player@example.test"}}, func(t *testing.T, a *AdminStore, p *PlayerStore, b built) {
				approved(t, a, p, signedIn(t, p, discordID(b.id("100000000000000009"), b.n("other_account"), ""), b.n("other")), b.n("ann"))
			}, ""},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				_, a, p, b := playersFixture(t)
				for _, m := range tt.members {
					m.Name, m.Email, m.Zone = b.n(m.Name), b.n(m.Email), "UTC"
					if _, err := a.AddMember(context.Background(), m); err != nil {
						t.Fatalf("AddMember(%s): %v", m.Name, err)
					}
				}
				if tt.setup != nil {
					tt.setup(t, a, p, b)
				}
				got := emailSignedIn(t, p, b.n("player@example.test"), b.n("token"))
				linked := ""
				if got.Member != nil {
					linked = got.Member.Name
				}
				if linked != b.n(tt.want) {
					t.Errorf("signing in as player@example.test linked %q, want %q", linked, b.n(tt.want))
				}
			})
		}
	})

	t.Run("an unlinked email sign in is not linked by email again", func(t *testing.T) {
		_, a, p, b := playersFixture(t)
		ctx := context.Background()
		if _, err := a.AddMember(ctx, Member{Name: b.n("ann"), Email: b.n("player@example.test"), Zone: "UTC"}); err != nil {
			t.Fatalf("AddMember: %v", err)
		}
		l := emailSignedIn(t, p, b.n("player@example.test"), b.n("token"))
		if err := a.UnlinkAccount(ctx, l.ID); err != nil {
			t.Fatalf("UnlinkAccount: %v", err)
		}
		if again := emailSignedIn(t, p, b.n("player@example.test"), b.n("again")); again.Member != nil {
			t.Errorf("signing in after an unlink linked %+v again by email, want none", again.Member)
		}
	})
}

func TestAPlayerAddsEmailAsASecondWayIn(t *testing.T) {
	t.Parallel()
	t.Run("a player adds email as a second way in", func(t *testing.T) {
		_, _, p, b := playersFixture(t)
		ctx := context.Background()
		d := signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("discord"))
		if err := p.NewEmailLink(ctx, b.n("player@example.test"), &d.ID, "/account/", tokenHash(b.n("add")), signInAt); err != nil {
			t.Fatalf("NewEmailLink to add: %v", err)
		}
		got, err := p.UseEmailLink(ctx, tokenHash(b.n("add")), tokenHash(b.n("email")), signInAt)
		if err != nil || !got.Added || got.First {
			t.Errorf("UseEmailLink to add = %+v, %v; want added", got, err)
		}
		e, err := p.Session(ctx, tokenHash(b.n("email")), signInAt)
		if err != nil || e.ID != d.ID || e.Provider != "email" {
			t.Errorf("the email session = %+v, %v; want account %d by email", e, err, d.ID)
		}
		if again := emailSignedIn(t, p, b.n("player@example.test"), b.n("later")); again.ID != d.ID {
			t.Errorf("a later email sign-in: account %d, want %d", again.ID, d.ID)
		}
		if ways := b.plain(loginNames(e)); ways != "discord:player_one email:player@example.test" {
			t.Errorf("ways in = %q, want Discord and email", ways)
		}
	})

	t.Run("adding an email with an account of its own is refused", func(t *testing.T) {
		_, _, p, b := playersFixture(t)
		d := signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("discord"))
		emailSignedIn(t, p, b.n("player@example.test"), b.n("other"))
		if err := p.NewEmailLink(context.Background(), b.n("player@example.test"), &d.ID, "/account/", tokenHash(b.n("add")), signInAt); !errors.Is(err, ErrLoginTaken) {
			t.Errorf("NewEmailLink to add an address with its own account = %v, want ErrLoginTaken", err)
		}
	})

	t.Run("a player changes their email address", func(t *testing.T) {
		_, _, p, b := playersFixture(t)
		ctx := context.Background()
		old := emailSignedIn(t, p, b.n("old@example.test"), b.n("session"))
		if err := p.NewEmailLink(ctx, b.n("new@example.test"), &old.ID, "/account/", tokenHash(b.n("change")), signInAt); err != nil {
			t.Fatalf("NewEmailLink to change: %v", err)
		}
		if _, err := p.UseEmailLink(ctx, tokenHash(b.n("change")), tokenHash(b.n("new-session")), signInAt); err != nil {
			t.Fatalf("UseEmailLink to change: %v", err)
		}
		kept, err := p.Session(ctx, tokenHash(b.n("session")), signInAt)
		if err != nil || kept.ID != old.ID || b.plain(loginNames(kept)) != "email:new@example.test" {
			t.Errorf("the first session after the change = %+v, %v; want account %d by new@ alone", kept, err, old.ID)
		}
		if again := emailSignedIn(t, p, b.n("new@example.test"), b.n("later")); again.ID != old.ID {
			t.Errorf("signing in by the new address: account %d, want %d", again.ID, old.ID)
		}
		if other := emailSignedIn(t, p, b.n("old@example.test"), b.n("old-again")); other.ID == old.ID {
			t.Errorf("signing in by the old address reached account %d, want a new account", other.ID)
		}
	})

	t.Run("adding an email taken since the link was sent is refused", func(t *testing.T) {
		pool, _, p, b := playersFixture(t)
		ctx := context.Background()
		d := signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("discord"))
		if err := p.NewEmailLink(ctx, b.n("player@example.test"), &d.ID, "/account/", tokenHash(b.n("add")), signInAt); err != nil {
			t.Fatalf("NewEmailLink to add: %v", err)
		}
		// A newer link would cancel this one, so the address is taken behind the links' back.
		if _, err := pool.Exec(ctx, `WITH a AS (INSERT INTO accounts (created_at) VALUES ($1) RETURNING account_id)
			INSERT INTO logins (account_id, provider, subject, username, created_at, signed_in_at)
			SELECT account_id, 'email', $2, $2, $1, $1 FROM a`, signInAt, b.n("player@example.test")); err != nil {
			t.Fatalf("taking the address: %v", err)
		}
		if _, err := p.UseEmailLink(ctx, tokenHash(b.n("add")), tokenHash(b.n("email")), signInAt); !errors.Is(err, ErrLoginTaken) {
			t.Errorf("UseEmailLink to add a taken address = %v, want ErrLoginTaken", err)
		}
	})

	t.Run("a player adds discord as a second way in", func(t *testing.T) {
		tests := []struct {
			name  string
			setup func(t *testing.T, a *AdminStore, p *PlayerStore, b built)
			want  error
		}{
			{"a Discord account new here", nil, nil},
			{"a Discord account with an account of its own", func(t *testing.T, _ *AdminStore, p *PlayerStore, b built) {
				signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("other"))
			}, ErrLoginTaken},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				_, a, p, b := playersFixture(t)
				ctx := context.Background()
				e := emailSignedIn(t, p, b.n("player@example.test"), b.n("email"))
				if tt.setup != nil {
					tt.setup(t, a, p, b)
				}
				if err := p.AddLogin(ctx, tokenHash(b.n("email")), discordID(b.id("100000000000000001"), b.n("player_one"), "One"), signInAt); !errors.Is(err, tt.want) {
					t.Fatalf("AddLogin = %v, want %v", err, tt.want)
				}
				if tt.want != nil {
					return
				}
				if again := signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("discord")); again.ID != e.ID {
					t.Errorf("a Discord sign-in after adding it: account %d, want %d", again.ID, e.ID)
				}
			})
		}
	})
}

// loginNames is an account's ways in as provider:username, in order.
func loginNames(a Account) string {
	var out []string
	for _, l := range a.Logins {
		out = append(out, l.Provider+":"+l.Username)
	}
	return strings.Join(out, " ")
}

func TestRemovingAWayIn(t *testing.T) {
	_, _, p, b := playersFixture(t)
	ctx := context.Background()
	d := signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("discord"))
	signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("discord-elsewhere"))
	if err := p.RemoveOwnLogin(ctx, tokenHash(b.n("discord")), "discord", signInAt); !errors.Is(err, ErrLastLogin) {
		t.Errorf("removing the only way in = %v, want ErrLastLogin", err)
	}
	if err := p.RemoveOwnLogin(ctx, tokenHash(b.n("discord")), "email", signInAt); !errors.Is(err, ErrNoLogin) {
		t.Errorf("removing a way in the account has not got = %v, want ErrNoLogin", err)
	}
	if err := p.NewEmailLink(ctx, b.n("player@example.test"), &d.ID, "/account/", tokenHash(b.n("add")), signInAt); err != nil {
		t.Fatalf("NewEmailLink to add: %v", err)
	}
	if _, err := p.UseEmailLink(ctx, tokenHash(b.n("add")), tokenHash(b.n("email")), signInAt); err != nil {
		t.Fatalf("UseEmailLink to add: %v", err)
	}
	if err := p.RemoveOwnLogin(ctx, tokenHash(b.n("discord")), "discord", signInAt); err != nil {
		t.Fatalf("removing Discord with email left: %v", err)
	}
	now, err := p.Session(ctx, tokenHash(b.n("discord")), signInAt)
	if err != nil || now.ID != d.ID || now.Provider != "email" || b.plain(loginNames(now)) != "email:player@example.test" {
		t.Errorf("this browser after removing Discord = %+v, %v; want signed in by email to account %d", now, err, d.ID)
	}
	if _, err := p.Session(ctx, tokenHash(b.n("discord-elsewhere")), signInAt); !errors.Is(err, ErrNoSession) {
		t.Errorf("another Discord session after removing Discord = %v, want ErrNoSession", err)
	}
	if err := p.RemoveOwnLogin(ctx, tokenHash(b.n("nobody")), "email", signInAt); !errors.Is(err, ErrNoSession) {
		t.Errorf("removing with no session = %v, want ErrNoSession", err)
	}
}

func TestAnEmailIsWrittenInTheLanguageOfItsAccount(t *testing.T) {
	p := NewPlayerStore(asPlayerLogin(t, db(t)))
	ctx := context.Background()
	b := build(db(t), "email-language")
	address := strings.ToLower(b.n("french@example.test"))
	french := addSignedIn(t, p.pool, Identity{Provider: "email", Subject: address, Username: address}, b.n("french")).ID
	chinese := addSignedIn(t, p.pool, discordID(snowflake(), b.n("chinese"), b.n("Chinese")), b.n("chinese")).ID
	for account, lang := range map[int64]string{french: "fr", chinese: "zh-Hans"} {
		if _, err := db(t).Exec(ctx, "UPDATE accounts SET language = $2 WHERE account_id = $1", account, lang); err != nil {
			t.Fatalf("choosing %s: %v", lang, err)
		}
	}
	for _, tc := range []struct {
		name, address string
		account       *int64
		want          string
	}{
		{"an address that signs in to an account", strings.ToUpper(address), nil, "fr"},
		{"an address added to an account", strings.ToLower(b.n("new@example.test")), &chinese, "zh-Hans"},
		{"an address with no account", strings.ToLower(b.n("nobody@example.test")), nil, ""},
	} {
		got, err := p.EmailLanguage(ctx, tc.address, tc.account)
		if err != nil || got != tc.want {
			t.Errorf("EmailLanguage(%s) = %q, %v, want %q", tc.name, got, err, tc.want)
		}
	}
}
