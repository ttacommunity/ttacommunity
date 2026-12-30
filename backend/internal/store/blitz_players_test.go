//go:build integration

package store

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// playersAt is when the tests' players act, inside the sessions signedIn starts.
var playersAt = signInAt.Add(time.Hour)

// blitzPlayers is round one of blitzRoundOne (Ann v Bob, Cy v Dee, published), with Ann and Bob signed in as
// "ann" and "bob" and linked to their members, and a player store on the player login.
func blitzPlayers(t *testing.T) (*AdminStore, *PlayerStore, *RatingsReader, []int64, []int64, built) {
	t.Helper()
	a, reader, ids, matches, b := blitzRoundOne(t)
	p := NewPlayerStore(asPlayerLogin(t, a.pool.(*pgxpool.Pool)))
	for _, s := range []struct{ subject, name string }{{b.id("100000000000000001"), b.n("Ann")}, {b.id("100000000000000002"), b.n("Bob")}} {
		token := strings.ToLower(s.name)
		approved(t, a, p, addSignedIn(t, p.pool, discordID(s.subject, token, s.name), token), s.name)
	}
	return a, p, reader, ids, matches, b
}

// aGame is a game played: a share code, a 50–40 finish.
func aGame(code string) BlitzGame {
	return BlitzGame{ShareCode: code, A: finished(50, 1), B: finished(40, 2), Finished: finishedAt}
}

// matchNow reads match id of the edition as the site sees it.
func matchNow(t *testing.T, b built, reader *RatingsReader, id int64) BlitzMatch {
	t.Helper()
	ed, err := reader.BlitzEdition(context.Background(), b.slug, "2026")
	if err != nil {
		t.Fatalf("BlitzEdition: %v", err)
	}
	return matchOf(t, ed, id)
}

// linkedToCGE links the member named name to a new CGE account cgeUser, with the player of that name, as the
// extract load and an admin's link would; the admin login cannot add accounts.
func linkedToCGE(t *testing.T, a *AdminStore, name string, cgeUser int64) {
	t.Helper()
	ctx := context.Background()
	cfg := a.pool.(*pgxpool.Pool).Config().Copy()
	cfg.AfterConnect = nil
	owner, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("opening the owner's pool: %v", err)
	}
	defer owner.Close()
	if _, err := owner.Exec(ctx, "INSERT INTO players (name) SELECT $1 WHERE NOT EXISTS (SELECT FROM players WHERE name = $1)", name); err != nil {
		t.Fatalf("adding player %s: %v", name, err)
	}
	addAccounts(t, owner, cgeAccount{CGEUser: cgeUser, Player: name})
	if _, err := owner.Exec(ctx, `
		UPDATE members m SET cge_user = acc.cge_user, player_id = acc.player_id FROM player_accounts acc
		WHERE m.tta_name = $1 AND acc.cge_user = $2`, name, cgeUser); err != nil {
		t.Fatalf("linking %s to CGE account %d: %v", name, cgeUser, err)
	}
}

// linkedToPlayer links the member named member to a new player named player, as a member who renamed on CGE is.
func linkedToPlayer(t *testing.T, a *AdminStore, member, player string) {
	t.Helper()
	ctx := context.Background()
	cfg := a.pool.(*pgxpool.Pool).Config().Copy()
	cfg.AfterConnect = nil
	owner, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("opening the owner's pool: %v", err)
	}
	defer owner.Close()
	if _, err := owner.Exec(ctx, `
		WITH p AS (INSERT INTO players (name) VALUES ($2) RETURNING player_id)
		UPDATE members m SET player_id = p.player_id FROM p WHERE m.tta_name = $1`, member, player); err != nil {
		t.Fatalf("linking %s to player %s: %v", member, player, err)
	}
}

func TestABlitzGameSeatsEachSidesMembersPlayer(t *testing.T) {
	t.Parallel()
	t.Run("a blitz game seats each sides members player", func(t *testing.T) {
		a, _, reader, _, matches, b := blitzPlayers(t)
		linkedToPlayer(t, a, b.n("Ann"), b.n("Annabel"))
		if err := a.RecordBlitzGame(context.Background(), b.slug, "2026", matches[0], 1, aGame(b.code("CGE-1"))); err != nil {
			t.Fatalf("RecordBlitzGame: %v", err)
		}
		var got []string
		if err := a.pool.QueryRow(context.Background(), `SELECT array_agg(p.name ORDER BY s.seat) FROM seats s JOIN players p USING (player_id)
			WHERE s.game_id = $1`, matchNow(t, b, reader, matches[0]).GameID).Scan(&got); err != nil {
			t.Fatalf("reading the seats: %v", err)
		}
		if want := []string{b.n("Annabel"), b.n("Bob")}; !slices.Equal(got, want) {
			t.Errorf("the seats' players = %q, want %q: Ann's member plays as Annabel", got, want)
		}
	})

	t.Run("a blitz games seats carry their players CGE account", func(t *testing.T) {
		a, _, reader, _, matches, b := blitzPlayers(t)
		seats := func() string {
			t.Helper()
			var got []string
			m := matchNow(t, b, reader, matches[0])
			if err := a.pool.QueryRow(context.Background(), `SELECT array_agg(p.name || '=' || coalesce(s.cge_user::text, '-') ORDER BY s.seat)
				FROM seats s JOIN players p USING (player_id) WHERE s.game_id = $1`, m.GameID).Scan(&got); err != nil {
				t.Fatalf("reading the seats: %v", err)
			}
			return strings.Join(got, " ")
		}
		ann, bob := cgeUser(), cgeUser()
		linkedToCGE(t, a, b.n("Ann"), ann)
		if err := a.RecordBlitzGame(context.Background(), b.slug, "2026", matches[0], 1, aGame(b.code("CGE-1"))); err != nil {
			t.Fatalf("recording the game: %v", err)
		}
		if got, want := seats(), fmt.Sprintf("%s=%d %s=-", b.n("Ann"), ann, b.n("Bob")); got != want {
			t.Errorf("the new game's seats = %q, want %q", got, want)
		}
		linkedToCGE(t, a, b.n("Bob"), bob)
		if err := a.RecordBlitzGame(context.Background(), b.slug, "2026", matches[0], 1, aGame(b.code("CGE-2"))); err != nil {
			t.Fatalf("correcting the game: %v", err)
		}
		if got, want := seats(), fmt.Sprintf("%s=%d %s=%d", b.n("Ann"), ann, b.n("Bob"), bob); got != want {
			t.Errorf("the corrected game's seats = %q, want %q", got, want)
		}
	})
}
