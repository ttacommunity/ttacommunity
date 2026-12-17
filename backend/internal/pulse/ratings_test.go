// Tests for the pluggable TTA Pulse season rating engine (1v1, 3p/4p, 2v2 individual & fixed pairs, rulings).
package pulse

import (
	"slices"
	"testing"
	"time"
)

func TestRatingEngine1v1AndPactRulingOverride(t *testing.T) {
	t0 := time.Date(2026, 12, 10, 12, 30, 0, 0, time.UTC)
	s1, s2 := 190, 150
	st1, st2 := 1, 2
	forfeitA := int64(1)

	matches := []FinishedMatch{
		{
			MatchID:    1,
			Mode:       Match1v1,
			FinishedAt: t0,
			Players: []FinishedPlayer{
				{PlayerID: 1, Name: "Alpha", Result: "finished", Standing: &st1, Score: &s1},
				{PlayerID: 2, Name: "Beta", Result: "finished", Standing: &st2, Score: &s2},
			},
		},
		{
			// Alpha had the higher raw score, but forfeited due to a pact ruling -> Beta wins.
			MatchID:               2,
			Mode:                  Match1v1,
			FinishedAt:            t0.Add(30 * time.Minute),
			RulingForfeitPlayerID: &forfeitA,
			Players: []FinishedPlayer{
				{PlayerID: 1, Name: "Alpha", Result: "finished", Standing: &st1, Score: &s1},
				{PlayerID: 2, Name: "Beta", Result: "finished", Standing: &st2, Score: &s2},
			},
		},
	}

	for _, model := range []string{"glicko2", "elo"} {
		t.Run(model, func(t *testing.T) {
			eng := NewRatingEngine(model)
			out := eng.Rate(matches)
			if len(out.Individual) != 2 {
				t.Fatalf("len(Individual) = %d, want 2", len(out.Individual))
			}
			for _, row := range out.Individual {
				if row.Games != 2 || row.Wins != 1 || row.Losses != 1 {
					t.Errorf("%s row = %+v, want 2 games (1W-1L)", row.Name, row)
				}
			}
		})
	}
}

func TestRatingEngine2v2IndividualAndFixedPairs(t *testing.T) {
	t0 := time.Date(2026, 12, 10, 13, 0, 0, 0, time.UTC)
	matches := []FinishedMatch{
		{
			// Fixed pair (Alpha + Beta) beats random pair (Gamma + Delta) by culture sum.
			MatchID:    10,
			Mode:       Match2v2,
			FinishedAt: t0,
			Players: []FinishedPlayer{
				{PlayerID: 1, Name: "Alpha", Team: 1, IsFixedPair: true, Result: "finished", Score: intPtr(200)},
				{PlayerID: 2, Name: "Beta", Team: 1, IsFixedPair: true, Result: "finished", Score: intPtr(160)},
				{PlayerID: 3, Name: "Gamma", Team: 2, IsFixedPair: false, Result: "finished", Score: intPtr(180)},
				{PlayerID: 4, Name: "Delta", Team: 2, IsFixedPair: false, Result: "finished", Score: intPtr(150)},
			},
		},
		{
			// Exact tie between fixed pair (Alpha + Beta) and fixed pair (Gamma + Delta).
			MatchID:    11,
			Mode:       Match2v2,
			FinishedAt: t0.Add(30 * time.Minute),
			Players: []FinishedPlayer{
				{PlayerID: 1, Name: "Alpha", Team: 1, IsFixedPair: true, Result: "finished", Score: intPtr(170)},
				{PlayerID: 2, Name: "Beta", Team: 1, IsFixedPair: true, Result: "finished", Score: intPtr(150)},
				{PlayerID: 3, Name: "Gamma", Team: 2, IsFixedPair: true, Result: "finished", Score: intPtr(165)},
				{PlayerID: 4, Name: "Delta", Team: 2, IsFixedPair: true, Result: "finished", Score: intPtr(155)},
			},
		},
	}

	out := NewRatingEngine("glicko2").Rate(matches)
	if len(out.Individual) != 4 {
		t.Fatalf("len(Individual) = %d, want 4", len(out.Individual))
	}
	if out.Individual[0].Rating <= out.Individual[3].Rating {
		t.Errorf("winners should outrank losers: %+v", out.Individual)
	}
	// Fixed pairs: Alpha+Beta played 2 fixed games (1W-1D), Gamma+Delta played 1 fixed game (0W-1D).
	if len(out.Pairs) != 2 {
		t.Fatalf("len(Pairs) = %d, want 2 fixed pairs", len(out.Pairs))
	}
	if out.Pairs[0].PlayerA != "Alpha" || out.Pairs[0].PlayerB != "Beta" || out.Pairs[0].Wins != 1 || out.Pairs[0].Draws != 1 {
		t.Errorf("top fixed pair = %+v, want Alpha & Beta (1W-1D)", out.Pairs[0])
	}
}

func TestRatingEngine3pPairwiseRanking(t *testing.T) {
	t0 := time.Date(2026, 12, 10, 14, 0, 0, 0, time.UTC)
	st1, st2, st3 := 1, 2, 3
	matches := []FinishedMatch{
		{
			MatchID:    20,
			Mode:       Match3p,
			FinishedAt: t0,
			Players: []FinishedPlayer{
				{PlayerID: 1, Name: "First", Result: "finished", Standing: &st1, Score: intPtr(210)},
				{PlayerID: 2, Name: "Second", Result: "finished", Standing: &st2, Score: intPtr(170)},
				{PlayerID: 3, Name: "Third", Result: "finished", Standing: &st3, Score: intPtr(130)},
			},
		},
	}
	out := NewRatingEngine("glicko2").Rate(matches)
	if len(out.Individual) != 3 {
		t.Fatalf("len(Individual) = %d, want 3", len(out.Individual))
	}
	if out.Individual[0].Name != "First" || out.Individual[1].Name != "Second" || out.Individual[2].Name != "Third" {
		t.Errorf("order = [%s, %s, %s], want [First, Second, Third]",
			out.Individual[0].Name, out.Individual[1].Name, out.Individual[2].Name)
	}
}

func TestRatingEngine5GameCalibrationRangesAndInactivity(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	st1, st2 := 1, 2
	var matches []FinishedMatch
	// Alpha & Beta play 5 games (Alpha wins 4, Beta wins 1) -> both calibrated.
	for i := 0; i < 5; i++ {
		w, l := int64(1), int64(2)
		wn, ln := "Alpha", "Beta"
		if i == 2 {
			w, l, wn, ln = 2, 1, "Beta", "Alpha"
		}
		matches = append(matches, FinishedMatch{
			MatchID:    int64(100 + i),
			Mode:       Match1v1,
			FinishedAt: t0.Add(time.Duration(i) * time.Hour),
			Players: []FinishedPlayer{
				{PlayerID: w, Name: wn, Result: "finished", Standing: &st1, Score: intPtr(200)},
				{PlayerID: l, Name: ln, Result: "finished", Standing: &st2, Score: intPtr(150)},
			},
		})
	}
	// Alpha also beats uncalibrated Gamma (only 1 game).
	matches = append(matches, FinishedMatch{
		MatchID:    199,
		Mode:       Match1v1,
		FinishedAt: t0.Add(6 * time.Hour),
		Players: []FinishedPlayer{
			{PlayerID: 1, Name: "Alpha", Result: "finished", Standing: &st1, Score: intPtr(210)},
			{PlayerID: 3, Name: "Gamma", Result: "finished", Standing: &st2, Score: intPtr(140)},
		},
	})

	eng := NewRatingEngine("glicko2")
	now := t0.Add(7 * time.Hour)
	out := eng.RateAt(matches, now)
	if out.CalibratedCount != 2 {
		t.Fatalf("CalibratedCount = %d, want 2", out.CalibratedCount)
	}
	// Ranked players come first (Alpha #1, Beta #2), provisional Gamma last with Rank 0.
	if out.Individual[0].Name != "Alpha" || out.Individual[0].Rank != 1 || out.Individual[0].Provisional {
		t.Fatalf("row[0] = %+v, want calibrated Alpha rank 1", out.Individual[0])
	}
	if out.Individual[2].Name != "Gamma" || out.Individual[2].Rank != 0 || !out.Individual[2].Provisional || out.Individual[2].CalibrationGames != 1 {
		t.Fatalf("row[2] = %+v, want provisional Gamma rank 0 (1/5)", out.Individual[2])
	}
	// Alpha faced uncalibrated Gamma -> has a provisional sensitivity range and match 199 delta is provisional.
	if out.Individual[0].RangeLow == nil || out.Individual[0].RangeHigh == nil || *out.Individual[0].RangeHigh <= *out.Individual[0].RangeLow {
		t.Errorf("Alpha range = (%v, %v), want non-empty provisional opponent range", out.Individual[0].RangeLow, out.Individual[0].RangeHigh)
	}
	if !out.MatchDeltas[MatchPlayerKey{MatchID: 199, PlayerID: 1}].Provisional {
		t.Errorf("match 199 delta should be marked provisional")
	}
	if out.MatchDeltas[MatchPlayerKey{MatchID: 100, PlayerID: 1}].Provisional {
		t.Errorf("match 100 delta should be finalized once both Alpha and Beta hit 5 games")
	}

	// Inactivity penalty: 3 idle weeks -> Tier 3 (-120 pts) WITHOUT changing true RD!
	later := eng.RateAt(matches, t0.Add(22*24*time.Hour))
	if *later.Individual[0].RD != *out.Individual[0].RD {
		t.Errorf("true RD changed during inactivity: got %.1f, want %.1f", *later.Individual[0].RD, *out.Individual[0].RD)
	}
	if later.Individual[0].InactivityTier != 3 || later.Individual[0].InactivityPenalty != 120 {
		t.Errorf("Alpha after 3 idle weeks: tier=%d penalty=%.1f, want tier=3 penalty=120",
			later.Individual[0].InactivityTier, later.Individual[0].InactivityPenalty)
	}
	if later.Individual[0].ConservativeRating >= out.Individual[0].ConservativeRating {
		t.Errorf("ConservativeRating after 3 idle weeks = %.1f, want < %.1f", later.Individual[0].ConservativeRating, out.Individual[0].ConservativeRating)
	}

	// Playing 1 game after 3 idle weeks reduces tier by 1 (3 -> 2), not back to 0 at once.
	matchesAfterBreak := append(append([]FinishedMatch(nil), matches...), FinishedMatch{
		MatchID:    200,
		Mode:       Match1v1,
		FinishedAt: t0.Add(22 * 24 * time.Hour),
		Players: []FinishedPlayer{
			{PlayerID: 1, Name: "Alpha", Result: "finished", Standing: &st1, Score: intPtr(205)},
			{PlayerID: 2, Name: "Beta", Result: "finished", Standing: &st2, Score: intPtr(155)},
		},
	})
	recovered := eng.RateAt(matchesAfterBreak, t0.Add(22*24*time.Hour+time.Hour))
	if recovered.Individual[0].InactivityTier != 2 || recovered.Individual[0].InactivityPenalty != 55 {
		t.Errorf("Alpha after 1 comeback game: tier=%d penalty=%.1f, want tier=2 penalty=55",
			recovered.Individual[0].InactivityTier, recovered.Individual[0].InactivityPenalty)
	}

	// End-of-season seal (Option B): 1..4-game players calibrate for opponent credit,
	// clearing provisional deltas and opponent ranges while keeping <5-game players unranked.
	sealed := eng.RateSeason(matches, now, true)
	if sealed.MatchDeltas[MatchPlayerKey{MatchID: 199, PlayerID: 1}].Provisional {
		t.Errorf("match 199 delta should be finalized once season ends")
	}
	if sealed.Individual[0].RangeLow != nil || sealed.Individual[0].RangeHigh != nil {
		t.Errorf("Alpha range after season end = (%v, %v), want nil", sealed.Individual[0].RangeLow, sealed.Individual[0].RangeHigh)
	}
	if !sealed.Individual[2].Provisional || sealed.Individual[2].Rank != 0 {
		t.Errorf("Gamma (<5 games) should remain unranked on final podium: %+v", sealed.Individual[2])
	}
}

func TestProvisionalPlayersShowOpponentCalibrationBand(t *testing.T) {
	eng := NewRatingEngine("glicko2")
	t0 := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	st1, st2 := 1, 2

	// Two provisional players (4/5 games each, 3-1 record) facing each other.
	matches := make([]FinishedMatch, 0, 4)
	for i := 0; i < 4; i++ {
		p1Standing, p2Standing := st1, st2
		if i == 3 {
			p1Standing, p2Standing = st2, st1
		}
		matches = append(matches, FinishedMatch{
			MatchID:    int64(i + 1),
			Mode:       Match1v1,
			FinishedAt: t0.Add(time.Duration(i) * time.Hour),
			Players: []FinishedPlayer{
				{PlayerID: 1, Name: "Alpha", Result: "finished", Standing: &p1Standing, Score: intPtr(180)},
				{PlayerID: 2, Name: "Beta", Result: "finished", Standing: &p2Standing, Score: intPtr(160)},
			},
		})
	}

	got := eng.RateMode(Match1v1, matches, t0.Add(5*time.Hour), false)
	if len(got.Individual) != 2 {
		t.Fatalf("individual len = %d, want 2", len(got.Individual))
	}
	for _, row := range got.Individual {
		if !row.Provisional {
			t.Errorf("%s should still be provisional (4/5)", row.Name)
		}
		if row.RangeLow == nil || row.RangeHigh == nil {
			t.Errorf("%s RangeLow/RangeHigh = (%v, %v), want non-nil opponent calibration band", row.Name, row.RangeLow, row.RangeHigh)
			continue
		}
		if *row.RangeHigh <= *row.RangeLow {
			t.Errorf("%s range = [%.1f, %.1f], want high > low", row.Name, *row.RangeLow, *row.RangeHigh)
		}
	}

	// Now Beta plays a 5th game against newcomer Gamma (1/5): Beta calibrates (5/5),
	// so Alpha (4/5) and Gamma (1/5) only faced calibrated Beta (no band),
	// while calibrated Beta faced uncalibrated Alpha & Gamma and MUST show a rating band.
	matches = append(matches, FinishedMatch{
		MatchID:    5,
		Mode:       Match1v1,
		FinishedAt: t0.Add(6 * time.Hour),
		Players: []FinishedPlayer{
			{PlayerID: 2, Name: "Beta", Result: "resigned", Standing: &st2, Score: intPtr(-9)},
			{PlayerID: 3, Name: "Gamma", Result: "finished", Standing: &st1, Score: intPtr(32)},
		},
	})
	after := eng.RateMode(Match1v1, matches, t0.Add(7*time.Hour), false)
	byName := make(map[string]StandingRow, len(after.Individual))
	for _, r := range after.Individual {
		byName[r.Name] = r
	}
	if b := byName["Beta"]; b.Provisional || b.RangeLow == nil || b.RangeHigh == nil || *b.RangeHigh <= *b.RangeLow {
		t.Errorf("calibrated Beta (5 games vs uncalibrated opponents) = %+v, want non-nil band", b)
	}
	for _, name := range []string{"Alpha", "Gamma"} {
		if r := byName[name]; r.RangeLow != nil || r.RangeHigh != nil {
			t.Errorf("%s only faced calibrated Beta, got range (%v, %v), want nil", name, r.RangeLow, r.RangeHigh)
		}
	}
}

func TestBatchCalibrationDampedAndOrderIndependent(t *testing.T) {
	eng := NewRatingEngine("glicko2")
	t0 := time.Date(2026, 12, 11, 14, 0, 0, 0, time.UTC)
	st1, st2 := 1, 2

	makeGame := func(id int64, offset time.Duration, wID int64, wName string, lID int64, lName string) FinishedMatch {
		return FinishedMatch{
			MatchID:    id,
			Mode:       Match1v1,
			FinishedAt: t0.Add(offset),
			Players: []FinishedPlayer{
				{PlayerID: wID, Name: wName, Result: "finished", Standing: &st1, Score: intPtr(200)},
				{PlayerID: lID, Name: lName, Result: "finished", Standing: &st2, Score: intPtr(150)},
			},
		}
	}

	// Order 1: Alpha beats Beta in G1, loses G2, wins G3 & G4 (3-1), plus G5/G6 (Beta vs Gamma 1-1) & G7 (Alpha beats Delta).
	order1 := []FinishedMatch{
		makeGame(1, 0, 1, "Alpha", 2, "Beta"),
		makeGame(2, 10*time.Minute, 2, "Beta", 1, "Alpha"),
		makeGame(3, 8*time.Hour, 1, "Alpha", 2, "Beta"),
		makeGame(4, 48*time.Hour, 1, "Alpha", 2, "Beta"),
		makeGame(5, 70*time.Hour, 3, "Gamma", 2, "Beta"),
		makeGame(6, 71*time.Hour, 2, "Beta", 3, "Gamma"),
		makeGame(7, 74*time.Hour, 1, "Alpha", 4, "Delta"),
	}
	// Order 2: Same 4 Alpha-Beta outcomes, but Beta's win is in G4 instead of G2 (W-W-W-L).
	order2 := []FinishedMatch{
		makeGame(1, 0, 1, "Alpha", 2, "Beta"),
		makeGame(2, 10*time.Minute, 1, "Alpha", 2, "Beta"),
		makeGame(3, 8*time.Hour, 1, "Alpha", 2, "Beta"),
		makeGame(4, 48*time.Hour, 2, "Beta", 1, "Alpha"),
		makeGame(5, 70*time.Hour, 3, "Gamma", 2, "Beta"),
		makeGame(6, 71*time.Hour, 2, "Beta", 3, "Gamma"),
		makeGame(7, 74*time.Hour, 1, "Alpha", 4, "Delta"),
	}

	now := t0.Add(75 * time.Hour)
	out1 := eng.RateMode(Match1v1, order1, now, false)
	out2 := eng.RateMode(Match1v1, order2, now, false)

	byName := func(rows []StandingRow) map[string]StandingRow {
		m := make(map[string]StandingRow, len(rows))
		for _, r := range rows {
			m[r.Name] = r
		}
		return m
	}
	m1, m2 := byName(out1.Individual), byName(out2.Individual)

	// 1. Damped convergence avoids cobweb overshoot: 4-1 Alpha is well above 2-4 Beta (>120 raw gap).
	if m1["Alpha"].Rating < 1600 {
		t.Errorf("Alpha (4-1) rating = %.1f, want >= 1600", m1["Alpha"].Rating)
	}
	if gap := m1["Alpha"].Rating - m1["Beta"].Rating; gap < 120 {
		t.Errorf("Alpha - Beta gap = %.1f (%.1f vs %.1f), want >= 120", gap, m1["Alpha"].Rating, m1["Beta"].Rating)
	}

	// 2. Order-independent calibration: W-L-W-W and W-W-W-L yield identical ratings for Alpha & Beta.
	if m1["Alpha"].Rating != m2["Alpha"].Rating || m1["Beta"].Rating != m2["Beta"].Rating {
		t.Errorf("order-dependent calibration: order1=(%.1f, %.1f), order2=(%.1f, %.1f)",
			m1["Alpha"].Rating, m1["Beta"].Rating, m2["Alpha"].Rating, m2["Beta"].Rating)
	}

	// 3. Additive batch deltas: Alpha's 3 wins vs Beta have identical delta and all 5 sum to Rating - 1500.
	d1 := out1.MatchDeltas[MatchPlayerKey{MatchID: 1, PlayerID: 1}].Delta
	d2 := out1.MatchDeltas[MatchPlayerKey{MatchID: 2, PlayerID: 1}].Delta
	d3 := out1.MatchDeltas[MatchPlayerKey{MatchID: 3, PlayerID: 1}].Delta
	d4 := out1.MatchDeltas[MatchPlayerKey{MatchID: 4, PlayerID: 1}].Delta
	d7 := out1.MatchDeltas[MatchPlayerKey{MatchID: 7, PlayerID: 1}].Delta
	if d1 != d3 || d1 != d4 {
		t.Errorf("Alpha wins vs Beta deltas = (%.1f, %.1f, %.1f), want identical batch contributions", d1, d3, d4)
	}
	sumDelta := d1 + d2 + d3 + d4 + d7
	wantSum := m1["Alpha"].Rating - 1500.0
	if diff := sumDelta - wantSum; diff < -0.5 || diff > 0.5 {
		t.Errorf("sum of Alpha calibration deltas = %.1f, want %.1f (Rating - 1500)", sumDelta, wantSum)
	}

	// 4. Both calibrated players faced an uncalibrated opponent -> both have non-empty Rating Bands.
	for _, name := range []string{"Alpha", "Beta"} {
		r := m1[name]
		if r.RangeLow == nil || r.RangeHigh == nil || *r.RangeHigh <= *r.RangeLow {
			t.Errorf("%s Range = (%v, %v), want non-empty opponent calibration band", name, r.RangeLow, r.RangeHigh)
		}
	}
}

func TestPlacesRankSeatsAsTheRatingsDo(t *testing.T) {
	forfeiter := int64(3)
	tests := []struct {
		name    string
		players []FinishedPlayer
		forfeit *int64
		want    []int
	}{
		{"finishers by standing", []FinishedPlayer{
			{PlayerID: 1, Result: "finished", Standing: intPtr(2)},
			{PlayerID: 2, Result: "finished", Standing: intPtr(1)},
		}, nil, []int{2, 1}},
		{"a resigner above a seat that timed out", []FinishedPlayer{
			{PlayerID: 1, Result: "resigned", Standing: intPtr(2)},
			{PlayerID: 2, Result: "timed_out"},
		}, nil, []int{1, 2}},
		{"tied finishers share a place", []FinishedPlayer{
			{PlayerID: 1, Result: "finished", Standing: intPtr(1)},
			{PlayerID: 2, Result: "finished", Standing: intPtr(1)},
			{PlayerID: 3, Result: "finished", Standing: intPtr(3)},
		}, nil, []int{1, 1, 3}},
		{"a ruled forfeit last, below a time-out", []FinishedPlayer{
			{PlayerID: 1, Result: "timed_out"},
			{PlayerID: 2, Result: "finished", Standing: intPtr(2)},
			{PlayerID: 3, Result: "finished", Standing: intPtr(1)},
		}, &forfeiter, []int{2, 1, 3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Places(tt.players, tt.forfeit)
			if !slices.Equal(got, tt.want) {
				t.Errorf("Places() = %v, want %v", got, tt.want)
			}
		})
	}
}
