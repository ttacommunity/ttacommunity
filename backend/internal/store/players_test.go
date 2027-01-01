//go:build integration

package store

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var signInAt = time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)

// tokenHash stands in for a session token's hash: the store keeps only hashes.
func tokenHash(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// discordID is an invented Discord account with the username and display name given.
func discordID(subject, username, display string) Identity {
	return Identity{Provider: "discord", Subject: subject, Username: username, DisplayName: display}
}

// playersFixture is blitzFixture's database with a player store on the player login.
func playersFixture(t *testing.T) (*pgxpool.Pool, *AdminStore, *PlayerStore, built) {
	t.Helper()
	pool, a, b := blitzFixture(t)
	return pool, a, NewPlayerStore(asPlayerLogin(t, pool)), b
}

// signedIn signs id in with a session for token, failing the test on an error.
func signedIn(t *testing.T, p *PlayerStore, id Identity, token string) Account {
	t.Helper()
	ctx := context.Background()
	if _, err := p.SignIn(ctx, id, tokenHash(token), signInAt); err != nil {
		t.Fatalf("SignIn(%s): %v", id.Username, err)
	}
	l, err := p.Session(ctx, tokenHash(token), signInAt)
	if err != nil {
		t.Fatalf("Session after signing %s in: %v", id.Username, err)
	}
	return l
}

func TestSignInRecordsALoginAndKeepsItsNamesCurrent(t *testing.T) {
	t.Parallel()
	t.Run("sign in records a login and keeps its names current", func(t *testing.T) {
		_, _, p, b := playersFixture(t)
		ctx := context.Background()
		first := signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), "Player One"), b.n("token-1"))
		if first.Username != b.n("player_one") || first.DisplayName != "Player One" || first.Member != nil {
			t.Errorf("first sign-in = %+v, want player_one, Player One, no member", first)
		}
		again := signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_renamed"), ""), b.n("token-2"))
		if again.ID != first.ID || again.Username != b.n("player_renamed") || again.DisplayName != "" {
			t.Errorf("second sign-in = %+v, want login %d renamed player_renamed with no display name", again, first.ID)
		}
		if _, err := p.Session(ctx, tokenHash(b.n("token-1")), signInAt); err != nil {
			t.Errorf("the first session after a second sign-in: %v, want it kept", err)
		}
	})

	t.Run("a sign in keeps its name and verified email current", func(t *testing.T) {
		for _, c := range contactIDs {
			t.Run(c.provider, func(t *testing.T) {
				_, _, p, b := playersFixture(t)
				first := signedIn(t, p, c.id(b, "Player One", b.n("first@example.test")), b.n("token-1"))
				again := signedIn(t, p, c.id(b, "Player Renamed", b.n("Player@Example.test")+" "), b.n("token-2"))
				if again.ID != first.ID || len(again.Logins) != 1 {
					t.Fatalf("second sign-in = %+v, want account %d with one way in", again, first.ID)
				}
				if got := again.Logins[0]; got.Provider != c.provider || got.Username != "Player Renamed" || got.Email != b.n("player@example.test") {
					t.Errorf("the way in = %+v, want %s, Player Renamed, player@example.test", got, c.provider)
				}
			})
		}
	})

	t.Run("sign in says whether it is the first for that account", func(t *testing.T) {
		_, _, p, b := playersFixture(t)
		ctx := context.Background()
		for i, want := range []bool{true, false, false} {
			at := signInAt.Add(time.Duration(i) * time.Hour)
			first, err := p.SignIn(ctx, discordID(b.id("100000000000000001"), b.n("player_one"), ""), tokenHash(fmt.Sprint("token-", i)), at)
			if err != nil {
				t.Fatalf("sign-in %d: %v", i+1, err)
			}
			if first != want {
				t.Errorf("sign-in %d: first = %v, want %v", i+1, first, want)
			}
		}
		if first, err := p.SignIn(ctx, discordID(b.id("100000000000000002"), b.n("player_two"), ""), tokenHash(b.n("other")), signInAt); err != nil || !first {
			t.Errorf("another account's first sign-in = %v (err %v), want first", first, err)
		}
	})

	t.Run("a signed in admin is told their role", func(t *testing.T) {
		pool, _, p, b := playersFixture(t)
		if err := AddAdmin(context.Background(), pool, Admin{DiscordID: b.id("100000000000000001"), Name: "An admin", Role: RoleOrganiser}); err != nil {
			t.Fatalf("AddAdmin: %v", err)
		}
		if got := signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("admin")).AdminRole; got != RoleOrganiser {
			t.Errorf("an organiser's role = %q, want %q", got, RoleOrganiser)
		}
		if got := signedIn(t, p, discordID(b.id("100000000000000002"), b.n("player_two"), ""), b.n("player")).AdminRole; got != "" {
			t.Errorf("a player's role = %q, want none", got)
		}
	})
}

func TestSignInLinksTheOneMemberWhoseDiscordNameMatches(t *testing.T) {
	t.Parallel()
	t.Run("sign in links the one member whose discord name matches", func(t *testing.T) {
		tests := []struct {
			name    string
			members []Member
			setup   func(t *testing.T, a *AdminStore, p *PlayerStore, b built)
			want    string
		}{
			{"the same name in another case", []Member{{Name: "ann", DiscordName: "Player_One"}}, nil, "ann"},
			{"a recorded name with a leading @", []Member{{Name: "ann", DiscordName: "@player_one"}}, nil, "ann"},
			{"no member with that name", []Member{{Name: "ann", DiscordName: "someone_else"}}, nil, ""},
			{"two members with that name", []Member{{Name: "ann", DiscordName: "player_one"}, {Name: "cat", DiscordName: "player_one"}}, nil, ""},
			{"the member is banned", []Member{{Name: "ann", DiscordName: "player_one"}}, func(t *testing.T, a *AdminStore, _ *PlayerStore, b built) {
				if err := a.BanMember(context.Background(), memberID(t, a, b.n("ann")), "test"); err != nil {
					t.Fatalf("BanMember: %v", err)
				}
			}, "ann"},
			{"another account is linked to the member", []Member{{Name: "ann", DiscordName: "player_one"}}, func(t *testing.T, a *AdminStore, p *PlayerStore, b built) {
				other := signedIn(t, p, discordID(b.id("100000000000000009"), b.n("other_account"), ""), b.n("other"))
				approved(t, a, p, other, b.n("ann"))
			}, ""},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				_, a, p, b := playersFixture(t)
				for _, m := range tt.members {
					m.Name, m.DiscordName = b.n(m.Name), b.n(m.DiscordName)
					m.Zone = "UTC"
					if _, err := a.AddMember(context.Background(), m); err != nil {
						t.Fatalf("AddMember(%s): %v", m.Name, err)
					}
				}
				if tt.setup != nil {
					tt.setup(t, a, p, b)
				}
				got := signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("token"))
				linked := ""
				if got.Member != nil {
					linked = got.Member.Name
				}
				if linked != b.n(tt.want) {
					t.Errorf("signing in player_one linked %q, want %q", linked, b.n(tt.want))
				}
			})
		}
	})

	t.Run("logins say a sign in is linked by discord name until unlinked", func(t *testing.T) {
		_, a, p, b := playersFixture(t)
		l := signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("token"))
		rows := accountsOf(t, a, l.ID)
		if len(rows) != 1 || rows[0].ID != l.ID || !rows[0].AutoLink {
			t.Errorf("a new sign-in: rows = %+v, want it with auto link on", rows)
		}
	})

	t.Run("adding discord links by discord name", func(t *testing.T) {
		_, a, p, b := playersFixture(t)
		ctx := context.Background()
		if _, err := a.AddMember(ctx, Member{Name: b.n("ann"), DiscordName: b.n("player_one"), Zone: "UTC"}); err != nil {
			t.Fatalf("AddMember: %v", err)
		}
		emailSignedIn(t, p, b.n("player@example.test"), b.n("email"))
		if err := p.AddLogin(ctx, tokenHash(b.n("email")), discordID(b.id("100000000000000001"), b.n("player_one"), ""), signInAt); err != nil {
			t.Fatalf("AddLogin: %v", err)
		}
		if l, err := p.Session(ctx, tokenHash(b.n("email")), signInAt); err != nil || l.Member == nil || l.Member.Name != b.n("ann") {
			t.Errorf("after adding Discord: member %+v (%v), want ann", l.Member, err)
		}
	})
}

func TestASessionCarriesItsMembersPlayer(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name   string
		played bool
	}{
		{"a member who has played", true},
		{"a member with no games", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			pool, a, p, b := playersFixture(t)
			id, err := a.AddMember(context.Background(), Member{Name: b.n("ann"), DiscordName: b.n("player_one"), Zone: "UTC"})
			if err != nil {
				t.Fatalf("AddMember: %v", err)
			}
			var want int64
			if tt.played {
				ensurePlayers(t, pool, b.n("Ann"))
				exec(t, pool, "linking the member to a player", `UPDATE members SET player_id = (SELECT player_id FROM players WHERE name = $2)
					WHERE member_id = $1`, id, b.n("Ann"))
				if err := pool.QueryRow(context.Background(), "SELECT player_id FROM players WHERE name = $1", b.n("Ann")).Scan(&want); err != nil {
					t.Fatalf("finding the player: %v", err)
				}
			}
			got := signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("token"))
			if got.Member == nil || got.Member.PlayerID != want {
				t.Errorf("member = %+v, want player id %d", got.Member, want)
			}
		})
	}
}

func TestABannedMemberSignsInAndIsToldOfTheBan(t *testing.T) {
	_, a, p, b := playersFixture(t)
	ctx := context.Background()
	if _, err := a.AddMember(ctx, Member{Name: b.n("ann"), DiscordName: b.n("player_one"), Zone: "UTC"}); err != nil {
		t.Fatalf("AddMember: %v", err)
	}
	id := discordID(b.id("100000000000000001"), b.n("player_one"), "")
	if l := signedIn(t, p, id, b.n("before")); l.Banned || l.BanReason != "" {
		t.Errorf("before the ban: banned %v, reason %q, want neither", l.Banned, l.BanReason)
	}
	if err := a.BanMember(ctx, memberID(t, a, b.n("ann")), "Left games unfinished"); err != nil {
		t.Fatalf("BanMember: %v", err)
	}
	signedIn(t, p, id, b.n("after"))
	for _, token := range []string{"before", "after"} {
		l, err := p.Session(ctx, tokenHash(b.n(token)), signInAt)
		if err != nil {
			t.Fatalf("session %q after the ban: %v", token, err)
		}
		if l.Member == nil || !l.Banned || l.BanReason != "Left games unfinished" {
			t.Errorf("session %q after the ban: member %+v, banned %v, reason %q, want ann, banned, the reason", token, l.Member, l.Banned, l.BanReason)
		}
	}
}

func TestSessionsEndAfterAMonthUnusedAndAreRenewedByUse(t *testing.T) {
	t.Parallel()
	t.Run("sessions end after a month unused and are renewed by use", func(t *testing.T) {
		tests := []struct {
			name  string
			at    []time.Duration // when the session is used, after signing in
			check time.Duration
			ended bool
		}{
			{"used every three weeks", []time.Duration{21 * 24 * time.Hour, 42 * 24 * time.Hour}, 63 * 24 * time.Hour, false},
			{"used once, then unused for longer than it lasts", []time.Duration{2 * 24 * time.Hour}, 2*24*time.Hour + SessionLife + time.Minute, true},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				_, _, p, b := playersFixture(t)
				ctx := context.Background()
				signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("token"))
				for _, d := range tt.at {
					if _, err := p.Session(ctx, tokenHash(b.n("token")), signInAt.Add(d)); err != nil {
						t.Fatalf("Session after %v: %v", d, err)
					}
				}
				_, err := p.Session(ctx, tokenHash(b.n("token")), signInAt.Add(tt.check))
				if ended := errors.Is(err, ErrNoSession); ended != tt.ended {
					t.Errorf("Session after %v = %v, want ended %v", tt.check, err, tt.ended)
				}
			})
		}
	})

	t.Run("a sign in removes every ended session", func(t *testing.T) {
		alone(t) // a sign-in removes every ended session in the database
		pool, _, p, b := playersFixture(t)
		ctx := context.Background()
		for _, s := range []struct {
			id    Identity
			token string
			at    time.Time
		}{
			{discordID(b.id("100000000000000001"), b.n("player_one"), ""), "ended", signInAt},
			{discordID(b.id("100000000000000002"), b.n("player_two"), ""), "live", signInAt.Add(10 * 24 * time.Hour)},
			{discordID(b.id("100000000000000003"), b.n("player_three"), ""), "new", signInAt.Add(SessionLife + time.Minute)},
		} {
			if _, err := p.SignIn(ctx, s.id, tokenHash(s.token), s.at); err != nil {
				t.Fatalf("SignIn(%s): %v", s.token, err)
			}
		}
		for token, want := range map[string]int{"ended": 0, "live": 1, "new": 1} {
			var n int
			if err := pool.QueryRow(ctx, "SELECT count(*) FROM player_sessions WHERE token_hash = $1", tokenHash(token)).Scan(&n); err != nil {
				t.Fatalf("counting %s: %v", token, err)
			}
			if n != want {
				t.Errorf("sessions %q = %d, want %d", token, n, want)
			}
		}
	})
}

func TestSignOutEndsOnlyThatSession(t *testing.T) {
	_, _, p, b := playersFixture(t)
	ctx := context.Background()
	id := discordID(b.id("100000000000000001"), b.n("player_one"), "")
	signedIn(t, p, id, b.n("phone"))
	signedIn(t, p, id, b.n("laptop"))
	if err := p.SignOut(ctx, tokenHash(b.n("phone"))); err != nil {
		t.Fatalf("SignOut: %v", err)
	}
	if _, err := p.Session(ctx, tokenHash(b.n("phone")), signInAt); !errors.Is(err, ErrNoSession) {
		t.Errorf("the signed-out session = %v, want ErrNoSession", err)
	}
	if _, err := p.Session(ctx, tokenHash(b.n("laptop")), signInAt); err != nil {
		t.Errorf("the other session = %v, want it kept", err)
	}
	if err := p.SignOut(ctx, tokenHash(b.n("phone"))); err != nil {
		t.Errorf("signing out again = %v, want nil", err)
	}
}

func TestALinkedPlayerSetsTheirOwnCountryAndZone(t *testing.T) {
	t.Parallel()
	t.Run("a linked player sets their own country and zone", func(t *testing.T) {
		de, berlin, none := "de", "Europe/Berlin", ""
		tests := []struct {
			name          string
			country, zone *string
			want          error
			wantC, wantZ  string
		}{
			{"a country and a zone", &de, &berlin, nil, "DE", "Europe/Berlin"},
			{"the country cleared, the zone kept", &none, nil, nil, "", "UTC"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				_, a, p, b := playersFixture(t)
				ctx := context.Background()
				if _, err := a.AddMember(ctx, Member{Name: b.n("ann"), DiscordName: b.n("player_one"), Country: "NZ", Zone: "UTC"}); err != nil {
					t.Fatalf("AddMember: %v", err)
				}
				login := signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("linked"))
				if err := p.SetOwnDetails(ctx, login.ID, tt.country, tt.zone); !errors.Is(err, tt.want) {
					t.Fatalf("SetOwnDetails = %v, want %v", err, tt.want)
				}
				got, err := p.Session(ctx, tokenHash(b.n("linked")), signInAt)
				if err != nil {
					t.Fatalf("Session: %v", err)
				}
				if got.Country != tt.wantC || got.Zone != tt.wantZ {
					t.Errorf("ann's country and zone = %q %q, want %q %q", got.Country, got.Zone, tt.wantC, tt.wantZ)
				}
				if members := membersNamed(t, a, b.n("ann")); members[0].Country != tt.wantC || members[0].Zone != tt.wantZ {
					t.Errorf("the member's country and zone = %q %q, want %q %q", members[0].Country, members[0].Zone, tt.wantC, tt.wantZ)
				}
			})
		}
	})

	t.Run("a player not yet linked keeps their own details on the sign in", func(t *testing.T) {
		_, _, p, b := playersFixture(t)
		ctx := context.Background()
		l := signedIn(t, p, discordID(b.id("100000000000000002"), b.n("player_two"), ""), b.n("token"))
		if l.Country != "" || l.Zone != "Unknown" {
			t.Errorf("before any details: country and zone %q %q, want none and Unknown", l.Country, l.Zone)
		}
		nz, auckland := "nz", "Pacific/Auckland"
		if err := p.SetOwnDetails(ctx, l.ID, &nz, &auckland); err != nil {
			t.Fatalf("SetOwnDetails: %v", err)
		}
		got, err := p.Session(ctx, tokenHash(b.n("token")), signInAt)
		if err != nil {
			t.Fatalf("Session: %v", err)
		}
		if got.Member != nil || got.Country != "NZ" || got.Zone != "Pacific/Auckland" {
			t.Errorf("after giving details: member %+v, country and zone %q %q, want no member, NZ and Pacific/Auckland", got.Member, got.Country, got.Zone)
		}
	})
}

func TestDisplayPreferences(t *testing.T) {
	_, _, p, b := playersFixture(t)
	ctx := context.Background()
	l := signedIn(t, p, discordID(b.id("100000000000000009"), b.n("prefs_player"), ""), b.n("prefs_token"))
	if l.RatingDecimals != 0 || l.RatingDelta != "none" || l.Language != "" {
		t.Fatalf("defaults = (%d, %q, %q), want (0, none, no language)", l.RatingDecimals, l.RatingDelta, l.Language)
	}
	one, month, french := 1, "month", "fr"
	steps := []struct {
		name          string
		change        DisplayPreferences
		decimals      int
		delta, speaks string
	}{
		{"decimals alone", DisplayPreferences{Decimals: &one}, 1, "none", ""},
		{"delta alone", DisplayPreferences{Delta: &month}, 1, "month", ""},
		{"language alone", DisplayPreferences{Language: &french}, 1, "month", "fr"},
	}
	for _, st := range steps {
		if err := p.SetDisplayPreferences(ctx, l.ID, st.change); err != nil {
			t.Fatalf("%s: SetDisplayPreferences: %v", st.name, err)
		}
		got, err := p.Session(ctx, tokenHash(b.n("prefs_token")), signInAt)
		if err != nil {
			t.Fatalf("%s: Session: %v", st.name, err)
		}
		if got.RatingDecimals != st.decimals || got.RatingDelta != st.delta || got.Language != st.speaks {
			t.Errorf("after %s: got (%d, %q, %q), want (%d, %q, %q)", st.name, got.RatingDecimals, got.RatingDelta, got.Language, st.decimals, st.delta, st.speaks)
		}
	}
}

func TestDisplayPreferencesRefusesWhatTheDatabaseDoesNotAllow(t *testing.T) {
	_, _, p, b := playersFixture(t)
	ctx := context.Background()
	l := signedIn(t, p, discordID(b.id("100000000000000010"), b.n("refused_prefs"), ""), b.n("refused_token"))
	two, century, german, chinese := 2, "century", "de", "zh-Hans"
	for _, tc := range []struct {
		name   string
		change DisplayPreferences
		want   error
	}{
		{"nothing to change", DisplayPreferences{}, ErrBadPreference},
		{"decimals of 2", DisplayPreferences{Decimals: &two}, ErrBadPreference},
		{"a delta we do not offer", DisplayPreferences{Delta: &century}, ErrBadPreference},
		{"a language we do not offer", DisplayPreferences{Language: &german}, ErrBadPreference},
		{"Simplified Chinese", DisplayPreferences{Language: &chinese}, nil},
	} {
		if err := p.SetDisplayPreferences(ctx, l.ID, tc.change); !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, err, tc.want)
		}
	}
}

func TestEveryPlayerFunctionRefusesAnEndedSession(t *testing.T) {
	t.Parallel()
	t.Run("linking own account by email needs a live session", func(t *testing.T) {
		tests := []struct {
			name  string
			token string
			at    time.Time
			want  bool
		}{
			{"the session's own account", "token", signInAt, true},
			{"no such session", "nobody", signInAt, false},
			{"an ended session", "token", signInAt.Add(SessionLife), false},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				pool, a, p, b := playersFixture(t)
				emailSignedIn(t, p, b.n("player@example.test"), b.n("token"))
				if _, err := a.AddMember(context.Background(), Member{Name: b.n("ann"), Email: b.n("player@example.test"), Zone: "UTC"}); err != nil {
					t.Fatalf("AddMember: %v", err)
				}
				var linked bool
				if err := asPlayerLogin(t, pool).QueryRow(context.Background(), "SELECT link_own_by_email($1, $2)", tokenHash(b.n(tt.token)), tt.at).Scan(&linked); err != nil {
					t.Fatalf("link_own_by_email: %v", err)
				}
				if linked != tt.want {
					t.Errorf("link_own_by_email(%s at %s) = %t, want %t", b.n(tt.token), tt.at, linked, tt.want)
				}
			})
		}
	})

	t.Run("deleting an account needs a live session", func(t *testing.T) {
		tests := []struct {
			name  string
			token string
			at    time.Time
		}{
			{"an unknown session", "nobody", signInAt},
			{"an ended session", "token", signInAt.Add(SessionLife)},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				pool, _, p, b := playersFixture(t)
				ctx := context.Background()
				l := signedIn(t, p, discordID(b.id("100000000000000002"), b.n("player_two"), ""), b.n("token"))
				if err := p.DeleteAccount(ctx, tokenHash(b.n(tt.token)), tt.at); !errors.Is(err, ErrNoSession) {
					t.Errorf("DeleteAccount = %v, want ErrNoSession", err)
				}
				var logins, audits int
				if err := pool.QueryRow(ctx, "SELECT (SELECT count(*) FROM logins WHERE account_id = $1), (SELECT count(*) FROM admin_audit WHERE target = $2 AND starts_with(action, 'account.'))", l.ID, fmt.Sprint(l.ID)).Scan(&logins, &audits); err != nil {
					t.Fatal(err)
				}
				if logins != 1 || audits != 0 {
					t.Errorf("logins and audit rows = %d %d, want 1 and 0", logins, audits)
				}
			})
		}
	})

	t.Run("kept data needs a live session", func(t *testing.T) {
		tests := []struct {
			name  string
			token string
			at    time.Time
		}{
			{"an unknown session", "nobody", keptAt},
			{"an ended session", "discord", signInAt.Add(SessionLife + time.Minute)},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				_, _, p, b := playersFixture(t)
				signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("discord"))
				if _, err := p.KeptData(context.Background(), tokenHash(b.n(tt.token)), tt.at); !errors.Is(err, ErrNoSession) {
					t.Errorf("KeptData = %v, want ErrNoSession", err)
				}
			})
		}
	})

	t.Run("own member answers only a live session", func(t *testing.T) {
		_, a, p, b := playersFixture(t)
		ctx := context.Background()
		if _, err := a.AddMember(ctx, Member{Name: b.n("ann"), DiscordName: b.n("player_one"), Zone: "UTC"}); err != nil {
			t.Fatalf("AddMember: %v", err)
		}
		signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("discord"))
		tests := []struct {
			name  string
			token string
			at    time.Time
			want  int
		}{
			{"its live session", b.n("discord"), keptAt, 1},
			{"its ended session", b.n("discord"), signInAt.Add(SessionLife), 0},
			{"no session", b.n("nobody"), keptAt, 0},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				var n int
				if err := p.pool.QueryRow(ctx, "SELECT count(*) FROM own_member($1, $2)", tokenHash(tt.token), tt.at).Scan(&n); err != nil {
					t.Fatalf("own_member: %v", err)
				}
				if n != tt.want {
					t.Errorf("own_member rows = %d, want %d", n, tt.want)
				}
			})
		}
	})
}

func TestDeletingAnAccountRemovesTheSignInAndClearsItsMembersDetails(t *testing.T) {
	t.Parallel()
	t.Run("deleting an account removes the sign in and clears its members details", func(t *testing.T) {
		pool, a, p, b := playersFixture(t)
		ctx := context.Background()
		ann, err := a.AddMember(ctx, Member{Name: b.n("ann"), DiscordName: b.n("player_one"), Country: "NZ", Zone: "Pacific/Auckland"})
		if err != nil {
			t.Fatalf("AddMember: %v", err)
		}
		id := discordID(b.id("100000000000000001"), b.n("player_one"), "")
		l := signedIn(t, p, id, b.n("phone"))
		signedIn(t, p, id, b.n("laptop"))
		if err := p.DeleteAccount(ctx, tokenHash(b.n("phone")), signInAt); err != nil {
			t.Fatalf("DeleteAccount: %v", err)
		}
		if _, err := p.Session(ctx, tokenHash(b.n("laptop")), signInAt); !errors.Is(err, ErrNoSession) {
			t.Errorf("the other session = %v, want ErrNoSession", err)
		}
		var accounts, logins int
		if err := pool.QueryRow(ctx, "SELECT (SELECT count(*) FROM accounts WHERE account_id = $1), (SELECT count(*) FROM logins WHERE account_id = $1)", l.ID).Scan(&accounts, &logins); err != nil || accounts != 0 || logins != 0 {
			t.Errorf("accounts and logins left = %d %d (%v), want 0 and 0", accounts, logins, err)
		}
		if members := membersNamed(t, a, b.n("ann")); members[0].Country != "" || members[0].Zone != "Unknown" || members[0].DiscordName != "" {
			t.Errorf("ann's country, zone and Discord name = %q %q %q, want none, Unknown and none", members[0].Country, members[0].Zone, members[0].DiscordName)
		}
		if again := signedIn(t, p, id, b.n("again")); again.Member != nil {
			t.Errorf("signing in again linked %+v, want no member", again.Member)
		}
		var who, action, target, detail string
		if err := pool.QueryRow(ctx, "SELECT discord_id, action, target, detail::text FROM admin_audit WHERE target = $1 AND starts_with(action, 'account.')", fmt.Sprint(l.ID)).Scan(&who, &action, &target, &detail); err != nil {
			t.Fatalf("reading the audit: %v", err)
		}
		if who != "" || action != "account.delete-own" || target != fmt.Sprint(l.ID) || detail != fmt.Sprintf(`{"member": %d}`, ann) {
			t.Errorf("audit row = %q %q %q %q, want no one, account.delete-own, account %d, member %d", who, action, target, detail, l.ID, ann)
		}
	})

	t.Run("deleting an unlinked account removes its ways in and details", func(t *testing.T) {
		pool, _, p, b := playersFixture(t)
		ctx := context.Background()
		l := signedIn(t, p, discordID(b.id("100000000000000002"), b.n("player_two"), ""), b.n("token"))
		other := signedIn(t, p, discordID(b.id("100000000000000003"), b.n("player_three"), ""), b.n("other"))
		nz, auckland := "NZ", "Pacific/Auckland"
		if err := p.SetOwnDetails(ctx, l.ID, &nz, &auckland); err != nil {
			t.Fatalf("SetOwnDetails: %v", err)
		}
		if err := p.DeleteAccount(ctx, tokenHash(b.n("token")), signInAt); err != nil {
			t.Fatalf("DeleteAccount: %v", err)
		}
		var logins int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM logins WHERE account_id IN ($1, $2)", l.ID, other.ID).Scan(&logins); err != nil {
			t.Fatal(err)
		}
		if logins != 1 {
			t.Errorf("logins left = %d, want the other player's 1", logins)
		}
		var target, detail string
		if err := pool.QueryRow(ctx, "SELECT target, detail::text FROM admin_audit WHERE target = $1 AND starts_with(action, 'account.')", fmt.Sprint(l.ID)).Scan(&target, &detail); err != nil {
			t.Fatalf("reading the audit: %v", err)
		}
		if target != fmt.Sprint(l.ID) || detail != "{}" {
			t.Errorf("audit row = %q %q, want account %d with no member", target, detail, l.ID)
		}
	})
}

// microsoftID is an invented Microsoft account with the name and verified email given.
func microsoftID(subject, name, email string) Identity {
	return Identity{Provider: "microsoft", Subject: subject, Username: name, Email: email}
}

// googleID is an invented Google account with the name and verified email given.
func googleID(subject, name, email string) Identity {
	return Identity{Provider: "google", Subject: subject, Username: name, Email: email}
}

// contactIDs are the providers whose verified email a login keeps as a contact, each with an invented account.
var contactIDs = []struct {
	provider string
	id       func(b built, name, email string) Identity
}{
	{"microsoft", func(b built, name, email string) Identity {
		return microsoftID(b.n("AAAAAAAAAAAAAAAAAAAAAIkzqFVrSaSaFHy782bbtaQ"), name, email)
	}},
	{"google", func(b built, name, email string) Identity { return googleID(b.n("100000000000000000001"), name, email) }},
}

func TestAContactEmailNeverLinksAMember(t *testing.T) {
	t.Parallel()
	for _, c := range contactIDs {
		t.Run(c.provider, func(t *testing.T) {
			_, a, p, b := playersFixture(t)
			if _, err := a.AddMember(context.Background(), Member{Name: b.n("ann"), Email: b.n("player@example.test"), Zone: "UTC"}); err != nil {
				t.Fatalf("AddMember: %v", err)
			}
			if l := signedIn(t, p, c.id(b, "Player One", b.n("player@example.test")), b.n("token")); l.Member != nil {
				t.Errorf("a %s sign-in linked %+v, want no member", c.provider, l.Member)
			}
		})
	}
}

func TestDeletingAnAccountClearsTheMembersEmail(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// recorded is the member's email as an admin recorded it; signIn the address the account signs in with by
		// an emailed link, or none for a Discord sign-in.
		recorded, signIn string
	}{
		{"one an admin recorded, with a Discord sign-in", "recorded@example.test", ""},
		{"one filled from the sign-in", "", "player@example.test"},
		{"one an admin recorded, the address it signed in with", "Player@example.test", "player@example.test"},
		{"one an admin recorded, another than it signed in with", "recorded@example.test", "player@example.test"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool, a, p, b := playersFixture(t)
			ctx := context.Background()
			ann, err := a.AddMember(ctx, Member{Name: b.n("ann"), Email: b.n(tt.recorded), Zone: "UTC"})
			if err != nil {
				t.Fatalf("AddMember: %v", err)
			}
			var l Account
			if tt.signIn == "" {
				l = signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("token"))
			} else {
				l = emailSignedIn(t, p, b.n(tt.signIn), b.n("token"))
			}
			if l.Member == nil {
				approved(t, a, p, l, b.n("ann"))
			}
			if err := p.DeleteAccount(ctx, tokenHash(b.n("token")), signInAt); err != nil {
				t.Fatalf("DeleteAccount: %v", err)
			}
			if got := rowsOf(t, pool, fmt.Sprintf("SELECT email FROM members WHERE member_id = %d", ann)); len(got) != 1 || got[0] != "" {
				t.Errorf("ann's email after deleting the account = %q, want none", got)
			}
		})
	}
}

func TestDeletingAnAccountRemovesTheLinksEmailedToItsAddress(t *testing.T) {
	pool, _, p, b := playersFixture(t)
	ctx := context.Background()
	emailSignedIn(t, p, b.n("player@example.test"), b.n("token"))
	if err := p.DeleteAccount(ctx, tokenHash(b.n("token")), signInAt); err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}
	var left int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM email_links WHERE lower(address) = lower($1)", b.n("player@example.test")).Scan(&left); err != nil || left != 0 {
		t.Errorf("links left for the address = %d, %v; want none", left, err)
	}
}
