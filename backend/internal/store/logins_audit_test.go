//go:build integration

package store

import (
	"context"
	"slices"
	"strconv"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// auditRows returns the action, target and detail of the audit's entries of kind (an action's prefix, such as
// "login.") about target, oldest first: ids of other kinds of record can share target's number.
func auditRows(t *testing.T, pool *pgxpool.Pool, kind, target string) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(),
		"SELECT action || ' ' || target || ' ' || detail::text FROM admin_audit WHERE target = $1 AND starts_with(action, $2) ORDER BY audit_id", target, kind)
	if err != nil {
		t.Fatalf("reading the audit: %v", err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("reading the audit: %v", err)
	}
	return got
}

func TestAddingAndRemovingAWayInIsAuditedByIds(t *testing.T) {
	t.Parallel()
	t.Run("adding and removing a way in is audited by ids", func(t *testing.T) {
		pool, _, p, b := playersFixture(t)
		ctx := context.Background()
		l := emailSignedIn(t, p, b.n("player@example.test"), b.n("email"))
		if err := p.AddLogin(ctx, tokenHash(b.n("email")), discordID(b.id("100000000000000001"), b.n("player_one"), ""), signInAt); err != nil {
			t.Fatalf("AddLogin: %v", err)
		}
		if err := p.NewEmailLink(ctx, b.n("new@example.test"), &l.ID, "/account/", tokenHash(b.n("add-new")), signInAt); err != nil {
			t.Fatalf("NewEmailLink: %v", err)
		}
		if _, err := p.UseEmailLink(ctx, tokenHash(b.n("add-new")), tokenHash(b.n("added-new")), signInAt); err != nil {
			t.Fatalf("UseEmailLink: %v", err)
		}
		if err := p.RemoveOwnLogin(ctx, tokenHash(b.n("email")), "discord", signInAt); err != nil {
			t.Fatalf("RemoveOwnLogin: %v", err)
		}
		account := strconv.FormatInt(l.ID, 10)
		want := []string{
			"login.add " + account + ` {"provider": "discord"}`,
			"login.add " + account + ` {"provider": "email"}`,
			"login.remove " + account + ` {"provider": "discord"}`,
		}
		if got := auditRows(t, pool, "login.", account); !slices.Equal(got, want) {
			t.Errorf("audit = %q, want %q", got, want)
		}
	})

	t.Run("a sign in changing a members discord name is audited by ids", func(t *testing.T) {
		pool, a, p, b := playersFixture(t)
		ctx := context.Background()
		ann, err := a.AddMember(ctx, Member{Name: b.n("ann"), DiscordName: b.n("player_one"), Zone: "UTC"})
		if err != nil {
			t.Fatalf("AddMember: %v", err)
		}
		l := signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("token"))
		signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("same"))
		signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_renamed"), ""), b.n("renamed"))
		want := []string{"member.discord " + strconv.FormatInt(ann, 10) + ` {"account": ` + strconv.FormatInt(l.ID, 10) + `}`}
		if got := auditRows(t, pool, "member.", strconv.FormatInt(ann, 10)); !slices.Equal(got, want) {
			t.Errorf("audit = %q, want one entry, for the rename: %q", got, want)
		}
	})
}
