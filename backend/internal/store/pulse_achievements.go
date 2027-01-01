// Cached TTA Pulse achievements computation across all seasons.
package store

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"ttacommunity/backend/internal/pulse"
)

// PulseSeasonAward pairs one seasonal badge with its recipient player name.
type PulseSeasonAward struct {
	Player      string
	Achievement pulse.Achievement
}

// PulseSeasonAwards holds all seasonal badges awarded for a single Pulse season.
type PulseSeasonAwards struct {
	SeasonSlug     string
	SeasonName     string
	PendingMatches bool
	Awards         []PulseSeasonAward
}

type pulseSeasonAchMeta struct {
	name       string
	hasRunning bool
}

type pulseAchievementsSnap struct {
	seasons    int64
	endedCount int64
	maxEnd     int64
	finished   int64
	running    int64
	changed    int64
	teams      int64
	byLower    map[string][]pulse.Achievement
	bySeason   map[string][]PulseSeasonAward
	seasonMeta map[string]pulseSeasonAchMeta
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
			byLower, bySeason, seasonMeta, err := r.computeAllPulseAchievements(ctx, asOf)
			if err != nil {
				return pulseAchievementsSnap{}, err
			}
			stamp.byLower = byLower
			stamp.bySeason = bySeason
			stamp.seasonMeta = seasonMeta
			return stamp, nil
		})
}

func (r *RatingsReader) computeAllPulseAchievements(ctx context.Context, asOf time.Time) (map[string][]pulse.Achievement, map[string][]PulseSeasonAward, map[string]pulseSeasonAchMeta, error) {
	seasons, err := r.PulseSeasons(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	if len(seasons) == 0 {
		return map[string][]pulse.Achievement{}, map[string][]PulseSeasonAward{}, map[string]pulseSeasonAchMeta{}, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT se.season_id, se.slug,
		       EXISTS (SELECT 1 FROM pulse_matches m WHERE m.season_id = se.season_id AND m.state IN ('prepared', 'running'))
		FROM pulse_seasons se`)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("pulse season ids query: %w", err)
	}
	defer rows.Close()
	idBySlug := make(map[string]int64, len(seasons))
	runningBySlug := make(map[string]bool, len(seasons))
	for rows.Next() {
		var id int64
		var slug string
		var running bool
		if err := rows.Scan(&id, &slug, &running); err != nil {
			return nil, nil, nil, fmt.Errorf("scan pulse season id: %w", err)
		}
		idBySlug[slug] = id
		runningBySlug[slug] = running
	}
	if err := rows.Err(); err != nil {
		return nil, nil, nil, fmt.Errorf("read pulse season ids: %w", err)
	}

	teamNames := r.loadPulseTeamNames(ctx)
	inputs := make([]pulse.AchievementSeasonInput, 0, len(seasons))
	seasonMeta := make(map[string]pulseSeasonAchMeta, len(seasons))
	for _, s := range seasons {
		sid := idBySlug[s.Slug]
		matches, err := pulseSeasonMatches(ctx, r.pool, sid, pulse.MatchOverall)
		if err != nil {
			return nil, nil, nil, err
		}
		m2v2, err := pulseSeasonMatches(ctx, r.pool, sid, pulse.Match2v2)
		if err != nil {
			return nil, nil, nil, err
		}
		allMatches := append(matches, m2v2...)
		seasonMeta[s.Slug] = pulseSeasonAchMeta{name: s.Name, hasRunning: runningBySlug[s.Slug]}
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
	bySeason := make(map[string][]PulseSeasonAward, len(seasons))
	for name, list := range raw {
		byLower[strings.ToLower(name)] = list
		for _, a := range list {
			if a.SeasonSlug == "" || (a.Category != pulse.CatSeasonResult && a.Category != pulse.CatSeasonAward) {
				continue
			}
			bySeason[a.SeasonSlug] = append(bySeason[a.SeasonSlug], PulseSeasonAward{Player: name, Achievement: a})
		}
	}
	for slug := range bySeason {
		sortSeasonAwards(bySeason[slug])
	}
	return byLower, bySeason, seasonMeta, nil
}

func sortSeasonAwards(list []PulseSeasonAward) {
	catOrder := func(c pulse.AchievementCategory) int {
		if c == pulse.CatSeasonResult {
			return 0
		}
		return 1
	}
	modeOrder := func(m string) int {
		switch m {
		case "overall":
			return 0
		case "1v1":
			return 1
		case "3p":
			return 2
		case "4p":
			return 3
		case "2v2":
			return 4
		case "2v2_pairs":
			return 5
		default:
			return 6
		}
	}
	slices.SortFunc(list, func(a, b PulseSeasonAward) int {
		if c := cmp.Compare(catOrder(a.Achievement.Category), catOrder(b.Achievement.Category)); c != 0 {
			return c
		}
		if c := cmp.Compare(modeOrder(a.Achievement.Mode), modeOrder(b.Achievement.Mode)); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Achievement.Rank, b.Achievement.Rank); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Achievement.Code, b.Achievement.Code); c != 0 {
			return c
		}
		return cmp.Compare(strings.ToLower(a.Player), strings.ToLower(b.Player))
	})
}

// PulseSeasonAchievements returns all seasonal badges awarded for season slug as of asOf.
func (r *RatingsReader) PulseSeasonAchievements(ctx context.Context, slug string, asOf time.Time) (PulseSeasonAwards, error) {
	trimmed := strings.TrimSpace(slug)
	snap, err := r.loadPulseAchievements(ctx, asOf)
	if err != nil {
		return PulseSeasonAwards{}, err
	}
	meta, ok := snap.seasonMeta[trimmed]
	if !ok {
		return PulseSeasonAwards{}, ErrPulseSeasonNotFound
	}
	awards := snap.bySeason[trimmed]
	if len(awards) == 0 {
		awards = []PulseSeasonAward{}
	} else {
		awards = slices.Clone(awards)
	}
	return PulseSeasonAwards{
		SeasonSlug:     trimmed,
		SeasonName:     meta.name,
		PendingMatches: meta.hasRunning,
		Awards:         awards,
	}, nil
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
