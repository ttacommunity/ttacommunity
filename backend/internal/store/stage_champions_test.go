//go:build integration

// Tests that admin's login can record a stage's champion, and what is refused.
package store

import (
	"context"
	"errors"
	"testing"
)

func TestSetStageChampion(t *testing.T) {
	tests := []struct {
		name, stage, champion string
		want                  error
		wantChampion          string
		wantDate              bool
	}{
		{"replaced by another player, its day kept", "Round 1", "bob2", nil, "bob2", true},
		{"removed, with its day", "Round 1", "", nil, "", false},
		{"no such player", "Round 1", "nobody", ErrNoPlayer, "ann", true},
		{"no such stage", "Round 9", "bob2", ErrNoTournament, "ann", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool, b := catalogue(t)
			ctx := context.Background()
			slug := b.n("slow_burn")
			addSampleGames(t, pool, game{b.n("Slow Burn S1 game 1"), slug, "1", "Round 1", "", 1, day("2024-03-01")})
			exec(t, pool, "recording a champion", `UPDATE stages SET champion_date = '2024-03-09', champion_id = (SELECT player_id FROM players WHERE name = $2)
				WHERE tournament_id = (SELECT tournament_id FROM tournaments JOIN series USING (series_id) WHERE slug = $1)`, slug, b.n("ann"))
			champion := tt.champion
			if champion != "" {
				champion = b.n(champion)
			}

			err := NewAdminStore(asAdminLogin(t, pool)).SetStageChampion(ctx, slug, "1", tt.stage, champion)
			if !errors.Is(err, tt.want) {
				t.Fatalf("SetStageChampion(%q, %q) = %v, want %v", tt.stage, champion, err, tt.want)
			}

			got, err := NewAdminStore(asAdminLogin(t, pool)).Tournament(ctx, slug)
			if err != nil {
				t.Fatalf("Tournament: %v", err)
			}
			want := tt.wantChampion
			if want != "" {
				want = b.n(want)
			}
			if c := got.Seasons[0].Stages[0].Champion; c != want {
				t.Errorf("champion = %q, want %q", c, want)
			}
			var dated bool
			if err := pool.QueryRow(ctx, `SELECT champion_date IS NOT NULL FROM stages JOIN tournaments USING (tournament_id)
				JOIN series USING (series_id) WHERE slug = $1`, slug).Scan(&dated); err != nil {
				t.Fatalf("reading its day: %v", err)
			}
			if dated != tt.wantDate {
				t.Errorf("its day is kept = %v, want %v", dated, tt.wantDate)
			}
		})
	}
}
