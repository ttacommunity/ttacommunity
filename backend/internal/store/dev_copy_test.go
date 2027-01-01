//go:build integration

package store

import (
	"context"
	"os"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// devHeld is a CGE id the old dev database held: id for the player of ours it has, under the name it had there.
type devHeld struct {
	id, player, name string
	deleted          bool
}

// makeDevCopy turns pool's database, a copy of production, into dev's, as scripts/seed-dev-db.sh does: with held as
// what the old dev database held, it runs scripts/dev-copy.sql.
func makeDevCopy(t *testing.T, pool *pgxpool.Pool, held ...devHeld) {
	t.Helper()
	ctx := context.Background()
	exec(t, pool, "making room for dev's ids", "CREATE TABLE dev_cge_ids (cge_id text, player_id bigint, name text, deleted_at timestamptz)")
	for _, h := range held {
		exec(t, pool, "dev's id for "+h.player, `
			INSERT INTO dev_cge_ids SELECT md5($1), player_id, $3, CASE WHEN $4 THEN now() END FROM players WHERE name = $2`,
			h.id, h.player, h.name, h.deleted)
	}
	sql, err := os.ReadFile("../../../scripts/dev-copy.sql")
	if err != nil {
		t.Fatal(err)
	}
	c, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Release()
	if _, err := c.Conn().PgConn().Exec(ctx, string(sql)).ReadAll(); err != nil {
		t.Fatalf("scripts/dev-copy.sql: %v", err)
	}
}

// productionID gives name's player the CGE id md5(id) production knows them by.
func productionID(t *testing.T, pool *pgxpool.Pool, id, name string, deleted bool) {
	t.Helper()
	exec(t, pool, "production's id for "+name, `
		WITH ba AS (INSERT INTO import_batches (source) VALUES ('load') RETURNING batch_id)
		INSERT INTO cge_ids (cge_id, player_id, batch_id, deleted_at)
		SELECT md5($1), player_id, batch_id, CASE WHEN $3 THEN now() END FROM players, ba WHERE name = $2`, id, name, deleted)
}

func TestADevCopyKnowsPlayersByDevsCGEIDs(t *testing.T) {
	pool := alone(t) // the copy's every CGE id changes
	ensurePlayers(t, pool, "Ann", "Ben", "Cat", "Dee", "Eve", "Fay")
	for _, name := range []string{"Ann", "Ben", "Cat"} {
		productionID(t, pool, "production "+name, name, false)
	}
	productionID(t, pool, "production Dee", "Dee", true)
	productionID(t, pool, "production Eve", "Eve", true)
	makeDevCopy(t, pool,
		devHeld{id: "dev Ann", player: "Ann", name: "ann"},
		devHeld{id: "dev someone else", player: "Ben", name: "Zed"}, // a player dev numbered as production numbered Ben
		devHeld{id: "dev Dee", player: "Dee", name: "Dee"},
		devHeld{id: "dev Fay", player: "Fay", name: "Fay"},
	)
	got := rowsOf(t, pool, `
		SELECT p.name || CASE c.cge_id WHEN md5('dev ' || p.name) THEN ' dev' WHEN md5('production ' || p.name) THEN ' production' ELSE ' other' END ||
		       CASE WHEN c.deleted_at IS NULL THEN '' ELSE ' deleted' END
		FROM cge_ids c JOIN players p USING (player_id) ORDER BY p.name`)
	// Eve deleted her CGE account and dev never knew her: the row stays, as it is what hides her.
	want := []string{"Ann dev", "Dee dev deleted", "Eve production deleted", "Fay dev"}
	if !slices.Equal(got, want) {
		t.Errorf("CGE ids = %q, want %q", got, want)
	}
}

func TestADevCopysCGESignInsAreDevsOrGone(t *testing.T) {
	pool := alone(t) // the copy's every sign-in changes
	ensurePlayers(t, pool, "Ann", "Ben", "Cat")
	addMembers(t, pool, member{Name: "Ann"}, member{Name: "Ben"}, member{Name: "Cat"})
	signsInWithCGE(t, pool, "Ann", "Ben", "Cat") // production's id for each is md5 of their name
	productionID(t, pool, "Ann", "Ann", false)
	productionID(t, pool, "Ben", "Ben", false)
	exec(t, pool, "Cat signs in with Google too", `
		INSERT INTO logins (provider, subject, username, created_at, signed_in_at, account_id)
		SELECT 'google', 'google-cat', 'Cat', now(), now(), account_id FROM logins WHERE username = 'Cat'`)
	makeDevCopy(t, pool, devHeld{id: "dev Ann", player: "Ann", name: "Ann"})

	got := rowsOf(t, pool, `
		SELECT m.tta_name || ' ' || coalesce(l.provider, 'none') || CASE WHEN l.subject = md5('dev ' || m.tta_name) THEN ' dev' ELSE '' END
		FROM accounts a JOIN members m USING (member_id) LEFT JOIN logins l USING (account_id) ORDER BY m.tta_name, l.provider`)
	// Ben, with no other way in, has no account left: signing in on dev makes him a new one.
	if want := []string{"Ann cge dev", "Cat google"}; !slices.Equal(got, want) {
		t.Errorf("accounts' sign-ins = %q, want %q", got, want)
	}
}

func TestADevCopyActsForNoneOfProductionsPlayers(t *testing.T) {
	pool := alone(t) // the copy's every queue, open game and subscription goes
	clock := playersAt
	_, _, matches, b, _ := cgeGamesFixture(t, &clock)
	players := pulsePlayers(t, pool, b.n("ann"), b.n("bob"))
	slot := pulseOpenSlot(t, pool, "season")
	for _, state := range []string{"prepared", "running", "finished", "failed"} {
		addPulseMatch(t, pool, slot, state, players[0], players[1])
	}
	exec(t, pool, "blitz games in every state", `
		INSERT INTO blitz_cge_games (match_id, number, state, starts_at, code, first) VALUES
			($1, 1, 'finished', $3, 'DONE1', 'a'), ($1, 2, 'running', $3, 'RUNS1', 'b'), ($1, 3, 'prepared', $3, 'MADE1', 'a'),
			($2, 1, 'counting', $3, NULL, NULL), ($2, 2, 'ready', NULL, NULL, NULL), ($2, 3, 'failed', $3, NULL, NULL)`,
		matches[0], matches[1], playersAt)
	const ann = "(SELECT min(member_id) FROM members)"
	for _, q := range []string{
		"INSERT INTO pulse_queue_entries (slot_id, member_id, modes) SELECT max(slot_id), " + ann + ", ARRAY['1v1'] FROM pulse_slots",
		"INSERT INTO pulse_slot_ready_pool (slot_id, member_id, modes, joined_at) SELECT max(slot_id), " + ann + ", ARRAY['1v1'], now() FROM pulse_slots",
		"INSERT INTO push_subscriptions (member_id, endpoint, p256dh, auth) SELECT " + ann + ", 'https://push.example/1', 'key', 'auth'",
		"INSERT INTO email_links (token_hash, address, return_path, created_at, expires_at) VALUES (sha256('link'), 'player@example.com', '/', now(), now())",
		"INSERT INTO cge_sign_up_tournaments (cge_tournament, name, cge_state, read_at, asked_at) VALUES (1, 'Spring Cup', 'preparing', now(), now())",
		"INSERT INTO cge_sign_up_stages (cge_tournament, stage_number, cge_state, players_read_at) VALUES (1, 1, 'preparing', now())",
		"INSERT INTO cge_sign_ups (cge_tournament, stage_number, place, cge_id, login, status, changed_at) VALUES (1, 1, 1, 'theirs', 'Ann', 'joined', now())",
		"INSERT INTO notification_endpoints (name, url, events, created_at) VALUES ('posts', 'https://discord.com/api/webhooks/100000000000000001/invented', ARRAY['sign_up'], now())",
		"INSERT INTO feeds (source, kind, remote_id, created_at) VALUES ('streamer', 'twitch', '1001', now()), ('https://news.example/rss', 'rss', NULL, now())",
	} {
		exec(t, pool, "what production holds", q)
	}
	makeDevCopy(t, pool)

	for _, tt := range []struct {
		name, q string
		want    []string
	}{
		{"Pulse's matches", "SELECT state FROM pulse_matches ORDER BY 1", []string{"failed", "finished"}},
		{"blitz games", "SELECT state FROM blitz_cge_games ORDER BY 1", []string{"failed", "finished"}},
		{"feeds", "SELECT kind FROM feeds", []string{"rss"}},
		{"tables with rows", `
			SELECT 'queue' FROM pulse_queue_entries UNION SELECT 'ready pool' FROM pulse_slot_ready_pool
			UNION SELECT 'push' FROM push_subscriptions UNION SELECT 'sessions' FROM player_sessions UNION SELECT 'email links' FROM email_links
			UNION SELECT 'sign-ups' FROM cge_sign_up_tournaments UNION SELECT 'endpoints' FROM notification_endpoints
			UNION SELECT 'outbox' FROM notification_outbox UNION SELECT 'dev ids' FROM pg_class WHERE relname = 'dev_cge_ids'`, nil},
	} {
		if got := rowsOf(t, pool, tt.q); !slices.Equal(got, tt.want) {
			t.Errorf("%s = %q, want %q", tt.name, got, tt.want)
		}
	}
}
