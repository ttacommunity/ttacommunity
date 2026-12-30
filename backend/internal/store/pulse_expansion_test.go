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
		blocked bool
	}{
		{"CGE has not said", "ann", "mix", []answer{{}}, false},
		{"owned", "benny", "mix", []answer{{owns: &yes}}, false},
		{"missing", "cat", "mix", []answer{{owns: &no}}, true},
		{"missing, in a season of the expansion alone", "dan", "expansion", []answer{{owns: &no}}, true},
		{"missing, in a season without it", "eve", "rebalanced", []answer{{owns: &no}}, false},
		{"bought since", "fred", "mix", []answer{{owns: &no}, {owns: &yes}}, false},
		{"bought since CGE refused them", "gina", "mix", []answer{{}, refusal, {owns: &yes}}, false},
		{"bought since, the CGE account connected again", "hugo", "mix", []answer{{}, refusal, {owns: &yes, readded: true}}, false},
		{"CGE refused them, and has not said since", "ivy", "mix", []answer{{}, refusal, {}}, true},
		{"CGE refused them after saying they own it", "jack", "mix", []answer{{owns: &yes}, refusal}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			exec(t, pool, "the season's cards", "UPDATE pulse_seasons SET card_set = $1", tt.cardSet)
			member, session := pulseMember(t, a, p, b, tt.player)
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
			if got := q.CGEBlockReason != nil && *q.CGEBlockReason == "expansion_missing"; got != tt.blocked {
				t.Errorf("shown as missing the expansion = %v, want %v", got, tt.blocked)
			}
			err = p.JoinPulseQueue(ctx, session, []string{"1v1"}, nil, nil, false, true, now)
			if got := errors.Is(err, ErrPulseCGEBlocked); got != tt.blocked || (!got && err != nil) {
				t.Errorf("JoinPulseQueue = %v, want refused %v", err, tt.blocked)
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
