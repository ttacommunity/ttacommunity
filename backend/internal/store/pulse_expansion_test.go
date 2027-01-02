//go:build integration

package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestPulseTakesOnlyPlayersWithTheExpansionItsSeasonNeeds(t *testing.T) {
	alone(t) // Pulse has one season at a time
	pool, a, p, b := playersFixture(t)
	ctx := context.Background()
	yes, no := true, false
	exec(t, pool, "a season", "INSERT INTO pulse_seasons (slug, name, starts_at, ends_at) VALUES ('s1', 'Season 1', $1, $2)",
		signInAt.Add(-24*time.Hour), signInAt.Add(90*24*time.Hour))

	// answer is what CGE says of the expansion when the player signs in there, or its refusal to seat them.
	type answer struct {
		owns    *bool
		refused bool
		readded bool // connected again from the account page, not signed in with
	}
	refusal := answer{refused: true}
	tests := []struct {
		name    string
		player  string
		cardSet string
		answers []answer
		blocked string
	}{
		{"CGE has not said", "ann", "mix", []answer{{}}, "expansion_unchecked"},
		{"CGE has not said, in a season without it", "kim", "rebalanced", []answer{{}}, ""},
		{"no CGE account connected", "noah", "mix", nil, "cge_not_connected"},
		{"no CGE account connected, in a season without it", "olga", "rebalanced", nil, "cge_not_connected"},
		{"owned", "benny", "mix", []answer{{owns: &yes}}, ""},
		{"missing", "cat", "mix", []answer{{owns: &no}}, "expansion_missing"},
		{"missing, in a season of the expansion alone", "dan", "expansion", []answer{{owns: &no}}, "expansion_missing"},
		{"missing, in a season without it", "eve", "rebalanced", []answer{{owns: &no}}, ""},
		{"bought since", "fred", "mix", []answer{{owns: &no}, {owns: &yes}}, ""},
		{"bought since CGE refused them", "gina", "mix", []answer{{}, refusal, {owns: &yes}}, ""},
		{"bought since, the CGE account connected again", "hugo", "mix", []answer{{}, refusal, {owns: &yes, readded: true}}, ""},
		{"CGE refused them, and has not said since", "ivy", "mix", []answer{{}, refusal, {}}, "expansion_missing"},
		{"CGE refused them after saying they own it", "jack", "mix", []answer{{owns: &yes}, refusal}, "expansion_missing"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			exec(t, pool, "the season's cards", "UPDATE pulse_seasons SET card_set = $1", tt.cardSet)
			member, session := pulseMember(t, a, p, b, tt.player)
			exec(t, pool, "no CGE account yet", "DELETE FROM logins WHERE provider = 'cge' AND username = $1", b.n(tt.player))
			for i, said := range tt.answers {
				at := signInAt.Add(time.Duration(i) * time.Minute)
				id := cgeID(b.n(tt.player))
				id.OwnsExpansion = said.owns
				var err error
				switch {
				case said.refused:
					exec(t, pool, "a refusal", "INSERT INTO pulse_cge_blocks (member_id, reason, card_set, blocked_at) VALUES ($1, 'expansion_missing', 'mix', $2)", member, at)
				case i == 0 || said.readded:
					err = p.AddLogin(ctx, session, id, at)
				default:
					_, err = p.SignIn(ctx, id, tokenHash(b.n(tt.player+"-again")), at)
				}
				if err != nil {
					t.Fatalf("answer %d: %v", i, err)
				}
			}
			now := signInAt.Add(10 * time.Minute)
			q, err := p.MyPulseQueue(ctx, session, now)
			if err != nil {
				t.Fatalf("MyPulseQueue: %v", err)
			}
			shown := ""
			if q.CGEBlockReason != nil {
				shown = *q.CGEBlockReason
			}
			if shown != tt.blocked {
				t.Errorf("shown as blocked for %q, want %q", shown, tt.blocked)
			}
			err = p.JoinPulseQueue(ctx, session, []string{"1v1"}, nil, nil, false, true, false, now)
			var refused PulseCGEBlockedError
			if errors.As(err, &refused); refused.Reason != tt.blocked || (tt.blocked == "" && err != nil) {
				t.Errorf("JoinPulseQueue = %v, want it refused for %q", err, tt.blocked)
			}
		})
	}

	t.Run("admin lists only the refusals that still hold", func(t *testing.T) {
		blocks, err := a.ListAdminPulseBlocks(ctx)
		if err != nil {
			t.Fatalf("ListAdminPulseBlocks: %v", err)
		}
		listed := map[string]bool{}
		for _, bl := range blocks {
			listed[bl.Player] = true
		}
		for player, want := range map[string]bool{"gina": false, "hugo": false, "ivy": true, "jack": true} {
			if listed[b.n(player)] != want {
				t.Errorf("%s listed = %v, want %v", player, listed[b.n(player)], want)
			}
		}
	})
}

func TestPulseLetsNobodyReadyUpWhomItWouldNotLetJoin(t *testing.T) {
	tests := []struct{ name, change, blocked string }{
		{"connected and owned", "", ""},
		{"CGE has not said they own it", "UPDATE logins SET owns_expansion = NULL WHERE username = $1", "expansion_unchecked"},
		{"disconnected since joining", "DELETE FROM logins WHERE provider = 'cge' AND username = $1", "cge_not_connected"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := queuedSlot(t, []string{"ann"})
			if tt.change != "" {
				exec(t, s.pool, tt.name, tt.change, s.b.n("ann"))
			}
			err := s.p.MarkPulseReady(context.Background(), s.sessions["ann"], s.atReady)
			var refused PulseCGEBlockedError
			if errors.As(err, &refused); refused.Reason != tt.blocked || (tt.blocked == "" && err != nil) {
				t.Errorf("MarkPulseReady = %v, want it refused for %q", err, tt.blocked)
			}
		})
	}
}
