//go:build integration

package store

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestBlitzPlayersProposeAndAgreeATime(t *testing.T) {
	a, p, reader, _, matches, b := blitzPlayers(t)
	ctx := context.Background()
	evening, later := playersAt.Add(6*time.Hour), playersAt.Add(8*time.Hour)
	answer := func(name, what string, starts time.Time, message string) error {
		return p.SetBlitzMatchTime(ctx, tokenHash(strings.ToLower(b.n(name))), b.slug, "2026", matches[0], what, starts, message, playersAt)
	}
	check := func(why string, got, want error) {
		t.Helper()
		if !errors.Is(got, want) {
			t.Errorf("%s = %v, want %v", why, got, want)
		}
	}
	check("accepting before any proposal", answer("Bob", "accept", evening, ""), ErrBadBlitzTime)
	check("proposing a time passed", answer("Ann", "propose", playersAt, ""), ErrBlitzTimePast)
	check("proposing with a message of 281 letters", answer("Ann", "propose", evening, strings.Repeat("a", 281)), ErrBadBlitzTime)
	check("Ann proposing", answer("Ann", "propose", evening, "Evening <ok>?"), nil)
	check("Ann accepting her own", answer("Ann", "accept", evening, ""), ErrBadBlitzTime)
	check("Bob accepting a time Ann did not propose", answer("Bob", "accept", later, ""), ErrBlitzTimeChanged)
	if m := matchNow(t, b, reader, matches[0]); m.AgreedTime != nil {
		t.Errorf("the site's agreed time before Bob accepts = %v, want none", m.AgreedTime)
	}
	check("Bob accepting", answer("Bob", "accept", evening, ""), nil)
	if m := matchNow(t, b, reader, matches[0]); m.AgreedTime == nil || !m.AgreedTime.Equal(evening) {
		t.Errorf("the site's agreed time = %v, want %v", m.AgreedTime, evening)
	}
	check("Bob accepting again", answer("Bob", "accept", evening, ""), ErrBadBlitzTime)
	check("Bob proposing another, reopening it", answer("Bob", "propose", later, "Later?"), nil)
	if m := matchNow(t, b, reader, matches[0]); m.AgreedTime != nil {
		t.Errorf("the site's agreed time once reopened = %v, want none", m.AgreedTime)
	}
	got, err := p.BlitzMatchTime(ctx, tokenHash(strings.ToLower(b.n("Ann"))), matches[0], playersAt)
	if err != nil || got == nil {
		t.Fatalf("BlitzMatchTime(Ann) = %v, %v", got, err)
	}
	if !got.StartsAt.Equal(later) || got.Message != "Later?" || got.AgreedAt != nil {
		t.Errorf("Ann reads the latest proposal as %s %q agreed %v, want %s \"Later?\" waiting", got.StartsAt, got.Message, got.AgreedAt, later)
	}
	ed, err := a.BlitzEdition(ctx, b.slug, "2026")
	if err != nil {
		t.Fatalf("BlitzEdition(admin): %v", err)
	}
	if m := matchOf(t, ed, matches[0]); m.Time == nil || m.Time.Message != "Later?" {
		t.Errorf("the organisers' proposal = %+v, want Bob's with \"Later?\"", m.Time)
	}
}

func TestOnlyAMatchsPlayersReadItsMessage(t *testing.T) {
	_, p, reader, _, matches, b := blitzPlayers(t)
	ctx := context.Background()
	if err := p.SetBlitzMatchTime(ctx, tokenHash(strings.ToLower(b.n("Ann"))), b.slug, "2026", matches[0], "propose", playersAt.Add(time.Hour), "secret", playersAt); err != nil {
		t.Fatalf("proposing: %v", err)
	}
	for _, tt := range []struct{ name, token string }{{"a player of another match", "nobody"}, {"a session that ended", strings.ToLower(b.n("Ann"))}} {
		at := playersAt
		if tt.token != "nobody" {
			at = playersAt.AddDate(10, 0, 0)
		}
		if got, err := p.BlitzMatchTime(ctx, tokenHash(tt.token), matches[0], at); err != nil || got != nil {
			t.Errorf("BlitzMatchTime(%s) = %+v, %v, want none", tt.name, got, err)
		}
	}
	if _, err := reader.pool.Exec(ctx, "SELECT message FROM blitz_match_times"); err == nil {
		t.Error("the site's login read a proposal's message, want permission denied")
	}
}

func TestATimeIsRefusedOnceTheMatchIsDecided(t *testing.T) {
	a, p, _, _, matches, b := blitzPlayers(t)
	ctx := context.Background()
	if err := a.RecordBlitzRuling(ctx, b.slug, "2026", matches[0], "a", "ruled"); err != nil {
		t.Fatalf("RecordBlitzRuling: %v", err)
	}
	err := p.SetBlitzMatchTime(ctx, tokenHash(strings.ToLower(b.n("Ann"))), b.slug, "2026", matches[0], "propose", playersAt.Add(time.Hour), "", playersAt)
	if !errors.Is(err, ErrBlitzTimeDecided) {
		t.Errorf("proposing for a decided match = %v, want %v", err, ErrBlitzTimeDecided)
	}
}

func TestTheOtherPlayerIsToldOnceOfEachProposalAndAcceptance(t *testing.T) {
	alone(t) // the claim takes every match whose time nobody was told of
	a, p, _, _, matches, b := blitzPlayers(t)
	ctx := context.Background()
	evening := playersAt.Add(6 * time.Hour)
	var annID, bobID int64
	if err := a.pool.QueryRow(ctx, `SELECT xa.member_id, xb.member_id FROM blitz_matches bm
		JOIN blitz_entries xa ON xa.entry_id = bm.entry_a JOIN blitz_entries xb ON xb.entry_id = bm.entry_b
		WHERE bm.match_id = $1`, matches[0]).Scan(&annID, &bobID); err != nil {
		t.Fatalf("reading the match's members: %v", err)
	}
	if _, err := db(t).Exec(ctx, `
		WITH bob AS (UPDATE accounts SET language = 'fr', blitz_email = true WHERE member_id = $1 RETURNING account_id)
		INSERT INTO logins (provider, subject, username, created_at, signed_in_at, account_id) SELECT 'email', $2, $2, now(), now(), account_id FROM bob`,
		bobID, b.n("bob")+"@example.test"); err != nil {
		t.Fatalf("Bob's language and email: %v", err)
	}
	if _, err := db(t).Exec(ctx, "UPDATE members SET zone = 'Europe/Paris' WHERE member_id = $1", bobID); err != nil {
		t.Fatalf("Bob's zone: %v", err)
	}
	if _, err := a.pool.Exec(ctx, "UPDATE accounts SET blitz_discord = true WHERE member_id = $1", annID); err != nil {
		t.Fatalf("Ann's preferences: %v", err)
	}
	answer := func(name, what, message string) {
		t.Helper()
		if err := p.SetBlitzMatchTime(ctx, tokenHash(strings.ToLower(b.n(name))), b.slug, "2026", matches[0], what, evening, message, playersAt); err != nil {
			t.Fatalf("%s answering %s: %v", name, what, err)
		}
	}
	claim := func(at time.Time) []BlitzTimeNotice {
		t.Helper()
		got, err := a.ClaimBlitzTimeNotices(ctx, at)
		if err != nil {
			t.Fatalf("ClaimBlitzTimeNotices: %v", err)
		}
		return got
	}

	answer("Ann", "propose", "Evening?")
	got := claim(playersAt)
	if len(got) != 1 {
		t.Fatalf("after Ann's proposal: told %+v, want Bob", got)
	}
	bob := got[0]
	if bob.MemberID != bobID || bob.Agreed || bob.From != b.n("Ann") || !bob.StartsAt.Equal(evening) || bob.Message != "Evening?" {
		t.Errorf("Bob is told %+v, want Ann's proposal of %s with \"Evening?\"", bob, evening)
	}
	if bob.Language != "fr" || bob.Zone != "Europe/Paris" || bob.Email != b.n("bob")+"@example.test" || bob.Unsubscribe == "" || bob.DiscordUserID != "" {
		t.Errorf("Bob is reached in %q, zone %q, at %q (unsubscribe %q) and Discord %q, want fr, Europe/Paris, his email with its token and no Discord (not chosen)",
			bob.Language, bob.Zone, bob.Email, bob.Unsubscribe, bob.DiscordUserID)
	}
	if bob.Slug != b.slug || bob.Edition != "2026" || bob.Round != 1 {
		t.Errorf("Bob is told of %s %s round %d, want %s 2026 round 1", bob.Slug, bob.Edition, bob.Round, b.slug)
	}
	if got := claim(playersAt.Add(time.Minute)); len(got) != 0 {
		t.Errorf("claimed again: told %+v, want nobody", got)
	}

	if _, err := a.pool.Exec(ctx, "UPDATE accounts SET blitz_email = false WHERE member_id = $1", bobID); err != nil {
		t.Fatalf("Bob turning blitz emails off: %v", err)
	}
	answer("Ann", "propose", "")
	if got := claim(playersAt.Add(90 * time.Second)); len(got) != 0 {
		t.Errorf("Ann proposing again once Bob turned emails off, with no other way on: told %+v, want nobody", got)
	}

	answer("Bob", "accept", "")
	got = claim(playersAt.Add(2 * time.Minute))
	if len(got) != 1 || got[0].MemberID != annID || !got[0].Agreed || got[0].From != b.n("Bob") || got[0].DiscordUserID == "" || got[0].Language != "" {
		t.Errorf("after Bob accepts: told %+v, want Ann, on Discord, in no language chosen, that Bob agreed", got)
	}

	answer("Ann", "propose", "")
	if err := a.RecordBlitzRuling(ctx, b.slug, "2026", matches[0], "a", "ruled"); err != nil {
		t.Fatalf("RecordBlitzRuling: %v", err)
	}
	if got := claim(playersAt.Add(3 * time.Minute)); len(got) != 0 {
		t.Errorf("a proposal for a match decided before it was told: told %+v, want nobody", got)
	}
}
