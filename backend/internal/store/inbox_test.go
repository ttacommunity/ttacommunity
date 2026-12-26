//go:build integration

package store

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// pactReports adds a finished Pulse match with a pact report in each of states.
func pactReports(t *testing.T, pool *pgxpool.Pool, states ...string) {
	t.Helper()
	n := names()
	ids := pulsePlayers(t, pool, n("ann"), n("ben"))
	slug := "s" + snowflake()
	slot := pulseOpenSlot(t, pool, slug)
	var match int64
	if err := pool.QueryRow(context.Background(), `
		WITH m AS (INSERT INTO pulse_matches (season_id, slot_id, mode, reference, game_name, state, finished_at)
		           SELECT season_id, slot_id, '1v1', $1, 'Pulse game', 'finished', now() FROM pulse_slots WHERE slot_id = $2 RETURNING match_id),
		     p AS (INSERT INTO pulse_match_players (match_id, seat, player_id, result, standing, score)
		           SELECT match_id, seat, player, 'finished', seat, 100 - seat FROM m, (VALUES (1, $3::bigint), (2, $4::bigint)) AS s(seat, player))
		SELECT match_id FROM m`, "ref-"+slug, slot, ids[0], ids[1]).Scan(&match); err != nil {
		t.Fatalf("adding a finished match: %v", err)
	}
	for _, state := range states {
		exec(t, pool, "a pact report", `
			INSERT INTO pulse_pact_reports (match_id, reporter_player_id, accused_player_id, note, state, resolved_at)
			VALUES ($1, $2, $3, 'A pact broken', $4, CASE WHEN $4 = 'open' THEN NULL ELSE now() END)`, match, ids[0], ids[1], state)
	}
}

// feedbackIn adds feedback from one new account in each of states.
func feedbackIn(t *testing.T, pool *pgxpool.Pool, states ...string) {
	t.Helper()
	var account int64
	if err := pool.QueryRow(context.Background(), "INSERT INTO accounts (created_at) VALUES (now()) RETURNING account_id").Scan(&account); err != nil {
		t.Fatalf("adding an account: %v", err)
	}
	for _, state := range states {
		exec(t, pool, "feedback", `
			INSERT INTO feedback (account_id, kind, message, state, created_at, resolved_at)
			VALUES ($1, 'feedback', 'An idea', $2, now(), CASE WHEN $2 = 'open' THEN NULL ELSE now() END)`, account, state)
	}
}

func TestTheInboxCountsWhatIsOpenAndLeavesOutAKindWithNothingOpen(t *testing.T) {
	tests := []struct {
		name     string
		reports  []string
		feedback []string
		want     []InboxItem
	}{
		{"nothing reported", nil, nil, nil},
		{"open pact reports, each counted", []string{"open", "open"}, nil, []InboxItem{{Kind: "pulse_pact_reports", Count: 2}}},
		{"only the open ones of several", []string{"open", "upheld", "dismissed"}, nil, []InboxItem{{Kind: "pulse_pact_reports", Count: 1}}},
		{"every report dealt with", []string{"upheld", "dismissed"}, nil, nil},
		{"open feedback, of several", nil, []string{"open", "actioned", "open", "denied", "backlogged"}, []InboxItem{{Kind: "feedback", Count: 2}}},
		{"every feedback ruled on, backlogged too", nil, []string{"actioned", "denied", "backlogged"}, nil},
		{"both kinds, by name", []string{"open"}, []string{"open"}, []InboxItem{{Kind: "feedback", Count: 1}, {Kind: "pulse_pact_reports", Count: 1}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool := alone(t) // the inbox counts every open item
			pactReports(t, pool, tt.reports...)
			feedbackIn(t, pool, tt.feedback...)
			got, err := NewAdminStore(pool).Inbox(context.Background())
			if err != nil {
				t.Fatalf("Inbox: %v", err)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("Inbox with reports %q and feedback %q = %+v, want %+v", tt.reports, tt.feedback, got, tt.want)
			}
		})
	}
}
