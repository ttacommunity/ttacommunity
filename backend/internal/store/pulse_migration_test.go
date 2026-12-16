//go:build integration

package store

import (
	"context"
	"testing"

	"github.com/pressly/goose/v3"
)

func TestMigration120PulseSchemaUpDownAndConstraints(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()

	// Verify Down cleanly removes the Pulse tables and Up recreates them.
	if err := withRatingsMigrations(pool, func(p *goose.Provider) error {
		_, err := p.DownTo(ctx, 119)
		return err
	}); err != nil {
		t.Fatalf("migrating down to 119: %v", err)
	}
	if err := withRatingsMigrations(pool, func(p *goose.Provider) error {
		_, err := p.UpTo(ctx, 120)
		return err
	}); err != nil {
		t.Fatalf("migrating back up to 120: %v", err)
	}

	var p1, p2 int64
	if err := pool.QueryRow(ctx, `INSERT INTO players (name) VALUES ('PulseAlpha') RETURNING player_id`).Scan(&p1); err != nil {
		t.Fatalf("inserting player 1: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO players (name) VALUES ('PulseBeta') RETURNING player_id`).Scan(&p2); err != nil {
		t.Fatalf("inserting player 2: %v", err)
	}

	var seasonID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO pulse_seasons (slug, name, starts_at, ends_at, custom_reserve_seconds)
		VALUES ('s1-2026', 'Season 1', '2026-12-01T00:00:00Z', '2027-03-01T00:00:00Z', 300)
		RETURNING season_id`,
	).Scan(&seasonID); err != nil {
		t.Fatalf("inserting valid season: %v", err)
	}

	var slotID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO pulse_slots (season_id, starts_at)
		VALUES ($1, '2026-12-10T12:00:00Z')
		RETURNING slot_id`, seasonID,
	).Scan(&slotID); err != nil {
		t.Fatalf("inserting valid slot: %v", err)
	}

	// Valid queue entry with 2v2_fixed and partner.
	if _, err := pool.Exec(ctx, `
		INSERT INTO pulse_queue_entries (slot_id, player_id, cge_login, modes, partner_player_id)
		VALUES ($1, $2, 'AlphaCGE', ARRAY['2v2_fixed', '1v1'], $3)`,
		slotID, p1, p2,
	); err != nil {
		t.Fatalf("inserting valid queue entry: %v", err)
	}

	badQueries := []struct {
		name string
		sql  string
		args []any
	}{
		{
			name: "season ends before start",
			sql:  `INSERT INTO pulse_seasons (slug, name, starts_at, ends_at) VALUES ('bad-dates', 'Bad', '2027-01-01T00:00:00Z', '2026-12-01T00:00:00Z')`,
		},
		{
			name: "season custom reserve below 60s",
			sql:  `INSERT INTO pulse_seasons (slug, name, starts_at, ends_at, custom_reserve_seconds) VALUES ('bad-res', 'Bad', '2026-12-01T00:00:00Z', '2027-01-01T00:00:00Z', 30)`,
		},
		{
			name: "queue entry 2v2_fixed without partner",
			sql:  `INSERT INTO pulse_queue_entries (slot_id, player_id, cge_login, modes) VALUES ($1, $2, 'BetaCGE', ARRAY['2v2_fixed'])`,
			args: []any{slotID, p2},
		},
		{
			name: "queue entry partner without 2v2_fixed",
			sql:  `INSERT INTO pulse_queue_entries (slot_id, player_id, cge_login, modes, partner_player_id) VALUES ($1, $2, 'BetaCGE', ARRAY['1v1'], $3)`,
			args: []any{slotID, p2, p1},
		},
		{
			name: "queue entry self partner",
			sql:  `INSERT INTO pulse_queue_entries (slot_id, player_id, cge_login, modes, partner_player_id) VALUES ($1, $2, 'BetaCGE', ARRAY['2v2_fixed'], $2)`,
			args: []any{slotID, p2},
		},
		{
			name: "match game name over 45 chars",
			sql:  `INSERT INTO pulse_matches (season_id, slot_id, mode, reference, game_name) VALUES ($1, $2, '1v1', 'pulse-bad-name', repeat('x', 46))`,
			args: []any{seasonID, slotID},
		},
	}
	for _, tc := range badQueries {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := pool.Exec(ctx, tc.sql, tc.args...); err == nil {
				t.Errorf("%s succeeded, want constraint error", tc.name)
			}
		})
	}

	// Verify read-only role boundaries: ratings_read can read public tables, not queue/reports.
	readPool := asReader(t, pool)
	if _, err := readPool.Exec(ctx, `SELECT 1 FROM pulse_seasons`); err != nil {
		t.Errorf("ratings_read SELECT pulse_seasons: %v", err)
	}
	for _, table := range []string{"pulse_queue_entries", "pulse_pact_reports"} {
		if _, err := readPool.Exec(ctx, `SELECT 1 FROM `+table); err == nil {
			t.Errorf("ratings_read SELECT %s succeeded, want permission denied", table)
		}
	}
}
