// Package pulse implements TTA Pulse matchmaking and 2v2 team scoring.
package pulse

import "fmt"

// PreferenceMode is a queue mode chosen by a player in priority order.
type PreferenceMode string

const (
	Mode1v1       PreferenceMode = "1v1"
	Mode3p        PreferenceMode = "3p"
	Mode4p        PreferenceMode = "4p"
	Mode2v2Fixed  PreferenceMode = "2v2_fixed"
	Mode2v2Random PreferenceMode = "2v2_random"
)

// MatchMode is the game mode of a scheduled Pulse match.
type MatchMode string

const (
	Match1v1 MatchMode = "1v1"
	Match3p  MatchMode = "3p"
	Match4p  MatchMode = "4p"
	Match2v2 MatchMode = "2v2"
)

// SeatingPolicy controls how 2v2 teammates are placed into seats 1..4.
type SeatingPolicy string

const (
	SeatingRandom SeatingPolicy = "random"
	SeatingABAB   SeatingPolicy = "abab"
	SeatingABBA   SeatingPolicy = "abba"
)

// ValidatePreferences checks that modes are non-empty, unique, valid and consistent with partnerID.
func ValidatePreferences(playerID int64, modes []PreferenceMode, partnerID int64) error {
	if len(modes) == 0 {
		return fmt.Errorf("at least one mode is required")
	}
	seen := make(map[PreferenceMode]bool, len(modes))
	hasFixed := false
	for _, m := range modes {
		switch m {
		case Mode1v1, Mode3p, Mode4p, Mode2v2Random:
		case Mode2v2Fixed:
			hasFixed = true
		default:
			return fmt.Errorf("unknown mode %q", m)
		}
		if seen[m] {
			return fmt.Errorf("duplicate mode %q", m)
		}
		seen[m] = true
	}
	if hasFixed && partnerID == 0 {
		return fmt.Errorf("partner_player_id is required when 2v2_fixed is selected")
	}
	if !hasFixed && partnerID != 0 {
		return fmt.Errorf("partner_player_id requires 2v2_fixed in modes")
	}
	if partnerID != 0 && partnerID == playerID {
		return fmt.Errorf("partner_player_id cannot be self")
	}
	return nil
}
