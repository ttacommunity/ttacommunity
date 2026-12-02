//go:build integration

package store

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// memberLines writes members as "name cge=<id> player=<name> discord=<name> email=<email> <country> <zone> banned=<reason> in=<n>".
func memberLines(b built, members []Member) []string {
	var out []string
	for _, m := range members {
		cge := "-"
		if m.CGEUser != nil {
			cge = fmt.Sprint(*m.CGEUser)
		}
		banned := "no"
		if m.Banned {
			banned = m.BanReason
		}
		out = append(out, b.plain(fmt.Sprintf("%s cge=%s player=%q discord=%q email=%q %q %s banned=%s in=%d", m.Name, cge, m.Player, m.DiscordName, m.Email, m.Country, m.Zone, banned, m.Entries)))
	}
	return out
}

// withAccount gives the fixture's player Bob a CGE account named "bob" (CGE's own casing), as the owner, and returns
// its id.
// membersNamed returns the members whose names are among names, ignoring case, in the order Members lists them.
func membersNamed(t *testing.T, a *AdminStore, names ...string) []Member {
	t.Helper()
	all, err := a.Members(context.Background())
	if err != nil {
		t.Fatalf("Members: %v", err)
	}
	var got []Member
	for _, m := range all {
		if slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(n, m.Name) }) {
			got = append(got, m)
		}
	}
	return got
}

func TestLinkMembersAttachesAccountsAndFollowsRenames(t *testing.T) {
	alone(t) // links every member
	pool, a, b := blitzFixture(t)
	ctx := context.Background()
	dee, err := a.AddMember(ctx, Member{Name: b.n("dee"), Zone: "UTC"})
	if err != nil {
		t.Fatalf("AddMember: %v", err)
	}
	if _, err := a.AddMember(ctx, Member{Name: b.n("eve"), Zone: "UTC"}); err != nil {
		t.Fatalf("AddMember(eve): %v", err)
	}
	// A load brings Dee's first game: a player and a CGE account under the name as CGE spells it.
	for _, q := range []string{
		"INSERT INTO players (name) VALUES ('Dee')",
		"INSERT INTO player_accounts (cge_user, player_id, name) SELECT 503, player_id, 'Dee' FROM players WHERE name = 'Dee'",
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	link := func() (got Linked, err error) {
		err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			got, err = linkMembers(ctx, tx)
			return err
		})
		return got, err
	}
	linked, err := link()
	if err != nil {
		t.Fatalf("linkMembers: %v", err)
	}
	if linked.Accounts != 1 || linked.Players != 1 || linked.Renamed != 1 {
		t.Errorf("linkMembers = %+v, want 1 account, 1 player and 1 rename (dee to Dee)", linked)
	}
	got, _ := a.Members(ctx)
	if want := `Dee cge=503 player="Dee" discord="" email="" "" UTC banned=no in=0`; memberLines(b, got)[0] != want {
		t.Errorf("Dee after the load = %q, want %q", memberLines(b, got)[0], want)
	}

	// CGE renames the account: the member follows, being linked by id now.
	if _, err := pool.Exec(ctx, "UPDATE player_accounts SET name = 'DeeDee' WHERE cge_user = 503"); err != nil {
		t.Fatal(err)
	}
	if linked, err = link(); err != nil || linked.Renamed != 1 || linked.Accounts != 0 {
		t.Errorf("linkMembers after a rename = %+v, %v; want 1 rename and nothing else", linked, err)
	}
	if got, _ = a.Members(ctx); got[0].ID != dee || got[0].Name != "DeeDee" {
		t.Errorf("Dee after CGE's rename = %q, want DeeDee", got[0].Name)
	}
	if linked, err = link(); err != nil || linked != (Linked{}) {
		t.Errorf("linkMembers again = %+v, %v; want nothing to do", linked, err)
	}
}
