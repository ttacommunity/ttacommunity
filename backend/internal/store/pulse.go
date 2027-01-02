// TTA Pulse persistence: public lobby state, player queue actions, slot launching and CGE match polling.
package store

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"ttacommunity/backend/internal/cge"
	"ttacommunity/backend/internal/pulse"
)

// Pulse sentinel errors returned by PlayerStore queue methods.
var (
	ErrPulseNoSeason               = errors.New("no active Pulse season")
	ErrPulseSlotLocked             = errors.New("this slot is already launching")
	ErrPulseOneAccountRequired     = errors.New("confirm the one-account rule before joining TTA Pulse")
	ErrPulseTimeoutWarningRequired = errors.New("acknowledge the timeout warning before joining TTA Pulse")
	ErrPulseBadModes               = errors.New("invalid or duplicate mode preferences")
	ErrPulseBadPartner             = errors.New("invalid fixed 2v2 partner")
	ErrPulseNoPlayer               = errors.New("connect your CGE account first: Pulse plays as your CGE account")
	ErrPulseNotReadyWindow         = errors.New("ready-check is not open yet")
	ErrPulseNotQueued              = errors.New("not in the queue for this slot")
	ErrPulseCGEBlocked             = errors.New("CGE could not seat your account in TTA Pulse")
	ErrPulseBlockNotFound          = errors.New("pulse CGE block not found")
)

// PulseCGEBlockedError is a refused queue join for a member barred after a CGE launch refusal.
type PulseCGEBlockedError struct{ Reason string }

func (e PulseCGEBlockedError) Error() string {
	switch e.Reason {
	case "expansion_missing":
		return "this TTA Pulse season requires the New Leaders & Wonders expansion, which CGE says your account does not own: once you own it, sign in with CGE again"
	case "cge_not_connected":
		return "connect your CGE account first: Pulse plays as your CGE account"
	case "expansion_unchecked":
		return "this TTA Pulse season requires the New Leaders & Wonders expansion, and CGE has not told us whether you own it: check with CGE on the Pulse page first"
	case "player_not_linked":
		return "CGE could not seat your account — reconnect your CGE account in Account Settings"
	default:
		return fmt.Sprintf("CGE could not start a game for your account (%s)", e.Reason)
	}
}

func (e PulseCGEBlockedError) Unwrap() error { return ErrPulseCGEBlocked }

// PulsePartnerError is a refused partner list, saying what is wrong; it is an ErrPulseBadPartner.
type PulsePartnerError struct{ Why string }

func (e PulsePartnerError) Error() string { return e.Why }

func (e PulsePartnerError) Unwrap() error { return ErrPulseBadPartner }

// pulsePartnerRefusal is the error for a partner refusal code of the database's, or nil when code is not one.
func pulsePartnerRefusal(code string) error {
	kind, name, _ := strings.Cut(code, ":")
	switch kind {
	case "unknown-partner":
		return PulsePartnerError{fmt.Sprintf("no rated player is named %q", name)}
	case "twice-partner":
		return PulsePartnerError{fmt.Sprintf("%s is named twice as a partner", name)}
	case "self-partner":
		return PulsePartnerError{"you cannot name yourself as a partner"}
	case "too-many-partners":
		return PulsePartnerError{fmt.Sprintf("at most %d partners", pulse.MaxPreferredPartners)}
	case "fixed-needs-partner":
		return PulsePartnerError{"2v2 (Fixed Partner) needs a partner"}
	case "partner-needs-fixed":
		return PulsePartnerError{"partners are only for 2v2 Fixed: turn it on or remove them"}
	}
	return nil
}

// The advisory locks that let one api at a time launch due slots, and one talk to CGE about Pulse's games.
const (
	pulseLaunchLockID  int64 = 747202612
	pulseGamesLockID   int64 = 747202613
	pulseHistoryWindow       = 14 * 24 * time.Hour
	pulseSitoutWindow        = 48 * time.Hour
)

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
	SealLeadDays         int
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
	CGELogin            string
	SlotStartsAt        time.Time
	Queued              bool
	Modes               []string
	FallbackModes       []string
	PartnerName         *string
	PartnerNames        []string
	PartnerMutual       bool
	ReadyAt             *time.Time
	AutoRequeue         bool
	SitoutPriority      int
	LastSitoutAt        *time.Time
	CGEBlockReason      *string
	OneAccountConfirmed bool
	TimeoutLowPriority  bool
	RecentTimeouts      int
	RecentGames         int
}

// PulseState returns the active season and aggregate queue counts for the next :00/:30 slot.
// The boolean is false when no Pulse season covers the next slot.
func (r *RatingsReader) PulseState(ctx context.Context, at time.Time) (PulsePublicState, bool, error) {
	var st PulsePublicState
	err := r.pool.QueryRow(ctx, `
		SELECT season_slug, season_name, season_starts_at, season_ends_at,
		       speed, card_set, rules, custom_reserve_seconds, seating_2v2,
		       slot_interval_minutes, seal_lead_days,
		       slot_starts_at, ready_check_at, lock_at, phase,
		       queued_total, ready_total,
		       count_1v1, count_3p, count_4p, count_2v2_fixed, count_2v2_random
		FROM pulse_public_state($1)`, at.UTC(),
	).Scan(
		&st.SeasonSlug, &st.SeasonName, &st.SeasonStartsAt, &st.SeasonEndsAt,
		&st.Speed, &st.CardSet, &st.Rules, &st.CustomReserveSeconds, &st.Seating2v2,
		&st.SlotIntervalMinutes, &st.SealLeadDays,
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
		SELECT refusal, cge_login, slot_starts_at, queued, modes, fallback_modes, partner_name, partner_names, partner_mutual, ready_at, auto_requeue, cge_block_reason, one_account_confirmed, timeout_low_priority, recent_timeouts, recent_games
		FROM pulse_my_queue($1, $2)`, sessionHash, at.UTC(),
	).Scan(
		&refusal, &cgeLogin, &out.SlotStartsAt, &out.Queued,
		&out.Modes, &out.FallbackModes, &out.PartnerName, &out.PartnerNames, &out.PartnerMutual, &out.ReadyAt, &out.AutoRequeue, &out.CGEBlockReason, &out.OneAccountConfirmed,
		&out.TimeoutLowPriority, &out.RecentTimeouts, &out.RecentGames,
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
	if out.TimeoutLowPriority {
		out.SitoutPriority = 0
		out.LastSitoutAt = nil
		return out, nil
	}
	err = s.pool.QueryRow(ctx, `
		SELECT missed_count, last_missed_at
		FROM pulse_my_sitout_priority($1, $2)`, sessionHash, at.UTC(),
	).Scan(&out.SitoutPriority, &out.LastSitoutAt)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return PulseMyQueue{}, fmt.Errorf("pulse_my_sitout_priority: %w", err)
	}
	return out, nil
}

// PulseSeat is a match and the seat a member has in it.
type PulseSeat struct {
	MatchID int64
	Seat    int
}

// MyPulseSeats returns the signed-in member's seats in their hundred newest Pulse matches, newest first.
func (s *PlayerStore) MyPulseSeats(ctx context.Context, sessionHash []byte, at time.Time) ([]PulseSeat, error) {
	rows, err := s.pool.Query(ctx, `SELECT match_id, seat FROM pulse_my_seats($1, $2)`, sessionHash, at.UTC())
	if err != nil {
		return nil, fmt.Errorf("pulse_my_seats: %w", err)
	}
	seats, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (PulseSeat, error) {
		var seat PulseSeat
		return seat, r.Scan(&seat.MatchID, &seat.Seat)
	})
	if err != nil {
		return nil, fmt.Errorf("pulse_my_seats: %w", err)
	}
	return seats, nil
}

// JoinPulseQueue adds or updates the signed-in player's Preferred and Fallback mode preferences for the upcoming slot. A member
// with no player (no recorded game and no CGE link) is refused with ErrPulseNoPlayer.
func (s *PlayerStore) JoinPulseQueue(ctx context.Context, sessionHash []byte, modes, fallbackModes, partnerNames []string, autoRequeue, confirmOneAccount, ackTimeoutWarning bool, at time.Time) error {
	cleaned := cleanPartnerNames(partnerNames)
	var res string
	err := s.pool.QueryRow(ctx, `SELECT pulse_join_queue_tiered($1, $2, $3, $4, $5, $6, $7, $8)`,
		sessionHash, at.UTC(), modes, fallbackModes, cleaned, autoRequeue, confirmOneAccount, ackTimeoutWarning,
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
	if err := pulsePartnerRefusal(code); err != nil {
		return err
	}
	if after, ok := strings.CutPrefix(code, "cge-blocked:"); ok {
		return PulseCGEBlockedError{Reason: after}
	}
	switch code {
	case "ok", "":
		return nil
	case "signed-out":
		return ErrNoSession
	case "not-linked":
		return ErrNotLinked
	case "no-player":
		return ErrPulseNoPlayer
	case "banned":
		return ErrMemberBanned
	case "no-season":
		return ErrPulseNoSeason
	case "slot-locked":
		return ErrPulseSlotLocked
	case "one-account-required":
		return ErrPulseOneAccountRequired
	case "timeout-warning-required":
		return ErrPulseTimeoutWarningRequired
	case "bad-modes":
		return ErrPulseBadModes
	case "bad-partner":
		return ErrPulseBadPartner
	case "not-ready-window":
		return ErrPulseNotReadyWindow
	case "not-queued":
		return ErrPulseNotQueued
	case "bad-team-name":
		return ErrPulseBadTeamName
	case "team-not-found":
		return ErrPulseTeamNotFound
	case "team-locked":
		return ErrPulseTeamLocked
	case "team-name-taken":
		return ErrPulseTeamNameTaken
	case "no-proposal":
		return ErrPulseNoProposal
	case "cannot-self-approve":
		return ErrPulseCannotSelfApprove
	default:
		return fmt.Errorf("unexpected pulse refusal %q", code)
	}
}

// How Pulse's games are timed: how late a slot may still launch, how long a match may wait for its game to start
// and a game may run, and how many matches one run starts (a create and a start each, under CGE's 30 a minute).
const (
	pulseLaunchGrace      = 10 * time.Minute
	pulseStartLimit       = 5 * time.Minute
	pulseGameLimit        = 12 * time.Hour
	pulseStartsARun       = 5
	pulseRematchWindow    = 5 * time.Minute
	maxPulseRematchRounds = 3
)

// pulseEmptySlotWindow returns how long consecutive empty-slot priority stays active (2 slots + 15m grace).
func pulseEmptySlotWindow(slotIntervalMinutes int) time.Duration {
	if slotIntervalMinutes <= 0 {
		slotIntervalMinutes = 30
	}
	return time.Duration(slotIntervalMinutes*2+15) * time.Minute
}

type duePulseSlot struct {
	slotID              int64
	seasonID            int64
	seasonName          string
	cardSet             string
	startsAt            time.Time
	seating2v2          string
	slotIntervalMinutes int
}

// LaunchDuePulseSlots pairs the ready members of each slot that is due and records their matches as prepared: a
// slot's matches, seats, teams and carried-over entries are written, its queue emptied and it is marked launched in
// one transaction, under a lock one api takes at a time. A slot over ten minutes late is skipped. It starts no
// game: RunPulseGames does. It returns the number of matches made.
func (a *AdminStore) LaunchDuePulseSlots(ctx context.Context, now time.Time, rng *rand.Rand) (int, error) {
	now = now.UTC()
	made := 0
	err := a.InTx(ctx, func(tx *AdminStore) error {
		made = 0
		var locked bool
		if err := tx.pool.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock($1)`, pulseLaunchLockID).Scan(&locked); err != nil || !locked {
			return err
		}
		if _, err := tx.pool.Exec(ctx, `
			WITH late AS (UPDATE pulse_slots SET state = 'skipped', launched_at = $1
			              WHERE state IN ('open', 'ready_check') AND starts_at <= $2 RETURNING slot_id)
			DELETE FROM pulse_queue_entries q USING late WHERE q.slot_id = late.slot_id`, now, now.Add(-pulseLaunchGrace)); err != nil {
			return fmt.Errorf("skipping late pulse slots: %w", err)
		}
		rows, err := tx.pool.Query(ctx, `
			SELECT sl.slot_id, sl.season_id, se.name, se.card_set, sl.starts_at, se.seating_2v2, se.slot_interval_minutes
			FROM pulse_slots sl JOIN pulse_seasons se USING (season_id)
			WHERE sl.state IN ('open', 'ready_check') AND sl.starts_at - interval '30 seconds' <= $1
			ORDER BY sl.starts_at
			FOR UPDATE OF sl`, now)
		if err != nil {
			return fmt.Errorf("reading due pulse slots: %w", err)
		}
		slots, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (duePulseSlot, error) {
			var s duePulseSlot
			return s, r.Scan(&s.slotID, &s.seasonID, &s.seasonName, &s.cardSet, &s.startsAt, &s.seating2v2, &s.slotIntervalMinutes)
		})
		if err != nil {
			return fmt.Errorf("reading due pulse slots: %w", err)
		}
		for _, sl := range slots {
			n, err := tx.launchSlot(ctx, sl, now, rng)
			if err != nil {
				return fmt.Errorf("launching pulse slot %d: %w", sl.slotID, err)
			}
			made += n
		}
		return nil
	})
	return made, err
}

// launchSlot pairs a slot's ready members and writes what LaunchDuePulseSlots describes; a is in its transaction.
func (a *AdminStore) launchSlot(ctx context.Context, sl duePulseSlot, now time.Time, rng *rand.Rand) (int, error) {
	emptyWindow := pulseEmptySlotWindow(sl.slotIntervalMinutes)
	rows, err := a.pool.Query(ctx, `
		SELECT q.member_id, pulse_player_of(q.member_id), m.tta_name, q.modes, q.fallback_modes,
		       ARRAY(SELECT o.member_id FROM unnest(q.partner_player_ids) WITH ORDINALITY u(player, n)
		             JOIN pulse_queue_entries o ON o.slot_id = q.slot_id AND o.ready_at IS NOT NULL AND pulse_player_of(o.member_id) = u.player
		             JOIN members om ON om.member_id = o.member_id AND NOT om.banned AND pulse_cge_block_for(o.member_id, $3) IS NULL
		             ORDER BY u.n),
		       q.joined_at,
		       CASE WHEN sp.last_missed_at >= $2 THEN coalesce(sp.missed_count, 0) ELSE 0 END,
		       CASE WHEN sp.last_empty_at >= $4 THEN coalesce(sp.empty_count, 0) ELSE 0 END,
		       ts.low_priority
		FROM pulse_queue_entries q
		JOIN members m USING (member_id)
		CROSS JOIN LATERAL pulse_timeout_status(pulse_player_of(q.member_id)) ts
		LEFT JOIN pulse_sitout_priority sp ON sp.member_id = q.member_id
		WHERE q.slot_id = $1 AND q.ready_at IS NOT NULL AND pulse_player_of(q.member_id) IS NOT NULL
		  AND NOT m.banned AND pulse_cge_block_for(q.member_id, $3) IS NULL
		ORDER BY q.joined_at, q.member_id`, sl.slotID, now.Add(-pulseSitoutWindow), sl.cardSet, now.Add(-emptyWindow))
	if err != nil {
		return 0, fmt.Errorf("reading the ready entries: %w", err)
	}
	var playerIDs []int64
	entries, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (pulse.Entry, error) {
		var e pulse.Entry
		var pid int64
		var modes, fallback []string
		e.Rating = 1500.0
		err := r.Scan(&e.MemberID, &pid, &e.Name, &modes, &fallback, &e.PartnerIDs, &e.JoinedAt, &e.Priority, &e.EmptySlots, &e.LowPriority)
		for _, m := range modes {
			e.Modes = append(e.Modes, pulse.PreferenceMode(m))
		}
		for _, m := range fallback {
			e.FallbackModes = append(e.FallbackModes, pulse.PreferenceMode(m))
		}
		playerIDs = append(playerIDs, pid)
		return e, err
	})
	if err != nil {
		return 0, fmt.Errorf("reading the ready entries: %w", err)
	}
	var history map[pulse.PairKey]pulse.LastMeeting
	var sealed bool
	if len(entries) >= 2 {
		sealed, err = a.applyPulsePairingRatings(ctx, sl.seasonID, entries, playerIDs, now)
		if err != nil {
			return 0, fmt.Errorf("loading Pulse pairing ratings: %w", err)
		}
		history, err = a.loadPulseRematchHistory(ctx, entries, playerIDs, now)
		if err != nil {
			return 0, fmt.Errorf("loading Pulse rematch history: %w", err)
		}
	}

	res := pulse.Match(entries, pulse.Config{Seating2v2: pulse.SeatingPolicy(sl.seating2v2), History: history, SeparateCalibrated: sealed}, rng)
	if _, err := a.pool.Exec(ctx, `
		DELETE FROM pulse_slot_ready_pool p
		USING pulse_slots sl
		WHERE p.slot_id = sl.slot_id AND sl.launched_at < $1`, now.Add(-pulseRematchWindow)); err != nil {
		return 0, fmt.Errorf("pruning old ready pools: %w", err)
	}
	if _, err := a.pool.Exec(ctx, `
		INSERT INTO pulse_slot_ready_pool (slot_id, member_id, modes, fallback_modes, partner_player_ids, auto_requeue, joined_at)
		SELECT q.slot_id, q.member_id, q.modes, q.fallback_modes, q.partner_player_ids, q.auto_requeue, q.joined_at
		FROM pulse_queue_entries q
		JOIN members m USING (member_id)
		WHERE q.slot_id = $1 AND q.ready_at IS NOT NULL AND pulse_player_of(q.member_id) IS NOT NULL
		  AND NOT m.banned AND pulse_cge_block_for(q.member_id, $2) IS NULL
		ON CONFLICT (slot_id, member_id) DO NOTHING`, sl.slotID, sl.cardSet); err != nil {
		return 0, fmt.Errorf("saving ready pool: %w", err)
	}
	matched, err := a.writePulseMatches(ctx, sl, res.Matches, 0, now, rng)
	if err != nil {
		return 0, err
	}
	unmatchedIDs := normalMemberIDs(res.Unmatched)
	if len(res.Matches) > 0 {
		if err := a.updatePulseSitoutPriority(ctx, matched, unmatchedIDs, now); err != nil {
			return 0, fmt.Errorf("updating sit-out priority: %w", err)
		}
	} else if len(unmatchedIDs) > 0 {
		if err := a.recordPulseEmptySlot(ctx, unmatchedIDs, now, emptyWindow); err != nil {
			return 0, fmt.Errorf("recording empty-slot priority: %w", err)
		}
	}
	if err := a.carryOverUnmatched(ctx, sl, matched); err != nil {
		return 0, fmt.Errorf("carrying entries over: %w", err)
	}
	state := "launched"
	if len(res.Matches) == 0 {
		state = "skipped"
	}
	if _, err := a.pool.Exec(ctx, `
		WITH gone AS (DELETE FROM pulse_queue_entries WHERE slot_id = $1)
		UPDATE pulse_slots SET state = $2, launched_at = $3 WHERE slot_id = $1`, sl.slotID, state, now); err != nil {
		return 0, fmt.Errorf("closing the slot: %w", err)
	}
	return len(res.Matches), nil
}

// writePulseMatches creates prepared match rows, seats and fixed 2v2 teams for sl, returning matched member IDs.
func (a *AdminStore) writePulseMatches(ctx context.Context, sl duePulseSlot, matches []pulse.MatchProposal, refOffset int, now time.Time, rng *rand.Rand) ([]int64, error) {
	modeCounts := map[pulse.MatchMode]int{}
	if len(matches) > 0 {
		countRows, err := a.pool.Query(ctx, `SELECT mode, count(*) FROM pulse_matches WHERE season_id = $1 GROUP BY mode`, sl.seasonID)
		if err != nil {
			return nil, fmt.Errorf("counting season matches: %w", err)
		}
		for countRows.Next() {
			var mode string
			var n int
			if err := countRows.Scan(&mode, &n); err != nil {
				countRows.Close()
				return nil, fmt.Errorf("counting season matches: %w", err)
			}
			modeCounts[pulse.MatchMode(mode)] = n
		}
		countRows.Close()
		if err := countRows.Err(); err != nil {
			return nil, fmt.Errorf("counting season matches: %w", err)
		}
	}
	matched := []int64{}
	for i, m := range matches {
		modeCounts[m.Mode]++
		name := pulse.FormatGameName(sl.seasonName, m.Mode, modeCounts[m.Mode], m.Players)
		var matchID int64
		if err := a.pool.QueryRow(ctx, `
			INSERT INTO pulse_matches (season_id, slot_id, mode, reference, game_name, state, created_at)
			VALUES ($1, $2, $3, $4, $5, 'prepared', $6) RETURNING match_id`,
			sl.seasonID, sl.slotID, string(m.Mode), fmt.Sprintf("pulse-%d-%d", sl.slotID, refOffset+i+1), name, now).Scan(&matchID); err != nil {
			return nil, fmt.Errorf("adding a match: %w", err)
		}
		players := make([]int64, len(m.Players))
		for j, p := range m.Players {
			var team *int
			if p.Team > 0 {
				team = &p.Team
			}
			if err := a.pool.QueryRow(ctx, `
				INSERT INTO pulse_match_players (match_id, seat, player_id, team, is_fixed_pair)
				VALUES ($1, $2, pulse_player_of($3), $4, $5) RETURNING player_id`,
				matchID, p.Seat, p.MemberID, team, p.IsFixedPair).Scan(&players[j]); err != nil {
				return nil, fmt.Errorf("seating a member: %w", err)
			}
			matched = append(matched, p.MemberID)
		}
		if m.Mode == pulse.Match2v2 {
			if err := a.ensureFixedTeamsForMatch(ctx, m.Players, players, now, rng); err != nil {
				return nil, err
			}
		}
	}
	return matched, nil
}

// normalMemberIDs returns the member IDs of unmatched entries not flagged for frequent timeouts.
func normalMemberIDs(entries []pulse.Entry) []int64 {
	var ids []int64
	for _, u := range entries {
		if !u.LowPriority {
			ids = append(ids, u.MemberID)
		}
	}
	return ids
}

// updatePulseSitoutPriority clears priority for matched members and increments full sit-out priority for those left out.
func (a *AdminStore) updatePulseSitoutPriority(ctx context.Context, matched, unmatched []int64, now time.Time) error {
	if len(matched) > 0 {
		if _, err := a.pool.Exec(ctx, `DELETE FROM pulse_sitout_priority WHERE member_id = ANY($1::bigint[])`, matched); err != nil {
			return err
		}
	}
	if len(unmatched) > 0 {
		if _, err := a.pool.Exec(ctx, `
			INSERT INTO pulse_sitout_priority (member_id, missed_count, last_missed_at, empty_count, last_empty_at)
			SELECT unnest($1::bigint[]), 1, $2, 0, NULL
			ON CONFLICT (member_id) DO UPDATE SET
				missed_count = CASE
					WHEN pulse_sitout_priority.last_missed_at >= $3 THEN LEAST(pulse_sitout_priority.missed_count + 1, 10)
					ELSE 1
				END,
				last_missed_at = EXCLUDED.last_missed_at,
				empty_count = 0,
				last_empty_at = NULL`,
			unmatched, now, now.Add(-pulseSitoutWindow)); err != nil {
			return err
		}
	}
	return nil
}

// recordPulseEmptySlot increments consecutive empty-slot priority (capped at 3) within window,
// preserving any existing full sit-out priority.
func (a *AdminStore) recordPulseEmptySlot(ctx context.Context, unmatched []int64, now time.Time, window time.Duration) error {
	_, err := a.pool.Exec(ctx, `
		INSERT INTO pulse_sitout_priority (member_id, missed_count, last_missed_at, empty_count, last_empty_at)
		SELECT unnest($1::bigint[]), 0, NULL, 1, $2
		ON CONFLICT (member_id) DO UPDATE SET
			empty_count = CASE
				WHEN pulse_sitout_priority.last_empty_at >= $3 THEN LEAST(pulse_sitout_priority.empty_count + 1, 3)
				ELSE 1
			END,
			last_empty_at = EXCLUDED.last_empty_at`,
		unmatched, now, now.Add(-window))
	return err
}

// loadPulseRematchHistory returns the most recent 1v1 or 2v2 opponent meeting for pairs in entries
// within pulseHistoryWindow, along with the minimum games either player played since that meeting.
func (a *AdminStore) loadPulseRematchHistory(ctx context.Context, entries []pulse.Entry, playerIDs []int64, now time.Time) (map[pulse.PairKey]pulse.LastMeeting, error) {
	memberByPlayer := make(map[int64]int64, len(entries))
	for i, pid := range playerIDs {
		memberByPlayer[pid] = entries[i].MemberID
	}
	rows, err := a.pool.Query(ctx, `
		SELECT m.match_id, m.mode, m.created_at, mp.player_id, coalesce(mp.team, 0)
		FROM pulse_matches m
		JOIN pulse_match_players mp USING (match_id)
		WHERE m.mode IN ('1v1', '2v2')
		  AND m.state NOT IN ('cancelled', 'failed')
		  AND m.created_at >= $2
		  AND EXISTS (
		      SELECT 1 FROM pulse_match_players p2
		      WHERE p2.match_id = m.match_id AND p2.player_id = ANY($1::bigint[])
		  )
		ORDER BY m.created_at DESC, m.match_id DESC`,
		playerIDs, now.Add(-pulseHistoryWindow))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type matchSeat struct {
		memberID int64
		team     int
	}
	type recentMatch struct {
		id        int64
		mode      string
		createdAt time.Time
		seats     []matchSeat
	}
	var matches []recentMatch
	for rows.Next() {
		var (
			mid  int64
			mode string
			at   time.Time
			pid  int64
			team int
		)
		if err := rows.Scan(&mid, &mode, &at, &pid, &team); err != nil {
			return nil, err
		}
		memID, ok := memberByPlayer[pid]
		if !ok {
			continue
		}
		if len(matches) == 0 || matches[len(matches)-1].id != mid {
			matches = append(matches, recentMatch{id: mid, mode: mode, createdAt: at})
		}
		matches[len(matches)-1].seats = append(matches[len(matches)-1].seats, matchSeat{memberID: memID, team: team})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(matches) == 0 {
		return nil, nil
	}

	history := make(map[pulse.PairKey]pulse.LastMeeting)
	gamesPlayed := make(map[int64]int, len(entries))
	for _, m := range matches {
		for i := 0; i < len(m.seats); i++ {
			for j := i + 1; j < len(m.seats); j++ {
				if m.mode == "2v2" && m.seats[i].team == m.seats[j].team {
					continue
				}
				pk := pulse.NewPairKey(m.seats[i].memberID, m.seats[j].memberID)
				if _, seen := history[pk]; !seen {
					history[pk] = pulse.LastMeeting{
						GamesAfter: min(gamesPlayed[m.seats[i].memberID], gamesPlayed[m.seats[j].memberID]),
						Age:        max(time.Duration(0), now.Sub(m.createdAt)),
					}
				}
			}
		}
		for _, s := range m.seats {
			gamesPlayed[s.memberID]++
		}
	}
	return history, nil
}

// carryOverUnmatched puts into the next slot the ready members of sl who asked to stay queued and got no match
// (matched), not ready there until they confirm again, preserving their original joined_at wait time.
func (a *AdminStore) carryOverUnmatched(ctx context.Context, sl duePulseSlot, matched []int64) error {
	_, err := a.pool.Exec(ctx, `
		WITH staying AS (
			SELECT q.member_id, q.modes, q.fallback_modes, q.partner_player_ids, q.joined_at, q.auto_requeue
			FROM pulse_queue_entries q
			WHERE q.slot_id = $3 AND q.auto_requeue AND q.ready_at IS NOT NULL AND NOT (q.member_id = ANY($4::bigint[]))
		),
		target AS (
			INSERT INTO pulse_slots (season_id, starts_at, state)
			SELECT se.season_id, ns.starts_at, 'open'
			FROM (SELECT pulse_next_slot_start($1) AS starts_at) ns
			JOIN pulse_seasons se ON se.season_id = $2
			WHERE se.starts_at <= ns.starts_at AND se.ends_at > ns.starts_at AND EXISTS (SELECT 1 FROM staying)
			ON CONFLICT (starts_at) DO UPDATE SET state = pulse_slots.state
			RETURNING slot_id, state
		)
		INSERT INTO pulse_queue_entries (slot_id, member_id, modes, fallback_modes, partner_player_ids, joined_at, auto_requeue)
		SELECT t.slot_id, q.member_id, q.modes, q.fallback_modes, q.partner_player_ids, q.joined_at, q.auto_requeue
		FROM staying q
		CROSS JOIN target t
		WHERE t.state IN ('open', 'ready_check')
		ON CONFLICT (slot_id, member_id) DO NOTHING`,
		sl.startsAt, sl.seasonID, sl.slotID, matched)
	return err
}

// PulseGamesRun is what one run of RunPulseGames did: the matches whose games it started, those it gave up on, the
// matches it updated from CGE, and how long CGE asked us to wait before the next run (0 for no wait).
type PulseGamesRun struct {
	Started, Failed, Updated int
	Wait                     time.Duration
}

// RunPulseGames talks to CGE for Pulse, one api at a time: it creates and starts the games of prepared matches, a
// few a run and oldest first, giving up on a match that has waited five minutes or that CGE refuses for its
// players; then it reads the games changed since the oldest match still open and records their state, age and
// results, cancelling a game that has run twelve hours. With no games client it does nothing.
func (a *AdminStore) RunPulseGames(ctx context.Context, games cge.GamesClient, now time.Time) (PulseGamesRun, error) {
	var run PulseGamesRun
	if games == nil {
		return run, nil
	}
	now = now.UTC()
	err := a.InTx(ctx, func(lock *AdminStore) error {
		var locked bool
		if err := lock.pool.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock($1)`, pulseGamesLockID).Scan(&locked); err != nil || !locked {
			return err
		}
		rng := rand.New(rand.NewPCG(uint64(now.UnixNano()), uint64(now.UnixNano()>>1)))
		for range maxPulseRematchRounds {
			rematchSlots, err := a.startPulseGames(ctx, games, now, &run)
			if err != nil {
				return err
			}
			if run.Wait > 0 || len(rematchSlots) == 0 {
				break
			}
			remade, err := a.rematchRefusedSlots(ctx, rematchSlots, now, rng)
			if err != nil {
				return err
			}
			if remade == 0 {
				break
			}
		}
		if run.Wait > 0 {
			return nil
		}
		return a.syncPulseGames(ctx, games, now, &run)
	})
	return run, err
}

// rematchRefusedSlots re-pairs remaining eligible members of recently launched slots after a CGE refusal.
func (a *AdminStore) rematchRefusedSlots(ctx context.Context, slotIDs []int64, now time.Time, rng *rand.Rand) (int, error) {
	total := 0
	for _, slotID := range slotIDs {
		var sl duePulseSlot
		var launchedAt time.Time
		err := a.pool.QueryRow(ctx, `
			SELECT sl.slot_id, sl.season_id, se.name, se.card_set, sl.starts_at, se.seating_2v2, se.slot_interval_minutes, sl.launched_at
			FROM pulse_slots sl JOIN pulse_seasons se USING (season_id)
			WHERE sl.slot_id = $1 AND sl.launched_at >= $2`,
			slotID, now.Add(-pulseRematchWindow),
		).Scan(&sl.slotID, &sl.seasonID, &sl.seasonName, &sl.cardSet, &sl.startsAt, &sl.seating2v2, &sl.slotIntervalMinutes, &launchedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return total, fmt.Errorf("loading pulse slot %d for rematch: %w", slotID, err)
		}
		emptyWindow := pulseEmptySlotWindow(sl.slotIntervalMinutes)
		rows, err := a.pool.Query(ctx, `
			SELECT p.member_id, pulse_player_of(p.member_id), m.tta_name, p.modes, p.fallback_modes,
			       ARRAY(SELECT o.member_id FROM unnest(p.partner_player_ids) WITH ORDINALITY u(player, n)
			             JOIN pulse_slot_ready_pool o ON o.slot_id = p.slot_id AND pulse_player_of(o.member_id) = u.player
			             JOIN members om ON om.member_id = o.member_id AND NOT om.banned AND pulse_cge_block_for(o.member_id, $3) IS NULL
			             WHERE NOT EXISTS (
			                 SELECT 1 FROM pulse_matches pm
			                 JOIN pulse_match_players pmp USING (match_id)
			                 WHERE pm.slot_id = p.slot_id AND pm.state IN ('prepared', 'running', 'finished')
			                   AND pmp.player_id = pulse_player_of(o.member_id)
			             )
			             ORDER BY u.n),
			       p.joined_at,
			       CASE WHEN sp.last_missed_at >= $2 THEN coalesce(sp.missed_count, 0) ELSE 0 END,
			       CASE WHEN sp.last_empty_at >= $4 THEN coalesce(sp.empty_count, 0) ELSE 0 END,
			       ts.low_priority
			FROM pulse_slot_ready_pool p
			JOIN members m USING (member_id)
			CROSS JOIN LATERAL pulse_timeout_status(pulse_player_of(p.member_id)) ts
			LEFT JOIN pulse_sitout_priority sp ON sp.member_id = p.member_id
			WHERE p.slot_id = $1 AND pulse_player_of(p.member_id) IS NOT NULL
			  AND NOT m.banned AND pulse_cge_block_for(p.member_id, $3) IS NULL
			  AND NOT EXISTS (
			      SELECT 1 FROM pulse_matches pm
			      JOIN pulse_match_players pmp USING (match_id)
			      WHERE pm.slot_id = p.slot_id AND pm.state IN ('prepared', 'running', 'finished')
			        AND pmp.player_id = pulse_player_of(p.member_id)
			  )
			ORDER BY p.joined_at, p.member_id`, sl.slotID, now.Add(-pulseSitoutWindow), sl.cardSet, now.Add(-emptyWindow))
		if err != nil {
			return total, fmt.Errorf("reading rematch pool for slot %d: %w", slotID, err)
		}
		var playerIDs []int64
		entries, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (pulse.Entry, error) {
			var e pulse.Entry
			var pid int64
			var modes, fallback []string
			e.Rating = 1500.0
			err := r.Scan(&e.MemberID, &pid, &e.Name, &modes, &fallback, &e.PartnerIDs, &e.JoinedAt, &e.Priority, &e.EmptySlots, &e.LowPriority)
			for _, m := range modes {
				e.Modes = append(e.Modes, pulse.PreferenceMode(m))
			}
			for _, m := range fallback {
				e.FallbackModes = append(e.FallbackModes, pulse.PreferenceMode(m))
			}
			playerIDs = append(playerIDs, pid)
			return e, err
		})
		if err != nil {
			return total, fmt.Errorf("scanning rematch pool for slot %d: %w", slotID, err)
		}
		var history map[pulse.PairKey]pulse.LastMeeting
		var sealed bool
		if len(entries) >= 2 {
			sealed, err = a.applyPulsePairingRatings(ctx, sl.seasonID, entries, playerIDs, now)
			if err != nil {
				return total, fmt.Errorf("loading Pulse rematch ratings: %w", err)
			}
			history, err = a.loadPulseRematchHistory(ctx, entries, playerIDs, now)
			if err != nil {
				return total, fmt.Errorf("loading Pulse rematch history: %w", err)
			}
		}
		res := pulse.Match(entries, pulse.Config{Seating2v2: pulse.SeatingPolicy(sl.seating2v2), History: history, SeparateCalibrated: sealed}, rng)
		var existing int
		if err := a.pool.QueryRow(ctx, `SELECT count(*) FROM pulse_matches WHERE slot_id = $1`, sl.slotID).Scan(&existing); err != nil {
			return total, fmt.Errorf("counting matches in slot %d: %w", sl.slotID, err)
		}
		matched, err := a.writePulseMatches(ctx, sl, res.Matches, existing, now, rng)
		if err != nil {
			return total, err
		}
		if len(matched) > 0 {
			if _, err := a.pool.Exec(ctx, `DELETE FROM pulse_sitout_priority WHERE member_id = ANY($1::bigint[])`, matched); err != nil {
				return total, fmt.Errorf("clearing sit-out priority after rematch: %w", err)
			}
			if _, err := a.pool.Exec(ctx, `
				DELETE FROM pulse_queue_entries q
				USING pulse_slots ns
				WHERE q.slot_id = ns.slot_id AND ns.starts_at > $1 AND ns.state IN ('open', 'ready_check')
				  AND q.member_id = ANY($2::bigint[])`, sl.startsAt, matched); err != nil {
				return total, fmt.Errorf("clearing carry-over queue entries after rematch: %w", err)
			}
		}
		if len(res.Unmatched) > 0 {
			unmatchedIDs := make([]int64, len(res.Unmatched))
			for i, u := range res.Unmatched {
				unmatchedIDs[i] = u.MemberID
			}
			// Do not double-increment priority for an odd-one-out already marked in this slot,
			// and do not grant priority to players flagged for frequent timeouts.
			prioIDs := normalMemberIDs(res.Unmatched)
			if len(prioIDs) > 0 {
				if _, err := a.pool.Exec(ctx, `
					INSERT INTO pulse_sitout_priority (member_id, missed_count, last_missed_at, empty_count, last_empty_at)
					SELECT unnest($1::bigint[]), 1, $2, 0, NULL
					ON CONFLICT (member_id) DO UPDATE SET
						missed_count = CASE
							WHEN pulse_sitout_priority.last_missed_at >= $4 THEN pulse_sitout_priority.missed_count
							WHEN pulse_sitout_priority.last_missed_at >= $3 THEN LEAST(pulse_sitout_priority.missed_count + 1, 10)
							ELSE 1
						END,
						last_missed_at = EXCLUDED.last_missed_at,
						empty_count = 0,
						last_empty_at = NULL`,
					prioIDs, now, now.Add(-pulseSitoutWindow), launchedAt); err != nil {
					return total, fmt.Errorf("updating sit-out priority after rematch: %w", err)
				}
			}
			if _, err := a.pool.Exec(ctx, `
				WITH staying AS (
					SELECT p.member_id, p.modes, p.fallback_modes, p.partner_player_ids, p.joined_at, p.auto_requeue
					FROM pulse_slot_ready_pool p
					WHERE p.slot_id = $3 AND p.auto_requeue AND p.member_id = ANY($4::bigint[])
				),
				target AS (
					INSERT INTO pulse_slots (season_id, starts_at, state)
					SELECT se.season_id, ns.starts_at, 'open'
					FROM (SELECT pulse_next_slot_start($1) AS starts_at) ns
					JOIN pulse_seasons se ON se.season_id = $2
					WHERE se.starts_at <= ns.starts_at AND se.ends_at > ns.starts_at AND EXISTS (SELECT 1 FROM staying)
					ON CONFLICT (starts_at) DO UPDATE SET state = pulse_slots.state
					RETURNING slot_id, state
				)
				INSERT INTO pulse_queue_entries (slot_id, member_id, modes, fallback_modes, partner_player_ids, joined_at, auto_requeue)
				SELECT t.slot_id, p.member_id, p.modes, p.fallback_modes, p.partner_player_ids, p.joined_at, p.auto_requeue
				FROM staying p
				CROSS JOIN target t
				WHERE t.state IN ('open', 'ready_check')
				ON CONFLICT (slot_id, member_id) DO NOTHING`,
				sl.startsAt, sl.seasonID, sl.slotID, unmatchedIDs); err != nil {
				return total, fmt.Errorf("carrying over displaced entries after rematch: %w", err)
			}
		}
		if len(res.Matches) > 0 {
			if _, err := a.pool.Exec(ctx, `UPDATE pulse_slots SET state = 'launched' WHERE slot_id = $1`, sl.slotID); err != nil {
				return total, fmt.Errorf("marking rematched slot launched: %w", err)
			}
			total += len(res.Matches)
		}
	}
	return total, nil
}

// preparedPulseMatch is a match waiting for its game: its reference, the game's name and settings, the seated
// members' TTA usernames in seat order, and the game's code once it is created.
type preparedPulseMatch struct {
	id        int64
	slotID    int64
	seasonID  int64
	reference string
	name      string
	code      *string
	createdAt time.Time
	speed     string
	cardSet   string
	rules     string
	reserve   *int
	logins    []string
	memberIDs []int64
}

// startPulseGames creates and starts the games of the oldest prepared matches, counting into run,
// and returns slot IDs where at least one member was newly blocked by a CGE refusal.
func (a *AdminStore) startPulseGames(ctx context.Context, games cge.GamesClient, now time.Time, run *PulseGamesRun) ([]int64, error) {
	rows, err := a.pool.Query(ctx, `
		SELECT m.match_id, m.slot_id, m.season_id, m.reference, m.game_name, m.cge_game_code, m.created_at, se.speed, se.card_set, se.rules, se.custom_reserve_seconds,
		       ARRAY(SELECT mem.tta_name FROM pulse_match_players mp JOIN members mem ON mem.player_id = mp.player_id
		             WHERE mp.match_id = m.match_id ORDER BY mp.seat),
		       ARRAY(SELECT mem.member_id FROM pulse_match_players mp JOIN members mem ON mem.player_id = mp.player_id
		             WHERE mp.match_id = m.match_id ORDER BY mp.seat)
		FROM pulse_matches m JOIN pulse_seasons se USING (season_id)
		WHERE m.state = 'prepared'
		ORDER BY m.created_at, m.match_id LIMIT $1`, pulseStartsARun)
	if err != nil {
		return nil, fmt.Errorf("reading prepared pulse matches: %w", err)
	}
	waiting, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (preparedPulseMatch, error) {
		var m preparedPulseMatch
		return m, r.Scan(&m.id, &m.slotID, &m.seasonID, &m.reference, &m.name, &m.code, &m.createdAt, &m.speed, &m.cardSet, &m.rules, &m.reserve, &m.logins, &m.memberIDs)
	})
	if err != nil {
		return nil, fmt.Errorf("reading prepared pulse matches: %w", err)
	}
	var rematchSlots []int64
	seenSlots := make(map[int64]bool)
	for _, m := range waiting {
		if now.Sub(m.createdAt) > pulseStartLimit {
			if m.code != nil {
				if _, err := games.CancelGame(ctx, *m.code); err != nil && !cgeRefused(err, http.StatusConflict, http.StatusNotFound) {
					slog.Warn("pulse: cancelling an unstarted game failed", "reference", m.reference, "err", cgeFault(err))
					continue
				}
			}
			if err := a.failPulseMatch(ctx, m.id, "timeout"); err != nil {
				return rematchSlots, err
			}
			run.Failed++
			continue
		}
		if m.code == nil {
			game, err := games.CreateGame(ctx, cge.CreateGameRequest{Players: m.logins, Speed: m.speed, CardSet: m.cardSet, Rules: m.rules,
				CustomReserveSeconds: m.reserve, Name: m.name, Reference: m.reference})
			switch {
			case cgeRefused(err, http.StatusTooManyRequests):
				run.Wait = cgeWait(err)
				return rematchSlots, nil
			case cgeRefused(err, http.StatusUnprocessableEntity, http.StatusBadRequest):
				slog.Warn("pulse: CGE refused a game", "reference", m.reference, "err", cgeFault(err))
				code := cgeErrorCode(err)
				if err := a.failPulseMatch(ctx, m.id, code); err != nil {
					return rematchSlots, err
				}
				if cgeRefused(err, http.StatusUnprocessableEntity) {
					blocked, err := a.blockRefusedPulseMembers(ctx, m, err, code, now)
					if err != nil {
						return rematchSlots, err
					}
					if blocked > 0 && !seenSlots[m.slotID] {
						seenSlots[m.slotID] = true
						rematchSlots = append(rematchSlots, m.slotID)
					}
				}
				run.Failed++
				continue
			case err != nil:
				slog.Warn("pulse: creating a game failed, to try again", "reference", m.reference, "err", cgeFault(err))
				continue
			}
			if _, err := a.pool.Exec(ctx, `UPDATE pulse_matches SET cge_game_code = $2 WHERE match_id = $1`, m.id, game.Code); err != nil {
				return rematchSlots, fmt.Errorf("recording a game's code: %w", err)
			}
			m.code = &game.Code
		}
		started, err := games.StartGame(ctx, *m.code)
		switch {
		case cgeRefused(err, http.StatusTooManyRequests):
			run.Wait = cgeWait(err)
			return rematchSlots, nil
		case err != nil && !cgeRefused(err, http.StatusConflict):
			slog.Warn("pulse: starting a game failed, to try again", "reference", m.reference, "err", cgeFault(err))
			continue
		}
		at := now
		if started.StartedAt != nil {
			at = *started.StartedAt
		}
		if _, err := a.pool.Exec(ctx, `UPDATE pulse_matches SET state = 'running', started_at = $2 WHERE match_id = $1 AND state = 'prepared'`, m.id, at); err != nil {
			return rematchSlots, fmt.Errorf("recording a started game: %w", err)
		}
		run.Started++
	}
	return rematchSlots, nil
}

// syncPulseGames records what CGE says of the games of matches still open, counting into run.
func (a *AdminStore) syncPulseGames(ctx context.Context, games cge.GamesClient, now time.Time, run *PulseGamesRun) error {
	rows, err := a.pool.Query(ctx, `
		SELECT match_id, cge_game_code, state, coalesce(age, ''), created_at, started_at
		FROM pulse_matches WHERE state IN ('prepared', 'running') AND cge_game_code IS NOT NULL ORDER BY created_at`)
	if err != nil {
		return fmt.Errorf("reading open pulse matches: %w", err)
	}
	type open struct {
		id         int64
		code       string
		state, age string
		createdAt  time.Time
		startedAt  *time.Time
	}
	matches, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (open, error) {
		var m open
		return m, r.Scan(&m.id, &m.code, &m.state, &m.age, &m.createdAt, &m.startedAt)
	})
	if err != nil || len(matches) == 0 {
		return err
	}
	changed, err := games.ListGames(ctx, matches[0].createdAt.Add(-time.Minute))
	if cgeRefused(err, http.StatusTooManyRequests) {
		run.Wait = cgeWait(err)
		return nil
	}
	if err != nil {
		return fmt.Errorf("listing CGE's games: %s", cgeFault(err))
	}
	byCode := make(map[string]cge.ManagedGame, len(changed))
	for _, g := range changed {
		byCode[strings.ToUpper(g.Code)] = g
	}
	for _, m := range matches {
		g, ok := byCode[strings.ToUpper(m.code)]
		if ok && g.State == "running" && m.startedAt != nil && now.Sub(*m.startedAt) > pulseGameLimit {
			cancelled, err := games.CancelGame(ctx, m.code)
			if err != nil && !cgeRefused(err, http.StatusConflict) {
				slog.Warn("pulse: cancelling an overlong game failed", "game_code", m.code, "err", cgeFault(err))
				continue
			}
			if err == nil {
				g = cancelled
			}
		}
		age := ""
		if g.Age != nil {
			age = *g.Age
		}
		if !ok || g.State == "prepared" || (g.State == m.state && age == m.age) {
			continue
		}
		if err := a.recordPulseGame(ctx, m.id, g, age); err != nil {
			return err
		}
		run.Updated++
	}
	return nil
}

// recordPulseGame writes a game's state, times and age on its match, and each seat's result once it is finished.
func (a *AdminStore) recordPulseGame(ctx context.Context, match int64, g cge.ManagedGame, age string) error {
	return a.InTx(ctx, func(tx *AdminStore) error {
		if _, err := tx.pool.Exec(ctx, `
			UPDATE pulse_matches
			SET state = $2, started_at = coalesce($3, started_at), finished_at = coalesce($4, finished_at), age = nullif($5, '')
			WHERE match_id = $1`, match, g.State, g.StartedAt, g.FinishedAt, age); err != nil {
			return fmt.Errorf("recording pulse match %d: %w", match, err)
		}
		if g.State != "finished" {
			return nil
		}
		for _, p := range g.Players {
			if _, err := tx.pool.Exec(ctx, `UPDATE pulse_match_players SET result = $3, standing = $4, score = $5 WHERE match_id = $1 AND seat = $2`,
				match, p.Seat, p.Result, p.Standing, p.Score); err != nil {
				return fmt.Errorf("recording a seat of pulse match %d: %w", match, err)
			}
		}
		return nil
	})
}

// failPulseMatch marks a match as failed and stores its CGE or timeout failure code.
func (a *AdminStore) failPulseMatch(ctx context.Context, match int64, code string) error {
	if _, err := a.pool.Exec(ctx, `UPDATE pulse_matches SET state = 'failed', failure_code = $2 WHERE match_id = $1`, match, code); err != nil {
		return fmt.Errorf("marking pulse match %d failed: %w", match, err)
	}
	return nil
}

// blockRefusedPulseMembers records blocks for the seated members CGE rejected, drops their upcoming queue entries,
// and returns how many members were blocked.
func (a *AdminStore) blockRefusedPulseMembers(ctx context.Context, m preparedPulseMatch, err error, code string, now time.Time) (int, error) {
	var api *cge.APIError
	if !errors.As(err, &api) {
		return 0, nil
	}
	idxs := refusedPulseLogins(api.Message, m.logins)
	if len(idxs) == 0 && code == "expansion_missing" && len(m.memberIDs) == len(m.logins) {
		rows, qerr := a.pool.Query(ctx, `
			SELECT DISTINCT mem.member_id
			FROM pulse_matches pm
			JOIN pulse_seasons ps USING (season_id)
			JOIN pulse_match_players pmp USING (match_id)
			JOIN members mem ON mem.player_id = pmp.player_id
			WHERE pm.cge_game_code IS NOT NULL
			  AND ps.card_set IN ('expansion', 'mix')
			  AND mem.member_id = ANY($1::bigint[])`, m.memberIDs)
		if qerr != nil {
			return 0, fmt.Errorf("checking expansion history for pulse match %d: %w", m.id, qerr)
		}
		hasExp := make(map[int64]bool, len(m.memberIDs))
		for rows.Next() {
			var mid int64
			if serr := rows.Scan(&mid); serr != nil {
				rows.Close()
				return 0, fmt.Errorf("scanning expansion history for pulse match %d: %w", m.id, serr)
			}
			hasExp[mid] = true
		}
		rows.Close()
		if rerr := rows.Err(); rerr != nil {
			return 0, fmt.Errorf("reading expansion history for pulse match %d: %w", m.id, rerr)
		}
		var lacking []int
		for i, mid := range m.memberIDs {
			if !hasExp[mid] {
				lacking = append(lacking, i)
			}
		}
		if len(lacking) == 1 {
			idxs = lacking
		}
	}
	blockCardSet := ""
	if code == "expansion_missing" {
		blockCardSet = m.cardSet
	}
	blocked := 0
	for _, i := range idxs {
		if i < 0 || i >= len(m.memberIDs) {
			continue
		}
		mid := m.memberIDs[i]
		if _, uerr := a.pool.Exec(ctx, `
			INSERT INTO pulse_cge_blocks (member_id, reason, card_set, match_id, blocked_at)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (member_id) DO UPDATE SET
				reason = EXCLUDED.reason,
				card_set = EXCLUDED.card_set,
				match_id = EXCLUDED.match_id,
				blocked_at = EXCLUDED.blocked_at`,
			mid, code, blockCardSet, m.id, now); uerr != nil {
			return blocked, fmt.Errorf("recording pulse CGE block for match %d: %w", m.id, uerr)
		}
		if _, derr := a.pool.Exec(ctx, `
			DELETE FROM pulse_queue_entries q
			USING pulse_slots sl
			WHERE q.slot_id = sl.slot_id AND q.member_id = $1 AND sl.state IN ('open', 'ready_check')`, mid); derr != nil {
			return blocked, fmt.Errorf("removing blocked member from pulse queue: %w", derr)
		}
		blocked++
	}
	return blocked, nil
}

// refusedPulseLogins returns the seat indices of logins named as whole tokens in msg, case-insensitively.
func refusedPulseLogins(msg string, logins []string) []int {
	lowerMsg := strings.ToLower(msg)
	var out []int
	for i, login := range logins {
		needle := strings.ToLower(strings.TrimSpace(login))
		if needle == "" {
			continue
		}
		offset := 0
		for {
			pos := strings.Index(lowerMsg[offset:], needle)
			if pos < 0 {
				break
			}
			start := offset + pos
			end := start + len(needle)
			prevOK := true
			if start > 0 {
				r, _ := utf8.DecodeLastRuneInString(lowerMsg[:start])
				prevOK = !isLoginWordChar(r)
			}
			nextOK := true
			if end < len(lowerMsg) {
				r, _ := utf8.DecodeRuneInString(lowerMsg[end:])
				nextOK = !isLoginWordChar(r)
			}
			if prevOK && nextOK {
				out = append(out, i)
				break
			}
			offset = start + 1
		}
	}
	return out
}

func isLoginWordChar(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-'
}

// cgeErrorCode returns a trimmed CGE API error code capped at 64 runes, or "refused" when absent.
func cgeErrorCode(err error) string {
	var api *cge.APIError
	if errors.As(err, &api) {
		code := strings.TrimSpace(api.Code)
		if code != "" {
			runes := []rune(code)
			if len(runes) > 64 {
				return string(runes[:64])
			}
			return code
		}
	}
	return "refused"
}

// cgeRefused reports whether err is CGE's answer with one of statuses.
func cgeRefused(err error, statuses ...int) bool {
	var api *cge.APIError
	return errors.As(err, &api) && slices.Contains(statuses, api.Status)
}

// cgeWait is how long CGE's "too many requests" asks us to wait, a minute when it does not say.
func cgeWait(err error) time.Duration {
	var api *cge.APIError
	if errors.As(err, &api) && api.RetryAfter > 0 {
		return api.RetryAfter
	}
	return time.Minute
}

// cgeFault is err as a log may hold it: CGE's status and code for its answers, never its message, which names players.
func cgeFault(err error) string {
	var api *cge.APIError
	if errors.As(err, &api) {
		return fmt.Sprintf("cge %d %s", api.Status, api.Code)
	}
	return err.Error()
}

// ensureFixedTeamsForMatch auto-assigns a persistent unique TTA-themed name to any fixed 2v2 pair
// that does not yet have a pulse_teams record.
func (a *AdminStore) ensureFixedTeamsForMatch(ctx context.Context, seated []pulse.SeatedPlayer, players []int64, now time.Time, rng *rand.Rand) error {
	byTeam := make(map[int][]int64, 2)
	for i, p := range seated {
		if p.Team > 0 && p.IsFixedPair {
			byTeam[p.Team] = append(byTeam[p.Team], players[i])
		}
	}
	if len(byTeam) == 0 {
		return nil
	}
	taken := a.loadTakenTeamNames(ctx)
	for _, pair := range byTeam {
		if len(pair) != 2 {
			continue
		}
		lo, hi := pair[0], pair[1]
		if lo > hi {
			lo, hi = hi, lo
		}
		var exists bool
		if err := a.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pulse_teams WHERE player_a_id = $1 AND player_b_id = $2)`, lo, hi).Scan(&exists); err != nil {
			return fmt.Errorf("looking for a team: %w", err)
		}
		if exists {
			continue
		}
		name := pulse.GenerateUniqueTeamName(taken, rng)
		taken[strings.ToLower(name)] = true
		if _, err := a.pool.Exec(ctx, `
			INSERT INTO pulse_teams (player_a_id, player_b_id, name, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $4)
			ON CONFLICT (player_a_id, player_b_id) DO NOTHING`,
			lo, hi, name, now.UTC(),
		); err != nil {
			return fmt.Errorf("naming a team: %w", err)
		}
	}
	return nil
}

func (a *AdminStore) loadTakenTeamNames(ctx context.Context) map[string]bool {
	taken := make(map[string]bool)
	rows, err := a.pool.Query(ctx, `SELECT lower(name) FROM pulse_teams`)
	if err != nil {
		return taken
	}
	defer rows.Close()
	for rows.Next() {
		var s string
		if rows.Scan(&s) == nil {
			taken[s] = true
		}
	}
	return taken
}

// AdminPulseTeam is one persistent 2v2 team row shown in the admin moderation panel.
type AdminPulseTeam struct {
	PlayerA      string
	PlayerB      string
	TeamName     string
	ProposedName *string
	RenameLocked bool
	UpdatedAt    time.Time
}

// AdminPulseBlock describes a member barred from TTA Pulse after a CGE launch refusal.
type AdminPulseBlock struct {
	MemberID  int64
	Player    string
	Reason    string
	CardSet   string
	MatchID   *int64
	BlockedAt time.Time
}

// ListAdminPulseBlocks returns the members CGE's refusals still bar from TTA Pulse, newest first.
func (a *AdminStore) ListAdminPulseBlocks(ctx context.Context) ([]AdminPulseBlock, error) {
	rows, err := a.pool.Query(ctx, `
		SELECT b.member_id, m.tta_name, b.reason, b.card_set, b.match_id, b.blocked_at
		FROM pulse_cge_blocks b
		JOIN members m USING (member_id)
		WHERE pulse_cge_block_for(b.member_id, b.card_set) IS NOT NULL
		ORDER BY b.blocked_at DESC, b.member_id DESC`)
	if err != nil {
		return nil, fmt.Errorf("list admin pulse blocks: %w", err)
	}
	defer rows.Close()
	out := []AdminPulseBlock{}
	for rows.Next() {
		var b AdminPulseBlock
		if err := rows.Scan(&b.MemberID, &b.Player, &b.Reason, &b.CardSet, &b.MatchID, &b.BlockedAt); err != nil {
			return nil, fmt.Errorf("scan admin pulse block: %w", err)
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// DeleteAdminPulseBlock clears memberID's Pulse CGE block and returns their TTA username.
func (a *AdminStore) DeleteAdminPulseBlock(ctx context.Context, memberID int64) (string, error) {
	var player string
	err := a.pool.QueryRow(ctx, `
		DELETE FROM pulse_cge_blocks b
		USING members m
		WHERE b.member_id = $1 AND m.member_id = b.member_id
		RETURNING m.tta_name`, memberID).Scan(&player)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrPulseBlockNotFound
	}
	if err != nil {
		return "", fmt.Errorf("delete admin pulse block: %w", err)
	}
	return player, nil
}

// ListAdminPulseTeams lists all persistent 2v2 Pulse teams ordered by most recently updated.
func (a *AdminStore) ListAdminPulseTeams(ctx context.Context) ([]AdminPulseTeam, error) {
	rows, err := a.pool.Query(ctx, `
		SELECT pa.name, pb.name, t.name, t.proposed_name, t.rename_locked, t.updated_at
		FROM pulse_teams t
		JOIN players pa ON pa.player_id = t.player_a_id
		JOIN players pb ON pb.player_id = t.player_b_id
		ORDER BY t.updated_at DESC, t.name ASC`)
	if err != nil {
		return nil, fmt.Errorf("list admin pulse teams: %w", err)
	}
	defer rows.Close()
	out := []AdminPulseTeam{}
	for rows.Next() {
		var t AdminPulseTeam
		if err := rows.Scan(&t.PlayerA, &t.PlayerB, &t.TeamName, &t.ProposedName, &t.RenameLocked, &t.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan admin pulse team: %w", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ResetAdminPulseTeamName resets a 2v2 team's name to a freshly generated TTA-themed name
// and clears any pending proposal; lockRenames optionally locks custom renaming for that pair.
func (a *AdminStore) ResetAdminPulseTeamName(ctx context.Context, playerA, playerB string, lockRenames bool, now time.Time, rng *rand.Rand) (AdminPulseTeam, error) {
	var idA, idB int64
	if err := a.pool.QueryRow(ctx, `SELECT player_id FROM players WHERE lower(name) = lower(trim($1)) ORDER BY player_id LIMIT 1`, playerA).Scan(&idA); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AdminPulseTeam{}, ErrPulseTeamNotFound
		}
		return AdminPulseTeam{}, fmt.Errorf("lookup player A: %w", err)
	}
	if err := a.pool.QueryRow(ctx, `SELECT player_id FROM players WHERE lower(name) = lower(trim($1)) ORDER BY player_id LIMIT 1`, playerB).Scan(&idB); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AdminPulseTeam{}, ErrPulseTeamNotFound
		}
		return AdminPulseTeam{}, fmt.Errorf("lookup player B: %w", err)
	}
	lo, hi := idA, idB
	if lo > hi {
		lo, hi = hi, lo
	}
	taken := a.loadTakenTeamNames(ctx)
	fresh := pulse.GenerateUniqueTeamName(taken, rng)

	var out AdminPulseTeam
	err := a.pool.QueryRow(ctx, `
		UPDATE pulse_teams t
		SET name = $3,
		    proposed_name = NULL,
		    proposed_by = NULL,
		    proposed_at = NULL,
		    rename_locked = $4,
		    updated_at = $5
		FROM players pa, players pb
		WHERE t.player_a_id = $1 AND t.player_b_id = $2
		  AND pa.player_id = t.player_a_id AND pb.player_id = t.player_b_id
		RETURNING pa.name, pb.name, t.name, t.proposed_name, t.rename_locked, t.updated_at`,
		lo, hi, fresh, lockRenames, now.UTC(),
	).Scan(&out.PlayerA, &out.PlayerB, &out.TeamName, &out.ProposedName, &out.RenameLocked, &out.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return AdminPulseTeam{}, ErrPulseTeamNotFound
	}
	if err != nil {
		return AdminPulseTeam{}, fmt.Errorf("reset pulse team name: %w", err)
	}
	return out, nil
}

// applyPulsePairingRatings replaces each ready entry's default 1500 rating with their
// calibrated Pulse season rating (Overall for FFA modes; 2v2 Individual -> Overall for 2v2-only entries),
// marks entries[i].Calibrated accordingly, and reports whether the season is currently sealed.
func (a *AdminStore) applyPulsePairingRatings(ctx context.Context, seasonID int64, entries []pulse.Entry, playerIDs []int64, now time.Time) (bool, error) {
	var startsAt, endsAt time.Time
	var sealLeadDays int
	if err := a.pool.QueryRow(ctx, `SELECT starts_at, ends_at, seal_lead_days FROM pulse_seasons WHERE season_id = $1`, seasonID).Scan(&startsAt, &endsAt, &sealLeadDays); err != nil {
		return false, fmt.Errorf("load the pulse season to pair in: %w", err)
	}
	asOf, sealAt := pulseSealTimes(now, startsAt, endsAt, sealLeadDays)
	sealed := !sealAt.IsZero() && !asOf.IsZero() && !asOf.Before(sealAt)
	calOverall, err := a.calibratedSeasonRatings(ctx, seasonID, pulse.MatchOverall, asOf, sealAt)
	if err != nil {
		return false, err
	}
	need2v2 := false
	for _, e := range entries {
		if is2v2OnlyEntry(e) {
			need2v2 = true
			break
		}
	}
	var cal2v2 map[int64]float64
	if need2v2 {
		cal2v2, err = a.calibratedSeasonRatings(ctx, seasonID, pulse.Match2v2, asOf, sealAt)
		if err != nil {
			return false, err
		}
	}
	for i := range entries {
		pid := playerIDs[i]
		if is2v2OnlyEntry(entries[i]) {
			if r, ok := cal2v2[pid]; ok {
				entries[i].Rating = r
				entries[i].Calibrated = true
				continue
			}
		}
		if r, ok := calOverall[pid]; ok {
			entries[i].Rating = r
			if !is2v2OnlyEntry(entries[i]) {
				entries[i].Calibrated = true
			}
		}
	}
	return sealed, nil
}

func is2v2OnlyEntry(e pulse.Entry) bool {
	if len(e.Modes)+len(e.FallbackModes) == 0 {
		return false
	}
	for _, list := range [][]pulse.PreferenceMode{e.Modes, e.FallbackModes} {
		for _, m := range list {
			if m != pulse.Mode2v2Fixed && m != pulse.Mode2v2Random {
				return false
			}
		}
	}
	return true
}

// calibratedSeasonRatings returns the season rating in mode, as of asOf, of each player of season seasonID whose
// rating is no longer provisional, by player id.
func (a *AdminStore) calibratedSeasonRatings(ctx context.Context, seasonID int64, mode pulse.MatchMode, asOf, sealAt time.Time) (map[int64]float64, error) {
	matches, err := pulseSeasonMatches(ctx, a.pool, seasonID, mode)
	if err != nil || len(matches) == 0 {
		return nil, err
	}
	standings := pulse.NewRatingEngine().RateModeAtSeal(mode, matches, asOf, sealAt)
	out := make(map[int64]float64, len(standings.Individual))
	for _, row := range standings.Individual {
		if !row.Provisional {
			out[row.PlayerID] = row.Rating
		}
	}
	return out, nil
}
