// Saved default TTA Pulse game preferences per player.
package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"ttacommunity/backend/internal/pulse"
)

// ErrPulseBadPush reports an invalid Web Push endpoint or key material.
var (
	ErrPulseBadPush           = errors.New("invalid push subscription")
	ErrPulseNoDiscord         = errors.New("link your Discord account in Ways in above before testing Discord DMs")
	ErrPulseTestCooldown      = errors.New("please wait 30 seconds between test Discord DMs")
	ErrPulseBotUnavailable    = errors.New("the Discord bot is not configured on this server")
	ErrPulseBadTeamName       = errors.New("invalid team name")
	ErrPulseTeamNotFound      = errors.New("team not found")
	ErrPulseTeamLocked        = errors.New("custom renaming is locked for this team")
	ErrPulseTeamNameTaken     = errors.New("that team name is already taken")
	ErrPulseNoProposal        = errors.New("there is no pending rename proposal for this team")
	ErrPulseCannotSelfApprove = errors.New("your partner must accept the proposed team name")
)

// PulseChoices are a member's Pulse switches: stay queued when no match forms, and whether ready checks reach them on
// Discord and on their push devices.
type PulseChoices struct {
	AutoRequeue, NotifyDiscord, NotifyPush bool
}

// PulsePreferences holds a player's saved default Preferred and Fallback modes, ordered fixed 2v2 partners, and switches.
type PulsePreferences struct {
	Modes         []string
	FallbackModes []string
	PartnerName   *string
	PartnerNames  []string
	UpdatedAt     *time.Time
	AutoRequeue   bool
	NotifyDiscord bool
	NotifyPush    bool
}

// MyPulsePreferences reads the signed-in player's saved default Pulse game preferences.
func (s *PlayerStore) MyPulsePreferences(ctx context.Context, sessionHash []byte, at time.Time) (PulsePreferences, error) {
	var (
		refusal *string
		out     PulsePreferences
	)
	err := s.pool.QueryRow(ctx, `
		SELECT refusal, modes, fallback_modes, partner_name, partner_names, updated_at, auto_requeue, notify_discord, notify_push
		FROM pulse_my_preferences($1, $2)`, sessionHash, at.UTC(),
	).Scan(&refusal, &out.Modes, &out.FallbackModes, &out.PartnerName, &out.PartnerNames, &out.UpdatedAt, &out.AutoRequeue, &out.NotifyDiscord, &out.NotifyPush)
	if err != nil {
		return PulsePreferences{}, fmt.Errorf("pulse_my_preferences: %w", err)
	}
	if refusal != nil {
		return PulsePreferences{}, pulseRefusalError(*refusal)
	}
	return out, nil
}

// SavePulsePreferences persists the signed-in player's default Preferred and Fallback Pulse modes, ordered fixed partners, and choices.
func (s *PlayerStore) SavePulsePreferences(ctx context.Context, sessionHash []byte, modes, fallbackModes, partnerNames []string, choices PulseChoices, at time.Time) error {
	cleaned := cleanPartnerNames(partnerNames)
	var res string
	err := s.pool.QueryRow(ctx, `SELECT pulse_save_preferences_tiered($1, $2, $3, $4, $5, $6, $7, $8)`,
		sessionHash, at.UTC(), modes, fallbackModes, cleaned, choices.AutoRequeue, choices.NotifyDiscord, choices.NotifyPush,
	).Scan(&res)
	if err != nil {
		return fmt.Errorf("pulse_save_preferences_tiered: %w", err)
	}
	return pulseRefusalError(res)
}

func cleanPartnerNames(names []string) []string {
	out := make([]string, 0, len(names))
	for _, n := range names {
		if t := strings.TrimSpace(n); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// MyPulseTeam describes one persistent 2v2 team that the signed-in player belongs to.
type MyPulseTeam struct {
	Partner      string
	TeamName     string
	ProposedName *string
	ProposedByMe bool
	RenameLocked bool
}

// MyPulseTeams returns all persistent 2v2 teams for the signed-in player.
func (s *PlayerStore) MyPulseTeams(ctx context.Context, sessionHash []byte, at time.Time) ([]MyPulseTeam, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT refusal, partner_name, team_name, proposed_name, proposed_by_me, rename_locked
		FROM pulse_my_teams($1, $2)`, sessionHash, at.UTC())
	if err != nil {
		return nil, fmt.Errorf("pulse_my_teams: %w", err)
	}
	defer rows.Close()
	out := []MyPulseTeam{}
	for rows.Next() {
		var (
			refusal *string
			partner *string
			tname   *string
			t       MyPulseTeam
		)
		if err := rows.Scan(&refusal, &partner, &tname, &t.ProposedName, &t.ProposedByMe, &t.RenameLocked); err != nil {
			return nil, fmt.Errorf("scan pulse_my_teams: %w", err)
		}
		if refusal != nil {
			return nil, pulseRefusalError(*refusal)
		}
		if partner != nil {
			t.Partner = *partner
		}
		if tname != nil {
			t.TeamName = *tname
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ProposePulseTeamName validates and records a pending rename proposal for a 2v2 team.
func (s *PlayerStore) ProposePulseTeamName(ctx context.Context, sessionHash []byte, partnerName, newName string, at time.Time) error {
	cleaned, err := pulse.ValidateTeamName(newName)
	if err != nil {
		return fmt.Errorf("%w: %s", ErrPulseBadTeamName, err.Error())
	}
	var res string
	if err := s.pool.QueryRow(ctx, `SELECT pulse_propose_team_name($1, $2, $3, $4)`,
		sessionHash, at.UTC(), strings.TrimSpace(partnerName), cleaned,
	).Scan(&res); err != nil {
		return fmt.Errorf("pulse_propose_team_name: %w", err)
	}
	return pulseRefusalError(res)
}

// RespondPulseTeamName accepts or declines a pending rename proposal for a 2v2 team.
func (s *PlayerStore) RespondPulseTeamName(ctx context.Context, sessionHash []byte, partnerName string, accept bool, at time.Time) error {
	var res string
	if err := s.pool.QueryRow(ctx, `SELECT pulse_respond_team_name($1, $2, $3, $4)`,
		sessionHash, at.UTC(), strings.TrimSpace(partnerName), accept,
	).Scan(&res); err != nil {
		return fmt.Errorf("pulse_respond_team_name: %w", err)
	}
	return pulseRefusalError(res)
}

// SavePushSubscription stores or updates a browser Web Push subscription for the signed-in player.
func (s *PlayerStore) SavePushSubscription(ctx context.Context, sessionHash []byte, endpoint, p256dh, auth string, at time.Time) error {
	var res string
	err := s.pool.QueryRow(ctx, `SELECT save_push_subscription($1, $2, $3, $4, $5)`,
		sessionHash, at.UTC(), strings.TrimSpace(endpoint), strings.TrimSpace(p256dh), strings.TrimSpace(auth),
	).Scan(&res)
	if err != nil {
		return fmt.Errorf("save_push_subscription: %w", err)
	}
	if res == "bad-endpoint" || res == "bad-keys" {
		return ErrPulseBadPush
	}
	return pulseRefusalError(res)
}

// DeletePushSubscription removes the signed-in player's Web Push subscription at endpoint, or returns
// ErrPulseBadPush when none is named.
func (s *PlayerStore) DeletePushSubscription(ctx context.Context, sessionHash []byte, endpoint string, at time.Time) error {
	var res string
	err := s.pool.QueryRow(ctx, `SELECT delete_push_subscription($1, $2, $3)`,
		sessionHash, at.UTC(), strings.TrimSpace(endpoint),
	).Scan(&res)
	if err != nil {
		return fmt.Errorf("delete_push_subscription: %w", err)
	}
	if res == "bad-endpoint" {
		return ErrPulseBadPush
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
