// The rules the Pulse guide (web/site/src/pages/pulse/info/index.astro) and FAQ (15-pulse-recalibration.mdx) state
// in words: a change here changes what they promise, so update both with it.
package pulse

import "testing"

func TestTheCalibrationGamesAreAsTheGuideSays(t *testing.T) {
	for mode, want := range map[MatchMode]int{MatchOverall: 5, Match1v1: 5, Match2v2: 5, Match3p: 4, Match4p: 3} {
		if got := CalibrationThresholdForMode(mode); got != want {
			t.Errorf("calibration in %s = %d games, the guide and FAQ say %d", mode, got, want)
		}
	}
	for mode, want := range map[MatchMode]int{MatchOverall: 2, Match1v1: 2, Match2v2: 2, Match3p: 0, Match4p: 0} {
		if got := CalibrationMaxPerOpponentForMode(mode); got != want {
			t.Errorf("max calibration games per opponent in %s = %d, the guide and FAQ say %d", mode, got, want)
		}
	}
}

func TestTheInactivityTiersAreAsTheGuideSays(t *testing.T) {
	for mode, want := range map[MatchMode]int{MatchOverall: 5, Match1v1: 5, Match2v2: 5, Match3p: 3, Match4p: 3} {
		if got := MaxInactivityTierForMode(mode); got != want {
			t.Errorf("the top inactivity tier in %s = %d, the guide says %d", mode, got, want)
		}
	}
	for tier, want := range []float64{0, 15, 55, 120, 215, 350} {
		if got := InactivityPenaltyForTier(tier); got != want {
			t.Errorf("the penalty at tier %d = %v points, the guide says %v", tier, got, want)
		}
	}
	if got := InactivityPenaltyForTier(99); got != 350 {
		t.Errorf("the penalty past the top tier = %v points, want the top tier's 350", got)
	}
}

func TestModeMasteryPointsAreAsTheGuideSays(t *testing.T) {
	cases := []struct {
		mode  MatchMode
		place int
		want  float64
	}{
		{Match1v1, 1, 30},
		{Match1v1, 2, 0},
		{Match3p, 1, 30},
		{Match3p, 2, 15},
		{Match3p, 3, 0},
		{Match4p, 1, 30},
		{Match4p, 2, 20},
		{Match4p, 3, 10},
		{Match4p, 4, 0},
		{Match2v2, 1, 0},
	}
	for _, tc := range cases {
		if got := ModeMasteryPoints(tc.mode, tc.place); got != tc.want {
			t.Errorf("ModeMasteryPoints(%s, %d) = %v, want %v", tc.mode, tc.place, got, tc.want)
		}
	}
}
