//go:build integration

package store

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var statsNow = time.Date(2040, 6, 1, 12, 0, 0, 0, time.UTC)

// statsSeason adds a season named slug open from starts to ends and returns its id.
func statsSeason(t *testing.T, pool *pgxpool.Pool, slug string, starts, ends time.Time) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(context.Background(), `
		INSERT INTO pulse_seasons (slug, name, starts_at, ends_at) VALUES ($1, $1, $2, $3) RETURNING season_id`,
		slug, starts, ends).Scan(&id); err != nil {
		t.Fatalf("adding season %s: %v", slug, err)
	}
	return id
}

// statsGame is one Pulse game for the stats tests: its slot, start (zero if never started), end (zero while running), state and players.
type statsGame struct {
	slot, started, ended time.Time
	state                string
	players              []string
}

// addStatsGames adds each game in season, with its slot and players.
func addStatsGames(t *testing.T, pool *pgxpool.Pool, season int64, games ...statsGame) {
	t.Helper()
	ctx := context.Background()
	for i, g := range games {
		var started, ended *time.Time
		if !g.started.IsZero() {
			started = &g.started
		}
		if !g.ended.IsZero() {
			ended = &g.ended
		}
		var match int64
		if err := pool.QueryRow(ctx, `
			WITH sl AS (INSERT INTO pulse_slots (season_id, starts_at, state) VALUES ($1, $2, 'launched')
			            ON CONFLICT (starts_at) DO UPDATE SET state = 'launched' RETURNING slot_id)
			INSERT INTO pulse_matches (season_id, slot_id, mode, reference, game_name, state, started_at, finished_at)
			SELECT $1, slot_id, '1v1', $3, 'Pulse game', $4, $5, $6 FROM sl RETURNING match_id`,
			season, g.slot, "stats-"+g.slot.Format("0601021504")+"-"+string(rune('a'+i)), g.state, started, ended).Scan(&match); err != nil {
			t.Fatalf("adding game %d: %v", i, err)
		}
		for seat, id := range pulsePlayers(t, pool, g.players...) {
			exec(t, pool, "seating a player", "INSERT INTO pulse_match_players (match_id, seat, player_id) VALUES ($1, $2, $3)", match, seat+1, id)
		}
	}
}

func statsAt(hour, minute int) time.Time {
	return statsNow.Add(-24 * time.Hour).Truncate(24 * time.Hour).Add(time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute)
}

func pulseStats(t *testing.T, pool *pgxpool.Pool) PulseStats {
	t.Helper()
	s, err := NewRatingsReader(asReader(t, pool)).PulseStats(context.Background(), statsNow)
	if err != nil {
		t.Fatalf("PulseStats: %v", err)
	}
	return s
}

func TestPulseStatsCountsStartedGamesAndTheBusiestMoment(t *testing.T) {
	pool := alone(t) // the stats read every Pulse game
	season := statsSeason(t, pool, "busy", statsNow.AddDate(0, 0, -10), statsNow.AddDate(0, 1, 0))
	addStatsGames(t, pool, season,
		statsGame{slot: statsAt(10, 0), started: statsAt(10, 0), ended: statsAt(10, 40), state: "finished", players: []string{"Ann", "Ben"}},
		statsGame{slot: statsAt(10, 30), started: statsAt(10, 30), ended: statsAt(11, 10), state: "finished", players: []string{"Cat", "Dan", "Eve", "Fay"}},
		statsGame{slot: statsAt(11, 0), started: statsAt(11, 10), ended: statsAt(11, 50), state: "finished", players: []string{"Ann", "Ben", "Ivy"}},
		statsGame{slot: statsAt(11, 30), started: statsAt(11, 30), state: "running", players: []string{"Gus", "Hal"}},
		statsGame{slot: statsAt(12, 0), started: statsAt(12, 0), state: "cancelled", players: []string{"Cat", "Dan"}},
	)
	s := pulseStats(t, pool)
	if s.Games != 4 {
		t.Errorf("Games = %d, want 4: the finished and running games, not the cancelled one", s.Games)
	}
	if s.PeakGames.Count != 2 || s.PeakGames.At == nil || !s.PeakGames.At.Equal(statsAt(10, 30)) {
		t.Errorf("PeakGames = %d at %v, want 2 at %v (a game ending as another starts is not at once)", s.PeakGames.Count, s.PeakGames.At, statsAt(10, 30))
	}
	if s.PeakPlayers.Count != 6 || s.PeakPlayers.At == nil || !s.PeakPlayers.At.Equal(statsAt(10, 30)) {
		t.Errorf("PeakPlayers = %d at %v, want 6 at %v", s.PeakPlayers.Count, s.PeakPlayers.At, statsAt(10, 30))
	}
}

func TestPulseStatsCountsOpenDaysAndEachSeasonsPlayers(t *testing.T) {
	pool := alone(t) // the stats read every Pulse season
	old := statsSeason(t, pool, "old", statsNow.AddDate(0, 0, -10), statsNow.AddDate(0, 0, -4))
	now := statsSeason(t, pool, "now", statsNow.AddDate(0, 0, -2), statsNow.AddDate(0, 1, 0))
	statsSeason(t, pool, "next", statsNow.AddDate(0, 2, 0), statsNow.AddDate(0, 3, 0))
	day := statsNow.AddDate(0, 0, -8)
	addStatsGames(t, pool, old,
		statsGame{slot: day, started: day, ended: day.Add(time.Hour), state: "finished", players: []string{"Ann", "Ben"}},
		statsGame{slot: day.Add(time.Hour), started: day.Add(time.Hour), ended: day.Add(2 * time.Hour), state: "finished", players: []string{"Ann", "Cat"}},
	)
	addStatsGames(t, pool, now, statsGame{slot: statsAt(10, 0), started: statsAt(10, 0), ended: statsAt(11, 0), state: "finished", players: []string{"Ann", "Ben"}})
	s := pulseStats(t, pool)
	if s.OpenDays != 8 {
		t.Errorf("OpenDays = %v, want 8: 6 of the old season and 2 of the current one", s.OpenDays)
	}
	if s.GamesPerDay != 3.0/8 {
		t.Errorf("GamesPerDay = %v, want 3 games over 8 days", s.GamesPerDay)
	}
	got := map[string][2]int{}
	for _, c := range s.Seasons {
		got[c.Slug] = [2]int{c.Players, c.Games}
	}
	want := map[string][2]int{"old": {3, 2}, "now": {2, 1}}
	if len(got) != 2 || got["old"] != want["old"] || got["now"] != want["now"] {
		t.Errorf("Seasons' players and games = %v, want %v (a season not started yet left out)", got, want)
	}
	if len(s.Seasons) == 2 && s.Seasons[0].Slug != "now" {
		t.Errorf("Seasons[0] = %s, want now: newest first", s.Seasons[0].Slug)
	}
}

func TestPulseStatsCountsEachSlotsPlayersInTheLastWeeks(t *testing.T) {
	pool := alone(t) // the stats read every Pulse slot
	season := statsSeason(t, pool, "long", statsNow.AddDate(0, -6, 0), statsNow.AddDate(0, 1, 0))
	old := statsNow.AddDate(0, 0, -7*pulseStatsWeeks-1)
	addStatsGames(t, pool, season,
		statsGame{slot: old, started: old, ended: old.Add(time.Hour), state: "finished", players: []string{"Ann", "Ben"}},
		statsGame{slot: statsAt(10, 0), started: statsAt(10, 0), ended: statsAt(11, 0), state: "finished", players: []string{"Ann", "Ben"}},
		statsGame{slot: statsAt(10, 0), started: statsAt(10, 0), ended: statsAt(11, 0), state: "finished", players: []string{"Cat", "Dan", "Eve"}},
		statsGame{slot: statsAt(10, 30), state: "failed", players: []string{"Fay", "Gus"}},
	)
	s := pulseStats(t, pool)
	if want := statsNow.AddDate(0, 0, -7*pulseStatsWeeks); !s.SlotsFrom.Equal(want) {
		t.Errorf("SlotsFrom = %v, want %v", s.SlotsFrom, want)
	}
	if len(s.Slots) != 1 || !s.Slots[0].StartsAt.Equal(statsAt(10, 0)) || s.Slots[0].Games != 2 || s.Slots[0].Players != 5 {
		t.Errorf("Slots = %+v, want one at %v with 2 games and 5 players: older slots and failed games left out", s.Slots, statsAt(10, 0))
	}
}
