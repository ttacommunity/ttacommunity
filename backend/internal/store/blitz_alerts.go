// Claiming the alerts of blitz games made on CGE (an opponent ready, a game starting), for the players who chose
// Pulse's alerts.
package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// BlitzAlert is one player to tell of their blitz game: the edition (its series' slug and name, and its label), the
// round and game, the opponent, the edition's ready window in minutes, and where to reach them (a Discord id, ""
// for none, and devices).
type BlitzAlert struct {
	MemberID            int64
	Slug, Name, Edition string
	Round, Game         int
	Opponent            string
	Minutes             int
	DiscordUserID       string
	PushTargets         []PulsePushTarget
}

// ClaimBlitzStartingAlerts marks at now each game both players are ready for as told, once, and returns an alert
// for each of its players who chose Discord or push alerts for Pulse.
func (a *AdminStore) ClaimBlitzStartingAlerts(ctx context.Context, now time.Time) ([]BlitzAlert, error) {
	return a.claimBlitzAlerts(ctx, now, `
		marked AS (UPDATE blitz_cge_games g SET told_at = $1 WHERE g.state = 'counting' AND g.told_at IS NULL RETURNING g.match_id, g.number),
		claimed AS (
			SELECT k.match_id, k.number, e.entry_id, e.other FROM marked k JOIN blitz_matches bm USING (match_id)
			CROSS JOIN LATERAL (VALUES (bm.entry_a, bm.entry_b), (bm.entry_b, bm.entry_a)) e(entry_id, other))`)
}

// ClaimBlitzReadyAlerts marks at now each game one player is ready for, inside the edition's window, as nudged,
// once a ready, and returns an alert for the other player if they chose Discord or push alerts for Pulse.
func (a *AdminStore) ClaimBlitzReadyAlerts(ctx context.Context, now time.Time) ([]BlitzAlert, error) {
	return a.claimBlitzAlerts(ctx, now, `
		marked AS (
			UPDATE blitz_cge_games g SET nudged_at = $1
			FROM blitz_matches m JOIN blitz_rounds r USING (round_id) JOIN blitz_editions ed ON ed.tournament_id = r.tournament_id
			WHERE m.match_id = g.match_id AND g.state = 'ready' AND g.nudged_at IS NULL AND (g.ready_a IS NULL) <> (g.ready_b IS NULL)
			  AND coalesce(g.ready_a, g.ready_b) + make_interval(mins => ed.ready_minutes) > $1
			RETURNING g.match_id, g.number, g.ready_a IS NULL AS a_waits),
		claimed AS (
			SELECT k.match_id, k.number, CASE WHEN k.a_waits THEN bm.entry_a ELSE bm.entry_b END AS entry_id,
			       CASE WHEN k.a_waits THEN bm.entry_b ELSE bm.entry_a END AS other
			FROM marked k JOIN blitz_matches bm USING (match_id))`)
}

// claimBlitzAlerts runs claims, query steps ending in claimed (match, game number, entry to tell, their opponent's
// entry) that mark what they return, and returns an alert for each entry to tell whose player chose Discord or push
// alerts for Pulse.
func (a *AdminStore) claimBlitzAlerts(ctx context.Context, now time.Time, claims string) ([]BlitzAlert, error) {
	var alerts []BlitzAlert
	err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `WITH `+claims+`
			SELECT x.member_id, s.slug, s.name, t.label, r.number, c.number, mo.tta_name, ed.ready_minutes,
			       CASE WHEN pref.notify_discord THEN coalesce((
			           SELECT l.subject FROM accounts ac JOIN logins l ON l.account_id = ac.account_id
			           WHERE ac.member_id = x.member_id AND l.provider = 'discord'
			           ORDER BY l.signed_in_at DESC NULLS LAST, l.login_id DESC LIMIT 1), '') ELSE '' END,
			       pref.notify_push
			FROM claimed c JOIN blitz_matches bm USING (match_id) JOIN blitz_rounds r USING (round_id)
			JOIN blitz_editions ed ON ed.tournament_id = r.tournament_id
			JOIN tournaments t ON t.tournament_id = r.tournament_id JOIN series s ON s.series_id = t.series_id
			JOIN blitz_entries x ON x.entry_id = c.entry_id
			JOIN blitz_entries xo ON xo.entry_id = c.other JOIN members mo ON mo.member_id = xo.member_id
			JOIN pulse_preferences pref ON pref.member_id = x.member_id AND (pref.notify_discord OR pref.notify_push)
			ORDER BY c.match_id, x.member_id`, now)
		if err != nil {
			return fmt.Errorf("claiming blitz alerts: %w", err)
		}
		var push []int64
		byMember := map[int64][]int{}
		for rows.Next() {
			var al BlitzAlert
			var wantsPush bool
			if err := rows.Scan(&al.MemberID, &al.Slug, &al.Name, &al.Edition, &al.Round, &al.Game, &al.Opponent, &al.Minutes, &al.DiscordUserID, &wantsPush); err != nil {
				rows.Close()
				return fmt.Errorf("reading a blitz alert: %w", err)
			}
			if wantsPush {
				push = append(push, al.MemberID)
				byMember[al.MemberID] = append(byMember[al.MemberID], len(alerts))
			}
			alerts = append(alerts, al)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("claiming blitz alerts: %w", err)
		}
		if len(push) == 0 {
			return nil
		}
		rows, err = tx.Query(ctx, "SELECT member_id, endpoint, p256dh, auth FROM push_subscriptions WHERE member_id = ANY($1::bigint[])", push)
		if err != nil {
			return fmt.Errorf("reading blitz alerts' devices: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var member int64
			var tgt PulsePushTarget
			if err := rows.Scan(&member, &tgt.Endpoint, &tgt.P256DH, &tgt.Auth); err != nil {
				return fmt.Errorf("reading a blitz alert's device: %w", err)
			}
			for _, i := range byMember[member] {
				alerts[i].PushTargets = append(alerts[i].PushTargets, tgt)
			}
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return alerts, nil
}
