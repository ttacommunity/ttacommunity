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
	MemberID      int64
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
			RETURNING q.member_id, ds.starts_at
		)
		SELECT c.member_id, c.starts_at,
		       CASE WHEN coalesce(pref.notify_discord, false) THEN coalesce((
		           SELECT l.subject
		           FROM accounts a
		           JOIN logins l ON l.account_id = a.account_id
		           WHERE a.member_id = c.member_id AND l.provider = 'discord'
		           ORDER BY l.signed_in_at DESC NULLS LAST, l.login_id DESC
		           LIMIT 1
		       ), '') ELSE '' END AS discord_id,
		       coalesce(pref.notify_push, false)
		FROM claimed c
		LEFT JOIN pulse_preferences pref ON pref.member_id = c.member_id`, now.UTC())
	if err != nil {
		return nil, fmt.Errorf("claim pulse ready alerts: %w", err)
	}

	var alerts []PulseReadyAlert
	byMember := make(map[int64]int)
	var memberIDs []int64
	for rows.Next() {
		var al PulseReadyAlert
		var push bool
		if err := rows.Scan(&al.MemberID, &al.SlotStartsAt, &al.DiscordUserID, &push); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan pulse ready alert: %w", err)
		}
		byMember[al.MemberID] = len(alerts)
		if push {
			memberIDs = append(memberIDs, al.MemberID)
		}
		alerts = append(alerts, al)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(memberIDs) > 0 {
		pRows, err := tx.Query(ctx, `
			SELECT member_id, endpoint, p256dh, auth
			FROM push_subscriptions
			WHERE member_id = ANY($1::bigint[])`, memberIDs)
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
			if idx, ok := byMember[pid]; ok {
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
	_, err := a.pool.Exec(ctx, `DELETE FROM push_subscriptions WHERE endpoint = $1`, endpoint)
	return err
}
