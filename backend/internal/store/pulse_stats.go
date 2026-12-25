// TTA Pulse stats: games played, the busiest moments, players per season and players by slot.
package store

import (
	"context"
	"fmt"
	"time"
)

// pulseStatsWeeks is how far back the slots of PulseStats reach.
const pulseStatsWeeks = 8

// PulsePeak is the most of something at once, and when it first happened; At is nil when there was none.
type PulsePeak struct {
	Count int
	At    *time.Time
}

// PulseSeasonCount is one season's players and games.
type PulseSeasonCount struct {
	Slug     string
	Name     string
	StartsAt time.Time
	EndsAt   time.Time
	Players  int
	Games    int
}

// PulseSlotCount is one slot's games and players, by the slot's start.
type PulseSlotCount struct {
	StartsAt time.Time
	Games    int
	Players  int
}

// PulseStats is Pulse's figures as of a time.
type PulseStats struct {
	Games       int
	OpenDays    float64 // the days Pulse has been open: each season's time from its start to its end or asOf
	GamesPerDay float64 // Games over OpenDays, 0 before any season opens
	PeakGames   PulsePeak
	PeakPlayers PulsePeak
	Seasons     []PulseSeasonCount
	SlotsFrom   time.Time // the slots start here: pulseStatsWeeks before asOf, or the first season's start if later
	Slots       []PulseSlotCount
}

// pulsePlayed is the games Pulse started: running or finished, with a start time.
const pulsePlayed = `SELECT m.match_id, m.season_id, m.slot_id, m.started_at,
	       coalesce(m.finished_at, greatest($1::timestamptz, m.started_at)) AS ended_at,
	       (SELECT count(*) FROM pulse_match_players p WHERE p.match_id = m.match_id)::int AS players
	FROM pulse_matches m
	WHERE m.state IN ('running', 'finished') AND m.started_at IS NOT NULL AND m.started_at <= $1`

// PulseStats returns Pulse's games, its busiest moments, players per season (newest first) and each slot's games and players since SlotsFrom.
func (r *RatingsReader) PulseStats(ctx context.Context, asOf time.Time) (PulseStats, error) {
	asOf = asOf.UTC()
	var s PulseStats
	err := r.pool.QueryRow(ctx, `
		WITH played AS (`+pulsePlayed+`),
		moves AS (
			SELECT started_at AS at, 1 AS games, players FROM played
			UNION ALL
			SELECT ended_at, -1, -players FROM played),
		running AS (
			SELECT at, sum(games) OVER w AS games, sum(players) OVER w AS players
			FROM moves
			WINDOW w AS (ORDER BY at, games ROWS UNBOUNDED PRECEDING))
		SELECT (SELECT count(*) FROM played)::int,
		       coalesce((SELECT sum(extract(epoch FROM least(ends_at, $1) - starts_at)) / 86400
		                 FROM pulse_seasons WHERE starts_at < $1), 0)::float8,
		       coalesce((SELECT max(games) FROM running), 0)::int,
		       (SELECT at FROM running ORDER BY games DESC, at LIMIT 1),
		       coalesce((SELECT max(players) FROM running), 0)::int,
		       (SELECT at FROM running ORDER BY players DESC, at LIMIT 1),
		       greatest($1 - make_interval(weeks => $2), coalesce((SELECT min(starts_at) FROM pulse_seasons), $1))`,
		asOf, pulseStatsWeeks).Scan(&s.Games, &s.OpenDays, &s.PeakGames.Count, &s.PeakGames.At, &s.PeakPlayers.Count, &s.PeakPlayers.At, &s.SlotsFrom)
	if err != nil {
		return PulseStats{}, fmt.Errorf("pulse stats query: %w", err)
	}
	if s.OpenDays > 0 {
		s.GamesPerDay = float64(s.Games) / s.OpenDays
	}
	if s.PeakGames.Count == 0 {
		s.PeakGames.At, s.PeakPlayers.At = nil, nil
	} else {
		games, players := s.PeakGames.At.UTC(), s.PeakPlayers.At.UTC()
		s.PeakGames.At, s.PeakPlayers.At = &games, &players
	}
	s.SlotsFrom = s.SlotsFrom.UTC()
	if s.Seasons, err = r.pulseSeasonCounts(ctx, asOf); err != nil {
		return PulseStats{}, err
	}
	if s.Slots, err = r.pulseSlotCounts(ctx, asOf, s.SlotsFrom); err != nil {
		return PulseStats{}, err
	}
	return s, nil
}

// pulseSeasonCounts returns each season that has started, newest first, with its players and games.
func (r *RatingsReader) pulseSeasonCounts(ctx context.Context, asOf time.Time) ([]PulseSeasonCount, error) {
	rows, err := r.pool.Query(ctx, `
		WITH played AS (`+pulsePlayed+`)
		SELECT se.slug, se.name, se.starts_at, se.ends_at,
		       (SELECT count(DISTINCT p.player_id) FROM played g JOIN pulse_match_players p USING (match_id) WHERE g.season_id = se.season_id)::int,
		       (SELECT count(*) FROM played g WHERE g.season_id = se.season_id)::int
		FROM pulse_seasons se
		WHERE se.starts_at <= $1
		ORDER BY se.starts_at DESC`, asOf)
	if err != nil {
		return nil, fmt.Errorf("pulse season counts query: %w", err)
	}
	defer rows.Close()
	out := []PulseSeasonCount{}
	for rows.Next() {
		var c PulseSeasonCount
		if err := rows.Scan(&c.Slug, &c.Name, &c.StartsAt, &c.EndsAt, &c.Players, &c.Games); err != nil {
			return nil, fmt.Errorf("pulse season counts scan: %w", err)
		}
		c.StartsAt, c.EndsAt = c.StartsAt.UTC(), c.EndsAt.UTC()
		out = append(out, c)
	}
	return out, rows.Err()
}

// pulseSlotCounts returns each slot from from to asOf that started a game, oldest first, with its games and players.
func (r *RatingsReader) pulseSlotCounts(ctx context.Context, asOf, from time.Time) ([]PulseSlotCount, error) {
	rows, err := r.pool.Query(ctx, `
		WITH played AS (`+pulsePlayed+`)
		SELECT sl.starts_at, count(*)::int, sum(g.players)::int
		FROM played g JOIN pulse_slots sl USING (slot_id)
		WHERE sl.starts_at >= $2
		GROUP BY sl.starts_at
		ORDER BY sl.starts_at`, asOf, from)
	if err != nil {
		return nil, fmt.Errorf("pulse slot counts query: %w", err)
	}
	defer rows.Close()
	out := []PulseSlotCount{}
	for rows.Next() {
		var c PulseSlotCount
		if err := rows.Scan(&c.StartsAt, &c.Games, &c.Players); err != nil {
			return nil, fmt.Errorf("pulse slot counts scan: %w", err)
		}
		c.StartsAt = c.StartsAt.UTC()
		out = append(out, c)
	}
	return out, rows.Err()
}
