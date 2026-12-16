//go:build integration

package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// pulsePlayers adds a player for each name and returns their ids in order.
func pulsePlayers(t *testing.T, pool *pgxpool.Pool, names ...string) []int64 {
	t.Helper()
	ensurePlayers(t, pool, names...)
	ids := make([]int64, len(names))
	for i, name := range names {
		if err := pool.QueryRow(context.Background(), "SELECT player_id FROM players WHERE name = $1", name).Scan(&ids[i]); err != nil {
			t.Fatalf("reading player %s: %v", name, err)
		}
	}
	return ids
}

// pulseOpenSlot adds a season named slug with one open slot, at a time no other test's slot has, and returns the slot.
func pulseOpenSlot(t *testing.T, pool *pgxpool.Pool, slug string, apart int64) int64 {
	t.Helper()
	var slot int64
	err := pool.QueryRow(context.Background(), `
		WITH s AS (INSERT INTO pulse_seasons (slug, name, starts_at, ends_at)
		           VALUES ($1, $1, '2040-01-01T00:00:00Z', '2040-04-01T00:00:00Z') RETURNING season_id)
		INSERT INTO pulse_slots (season_id, starts_at)
		SELECT season_id, '2040-01-02T00:00:00Z'::timestamptz + make_interval(secs => $2) FROM s RETURNING slot_id`, slug, apart).Scan(&slot)
	if err != nil {
		t.Fatalf("adding a season and slot: %v", err)
	}
	return slot
}

func TestDeletingAnAccountForgetsThePlayersPulseData(t *testing.T) {
	pool, a, p, b := playersFixture(t)
	ctx := context.Background()
	ids := pulsePlayers(t, pool, b.n("ann"), b.n("ben"))
	ann, ben := ids[0], ids[1]
	member, err := a.AddMember(ctx, Member{Name: b.n("ann"), DiscordName: b.n("ann_discord"), Zone: "Pacific/Auckland"})
	if err != nil {
		t.Fatalf("AddMember: %v", err)
	}
	exec(t, pool, "linking the member to its player", "UPDATE members SET player_id = $1 WHERE member_id = $2", ann, member)
	signedIn(t, p, discordID(b.id("100000000000000001"), b.n("ann_discord"), ""), b.n("token"))
	slot := pulseOpenSlot(t, pool, "s"+b.id("1"), ann)
	exec(t, pool, "ann's push subscription", "INSERT INTO pulse_push_subscriptions (player_id, endpoint, p256dh, auth) VALUES ($1, $2, 'key', 'auth')", ann, "https://push.example/"+b.n("ann"))
	exec(t, pool, "ann's preferences", "INSERT INTO pulse_player_preferences (player_id, modes, notify_discord) VALUES ($1, ARRAY['1v1'], true)", ann)
	exec(t, pool, "ann's queue entry", "INSERT INTO pulse_queue_entries (slot_id, player_id, cge_login, modes) VALUES ($1, $2, $3, ARRAY['1v1'])", slot, ann, b.n("ann"))
	exec(t, pool, "ben's preferences, with ann his only partner",
		"INSERT INTO pulse_player_preferences (player_id, modes, partner_player_id, partner_player_ids) VALUES ($1, ARRAY['1v1', '2v2_fixed'], $2, ARRAY[$2::bigint])", ben, ann)
	exec(t, pool, "their team, with ann's proposal waiting",
		"INSERT INTO pulse_teams (player_a_id, player_b_id, name, proposed_name, proposed_by, proposed_at) VALUES (least($1::bigint, $2), greatest($1::bigint, $2), $3, $4, $1, now())",
		ann, ben, b.n("Agreed"), b.n("Proposed"))

	if err := p.DeleteAccount(ctx, tokenHash(b.n("token")), signInAt); err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}

	left := func(q string, args ...any) (n int) {
		t.Helper()
		if err := pool.QueryRow(ctx, q, args...).Scan(&n); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return n
	}
	for _, table := range []string{"pulse_push_subscriptions", "pulse_player_preferences", "pulse_queue_entries"} {
		if n := left("SELECT count(*) FROM "+table+" WHERE player_id = $1", ann); n != 0 {
			t.Errorf("%s rows left for the deleted account's player = %d, want 0", table, n)
		}
	}
	var partners []int64
	var partner *int64
	var modes []string
	if err := pool.QueryRow(ctx, "SELECT partner_player_ids, partner_player_id, modes FROM pulse_player_preferences WHERE player_id = $1", ben).Scan(&partners, &partner, &modes); err != nil {
		t.Fatalf("reading ben's preferences: %v", err)
	}
	if len(partners) != 0 || partner != nil || len(modes) != 1 || modes[0] != "1v1" {
		t.Errorf("ben's partners, partner and modes = %v %v %v, want none, none and 1v1 alone", partners, partner, modes)
	}
	var name string
	var proposed *string
	if err := pool.QueryRow(ctx, "SELECT name, proposed_name FROM pulse_teams WHERE $1 IN (player_a_id, player_b_id) AND $2 IN (player_a_id, player_b_id)", ann, ben).Scan(&name, &proposed); err != nil {
		t.Fatalf("reading the team: %v", err)
	}
	if name != b.n("Agreed") || proposed != nil {
		t.Errorf("team name and proposal = %q %v, want the agreed name kept and no proposal", name, proposed)
	}
}

func TestPulseShowsAHiddenPlayerOnlyAsDeleted(t *testing.T) {
	pool := shared(t)
	ctx := context.Background()
	n := names()
	ids := pulsePlayers(t, pool, n("ann"), n("ben"))
	ann, ben := ids[0], ids[1]
	slug := "s" + snowflake()
	slot := pulseOpenSlot(t, pool, slug, ann)
	exec(t, pool, "a finished match ben created and reported", `
		WITH m AS (INSERT INTO pulse_matches (season_id, slot_id, mode, reference, game_name, state, finished_at, manual, creator_player_id, reported_by_player_id)
		           SELECT season_id, slot_id, '1v1', $1, 'Pulse game', 'finished', now(), true, $3, $3 FROM pulse_slots WHERE slot_id = $2 RETURNING match_id)
		INSERT INTO pulse_match_players (match_id, seat, player_id, cge_login, result, standing, score)
		SELECT match_id, seat, player, login, 'finished', seat, 100 - seat FROM m, (VALUES (1, $4::bigint, $6), (2, $3::bigint, $5)) AS s(seat, player, login)`,
		"ref-"+slug, slot, ben, ann, n("ben"), n("ann"))
	hideAccount(t, pool, n("ben"), "deleted")
	r := NewRatingsReader(asReader(t, pool))

	matches, err := r.PulseMatches(ctx, slug, "", 10)
	if err != nil || len(matches) != 1 {
		t.Fatalf("PulseMatches = %d matches, %v; want the one", len(matches), err)
	}
	m := matches[0]
	if len(m.Players) != 2 || m.Players[0].PlayerName != n("ann") || m.Players[1].PlayerName != DeletedPlayer {
		t.Errorf("seats = %+v, want ann by name and ben as %q", m.Players, DeletedPlayer)
	}
	if m.CreatorName == nil || *m.CreatorName != DeletedPlayer || m.ReportedByName == nil || *m.ReportedByName != DeletedPlayer {
		t.Errorf("creator and reporter = %v %v, want both %q", m.CreatorName, m.ReportedByName, DeletedPlayer)
	}

	board, err := r.PulseLeaderboard(ctx, slug, "1v1", signInAt)
	if err != nil {
		t.Fatalf("PulseLeaderboard: %v", err)
	}
	if len(board.Individual) != 1 || board.Individual[0].Name != n("ann") {
		t.Errorf("standings = %+v, want ann alone: a hidden player has no row", board.Individual)
	}
}

func TestKeptDataListsWhatPulseHoldsOfThePlayer(t *testing.T) {
	pool, a, p, b := playersFixture(t)
	ctx := context.Background()
	ids := pulsePlayers(t, pool, b.n("ann"), b.n("ben"))
	ann, ben := ids[0], ids[1]
	member, err := a.AddMember(ctx, Member{Name: b.n("ann"), DiscordName: b.n("ann_discord"), Zone: "Pacific/Auckland"})
	if err != nil {
		t.Fatalf("AddMember: %v", err)
	}
	exec(t, pool, "linking the member to its player", "UPDATE members SET player_id = $1 WHERE member_id = $2", ann, member)
	signedIn(t, p, discordID(b.id("100000000000000001"), b.n("ann_discord"), ""), b.n("token"))

	if k, err := p.KeptData(ctx, tokenHash(b.n("token")), signInAt); err != nil || k.Pulse == nil || len(k.Pulse.Modes)+len(k.Pulse.PushDevices)+len(k.Pulse.Teams) != 0 {
		t.Fatalf("KeptData before Pulse holds anything = %+v, %v; want an empty Pulse part", k.Pulse, err)
	}

	slot := pulseOpenSlot(t, pool, "s"+b.id("1"), ann)
	exec(t, pool, "a push subscription", "INSERT INTO pulse_push_subscriptions (player_id, endpoint, p256dh, auth, created_at) VALUES ($1, $2, 'key', 'auth', '2031-02-01T10:00:00Z')", ann, "https://push.example/"+b.n("ann"))
	exec(t, pool, "preferences", `INSERT INTO pulse_player_preferences (player_id, modes, fallback_modes, partner_player_id, partner_player_ids, auto_requeue, notify_discord)
		VALUES ($1, ARRAY['2v2_fixed'], ARRAY['1v1'], $2, ARRAY[$2::bigint], true, true)`, ann, ben)
	exec(t, pool, "a queue entry", "INSERT INTO pulse_queue_entries (slot_id, player_id, cge_login, modes) VALUES ($1, $2, $3, ARRAY['1v1'])", slot, ann, b.n("ann"))
	exec(t, pool, "a team", "INSERT INTO pulse_teams (player_a_id, player_b_id, name) VALUES (least($1::bigint, $2), greatest($1::bigint, $2), $3)", ann, ben, b.n("Agreed"))

	k, err := p.KeptData(ctx, tokenHash(b.n("token")), signInAt)
	if err != nil || k.Pulse == nil {
		t.Fatalf("KeptData = %+v, %v; want a Pulse part", k.Pulse, err)
	}
	got := *k.Pulse
	if !slices.Equal(got.Modes, []string{"2v2_fixed"}) || !slices.Equal(got.FallbackModes, []string{"1v1"}) || !slices.Equal(got.Partners, []string{b.n("ben")}) || !got.StayQueued || !got.DiscordAlerts {
		t.Errorf("preferences = %+v, want 2v2_fixed, fallback 1v1, partner ben, staying queued, Discord alerts", got)
	}
	if len(got.PushDevices) != 1 || !got.PushDevices[0].Equal(day("2031-02-01").Add(10*time.Hour)) || len(got.QueuedFor) != 1 || !slices.Equal(got.Teams, []string{b.n("Agreed")}) {
		t.Errorf("devices, queue and teams = %v %v %v, want one device of 1 Feb 2031 10:00, one slot and the team", got.PushDevices, got.QueuedFor, got.Teams)
	}
}

// pulseMember adds a player named name with a member linked to it, signs the member in, and returns the player's
// id and the session's token hash.
func pulseMember(t *testing.T, pool *pgxpool.Pool, a *AdminStore, p *PlayerStore, b built, name string) (int64, []byte) {
	t.Helper()
	player := pulsePlayers(t, pool, b.n(name))[0]
	member, err := a.AddMember(context.Background(), Member{Name: b.n(name), DiscordName: b.n(name + "_discord"), Zone: "Pacific/Auckland"})
	if err != nil {
		t.Fatalf("AddMember: %v", err)
	}
	exec(t, pool, "linking the member to its player", "UPDATE members SET player_id = $1 WHERE member_id = $2", player, member)
	signedIn(t, p, discordID(b.id("100000000000000009"), b.n(name+"_discord"), ""), b.n(name+"-token"))
	return player, tokenHash(b.n(name + "-token"))
}

func TestAPlayerKeepsTheirFiveNewestPushSubscriptions(t *testing.T) {
	pool, a, p, b := playersFixture(t)
	ctx := context.Background()
	ann, session := pulseMember(t, pool, a, p, b, "ann")
	for i := range 7 {
		endpoint := fmt.Sprintf("https://push.example/%s/%d", b.n("ann"), i)
		if err := p.SavePulsePushSubscription(ctx, session, endpoint, "key", "auth", signInAt.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatalf("saving subscription %d: %v", i, err)
		}
	}
	got := rowsOf(t, pool, fmt.Sprintf("SELECT right(endpoint, 1) FROM pulse_push_subscriptions WHERE player_id = %d ORDER BY 1", ann))
	if want := []string{"2", "3", "4", "5", "6"}; !slices.Equal(got, want) {
		t.Errorf("subscriptions kept = %v, want the five newest %v", got, want)
	}
}

func TestPushSubscriptionRefusals(t *testing.T) {
	pool, a, p, b := playersFixture(t)
	ctx := context.Background()
	ann, session := pulseMember(t, pool, a, p, b, "ann")
	endpoint := "https://push.example/" + b.n("ann")
	if err := p.SavePulsePushSubscription(ctx, session, endpoint, "key", "auth", signInAt); err != nil {
		t.Fatalf("saving a subscription: %v", err)
	}
	long := strings.Repeat("k", 300)
	tests := []struct {
		name string
		do   func() error
	}{
		{"removing with no endpoint named", func() error { return p.DeletePulsePushSubscription(ctx, session, "", signInAt) }},
		{"a key far longer than a key is", func() error { return p.SavePulsePushSubscription(ctx, session, endpoint+"/2", long, "auth", signInAt) }},
		{"an auth secret far longer than one is", func() error { return p.SavePulsePushSubscription(ctx, session, endpoint+"/3", "key", long, signInAt) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.do(); !errors.Is(err, ErrPulseBadPush) {
				t.Errorf("err = %v, want ErrPulseBadPush", err)
			}
			if got := rowsOf(t, pool, fmt.Sprintf("SELECT endpoint FROM pulse_push_subscriptions WHERE player_id = %d", ann)); !slices.Equal(got, []string{endpoint}) {
				t.Errorf("subscriptions = %v, want the one saved, untouched", got)
			}
		})
	}
}
