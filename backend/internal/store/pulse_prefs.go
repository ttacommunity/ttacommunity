// Saved default TTA Pulse game preferences per player.
package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrPulseBadPush reports an invalid Web Push endpoint or key material.
var (
	ErrPulseBadPush        = errors.New("invalid push subscription")
	ErrPulseNoDiscord      = errors.New("link your Discord account in Ways in above before testing Discord DMs")
	ErrPulseTestCooldown   = errors.New("please wait 30 seconds between test Discord DMs")
	ErrPulseBotUnavailable = errors.New("Discord bot is not configured on this server")
)

// PulsePreferences holds a player's saved default Preferred and Fallback modes, optional fixed 2v2 partner, auto-requeue, and Discord DM toggle.
type PulsePreferences struct {
	Modes         []string
	FallbackModes []string
	PartnerName   *string
	UpdatedAt     *time.Time
	AutoRequeue   bool
	NotifyDiscord bool
}

// MyPulsePreferences reads the signed-in player's saved default Pulse game preferences.
func (s *PlayerStore) MyPulsePreferences(ctx context.Context, sessionHash []byte, at time.Time) (PulsePreferences, error) {
	var (
		refusal *string
		out     PulsePreferences
	)
	err := s.pool.QueryRow(ctx, `
		SELECT refusal, modes, fallback_modes, partner_name, updated_at, auto_requeue, notify_discord
		FROM pulse_my_preferences($1, $2)`, sessionHash, at.UTC(),
	).Scan(&refusal, &out.Modes, &out.FallbackModes, &out.PartnerName, &out.UpdatedAt, &out.AutoRequeue, &out.NotifyDiscord)
	if err != nil {
		return PulsePreferences{}, fmt.Errorf("pulse_my_preferences: %w", err)
	}
	if refusal != nil {
		return PulsePreferences{}, pulseRefusalError(*refusal)
	}
	return out, nil
}

// SavePulsePreferences persists the signed-in player's default Preferred and Fallback Pulse modes, optional fixed partner, auto-requeue, and Discord DM toggle.
func (s *PlayerStore) SavePulsePreferences(ctx context.Context, sessionHash []byte, modes, fallbackModes []string, partnerName string, autoRequeue, notifyDiscord bool, at time.Time) error {
	var res string
	err := s.pool.QueryRow(ctx, `SELECT pulse_save_preferences_tiered($1, $2, $3, $4, $5, $6, $7)`,
		sessionHash, at.UTC(), modes, fallbackModes, strings.TrimSpace(partnerName), autoRequeue, notifyDiscord,
	).Scan(&res)
	if err != nil {
		return fmt.Errorf("pulse_save_preferences_tiered: %w", err)
	}
	return pulseRefusalError(res)
}

// SavePulsePushSubscription stores or updates a browser Web Push subscription for the signed-in player.
func (s *PlayerStore) SavePulsePushSubscription(ctx context.Context, sessionHash []byte, endpoint, p256dh, auth string, at time.Time) error {
	var res string
	err := s.pool.QueryRow(ctx, `SELECT pulse_save_push_subscription($1, $2, $3, $4, $5)`,
		sessionHash, at.UTC(), strings.TrimSpace(endpoint), strings.TrimSpace(p256dh), strings.TrimSpace(auth),
	).Scan(&res)
	if err != nil {
		return fmt.Errorf("pulse_save_push_subscription: %w", err)
	}
	if res == "bad-endpoint" || res == "bad-keys" {
		return ErrPulseBadPush
	}
	return pulseRefusalError(res)
}

// DeletePulsePushSubscription removes one Web Push subscription (or all for the player when endpoint is empty).
func (s *PlayerStore) DeletePulsePushSubscription(ctx context.Context, sessionHash []byte, endpoint string, at time.Time) error {
	var res string
	err := s.pool.QueryRow(ctx, `SELECT pulse_delete_push_subscription($1, $2, $3)`,
		sessionHash, at.UTC(), strings.TrimSpace(endpoint),
	).Scan(&res)
	if err != nil {
		return fmt.Errorf("pulse_delete_push_subscription: %w", err)
	}
	return pulseRefusalError(res)
}

// ClearPulsePreferences removes the signed-in player's saved default Pulse preferences.
func (s *PlayerStore) ClearPulsePreferences(ctx context.Context, sessionHash []byte, at time.Time) error {
	var res string
	err := s.pool.QueryRow(ctx, `SELECT pulse_clear_preferences($1, $2)`, sessionHash, at.UTC()).Scan(&res)
	if err != nil {
		return fmt.Errorf("pulse_clear_preferences: %w", err)
	}
	return pulseRefusalError(res)
}
