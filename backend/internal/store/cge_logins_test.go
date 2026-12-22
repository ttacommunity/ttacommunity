//go:build integration

package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// cgeID is an invented CGE account whose login is login, with an id made from the login in lower case.
func cgeID(login string) Identity {
	return cgeIDFrom(strings.ToLower(login), login)
}

// cgeIDFrom is an invented CGE account whose login is login, with an id made from seed.
func cgeIDFrom(seed, login string) Identity {
	sum := sha256.Sum256([]byte(seed))
	return Identity{Provider: "cge", Subject: hex.EncodeToString(sum[:16]), Username: login}
}

func TestConnectingACGEAccountLinksTheMemberItsLoginNames(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// member is a member already there; player a ratings player with a CGE account of that spelling.
		member, player string
		login, want    string
	}{
		{"a member of that name, in another case", "Ann", "", "ANN", "Ann"},
		{"no member, but a CGE account we hold: a member in its spelling", "", "Bob", "bob", "Bob"},
		{"nobody we know: a member as CGE spells them", "", "", "Newcomer", "Newcomer"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool, a, p, b := playersFixture(t)
			ctx := context.Background()
			if tt.member != "" {
				addMembers(t, pool, member{Name: b.n(tt.member)})
			}
			if tt.player != "" {
				ensurePlayers(t, pool, b.n(tt.player))
				addAccounts(t, pool, cgeAccount{CGEUser: int64(b.num(1)), Player: b.n(tt.player)})
			}
			d := signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("token"))
			if err := p.AddLogin(ctx, tokenHash(b.n("token")), cgeID(b.n(tt.login)), signInAt); err != nil {
				t.Fatalf("AddLogin: %v", err)
			}
			got, err := p.Session(ctx, tokenHash(b.n("token")), signInAt)
			if err != nil || got.Member == nil || got.Member.Name != b.n(tt.want) {
				t.Fatalf("the account after connecting = %+v, %v; want member %s", got.Member, err, tt.want)
			}
			if rows := accountsOf(t, a, d.ID); len(rows) != 1 || rows[0].LinkedHow != "cge" {
				t.Errorf("accounts = %+v, want one linked by cge", rows)
			}
		})
	}
}

func TestConnectingACGEAccountIsRefused(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// holder is the member another account is linked to; mine the member this account is linked to.
		holder, mine string
		want         error
	}{
		{"its member is another account's", "ann", "", ErrNameLinked},
		{"the account is another member's", "", "bob", ErrLinkedToOther},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool, _, p, b := playersFixture(t)
			ctx := context.Background()
			addMembers(t, pool, member{Name: b.n("ann")}, member{Name: b.n("bob")})
			me := signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("token"))
			other := signedIn(t, p, discordID(b.id("100000000000000002"), b.n("player_two"), ""), b.n("other"))
			for account, name := range map[int64]string{other.ID: tt.holder, me.ID: tt.mine} {
				if name != "" {
					exec(t, pool, "linking an account", `
						UPDATE accounts SET member_id = (SELECT member_id FROM members WHERE tta_name = $2), linked_how = 'approved', linked_at = $3
						WHERE account_id = $1`, account, b.n(name), signInAt)
				}
			}
			if err := p.AddLogin(ctx, tokenHash(b.n("token")), cgeID(b.n("ann")), signInAt); !errors.Is(err, tt.want) {
				t.Errorf("AddLogin = %v, want %v", err, tt.want)
			}
			got, err := p.Session(ctx, tokenHash(b.n("token")), signInAt)
			if err != nil || b.plain(loginNames(got)) != "discord:player_one" {
				t.Errorf("ways in after a refusal = %q, %v; want Discord alone", loginNames(got), err)
			}
		})
	}
}

func TestConnectingACGEAccountOverridesAnUnlink(t *testing.T) {
	pool, _, p, b := playersFixture(t)
	ctx := context.Background()
	me := signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("token"))
	exec(t, pool, "unlinking as an admin does", "UPDATE accounts SET auto_link = false WHERE account_id = $1", me.ID)
	if err := p.AddLogin(ctx, tokenHash(b.n("token")), cgeID(b.n("Ann")), signInAt); err != nil {
		t.Fatalf("AddLogin: %v", err)
	}
	got, err := p.Session(ctx, tokenHash(b.n("token")), signInAt)
	if err != nil || got.Member == nil || got.Member.Name != b.n("Ann") {
		t.Errorf("the account = %+v, %v; want member Ann", got.Member, err)
	}
}

func TestConnectingACGEAccountProvesALinkMadeAnotherWay(t *testing.T) {
	t.Parallel()
	for _, how := range []string{"match", "approved"} {
		t.Run("a link by "+how, func(t *testing.T) {
			pool, a, p, b := playersFixture(t)
			addMembers(t, pool, member{Name: b.n("Ann")})
			me := signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("token"))
			exec(t, pool, "linking the account to Ann by "+how,
				"UPDATE accounts SET member_id = (SELECT member_id FROM members WHERE tta_name = $2), linked_how = $3, linked_at = $4 WHERE account_id = $1",
				me.ID, b.n("Ann"), how, signInAt)
			if err := p.AddLogin(context.Background(), tokenHash(b.n("token")), cgeID(b.n("Ann")), signInAt); err != nil {
				t.Fatalf("AddLogin: %v", err)
			}
			if rows := accountsOf(t, a, me.ID); len(rows) != 1 || rows[0].LinkedHow != "cge" {
				t.Errorf("accounts = %+v, want the link to Ann now by cge", rows)
			}
		})
	}
}

func TestALoginRenamedAtCGERenamesItsMember(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// taken is whether another member holds the new login; moved whether an admin linked the account to Bob since.
		taken, moved bool
		want         string
	}{
		{"to a login no member holds: the member takes it", false, false, "Zed"},
		{"to a login another member holds: the member keeps its name", true, false, "Ann"},
		{"on an account linked to another member since: that member keeps its name", false, true, "Bob"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool, _, p, b := playersFixture(t)
			first := signedIn(t, p, cgeID(b.n("Ann")), b.n("token"))
			if tt.taken {
				addMembers(t, pool, member{Name: b.n("Zed")})
			}
			if tt.moved {
				addMembers(t, pool, member{Name: b.n("Bob")})
				exec(t, pool, "linking the account to Bob as an admin does",
					"UPDATE accounts SET member_id = (SELECT member_id FROM members WHERE tta_name = $2), linked_how = 'approved' WHERE account_id = $1",
					first.ID, b.n("Bob"))
			}
			renamed := cgeIDFrom(strings.ToLower(b.n("Ann")), b.n("Zed"))
			if again := signedIn(t, p, renamed, b.n("later")); again.Member == nil || again.Member.Name != b.n(tt.want) {
				t.Errorf("the member after CGE's rename = %+v, want %s", again.Member, tt.want)
			}
		})
	}
}

func TestALoadKeepsTheNameCGEGaveAtSignIn(t *testing.T) {
	pool := alone(t) // links every member
	_, _, p, b := playersFixture(t)
	ctx := context.Background()
	ensurePlayers(t, pool, b.n("Ann"))
	addAccounts(t, pool, cgeAccount{CGEUser: int64(b.num(1)), Player: b.n("Ann")})
	signedIn(t, p, cgeID(b.n("Ann")), b.n("token"))
	signedIn(t, p, cgeIDFrom(strings.ToLower(b.n("Ann")), b.n("Zed")), b.n("later"))
	if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		_, err := linkMembers(ctx, tx)
		return err
	}); err != nil {
		t.Fatalf("linkMembers: %v", err)
	}
	got, err := p.Session(ctx, tokenHash(b.n("later")), signInAt)
	if err != nil || got.Member == nil || got.Member.Name != b.n("Zed") {
		t.Errorf("the member after a load whose data still says Ann = %+v, %v; want Zed", got.Member, err)
	}
}

func TestSigningInWithCGELeavesAnAccountAnAdminUnlinked(t *testing.T) {
	pool, _, p, b := playersFixture(t)
	first := signedIn(t, p, cgeID(b.n("Ann")), b.n("token"))
	if first.Member == nil || first.Member.Name != b.n("Ann") {
		t.Fatalf("a first sign-in with CGE = %+v, want member Ann", first.Member)
	}
	exec(t, pool, "unlinking as an admin does",
		"UPDATE accounts SET member_id = NULL, linked_how = NULL, linked_at = NULL, auto_link = false WHERE account_id = $1", first.ID)
	if again := signedIn(t, p, cgeID(b.n("Ann")), b.n("later")); again.Member != nil {
		t.Errorf("signing in again = member %+v, want none: an admin unlinked it", again.Member)
	}
}

func TestALoginRegisteredAgainAtCGEIsAnotherAccountAndTakesNoMember(t *testing.T) {
	_, _, p, b := playersFixture(t)
	first := signedIn(t, p, cgeID(b.n("Ann")), b.n("token"))
	again := signedIn(t, p, cgeIDFrom(b.n("a later account"), b.n("Ann")), b.n("later"))
	if again.ID == first.ID || again.Member != nil {
		t.Errorf("the login under another CGE id = account %d, member %+v; want an account other than %d with no member",
			again.ID, again.Member, first.ID)
	}
}

func TestACGESignInIsKeptOnlyUnderCGEsID(t *testing.T) {
	const id = "3f9a0c5e1b7d42a8c6e0f19d2b4a7c35"
	tests := []struct {
		name string
		// subject is the key tried for the account whose login is login.
		subject func(login string) string
	}{
		{"the login in lower case", strings.ToLower},
		{"an id in capitals", func(string) string { return strings.ToUpper(id) }},
		{"an id of 31 characters", func(string) string { return id[1:] }},
		{"an id that is not hexadecimal", func(string) string { return "g" + id[1:] }},
		{"CGE's number for the account", func(string) string { return "501" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, p, b := playersFixture(t)
			subject := tt.subject(b.n("Ann"))
			_, err := p.SignIn(context.Background(), Identity{Provider: "cge", Subject: subject, Username: b.n("Ann")}, tokenHash(b.n("token")), signInAt)
			if err == nil {
				t.Errorf("SignIn with the CGE subject %q was kept, want it refused", subject)
			}
		})
	}
}

func TestAFirstCGESignInJoinsTheAccountItsMemberIsLinkedTo(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// cgeBefore is a CGE login of another id the linked account already has, or empty.
		cgeBefore string
		wantJoin  bool
	}{
		{"an account with no CGE login: joined", "", true},
		{"an account with another CGE login already: a new account of its own", "the earlier CGE account", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool, _, p, b := playersFixture(t)
			addMembers(t, pool, member{Name: b.n("Ann")})
			held := signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("discord"))
			exec(t, pool, "an admin approving a link does",
				"UPDATE accounts SET member_id = (SELECT member_id FROM members WHERE tta_name = $2), linked_how = 'approved', linked_at = $3 WHERE account_id = $1",
				held.ID, b.n("Ann"), signInAt)
			if tt.cgeBefore != "" {
				exec(t, pool, "an earlier CGE login does",
					"INSERT INTO logins (account_id, provider, subject, username, created_at, signed_in_at) VALUES ($1, 'cge', $2, $3, $4, $4)",
					held.ID, cgeIDFrom(b.n(tt.cgeBefore), b.n("Ann")).Subject, b.n("Ann"), signInAt)
			}
			got := signedIn(t, p, cgeID(b.n("Ann")), b.n("cge"))
			if joined := got.ID == held.ID; joined != tt.wantJoin {
				t.Errorf("the CGE sign-in's account = %d (the linked account is %d), joined = %v, want %v", got.ID, held.ID, joined, tt.wantJoin)
			}
			if tt.wantJoin && (got.Member == nil || got.Member.Name != b.n("Ann")) {
				t.Errorf("the joined account's member = %+v, want Ann", got.Member)
			}
		})
	}
}

func TestLinkingByCGEMakesTheMembersPlayer(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// player is a ratings player already of the login's name, or empty.
		player string
		login  string
	}{
		{"nobody we know: a new player of that name", "", "Newcomer"},
		{"a player of that name already: that one, no second", "Bob", "BOB"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool, _, p, b := playersFixture(t)
			if tt.player != "" {
				ensurePlayers(t, pool, b.n(tt.player))
			}
			signedIn(t, p, cgeID(b.n(tt.login)), b.n("token"))
			got := rowsOf(t, pool, fmt.Sprintf(`SELECT p.name FROM members m JOIN players p USING (player_id) WHERE lower(m.tta_name) = lower('%s')`, b.n(tt.login)))
			want := b.n(tt.login)
			if tt.player != "" {
				want = b.n(tt.player)
			}
			if len(got) != 1 || got[0] != want {
				t.Errorf("the member's player = %v, want %s", got, want)
			}
			if n := rowsOf(t, pool, fmt.Sprintf(`SELECT count(*) FROM players WHERE lower(name) = lower('%s')`, b.n(tt.login))); n[0] != "1" {
				t.Errorf("players of that name = %s, want 1", n[0])
			}
		})
	}
}

func TestACGESignInGivesALinkedMemberWithNoPlayerTheirPlayer(t *testing.T) {
	pool, _, p, b := playersFixture(t)
	addMembers(t, pool, member{Name: b.n("Ann")})
	held := signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("discord"))
	exec(t, pool, "an admin approving a link does",
		"UPDATE accounts SET member_id = (SELECT member_id FROM members WHERE tta_name = $2), linked_how = 'approved', linked_at = $3 WHERE account_id = $1",
		held.ID, b.n("Ann"), signInAt)
	signedIn(t, p, cgeID(b.n("Ann")), b.n("cge"))
	got := rowsOf(t, pool, fmt.Sprintf(`SELECT p.name FROM members m JOIN players p USING (player_id) WHERE m.tta_name = '%s'`, b.n("Ann")))
	if len(got) != 1 || got[0] != b.n("Ann") {
		t.Errorf("the linked member's player after a CGE sign-in = %v, want Ann", got)
	}
}
