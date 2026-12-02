//go:build integration

package store

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// signedInWithDiscord links the member entered as entrant to a new account that signs in with Discord as id, as
// pool's owner: the admin login cannot.
func signedInWithDiscord(t *testing.T, pool *pgxpool.Pool, entrant int64, id string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `WITH x AS (
			INSERT INTO accounts (created_at, member_id, linked_how, linked_at)
			SELECT now(), member_id, 'approved', now() FROM blitz_entries WHERE entry_id = $1 RETURNING account_id)
		INSERT INTO logins (provider, subject, username, created_at, signed_in_at, account_id)
		SELECT 'discord', $2, 'player', now(), now(), account_id FROM x`, entrant, id); err != nil {
		t.Fatalf("signing entrant %d in with Discord: %v", entrant, err)
	}
}

func TestAnEntrantsDiscordIDComesFromTheirDiscordSignInForAdminOnly(t *testing.T) {
	pool, a, b := blitzFixture(t)
	ctx := context.Background()
	ids, err := a.AddBlitzEntrants(ctx, b.slug, "2026", []BlitzEntrant{{Name: b.n("Ann"), Zone: "UTC"}, {Name: b.n("Bob"), Zone: "UTC"}})
	if err != nil {
		t.Fatalf("AddBlitzEntrants: %v", err)
	}
	shown := true
	if err := a.SetTournament(ctx, b.slug, TournamentSettings{Visible: &shown}); err != nil {
		t.Fatalf("SetTournament(visible): %v", err)
	}
	reader := NewRatingsReader(asReader(t, pool))
	signedInWithDiscord(t, pool, ids[0], b.id("100000000000000041"))
	if err := a.AddBlitzOrganiser(ctx, b.slug, "2026", memberOfEntrant(t, a, ids[0])); err != nil {
		t.Fatalf("AddBlitzOrganiser: %v", err)
	}
	ed, err := a.BlitzEdition(ctx, b.slug, "2026")
	if err != nil {
		t.Fatalf("BlitzEdition: %v", err)
	}
	if got := []string{ed.Entrants[0].DiscordID, ed.Entrants[1].DiscordID}; !slices.Equal(got, []string{b.id("100000000000000041"), ""}) {
		t.Errorf("admin's entrants' Discord ids = %q, want Ann's from her sign-in and none for Bob", got)
	}
	if len(ed.Organisers) != 1 || ed.Organisers[0].DiscordID != b.id("100000000000000041") {
		t.Errorf("organisers = %+v, want Ann with her Discord id", ed.Organisers)
	}
	public, err := reader.BlitzEdition(ctx, b.slug, "2026")
	if err != nil || public.Entrants[0].DiscordID != "" {
		t.Errorf("the site's Ann = %+v, %v; want no Discord id", public.Entrants[0], err)
	}
}

// memberOfEntrant is entrant's member id.
func memberOfEntrant(t *testing.T, a *AdminStore, entrant int64) int64 {
	t.Helper()
	var id int64
	if err := a.pool.QueryRow(context.Background(), "SELECT member_id FROM blitz_entries WHERE entry_id = $1", entrant).Scan(&id); err != nil {
		t.Fatalf("reading entrant %d's member: %v", entrant, err)
	}
	return id
}
