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
func pulseOpenSlot(t *testing.T, pool *pgxpool.Pool, slug string) int64 {
	t.Helper()
	var slot int64
	err := pool.QueryRow(context.Background(), `
		WITH s AS (INSERT INTO pulse_seasons (slug, name, starts_at, ends_at)
		           VALUES ($1, $1, '2040-01-01T00:00:00Z', '2040-04-01T00:00:00Z') RETURNING season_id)
		INSERT INTO pulse_slots (season_id, starts_at)
		SELECT season_id, '2040-01-02T00:00:00Z'::timestamptz + make_interval(mins => 3 * nextval(pg_get_serial_sequence('pulse_slots', 'slot_id'))::int)
		FROM s RETURNING slot_id`, slug).Scan(&slot)
	if err != nil {
		t.Fatalf("adding a season and slot: %v", err)
	}
	return slot
}

// addPulseMatch adds a 1v1 match in state to slot, first in seat 1 and second in seat 2.
func addPulseMatch(t *testing.T, pool *pgxpool.Pool, slot int64, state string, first, second int64) {
	t.Helper()
	exec(t, pool, "a "+state+" match", `
		WITH m AS (INSERT INTO pulse_matches (season_id, slot_id, mode, reference, game_name, state)
		           SELECT season_id, slot_id, '1v1', $1, 'Pulse game', $3 FROM pulse_slots WHERE slot_id = $2 RETURNING match_id)
		INSERT INTO pulse_match_players (match_id, seat, player_id)
		SELECT match_id, seat, player FROM m, (VALUES (1, $4::bigint), (2, $5::bigint)) AS s(seat, player)`,
		"m-"+snowflake(), slot, state, first, second)
}

// pulseMember adds a member named name with their player and a CGE account that owns the expansion, signed in, and
// returns the member's id and the session's token hash.
func pulseMember(t *testing.T, a *AdminStore, p *PlayerStore, b built, name string) (int64, []byte) {
	t.Helper()
	pool := p.pool
	addMembers(t, a.pool.(*pgxpool.Pool), member{Name: b.n(name), DiscordName: b.n(name + "_discord"), Zone: "Pacific/Auckland"})
	l := addSignedIn(t, pool, discordID("", b.n(name+"_discord"), ""), b.n(name+"-token"))
	approved(t, a, p, l, b.n(name))
	var member int64
	if err := pool.QueryRow(context.Background(), "SELECT member_id FROM accounts WHERE account_id = $1", l.ID).Scan(&member); err != nil {
		t.Fatalf("reading the member: %v", err)
	}
	if _, err := a.pool.Exec(context.Background(), `
		WITH p AS (INSERT INTO players (name) VALUES ($1) ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name RETURNING player_id)
		UPDATE members SET player_id = (SELECT player_id FROM p) WHERE member_id = $2`, b.n(name), member); err != nil {
		t.Fatalf("giving the member its player, as a CGE link does: %v", err)
	}
	exec(t, pool, "connecting a CGE account that owns the expansion", `
		INSERT INTO logins (account_id, provider, subject, username, created_at, signed_in_at, owns_expansion)
		VALUES ($1, 'cge', md5($2), $2, $3, $3, true)`, l.ID, b.n(name), signInAt)
	return member, tokenHash(b.n(name + "-token"))
}

// pulsePlayer is the player named as member is, linked to it, returning the player's id.
func pulsePlayer(t *testing.T, pool *pgxpool.Pool, b built, name string, member int64) int64 {
	t.Helper()
	player := pulsePlayers(t, pool, b.n(name))[0]
	exec(t, pool, "linking the member to its player", "UPDATE members SET player_id = $1 WHERE member_id = $2", player, member)
	return player
}

func TestDeletingAnAccountForgetsTheMemberInPulse(t *testing.T) {
	pool, a, p, b := playersFixture(t)
	ctx := context.Background()
	ann, session := pulseMember(t, a, p, b, "ann")
	ben, _ := pulseMember(t, a, p, b, "benny")
	annPlayer, benPlayer := pulsePlayer(t, pool, b, "ann", ann), pulsePlayer(t, pool, b, "benny", ben)
	slot := pulseOpenSlot(t, pool, "s"+b.id("1"))
	exec(t, pool, "ann's push subscription", "INSERT INTO push_subscriptions (member_id, endpoint, p256dh, auth) VALUES ($1, $2, 'key', 'auth')", ann, "https://push.example/"+b.n("ann"))
	exec(t, pool, "ann's preferences", "INSERT INTO pulse_preferences (member_id, modes, notify_discord) VALUES ($1, ARRAY['1v1'], true)", ann)
	exec(t, pool, "ann's queue entry", "INSERT INTO pulse_queue_entries (slot_id, member_id, modes) VALUES ($1, $2, ARRAY['1v1'])", slot, ann)
	exec(t, pool, "ben's preferences, with ann his only partner",
		"INSERT INTO pulse_preferences (member_id, modes, partner_player_ids) VALUES ($1, ARRAY['1v1', '2v2_fixed'], ARRAY[$2::bigint])", ben, annPlayer)
	exec(t, pool, "their team, with ann's proposal waiting",
		"INSERT INTO pulse_teams (player_a_id, player_b_id, name, proposed_name, proposed_by, proposed_at) VALUES (least($1::bigint, $2), greatest($1::bigint, $2), $3, $4, $1, now())",
		annPlayer, benPlayer, b.n("Agreed"), b.n("Proposed"))

	if err := p.DeleteAccount(ctx, session, signInAt); err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}

	for _, table := range []string{"push_subscriptions", "pulse_preferences", "pulse_queue_entries"} {
		if left := rowsOf(t, pool, fmt.Sprintf("SELECT 1 FROM %s WHERE member_id = %d", table, ann)); len(left) != 0 {
			t.Errorf("%s rows left for the deleted account's member = %d, want 0", table, len(left))
		}
	}
	var partners []int64
	var modes []string
	if err := pool.QueryRow(ctx, "SELECT partner_player_ids, modes FROM pulse_preferences WHERE member_id = $1", ben).Scan(&partners, &modes); err != nil {
		t.Fatalf("reading ben's preferences: %v", err)
	}
	if len(partners) != 0 || !slices.Equal(modes, []string{"1v1"}) {
		t.Errorf("ben's partners and modes = %v %v, want none and 1v1 alone", partners, modes)
	}
	var name string
	var proposed *string
	if err := pool.QueryRow(ctx, "SELECT name, proposed_name FROM pulse_teams WHERE $1 IN (player_a_id, player_b_id)", annPlayer).Scan(&name, &proposed); err != nil {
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
	slot := pulseOpenSlot(t, pool, slug)
	exec(t, pool, "a finished match of theirs", `
		WITH m AS (INSERT INTO pulse_matches (season_id, slot_id, mode, reference, game_name, state, finished_at)
		           SELECT season_id, slot_id, '1v1', $1, 'Pulse game', 'finished', now() FROM pulse_slots WHERE slot_id = $2 RETURNING match_id)
		INSERT INTO pulse_match_players (match_id, seat, player_id, result, standing, score)
		SELECT match_id, seat, player, 'finished', seat, 100 - seat FROM m, (VALUES (1, $4::bigint), (2, $3::bigint)) AS s(seat, player)`,
		"ref-"+slug, slot, ben, ann)
	hideAccount(t, pool, n("ben"), "deleted")
	r := NewRatingsReader(asReader(t, pool))

	matches, err := r.PulseMatches(ctx, slug, "", 10, signInAt)
	if err != nil || len(matches) != 1 {
		t.Fatalf("PulseMatches = %d matches, %v; want the one", len(matches), err)
	}
	m := matches[0]
	if len(m.Players) != 2 || m.Players[0].PlayerName != n("ann") || m.Players[1].PlayerName != DeletedPlayer {
		t.Errorf("seats = %+v, want ann by name and ben as %q", m.Players, DeletedPlayer)
	}

	board, err := r.PulseLeaderboard(ctx, slug, "1v1", signInAt)
	if err != nil {
		t.Fatalf("PulseLeaderboard: %v", err)
	}
	if len(board.Individual) != 1 || board.Individual[0].Name != n("ann") {
		t.Errorf("standings = %+v, want ann alone: a hidden player has no row", board.Individual)
	}
}

func TestKeptDataListsWhatPulseHoldsOfTheMember(t *testing.T) {
	pool, a, p, b := playersFixture(t)
	ctx := context.Background()
	ann, session := pulseMember(t, a, p, b, "ann")
	ben, _ := pulseMember(t, a, p, b, "benny")

	if k, err := p.KeptData(ctx, session, signInAt); err != nil || k.Pulse == nil || len(k.Pulse.Modes)+len(k.Pulse.PushDevices)+len(k.Pulse.Teams) != 0 {
		t.Fatalf("KeptData before Pulse holds anything = %+v, %v; want an empty Pulse part", k.Pulse, err)
	}

	annPlayer, benPlayer := pulsePlayer(t, pool, b, "ann", ann), pulsePlayer(t, pool, b, "benny", ben)
	slot := pulseOpenSlot(t, pool, "s"+b.id("1"))
	exec(t, pool, "a push subscription", "INSERT INTO push_subscriptions (member_id, endpoint, p256dh, auth, created_at) VALUES ($1, $2, 'key', 'auth', '2031-02-01T10:00:00Z')", ann, "https://push.example/"+b.n("ann"))
	exec(t, pool, "preferences", `INSERT INTO pulse_preferences (member_id, modes, fallback_modes, partner_player_ids, auto_requeue, notify_discord)
		VALUES ($1, ARRAY['2v2_fixed'], ARRAY['1v1'], ARRAY[$2::bigint], true, true)`, ann, benPlayer)
	exec(t, pool, "a queue entry", "INSERT INTO pulse_queue_entries (slot_id, member_id, modes) VALUES ($1, $2, ARRAY['1v1'])", slot, ann)
	exec(t, pool, "a team", "INSERT INTO pulse_teams (player_a_id, player_b_id, name) VALUES (least($1::bigint, $2), greatest($1::bigint, $2), $3)", annPlayer, benPlayer, b.n("Agreed"))

	k, err := p.KeptData(ctx, session, signInAt)
	if err != nil || k.Pulse == nil {
		t.Fatalf("KeptData = %+v, %v; want a Pulse part", k.Pulse, err)
	}
	got := *k.Pulse
	if !slices.Equal(got.Modes, []string{"2v2_fixed"}) || !slices.Equal(got.FallbackModes, []string{"1v1"}) || !slices.Equal(got.Partners, []string{b.n("benny")}) || !got.StayQueued || !got.DiscordAlerts {
		t.Errorf("preferences = %+v, want 2v2_fixed, fallback 1v1, partner benny, staying queued, Discord alerts", got)
	}
	if len(got.PushDevices) != 1 || !got.PushDevices[0].Equal(day("2031-02-01").Add(10*time.Hour)) || len(got.QueuedFor) != 1 || !slices.Equal(got.Teams, []string{b.n("Agreed")}) {
		t.Errorf("devices, queue and teams = %v %v %v, want one device of 1 Feb 2031 10:00, one slot and the team", got.PushDevices, got.QueuedFor, got.Teams)
	}
}

func TestAMemberKeepsTheirFiveNewestPushSubscriptions(t *testing.T) {
	pool, a, p, b := playersFixture(t)
	ctx := context.Background()
	ann, session := pulseMember(t, a, p, b, "ann")
	for i := range 7 {
		endpoint := fmt.Sprintf("https://push.example/%s/%d", b.n("ann"), i)
		if err := p.SavePushSubscription(ctx, session, endpoint, "key", "auth", signInAt.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatalf("saving subscription %d: %v", i, err)
		}
	}
	got := rowsOf(t, pool, fmt.Sprintf("SELECT right(endpoint, 1) FROM push_subscriptions WHERE member_id = %d ORDER BY 1", ann))
	if want := []string{"2", "3", "4", "5", "6"}; !slices.Equal(got, want) {
		t.Errorf("subscriptions kept = %v, want the five newest %v", got, want)
	}
}

func TestPushSubscriptionRefusals(t *testing.T) {
	pool, a, p, b := playersFixture(t)
	ctx := context.Background()
	ann, session := pulseMember(t, a, p, b, "ann")
	endpoint := "https://push.example/" + b.n("ann")
	if err := p.SavePushSubscription(ctx, session, endpoint, "key", "auth", signInAt); err != nil {
		t.Fatalf("saving a subscription: %v", err)
	}
	long := strings.Repeat("k", 300)
	tests := []struct {
		name string
		do   func() error
	}{
		{"removing with no endpoint named", func() error { return p.DeletePushSubscription(ctx, session, "", signInAt) }},
		{"a key far longer than a key is", func() error { return p.SavePushSubscription(ctx, session, endpoint+"/2", long, "auth", signInAt) }},
		{"an auth secret far longer than one is", func() error { return p.SavePushSubscription(ctx, session, endpoint+"/3", "key", long, signInAt) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.do(); !errors.Is(err, ErrPulseBadPush) {
				t.Errorf("err = %v, want ErrPulseBadPush", err)
			}
			if got := rowsOf(t, pool, fmt.Sprintf("SELECT endpoint FROM push_subscriptions WHERE member_id = %d", ann)); !slices.Equal(got, []string{endpoint}) {
				t.Errorf("subscriptions = %v, want the one saved, untouched", got)
			}
		})
	}
}

func TestAPulseBoardIsRatedAgainOnlyWhenSomethingChanged(t *testing.T) {
	pool := shared(t)
	ctx := context.Background()
	n := names()
	ids := pulsePlayers(t, pool, n("ann"), n("ben"))
	slug := "s" + snowflake()
	slot := pulseOpenSlot(t, pool, slug)
	finish := func(reference string, winner, loser int64) {
		t.Helper()
		exec(t, pool, "a finished match", `
			WITH m AS (INSERT INTO pulse_matches (season_id, slot_id, mode, reference, game_name, state, finished_at)
			           SELECT season_id, slot_id, '1v1', $1, 'Pulse game', 'finished', now() FROM pulse_slots WHERE slot_id = $2 RETURNING match_id)
			INSERT INTO pulse_match_players (match_id, seat, player_id, result, standing, score)
			SELECT match_id, seat, player, 'finished', seat, 100 - seat FROM m, (VALUES (1, $3::bigint), (2, $4::bigint)) AS s(seat, player)`,
			reference, slot, winner, loser)
	}
	finish("a-"+slug, ids[0], ids[1])
	r := NewRatingsReader(asReader(t, pool))
	at := signInAt
	board := func(at time.Time) PulseLeaderboard {
		t.Helper()
		b, err := r.PulseLeaderboard(ctx, slug, "1v1", at)
		if err != nil {
			t.Fatalf("PulseLeaderboard: %v", err)
		}
		return b
	}

	first := board(at)
	board(at.Add(time.Minute))
	others := pulsePlayers(t, pool, n("cat"), n("dan"))
	exec(t, pool, "a team that never played this season is renamed", `
		INSERT INTO pulse_teams (player_a_id, player_b_id, name, created_at, updated_at) VALUES (least($1::bigint, $2::bigint), greatest($1::bigint, $2::bigint), $3, now(), now())`,
		others[0], others[1], n("Elsewhere"))
	if _, err := r.PulseMatches(ctx, slug, "1v1", 10, at.Add(2*time.Minute)); err != nil {
		t.Fatalf("PulseMatches: %v", err)
	}
	if got := r.pulseRated.Load(); got != 1 {
		t.Errorf("the season was rated %d times for three requests with nothing of its own changed, want once", got)
	}

	finish("b-"+slug, ids[1], ids[0])
	if second := board(at.Add(3 * time.Minute)); r.pulseRated.Load() != 2 || second.Individual[0].Rating == first.Individual[0].Rating {
		t.Errorf("after another match finished: rated %d times, leader's rating %.1f as before %.1f; want a second rating and new figures",
			r.pulseRated.Load(), second.Individual[0].Rating, first.Individual[0].Rating)
	}
	board(at.Add(2 * time.Hour))
	if got := r.pulseRated.Load(); got != 3 {
		t.Errorf("rated %d times after an hour passed, want a third: the inactivity penalty moves with time", got)
	}
}

func TestPulseMatchesSayWhichAgeARunningGameIsIn(t *testing.T) {
	pool := shared(t)
	n := names()
	ids := pulsePlayers(t, pool, n("ann"), n("ben"))
	slug := "s" + snowflake()
	slot := pulseOpenSlot(t, pool, slug)
	exec(t, pool, "a running match in Age II", `
		WITH m AS (INSERT INTO pulse_matches (season_id, slot_id, mode, reference, game_name, state, started_at, age)
		           SELECT season_id, slot_id, '1v1', $1, 'Pulse game', 'running', now(), 'II' FROM pulse_slots WHERE slot_id = $2 RETURNING match_id)
		INSERT INTO pulse_match_players (match_id, seat, player_id) SELECT match_id, seat, player FROM m, (VALUES (1, $3::bigint), (2, $4::bigint)) AS s(seat, player)`,
		"r-"+slug, slot, ids[0], ids[1])

	matches, err := NewRatingsReader(asReader(t, pool)).PulseMatches(context.Background(), slug, "", 10, signInAt)
	if err != nil {
		t.Fatalf("PulseMatches: %v", err)
	}
	if len(matches) != 1 || matches[0].Age == nil || *matches[0].Age != "II" {
		t.Errorf("matches = %+v, want the one running match in Age II", matches)
	}
}

func TestPulseMatchesInOneState(t *testing.T) {
	pool := shared(t)
	n := names()
	ids := pulsePlayers(t, pool, n("ann"), n("ben"))
	slug := "s" + snowflake()
	slot := pulseOpenSlot(t, pool, slug)
	for _, state := range []string{"finished", "running", "failed"} {
		addPulseMatch(t, pool, slot, state, ids[0], ids[1])
	}
	r := NewRatingsReader(asReader(t, pool))
	for _, tt := range []struct {
		state string
		want  int
	}{{"finished", 1}, {"failed", 1}, {"cancelled", 0}, {"", 3}} {
		t.Run("state "+tt.state, func(t *testing.T) {
			got, err := r.PulseMatchesPage(context.Background(), PulseMatchFilter{SeasonSlug: slug, State: tt.state}, signInAt)
			if err != nil {
				t.Fatalf("PulseMatchesPage: %v", err)
			}
			if got.Total != tt.want || len(got.Matches) != tt.want {
				t.Errorf("total = %d, matches = %d, want %d of each", got.Total, len(got.Matches), tt.want)
			}
		})
	}
}

func TestPulseMatchesOpenOnThePageHoldingAGame(t *testing.T) {
	pool := shared(t)
	n := names()
	ids := pulsePlayers(t, pool, n("ann"), n("ben"))
	slug := "s" + snowflake()
	slot := pulseOpenSlot(t, pool, slug)
	for range 5 {
		addPulseMatch(t, pool, slot, "finished", ids[0], ids[1])
	}
	addPulseMatch(t, pool, slot, "failed", ids[0], ids[1])
	r := NewRatingsReader(asReader(t, pool))
	all, err := r.PulseMatches(context.Background(), slug, "", 10, signInAt)
	if err != nil || len(all) != 6 {
		t.Fatalf("PulseMatches = %d matches, %v; want 6", len(all), err)
	}
	failed, newest, oldest := all[0].MatchID, all[1].MatchID, all[5].MatchID
	for _, tt := range []struct {
		name string
		game int64
		want int
	}{{"the newest", newest, 1}, {"the oldest", oldest, 3}, {"one the filters leave out", failed, 1}} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := r.PulseMatchesPage(context.Background(), PulseMatchFilter{SeasonSlug: slug, State: "finished", Game: tt.game, Limit: 2}, signInAt)
			if err != nil {
				t.Fatalf("PulseMatchesPage: %v", err)
			}
			holds := slices.ContainsFunc(got.Matches, func(m PulseMatchRow) bool { return m.MatchID == tt.game })
			if got.Page != tt.want || holds != (tt.game != failed) {
				t.Errorf("page = %d, holds the game = %t; want page %d", got.Page, holds, tt.want)
			}
		})
	}
}

func TestPulsePlayersAreThoseWhoFinishedAMatch(t *testing.T) {
	pool := shared(t)
	n := names()
	ids := pulsePlayers(t, pool, n("ann"), n("ben"), n("cat"), n("dan"))
	slot := pulseOpenSlot(t, pool, "s"+snowflake())
	addPulseMatch(t, pool, slot, "finished", ids[0], ids[1])
	addPulseMatch(t, pool, slot, "finished", ids[0], ids[1])
	addPulseMatch(t, pool, slot, "failed", ids[2], ids[3])
	hideAccount(t, pool, n("ben"), "banned")

	got, err := NewRatingsReader(asReader(t, pool)).PulsePlayers(context.Background())
	if err != nil {
		t.Fatalf("PulsePlayers: %v", err)
	}
	for _, tt := range []struct {
		name string
		want int
	}{{"ann", 1}, {"ben", 0}, {"cat", 0}} {
		count := 0
		for _, p := range got {
			if p == n(tt.name) {
				count++
			}
		}
		if count != tt.want {
			t.Errorf("%s is listed %d times, want %d", tt.name, count, tt.want)
		}
	}
}

func TestPulseMatchesPlaceARuledForfeitLast(t *testing.T) {
	pool := shared(t)
	n := names()
	ids := pulsePlayers(t, pool, n("ann"), n("ben"))
	slug := "s" + snowflake()
	slot := pulseOpenSlot(t, pool, slug)
	exec(t, pool, "a finished match whose winner forfeited by ruling", `
		WITH m AS (INSERT INTO pulse_matches (season_id, slot_id, mode, reference, game_name, state, started_at, finished_at, ruling_forfeit_player_id, ruled_at)
		           SELECT season_id, slot_id, '1v1', $1, 'Pulse game', 'finished', now(), now(), $3, now() FROM pulse_slots WHERE slot_id = $2 RETURNING match_id)
		INSERT INTO pulse_match_players (match_id, seat, player_id, result, standing, score)
		SELECT match_id, seat, player, 'finished', standing, 100 FROM m, (VALUES (1, $3::bigint, 1), (2, $4::bigint, 2)) AS s(seat, player, standing)`,
		"r-"+slug, slot, ids[0], ids[1])

	matches, err := NewRatingsReader(asReader(t, pool)).PulseMatches(context.Background(), slug, "", 10, signInAt)
	if err != nil || len(matches) != 1 || len(matches[0].Players) != 2 {
		t.Fatalf("PulseMatches = %+v, %v; want the one match with both seats", matches, err)
	}
	for _, p := range matches[0].Players {
		want := map[int64]int{ids[0]: 2, ids[1]: 1}[p.PlayerID]
		if p.Place == nil || *p.Place != want {
			t.Errorf("seat %d place = %v, want %d", p.Seat, p.Place, want)
		}
	}
}

func TestAPulseMemberHearsOfTheirSeatsNewestFirst(t *testing.T) {
	pool, a, p, b := playersFixture(t)
	ctx := context.Background()
	ann, session := pulseMember(t, a, p, b, "ann")
	ben, _ := pulseMember(t, a, p, b, "benny")
	annPlayer, benPlayer := pulsePlayer(t, pool, b, "ann", ann), pulsePlayer(t, pool, b, "benny", ben)
	_, none := pulseMember(t, a, p, b, "cy")
	slot := pulseOpenSlot(t, pool, "s"+b.id("1"))
	match := func(reference string, seats ...int64) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(context.Background(), `INSERT INTO pulse_matches (season_id, slot_id, mode, reference, game_name, state)
			SELECT season_id, slot_id, '1v1', $1, 'Pulse game', 'running' FROM pulse_slots WHERE slot_id = $2 RETURNING match_id`, reference, slot).Scan(&id); err != nil {
			t.Fatalf("a match: %v", err)
		}
		for i, player := range seats {
			exec(t, pool, "a seat", "INSERT INTO pulse_match_players (match_id, seat, player_id) VALUES ($1, $2, $3)", id, i+1, player)
		}
		return id
	}
	older := match(b.n("older"), annPlayer, benPlayer)
	newest := match(b.n("newer"), benPlayer, annPlayer)
	match(b.n("bens-only"), benPlayer)

	got, err := p.MyPulseSeats(ctx, session, signInAt)
	want := []PulseSeat{{MatchID: newest, Seat: 2}, {MatchID: older, Seat: 1}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("MyPulseSeats = %+v, %v; want %+v", got, err, want)
	}
	if got, err := p.MyPulseSeats(ctx, none, signInAt); err != nil || len(got) != 0 {
		t.Errorf("for a member with no match: %+v, %v; want none", got, err)
	}
}

func TestReadyCheckPushesGoOnlyToMembersWhoAskedForThem(t *testing.T) {
	pool, a, p, b := playersFixture(t)
	ctx := context.Background()
	ann, _ := pulseMember(t, a, p, b, "ann")
	ben, _ := pulseMember(t, a, p, b, "benny")
	slot := pulseOpenSlot(t, pool, "s"+b.id("1"))
	for _, m := range []struct {
		member int64
		push   bool
	}{{ann, true}, {ben, false}} {
		exec(t, pool, "preferences", "INSERT INTO pulse_preferences (member_id, modes, notify_push) VALUES ($1, ARRAY['1v1'], $2)", m.member, m.push)
		exec(t, pool, "a queue entry", "INSERT INTO pulse_queue_entries (slot_id, member_id, modes) VALUES ($1, $2, ARRAY['1v1'])", slot, m.member)
		exec(t, pool, "a device", "INSERT INTO push_subscriptions (member_id, endpoint, p256dh, auth) VALUES ($1, $2, 'key', 'auth')",
			m.member, "https://fcm.googleapis.com/fcm/send/"+b.n(fmt.Sprint(m.member)))
	}
	var startsAt time.Time
	if err := pool.QueryRow(ctx, "SELECT starts_at FROM pulse_slots WHERE slot_id = $1", slot).Scan(&startsAt); err != nil {
		t.Fatalf("the slot's start: %v", err)
	}

	alerts, err := a.ClaimPulseReadyAlerts(ctx, startsAt.Add(-time.Minute))
	if err != nil {
		t.Fatalf("ClaimPulseReadyAlerts: %v", err)
	}
	devices := map[int64]int{}
	for _, al := range alerts {
		if al.MemberID == ann || al.MemberID == ben {
			devices[al.MemberID] = len(al.PushTargets)
		}
	}
	if devices[ann] != 1 || devices[ben] != 0 {
		t.Errorf("devices pushed to = ann %d, ben %d; want ann's one and none of ben's, who did not ask", devices[ann], devices[ben])
	}
}

func TestTwoClaimsAtOnceAlertAMemberOnce(t *testing.T) {
	pool, a, p, b := playersFixture(t)
	ctx := context.Background()
	ann, _ := pulseMember(t, a, p, b, "ann")
	ben, _ := pulseMember(t, a, p, b, "benny")
	slot := pulseOpenSlot(t, pool, "s"+b.id("1"))
	for _, m := range []int64{ann, ben} {
		exec(t, pool, "preferences", "INSERT INTO pulse_preferences (member_id, modes, notify_push) VALUES ($1, ARRAY['1v1'], true)", m)
		exec(t, pool, "a queue entry", "INSERT INTO pulse_queue_entries (slot_id, member_id, modes) VALUES ($1, $2, ARRAY['1v1'])", slot, m)
	}
	var startsAt time.Time
	if err := pool.QueryRow(ctx, "SELECT starts_at FROM pulse_slots WHERE slot_id = $1", slot).Scan(&startsAt); err != nil {
		t.Fatalf("the slot's start: %v", err)
	}

	results := make(chan []PulseReadyAlert, 2)
	errs := make(chan error, 2)
	for range 2 {
		go func() {
			alerts, err := a.ClaimPulseReadyAlerts(ctx, startsAt.Add(-time.Minute))
			results <- alerts
			errs <- err
		}()
	}
	claimed := map[int64]int{}
	for range 2 {
		if err := <-errs; err != nil {
			t.Fatalf("ClaimPulseReadyAlerts: %v", err)
		}
		for _, al := range <-results {
			claimed[al.MemberID]++
		}
	}
	if claimed[ann] != 1 || claimed[ben] != 1 {
		t.Errorf("alerts from two claims at once = ann %d, ben %d; want one each", claimed[ann], claimed[ben])
	}
}

func TestAMemberQueuedForAnotherSlotGetsNoReadyAlert(t *testing.T) {
	pool, a, p, b := playersFixture(t)
	ctx := context.Background()
	ann, _ := pulseMember(t, a, p, b, "ann")
	ben, _ := pulseMember(t, a, p, b, "benny")
	cy, _ := pulseMember(t, a, p, b, "cy")
	slot := pulseOpenSlot(t, pool, "s"+b.id("1"))
	other := pulseOpenSlot(t, pool, "s"+b.id("2"))
	for _, m := range []int64{ann, ben, cy} {
		exec(t, pool, "preferences", "INSERT INTO pulse_preferences (member_id, modes, notify_push) VALUES ($1, ARRAY['1v1'], true)", m)
		exec(t, pool, "a device", "INSERT INTO push_subscriptions (member_id, endpoint, p256dh, auth) VALUES ($1, $2, 'key', 'auth')",
			m, "https://fcm.googleapis.com/fcm/send/"+b.n(fmt.Sprint(m)))
	}
	for _, m := range []int64{ann, ben} {
		exec(t, pool, "a queue entry", "INSERT INTO pulse_queue_entries (slot_id, member_id, modes) VALUES ($1, $2, ARRAY['1v1'])", slot, m)
	}
	exec(t, pool, "a queue entry", "INSERT INTO pulse_queue_entries (slot_id, member_id, modes) VALUES ($1, $2, ARRAY['1v1'])", other, cy)
	var startsAt time.Time
	if err := pool.QueryRow(ctx, "SELECT starts_at FROM pulse_slots WHERE slot_id = $1", slot).Scan(&startsAt); err != nil {
		t.Fatalf("the slot's start: %v", err)
	}

	alerts, err := a.ClaimPulseReadyAlerts(ctx, startsAt.Add(-time.Minute))
	if err != nil {
		t.Fatalf("ClaimPulseReadyAlerts: %v", err)
	}
	alerted := map[int64]bool{}
	for _, al := range alerts {
		alerted[al.MemberID] = true
	}
	if !alerted[ann] || alerted[cy] {
		t.Errorf("alerted ann = %v, cy = %v; want ann, queued for the slot, and not cy, queued alone for another", alerted[ann], alerted[cy])
	}
}

func TestAPulseMemberSavesWhetherReadyChecksGoToTheirDevices(t *testing.T) {
	_, a, p, b := playersFixture(t)
	ctx := context.Background()
	_, session := pulseMember(t, a, p, b, "ann")
	for _, want := range []bool{true, false} {
		if err := p.SavePulsePreferences(ctx, session, []string{"1v1"}, nil, nil, PulseChoices{NotifyPush: want}, signInAt); err != nil {
			t.Fatalf("SavePulsePreferences: %v", err)
		}
		got, err := p.MyPulsePreferences(ctx, session, signInAt)
		if err != nil || got.NotifyPush != want {
			t.Errorf("after saving NotifyPush %v: read %v, %v", want, got.NotifyPush, err)
		}
	}
}

func TestAMemberReachesOnlyTheirOwnDeviceForATestPush(t *testing.T) {
	pool, a, p, b := playersFixture(t)
	ctx := context.Background()
	ann, session := pulseMember(t, a, p, b, "ann")
	ben, _ := pulseMember(t, a, p, b, "benny")
	annsDevice, bensDevice := "https://fcm.googleapis.com/fcm/send/"+b.n("ann"), "https://fcm.googleapis.com/fcm/send/"+b.n("ben")
	exec(t, pool, "ann's device", "INSERT INTO push_subscriptions (member_id, endpoint, p256dh, auth) VALUES ($1, $2, 'ann-key', 'ann-auth')", ann, annsDevice)
	exec(t, pool, "ben's device", "INSERT INTO push_subscriptions (member_id, endpoint, p256dh, auth) VALUES ($1, $2, 'ben-key', 'ben-auth')", ben, bensDevice)

	tests := []struct {
		name     string
		endpoint string
		want     PushDevice
		found    bool
	}{
		{"her own device", annsDevice, PushDevice{Endpoint: annsDevice, P256DH: "ann-key", Auth: "ann-auth"}, true},
		{"another member's device", bensDevice, PushDevice{}, false},
		{"a device nobody registered", "https://fcm.googleapis.com/fcm/send/none", PushDevice{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, found, err := p.MyPushDevice(ctx, session, tt.endpoint, signInAt)
			if err != nil || found != tt.found || got != tt.want {
				t.Errorf("MyPushDevice = %+v, %v, %v; want %+v, %v", got, found, err, tt.want, tt.found)
			}
		})
	}
}

func TestEachPactReportPostsOnceNamingTheGameAndPlayers(t *testing.T) {
	alone(t) // the outbox sends every due notification
	pool, a, p, b := playersFixture(t)
	ctx := context.Background()
	admin := NewAdminStore(asAdminLogin(t, pool))
	endpoint(t, admin, "Staff", 1, "pulse_pact_report")
	ann, session := pulseMember(t, a, p, b, "ann")
	ben, _ := pulseMember(t, a, p, b, "benny")
	annPlayer, benPlayer := pulsePlayer(t, pool, b, "ann", ann), pulsePlayer(t, pool, b, "benny", ben)
	slot := pulseOpenSlot(t, pool, "s"+b.id("1"))
	var match int64
	if err := pool.QueryRow(ctx, `
		WITH m AS (INSERT INTO pulse_matches (season_id, slot_id, mode, reference, game_name, cge_game_code, state, started_at)
		           SELECT season_id, slot_id, '1v1', $1, 'Pulse game', $3, 'running', now() FROM pulse_slots WHERE slot_id = $2 RETURNING match_id),
		     s AS (INSERT INTO pulse_match_players (match_id, seat, player_id) SELECT match_id, seat, player FROM m, (VALUES (1, $4::bigint), (2, $5::bigint)) AS x(seat, player))
		SELECT match_id FROM m`, "ref-"+b.id("1"), slot, b.code("PACT"), annPlayer, benPlayer).Scan(&match); err != nil {
		t.Fatalf("adding their game: %v", err)
	}
	if _, err := p.ReportPulsePact(ctx, session, match, b.n("benny"), "We agreed a pact.\nThey broke it.", signInAt); err != nil {
		t.Fatalf("ReportPulsePact: %v", err)
	}
	if _, err := p.ReportPulsePact(ctx, session, match, b.n("benny"), "Again", signInAt); err == nil {
		t.Fatalf("a second open report on the game was taken, want it refused")
	}
	want := []string{fmt.Sprintf(`pulse_pact_report %s reported %q in 1v1 "Pulse game" (%s): "We agreed a pact.\nThey broke it."`, b.n("ann"), b.n("benny"), b.code("PACT"))}
	if got := sent(t, admin, signInAt); !slices.Equal(got, want) {
		t.Errorf("sent = %q, want %q", got, want)
	}
	if again := sent(t, admin, signInAt.Add(time.Hour)); len(again) != 0 {
		t.Errorf("sent again = %q, want the report posted once", again)
	}
}
