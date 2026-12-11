// TTA Pulse seasons listing and seasonal per-mode leaderboard computation.
package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"ttacommunity/backend/internal/pulse"
)

// ErrPulseSeasonNotFound is returned when a requested Pulse season slug does not exist.
var ErrPulseSeasonNotFound = errors.New("Pulse season not found")

// PulseSeasonRow describes one Pulse season for the season selector.
type PulseSeasonRow struct {
	Slug                 string
	Name                 string
	StartsAt             time.Time
	EndsAt               time.Time
	Speed                string
	CardSet              string
	Rules                string
	CustomReserveSeconds *int
	Seating2v2           string
	RatingModel          string
}

// PulseLeaderboard holds one season and mode's computed standings.
type PulseLeaderboard struct {
	SeasonSlug  string
	SeasonName  string
	Mode        string
	RatingModel string
	Individual  []pulse.StandingRow
	Pairs       []pulse.PairStandingRow
}

// PulseSeasons lists all Pulse seasons, newest first.
func (r *RatingsReader) PulseSeasons(ctx context.Context) ([]PulseSeasonRow, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT slug, name, starts_at, ends_at, speed, card_set, rules,
		       custom_reserve_seconds, seating_2v2, rating_model
		FROM pulse_seasons
		ORDER BY starts_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("pulse seasons query: %w", err)
	}
	defer rows.Close()

	var out []PulseSeasonRow
	for rows.Next() {
		var s PulseSeasonRow
		if err := rows.Scan(
			&s.Slug, &s.Name, &s.StartsAt, &s.EndsAt,
			&s.Speed, &s.CardSet, &s.Rules,
			&s.CustomReserveSeconds, &s.Seating2v2, &s.RatingModel,
		); err != nil {
			return nil, fmt.Errorf("scan pulse season: %w", err)
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// PulseLeaderboard computes seasonal standings for seasonSlug (or latest season if empty) and mode.
func (r *RatingsReader) PulseLeaderboard(ctx context.Context, seasonSlug, mode string) (PulseLeaderboard, error) {
	slug := strings.TrimSpace(seasonSlug)
	var (
		seasonID    int64
		foundSlug   string
		foundName   string
		ratingModel string
	)
	var err error
	if slug == "" {
		err = r.pool.QueryRow(ctx, `
			SELECT season_id, slug, name, rating_model
			FROM pulse_seasons
			ORDER BY starts_at DESC
			LIMIT 1`,
		).Scan(&seasonID, &foundSlug, &foundName, &ratingModel)
	} else {
		err = r.pool.QueryRow(ctx, `
			SELECT season_id, slug, name, rating_model
			FROM pulse_seasons
			WHERE slug = $1`, slug,
		).Scan(&seasonID, &foundSlug, &foundName, &ratingModel)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return PulseLeaderboard{}, ErrPulseSeasonNotFound
	}
	if err != nil {
		return PulseLeaderboard{}, fmt.Errorf("load pulse season for leaderboard: %w", err)
	}

	mrows, err := r.pool.Query(ctx, `
		SELECT match_id, mode, coalesce(finished_at, created_at), ruling_forfeit_team, ruling_forfeit_player_id
		FROM pulse_matches
		WHERE season_id = $1 AND mode = $2 AND state = 'finished'
		ORDER BY coalesce(finished_at, created_at) ASC, match_id ASC`,
		seasonID, mode)
	if err != nil {
		return PulseLeaderboard{}, fmt.Errorf("load finished pulse matches: %w", err)
	}
	defer mrows.Close()

	var matches []pulse.FinishedMatch
	byID := make(map[int64]int)
	var ids []int64
	for mrows.Next() {
		var (
			fm         pulse.FinishedMatch
			modeStr    string
			finishedAt time.Time
		)
		if err := mrows.Scan(&fm.MatchID, &modeStr, &finishedAt, &fm.RulingForfeitTeam, &fm.RulingForfeitPlayerID); err != nil {
			return PulseLeaderboard{}, fmt.Errorf("scan finished pulse match: %w", err)
		}
		fm.Mode = pulse.MatchMode(modeStr)
		fm.FinishedAt = finishedAt
		byID[fm.MatchID] = len(matches)
		ids = append(ids, fm.MatchID)
		matches = append(matches, fm)
	}
	if err := mrows.Err(); err != nil {
		return PulseLeaderboard{}, err
	}

	if len(ids) > 0 {
		prows, err := r.pool.Query(ctx, `
			SELECT mp.match_id, mp.player_id, p.name, coalesce(mp.team, 0), mp.is_fixed_pair,
			       coalesce(mp.result, ''), mp.standing, mp.score
			FROM pulse_match_players mp
			JOIN players p USING (player_id)
			WHERE mp.match_id = ANY($1)
			ORDER BY mp.match_id, mp.seat`, ids)
		if err != nil {
			return PulseLeaderboard{}, fmt.Errorf("load finished pulse match players: %w", err)
		}
		defer prows.Close()

		for prows.Next() {
			var (
				mid int64
				fp  pulse.FinishedPlayer
			)
			if err := prows.Scan(&mid, &fp.PlayerID, &fp.Name, &fp.Team, &fp.IsFixedPair, &fp.Result, &fp.Standing, &fp.Score); err != nil {
				return PulseLeaderboard{}, fmt.Errorf("scan finished pulse match player: %w", err)
			}
			idx := byID[mid]
			matches[idx].Players = append(matches[idx].Players, fp)
		}
		if err := prows.Err(); err != nil {
			return PulseLeaderboard{}, err
		}
	}

	standings := pulse.NewRatingEngine(ratingModel).Rate(matches)
	return PulseLeaderboard{
		SeasonSlug:  foundSlug,
		SeasonName:  foundName,
		Mode:        mode,
		RatingModel: standings.Model,
		Individual:  standings.Individual,
		Pairs:       standings.Pairs,
	}, nil
}
