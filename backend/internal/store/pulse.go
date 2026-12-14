// TTA Pulse persistence: public lobby state, player queue actions, slot launching and CGE match polling.
package store

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"ttacommunity/backend/internal/cge"
	"ttacommunity/backend/internal/pulse"
)

// Pulse sentinel errors returned by PlayerStore queue methods.
var (
	ErrPulseNoSeason       = errors.New("no active Pulse season")
	ErrPulseSlotLocked     = errors.New("this slot is already launching")
	ErrPulseSeasonClosing  = errors.New("new entries for this season are closed during the final 2 weeks — join next season")
	ErrPulseBadModes       = errors.New("invalid or duplicate mode preferences")
	ErrPulseBadPartner     = errors.New("invalid fixed 2v2 partner")
	ErrPulseNotReadyWindow = errors.New("ready-check is not open yet")
	ErrPulseNotQueued      = errors.New("not in the queue for this slot")
)

// pulseLaunchLockID is a fixed Postgres advisory lock key ensuring only one replica launches due Pulse slots.
const pulseLaunchLockID int64 = 747202612

// PulsePublicState holds the active season, upcoming :00/:30 slot timing and aggregate queue counts.
type PulsePublicState struct {
	SeasonSlug           string
	SeasonName           string
	SeasonStartsAt       time.Time
	SeasonEndsAt         time.Time
	Speed                string
	CardSet              string
	Rules                string
	CustomReserveSeconds *int
	Seating2v2           string
	SlotIntervalMinutes  int
	SlotStartsAt         time.Time
	ReadyCheckAt         time.Time
	LockAt               time.Time
	Phase                string
	QueuedTotal          int
	ReadyTotal           int
	Count1v1             int
	Count3p              int
	Count4p              int
	Count2v2Fixed        int
	Count2v2Random       int
}

// PulseMyQueue describes the signed-in player's queue entry for the upcoming slot.
type PulseMyQueue struct {
	CGELogin      string
	SlotStartsAt  time.Time
	Queued        bool
	Modes         []string
	FallbackModes []string
	PartnerName   *string
	PartnerMutual bool
	ReadyAt       *time.Time
	AutoRequeue   bool
}

// PulseState returns the active season and aggregate queue counts for the next :00/:30 slot.
// The boolean is false when no Pulse season covers the next slot.
func (r *RatingsReader) PulseState(ctx context.Context, at time.Time) (PulsePublicState, bool, error) {
	var st PulsePublicState
	err := r.pool.QueryRow(ctx, `
		SELECT season_slug, season_name, season_starts_at, season_ends_at,
		       speed, card_set, rules, custom_reserve_seconds, seating_2v2,
		       slot_interval_minutes,
		       slot_starts_at, ready_check_at, lock_at, phase,
		       queued_total, ready_total,
		       count_1v1, count_3p, count_4p, count_2v2_fixed, count_2v2_random
		FROM pulse_public_state($1)`, at.UTC(),
	).Scan(
		&st.SeasonSlug, &st.SeasonName, &st.SeasonStartsAt, &st.SeasonEndsAt,
		&st.Speed, &st.CardSet, &st.Rules, &st.CustomReserveSeconds, &st.Seating2v2,
		&st.SlotIntervalMinutes,
		&st.SlotStartsAt, &st.ReadyCheckAt, &st.LockAt, &st.Phase,
		&st.QueuedTotal, &st.ReadyTotal,
		&st.Count1v1, &st.Count3p, &st.Count4p, &st.Count2v2Fixed, &st.Count2v2Random,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return PulsePublicState{}, false, nil
	}
	if err != nil {
		return PulsePublicState{}, false, fmt.Errorf("pulse public state: %w", err)
	}
	return st, true, nil
}

// MyPulseQueue returns the signed-in player's queue entry for the upcoming slot.
func (s *PlayerStore) MyPulseQueue(ctx context.Context, sessionHash []byte, at time.Time) (PulseMyQueue, error) {
	var refusal *string
	var cgeLogin *string
	var out PulseMyQueue
	err := s.pool.QueryRow(ctx, `
		SELECT refusal, cge_login, slot_starts_at, queued, modes, fallback_modes, partner_name, partner_mutual, ready_at, auto_requeue
		FROM pulse_my_queue($1, $2)`, sessionHash, at.UTC(),
	).Scan(
		&refusal, &cgeLogin, &out.SlotStartsAt, &out.Queued,
		&out.Modes, &out.FallbackModes, &out.PartnerName, &out.PartnerMutual, &out.ReadyAt, &out.AutoRequeue,
	)
	if err != nil {
		return PulseMyQueue{}, fmt.Errorf("pulse_my_queue: %w", err)
	}
	if refusal != nil {
		return PulseMyQueue{}, pulseRefusalError(*refusal)
	}
	if cgeLogin != nil {
		out.CGELogin = *cgeLogin
	}
	return out, nil
}

// JoinPulseQueue adds or updates the signed-in player's Preferred and Fallback mode preferences for the upcoming slot.
func (s *PlayerStore) JoinPulseQueue(ctx context.Context, sessionHash []byte, modes, fallbackModes []string, partnerName string, autoRequeue bool, at time.Time) error {
	var res string
	err := s.pool.QueryRow(ctx, `SELECT pulse_join_queue_tiered($1, $2, $3, $4, $5, $6)`,
		sessionHash, at.UTC(), modes, fallbackModes, strings.TrimSpace(partnerName), autoRequeue,
	).Scan(&res)
	if err != nil {
		return fmt.Errorf("pulse_join_queue_tiered: %w", err)
	}
	return pulseRefusalError(res)
}

// LeavePulseQueue removes the signed-in player from the upcoming slot's queue.
func (s *PlayerStore) LeavePulseQueue(ctx context.Context, sessionHash []byte, at time.Time) error {
	var res string
	err := s.pool.QueryRow(ctx, `SELECT pulse_leave_queue($1, $2)`, sessionHash, at.UTC()).Scan(&res)
	if err != nil {
		return fmt.Errorf("pulse_leave_queue: %w", err)
	}
	return pulseRefusalError(res)
}

// MarkPulseReady confirms the signed-in player is ready during the ready-check window.
func (s *PlayerStore) MarkPulseReady(ctx context.Context, sessionHash []byte, at time.Time) error {
	var res string
	err := s.pool.QueryRow(ctx, `SELECT pulse_mark_ready($1, $2)`, sessionHash, at.UTC()).Scan(&res)
	if err != nil {
		return fmt.Errorf("pulse_mark_ready: %w", err)
	}
	return pulseRefusalError(res)
}

func pulseRefusalError(code string) error {
	switch code {
	case "ok", "":
		return nil
	case "signed-out":
		return ErrNoSession
	case "not-linked":
		return ErrNotLinked
	case "banned":
		return ErrMemberBanned
	case "no-season":
		return ErrPulseNoSeason
	case "slot-locked":
		return ErrPulseSlotLocked
	case "season-closing":
		return ErrPulseSeasonClosing
	case "bad-modes":
		return ErrPulseBadModes
	case "bad-partner":
		return ErrPulseBadPartner
	case "not-ready-window":
		return ErrPulseNotReadyWindow
	case "not-queued":
		return ErrPulseNotQueued
	default:
		return fmt.Errorf("unexpected pulse refusal %q", code)
	}
}

type duePulseSlot struct {
	slotID       int64
	seasonID     int64
	startsAt     time.Time
	speed        string
	cardSet      string
	rules        string
	customRes    *int
	seating2v2   string
	seasonPrefix string
}

// LaunchDuePulseSlots claims due :00/:30 slots under a Postgres advisory lock, matches ready players,
// creates and starts CGE games, and records them in pulse_matches. Returns the number of games started.
func (a *AdminStore) LaunchDuePulseSlots(ctx context.Context, games cge.GamesClient, now time.Time, rng *rand.Rand) (int, error) {
	tx, err := a.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin pulse claim tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var locked bool
	if err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock($1)`, pulseLaunchLockID).Scan(&locked); err != nil {
		return 0, fmt.Errorf("acquire pulse advisory lock: %w", err)
	}
	if !locked {
		return 0, nil
	}

	rows, err := tx.Query(ctx, `
		UPDATE pulse_slots sl
		SET state = 'launching'
		FROM pulse_seasons se
		WHERE sl.season_id = se.season_id
		  AND sl.state IN ('open', 'ready_check')
		  AND sl.starts_at - interval '30 seconds' <= $1
		RETURNING sl.slot_id, sl.season_id, sl.starts_at,
		          se.speed, se.card_set, se.rules, se.custom_reserve_seconds, se.seating_2v2, se.slug`, now.UTC())
	if err != nil {
		return 0, fmt.Errorf("claim due pulse slots: %w", err)
	}
	var slots []duePulseSlot
	for rows.Next() {
		var s duePulseSlot
		if err := rows.Scan(&s.slotID, &s.seasonID, &s.startsAt, &s.speed, &s.cardSet, &s.rules, &s.customRes, &s.seating2v2, &s.seasonPrefix); err != nil {
			rows.Close()
			return 0, fmt.Errorf("scan due pulse slot: %w", err)
		}
		slots = append(slots, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit pulse claim tx: %w", err)
	}

	launched := 0
	for _, sl := range slots {
		n, err := a.launchSlot(ctx, sl, games, now.UTC(), rng)
		if err != nil {
			return launched, err
		}
		launched += n
	}
	return launched, nil
}

func (a *AdminStore) launchSlot(ctx context.Context, sl duePulseSlot, games cge.GamesClient, now time.Time, rng *rand.Rand) (int, error) {
	rows, err := a.pool.Query(ctx, `
		SELECT q.player_id, q.cge_login, q.modes, q.fallback_modes, coalesce(q.partner_player_id, 0),
		       coalesce(pr.rating, 1500.0)
		FROM pulse_queue_entries q
		LEFT JOIN player_ratings pr
		       ON pr.player_id = q.player_id
		      AND pr.run_id = (SELECT run_id FROM current_run WHERE ranking_id = community_ranking())
		      AND pr.player_count = 2
		      AND pr.model_type = 'glicko2_daneo_continuous'
		WHERE q.slot_id = $1 AND q.ready_at IS NOT NULL
		ORDER BY q.joined_at, q.player_id`, sl.slotID)
	if err != nil {
		return 0, fmt.Errorf("load ready pulse entries: %w", err)
	}
	var entries []pulse.Entry
	for rows.Next() {
		var (
			pid         int64
			login       string
			rawModes    []string
			rawFallback []string
			partnerID   int64
			rating      float64
		)
		if err := rows.Scan(&pid, &login, &rawModes, &rawFallback, &partnerID, &rating); err != nil {
			rows.Close()
			return 0, fmt.Errorf("scan ready pulse entry: %w", err)
		}
		modes := make([]pulse.PreferenceMode, len(rawModes))
		for i, m := range rawModes {
			modes[i] = pulse.PreferenceMode(m)
		}
		fallback := make([]pulse.PreferenceMode, len(rawFallback))
		for i, m := range rawFallback {
			fallback[i] = pulse.PreferenceMode(m)
		}
		entries = append(entries, pulse.Entry{
			PlayerID:      pid,
			CGELogin:      login,
			Rating:        rating,
			Modes:         modes,
			FallbackModes: fallback,
			PartnerID:     partnerID,
		})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	res := pulse.Match(entries, pulse.Config{Seating2v2: pulse.SeatingPolicy(sl.seating2v2)}, rng)
	created := 0
	var matchedIDs []int64
	for i, m := range res.Matches {
		ref := fmt.Sprintf("pulse-%d-%d", sl.slotID, i+1)
		gameName := fmt.Sprintf("Pulse %s", m.Mode)
		if m.Mode == pulse.Match2v2 {
			gameName = "Pulse 2v2 - NO PACTS"
		}
		var (
			gameCode  *string
			state     string
			startedAt *time.Time
			manual    bool
			creatorID *int64
		)
		if games == nil {
			manual = true
			state = "running"
			t := now
			startedAt = &t
			cid := m.Players[0].PlayerID
			creatorID = &cid
		} else {
			logins := make([]string, len(m.Players))
			for j, p := range m.Players {
				logins[j] = p.CGELogin
			}
			game, err := games.CreateGame(ctx, cge.CreateGameRequest{
				Players:              logins,
				Speed:                sl.speed,
				CardSet:              sl.cardSet,
				Rules:                sl.rules,
				CustomReserveSeconds: sl.customRes,
				Name:                 gameName,
				Reference:            ref,
			})
			if err != nil {
				var apiErr *cge.APIError
				if errors.As(err, &apiErr) {
					slog.Warn("pulse cge create game failed", "mode", m.Mode, "reference", ref, "status", apiErr.Status, "cge_code", apiErr.Code)
				} else {
					slog.Warn("pulse cge create game failed", "mode", m.Mode, "reference", ref, "err", err)
				}
				continue
			}
			started, startErr := games.StartGame(ctx, game.Code)
			if startErr == nil {
				game = started
			} else {
				var apiErr *cge.APIError
				if errors.As(startErr, &apiErr) {
					slog.Warn("pulse cge start game failed", "mode", m.Mode, "game_code", game.Code, "status", apiErr.Status, "cge_code", apiErr.Code)
				} else {
					slog.Warn("pulse cge start game failed", "mode", m.Mode, "game_code", game.Code, "err", startErr)
				}
			}
			code := game.Code
			gameCode = &code
			state = game.State
			startedAt = game.StartedAt
		}

		tx, err := a.pool.Begin(ctx)
		if err != nil {
			return created, fmt.Errorf("begin pulse match insert: %w", err)
		}
		var matchID int64
		err = tx.QueryRow(ctx, `
			INSERT INTO pulse_matches (season_id, slot_id, mode, reference, cge_game_code, game_name, state, created_at, started_at, manual, creator_player_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
			RETURNING match_id`,
			sl.seasonID, sl.slotID, string(m.Mode), ref, gameCode, gameName, state, now, startedAt, manual, creatorID,
		).Scan(&matchID)
		if err != nil {
			_ = tx.Rollback(ctx)
			return created, fmt.Errorf("insert pulse match: %w", err)
		}
		for _, p := range m.Players {
			var team *int
			if p.Team > 0 {
				tVal := p.Team
				team = &tVal
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO pulse_match_players (match_id, seat, player_id, cge_login, team, is_fixed_pair)
				VALUES ($1, $2, $3, $4, $5, $6)`,
				matchID, p.Seat, p.PlayerID, p.CGELogin, team, p.IsFixedPair,
			); err != nil {
				_ = tx.Rollback(ctx)
				return created, fmt.Errorf("insert pulse match player: %w", err)
			}
		}
		if err := tx.Commit(ctx); err != nil {
			return created, fmt.Errorf("commit pulse match: %w", err)
		}
		for _, p := range m.Players {
			matchedIDs = append(matchedIDs, p.PlayerID)
		}
		created++
	}

	finalState := "launched"
	if created == 0 {
		finalState = "skipped"
	}
	if _, err := a.pool.Exec(ctx, `UPDATE pulse_slots SET state = $2, launched_at = $3 WHERE slot_id = $1`, sl.slotID, finalState, now); err != nil {
		return created, fmt.Errorf("mark slot %s: %w", finalState, err)
	}
	if err := a.carryOverUnmatched(ctx, sl, matchedIDs, now); err != nil {
		slog.Warn("pulse auto-requeue carry-over failed", "slot_id", sl.slotID, "err", err)
	}
	return created, nil
}

// carryOverUnmatched rolls over ready-but-unmatched players who opted into auto_requeue
// into the next scheduled slot (with ready_at reset to NULL so they must confirm ready again).
func (a *AdminStore) carryOverUnmatched(ctx context.Context, sl duePulseSlot, matchedIDs []int64, now time.Time) error {
	if matchedIDs == nil {
		matchedIDs = []int64{}
	}
	_, err := a.pool.Exec(ctx, `
		WITH next_slot AS (
			SELECT pulse_next_slot_start($1) AS starts_at
		),
		target AS (
			INSERT INTO pulse_slots (season_id, starts_at, state)
			SELECT se.season_id, ns.starts_at, 'open'
			FROM next_slot ns
			JOIN pulse_seasons se ON se.season_id = $2
			WHERE se.starts_at <= ns.starts_at AND se.ends_at > ns.starts_at
			ON CONFLICT (starts_at) DO UPDATE SET state = pulse_slots.state
			RETURNING slot_id
		)
		INSERT INTO pulse_queue_entries (slot_id, player_id, cge_login, modes, fallback_modes, partner_player_id, joined_at, auto_requeue)
		SELECT t.slot_id, q.player_id, q.cge_login, q.modes, q.fallback_modes, q.partner_player_id, $3, q.auto_requeue
		FROM pulse_queue_entries q
		CROSS JOIN target t
		WHERE q.slot_id = $4
		  AND q.auto_requeue = true
		  AND (q.ready_at IS NOT NULL OR (SELECT count(*) FROM pulse_queue_entries q2 WHERE q2.slot_id = $4) = 1)
		  AND NOT (q.player_id = ANY($5::bigint[]))
		ON CONFLICT (slot_id, player_id) DO NOTHING`,
		sl.startsAt, sl.seasonID, now, sl.slotID, matchedIDs,
	)
	return err
}

// PollPulseMatches queries CGE for active prepared/running API-managed Pulse matches and updates finished results.
func (a *AdminStore) PollPulseMatches(ctx context.Context, games cge.GamesClient, now time.Time) (int, error) {
	if games == nil {
		return 0, nil
	}
	rows, err := a.pool.Query(ctx, `
		SELECT match_id, cge_game_code
		FROM pulse_matches
		WHERE NOT manual AND state IN ('prepared', 'running') AND cge_game_code IS NOT NULL
		ORDER BY created_at`)
	if err != nil {
		return 0, fmt.Errorf("query active pulse matches: %w", err)
	}
	type activeMatch struct {
		id   int64
		code string
	}
	var active []activeMatch
	for rows.Next() {
		var m activeMatch
		if err := rows.Scan(&m.id, &m.code); err != nil {
			rows.Close()
			return 0, fmt.Errorf("scan active pulse match: %w", err)
		}
		active = append(active, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	updated := 0
	for _, m := range active {
		g, err := games.GetGame(ctx, m.code)
		if err != nil {
			continue
		}
		if g.State != "running" && g.State != "finished" && g.State != "cancelled" {
			continue
		}
		tx, err := a.pool.Begin(ctx)
		if err != nil {
			return updated, fmt.Errorf("begin pulse poll tx: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE pulse_matches
			SET state = $2, started_at = coalesce($3, started_at), finished_at = coalesce($4, finished_at)
			WHERE match_id = $1`, m.id, g.State, g.StartedAt, g.FinishedAt); err != nil {
			_ = tx.Rollback(ctx)
			return updated, fmt.Errorf("update pulse match %d: %w", m.id, err)
		}
		if g.State == "finished" {
			for _, p := range g.Players {
				if _, err := tx.Exec(ctx, `
					UPDATE pulse_match_players
					SET result = $3, standing = $4, score = $5
					WHERE match_id = $1 AND seat = $2`,
					m.id, p.Seat, p.Result, p.Standing, p.Score); err != nil {
					_ = tx.Rollback(ctx)
					return updated, fmt.Errorf("update pulse match player: %w", err)
				}
			}
		}
		if err := tx.Commit(ctx); err != nil {
			return updated, fmt.Errorf("commit pulse poll tx: %w", err)
		}
		updated++
	}
	return updated, nil
}
