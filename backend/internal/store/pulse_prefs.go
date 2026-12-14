// Saved default TTA Pulse game preferences per player.
package store

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// PulsePreferences holds a player's saved default Preferred and Fallback modes, optional fixed 2v2 partner, and auto-requeue toggle.
type PulsePreferences struct {
	Modes         []string
	FallbackModes []string
	PartnerName   *string
	UpdatedAt     *time.Time
	AutoRequeue   bool
}

// MyPulsePreferences reads the signed-in player's saved default Pulse game preferences.
func (s *PlayerStore) MyPulsePreferences(ctx context.Context, sessionHash []byte, at time.Time) (PulsePreferences, error) {
	var (
		refusal *string
		out     PulsePreferences
	)
	err := s.pool.QueryRow(ctx, `
		SELECT refusal, modes, fallback_modes, partner_name, updated_at, auto_requeue
		FROM pulse_my_preferences($1, $2)`, sessionHash, at.UTC(),
	).Scan(&refusal, &out.Modes, &out.FallbackModes, &out.PartnerName, &out.UpdatedAt, &out.AutoRequeue)
	if err != nil {
		return PulsePreferences{}, fmt.Errorf("pulse_my_preferences: %w", err)
	}
	if refusal != nil {
		return PulsePreferences{}, pulseRefusalError(*refusal)
	}
	return out, nil
}

// SavePulsePreferences persists the signed-in player's default Preferred and Fallback Pulse modes, optional fixed partner, and auto-requeue toggle.
func (s *PlayerStore) SavePulsePreferences(ctx context.Context, sessionHash []byte, modes, fallbackModes []string, partnerName string, autoRequeue bool, at time.Time) error {
	var res string
	err := s.pool.QueryRow(ctx, `SELECT pulse_save_preferences_tiered($1, $2, $3, $4, $5, $6)`,
		sessionHash, at.UTC(), modes, fallbackModes, strings.TrimSpace(partnerName), autoRequeue,
	).Scan(&res)
	if err != nil {
		return fmt.Errorf("pulse_save_preferences_tiered: %w", err)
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
