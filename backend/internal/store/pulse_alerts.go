// Ready-check alert claiming and push subscription pruning for TTA Pulse.
package store

import (
	"context"
	"fmt"
	"time"
)

// PulsePushTarget is one stored browser/mobile Web Push subscription to deliver a ready-check alert to.
type PulsePushTarget struct {
	Endpoint string
	P256DH   string
	Auth     string
}

// PulseReadyAlert is one player's ready-check notification payload for a slot entering ready_check with >= 2 queued players.
type PulseReadyAlert struct {
	PlayerID      int64
	SlotStartsAt  time.Time
	DiscordUserID string
	PushTargets   []PulsePushTarget
}

// ClaimPulseReadyAlerts atomically marks queued, un-readied players in slots currently inside the
// ready-check window (with at least 2 queued players) as notified and returns their Discord DM and Web Push targets.
func (a *AdminStore) ClaimPulseReadyAlerts(ctx context.Context, now time.Time) ([]PulseReadyAlert, error) {
	tx, err := a.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin pulse ready alerts tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `
		WITH due_slots AS (
			SELECT sl.slot_id, sl.starts_at
			FROM pulse_slots sl
			WHERE sl.state IN ('open', 'ready_check')
			  AND sl.starts_at - interval '2 minutes 30 seconds' <= $1
			  AND sl.starts_at - interval '30 seconds' > $1
			  AND (SELECT count(*) FROM pulse_queue_entries q WHERE q.slot_id = sl.slot_id) >= 2
		),
		claimed AS (
			UPDATE pulse_queue_entries q
			SET notified_at = $1
			FROM due_slots ds
			WHERE q.slot_id = ds.slot_id
			  AND q.ready_at IS NULL
			  AND q.notified_at IS NULL
			RETURNING q.player_id, ds.starts_at
		)
		SELECT c.player_id, c.starts_at,
		       CASE WHEN coalesce(pref.notify_discord, false) THEN coalesce((
		           SELECT l.subject
		           FROM members m
		           JOIN accounts a ON a.member_id = m.member_id
		           JOIN logins l ON l.account_id = a.account_id
		           WHERE m.player_id = c.player_id AND l.provider = 'discord'
		           ORDER BY l.signed_in_at DESC NULLS LAST, l.login_id DESC
		           LIMIT 1
		       ), '') ELSE '' END AS discord_id
		FROM claimed c
		LEFT JOIN pulse_player_preferences pref ON pref.player_id = c.player_id`, now.UTC())
	if err != nil {
		return nil, fmt.Errorf("claim pulse ready alerts: %w", err)
	}

	var alerts []PulseReadyAlert
	byPlayer := make(map[int64]int)
	var playerIDs []int64
	for rows.Next() {
		var al PulseReadyAlert
		if err := rows.Scan(&al.PlayerID, &al.SlotStartsAt, &al.DiscordUserID); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan pulse ready alert: %w", err)
		}
		byPlayer[al.PlayerID] = len(alerts)
		playerIDs = append(playerIDs, al.PlayerID)
		alerts = append(alerts, al)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(playerIDs) > 0 {
		pRows, err := tx.Query(ctx, `
			SELECT player_id, endpoint, p256dh, auth
			FROM pulse_push_subscriptions
			WHERE player_id = ANY($1::bigint[])`, playerIDs)
		if err != nil {
			return nil, fmt.Errorf("load pulse push targets: %w", err)
		}
		for pRows.Next() {
			var pid int64
			var tgt PulsePushTarget
			if err := pRows.Scan(&pid, &tgt.Endpoint, &tgt.P256DH, &tgt.Auth); err != nil {
				pRows.Close()
				return nil, fmt.Errorf("scan pulse push target: %w", err)
			}
			if idx, ok := byPlayer[pid]; ok {
				alerts[idx].PushTargets = append(alerts[idx].PushTargets, tgt)
			}
		}
		pRows.Close()
		if err := pRows.Err(); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit pulse ready alerts: %w", err)
	}
	return alerts, nil
}

// DeletePulsePushEndpoint removes a stale Web Push subscription endpoint (e.g. after 404/410 Gone).
func (a *AdminStore) DeletePulsePushEndpoint(ctx context.Context, endpoint string) error {
	_, err := a.pool.Exec(ctx, `DELETE FROM pulse_push_subscriptions WHERE endpoint = $1`, endpoint)
	return err
}
