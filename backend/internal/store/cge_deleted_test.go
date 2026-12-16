//go:build integration

package store

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// deletedPlayer is a player to anonymise: named ann, once "annie", with a CGE account, CGE's id, a member with
// their details, and a site account linked to it that CGE signs in to, and Discord too when alsoDiscord. It
// returns CGE's id and the site account.
func deletedPlayer(t *testing.T, pool *pgxpool.Pool, b built, alsoDiscord bool) (string, int64) {
	t.Helper()
	ann, user, id := b.n("ann"), cgeUser(), cgeIDFrom(b.n("ann"), b.n("ann")).Subject
	ensurePlayers(t, pool, ann)
	addAccounts(t, pool, cgeAccount{CGEUser: user, Player: ann})
	addMembers(t, pool, member{Name: ann, DiscordName: "ann#1", Email: b.n("ann") + "@example.com", Country: "NZ", Zone: "Pacific/Auckland", CGEUser: user})
	var account int64
	at := time.Date(2031, 3, 1, 12, 0, 0, 0, time.UTC)
	if err := pool.QueryRow(context.Background(), `
		WITH a AS (INSERT INTO accounts (created_at, member_id, linked_how, linked_at)
		           SELECT $3, member_id, 'cge', $3 FROM members WHERE tta_name = $1 RETURNING account_id),
		     l AS (INSERT INTO logins (provider, subject, username, created_at, signed_in_at, account_id)
		           SELECT x.provider, x.subject, $1, $3, $3, a.account_id FROM a, (VALUES ('cge', $2), ('discord', $4)) AS x(provider, subject)
		           WHERE x.subject <> ''),
		     n AS (INSERT INTO player_names (player_id, name, first_seen, last_seen, source)
		           SELECT player_id, $5, '2030-01-01', '2030-06-01', 'games' FROM players WHERE name = $1),
		     ba AS (INSERT INTO import_batches (source) VALUES ('load') RETURNING batch_id),
		     c AS (INSERT INTO cge_ids (cge_id, player_id, batch_id) SELECT $2, player_id, batch_id FROM players, ba WHERE name = $1)
		SELECT account_id FROM a`, ann, id, at, map[bool]string{true: b.id("100000000000000001")}[alsoDiscord], b.n("annie")).Scan(&account); err != nil {
		t.Fatalf("adding the player's member, account and sign-ins: %v", err)
	}
	return id, account
}

func anonymise(t *testing.T, pool *pgxpool.Pool, ids ...string) CGEAnonymised {
	t.Helper()
	got, err := AnonymiseCGEPlayers(context.Background(), pool, ids, time.Date(2031, 3, 6, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("AnonymiseCGEPlayers: %v", err)
	}
	return got
}

func TestAnonymiseCGEPlayersLeavesNoNameOfTheirsAndHidesThePlayer(t *testing.T) {
	pool, b := catalogue(t)
	id, _ := deletedPlayer(t, pool, b, true)
	cgeT := b.num(19)
	addCGETournaments(t, pool, cgeTournament{ID: cgeT, Name: "Snail Cup", Status: "finished", Organiser: b.n("ann")})

	got := anonymise(t, pool, id)

	kept := rowsOf(t, pool, fmt.Sprintf(`
		SELECT 'player ' || name FROM players WHERE lower(name) IN (lower('%[1]s'), lower('%[2]s'))
		UNION ALL SELECT 'earlier name ' || name FROM player_names WHERE lower(name) IN (lower('%[1]s'), lower('%[2]s'))
		UNION ALL SELECT 'CGE account ' || name FROM player_accounts WHERE lower(name) = lower('%[1]s')
		UNION ALL SELECT 'member ' || tta_name FROM members WHERE lower(tta_name) = lower('%[1]s') OR email LIKE '%[1]s@%%'
		UNION ALL SELECT 'sign-in ' || provider FROM logins WHERE provider = 'cge' AND subject = '%[3]s'
		UNION ALL SELECT 'organiser ' || organiser FROM cge_tournaments WHERE cge_tournament = %[4]d AND organiser <> ''`,
		b.n("ann"), b.n("annie"), id, cgeT))
	if len(kept) != 0 || got.Known != 1 || got.Players != 1 || got.Members != 1 || got.SignIns != 1 {
		t.Errorf("after anonymising, still held: %v; counted %+v; want nothing of their names and one id, player, member and sign-in", kept, got)
	}
	now := rowsOf(t, pool, fmt.Sprintf(`
		SELECT concat_ws(' | ', p.name = 'deleted_player_' || p.player_id, pa.name = p.name, pa.deleted, c.deleted_at IS NOT NULL,
		       m.tta_name = 'deleted_member_' || m.member_id, m.discord_name = '', m.email = '', m.country_code IS NULL, m.zone,
		       (SELECT count(*) FROM seats s WHERE s.player_id = p.player_id) >= 0)
		FROM cge_ids c JOIN players p USING (player_id) JOIN player_accounts pa USING (player_id) JOIN members m ON m.player_id = p.player_id
		WHERE c.cge_id = '%s'`, id))
	if want := "t | t | t | t | t | t | t | t | Unknown | t"; len(now) != 1 || now[0] != want {
		t.Errorf("the player, their CGE account and member = %v, want %q: renamed, marked deleted, the member's details cleared, CGE's id kept", now, want)
	}
	name := rowsOf(t, pool, fmt.Sprintf("SELECT p.name FROM cge_ids c JOIN players p USING (player_id) WHERE c.cge_id = '%s'", id))
	hidden, err := NewRatingsReader(asReader(t, pool)).HiddenNames(context.Background(), name)
	if err != nil || len(name) != 1 || !hidden[name[0]] {
		t.Errorf("the site hides the anonymised player = %v (%v), want it hidden", hidden, err)
	}
}

func TestAnonymiseCGEPlayersDeletesASiteAccountOnlyWhenCGEWasItsOnlyWayIn(t *testing.T) {
	tests := []struct {
		name        string
		alsoDiscord bool
		want        []string
		wantDeleted int
	}{
		{"CGE only: the account goes", false, nil, 1},
		{"Discord too: the account stays, unlinked, with Discord alone", true, []string{"discord unlinked"}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool, b := catalogue(t)
			id, account := deletedPlayer(t, pool, b, tt.alsoDiscord)

			got := anonymise(t, pool, id)

			left := rowsOf(t, pool, fmt.Sprintf(`SELECT l.provider || CASE WHEN a.member_id IS NULL THEN ' unlinked' ELSE ' linked' END
				FROM accounts a JOIN logins l USING (account_id) WHERE a.account_id = %d ORDER BY 1`, account))
			if !slices.Equal(left, tt.want) || got.AccountsDeleted != tt.wantDeleted || got.AccountsUnlinked != 1-tt.wantDeleted {
				t.Errorf("the site account's ways in = %v (%d accounts deleted, %d unlinked), want %v with %d deleted and %d unlinked",
					left, got.AccountsDeleted, got.AccountsUnlinked, tt.want, tt.wantDeleted, 1-tt.wantDeleted)
			}
		})
	}
}

func TestAnonymiseCGEPlayersPassesOverAnIDItHoldsNothingForOrHasDone(t *testing.T) {
	pool, b := catalogue(t)
	id, _ := deletedPlayer(t, pool, b, false)
	stranger := cgeIDFrom(b.n("stranger"), b.n("stranger")).Subject
	ensurePlayers(t, pool, b.n("bob"))

	first := anonymise(t, pool, stranger, id)
	second := anonymise(t, pool, stranger, id)

	if first.Known != 1 || second != (CGEAnonymised{}) {
		t.Errorf("anonymising an unknown id and a known one counted %+v, and again %+v; want one known the first time and nothing the second", first, second)
	}
	if bob := rowsOf(t, pool, fmt.Sprintf("SELECT name FROM players WHERE name = '%s'", b.n("bob"))); len(bob) != 1 {
		t.Errorf("another player after anonymising = %v, want them as they were", bob)
	}
}

func TestDryRunAnonymiseCGEPlayersWritesNothing(t *testing.T) {
	pool, b := catalogue(t)
	id, _ := deletedPlayer(t, pool, b, true)

	got, err := DryRunAnonymiseCGEPlayers(context.Background(), pool, []string{id}, time.Date(2031, 3, 6, 0, 0, 0, 0, time.UTC))

	still := rowsOf(t, pool, fmt.Sprintf("SELECT name FROM players WHERE name = '%s'", b.n("ann")))
	if err != nil || got.Players != 1 || len(still) != 1 {
		t.Errorf("a dry run counted %+v (%v) and left the player named %v, want one player counted and the name kept", got, err, still)
	}
}

func TestAnonymiseCGEPlayersHidesAPlayerTheExtractsNeverHeld(t *testing.T) {
	pool, b := catalogue(t)
	id := cgeIDFrom(b.n("cat"), b.n("cat")).Subject
	ensurePlayers(t, pool, b.n("cat"))
	exec(t, pool, "holding CGE's id for the player", `WITH ba AS (INSERT INTO import_batches (source) VALUES ('load') RETURNING batch_id)
		INSERT INTO cge_ids (cge_id, player_id, batch_id) SELECT $2, player_id, batch_id FROM players, ba WHERE name = $1`, b.n("cat"), id)

	anonymise(t, pool, id)

	name := rowsOf(t, pool, fmt.Sprintf("SELECT p.name FROM cge_ids c JOIN players p USING (player_id) WHERE c.cge_id = '%s'", id))
	hidden, err := NewRatingsReader(asReader(t, pool)).HiddenNames(context.Background(), name)
	if err != nil || len(name) != 1 || name[0] == b.n("cat") || !hidden[name[0]] {
		t.Errorf("the player is now named %v and hidden = %v (%v), want renamed and hidden", name, hidden, err)
	}
}

func TestAnonymiseCGEPlayersReplacesTheCopiesOfTheirName(t *testing.T) {
	pool, b := catalogue(t)
	id, account := deletedPlayer(t, pool, b, true)
	ann, challenge, week, edition := b.n("ann"), b.n("2ai"), b.num(31), gameSlug(b, "snail-2031")
	addChallenges(t, pool, challengeRow{ID: challenge, Name: "Two snails"})
	addChallengeEntries(t, pool, challengeEntryRow{Challenge: challenge, Name: ann, Domination: 90, At: day("2031-02-01"), Source: "site"})
	exec(t, pool, "copying the player's name where the site keeps one", `
		WITH s AS (INSERT INTO series (slug, name) VALUES ($1, 'Snail Open') RETURNING series_id),
		     t AS (INSERT INTO tournaments (series_id, label, organiser) SELECT series_id, '2031', $2 FROM s RETURNING tournament_id),
		     e AS (INSERT INTO nostradamus_editions (slug, name, tournament_id) SELECT $6, 'Nostradamus', tournament_id FROM t RETURNING edition_id),
		     n AS (INSERT INTO nostradamus_participants (edition_id, name) SELECT edition_id, $2 FROM e),
		     u AS (INSERT INTO tournament_sign_ups (tournament_id, account_id, tta_name, signed_up_at) SELECT tournament_id, $3, $2, '2031-02-01' FROM t),
		     r AS (INSERT INTO link_requests (tta_name, requested_at, account_id) VALUES ($2, '2031-02-01', $3)),
		     w AS (INSERT INTO challenge_weeks (week, week_of, challenge_id) VALUES ($4, '2031-02-02', $5))
		INSERT INTO challenge_week_places (week, place, position, name, domination) VALUES ($4, 'winner', 0, $2, 90)`,
		b.slug, ann, account, week, challenge, edition)
	copies := fmt.Sprintf(`
		SELECT 'link request: ' || tta_name FROM link_requests WHERE account_id = %[1]d
		UNION ALL SELECT 'sign-up: ' || tta_name FROM tournament_sign_ups WHERE account_id = %[1]d
		UNION ALL SELECT 'challenge entry: ' || name FROM challenge_entries WHERE challenge_id = '%[2]s'
		UNION ALL SELECT 'week place: ' || name FROM challenge_week_places WHERE week = %[3]d
		UNION ALL SELECT 'Nostradamus: ' || p.name FROM nostradamus_participants p JOIN nostradamus_editions e USING (edition_id) WHERE e.slug = '%[5]s'
		UNION ALL SELECT 'organiser: ' || t.organiser FROM tournaments t JOIN series s USING (series_id) WHERE s.slug = '%[4]s'
		ORDER BY 1`, account, challenge, week, b.slug, edition)
	if before := rowsOf(t, pool, copies); len(before) != 6 {
		t.Fatalf("the copies of the name before anonymising = %v, want six", before)
	}

	anonymise(t, pool, id)

	label := rowsOf(t, pool, fmt.Sprintf("SELECT p.name FROM cge_ids c JOIN players p USING (player_id) WHERE c.cge_id = '%s'", id))[0]
	want := []string{"Nostradamus: " + label, "challenge entry: " + label, "link request: " + label, "organiser: ", "sign-up: " + label, "week place: " + label}
	if got := rowsOf(t, pool, copies); !slices.Equal(got, want) {
		t.Errorf("the copies of the name after anonymising = %v, want %v", got, want)
	}
}

func TestAnonymiseCGEPlayersForgetsThemInPulse(t *testing.T) {
	pool, b := catalogue(t)
	id, _ := deletedPlayer(t, pool, b, true)
	ann := pulsePlayers(t, pool, b.n("ann"))[0]
	slot := pulseOpenSlot(t, pool, "s"+b.id("1"), ann)
	exec(t, pool, "her push subscription", "INSERT INTO pulse_push_subscriptions (player_id, endpoint, p256dh, auth) VALUES ($1, $2, 'key', 'auth')", ann, "https://push.example/"+b.n("ann"))
	exec(t, pool, "her queue entry", "INSERT INTO pulse_queue_entries (slot_id, player_id, cge_login, modes) VALUES ($1, $2, $3, ARRAY['1v1'])", slot, ann, b.n("ann"))
	exec(t, pool, "a match she sat in", `
		WITH m AS (INSERT INTO pulse_matches (season_id, slot_id, mode, reference, game_name)
		           SELECT season_id, slot_id, '1v1', $1, 'Pulse game' FROM pulse_slots WHERE slot_id = $2 RETURNING match_id)
		INSERT INTO pulse_match_players (match_id, seat, player_id, cge_login) SELECT match_id, 1, $3, $4 FROM m`, "ref-"+b.id("1"), slot, ann, b.n("ann"))

	anonymise(t, pool, id)

	label := rowsOf(t, pool, fmt.Sprintf("SELECT name FROM players WHERE player_id = %d", ann))[0]
	left := rowsOf(t, pool, fmt.Sprintf(`
		SELECT 'push' FROM pulse_push_subscriptions WHERE player_id = %[1]d
		UNION ALL SELECT 'queue' FROM pulse_queue_entries WHERE player_id = %[1]d
		UNION ALL SELECT 'seat: ' || cge_login FROM pulse_match_players WHERE player_id = %[1]d ORDER BY 1`, ann))
	if want := []string{"seat: " + label}; !slices.Equal(left, want) {
		t.Errorf("what Pulse holds of her = %v, want %v: no subscription, no queue entry, and the seat under her new name", left, want)
	}
}
