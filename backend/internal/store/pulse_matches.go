// TTA Pulse recent matches read, player pact reporting and admin pact rulings.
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

// Pact report sentinel errors.
var (
	ErrPulseMatchNotFound   = errors.New("pulse match not found")
	ErrPulseNotParticipant  = errors.New("only participants of this match can report a pact")
	ErrPulseBadAccused      = errors.New("accused player is not another participant in this match")
	ErrPulseAlreadyReported = errors.New("you already have an open pact report for this match")
	ErrPulseReportNotFound  = errors.New("pact report not found")
	ErrPulseReportClosed    = errors.New("pact report is already resolved")
	ErrPulseBadRuling       = errors.New("invalid pact ruling")
)

// PulseMatchPlayerRow is one seated player in a Pulse match.
type PulseMatchPlayerRow struct {
	Seat              int
	PlayerID          int64
	PlayerName        string
	Team              *int
	IsFixedPair       bool
	Result            *string
	Standing          *int
	Score             *int
	Place             *int // the seat's place in a finished free-for-all match, ranked as the ratings rank it
	RatingDelta       *float64
	ConservativeDelta *float64
	DeltaProvisional  bool
	ShieldDelta       *int
	ShieldAfter       *int
}

// PulseMatchRow is one Pulse match with its seated players, computed 2v2 totals and any ruling.
type PulseMatchRow struct {
	MatchID             int64
	SeasonSlug          string
	Mode                string
	GameCode            *string
	GameName            string
	State               string
	FailureCode         *string
	CreatedAt           time.Time
	StartedAt           *time.Time
	FinishedAt          *time.Time
	Team1Score          *int
	Team2Score          *int
	TeamOutcome         *string
	RulingForfeitTeam   *int
	RulingForfeitPlayer *string
	RulingNote          string
	RuledAt             *time.Time
	Age                 *string // the Age CGE last reported the game in: A, I, II, III or IV
	Players             []PulseMatchPlayerRow
	Videos              int // how many videos on the Movies page show it
}

// PulsePactReportRow is one pact violation report shown to moderators.
type PulsePactReportRow struct {
	ReportID     int64
	MatchID      int64
	Mode         string
	GameCode     *string
	ReporterName string
	AccusedName  *string
	Note         string
	State        string
	CreatedAt    time.Time
	ResolvedAt   *time.Time
	ResolvedNote string
}

// PulseMatchFilter filters and pages public Pulse matches.
type PulseMatchFilter struct {
	SeasonSlug string
	Mode       string
	State      string // "" for every state
	WithVideo  bool   // only matches a video on the Movies page shows
	Game       int64  // opens the page holding this match instead of Page, when the filters keep it; 0 for none
	Players    []string
	MatchAll   bool
	Page       int
	Limit      int
}

// PulseMatchPage is one page of Pulse matches with its total count.
type PulseMatchPage struct {
	Matches []PulseMatchRow
	Total   int
	Page    int
	Pages   int
}

// normalizePulseFilterPlayers trims, lowercases, deduplicates, drops empty names and caps at 6.
func normalizePulseFilterPlayers(players []string) []string {
	seen := make(map[string]struct{}, len(players))
	out := make([]string, 0, len(players))
	for _, raw := range players {
		name := strings.ToLower(strings.TrimSpace(raw))
		if name == "" {
			continue
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
		if len(out) >= 6 {
			break
		}
	}
	return out
}

// PulseMatches returns recent Pulse matches, optionally filtered by season slug and mode.
func (r *RatingsReader) PulseMatches(ctx context.Context, seasonSlug, mode string, limit int, asOf time.Time) ([]PulseMatchRow, error) {
	page, err := r.PulseMatchesPage(ctx, PulseMatchFilter{
		SeasonSlug: seasonSlug,
		Mode:       mode,
		Page:       1,
		Limit:      limit,
	}, asOf)
	if err != nil {
		return nil, err
	}
	return page.Matches, nil
}

// PulseMatchesPage returns a filtered, paginated page of Pulse matches with total/pages counts.
func (r *RatingsReader) PulseMatchesPage(ctx context.Context, filter PulseMatchFilter, asOf time.Time) (PulseMatchPage, error) {
	limit := filter.Limit
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	page := filter.Page
	if page < 1 {
		page = 1
	}
	seasonSlug := strings.TrimSpace(filter.SeasonSlug)
	mode := strings.TrimSpace(filter.Mode)
	players := normalizePulseFilterPlayers(filter.Players)

	where := `
		WHERE ($1 = '' OR s.slug = $1)
		  AND ($2 = '' OR m.mode = $2)
		  AND ($3 = '' OR m.state = $3)
		  AND (NOT $6::bool OR EXISTS (SELECT 1 FROM ` + shownVideosOfMatch + `))
		  AND (
		    cardinality($4::text[]) = 0
		    OR (
		      NOT $5::bool AND EXISTS (
		        SELECT 1
		        FROM pulse_match_players fmp
		        JOIN players fp2 ON fp2.player_id = fmp.player_id
		        WHERE fmp.match_id = m.match_id
		          AND lower(fp2.name) = ANY($4::text[])
		          AND NOT ` + hiddenPlayer("fp2.player_id") + `
		      )
		    )
		    OR (
		      $5::bool AND (
		        SELECT count(DISTINCT lower(fp2.name))
		        FROM pulse_match_players fmp
		        JOIN players fp2 ON fp2.player_id = fmp.player_id
		        WHERE fmp.match_id = m.match_id
		          AND lower(fp2.name) = ANY($4::text[])
		          AND NOT ` + hiddenPlayer("fp2.player_id") + `
		      ) = cardinality($4::text[])
		    )
		  )`
	args := []any{seasonSlug, mode, filter.State, players, filter.MatchAll, filter.WithVideo}

	var total int
	err := r.pool.QueryRow(ctx, `
		SELECT count(*)
		FROM pulse_matches m
		JOIN pulse_seasons s USING (season_id)
		`+where, args...).Scan(&total)
	if err != nil {
		return PulseMatchPage{}, fmt.Errorf("pulse matches count: %w", err)
	}
	pages := 1
	if total > 0 {
		pages = (total + limit - 1) / limit
	}
	if filter.Game != 0 {
		err := r.pool.QueryRow(ctx, `
			SELECT (n - 1) / $8 + 1 FROM (
			    SELECT m.match_id, row_number() OVER (ORDER BY `+pulseMatchesOrder+`) AS n
			    FROM pulse_matches m
			    JOIN pulse_seasons s USING (season_id)
			    LEFT JOIN pulse_slots sl USING (slot_id)
			    `+where+`) o
			WHERE match_id = $7`, append(args, filter.Game, limit)...).Scan(&page)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return PulseMatchPage{}, fmt.Errorf("pulse match's page: %w", err)
		}
	}
	matches, err := r.pulseMatchesQuery(ctx, where, args, limit, (page-1)*limit, asOf)
	if err != nil {
		return PulseMatchPage{}, err
	}
	return PulseMatchPage{Matches: matches, Total: total, Page: page, Pages: pages}, nil
}

// PulseMatchByID returns the Pulse match id, and false when there is none.
func (r *RatingsReader) PulseMatchByID(ctx context.Context, id int64, asOf time.Time) (PulseMatchRow, bool, error) {
	matches, err := r.pulseMatchesQuery(ctx, "WHERE m.match_id = $1", []any{id}, 1, 0, asOf)
	if err != nil || len(matches) == 0 {
		return PulseMatchRow{}, false, err
	}
	return matches[0], true, nil
}

// pulseMatchesOrder is the order Pulse matches m, with their slots sl, are listed in, newest first.
const pulseMatchesOrder = "coalesce(sl.starts_at, m.created_at) DESC, m.match_id DESC"

// shownVideosOfMatch is the videos on the Movies page that show Pulse match m.
const shownVideosOfMatch = `video_tagging vt JOIN videos v USING (video_id)
	WHERE vt.pulse_match_id = m.match_id AND coalesce(v.tta_override, v.is_tta)`

// pulseMatchesQuery reads up to limit matches that meet where, whose arguments are args, starting at offset.
func (r *RatingsReader) pulseMatchesQuery(ctx context.Context, where string, args []any, limit, offset int, asOf time.Time) ([]PulseMatchRow, error) {
	n := len(args)
	rows, err := r.pool.Query(ctx, `
		SELECT m.match_id, s.slug, m.mode, m.cge_game_code, m.game_name, m.state, m.failure_code,
		       coalesce(sl.starts_at, m.created_at), m.started_at, m.finished_at,
		       m.ruling_forfeit_team, `+shownPlayer("fp")+`, m.ruling_forfeit_player_id, m.ruling_note, m.ruled_at, m.age,
		       (SELECT count(*) FROM `+shownVideosOfMatch+`)::int
		FROM pulse_matches m
		JOIN pulse_seasons s USING (season_id)
		LEFT JOIN pulse_slots sl USING (slot_id)
		LEFT JOIN players fp ON fp.player_id = m.ruling_forfeit_player_id
		`+where+`
		ORDER BY `+pulseMatchesOrder+fmt.Sprintf(`
		LIMIT $%d OFFSET $%d`, n+1, n+2), append(args, limit, offset)...)
	if err != nil {
		return nil, fmt.Errorf("pulse matches query: %w", err)
	}
	defer rows.Close()

	var matches []PulseMatchRow
	var forfeits []*int64
	byID := make(map[int64]int)
	var ids []int64
	for rows.Next() {
		var m PulseMatchRow
		var forfeitPID *int64
		if err := rows.Scan(
			&m.MatchID, &m.SeasonSlug, &m.Mode, &m.GameCode, &m.GameName, &m.State, &m.FailureCode,
			&m.CreatedAt, &m.StartedAt, &m.FinishedAt,
			&m.RulingForfeitTeam, &m.RulingForfeitPlayer, &forfeitPID, &m.RulingNote, &m.RuledAt, &m.Age, &m.Videos,
		); err != nil {
			return nil, fmt.Errorf("scan pulse match: %w", err)
		}
		forfeits = append(forfeits, forfeitPID)
		byID[m.MatchID] = len(matches)
		ids = append(ids, m.MatchID)
		matches = append(matches, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return matches, nil
	}

	prows, err := r.pool.Query(ctx, `
		SELECT mp.match_id, mp.seat, mp.player_id, `+shownPlayer("p")+`, mp.team, mp.is_fixed_pair,
		       mp.result, mp.standing, mp.score
		FROM pulse_match_players mp
		JOIN players p USING (player_id)
		WHERE mp.match_id = ANY($1)
		ORDER BY mp.match_id, mp.seat`, ids)
	if err != nil {
		return nil, fmt.Errorf("pulse match players query: %w", err)
	}
	defer prows.Close()

	for prows.Next() {
		var (
			mid int64
			pl  PulseMatchPlayerRow
		)
		if err := prows.Scan(
			&mid, &pl.Seat, &pl.PlayerID, &pl.PlayerName, &pl.Team, &pl.IsFixedPair,
			&pl.Result, &pl.Standing, &pl.Score,
		); err != nil {
			return nil, fmt.Errorf("scan pulse match player: %w", err)
		}
		idx := byID[mid]
		matches[idx].Players = append(matches[idx].Players, pl)
	}
	if err := prows.Err(); err != nil {
		return nil, err
	}

	type seasonMode struct{ slug, mode string }
	deltasByPair := make(map[seasonMode]map[pulse.MatchPlayerKey]pulse.MatchDelta)
	for i := range matches {
		compute2v2Summary(&matches[i])
		if matches[i].State != "finished" {
			continue
		}
		placeSeats(&matches[i], forfeits[i])
		sm := seasonMode{slug: matches[i].SeasonSlug, mode: matches[i].Mode}
		deltas, ok := deltasByPair[sm]
		if !ok {
			if board, err := r.PulseLeaderboard(ctx, sm.slug, sm.mode, asOf); err == nil {
				deltas = board.MatchDeltas
			}
			deltasByPair[sm] = deltas
		}
		if deltas == nil {
			continue
		}
		for j := range matches[i].Players {
			key := pulse.MatchPlayerKey{MatchID: matches[i].MatchID, PlayerID: matches[i].Players[j].PlayerID}
			if d, found := deltas[key]; found {
				v := d.Delta
				cv := d.ConservativeDelta
				matches[i].Players[j].RatingDelta = &v
				matches[i].Players[j].ConservativeDelta = &cv
				matches[i].Players[j].DeltaProvisional = d.Provisional
				if d.ShieldDelta != 0 {
					sd, sa := d.ShieldDelta, d.ShieldAfter
					matches[i].Players[j].ShieldDelta = &sd
					matches[i].Players[j].ShieldAfter = &sa
				}
			}
		}
	}
	return matches, nil
}

// placeSeats sets each seat's place in a finished free-for-all match m, where forfeitPID is a ruled forfeit's player.
func placeSeats(m *PulseMatchRow, forfeitPID *int64) {
	if m.Mode == "2v2" {
		return
	}
	players := make([]pulse.FinishedPlayer, len(m.Players))
	for j, p := range m.Players {
		players[j] = pulse.FinishedPlayer{PlayerID: p.PlayerID, Standing: p.Standing}
		if p.Result != nil {
			players[j].Result = *p.Result
		}
	}
	for j, place := range pulse.Places(players, forfeitPID) {
		m.Players[j].Place = &place
	}
}

func compute2v2Summary(m *PulseMatchRow) {
	if m.Mode != "2v2" {
		return
	}
	if m.RulingForfeitTeam != nil {
		var out string
		if *m.RulingForfeitTeam == 1 {
			out = string(pulse.OutcomeTeam2Win)
		} else {
			out = string(pulse.OutcomeTeam1Win)
		}
		m.TeamOutcome = &out
	}
	if m.State != "finished" {
		return
	}
	results := make([]pulse.PlayerResult, 0, len(m.Players))
	for _, p := range m.Players {
		team := 0
		if p.Team != nil {
			team = *p.Team
		}
		res := ""
		if p.Result != nil {
			res = *p.Result
		}
		results = append(results, pulse.PlayerResult{Team: team, Result: res, Score: p.Score})
	}
	ts := pulse.Score2v2(results)
	t1, t2 := ts.Team1Score, ts.Team2Score
	m.Team1Score = &t1
	m.Team2Score = &t2
	if m.TeamOutcome == nil {
		out := string(ts.Outcome)
		m.TeamOutcome = &out
	}
}

// ReportPulsePact files a pact violation report for matchID by the signed-in participant.
func (s *PlayerStore) ReportPulsePact(ctx context.Context, sessionHash []byte, matchID int64, accusedName, note string, at time.Time) (int64, error) {
	var (
		status   string
		reportID *int64
	)
	err := s.pool.QueryRow(ctx, `
		SELECT status, report_id
		FROM pulse_report_pact($1, $2, $3, $4, $5)`,
		sessionHash, at.UTC(), matchID, strings.TrimSpace(accusedName), strings.TrimSpace(note),
	).Scan(&status, &reportID)
	if err != nil {
		return 0, fmt.Errorf("pulse_report_pact: %w", err)
	}
	switch status {
	case "ok":
		if reportID == nil {
			return 0, fmt.Errorf("pulse_report_pact returned ok with nil report_id")
		}
		return *reportID, nil
	case "not-found":
		return 0, ErrPulseMatchNotFound
	case "not-participant":
		return 0, ErrPulseNotParticipant
	case "bad-accused":
		return 0, ErrPulseBadAccused
	case "already-reported":
		return 0, ErrPulseAlreadyReported
	default:
		return 0, pulseRefusalError(status)
	}
}

// PulsePactReports returns pact reports filtered by state ("open", "upheld", "dismissed", or "" for all).
func (a *AdminStore) PulsePactReports(ctx context.Context, state string) ([]PulsePactReportRow, error) {
	rows, err := a.pool.Query(ctx, `
		SELECT r.report_id, r.match_id, m.mode, m.cge_game_code,
		       rep.name, acc.name, r.note, r.state, r.created_at, r.resolved_at, r.resolved_note
		FROM pulse_pact_reports r
		JOIN pulse_matches m USING (match_id)
		JOIN players rep ON rep.player_id = r.reporter_player_id
		LEFT JOIN players acc ON acc.player_id = r.accused_player_id
		WHERE ($1 = '' OR r.state = $1)
		ORDER BY r.created_at DESC, r.report_id DESC
		LIMIT 100`, strings.TrimSpace(state))
	if err != nil {
		return nil, fmt.Errorf("query pulse pact reports: %w", err)
	}
	defer rows.Close()

	var out []PulsePactReportRow
	for rows.Next() {
		var r PulsePactReportRow
		if err := rows.Scan(
			&r.ReportID, &r.MatchID, &r.Mode, &r.GameCode,
			&r.ReporterName, &r.AccusedName, &r.Note, &r.State,
			&r.CreatedAt, &r.ResolvedAt, &r.ResolvedNote,
		); err != nil {
			return nil, fmt.Errorf("scan pulse pact report: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ResolvePulsePactReport dismisses or upholds an open pact report; upholding applies a forfeit ruling on the match.
func (a *AdminStore) ResolvePulsePactReport(ctx context.Context, reportID int64, decision, forfeitPlayerName string, forfeitTeam *int, note string, at time.Time) error {
	if decision != "upheld" && decision != "dismissed" {
		return ErrPulseBadRuling
	}
	tx, err := a.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin resolve pact report: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		matchID  int64
		mode     string
		curState string
	)
	err = tx.QueryRow(ctx, `
		SELECT r.match_id, m.mode, r.state
		FROM pulse_pact_reports r
		JOIN pulse_matches m USING (match_id)
		WHERE r.report_id = $1
		FOR UPDATE`, reportID,
	).Scan(&matchID, &mode, &curState)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrPulseReportNotFound
	}
	if err != nil {
		return fmt.Errorf("load pact report %d: %w", reportID, err)
	}
	if curState != "open" {
		return ErrPulseReportClosed
	}

	if decision == "upheld" {
		var forfeitPID *int64
		if name := strings.TrimSpace(forfeitPlayerName); name != "" {
			var pid int64
			err := tx.QueryRow(ctx, `
				SELECT mp.player_id
				FROM pulse_match_players mp
				JOIN players p USING (player_id)
				WHERE mp.match_id = $1 AND lower(p.name) = lower($2)
				LIMIT 1`, matchID, name,
			).Scan(&pid)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrPulseBadRuling
			}
			if err != nil {
				return fmt.Errorf("lookup forfeit player: %w", err)
			}
			forfeitPID = &pid
		}
		if forfeitTeam != nil && (mode != "2v2" || (*forfeitTeam != 1 && *forfeitTeam != 2)) {
			return ErrPulseBadRuling
		}
		if forfeitTeam == nil && forfeitPID == nil {
			return ErrPulseBadRuling
		}
		if _, err := tx.Exec(ctx, `
			UPDATE pulse_matches
			SET ruling_forfeit_team = $2,
			    ruling_forfeit_player_id = $3,
			    ruling_note = $4,
			    ruled_at = $5
			WHERE match_id = $1`,
			matchID, forfeitTeam, forfeitPID, strings.TrimSpace(note), at.UTC(),
		); err != nil {
			return fmt.Errorf("apply pulse match ruling: %w", err)
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE pulse_pact_reports
		SET state = $2, resolved_at = $3, resolved_note = $4
		WHERE report_id = $1`,
		reportID, decision, at.UTC(), strings.TrimSpace(note),
	); err != nil {
		return fmt.Errorf("update pact report: %w", err)
	}
	return tx.Commit(ctx)
}
