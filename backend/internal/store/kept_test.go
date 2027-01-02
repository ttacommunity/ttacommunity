//go:build integration

package store

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
)

// keptColumns is every column of a table about a player: what "Data we keep" on the account page shows it as, or
// why it is left out. A new column fails TestEveryColumnAboutAPlayerIsShownOrLeftOut until it is listed here.
var keptColumns = map[string]string{
	"accounts.account_id":                 "omitted: our own number for the account",
	"accounts.member_id":                  "shown: as the player record it is linked to",
	"accounts.linked_how":                 "shown: how the account was linked",
	"accounts.linked_at":                  "shown: when the account was linked",
	"accounts.auto_link":                  "shown: whether a sign-in may link it by a matching name or email",
	"accounts.country_code":               "shown: the country given before a link",
	"accounts.zone":                       "shown: the time zone given before a link",
	"accounts.created_at":                 "shown: when the account was made",
	"accounts.movies_seen_at":             "omitted: when the player last checked the Movies page",
	"accounts.news_seen_at":               "omitted: when the player last opened the news page",
	"accounts.banner_dismissed":           "omitted: the news banner the player last closed",
	"accounts.pulse_achievements_seen_at": "omitted: when the player last checked their Pulse achievements",
	"accounts.blitz_seen_at":              "omitted: when the player last saw their blitz game",
	"accounts.rating_decimals":            "shown: leaderboard rating decimals chosen by the player",
	"accounts.rating_delta":               "shown: leaderboard rating delta window chosen by the player",
	"accounts.language":                   "shown: the language the player chose for the site and what we send them",
	"accounts.blitz_email":                "shown: whether their blitz games are told by email",
	"accounts.blitz_discord":              "shown: whether their blitz games are told by a Discord message",
	"accounts.blitz_push":                 "shown: whether their blitz games are told on their devices",
	"accounts.unsubscribe_token":          "omitted: the secret an email's unsubscribe link carries, which only turns blitz emails off",
	"news_dismissals.account_id":          "omitted: the account that dismissed the item, theirs",
	"news_dismissals.news_id":             "omitted: the item dismissed, news for everyone",
	"logins.login_id":                     "omitted: our own number for the way in",
	"logins.account_id":                   "omitted: the account it belongs to, theirs",
	"logins.provider":                     "shown: each way in",
	"logins.subject":                      "shown: each way in's id",
	"logins.username":                     "shown: each way in's name",
	"logins.display_name":                 "shown: each way in's display name",
	"logins.email":                        "shown: the email each way in gave us",
	"logins.created_at":                   "shown: when each way in was added",
	"logins.signed_in_at":                 "shown: when each way in was last used",
	"logins.owns_expansion":               "shown: whether CGE says the player owns the expansion",
	"members.member_id":                   "omitted: our own number for the record",
	"members.tta_name":                    "shown: the TTA username",
	"members.cge_user":                    "shown: the CGE user number",
	"members.player_id":                   "shown: as the name on the ratings pages",
	"members.discord_name":                "shown: the recorded Discord name",
	"members.email":                       "shown: the recorded email",
	"members.country_code":                "shown: the record's country",
	"members.zone":                        "shown: the record's time zone",
	"members.banned":                      "shown: a ban",
	"members.ban_reason":                  "shown: the ban's reason",
	"members.banned_at":                   "shown: when the ban began",
	"members.created_at":                  "shown: when the record was made",
	"player_sessions.token_hash":          "omitted: a scrambled copy of the session's secret, which only proves a session",
	"player_sessions.login_id":            "shown: as the way in the session signed in by",
	"player_sessions.created_at":          "shown: when the session started",
	"player_sessions.expires_at":          "shown: when the session ends and is removed",
	"email_links.token_hash":              "omitted: a scrambled copy of the link's secret, which only proves a link",
	"email_links.account_id":              "omitted: the account the address is added to, theirs",
	"email_links.address":                 "shown: where the link was sent",
	"email_links.return_path":             "shown: the page it returns to",
	"email_links.created_at":              "shown: when it was sent",
	// A notification to admins holds ids only and is deleted once posted, seconds later; what it says is shown above.
	"game_seat_cards.game_id":                  "omitted: the leaders and wonders logged for a game, left out for now",
	"game_seat_cards.seat":                     "omitted: the leaders and wonders logged for a game, left out for now",
	"game_seat_cards.leaders":                  "omitted: the leaders and wonders logged for a game, left out for now",
	"game_seat_cards.wonders":                  "omitted: the leaders and wonders logged for a game, left out for now",
	"game_seat_cards.updated_by":               "omitted: the leaders and wonders logged for a game, left out for now",
	"game_seat_cards.updated_at":               "omitted: the leaders and wonders logged for a game, left out for now",
	"card_sprites.sprite_id":                   "omitted: a card picture learned from a screenshot, left out for now",
	"card_sprites.card_id":                     "omitted: a card picture learned from a screenshot, left out for now",
	"card_sprites.kind":                        "omitted: a card picture learned from a screenshot, left out for now",
	"card_sprites.signature":                   "omitted: a card picture learned from a screenshot, left out for now",
	"card_sprites.created_by":                  "omitted: a card picture learned from a screenshot, left out for now",
	"card_sprites.created_at":                  "omitted: a card picture learned from a screenshot, left out for now",
	"card_sprites.thumbnail":                   "omitted: a card picture learned from a screenshot, left out for now",
	"pulse_match_seat_cards.match_id":          "omitted: the leaders and wonders logged for a Pulse match, left out for now",
	"pulse_match_seat_cards.seat":              "omitted: the leaders and wonders logged for a Pulse match, left out for now",
	"pulse_match_seat_cards.leaders":           "omitted: the leaders and wonders logged for a Pulse match, left out for now",
	"pulse_match_seat_cards.wonders":           "omitted: the leaders and wonders logged for a Pulse match, left out for now",
	"pulse_match_seat_cards.updated_by":        "omitted: the leaders and wonders logged for a Pulse match, left out for now",
	"pulse_match_seat_cards.updated_at":        "omitted: the leaders and wonders logged for a Pulse match, left out for now",
	"notification_outbox.notification_id":      "omitted: our own number for the notification",
	"notification_outbox.kind":                 "omitted: a notification to admins, deleted once posted",
	"notification_outbox.account_id":           "omitted: the new account it tells admins of, theirs",
	"notification_outbox.match_id":             "omitted: the blitz match it tells organisers of",
	"notification_outbox.game_number":          "omitted: which game of that match",
	"notification_outbox.feed_id":              "omitted: the feed it tells admins is failing or reading again",
	"notification_outbox.twitch_stream_id":     "omitted: the public Twitch stream it tells a Discord channel of",
	"notification_outbox.youtube_stream_id":    "omitted: the public YouTube stream it tells a Discord channel of",
	"notification_outbox.published_run_id":     "omitted: the published run whose news it tells",
	"notification_outbox.round_id":             "omitted: the published blitz round whose games it tells",
	"notification_outbox.member_id":            "omitted: the player whose withdrawal it tells organisers of, deleted once posted",
	"notification_outbox.round_pairs":          "omitted: that round's games, by entrant, to post each once",
	"notification_outbox.edition_id":           "omitted: the blitz edition whose podium or open sign-ups it tells",
	"notification_outbox.endpoint_id":          "omitted: the one admin endpoint a blitz reminder is for",
	"notification_outbox.before_run_id":        "omitted: the run that news is compared with",
	"notification_outbox.rss_item_id":          "omitted: the public feed item it tells a Discord channel of",
	"notification_outbox.created_at":           "omitted: a notification to admins, deleted once posted",
	"notification_outbox.next_at":              "omitted: when it is next tried",
	"notification_outbox.attempts":             "omitted: how often posting it failed",
	"notification_outbox.sent_to":              "omitted: the admin channels it reached",
	"email_links.expires_at":                   "shown: until when it works",
	"email_links.used_at":                      "shown: when it was used",
	"blitz_entries.entry_id":                   "omitted: public on the tournament's page",
	"blitz_entries.tournament_id":              "omitted: public on the tournament's page",
	"blitz_entries.member_id":                  "omitted: public on the tournament's page",
	"blitz_entries.status":                     "omitted: public on the tournament's page",
	"blitz_entries.joined_at":                  "omitted: public on the tournament's page",
	"blitz_entries.starting_rank":              "omitted: the tournament's pairing order, not about the player; its effect is public in the pairings",
	"blitz_organisers.tournament_id":           "omitted: public, named in each round's Discord threads",
	"blitz_organisers.member_id":               "omitted: public, named in each round's Discord threads",
	"blitz_organisers.added_at":                "omitted: the order the threads name them in",
	"challenge_entries.entry_id":               "omitted: public on the Challenges pages",
	"challenge_entries.challenge_id":           "omitted: public on the Challenges pages",
	"challenge_entries.member_id":              "omitted: public on the Challenges pages",
	"challenge_entries.name":                   "omitted: public on the Challenges pages",
	"challenge_entries.domination":             "omitted: public on the Challenges pages",
	"challenge_entries.proof_url":              "omitted: public on the Challenges pages",
	"challenge_entries.created_at":             "omitted: public on the Challenges pages",
	"challenge_entries.bugged":                 "omitted: public on the Challenges pages",
	"challenge_entries.hidden":                 "omitted: an admin's mark on the entry",
	"challenge_entries.hidden_reason":          "omitted: an admin's note on the entry",
	"challenge_entries.checked":                "omitted: an admin's mark that they looked at the proof",
	"challenge_entries.source":                 "omitted: where an imported entry came from",
	"challenge_entries.account_id":             "omitted: the account that submitted it, theirs",
	"challenge_week_places.week":               "omitted: public on the Challenges pages",
	"challenge_week_places.place":              "omitted: public on the Challenges pages",
	"challenge_week_places.position":           "omitted: public on the Challenges pages",
	"challenge_week_places.name":               "omitted: public on the Challenges pages",
	"challenge_week_places.member_id":          "omitted: public on the Challenges pages",
	"challenge_week_places.domination":         "omitted: public on the Challenges pages",
	"nostradamus_participants.participant_id":  "omitted: public on the Nostradamus pages",
	"nostradamus_participants.edition_id":      "omitted: public on the Nostradamus pages",
	"nostradamus_participants.name":            "omitted: public on the Nostradamus pages",
	"nostradamus_participants.member_id":       "omitted: public on the Nostradamus pages",
	"nostradamus_participants.bot":             "omitted: public on the Nostradamus pages",
	"nostradamus_participants.bot_rule":        "omitted: how a bot answers, not about a player",
	"nostradamus_participants.status":          "omitted: an organiser's answer to the request to play",
	"nostradamus_participants.requested_at":    "omitted: when they asked to play",
	"blitz_waiting_list.tournament_id":         "omitted: the player sees their place on the tournament's page, and leaves the list there",
	"blitz_waiting_list.member_id":             "omitted: the player sees their place on the tournament's page, and leaves the list there",
	"blitz_waiting_list.joined_at":             "omitted: the player sees their place on the tournament's page, and leaves the list there",
	"tournament_sign_ups.sign_up_id":           "omitted: our own number for the sign-up",
	"tournament_sign_ups.account_id":           "omitted: the account that signed up, theirs",
	"tournament_sign_ups.tournament_id":        "shown: as the tournament's name",
	"tournament_sign_ups.tta_name":             "shown: the TTA username given",
	"tournament_sign_ups.signed_up_at":         "shown: when they signed up",
	"pulse_preferences.member_id":              "omitted: the member they belong to, theirs",
	"pulse_preferences.modes":                  "shown: the preferred modes saved",
	"pulse_preferences.fallback_modes":         "shown: the fallback modes saved",
	"pulse_preferences.partner_player_ids":     "shown: as the partners' names",
	"pulse_preferences.auto_requeue":           "shown: whether they stay queued when unmatched",
	"pulse_preferences.notify_discord":         "shown: whether the ready check is also a Discord message",
	"pulse_preferences.notify_push":            "shown: whether the ready check is also pushed to their devices",
	"pulse_preferences.updated_at":             "omitted: when the preferences were last saved",
	"pulse_queue_entries.slot_id":              "shown: as the start of the slot queued for",
	"pulse_queue_entries.member_id":            "omitted: the member queued, theirs",
	"pulse_queue_entries.modes":                "omitted: the preferences shown, as they were on joining",
	"pulse_queue_entries.fallback_modes":       "omitted: the preferences shown, as they were on joining",
	"pulse_queue_entries.partner_player_ids":   "omitted: the preferences shown, as they were on joining",
	"pulse_queue_entries.auto_requeue":         "omitted: the preferences shown, as they were on joining",
	"pulse_queue_entries.joined_at":            "omitted: when they joined the slot's queue",
	"pulse_queue_entries.ready_at":             "omitted: when they confirmed they were ready",
	"pulse_queue_entries.notified_at":          "omitted: when the ready check was sent to them",
	"pulse_sitout_priority.member_id":          "omitted: the member left unmatched, theirs",
	"pulse_sitout_priority.missed_count":       "omitted: short-lived matchmaking priority counter cleared once matched",
	"pulse_sitout_priority.last_missed_at":     "omitted: short-lived timestamp of last unmatched slot",
	"pulse_sitout_priority.empty_count":        "omitted: short-lived consecutive empty-slot wait counter cleared once matched",
	"pulse_sitout_priority.last_empty_at":      "omitted: short-lived timestamp of last ready slot where no game launched",
	"pulse_cge_blocks.member_id":               "omitted: the member barred after CGE refused to launch their game, theirs",
	"pulse_cge_blocks.reason":                  "shown: the CGE refusal code shown on the member's Pulse queue",
	"pulse_cge_blocks.card_set":                "omitted: the season card set scope for the block",
	"pulse_cge_blocks.match_id":                "omitted: our own number for the failed match that triggered the block",
	"pulse_cge_blocks.blocked_at":              "omitted: when the block was recorded",
	"pulse_slot_ready_pool.slot_id":            "omitted: short-lived slot ready snapshot used to rematch on CGE launch refusal",
	"pulse_slot_ready_pool.member_id":          "omitted: short-lived slot ready snapshot used to rematch on CGE launch refusal",
	"pulse_slot_ready_pool.modes":              "omitted: short-lived slot ready snapshot used to rematch on CGE launch refusal",
	"pulse_slot_ready_pool.fallback_modes":     "omitted: short-lived slot ready snapshot used to rematch on CGE launch refusal",
	"pulse_slot_ready_pool.partner_player_ids": "omitted: short-lived slot ready snapshot used to rematch on CGE launch refusal",
	"pulse_slot_ready_pool.auto_requeue":       "omitted: short-lived slot ready snapshot used to rematch on CGE launch refusal",
	"pulse_slot_ready_pool.joined_at":          "omitted: short-lived slot ready snapshot used to rematch on CGE launch refusal",
	"pulse_season_confirmations.season_id":     "omitted: which Pulse season they confirmed the one-account rule for",
	"pulse_season_confirmations.member_id":     "omitted: the member who confirmed the one-account rule, theirs",
	"pulse_season_confirmations.confirmed_at":  "omitted: when they confirmed the one-account rule for that season",
	"push_subscriptions.subscription_id":       "omitted: our own number for the device",
	"push_subscriptions.member_id":             "omitted: the member the device is registered for, theirs",
	"push_subscriptions.endpoint":              "omitted: the device's push address, a secret of its browser",
	"push_subscriptions.p256dh":                "omitted: the device's key for encrypting an alert to it",
	"push_subscriptions.auth":                  "omitted: the device's secret for encrypting an alert to it",
	"push_subscriptions.created_at":            "shown: when the device was registered",

	"feedback.feedback_id":               "omitted: our own number for the feedback",
	"feedback.account_id":                "omitted: the account that sent it, theirs",
	"feedback.kind":                      "shown: whether it was feedback or a problem",
	"feedback.message":                   "shown: what they wrote",
	"feedback.page":                      "shown: the page it was sent from",
	"feedback.state":                     "shown: whether it is open, done or dismissed",
	"feedback.note":                      "shown: the team's note to them",
	"feedback.created_at":                "shown: when it was sent",
	"feedback.resolved_at":               "shown: when it was ruled on",
	"notification_outbox.feedback_id":    "omitted: the feedback it tells admins of, deleted once posted",
	"notification_outbox.pact_report_id": "omitted: the pact report it tells admins of, deleted once posted",
	"notification_outbox.failure":        "omitted: why the blitz game it tells organisers of failed",

	"news_push_members.member_id": "omitted: the member who wants news on their devices, theirs",
	"news_push_members.chosen_at": "omitted: when they chose it; the choice itself is the News switch on the Notifications tab",
}

func TestEveryColumnAboutAPlayerIsShownOrLeftOut(t *testing.T) {
	pool := shared(t)
	got := rowsOf(t, pool, `
		WITH about AS (
			SELECT unnest(ARRAY['accounts', 'logins', 'members']::regclass[]) AS rel
			UNION
			SELECT conrelid FROM pg_constraint
			WHERE contype = 'f' AND confrelid = ANY (ARRAY['accounts', 'logins', 'members']::regclass[]))
		SELECT c.relname || '.' || a.attname
		FROM about JOIN pg_class c ON c.oid = about.rel
		JOIN pg_attribute a ON a.attrelid = about.rel AND a.attnum > 0 AND NOT a.attisdropped
		ORDER BY 1`)
	for _, column := range got {
		if !strings.HasPrefix(keptColumns[column], "shown: ") && !strings.HasPrefix(keptColumns[column], "omitted: ") {
			t.Errorf("%s is kept about a player, but keptColumns = %q, want \"shown: …\" or \"omitted: <why>\"", column, keptColumns[column])
		}
	}
	for column := range keptColumns {
		if !slices.Contains(got, column) {
			t.Errorf("keptColumns lists %s, which is not a column of a table about a player", column)
		}
	}
}

// keptAt is when the tests read what is kept: a day after signInAt.
var keptAt = signInAt.Add(24 * time.Hour)

// keptBy reads what is kept about the player whose session token is token, at keptAt, failing the test on an error.
func keptBy(t *testing.T, p *PlayerStore, token string) KeptData {
	t.Helper()
	k, err := p.KeptData(context.Background(), tokenHash(token), keptAt)
	if err != nil {
		t.Fatalf("KeptData(%s): %v", token, err)
	}
	return k
}

func TestKeptDataHoldsEveryDetailOfALinkedAccount(t *testing.T) {
	t.Parallel()
	t.Run("kept data holds every detail of a linked account", func(t *testing.T) {
		pool, a, p, b := playersFixture(t)
		ctx := context.Background()
		cge := int(cgeUser())
		addAccounts(t, pool, cgeAccount{CGEUser: int64(cge), Player: b.n("Bob")})
		bob, err := a.AddMember(ctx, Member{Name: b.n("bob"), Email: b.n("bob@example.test"), Country: "US", Zone: "America/New_York"})
		if err != nil {
			t.Fatalf("AddMember(bob): %v", err)
		}
		if _, err := a.AddMember(ctx, Member{Name: b.n("ann"), DiscordName: "ann_d", Email: b.n("ann@example.test"), Zone: "UTC"}); err != nil {
			t.Fatalf("AddMember(ann): %v", err)
		}
		l := signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), "Player One"), b.n("discord"))
		approved(t, a, p, l, b.n("bob"))
		if err := p.AddLogin(ctx, tokenHash(b.n("discord")), googleID(b.n("100000000000000000002"), "Bob B", b.n("bob@gmail.example")), signInAt.Add(3*time.Hour)); err != nil {
			t.Fatalf("AddLogin(google): %v", err)
		}
		if err := a.BanMember(ctx, bob, "Abusive"); err != nil {
			t.Fatalf("BanMember: %v", err)
		}

		k := keptBy(t, p, b.n("discord"))
		linked := signInAt
		if diff := cmp.Diff(KeptAccount{CreatedAt: signInAt, LinkedHow: "approved", LinkedAt: &linked, AutoLink: true, RatingDelta: "none", Blitz: BlitzNotifications{Push: true}}, k.Account); diff != "" {
			t.Errorf("account (-want +got):\n%s", diff)
		}
		wantLogins := []KeptLogin{
			{Provider: "discord", Subject: b.id("100000000000000001"), Username: b.n("player_one"), DisplayName: "Player One", CreatedAt: signInAt, SignedInAt: signInAt},
			{Provider: "google", Subject: b.n("100000000000000000002"), Username: "Bob B", Email: b.n("bob@gmail.example"),
				CreatedAt: signInAt.Add(3 * time.Hour), SignedInAt: signInAt.Add(3 * time.Hour)},
		}
		if diff := cmp.Diff(wantLogins, k.Logins); diff != "" {
			t.Errorf("logins (-want +got):\n%s", diff)
		}
		wantMember := &Member{Name: b.n("Bob"), CGEUser: &cge, Player: b.n("Bob"), DiscordName: b.n("player_one"), Email: b.n("bob@example.test"),
			Country: "US", Zone: "America/New_York", Banned: true, BanReason: "Abusive"}
		if diff := cmp.Diff(wantMember, k.Member, cmpopts.IgnoreFields(Member{}, "ID", "PlayerID", "BannedAt", "CreatedAt")); diff != "" {
			t.Errorf("member (-want +got):\n%s", diff)
		}
		if k.Member != nil && (k.Member.BannedAt == nil || k.Member.CreatedAt.IsZero()) {
			t.Errorf("member's banned_at = %v and created_at = %v, want both kept", k.Member.BannedAt, k.Member.CreatedAt)
		}
		if diff := cmp.Diff([]KeptSession{{Provider: "discord", CreatedAt: signInAt, Ends: signInAt.Add(SessionLife), ThisBrowser: true}}, k.Sessions); diff != "" {
			t.Errorf("sessions (-want +got):\n%s", diff)
		}
	})

	t.Run("the account and its kept data say the player owns the expansion", func(t *testing.T) {
		_, _, p, b := playersFixture(t)
		owns := true
		id := cgeID(b.n("Ann"))
		id.OwnsExpansion = &owns
		signedIn(t, p, id, b.n("cge"))
		if a, err := p.Session(context.Background(), tokenHash(b.n("cge")), signInAt); err != nil || len(a.Logins) != 1 || a.Logins[0].OwnsExpansion == nil || !*a.Logins[0].OwnsExpansion {
			t.Errorf("the account's logins = %+v, %v; want one that owns the expansion", a.Logins, err)
		}
		if k := keptBy(t, p, b.n("cge")); len(k.Logins) != 1 || k.Logins[0].OwnsExpansion == nil || !*k.Logins[0].OwnsExpansion {
			t.Errorf("logins = %+v, want one that owns the expansion", k.Logins)
		}
	})

	t.Run("kept data shows the details given before a link", func(t *testing.T) {
		_, _, p, b := playersFixture(t)
		ctx := context.Background()
		l := signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("discord"))
		nz, auckland := "NZ", "Pacific/Auckland"
		if err := p.SetOwnDetails(ctx, l.ID, &nz, &auckland); err != nil {
			t.Fatalf("SetOwnDetails: %v", err)
		}
		k := keptBy(t, p, b.n("discord"))
		if diff := cmp.Diff(KeptAccount{CreatedAt: signInAt, Country: "NZ", Zone: "Pacific/Auckland", AutoLink: true, RatingDelta: "none", Blitz: BlitzNotifications{Push: true}}, k.Account); diff != "" {
			t.Errorf("account (-want +got):\n%s", diff)
		}
		if k.Member != nil {
			t.Errorf("member = %+v, want none before a link", k.Member)
		}
	})

	t.Run("kept data lists live sessions and removes ended ones", func(t *testing.T) {
		pool, _, p, b := playersFixture(t)
		ctx := context.Background()
		one := discordID(b.id("100000000000000001"), b.n("player_one"), "")
		for _, s := range []struct {
			id    Identity
			token string
			at    time.Time
		}{
			{one, b.n("phone"), signInAt.Add(-10 * 24 * time.Hour)},
			{discordID(b.id("100000000000000002"), b.n("player_two"), ""), "other", signInAt.Add(-10 * 24 * time.Hour)},
			{one, b.n("laptop"), signInAt},
		} {
			if _, err := p.SignIn(ctx, s.id, tokenHash(s.token), s.at); err != nil {
				t.Fatalf("SignIn(%s): %v", s.token, err)
			}
		}
		at := signInAt.Add(SessionLife - 5*24*time.Hour)
		k, err := p.KeptData(ctx, tokenHash(b.n("laptop")), at)
		if err != nil {
			t.Fatalf("KeptData: %v", err)
		}
		if diff := cmp.Diff([]KeptSession{{Provider: "discord", CreatedAt: signInAt, Ends: signInAt.Add(SessionLife), ThisBrowser: true}}, k.Sessions); diff != "" {
			t.Errorf("sessions (-want +got):\n%s", diff)
		}
		for token, want := range map[string]int{b.n("phone"): 0, "other": 1} {
			var n int
			if err := pool.QueryRow(ctx, "SELECT count(*) FROM player_sessions WHERE token_hash = $1", tokenHash(token)).Scan(&n); err != nil {
				t.Fatalf("counting %s: %v", token, err)
			}
			if n != want {
				t.Errorf("after reading what is kept, sessions %q = %d, want %d", token, n, want)
			}
		}
	})

	t.Run("kept data lists the accounts recent email links", func(t *testing.T) {
		_, _, p, b := playersFixture(t)
		ctx := context.Background()
		l := signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("discord"))
		send := func(address string, account *int64, back, token string, at time.Time) {
			t.Helper()
			if err := p.NewEmailLink(ctx, address, account, back, tokenHash(b.n(token)), at); err != nil {
				t.Fatalf("NewEmailLink(%s): %v", token, err)
			}
		}
		t0 := keptAt.Add(-49 * time.Hour)
		send(b.n("one@example.test"), &l.ID, "/account", "old", t0)
		send(b.n("one@example.test"), &l.ID, "/account", "added", t0.Add(2*time.Hour))
		if _, err := p.UseEmailLink(ctx, tokenHash(b.n("added")), tokenHash(b.n("email")), t0.Add(2*time.Hour+time.Minute)); err != nil {
			t.Fatalf("UseEmailLink: %v", err)
		}
		send(b.n("one@example.test"), nil, "/tournaments", "sign-in", t0.Add(47*time.Hour))
		send(b.n("two@example.test"), nil, "/", "someone else's", t0.Add(47*time.Hour))

		used := t0.Add(2*time.Hour + time.Minute)
		want := []KeptEmailLink{
			{Address: b.n("one@example.test"), ReturnPath: "/account", CreatedAt: t0.Add(2 * time.Hour), ExpiresAt: t0.Add(2*time.Hour + EmailLinkLife),
				UsedAt: &used, KeptUntil: t0.Add(50 * time.Hour)},
			{Address: b.n("one@example.test"), ReturnPath: "/tournaments", CreatedAt: t0.Add(47 * time.Hour), ExpiresAt: t0.Add(47*time.Hour + EmailLinkLife),
				KeptUntil: t0.Add(95 * time.Hour)},
		}
		if diff := cmp.Diff(want, keptBy(t, p, b.n("discord")).EmailLinks); diff != "" {
			t.Errorf("email links (-want +got):\n%s", diff)
		}
	})
}

func TestKeptDataHoldsTheFeedbackTheAccountSent(t *testing.T) {
	pool := shared(t)
	p := NewPlayerStore(asPlayerLogin(t, pool))
	b := build(pool, "kept-feedback")
	mine, other := feedbackSender(t, pool, b.n("Ann")), feedbackSender(t, pool, b.n("Bob"))
	for _, f := range []struct {
		session       []byte
		kind, message string
	}{{mine, "problem", "Blank board"}, {other, "feedback", "Not Ann's"}, {mine, "feedback", "Nice menu"}} {
		if err := p.SendFeedback(context.Background(), f.session, f.kind, f.message, "/ratings/", feedbackAt); err != nil {
			t.Fatalf("SendFeedback(%s): %v", f.message, err)
		}
	}
	k, err := p.KeptData(context.Background(), mine, feedbackAt)
	if err != nil {
		t.Fatalf("KeptData: %v", err)
	}
	var got []string
	for _, f := range k.Feedback {
		got = append(got, f.Kind+" "+f.Message+" "+f.Page+" "+f.State)
	}
	want := []string{"feedback Nice menu /ratings/ open", "problem Blank board /ratings/ open"}
	if !slices.Equal(got, want) {
		t.Errorf("kept feedback = %q, want %q", got, want)
	}
}
