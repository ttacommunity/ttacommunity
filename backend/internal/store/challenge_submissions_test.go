//go:build integration

package store

import (
	"context"
	"errors"
	"testing"
	"ttacommunity/backend/internal/challenges"

	"github.com/jackc/pgx/v5/pgxpool"
)

// submitting is a database with challenges 1ai and 2ai, an old entry, Ann signed in and linked (session "ann"), and
// Bob signed in but not linked (session "bob").
func submitting(t *testing.T) (*pgxpool.Pool, *PlayerStore, *RatingsReader, built) {
	t.Helper()
	alone(t) // submitting needs the challenge list, which is one list for everyone
	pool, a, p, b := playersFixture(t)
	withChallengeEntries(t, pool, imported(1, "Old", 40, 1))
	approved(t, a, p, addSignedIn(t, pool, discordID(b.id("100000000000000001"), b.n("ann"), b.n("Ann")), b.n("ann")), b.n("Ann"))
	addSignedIn(t, pool, discordID(b.id("100000000000000002"), b.n("bob"), b.n("Bob")), b.n("bob"))
	return pool, p, NewRatingsReader(asReader(t, pool)), b
}

func TestSubmittingIsRefusedWhenItShouldBe(t *testing.T) {
	t.Parallel()
	ok := []challenges.Submission{{Challenge: "1ai", Domination: 90}}
	tests := []struct {
		name    string
		session string
		entries []challenges.Submission
		before  func(t *testing.T, pool *pgxpool.Pool, b built)
		want    error
	}{
		{"no session", "nobody", ok, nil, ErrNoSession},
		{"not linked", "bob", ok, nil, ErrNotLinked},
		{"banned", "ann", ok, func(t *testing.T, pool *pgxpool.Pool, b built) {
			if _, err := pool.Exec(context.Background(), "UPDATE members SET banned = true, banned_at = now(), ban_reason = 'cheating' WHERE tta_name = $1", b.n("Ann")); err != nil {
				t.Fatalf("banning Ann: %v", err)
			}
		}, ErrMemberBanned},
		{"an unknown challenge", "ann", []challenges.Submission{{Challenge: "9ai", Domination: 1}}, nil, ErrBadChallengeEntries},
		{"a challenge twice", "ann", []challenges.Submission{ok[0], ok[0]}, nil, ErrBadChallengeEntries},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool, p, r, b := submitting(t)
			if tt.before != nil {
				tt.before(t, pool, b)
			}
			_, err := p.SubmitChallengeEntries(context.Background(), tokenHash(b.n(tt.session)), tt.entries, signInAt)
			if !errors.Is(err, tt.want) {
				t.Errorf("SubmitChallengeEntries = %v, want %v", err, tt.want)
			}
			if entries, _ := r.ChallengeEntries(context.Background()); len(entries) != 1 {
				t.Errorf("%d entries kept, want only the old one", len(entries))
			}
		})
	}
}

func TestAProofIsKeptAsTheOneLinkOrRefused(t *testing.T) {
	t.Parallel()
	const message = "https://discord.com/channels/358698681672925195/111/222"
	tests := []struct {
		name, raw, want string
		err             error
	}{
		{"a message in the TtA server", message, message, nil},
		{"spaces and a trailing slash", "  " + message + "/ ", message, nil},
		{"the old domain and the canary app", "https://canary.discordapp.com/channels/358698681672925195/111/222", message, nil},
		{"none", "", "", nil},
		{"another server", "https://discord.com/channels/1/111/222", "", ErrBadProofURL},
		{"a channel, not a message", "https://discord.com/channels/358698681672925195/111", "", ErrBadProofURL},
		{"another site", "https://example.com/channels/358698681672925195/111/222", "", ErrBadProofURL},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, p, r, b := submitting(t)
			ctx := context.Background()
			_, err := p.SubmitChallengeEntries(ctx, tokenHash(b.n("ann")), []challenges.Submission{{Challenge: "1ai", Domination: 90, ProofURL: tt.raw}}, signInAt)
			if !errors.Is(err, tt.err) {
				t.Fatalf("SubmitChallengeEntries(%q) = %v, want %v", tt.raw, err, tt.err)
			}
			entries, _ := r.ChallengeEntries(ctx)
			if tt.err != nil {
				if len(entries) != 1 {
					t.Errorf("%d entries kept, want only the old one", len(entries))
				}
				return
			}
			if len(entries) != 2 || entries[1].ProofURL != tt.want {
				t.Errorf("the proof kept for %q = %q, want %q", tt.raw, entries[len(entries)-1].ProofURL, tt.want)
			}
		})
	}
}
