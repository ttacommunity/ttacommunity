// TTA Pulse seasons listing and seasonal per-mode leaderboard computation.
package store

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"ttacommunity/backend/internal/pulse"
)

// ErrPulseSeasonNotFound is returned when a requested Pulse season slug does not exist.
var (
	ErrPulseSeasonNotFound = errors.New("pulse season not found")
	ErrPulseSeasonExists   = errors.New("pulse season slug already exists")
	ErrPulseBadSeason      = errors.New("invalid pulse season settings")
)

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
	SlotIntervalMinutes  int
	SealLeadDays         int
}

// PulseLeaderboard holds one season and mode's computed standings.
type PulseLeaderboard struct {
	SeasonSlug                string
	SeasonName                string
	Mode                      string
	CalibratedCount           int
	CalibrationTarget         int
	CalibrationMaxPerOpponent int
	ConservativeFactor        float64
	MaxInactivityTier         int
	MaxUpsetShield            int
	Individual                []pulse.StandingRow
	Pairs                     []pulse.PairStandingRow
	MatchDeltas               map[pulse.MatchPlayerKey]pulse.MatchDelta
	Countries                 map[string]string
}

// PulseSeasons lists all Pulse seasons, newest first.
func (r *RatingsReader) PulseSeasons(ctx context.Context) ([]PulseSeasonRow, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT slug, name, starts_at, ends_at, speed, card_set, rules,
		       custom_reserve_seconds, seating_2v2, slot_interval_minutes, seal_lead_days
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
			&s.CustomReserveSeconds, &s.Seating2v2, &s.SlotIntervalMinutes, &s.SealLeadDays,
		); err != nil {
			return nil, fmt.Errorf("scan pulse season: %w", err)
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// PulsePlayers names everyone who finished a Pulse match in any season, by name, hidden players left out.
func (r *RatingsReader) PulsePlayers(ctx context.Context) ([]string, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT p.name FROM players p
		WHERE EXISTS (SELECT 1 FROM pulse_match_players mp JOIN pulse_matches m USING (match_id)
		              WHERE mp.player_id = p.player_id AND m.state = 'finished')
		  AND `+notHiddenPlayer+`
		ORDER BY lower(p.name), p.name`)
	if err != nil {
		return nil, fmt.Errorf("pulse players query: %w", err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("reading pulse players: %w", err)
	}
	return names, nil
}

// pulseBoard is a season's board for one mode as it was rated, with what it was rated from: how many matches had
// finished, when the last finished or was ruled on, when a team was last renamed, the season's window, seal cutoff and
// sealed state, and the hour.
type pulseBoard struct {
	finished             int64
	changed, teams, hour int64
	startsAt, endsAt     int64
	sealLeadDays         int
	sealed               bool
	board                PulseLeaderboard
}

// PulseLeaderboard returns the standings of seasonSlug (the latest season when empty) for mode as of asOf. A
// board is rated once and kept: it is rated again when a match of the season finishes or is ruled on, a team that played in it is
// renamed, the season's window or seal cutoff changes, or the hour changes, since the inactivity penalty moves with time. The board returned is shared: read it only.
func (r *RatingsReader) PulseLeaderboard(ctx context.Context, seasonSlug, mode string, asOf time.Time) (PulseLeaderboard, error) {
	slug := strings.TrimSpace(seasonSlug)
	var season int64
	stamp := pulseBoard{hour: asOf.Truncate(time.Hour).Unix()}
	var changed, teams, startsAt, endsAt time.Time
	err := r.pool.QueryRow(ctx, `
		SELECT se.season_id, se.starts_at, se.ends_at, se.seal_lead_days,
		       (SELECT count(*) FROM pulse_matches m WHERE m.season_id = se.season_id AND m.state = 'finished'),
		       (SELECT coalesce(max(greatest(m.finished_at, m.ruled_at)), 'epoch') FROM pulse_matches m WHERE m.season_id = se.season_id),
		       (SELECT coalesce(max(t.updated_at), 'epoch') FROM pulse_teams t
		        WHERE EXISTS (SELECT FROM pulse_matches m JOIN pulse_match_players a USING (match_id) JOIN pulse_match_players b USING (match_id)
		                      WHERE m.season_id = se.season_id AND a.player_id = t.player_a_id AND b.player_id = t.player_b_id))
		FROM pulse_seasons se WHERE $1 = '' OR se.slug = $1
		ORDER BY ($2::boolean AND se.starts_at <= $3) DESC, se.starts_at DESC LIMIT 1`, slug, !asOf.IsZero(), asOf.UTC()).Scan(&season, &startsAt, &endsAt, &stamp.sealLeadDays, &stamp.finished, &changed, &teams)
	if errors.Is(err, pgx.ErrNoRows) {
		return PulseLeaderboard{}, ErrPulseSeasonNotFound
	}
	if err != nil {
		return PulseLeaderboard{}, fmt.Errorf("reading what a pulse board is rated from: %w", err)
	}
	stamp.changed, stamp.teams = changed.UnixNano(), teams.UnixNano()
	stamp.startsAt, stamp.endsAt = startsAt.UnixNano(), endsAt.UnixNano()
	effectiveAsOf, sealAt := pulseSealTimes(asOf, startsAt, endsAt, stamp.sealLeadDays)
	stamp.sealed = !sealAt.IsZero() && !effectiveAsOf.IsZero() && !effectiveAsOf.Before(sealAt)
	kept, err := r.pulseBoards.GetFresh(season, mode,
		func(b pulseBoard) bool {
			return b.finished == stamp.finished && b.changed == stamp.changed && b.teams == stamp.teams &&
				b.startsAt == stamp.startsAt && b.endsAt == stamp.endsAt && b.sealLeadDays == stamp.sealLeadDays &&
				b.sealed == stamp.sealed && b.hour == stamp.hour
		},
		func() (pulseBoard, error) {
			r.pulseRated.Add(1)
			board, err := r.ratePulseSeason(ctx, seasonSlug, mode, asOf)
			stamp.board = board
			return stamp, err
		})
	if err != nil {
		return PulseLeaderboard{}, err
	}
	board := kept.board
	board.Countries = r.loadPlayerCountries(ctx, board)
	return board, nil
}

// ratePulseSeason computes seasonal standings for seasonSlug (or latest season if empty) and mode as of asOf.
func (r *RatingsReader) ratePulseSeason(ctx context.Context, seasonSlug, mode string, asOf time.Time) (PulseLeaderboard, error) {
	slug := strings.TrimSpace(seasonSlug)
	var (
		seasonID     int64
		foundSlug    string
		foundName    string
		startsAt     time.Time
		endsAt       time.Time
		sealLeadDays int
	)
	var err error
	if slug == "" {
		err = r.pool.QueryRow(ctx, `
			SELECT season_id, slug, name, starts_at, ends_at, seal_lead_days
			FROM pulse_seasons
			ORDER BY ($1::boolean AND starts_at <= $2) DESC, starts_at DESC
			LIMIT 1`, !asOf.IsZero(), asOf.UTC(),
		).Scan(&seasonID, &foundSlug, &foundName, &startsAt, &endsAt, &sealLeadDays)
	} else {
		err = r.pool.QueryRow(ctx, `
			SELECT season_id, slug, name, starts_at, ends_at, seal_lead_days
			FROM pulse_seasons
			WHERE slug = $1`, slug,
		).Scan(&seasonID, &foundSlug, &foundName, &startsAt, &endsAt, &sealLeadDays)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return PulseLeaderboard{}, ErrPulseSeasonNotFound
	}
	if err != nil {
		return PulseLeaderboard{}, fmt.Errorf("load pulse season for leaderboard: %w", err)
	}

	matches, err := pulseSeasonMatches(ctx, r.pool, seasonID, pulse.MatchMode(mode))
	if err != nil {
		return PulseLeaderboard{}, err
	}
	effectiveAsOf, sealAt := pulseSealTimes(asOf, startsAt, endsAt, sealLeadDays)
	standings := pulse.NewRatingEngine().RateModeAtSeal(pulse.MatchMode(mode), matches, effectiveAsOf, sealAt)
	if !standings.Settled {
		slog.Warn("pulse: the standings' calibration did not settle", "season", foundSlug, "mode", mode, "matches", len(matches))
	}
	standings.Individual = slices.DeleteFunc(standings.Individual, func(row pulse.StandingRow) bool { return row.Name == DeletedPlayer })
	standings.Pairs = slices.DeleteFunc(standings.Pairs, func(row pulse.PairStandingRow) bool {
		return row.PlayerA == DeletedPlayer || row.PlayerB == DeletedPlayer
	})
	rank := 0
	for i := range standings.Individual {
		if !standings.Individual[i].Provisional {
			rank++
			standings.Individual[i].Rank = rank
		}
	}
	rank = 0
	for i := range standings.Pairs {
		if !standings.Pairs[i].Provisional {
			rank++
			standings.Pairs[i].Rank = rank
		}
	}
	if len(standings.Pairs) > 0 {
		teamNames := r.loadPulseTeamNames(ctx)
		for i := range standings.Pairs {
			key := canonicalNamePair(standings.Pairs[i].PlayerA, standings.Pairs[i].PlayerB)
			if tn, ok := teamNames[key]; ok {
				v := tn
				standings.Pairs[i].TeamName = &v
			}
		}
	}
	return PulseLeaderboard{
		SeasonSlug:                foundSlug,
		SeasonName:                foundName,
		Mode:                      mode,
		CalibratedCount:           standings.CalibratedCount,
		CalibrationTarget:         standings.CalibrationTarget,
		CalibrationMaxPerOpponent: standings.CalibrationMaxPerOpponent,
		ConservativeFactor:        standings.ConservativeFactor,
		MaxInactivityTier:         standings.MaxInactivityTier,
		MaxUpsetShield:            standings.MaxUpsetShield,
		Individual:                standings.Individual,
		Pairs:                     standings.Pairs,
		MatchDeltas:               standings.MatchDeltas,
	}, nil
}

// PulseSeasonInput holds fields for creating a Pulse season in admin.
type PulseSeasonInput struct {
	Slug                 string
	Name                 string
	StartsAt             time.Time
	EndsAt               time.Time
	Speed                string
	CardSet              string
	Rules                string
	CustomReserveSeconds *int
	Seating2v2           string
	SlotIntervalMinutes  int
	SealLeadDays         *int
}

// PulseSeasonPatch holds optional fields for updating a Pulse season in admin.
type PulseSeasonPatch struct {
	Name                 *string
	StartsAt             *time.Time
	EndsAt               *time.Time
	CustomReserveSeconds *int
	ClearCustomReserve   bool
	Seating2v2           *string
	SlotIntervalMinutes  *int
	SealLeadDays         *int
}

// PulseSeasons lists all Pulse seasons for admin, newest first.
func (a *AdminStore) PulseSeasons(ctx context.Context) ([]PulseSeasonRow, error) {
	rows, err := a.pool.Query(ctx, `
		SELECT slug, name, starts_at, ends_at, speed, card_set, rules,
		       custom_reserve_seconds, seating_2v2, slot_interval_minutes, seal_lead_days
		FROM pulse_seasons
		ORDER BY starts_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("admin pulse seasons query: %w", err)
	}
	defer rows.Close()

	var out []PulseSeasonRow
	for rows.Next() {
		var s PulseSeasonRow
		if err := rows.Scan(
			&s.Slug, &s.Name, &s.StartsAt, &s.EndsAt,
			&s.Speed, &s.CardSet, &s.Rules,
			&s.CustomReserveSeconds, &s.Seating2v2, &s.SlotIntervalMinutes, &s.SealLeadDays,
		); err != nil {
			return nil, fmt.Errorf("scan admin pulse season: %w", err)
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// CreatePulseSeason inserts a new Pulse season and returns it.
func (a *AdminStore) CreatePulseSeason(ctx context.Context, in PulseSeasonInput) (PulseSeasonRow, error) {
	slug := strings.TrimSpace(strings.ToLower(in.Slug))
	name := strings.TrimSpace(in.Name)
	if slug == "" || name == "" || !in.EndsAt.After(in.StartsAt) {
		return PulseSeasonRow{}, ErrPulseBadSeason
	}
	if in.Speed == "" {
		in.Speed = "superBlitz"
	}
	if in.CardSet == "" {
		in.CardSet = "mix"
	}
	if in.Rules == "" {
		in.Rules = "digital"
	}
	if in.Seating2v2 == "" {
		in.Seating2v2 = "random"
	}
	if in.SlotIntervalMinutes == 0 {
		in.SlotIntervalMinutes = 30
	}
	sealLeadDays := pulse.DefaultSeasonSealLeadDays
	if in.SealLeadDays != nil {
		sealLeadDays = *in.SealLeadDays
	}
	var out PulseSeasonRow
	err := a.pool.QueryRow(ctx, `
		INSERT INTO pulse_seasons (slug, name, starts_at, ends_at, speed, card_set, rules, custom_reserve_seconds, seating_2v2, slot_interval_minutes, seal_lead_days)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING slug, name, starts_at, ends_at, speed, card_set, rules, custom_reserve_seconds, seating_2v2, slot_interval_minutes, seal_lead_days`,
		slug, name, in.StartsAt.UTC(), in.EndsAt.UTC(),
		in.Speed, in.CardSet, in.Rules, in.CustomReserveSeconds, in.Seating2v2, in.SlotIntervalMinutes, sealLeadDays,
	).Scan(
		&out.Slug, &out.Name, &out.StartsAt, &out.EndsAt,
		&out.Speed, &out.CardSet, &out.Rules,
		&out.CustomReserveSeconds, &out.Seating2v2, &out.SlotIntervalMinutes, &out.SealLeadDays,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return PulseSeasonRow{}, ErrPulseSeasonExists
		}
		if isCheckViolation(err) {
			return PulseSeasonRow{}, ErrPulseBadSeason
		}
		return PulseSeasonRow{}, fmt.Errorf("create pulse season: %w", err)
	}
	return out, nil
}

// UpdatePulseSeason updates mutable fields of an existing Pulse season by slug.
func (a *AdminStore) UpdatePulseSeason(ctx context.Context, slug string, p PulseSeasonPatch) (PulseSeasonRow, error) {
	var out PulseSeasonRow
	err := a.pool.QueryRow(ctx, `
		UPDATE pulse_seasons
		SET name = coalesce($2, name),
		    starts_at = coalesce($3, starts_at),
		    ends_at = coalesce($4, ends_at),
		    custom_reserve_seconds = CASE WHEN $5 THEN NULL ELSE coalesce($6, custom_reserve_seconds) END,
		    seating_2v2 = coalesce($7, seating_2v2),
		    slot_interval_minutes = coalesce($8, slot_interval_minutes),
		    seal_lead_days = coalesce($9, seal_lead_days)
		WHERE slug = $1
		RETURNING slug, name, starts_at, ends_at, speed, card_set, rules, custom_reserve_seconds, seating_2v2, slot_interval_minutes, seal_lead_days`,
		strings.TrimSpace(slug), p.Name, p.StartsAt, p.EndsAt,
		p.ClearCustomReserve, p.CustomReserveSeconds, p.Seating2v2, p.SlotIntervalMinutes, p.SealLeadDays,
	).Scan(
		&out.Slug, &out.Name, &out.StartsAt, &out.EndsAt,
		&out.Speed, &out.CardSet, &out.Rules,
		&out.CustomReserveSeconds, &out.Seating2v2, &out.SlotIntervalMinutes, &out.SealLeadDays,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return PulseSeasonRow{}, ErrPulseSeasonNotFound
	}
	if err != nil {
		if isCheckViolation(err) {
			return PulseSeasonRow{}, ErrPulseBadSeason
		}
		return PulseSeasonRow{}, fmt.Errorf("update pulse season: %w", err)
	}
	return out, nil
}

func isUniqueViolation(err error) bool {
	return strings.Contains(err.Error(), "SQLSTATE 23505")
}

func isCheckViolation(err error) bool {
	return strings.Contains(err.Error(), "SQLSTATE 23514")
}

func canonicalNamePair(a, b string) string {
	la, lb := strings.ToLower(a), strings.ToLower(b)
	if la > lb {
		la, lb = lb, la
	}
	return la + "\x00" + lb
}

func (r *RatingsReader) loadPulseTeamNames(ctx context.Context) map[string]string {
	out := make(map[string]string)
	rows, err := r.pool.Query(ctx, `
		SELECT pa.name, pb.name, t.name
		FROM pulse_teams t
		JOIN players pa ON pa.player_id = t.player_a_id
		JOIN players pb ON pb.player_id = t.player_b_id`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var a, b, name string
		if rows.Scan(&a, &b, &name) == nil {
			out[canonicalNamePair(a, b)] = name
		}
	}
	return out
}

func (r *RatingsReader) loadPlayerCountries(ctx context.Context, board PulseLeaderboard) map[string]string {
	seen := make(map[string]struct{}, len(board.Individual)+2*len(board.Pairs))
	for _, row := range board.Individual {
		seen[row.Name] = struct{}{}
	}
	for _, p := range board.Pairs {
		seen[p.PlayerA] = struct{}{}
		seen[p.PlayerB] = struct{}{}
	}
	if len(seen) == 0 {
		return nil
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	rows, err := r.pool.Query(ctx, `
		SELECT p.name, m.country_code
		FROM players p
		JOIN members m ON m.player_id = p.player_id
		WHERE p.name = ANY($1) AND m.country_code IS NOT NULL`, names)
	if err != nil {
		slog.Warn("pulse: could not load player countries", "err", err)
		return nil
	}
	defer rows.Close()
	out := make(map[string]string, len(names))
	for rows.Next() {
		var name, code string
		if rows.Scan(&name, &code) == nil {
			out[name] = code
		}
	}
	return out
}

// pulseSeasonMatches returns the finished matches of season seasonID in mode (overall: 1v1, 3p and 4p together),
// oldest first, each with its seats; a hidden player's name is the shown one.
func pulseSeasonMatches(ctx context.Context, db conn, seasonID int64, mode pulse.MatchMode) ([]pulse.FinishedMatch, error) {
	mrows, err := db.Query(ctx, `
		SELECT match_id, mode, coalesce(finished_at, created_at), ruling_forfeit_team, ruling_forfeit_player_id
		FROM pulse_matches
		WHERE season_id = $1 AND state = 'finished' AND (mode = $2 OR ($2 = 'overall' AND mode IN ('1v1', '3p', '4p')))
		ORDER BY coalesce(finished_at, created_at) ASC, match_id ASC`, seasonID, string(mode))
	if err != nil {
		return nil, fmt.Errorf("load finished pulse matches: %w", err)
	}
	defer mrows.Close()
	var matches []pulse.FinishedMatch
	byID := make(map[int64]int)
	var ids []int64
	for mrows.Next() {
		var fm pulse.FinishedMatch
		if err := mrows.Scan(&fm.MatchID, &fm.Mode, &fm.FinishedAt, &fm.RulingForfeitTeam, &fm.RulingForfeitPlayerID); err != nil {
			return nil, fmt.Errorf("scan finished pulse match: %w", err)
		}
		byID[fm.MatchID] = len(matches)
		ids = append(ids, fm.MatchID)
		matches = append(matches, fm)
	}
	if err := mrows.Err(); err != nil {
		return nil, fmt.Errorf("read finished pulse matches: %w", err)
	}
	if len(ids) == 0 {
		return nil, nil
	}
	prows, err := db.Query(ctx, `
		SELECT mp.match_id, mp.player_id, `+shownPlayer("p")+`, coalesce(mp.team, 0), mp.is_fixed_pair,
		       coalesce(mp.result, ''), mp.standing, mp.score
		FROM pulse_match_players mp
		JOIN players p USING (player_id)
		WHERE mp.match_id = ANY($1)
		ORDER BY mp.match_id, mp.seat`, ids)
	if err != nil {
		return nil, fmt.Errorf("load finished pulse match players: %w", err)
	}
	defer prows.Close()
	for prows.Next() {
		var (
			mid int64
			fp  pulse.FinishedPlayer
		)
		if err := prows.Scan(&mid, &fp.PlayerID, &fp.Name, &fp.Team, &fp.IsFixedPair, &fp.Result, &fp.Standing, &fp.Score); err != nil {
			return nil, fmt.Errorf("scan finished pulse match player: %w", err)
		}
		matches[byID[mid]].Players = append(matches[byID[mid]].Players, fp)
	}
	if err := prows.Err(); err != nil {
		return nil, fmt.Errorf("read finished pulse match players: %w", err)
	}
	return matches, nil
}

// pulseSealTimes returns the time a season running from startsAt to endsAt is rated as of, which is asOf but never
// after its end, and when its ratings seal: sealLeadDays before the end, or at the end when sealLeadDays is 0 or
// the season is not longer than that. Both are zero-safe: with no asOf or no end nothing seals.
func pulseSealTimes(asOf, startsAt, endsAt time.Time, sealLeadDays int) (ratedAsOf, sealAt time.Time) {
	if asOf.IsZero() || endsAt.IsZero() {
		return asOf, time.Time{}
	}
	if asOf.After(endsAt) {
		asOf = endsAt
	}
	sealAt = endsAt
	lead := time.Duration(sealLeadDays) * 24 * time.Hour
	if !startsAt.IsZero() && lead > 0 && endsAt.Sub(startsAt) > lead {
		sealAt = endsAt.Add(-lead)
	}
	return asOf, sealAt
}
