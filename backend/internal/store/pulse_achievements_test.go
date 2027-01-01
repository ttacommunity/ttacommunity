//go:build integration

package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"ttacommunity/backend/internal/pulse"
)

func TestPulsePlayerAchievementsAndUnseen(t *testing.T) {
	pool := alone(t) // reads all pulse_seasons across the database
	ctx := context.Background()
	start := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	end := start.Add(30 * 24 * time.Hour)

	var seasonID, slotID int64
	if err := pool.QueryRow(ctx, `INSERT INTO pulse_seasons (slug, name, starts_at, ends_at) VALUES ('s1', 'Season 1', $1, $2) RETURNING season_id`, start, end).Scan(&seasonID); err != nil {
		t.Fatalf("insert season: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO pulse_slots (season_id, starts_at, state) VALUES ($1, $2, 'launched') RETURNING slot_id`, seasonID, start).Scan(&slotID); err != nil {
		t.Fatalf("insert slot: %v", err)
	}
	var pids [4]int64
	for i := range pids {
		name := fmt.Sprintf("AchP%d", i+1)
		if err := pool.QueryRow(ctx, `INSERT INTO players (name) VALUES ($1) RETURNING player_id`, name).Scan(&pids[i]); err != nil {
			t.Fatalf("insert player: %v", err)
		}
	}
	matchSeq := 0
	at := start.Add(time.Hour)
	for round := 0; round < 2; round++ {
		for i := 0; i < 4; i++ {
			for j := i + 1; j < 4; j++ {
				matchSeq++
				var mid int64
				if err := pool.QueryRow(ctx, `
					INSERT INTO pulse_matches (season_id, slot_id, mode, reference, game_name, state, started_at, finished_at)
					VALUES ($1, $2, '1v1', $3, 'Ach Test', 'finished', $4, $4) RETURNING match_id`,
					seasonID, slotID, fmt.Sprintf("ach-%d", matchSeq), at).Scan(&mid); err != nil {
					t.Fatalf("insert match: %v", err)
				}
				exec(t, pool, "insert seats", `
					INSERT INTO pulse_match_players (match_id, seat, player_id, result, standing, score)
					VALUES ($1, 1, $2, 'finished', 1, 120), ($1, 2, $3, 'finished', 2, 80)`, mid, pids[i], pids[j])
				at = at.Add(time.Hour)
			}
		}
	}

	reader := NewRatingsReader(asReader(t, pool))
	beforeEnd, err := reader.PulsePlayerAchievements(ctx, "AchP1", start.Add(5*24*time.Hour))
	if err != nil {
		t.Fatalf("PulsePlayerAchievements active: %v", err)
	}
	if !slices.ContainsFunc(beforeEnd, func(a pulse.Achievement) bool { return a.Code == pulse.AchFoundingSeason }) {
		t.Fatalf("expected live Founding Season badge, got %+v", beforeEnd)
	}
	if slices.ContainsFunc(beforeEnd, func(a pulse.Achievement) bool { return a.Code == pulse.AchSeasonGold }) {
		t.Fatalf("did not expect Gold before season ends, got %+v", beforeEnd)
	}

	afterEnd, err := reader.PulsePlayerAchievements(ctx, "achp1", end.Add(time.Hour))
	if err != nil {
		t.Fatalf("PulsePlayerAchievements ended: %v", err)
	}
	if !slices.ContainsFunc(afterEnd, func(a pulse.Achievement) bool { return a.Code == pulse.AchSeasonGold && a.Mode == "1v1" }) {
		t.Fatalf("expected Gold 1v1 after season ends, got %+v", afterEnd)
	}

	unseenAll, err := reader.UnseenPulseAchievements(ctx, "AchP1", nil, end.Add(time.Hour))
	if err != nil || unseenAll != len(afterEnd) {
		t.Fatalf("unseenAll = %d err=%v, want %d", unseenAll, err, len(afterEnd))
	}
	seenAt := end.Add(2 * time.Hour)
	unseenNone, err := reader.UnseenPulseAchievements(ctx, "AchP1", &seenAt, end.Add(time.Hour))
	if err != nil || unseenNone != 0 {
		t.Fatalf("unseenNone = %d err=%v, want 0", unseenNone, err)
	}

	if _, err := reader.PulseSeasonAchievements(ctx, "no-such-season", end.Add(time.Hour)); !errors.Is(err, ErrPulseSeasonNotFound) {
		t.Fatalf("unknown season err = %v, want ErrPulseSeasonNotFound", err)
	}
	seasonAwards, err := reader.PulseSeasonAchievements(ctx, "s1", end.Add(time.Hour))
	if err != nil {
		t.Fatalf("PulseSeasonAchievements s1: %v", err)
	}
	if seasonAwards.PendingMatches {
		t.Fatalf("expected PendingMatches=false, got true")
	}
	if !slices.ContainsFunc(seasonAwards.Awards, func(a PulseSeasonAward) bool {
		return a.Player == "AchP1" && a.Achievement.Code == pulse.AchSeasonGold && a.Achievement.Mode == "1v1"
	}) {
		t.Fatalf("expected AchP1 Gold 1v1 in season awards, got %+v", seasonAwards.Awards)
	}

	var runID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO pulse_matches (season_id, slot_id, mode, reference, game_name, state, started_at)
		VALUES ($1, $2, '1v1', 'ach-running', 'Running Test', 'running', $3) RETURNING match_id`,
		seasonID, slotID, end.Add(-time.Minute)).Scan(&runID); err != nil {
		t.Fatalf("insert running match: %v", err)
	}
	pending, err := reader.PulseSeasonAchievements(ctx, "s1", end.Add(time.Hour))
	if err != nil {
		t.Fatalf("PulseSeasonAchievements pending: %v", err)
	}
	if !pending.PendingMatches || len(pending.Awards) != 0 {
		t.Fatalf("expected PendingMatches=true with no awards, got %+v", pending)
	}
}
