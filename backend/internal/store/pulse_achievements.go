// Cached TTA Pulse achievements computation across all seasons.
package store

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"ttacommunity/backend/internal/pulse"
)

type pulseAchievementsSnap struct {
	seasons    int64
	endedCount int64
	maxEnd     int64
	finished   int64
	running    int64
	changed    int64
	teams      int64
	byLower    map[string][]pulse.Achievement
}

func (r *RatingsReader) loadPulseAchievements(ctx context.Context, asOf time.Time) (pulseAchievementsSnap, error) {
	var (
		stamp                  pulseAchievementsSnap
		maxEnd, changed, teams time.Time
	)
	err := r.pool.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM pulse_seasons),
		       (SELECT count(*) FROM pulse_seasons WHERE ends_at <= $1),
		       (SELECT coalesce(max(ends_at), 'epoch') FROM pulse_seasons),
		       (SELECT count(*) FROM pulse_matches WHERE state = 'finished'),
		       (SELECT count(*) FROM pulse_matches WHERE state IN ('prepared', 'running')),
		       (SELECT coalesce(max(greatest(finished_at, ruled_at)), 'epoch') FROM pulse_matches),
		       (SELECT coalesce(max(updated_at), 'epoch') FROM pulse_teams)`, asOf.UTC(),
	).Scan(&stamp.seasons, &stamp.endedCount, &maxEnd, &stamp.finished, &stamp.running, &changed, &teams)
	if err != nil {
		return pulseAchievementsSnap{}, fmt.Errorf("pulse achievements stamp query: %w", err)
	}
	stamp.maxEnd, stamp.changed, stamp.teams = maxEnd.UnixNano(), changed.UnixNano(), teams.UnixNano()

	return r.pulseAch.GetFresh(0, "all",
		func(s pulseAchievementsSnap) bool {
			return s.seasons == stamp.seasons &&
				s.endedCount == stamp.endedCount &&
				s.maxEnd == stamp.maxEnd &&
				s.finished == stamp.finished &&
				s.running == stamp.running &&
				s.changed == stamp.changed &&
				s.teams == stamp.teams
		},
		func() (pulseAchievementsSnap, error) {
			built, err := r.computeAllPulseAchievements(ctx, asOf)
			if err != nil {
				return pulseAchievementsSnap{}, err
			}
			stamp.byLower = built
			return stamp, nil
		})
}

func (r *RatingsReader) computeAllPulseAchievements(ctx context.Context, asOf time.Time) (map[string][]pulse.Achievement, error) {
	seasons, err := r.PulseSeasons(ctx)
	if err != nil {
		return nil, err
	}
	if len(seasons) == 0 {
		return map[string][]pulse.Achievement{}, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT se.season_id, se.slug,
		       EXISTS (SELECT 1 FROM pulse_matches m WHERE m.season_id = se.season_id AND m.state IN ('prepared', 'running'))
		FROM pulse_seasons se`)
	if err != nil {
		return nil, fmt.Errorf("pulse season ids query: %w", err)
	}
	defer rows.Close()
	idBySlug := make(map[string]int64, len(seasons))
	runningBySlug := make(map[string]bool, len(seasons))
	for rows.Next() {
		var id int64
		var slug string
		var running bool
		if err := rows.Scan(&id, &slug, &running); err != nil {
			return nil, fmt.Errorf("scan pulse season id: %w", err)
		}
		idBySlug[slug] = id
		runningBySlug[slug] = running
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read pulse season ids: %w", err)
	}

	teamNames := r.loadPulseTeamNames(ctx)
	inputs := make([]pulse.AchievementSeasonInput, 0, len(seasons))
	for _, s := range seasons {
		sid := idBySlug[s.Slug]
		matches, err := pulseSeasonMatches(ctx, r.pool, sid, pulse.MatchOverall)
		if err != nil {
			return nil, err
		}
		m2v2, err := pulseSeasonMatches(ctx, r.pool, sid, pulse.Match2v2)
		if err != nil {
			return nil, err
		}
		allMatches := append(matches, m2v2...)
		inputs = append(inputs, pulse.AchievementSeasonInput{
			Slug:              s.Slug,
			Name:              s.Name,
			StartsAt:          s.StartsAt,
			EndsAt:            s.EndsAt,
			SealLeadDays:      s.SealLeadDays,
			HasRunningMatches: runningBySlug[s.Slug],
			Matches:           allMatches,
			TeamNames:         teamNames,
			DeletedName:       DeletedPlayer,
		})
	}
	raw := pulse.ComputeAchievements(inputs, asOf)
	byLower := make(map[string][]pulse.Achievement, len(raw))
	for name, list := range raw {
		byLower[strings.ToLower(name)] = list
	}
	return byLower, nil
}

// PulsePlayerAchievements returns all earned Pulse badges for player name as of asOf, newest first.
func (r *RatingsReader) PulsePlayerAchievements(ctx context.Context, name string, asOf time.Time) ([]pulse.Achievement, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return []pulse.Achievement{}, nil
	}
	snap, err := r.loadPulseAchievements(ctx, asOf)
	if err != nil {
		return nil, err
	}
	list := snap.byLower[strings.ToLower(trimmed)]
	if len(list) == 0 {
		return []pulse.Achievement{}, nil
	}
	return slices.Clone(list), nil
}

// UnseenPulseAchievements counts earned Pulse badges strictly newer than seenAt (all of them when seenAt is nil).
func (r *RatingsReader) UnseenPulseAchievements(ctx context.Context, playerName string, seenAt *time.Time, asOf time.Time) (int, error) {
	trimmed := strings.TrimSpace(playerName)
	if trimmed == "" {
		return 0, nil
	}
	snap, err := r.loadPulseAchievements(ctx, asOf)
	if err != nil {
		return 0, err
	}
	list := snap.byLower[strings.ToLower(trimmed)]
	if len(list) == 0 {
		return 0, nil
	}
	if seenAt == nil {
		return len(list), nil
	}
	n := 0
	for _, a := range list {
		if a.EarnedAt.After(*seenAt) {
			n++
		}
	}
	return n, nil
}
