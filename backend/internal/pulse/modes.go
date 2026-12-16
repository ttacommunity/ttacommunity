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
	MatchOverall MatchMode = "overall"
	Match1v1     MatchMode = "1v1"
	Match3p      MatchMode = "3p"
	Match4p      MatchMode = "4p"
	Match2v2     MatchMode = "2v2"
)

// SeatingPolicy controls how 2v2 teammates are placed into seats 1..4.
type SeatingPolicy string

const (
	SeatingRandom SeatingPolicy = "random"
	SeatingABAB   SeatingPolicy = "abab"
	SeatingABBA   SeatingPolicy = "abba"
)

// MaxPreferredPartners is the maximum number of ordered 2v2 fixed partners a player may save.
const MaxPreferredPartners = 6

// ValidatePreferences checks that preferred and fallback modes are non-empty combined,
// disjoint, unique, valid and consistent with partnerIDs (up to MaxPreferredPartners).
func ValidatePreferences(playerID int64, preferred, fallback []PreferenceMode, partnerIDs ...int64) error {
	if len(preferred)+len(fallback) == 0 {
		return fmt.Errorf("at least one mode is required")
	}
	seen := make(map[PreferenceMode]bool, len(preferred)+len(fallback))
	hasFixed := false
	for _, list := range [][]PreferenceMode{preferred, fallback} {
		for _, m := range list {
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
	}
	var active []int64
	seenPartners := make(map[int64]bool, len(partnerIDs))
	for _, pid := range partnerIDs {
		if pid == 0 {
			continue
		}
		if pid == playerID {
			return fmt.Errorf("partner_player_id cannot be self")
		}
		if seenPartners[pid] {
			return fmt.Errorf("duplicate partner_player_id %d", pid)
		}
		seenPartners[pid] = true
		active = append(active, pid)
	}
	if len(active) > MaxPreferredPartners {
		return fmt.Errorf("at most %d preferred partners are allowed", MaxPreferredPartners)
	}
	if hasFixed && len(active) == 0 {
		return fmt.Errorf("partner_player_id is required when 2v2_fixed is selected")
	}
	if !hasFixed && len(active) > 0 {
		return fmt.Errorf("partner_player_id requires 2v2_fixed in modes")
	}
	return nil
}
