// Tests for the pluggable TTA Pulse season rating engine (1v1, 3p/4p, 2v2 individual & fixed pairs, rulings).
package pulse

import (
	"math"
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

	out := NewRatingEngine().Rate(matches)
	if len(out.Individual) != 2 {
		t.Fatalf("len(Individual) = %d, want 2", len(out.Individual))
	}
	for _, row := range out.Individual {
		if row.Games != 2 || row.Wins != 1 || row.Losses != 1 {
			t.Errorf("%s row = %+v, want 2 games (1W-1L)", row.Name, row)
		}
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

	out := NewRatingEngine().Rate(matches)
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
	out := NewRatingEngine().Rate(matches)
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
	mk1v1 := func(id int64, offset time.Duration, wID int64, wName string, lID int64, lName string) FinishedMatch {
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
	// Alpha & Beta each play 5 games across 3 distinct opponents (2+2+1 against Beta/Delta/Epsilon) -> both calibrated.
	matches := []FinishedMatch{
		mk1v1(100, 0, 1, "Alpha", 2, "Beta"),
		mk1v1(101, 1*time.Hour, 1, "Alpha", 2, "Beta"),
		mk1v1(102, 2*time.Hour, 1, "Alpha", 4, "Delta"),
		mk1v1(103, 3*time.Hour, 4, "Delta", 1, "Alpha"),
		mk1v1(104, 4*time.Hour, 1, "Alpha", 5, "Epsilon"),
		mk1v1(105, 4*time.Hour+10*time.Minute, 2, "Beta", 4, "Delta"),
		mk1v1(106, 4*time.Hour+20*time.Minute, 2, "Beta", 4, "Delta"),
		mk1v1(107, 4*time.Hour+30*time.Minute, 2, "Beta", 5, "Epsilon"),
		mk1v1(108, 4*time.Hour+40*time.Minute, 4, "Delta", 5, "Epsilon"),
		mk1v1(109, 4*time.Hour+50*time.Minute, 4, "Delta", 5, "Epsilon"),
		mk1v1(110, 5*time.Hour, 5, "Epsilon", 1, "Alpha"),
		mk1v1(111, 5*time.Hour+10*time.Minute, 5, "Epsilon", 2, "Beta"),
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

	eng := NewRatingEngine()
	now := t0.Add(7 * time.Hour)
	out := eng.RateAt(matches, now)
	if out.CalibratedCount != 4 {
		t.Fatalf("CalibratedCount = %d, want 4", out.CalibratedCount)
	}
	// Ranked players come first (Alpha #1), provisional Gamma last with Rank 0.
	if out.Individual[0].Name != "Alpha" || out.Individual[0].Rank != 1 || out.Individual[0].Provisional {
		t.Fatalf("row[0] = %+v, want calibrated Alpha rank 1", out.Individual[0])
	}
	gamma := out.Individual[len(out.Individual)-1]
	if gamma.Name != "Gamma" || gamma.Rank != 0 || !gamma.Provisional || gamma.CalibrationGames != 1 || gamma.CalibrationOpponents != 1 {
		t.Fatalf("last row = %+v, want provisional Gamma rank 0 (1/5, 1 opp)", gamma)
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
	if !sealed.Individual[len(sealed.Individual)-1].Provisional || sealed.Individual[len(sealed.Individual)-1].Rank != 0 {
		t.Errorf("Gamma (<5 games) should remain unranked on final podium: %+v", sealed.Individual[len(sealed.Individual)-1])
	}
}

func TestProvisionalPlayersShowOpponentCalibrationBand(t *testing.T) {
	eng := NewRatingEngine()
	t0 := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	st1, st2 := 1, 2
	mk1v1 := func(id int64, offset time.Duration, wID int64, wName string, lID int64, lName string) FinishedMatch {
		return FinishedMatch{
			MatchID:    id,
			Mode:       Match1v1,
			FinishedAt: t0.Add(offset),
			Players: []FinishedPlayer{
				{PlayerID: wID, Name: wName, Result: "finished", Standing: &st1, Score: intPtr(180)},
				{PlayerID: lID, Name: lName, Result: "finished", Standing: &st2, Score: intPtr(160)},
			},
		}
	}

	// Two provisional players (4/5 credits each across 2 opponents: 2 vs each other, 2 vs Delta).
	matches := []FinishedMatch{
		mk1v1(1, 0, 1, "Alpha", 2, "Beta"),
		mk1v1(2, 1*time.Hour, 1, "Alpha", 2, "Beta"),
		mk1v1(3, 2*time.Hour, 1, "Alpha", 4, "Delta"),
		mk1v1(4, 3*time.Hour, 4, "Delta", 1, "Alpha"),
		mk1v1(5, 4*time.Hour, 2, "Beta", 4, "Delta"),
		mk1v1(6, 5*time.Hour, 2, "Beta", 4, "Delta"),
	}

	got := eng.RateMode(Match1v1, matches, t0.Add(6*time.Hour), false)
	if len(got.Individual) != 3 {
		t.Fatalf("individual len = %d, want 3", len(got.Individual))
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

	// Now Beta plays a 5th credit against newcomer Gamma (1/5): Beta calibrates (5/5* across 3 opponents),
	// so Beta shows a band while Alpha and Delta remain provisional with uncalibrated opponents.
	matches = append(matches, mk1v1(7, 6*time.Hour, 3, "Gamma", 2, "Beta"))
	after := eng.RateMode(Match1v1, matches, t0.Add(7*time.Hour), false)
	byName := make(map[string]StandingRow, len(after.Individual))
	for _, r := range after.Individual {
		byName[r.Name] = r
	}
	if b := byName["Beta"]; b.Provisional || b.RangeLow == nil || b.RangeHigh == nil || *b.RangeHigh <= *b.RangeLow {
		t.Errorf("calibrated Beta (5 credits vs uncalibrated opponents) = %+v, want non-nil band", b)
	}
	if g := byName["Gamma"]; g.RangeSealedNow == nil || len(g.RangeDependsOn) != 0 {
		t.Errorf("Gamma (only faced calibrated Beta with uncalibrated dependencies) = %+v, want seal-now band and empty RangeDependsOn", g)
	}
}

func TestBatchCalibrationDampedAndOrderIndependent(t *testing.T) {
	eng := NewRatingEngine()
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

	// Order 1: Alpha beats Beta in G1, loses G2, wins G3 & G4 (3-1), plus Alpha vs Delta (G7, G8) & Alpha vs Gamma (G9);
	// Beta vs Gamma (G5, G6) and Beta vs Delta (G10) give both Alpha & Beta >= 3 opponents and 5 calibration credits.
	order1 := []FinishedMatch{
		makeGame(1, 0, 1, "Alpha", 2, "Beta"),
		makeGame(2, 10*time.Minute, 2, "Beta", 1, "Alpha"),
		makeGame(3, 8*time.Hour, 1, "Alpha", 2, "Beta"),
		makeGame(4, 48*time.Hour, 1, "Alpha", 2, "Beta"),
		makeGame(5, 70*time.Hour, 3, "Gamma", 2, "Beta"),
		makeGame(6, 71*time.Hour, 2, "Beta", 3, "Gamma"),
		makeGame(7, 74*time.Hour, 1, "Alpha", 4, "Delta"),
		makeGame(8, 75*time.Hour, 1, "Alpha", 4, "Delta"),
		makeGame(9, 76*time.Hour, 1, "Alpha", 3, "Gamma"),
		makeGame(10, 77*time.Hour, 4, "Delta", 2, "Beta"),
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
		makeGame(8, 75*time.Hour, 1, "Alpha", 4, "Delta"),
		makeGame(9, 76*time.Hour, 1, "Alpha", 3, "Gamma"),
		makeGame(10, 77*time.Hour, 4, "Delta", 2, "Beta"),
	}

	now := t0.Add(78 * time.Hour)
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

	// 1. Damped convergence avoids cobweb overshoot: 6-1 Alpha is well above 2-5 Beta (>120 raw gap).
	if m1["Alpha"].Rating < 1600 {
		t.Errorf("Alpha (6-1) rating = %.1f, want >= 1600", m1["Alpha"].Rating)
	}
	if gap := m1["Alpha"].Rating - m1["Beta"].Rating; gap < 120 {
		t.Errorf("Alpha - Beta gap = %.1f (%.1f vs %.1f), want >= 120", gap, m1["Alpha"].Rating, m1["Beta"].Rating)
	}

	// 2. Order-independent calibration: W-L-W-W and W-W-W-L yield identical ratings for Alpha & Beta.
	if m1["Alpha"].Rating != m2["Alpha"].Rating || m1["Beta"].Rating != m2["Beta"].Rating {
		t.Errorf("order-dependent calibration: order1=(%.1f, %.1f), order2=(%.1f, %.1f)",
			m1["Alpha"].Rating, m1["Beta"].Rating, m2["Alpha"].Rating, m2["Beta"].Rating)
	}

	// 3. Additive batch deltas: Alpha's 3 wins vs Beta have identical delta and all 7 batch games sum to Rating - 1500.
	d1 := out1.MatchDeltas[MatchPlayerKey{MatchID: 1, PlayerID: 1}].Delta
	d2 := out1.MatchDeltas[MatchPlayerKey{MatchID: 2, PlayerID: 1}].Delta
	d3 := out1.MatchDeltas[MatchPlayerKey{MatchID: 3, PlayerID: 1}].Delta
	d4 := out1.MatchDeltas[MatchPlayerKey{MatchID: 4, PlayerID: 1}].Delta
	d7 := out1.MatchDeltas[MatchPlayerKey{MatchID: 7, PlayerID: 1}].Delta
	d8 := out1.MatchDeltas[MatchPlayerKey{MatchID: 8, PlayerID: 1}].Delta
	d9 := out1.MatchDeltas[MatchPlayerKey{MatchID: 9, PlayerID: 1}].Delta
	if d1 != d3 || d1 != d4 {
		t.Errorf("Alpha wins vs Beta deltas = (%.1f, %.1f, %.1f), want identical batch contributions", d1, d3, d4)
	}
	sumDelta := d1 + d2 + d3 + d4 + d7 + d8 + d9
	wantSum := m1["Alpha"].Rating - 1500.0
	if diff := sumDelta - wantSum; diff < -0.5 || diff > 0.5 {
		t.Errorf("sum of Alpha calibration deltas = %.1f, want %.1f (Rating - 1500)", sumDelta, wantSum)
	}

	// 4. Both calibrated players faced uncalibrated opponents (Gamma, Delta) -> both have non-empty Rating Bands.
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

func TestTrueSealFreezesPreSealRatingsAndDeltas(t *testing.T) {
	base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	sealAt := base.Add(14 * 24 * time.Hour)
	s1, s2 := 1, 2
	mk1v1 := func(id int64, at time.Time, wID int64, wName string, lID int64, lName string) FinishedMatch {
		return FinishedMatch{
			MatchID:    id,
			Mode:       Match1v1,
			FinishedAt: at,
			Players: []FinishedPlayer{
				{PlayerID: wID, Name: wName, Result: "finished", Standing: &s1},
				{PlayerID: lID, Name: lName, Result: "finished", Standing: &s2},
			},
		}
	}

	// Pre-seal: Alice plays 5 games (3-2 vs Bob/Cara), Bob plays 2 games (uncalibrated before seal).
	preSeal := []FinishedMatch{
		mk1v1(1, base.Add(1*time.Hour), 1, "Alice", 2, "Bob"),
		mk1v1(2, base.Add(2*time.Hour), 1, "Alice", 2, "Bob"),
		mk1v1(3, base.Add(3*time.Hour), 1, "Alice", 3, "Cara"),
		mk1v1(4, base.Add(4*time.Hour), 3, "Cara", 1, "Alice"),
		mk1v1(5, base.Add(5*time.Hour), 3, "Cara", 1, "Alice"),
	}
	eng := NewRatingEngine()
	asOf := sealAt.Add(5 * time.Hour)
	atSeal := eng.RateModeAtSeal(Match1v1, preSeal, asOf, sealAt)

	// Post-seal: Bob plays 4 more games against Cara (reaching 6 games total) and wins them all.
	withPost := append(slices.Clone(preSeal),
		mk1v1(6, sealAt.Add(1*time.Hour), 2, "Bob", 3, "Cara"),
		mk1v1(7, sealAt.Add(2*time.Hour), 2, "Bob", 3, "Cara"),
		mk1v1(8, sealAt.Add(3*time.Hour), 2, "Bob", 3, "Cara"),
		mk1v1(9, sealAt.Add(4*time.Hour), 2, "Bob", 3, "Cara"),
	)
	afterPost := eng.RateModeAtSeal(Match1v1, withPost, asOf, sealAt)

	// Alice did not play after sealAt, so her rating and every pre-seal match delta must stay frozen.
	findRow := func(rows []StandingRow, id int64) StandingRow {
		for _, r := range rows {
			if r.PlayerID == id {
				return r
			}
		}
		t.Fatalf("player %d not found", id)
		return StandingRow{}
	}
	aliceSeal := findRow(atSeal.Individual, 1)
	alicePost := findRow(afterPost.Individual, 1)
	if alicePost.Rating != aliceSeal.Rating || alicePost.ConservativeRating != aliceSeal.ConservativeRating {
		t.Errorf("Alice shifted after true seal: got (%v, cons %v), want (%v, cons %v)",
			alicePost.Rating, alicePost.ConservativeRating, aliceSeal.Rating, aliceSeal.ConservativeRating)
	}
	for _, id := range []int64{1, 2, 3, 4, 5} {
		k := MatchPlayerKey{MatchID: id, PlayerID: 1}
		if afterPost.MatchDeltas[k] != atSeal.MatchDeltas[k] {
			t.Errorf("pre-seal delta for match %d shifted: got %+v, want %+v", id, afterPost.MatchDeltas[k], atSeal.MatchDeltas[k])
		}
	}
}

func Test2v2ExpectedResultCountsTeammateRating(t *testing.T) {
	// Alice (1500) paired with a strong teammate (1800) vs a 1650-avg opponent team has an even 50/50
	// team matchup (team avg 1650 vs 1650), so winning yields a noticeably smaller gain than if Alice
	// were paired with a weak teammate (1200, team avg 1350 vs 1650).
	base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	runWithMate := func(mateRating float64) float64 {
		alice := &ratingState{id: 1, name: "Alice", rating: 1500, rd: 150, vol: 0.06, hasRD: true, games: 5}
		mate := &ratingState{id: 2, name: "Mate", rating: mateRating, rd: 150, vol: 0.06, hasRD: true, games: 5}
		opp1 := &ratingState{id: 3, name: "Opp1", rating: 1650, rd: 150, vol: 0.06, hasRD: true, games: 5}
		opp2 := &ratingState{id: 4, name: "Opp2", rating: 1650, rd: 150, vol: 0.06, hasRD: true, games: 5}
		pass := passResult{
			indiv:  map[int64]*ratingState{1: alice, 2: mate, 3: opp1, 4: opp2},
			pairs:  map[pairKey]*ratingState{},
			deltas: map[MatchPlayerKey]MatchDelta{},
		}
		s1, s2, s3, s4 := 200, 190, 150, 140
		m := FinishedMatch{
			MatchID:    10,
			Mode:       Match2v2,
			FinishedAt: base,
			Players: []FinishedPlayer{
				{PlayerID: 1, Name: "Alice", Team: 1, Result: "finished", Score: &s1},
				{PlayerID: 2, Name: "Mate", Team: 1, Result: "finished", Score: &s2},
				{PlayerID: 3, Name: "Opp1", Team: 2, Result: "finished", Score: &s3},
				{PlayerID: 4, Name: "Opp2", Team: 2, Result: "finished", Score: &s4},
			},
		}
		applyForwardMatches(&pass, []FinishedMatch{m}, updateGlicko2, MaxInactivityTier, CalibrationThreshold, CalibrationMaxPerOpponent)
		return alice.rating - 1500
	}

	gainWithStrongMate := runWithMate(1800)
	gainWithWeakMate := runWithMate(1200)
	if !(gainWithWeakMate > gainWithStrongMate+10) {
		t.Errorf("2v2 expected score should use team average: gainWithWeakMate = %.2f, gainWithStrongMate = %.2f",
			gainWithWeakMate, gainWithStrongMate)
	}
}

func TestOpponentVarietyCalibration(t *testing.T) {
	base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	s1, s2, s3, s4 := 1, 2, 3, 4
	mk1v1 := func(id int64, wID int64, wName string, lID int64, lName string) FinishedMatch {
		return FinishedMatch{
			MatchID:    id,
			Mode:       Match1v1,
			FinishedAt: base.Add(time.Duration(id) * 30 * time.Minute),
			Players: []FinishedPlayer{
				{PlayerID: wID, Name: wName, Result: "finished", Standing: &s1, Score: intPtr(190)},
				{PlayerID: lID, Name: lName, Result: "finished", Standing: &s2, Score: intPtr(150)},
			},
		}
	}
	findRow := func(out SeasonStandings, id int64) StandingRow {
		t.Helper()
		for _, r := range out.Individual {
			if r.PlayerID == id {
				return r
			}
		}
		t.Fatalf("player %d not found", id)
		return StandingRow{}
	}

	eng := NewRatingEngine()
	now := base.Add(24 * time.Hour)

	tests := []struct {
		name      string
		mode      MatchMode
		matches   []FinishedMatch
		playerID  int64
		wantProv  bool
		wantCreds int
		wantOpps  int
		wantMax   int
	}{
		{
			name: "1v1 5 games vs 1 opponent stays provisional",
			mode: Match1v1,
			matches: []FinishedMatch{
				mk1v1(1, 1, "Alice", 2, "Bob"),
				mk1v1(2, 1, "Alice", 2, "Bob"),
				mk1v1(3, 1, "Alice", 2, "Bob"),
				mk1v1(4, 2, "Bob", 1, "Alice"),
				mk1v1(5, 1, "Alice", 2, "Bob"),
			},
			playerID:  1,
			wantProv:  true,
			wantCreds: 2,
			wantOpps:  1,
			wantMax:   2,
		},
		{
			name: "1v1 5 games across 3 opponents calibrates",
			mode: Match1v1,
			matches: []FinishedMatch{
				mk1v1(1, 1, "Alice", 2, "Bob"),
				mk1v1(2, 1, "Alice", 2, "Bob"),
				mk1v1(3, 1, "Alice", 3, "Cara"),
				mk1v1(4, 3, "Cara", 1, "Alice"),
				mk1v1(5, 1, "Alice", 4, "Dan"),
			},
			playerID:  1,
			wantProv:  false,
			wantCreds: 5,
			wantOpps:  3,
			wantMax:   2,
		},
		{
			name: "1v1 6 games across 2 opponents stays provisional",
			mode: Match1v1,
			matches: []FinishedMatch{
				mk1v1(1, 1, "Alice", 2, "Bob"),
				mk1v1(2, 1, "Alice", 2, "Bob"),
				mk1v1(3, 1, "Alice", 2, "Bob"),
				mk1v1(4, 1, "Alice", 2, "Bob"),
				mk1v1(5, 1, "Alice", 3, "Cara"),
				mk1v1(6, 3, "Cara", 1, "Alice"),
			},
			playerID:  1,
			wantProv:  true,
			wantCreds: 4,
			wantOpps:  2,
			wantMax:   2,
		},
		{
			name: "overall stays provisional when neither 1v1 nor 3p is calibrated",
			mode: MatchOverall,
			matches: []FinishedMatch{
				mk1v1(1, 1, "Alice", 2, "Bob"),
				mk1v1(2, 1, "Alice", 2, "Bob"),
				mk1v1(3, 1, "Alice", 2, "Bob"),
				{
					MatchID:    4,
					Mode:       Match3p,
					FinishedAt: base.Add(4 * time.Hour),
					Players: []FinishedPlayer{
						{PlayerID: 1, Name: "Alice", Result: "finished", Standing: &s1, Score: intPtr(200)},
						{PlayerID: 3, Name: "Cara", Result: "finished", Standing: &s2, Score: intPtr(160)},
						{PlayerID: 4, Name: "Dan", Result: "finished", Standing: &s3, Score: intPtr(130)},
					},
				},
			},
			playerID:  1,
			wantProv:  true,
			wantCreds: 2,
			wantOpps:  1,
			wantMax:   2,
		},
		{
			name: "3p calibrates on 4 games vs same opponents",
			mode: Match3p,
			matches: func() []FinishedMatch {
				var ms []FinishedMatch
				for i := int64(1); i <= 4; i++ {
					ms = append(ms, FinishedMatch{
						MatchID:    i,
						Mode:       Match3p,
						FinishedAt: base.Add(time.Duration(i) * time.Hour),
						Players: []FinishedPlayer{
							{PlayerID: 1, Name: "Alice", Result: "finished", Standing: &s1, Score: intPtr(200)},
							{PlayerID: 2, Name: "Bob", Result: "finished", Standing: &s2, Score: intPtr(160)},
							{PlayerID: 3, Name: "Cara", Result: "finished", Standing: &s3, Score: intPtr(130)},
						},
					})
				}
				return ms
			}(),
			playerID:  1,
			wantProv:  false,
			wantCreds: 4,
			wantOpps:  2,
			wantMax:   0,
		},
		{
			name: "4p calibrates on 3 games vs same opponents",
			mode: Match4p,
			matches: func() []FinishedMatch {
				var ms []FinishedMatch
				for i := int64(1); i <= 3; i++ {
					ms = append(ms, FinishedMatch{
						MatchID:    i,
						Mode:       Match4p,
						FinishedAt: base.Add(time.Duration(i) * time.Hour),
						Players: []FinishedPlayer{
							{PlayerID: 1, Name: "Alice", Result: "finished", Standing: &s1, Score: intPtr(200)},
							{PlayerID: 2, Name: "Bob", Result: "finished", Standing: &s2, Score: intPtr(170)},
							{PlayerID: 3, Name: "Cara", Result: "finished", Standing: &s3, Score: intPtr(150)},
							{PlayerID: 4, Name: "Dan", Result: "finished", Standing: &s4, Score: intPtr(120)},
						},
					})
				}
				return ms
			}(),
			playerID:  1,
			wantProv:  false,
			wantCreds: 3,
			wantOpps:  3,
			wantMax:   0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := eng.RateMode(tt.mode, tt.matches, now, false)
			if out.CalibrationMaxPerOpponent != tt.wantMax {
				t.Errorf("CalibrationMaxPerOpponent = %d, want %d", out.CalibrationMaxPerOpponent, tt.wantMax)
			}
			row := findRow(out, tt.playerID)
			if row.Provisional != tt.wantProv {
				t.Errorf("Provisional = %v, want %v", row.Provisional, tt.wantProv)
			}
			if row.CalibrationGames != tt.wantCreds {
				t.Errorf("CalibrationGames = %d, want %d", row.CalibrationGames, tt.wantCreds)
			}
			if row.CalibrationOpponents != tt.wantOpps {
				t.Errorf("CalibrationOpponents = %d, want %d", row.CalibrationOpponents, tt.wantOpps)
			}
			if tt.wantProv && row.Rank != 0 {
				t.Errorf("provisional Rank = %d, want 0", row.Rank)
			}
		})
	}
}

func TestGraduating7thGameKeepsAll7InCalibrationBatch(t *testing.T) {
	base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	s1, s2 := 1, 2
	mk1v1 := func(id int64, wID int64, wName string, lID int64, lName string) FinishedMatch {
		return FinishedMatch{
			MatchID:    id,
			Mode:       Match1v1,
			FinishedAt: base.Add(time.Duration(id) * 30 * time.Minute),
			Players: []FinishedPlayer{
				{PlayerID: wID, Name: wName, Result: "finished", Standing: &s1, Score: intPtr(190)},
				{PlayerID: lID, Name: lName, Result: "finished", Standing: &s2, Score: intPtr(150)},
			},
		}
	}
	matches := []FinishedMatch{
		mk1v1(1, 1, "Alice", 2, "Bob"),
		mk1v1(2, 1, "Alice", 2, "Bob"),
		mk1v1(3, 1, "Alice", 2, "Bob"),
		mk1v1(4, 1, "Alice", 2, "Bob"),
		mk1v1(5, 1, "Alice", 3, "Cara"),
		mk1v1(6, 3, "Cara", 1, "Alice"),
		mk1v1(7, 1, "Alice", 4, "Dan"),
	}
	out := NewRatingEngine().RateMode(Match1v1, matches, base.Add(10*time.Hour), false)
	var alice StandingRow
	for _, r := range out.Individual {
		if r.PlayerID == 1 {
			alice = r
		}
	}
	if alice.Provisional || alice.CalibrationGames != 5 || alice.CalibrationOpponents != 3 {
		t.Fatalf("Alice = %+v, want calibrated (5 credits, 3 opps)", alice)
	}
	var sum float64
	for id := int64(1); id <= 7; id++ {
		sum += out.MatchDeltas[MatchPlayerKey{MatchID: id, PlayerID: 1}].Delta
	}
	want := alice.Rating - 1500.0
	if diff := sum - want; diff < -0.5 || diff > 0.5 {
		t.Errorf("sum of Alice's 7 batch deltas = %.1f, want %.1f (Rating - 1500)", sum, want)
	}
}

func Test2v2OpponentPairCalibrationCap(t *testing.T) {
	base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	mk2v2 := func(id int64, o1, o2 int64, n1, n2 string) FinishedMatch {
		return FinishedMatch{
			MatchID:    id,
			Mode:       Match2v2,
			FinishedAt: base.Add(time.Duration(id) * time.Hour),
			Players: []FinishedPlayer{
				{PlayerID: 1, Name: "A1", Team: 1, IsFixedPair: true, Result: "finished", Score: intPtr(200)},
				{PlayerID: 2, Name: "A2", Team: 1, IsFixedPair: true, Result: "finished", Score: intPtr(190)},
				{PlayerID: o1, Name: n1, Team: 2, IsFixedPair: true, Result: "finished", Score: intPtr(150)},
				{PlayerID: o2, Name: n2, Team: 2, IsFixedPair: true, Result: "finished", Score: intPtr(140)},
			},
		}
	}
	// 5 games against the exact same opposing pair (B1, B2) -> capped at 2 credits for both individuals and fixed pair.
	matches := []FinishedMatch{
		mk2v2(1, 3, 4, "B1", "B2"),
		mk2v2(2, 3, 4, "B1", "B2"),
		mk2v2(3, 3, 4, "B1", "B2"),
		mk2v2(4, 3, 4, "B1", "B2"),
		mk2v2(5, 3, 4, "B1", "B2"),
	}
	eng := NewRatingEngine()
	out := eng.RateMode(Match2v2, matches, base.Add(10*time.Hour), false)
	for _, r := range out.Individual {
		if !r.Provisional || r.CalibrationGames != 2 || r.CalibrationOpponents != 1 {
			t.Errorf("individual %s = %+v, want provisional 2/5 across 1 opposing pair", r.Name, r)
		}
	}
	for _, p := range out.Pairs {
		if !p.Provisional || p.CalibrationGames != 2 || p.CalibrationOpponents != 1 {
			t.Errorf("pair %s+%s = %+v, want provisional 2/5 across 1 opposing pair", p.PlayerA, p.PlayerB, p)
		}
	}

	// Add 2 games vs (C1, C2) and 1 game vs (D1, D2) -> pair (A1, A2) and its players calibrate (5 credits, 3 opposing pairs).
	matches = append(matches,
		mk2v2(6, 5, 6, "C1", "C2"),
		mk2v2(7, 5, 6, "C1", "C2"),
		mk2v2(8, 7, 8, "D1", "D2"),
	)
	after := eng.RateMode(Match2v2, matches, base.Add(12*time.Hour), false)
	foundPair := false
	for _, p := range after.Pairs {
		if p.PlayerA == "A1" && p.PlayerB == "A2" {
			foundPair = true
			if p.Provisional || p.CalibrationGames != 5 || p.CalibrationOpponents != 3 {
				t.Errorf("pair A1+A2 = %+v, want calibrated 5/5 across 3 opposing pairs", p)
			}
		}
	}
	if !foundPair {
		t.Fatal("pair A1+A2 not found")
	}
}

func TestSeasonSealFinalizesRepeated1v1OpponentPriors(t *testing.T) {
	base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	sealAt := base.Add(14 * 24 * time.Hour)
	s1, s2 := 1, 2
	var matches []FinishedMatch
	for i := int64(1); i <= 5; i++ {
		matches = append(matches, FinishedMatch{
			MatchID:    i,
			Mode:       Match1v1,
			FinishedAt: base.Add(time.Duration(i) * time.Hour),
			Players: []FinishedPlayer{
				{PlayerID: 1, Name: "Alice", Result: "finished", Standing: &s1, Score: intPtr(190)},
				{PlayerID: 2, Name: "Bob", Result: "finished", Standing: &s2, Score: intPtr(150)},
			},
		})
	}
	sealed := NewRatingEngine().RateModeAtSeal(Match1v1, matches, sealAt, sealAt)
	for _, r := range sealed.Individual {
		if r.RangeLow != nil || r.RangeHigh != nil {
			t.Errorf("%s range after seal = (%v, %v), want nil", r.Name, r.RangeLow, r.RangeHigh)
		}
	}
	for id := int64(1); id <= 5; id++ {
		if sealed.MatchDeltas[MatchPlayerKey{MatchID: id, PlayerID: 1}].Provisional {
			t.Errorf("match %d delta should be finalized after seal", id)
		}
	}
}

func TestSymmetric4pRoundRobinStaysCenteredAt1500(t *testing.T) {
	base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	pl := func(id int64, st int) FinishedPlayer {
		s := st
		return FinishedPlayer{PlayerID: id, Name: "P" + string(rune('0'+id)), Result: "finished", Standing: &s}
	}
	rot := [][4]int64{
		{1, 2, 3, 4}, {2, 3, 4, 5}, {3, 4, 5, 6}, {4, 5, 6, 1}, {5, 6, 1, 2}, {6, 1, 2, 3},
	}
	var matches []FinishedMatch
	for i, r := range rot {
		matches = append(matches, FinishedMatch{
			MatchID: int64(i + 1), Mode: Match4p, FinishedAt: base.Add(time.Duration(i) * time.Hour),
			Players: []FinishedPlayer{pl(r[0], 1), pl(r[1], 2), pl(r[2], 3), pl(r[3], 4)},
		})
	}
	out := NewRatingEngine().RateMode(Match4p, matches, base.Add(12*time.Hour), false)
	if !out.Settled {
		t.Fatal("symmetric 4p round-robin did not settle")
	}
	for _, r := range out.Individual {
		if r.Rating < 1100.0 || r.Rating > 1900.0 {
			t.Errorf("%s rating = %.1f, want well-behaved (1100, 1900) without collapse", r.Name, r.Rating)
		}
		if r.RD == nil || *r.RD > 150.0 {
			t.Errorf("%s RD = %v, want <= 150.0 without volatility blowup", r.Name, r.RD)
		}
	}
}

func TestIndependentStreamsOverallRating(t *testing.T) {
	base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	now := base.Add(48 * time.Hour)
	pl := func(id int64, name string, standing int) FinishedPlayer {
		s := standing
		return FinishedPlayer{PlayerID: id, Name: name, Result: "finished", Standing: &s}
	}
	findRow := func(out SeasonStandings, id int64) StandingRow {
		t.Helper()
		for _, r := range out.Individual {
			if r.PlayerID == id {
				return r
			}
		}
		t.Fatalf("player %d not found", id)
		return StandingRow{}
	}
	eng := NewRatingEngine()

	// 1. 1v1-only player: Overall matches 1v1 verbatim with 0 ModeBonus and ModePrimary="1v1".
	duels := []FinishedMatch{
		{MatchID: 1, Mode: Match1v1, FinishedAt: base, Players: []FinishedPlayer{pl(1, "A", 1), pl(2, "B", 2)}},
		{MatchID: 2, Mode: Match1v1, FinishedAt: base.Add(time.Hour), Players: []FinishedPlayer{pl(1, "A", 1), pl(2, "B", 2)}},
		{MatchID: 3, Mode: Match1v1, FinishedAt: base.Add(2 * time.Hour), Players: []FinishedPlayer{pl(1, "A", 1), pl(3, "C", 2)}},
		{MatchID: 4, Mode: Match1v1, FinishedAt: base.Add(3 * time.Hour), Players: []FinishedPlayer{pl(1, "A", 1), pl(3, "C", 2)}},
		{MatchID: 5, Mode: Match1v1, FinishedAt: base.Add(4 * time.Hour), Players: []FinishedPlayer{pl(1, "A", 1), pl(4, "D", 2)}},
	}
	s1 := eng.RateMode(Match1v1, duels, now, false)
	ov1 := eng.RateMode(MatchOverall, duels, now, false)
	a1 := findRow(s1, 1)
	aOv1 := findRow(ov1, 1)
	if aOv1.ConservativeRating != a1.ConservativeRating || aOv1.ModeBonus != 0 || aOv1.ModePrimary == nil || *aOv1.ModePrimary != "1v1" {
		t.Fatalf("1v1-only overall = %+v, want exact 1v1 cons %.1f, bonus 0, primary 1v1", aOv1, a1.ConservativeRating)
	}
	if a1.ModePrimary != nil || a1.ModeBonus != 0 {
		t.Errorf("per-mode 1v1 row should leave ModePrimary nil and ModeBonus 0, got %+v", a1)
	}

	// 2. Adding a 3p last-place loss leaves 1v1 untouched and gently trims Overall (~5 pts, never 100).
	with3pLoss := append(slices.Clone(duels),
		FinishedMatch{MatchID: 10, Mode: Match3p, FinishedAt: base.Add(5 * time.Hour), Players: []FinishedPlayer{pl(2, "B", 1), pl(3, "C", 2), pl(1, "A", 3)}},
	)
	ovAfter := eng.RateMode(MatchOverall, with3pLoss, now, false)
	aOvAfter := findRow(ovAfter, 1)
	if aOvAfter.Mode1v1Score == nil || *aOvAfter.Mode1v1Score != a1.ConservativeRating {
		t.Errorf("1v1 score inside Overall shifted after 3p loss: %.1f -> %v", a1.ConservativeRating, aOvAfter.Mode1v1Score)
	}
	drop := aOv1.ConservativeRating - aOvAfter.ConservativeRating
	if drop <= 0 || drop >= 15 {
		t.Errorf("Overall drop after 1 lost 3p game = %.1f (%.1f -> %.1f), want gentle (0, 15)", drop, aOv1.ConservativeRating, aOvAfter.ConservativeRating)
	}

	// 3. Calibrating in 3p alone (4 games) calibrates the player on Overall with 0 1v1 games.
	only3p := []FinishedMatch{
		{MatchID: 20, Mode: Match3p, FinishedAt: base, Players: []FinishedPlayer{pl(10, "T1", 1), pl(11, "T2", 2), pl(12, "T3", 3)}},
		{MatchID: 21, Mode: Match3p, FinishedAt: base.Add(time.Hour), Players: []FinishedPlayer{pl(10, "T1", 1), pl(11, "T2", 2), pl(12, "T3", 3)}},
		{MatchID: 22, Mode: Match3p, FinishedAt: base.Add(2 * time.Hour), Players: []FinishedPlayer{pl(10, "T1", 1), pl(11, "T2", 2), pl(12, "T3", 3)}},
		{MatchID: 23, Mode: Match3p, FinishedAt: base.Add(3 * time.Hour), Players: []FinishedPlayer{pl(10, "T1", 1), pl(11, "T2", 2), pl(12, "T3", 3)}},
	}
	ov3 := eng.RateMode(MatchOverall, only3p, now, false)
	t1 := findRow(ov3, 10)
	if t1.Provisional || t1.Rank != 1 || t1.ModePrimary == nil || *t1.ModePrimary != "3p" {
		t.Errorf("3p-only calibrated player on Overall = %+v, want ranked #1 primary 3p", t1)
	}

	// 4. Shared Overall inactivity: playing 1v1 after 3 idle weeks reduces Overall inactivity tier from 3 -> 2 (55, not 120).
	later := base.Add(22 * 24 * time.Hour)
	mixed := append(slices.Clone(only3p),
		FinishedMatch{MatchID: 30, Mode: Match1v1, FinishedAt: later.Add(-time.Hour), Players: []FinishedPlayer{pl(10, "T1", 1), pl(11, "T2", 2)}},
	)
	ovLater := eng.RateMode(MatchOverall, mixed, later, false)
	if row := findRow(ovLater, 10); row.InactivityTier != 2 || row.InactivityPenalty != 55 {
		t.Errorf("Overall inactivity after 1 comeback 1v1 = tier %d penalty %v, want 2/55", row.InactivityTier, row.InactivityPenalty)
	}
}

func TestPlacementCountsFor3pAnd4p(t *testing.T) {
	base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	now := base.Add(24 * time.Hour)
	pl := func(id int64, name, result string, standing int) FinishedPlayer {
		s := standing
		return FinishedPlayer{PlayerID: id, Name: name, Result: result, Standing: &s}
	}
	findRow := func(out SeasonStandings, id int64) StandingRow {
		t.Helper()
		for _, r := range out.Individual {
			if r.PlayerID == id {
				return r
			}
		}
		t.Fatalf("player %d not found", id)
		return StandingRow{}
	}

	tests := []struct {
		name    string
		mode    MatchMode
		matches []FinishedMatch
		want    map[int64][]int
	}{
		{
			name: "3p tracks 1st 2nd 3rd including ties and timeouts",
			mode: Match3p,
			matches: []FinishedMatch{
				{MatchID: 1, Mode: Match3p, FinishedAt: base, Players: []FinishedPlayer{pl(1, "A", "finished", 1), pl(2, "B", "finished", 1), pl(3, "C", "finished", 3)}},
				{MatchID: 2, Mode: Match3p, FinishedAt: base.Add(time.Hour), Players: []FinishedPlayer{pl(2, "B", "finished", 1), pl(1, "A", "timed_out", 2), pl(3, "C", "finished", 3)}},
			},
			want: map[int64][]int{
				1: {1, 0, 1},
				2: {2, 0, 0},
				3: {0, 1, 1},
			},
		},
		{
			name: "4p tracks 1st 2nd 3rd 4th",
			mode: Match4p,
			matches: []FinishedMatch{
				{MatchID: 1, Mode: Match4p, FinishedAt: base, Players: []FinishedPlayer{pl(1, "A", "finished", 1), pl(2, "B", "finished", 2), pl(3, "C", "finished", 3), pl(4, "D", "finished", 4)}},
				{MatchID: 2, Mode: Match4p, FinishedAt: base.Add(time.Hour), Players: []FinishedPlayer{pl(4, "D", "finished", 1), pl(1, "A", "finished", 2), pl(2, "B", "finished", 3), pl(3, "C", "finished", 4)}},
			},
			want: map[int64][]int{
				1: {1, 1, 0, 0},
				2: {0, 1, 1, 0},
				3: {0, 0, 1, 1},
				4: {1, 0, 0, 1},
			},
		},
		{
			name: "1v1 leaves placements nil",
			mode: Match1v1,
			matches: []FinishedMatch{
				{MatchID: 1, Mode: Match1v1, FinishedAt: base, Players: []FinishedPlayer{pl(1, "A", "finished", 1), pl(2, "B", "finished", 2)}},
			},
			want: map[int64][]int{1: nil, 2: nil},
		},
		{
			name: "overall leaves placements nil",
			mode: MatchOverall,
			matches: []FinishedMatch{
				{MatchID: 1, Mode: Match3p, FinishedAt: base, Players: []FinishedPlayer{pl(1, "A", "finished", 1), pl(2, "B", "finished", 2), pl(3, "C", "finished", 3)}},
			},
			want: map[int64][]int{1: nil, 2: nil, 3: nil},
		},
	}

	eng := NewRatingEngine()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := eng.RateMode(tt.mode, tt.matches, now, false)
			for id, want := range tt.want {
				got := findRow(out, id).Placements
				if !slices.Equal(got, want) {
					t.Errorf("player %d Placements = %v, want %v", id, got, want)
				}
			}
		})
	}
}

func TestRangeDependsOn(t *testing.T) {
	base := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	now := base.Add(24 * time.Hour)
	pl := func(id int64, name string, standing int) FinishedPlayer {
		st := standing
		return FinishedPlayer{PlayerID: id, Name: name, Result: "finished", Standing: &st}
	}
	duel := func(id int64, aID int64, aName string, bID int64, bName string, aWon bool) FinishedMatch {
		aSt, bSt := 1, 2
		if !aWon {
			aSt, bSt = 2, 1
		}
		return FinishedMatch{
			MatchID:    id,
			Mode:       Match1v1,
			FinishedAt: base.Add(time.Duration(id) * time.Minute),
			Players:    []FinishedPlayer{pl(aID, aName, aSt), pl(bID, bName, bSt)},
		}
	}
	match3p := func(id int64, ids [3]int64, names [3]string) FinishedMatch {
		return FinishedMatch{
			MatchID:    id,
			Mode:       Match3p,
			FinishedAt: base.Add(time.Duration(id) * time.Minute),
			Players:    []FinishedPlayer{pl(ids[0], names[0], 1), pl(ids[1], names[1], 2), pl(ids[2], names[2], 3)},
		}
	}
	findRow := func(out SeasonStandings, id int64) StandingRow {
		t.Helper()
		for _, r := range out.Individual {
			if r.PlayerID == id {
				return r
			}
		}
		t.Fatalf("player %d missing from standings", id)
		return StandingRow{}
	}

	coreMatches := []FinishedMatch{}
	mid := int64(1)
	coreIDs := []int64{10, 11, 12, 13, 14}
	coreNames := []string{"Alpha", "Beta", "Gamma", "Delta", "Epsilon"}
	for i := 0; i < len(coreIDs); i++ {
		for j := i + 1; j < len(coreIDs); j++ {
			coreMatches = append(coreMatches, duel(mid, coreIDs[i], coreNames[i], coreIDs[j], coreNames[j], (i+j)%2 == 0))
			mid++
			coreMatches = append(coreMatches, duel(mid, coreIDs[i], coreNames[i], coreIDs[j], coreNames[j], (i+j)%2 == 1))
			mid++
		}
	}

	matches1v1 := append([]FinishedMatch{}, coreMatches...)
	matches1v1 = append(matches1v1,
		duel(mid, 10, "Alpha", 20, "Zeta", true),
		duel(mid+1, 11, "Beta", 20, "Zeta", true),
		duel(mid+2, 10, "Alpha", 21, "cob", true),
	)
	mid += 3

	eng := NewRatingEngine()

	t.Run("1v1 lists uncalibrated opponents sorted case-insensitively with capped=true", func(t *testing.T) {
		out := eng.RateMode(Match1v1, matches1v1, now, false)
		alpha := findRow(out, 10)
		wantAlpha := []BandDependency{
			{Player: "cob", CalibrationGames: 1, CalibrationTarget: CalibrationThreshold, Capped: true},
			{Player: "Zeta", CalibrationGames: 2, CalibrationTarget: CalibrationThreshold, Capped: true},
		}
		if !slices.Equal(alpha.RangeDependsOn, wantAlpha) {
			t.Errorf("Alpha RangeDependsOn = %+v, want %+v", alpha.RangeDependsOn, wantAlpha)
		}
		beta := findRow(out, 11)
		wantBeta := []BandDependency{
			{Player: "Zeta", CalibrationGames: 2, CalibrationTarget: CalibrationThreshold, Capped: true},
		}
		if !slices.Equal(beta.RangeDependsOn, wantBeta) {
			t.Errorf("Beta RangeDependsOn = %+v, want %+v", beta.RangeDependsOn, wantBeta)
		}
		gamma := findRow(out, 12)
		if len(gamma.RangeDependsOn) != 0 {
			t.Errorf("Gamma RangeDependsOn = %+v, want empty", gamma.RangeDependsOn)
		}
	})

	t.Run("sealed standings clear RangeDependsOn", func(t *testing.T) {
		sealAt := base.Add(2 * time.Hour)
		out := eng.RateModeAtSeal(Match1v1, matches1v1, sealAt.Add(time.Minute), sealAt)
		for _, r := range out.Individual {
			if len(r.RangeDependsOn) != 0 {
				t.Errorf("%s sealed RangeDependsOn = %+v, want empty", r.Name, r.RangeDependsOn)
			}
		}
	})

	t.Run("3p marks dependencies uncapped", func(t *testing.T) {
		matches3p := []FinishedMatch{
			match3p(1, [3]int64{10, 11, 12}, [3]string{"Alpha", "Beta", "Gamma"}),
			match3p(2, [3]int64{10, 11, 12}, [3]string{"Alpha", "Beta", "Gamma"}),
			match3p(3, [3]int64{10, 11, 12}, [3]string{"Alpha", "Beta", "Gamma"}),
			match3p(4, [3]int64{10, 11, 12}, [3]string{"Alpha", "Beta", "Gamma"}),
			match3p(5, [3]int64{10, 11, 20}, [3]string{"Alpha", "Beta", "Zeta"}),
		}
		out := eng.RateMode(Match3p, matches3p, now, false)
		alpha := findRow(out, 10)
		want := []BandDependency{
			{Player: "Zeta", CalibrationGames: 1, CalibrationTarget: CalibrationThreshold3p, Capped: false},
		}
		if !slices.Equal(alpha.RangeDependsOn, want) {
			t.Errorf("Alpha 3p RangeDependsOn = %+v, want %+v", alpha.RangeDependsOn, want)
		}
	})

	t.Run("overall merges and deduplicates by lowest progress ratio", func(t *testing.T) {
		combined := append([]FinishedMatch{}, matches1v1...)
		combined = append(combined,
			match3p(mid, [3]int64{10, 11, 12}, [3]string{"Alpha", "Beta", "Gamma"}),
			match3p(mid+1, [3]int64{10, 11, 12}, [3]string{"Alpha", "Beta", "Gamma"}),
			match3p(mid+2, [3]int64{10, 11, 12}, [3]string{"Alpha", "Beta", "Gamma"}),
			match3p(mid+3, [3]int64{10, 11, 12}, [3]string{"Alpha", "Beta", "Gamma"}),
			match3p(mid+4, [3]int64{10, 20, 22}, [3]string{"Alpha", "Zeta", "Nova"}),
		)
		out := eng.RateMode(MatchOverall, combined, now, false)
		alpha := findRow(out, 10)
		want := []BandDependency{
			{Player: "cob", CalibrationGames: 1, CalibrationTarget: CalibrationThreshold, Capped: true},
			{Player: "Nova", CalibrationGames: 1, CalibrationTarget: CalibrationThreshold3p, Capped: false},
			{Player: "Zeta", CalibrationGames: 1, CalibrationTarget: CalibrationThreshold3p, Capped: false},
		}
		if !slices.Equal(alpha.RangeDependsOn, want) {
			t.Errorf("Alpha overall RangeDependsOn = %+v, want %+v", alpha.RangeDependsOn, want)
		}
	})
}

func TestSealUsesLeaveOneOutForUncalibratedOpponents(t *testing.T) {
	base := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	now := base.Add(24 * time.Hour)
	pl := func(id int64, name string, standing int) FinishedPlayer {
		st := standing
		return FinishedPlayer{PlayerID: id, Name: name, Result: "finished", Standing: &st}
	}
	duel := func(id int64, aID int64, aName string, bID int64, bName string, aWon bool) FinishedMatch {
		aSt, bSt := 1, 2
		if !aWon {
			aSt, bSt = 2, 1
		}
		return FinishedMatch{
			MatchID:    id,
			Mode:       Match1v1,
			FinishedAt: base.Add(time.Duration(id) * time.Minute),
			Players:    []FinishedPlayer{pl(aID, aName, aSt), pl(bID, bName, bSt)},
		}
	}
	findRow := func(out SeasonStandings, id int64) StandingRow {
		t.Helper()
		for _, r := range out.Individual {
			if r.PlayerID == id {
				return r
			}
		}
		t.Fatalf("player %d missing from standings", id)
		return StandingRow{}
	}

	coreMatches := []FinishedMatch{}
	mid := int64(1)
	coreIDs := []int64{10, 11, 12, 13}
	coreNames := []string{"Alpha", "Beta", "Delta", "Epsilon"}
	for i := 0; i < len(coreIDs); i++ {
		for j := i + 1; j < len(coreIDs); j++ {
			coreMatches = append(coreMatches, duel(mid, coreIDs[i], coreNames[i], coreIDs[j], coreNames[j], (i+j)%2 == 0))
			mid++
			coreMatches = append(coreMatches, duel(mid, coreIDs[i], coreNames[i], coreIDs[j], coreNames[j], (i+j)%2 == 1))
			mid++
		}
	}
	eng := NewRatingEngine()

	t.Run("1-game uncalibrated opponent leaves winner rating and delta unchanged", func(t *testing.T) {
		matches := append(append([]FinishedMatch(nil), coreMatches...),
			duel(mid, 10, "Alpha", 20, "Gamma", true),
		)
		open := eng.RateAt(matches, now)
		sealed := eng.RateSeason(matches, now, true)
		if !sealed.Settled {
			t.Fatalf("sealed standings did not settle")
		}
		aOpen, aSeal := findRow(open, 10), findRow(sealed, 10)
		if aSeal.Rating != aOpen.Rating || aSeal.ConservativeRating != aOpen.ConservativeRating {
			t.Errorf("Alpha sealed = (r=%.1f cons=%.1f), want open (r=%.1f cons=%.1f) with zero self-reference",
				aSeal.Rating, aSeal.ConservativeRating, aOpen.Rating, aOpen.ConservativeRating)
		}
		dOpen := open.MatchDeltas[MatchPlayerKey{MatchID: mid, PlayerID: 10}]
		dSeal := sealed.MatchDeltas[MatchPlayerKey{MatchID: mid, PlayerID: 10}]
		if dSeal.Delta != dOpen.Delta {
			t.Errorf("Alpha vs Gamma sealed delta = %.1f, want %.1f", dSeal.Delta, dOpen.Delta)
		}
		if dSeal.Provisional {
			t.Errorf("sealed match delta should not be provisional")
		}
		gamma := findRow(sealed, 20)
		if gamma.Rating >= 1500 || !gamma.Provisional || gamma.Rank != 0 {
			t.Errorf("Gamma sealed = %+v, want rating < 1500, provisional, rank 0", gamma)
		}
	})

	t.Run("2-game uncalibrated opponent uses leave-one-out prior per match", func(t *testing.T) {
		matchA := mid
		matchB := mid + 1
		matches := append(append([]FinishedMatch(nil), coreMatches...),
			duel(matchA, 21, "Zeta", 10, "Alpha", true),
			duel(matchB, 11, "Beta", 21, "Zeta", true),
		)
		sealed := eng.RateSeason(matches, now, true)
		if !sealed.Settled {
			t.Fatalf("sealed standings did not settle")
		}
		// Compare Alpha's match A delta against beating/losing to neutral (1500, 350):
		// Zeta lost match B to Beta, so Zeta's LOO prior in match A is < 1500 (Alpha loses more).
		onlyA := append(append([]FinishedMatch(nil), coreMatches...),
			duel(matchA, 21, "Zeta", 10, "Alpha", true),
		)
		sealedOnlyA := eng.RateSeason(onlyA, now, true)
		dA := sealed.MatchDeltas[MatchPlayerKey{MatchID: matchA, PlayerID: 10}].Delta
		dANeutral := sealedOnlyA.MatchDeltas[MatchPlayerKey{MatchID: matchA, PlayerID: 10}].Delta
		if dA >= dANeutral {
			t.Errorf("Alpha match A delta with Zeta LOO = %.1f, want < %.1f (Zeta lost match B)", dA, dANeutral)
		}
		// Beta's match B sees Zeta's LOO prior from winning match A (> 1500), so Beta gains more than vs neutral.
		onlyB := append(append([]FinishedMatch(nil), coreMatches...),
			duel(matchB, 11, "Beta", 21, "Zeta", true),
		)
		sealedOnlyB := eng.RateSeason(onlyB, now, true)
		dB := sealed.MatchDeltas[MatchPlayerKey{MatchID: matchB, PlayerID: 11}].Delta
		dBNeutral := sealedOnlyB.MatchDeltas[MatchPlayerKey{MatchID: matchB, PlayerID: 11}].Delta
		if dB <= dBNeutral {
			t.Errorf("Beta match B delta with Zeta LOO = %.1f, want > %.1f (Zeta won match A)", dB, dBNeutral)
		}
		// Zeta's own rating uses both matches (1-1), between winning only A and losing only B.
		zeta := findRow(sealed, 21)
		zetaOnlyA := findRow(sealedOnlyA, 21)
		zetaOnlyB := findRow(sealedOnlyB, 21)
		if zeta.Rating >= zetaOnlyA.Rating || zeta.Rating <= zetaOnlyB.Rating {
			t.Errorf("Zeta sealed rating = %.1f, want between %.1f (only loss B) and %.1f (only win A)",
				zeta.Rating, zetaOnlyB.Rating, zetaOnlyA.Rating)
		}
		if zeta.Games != 2 || !zeta.Provisional || zeta.Rank != 0 {
			t.Errorf("Zeta sealed = %+v, want 2 games, provisional, rank 0", zeta)
		}
	})

	t.Run("2v2 fixed pair uses leave-one-out for uncalibrated opposing pair", func(t *testing.T) {
		teamMatch := func(id int64, p1, p2, p3, p4 FinishedPlayer, t1Won bool) FinishedMatch {
			p1.Team, p2.Team = 1, 1
			p3.Team, p4.Team = 2, 2
			r1, r2 := "finished", "finished"
			s1, s2 := 200, 150
			if !t1Won {
				s1, s2 = 150, 200
			}
			p1.Result, p2.Result, p3.Result, p4.Result = r1, r1, r2, r2
			p1.Score, p2.Score, p3.Score, p4.Score = &s1, &s1, &s2, &s2
			return FinishedMatch{
				MatchID:    id,
				Mode:       Match2v2,
				FinishedAt: base.Add(time.Duration(id) * time.Minute),
				Players:    []FinishedPlayer{p1, p2, p3, p4},
			}
		}
		fp := func(id int64, name string) FinishedPlayer {
			return FinishedPlayer{PlayerID: id, Name: name, IsFixedPair: true}
		}
		var m2v2 []FinishedMatch
		id := int64(1)
		// Build a calibrated core of 4 fixed pairs (each plays 6 games across 3 distinct opposing pairs),
		// then have calibrated pair (1,2) beat 1-game opposing pair (9,10).
		corePairs := [][2]FinishedPlayer{
			{fp(1, "P1"), fp(2, "P2")},
			{fp(3, "P3"), fp(4, "P4")},
			{fp(5, "P5"), fp(6, "P6")},
			{fp(7, "P7"), fp(8, "P8")},
		}
		for i := 0; i < len(corePairs); i++ {
			for j := i + 1; j < len(corePairs); j++ {
				m2v2 = append(m2v2, teamMatch(id, corePairs[i][0], corePairs[i][1], corePairs[j][0], corePairs[j][1], (i+j)%2 == 0))
				id++
				m2v2 = append(m2v2, teamMatch(id, corePairs[i][0], corePairs[i][1], corePairs[j][0], corePairs[j][1], (i+j)%2 == 1))
				id++
			}
		}
		m2v2 = append(m2v2, teamMatch(id, fp(1, "P1"), fp(2, "P2"), fp(9, "P9"), fp(10, "P10"), true))
		open := eng.RateMode(Match2v2, m2v2, now, false)
		sealed := eng.RateMode(Match2v2, m2v2, now, true)
		findPair := func(out SeasonStandings, a, b string) PairStandingRow {
			t.Helper()
			for _, p := range out.Pairs {
				if p.PlayerA == a && p.PlayerB == b {
					return p
				}
			}
			t.Fatalf("pair %s/%s missing", a, b)
			return PairStandingRow{}
		}
		pOpen, pSeal := findPair(open, "P1", "P2"), findPair(sealed, "P1", "P2")
		if pSeal.Rating != pOpen.Rating || pSeal.ConservativeRating != pOpen.ConservativeRating {
			t.Errorf("fixed pair P1/P2 sealed = (r=%.1f cons=%.1f), want open (r=%.1f cons=%.1f)",
				pSeal.Rating, pSeal.ConservativeRating, pOpen.Rating, pOpen.ConservativeRating)
		}
		newPair := findPair(sealed, "P9", "P10")
		if newPair.Rating >= 1500 || !newPair.Provisional {
			t.Errorf("1-game pair P9/P10 sealed = %+v, want rating < 1500 and provisional", newPair)
		}
	})
}

func TestRangeSealedNowAndSecondOrderBand(t *testing.T) {
	base := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	now := base.Add(24 * time.Hour)
	pl := func(id int64, name string, standing int) FinishedPlayer {
		st := standing
		return FinishedPlayer{PlayerID: id, Name: name, Result: "finished", Standing: &st}
	}
	duel := func(id int64, aID int64, aName string, bID int64, bName string, aWon bool) FinishedMatch {
		aSt, bSt := 1, 2
		if !aWon {
			aSt, bSt = 2, 1
		}
		return FinishedMatch{
			MatchID:    id,
			Mode:       Match1v1,
			FinishedAt: base.Add(time.Duration(id) * time.Minute),
			Players:    []FinishedPlayer{pl(aID, aName, aSt), pl(bID, bName, bSt)},
		}
	}
	match3p := func(id int64, ids [3]int64, names [3]string) FinishedMatch {
		return FinishedMatch{
			MatchID:    id,
			Mode:       Match3p,
			FinishedAt: base.Add(time.Duration(id) * time.Minute),
			Players:    []FinishedPlayer{pl(ids[0], names[0], 1), pl(ids[1], names[1], 2), pl(ids[2], names[2], 3)},
		}
	}
	findRow := func(out SeasonStandings, id int64) StandingRow {
		t.Helper()
		for _, r := range out.Individual {
			if r.PlayerID == id {
				return r
			}
		}
		t.Fatalf("player %d missing from standings", id)
		return StandingRow{}
	}

	// Uncalibrated Zeta (20, 2 games) beats Alpha (10) twice DURING Alpha's calibration window,
	// while Delta (12) and Epsilon (13) beat Zeta during theirs — creating a 2nd-order ripple
	// into Beta (11), who never plays Zeta directly. An isolated clique (30..33) has zero ripple.
	var matches []FinishedMatch
	mid := int64(1)
	matches = append(matches,
		duel(mid, 20, "Zeta", 10, "Alpha", true),
		duel(mid+1, 20, "Zeta", 10, "Alpha", true),
		duel(mid+2, 20, "Zeta", 12, "Delta", false),
		duel(mid+3, 20, "Zeta", 13, "Epsilon", false),
	)
	mid += 4
	coreIDs := []int64{10, 11, 12, 13}
	coreNames := []string{"Alpha", "Beta", "Delta", "Epsilon"}
	for i := 0; i < len(coreIDs); i++ {
		for j := i + 1; j < len(coreIDs); j++ {
			matches = append(matches, duel(mid, coreIDs[i], coreNames[i], coreIDs[j], coreNames[j], (i+j)%2 == 0))
			mid++
			matches = append(matches, duel(mid, coreIDs[i], coreNames[i], coreIDs[j], coreNames[j], (i+j)%2 == 1))
			mid++
		}
	}

	isoIDs := []int64{30, 31, 32, 33}
	isoNames := []string{"IsoA", "IsoB", "IsoC", "IsoD"}
	for i := 0; i < len(isoIDs); i++ {
		for j := i + 1; j < len(isoIDs); j++ {
			matches = append(matches, duel(mid, isoIDs[i], isoNames[i], isoIDs[j], isoNames[j], (i+j)%2 == 0))
			mid++
			matches = append(matches, duel(mid, isoIDs[i], isoNames[i], isoIDs[j], isoNames[j], (i+j)%2 == 1))
			mid++
		}
	}

	eng := NewRatingEngine()
	open := eng.RateMode(Match1v1, matches, now, false)
	sealed := eng.RateMode(Match1v1, matches, now, true)

	alpha, alphaSealed := findRow(open, 10), findRow(sealed, 10)
	if alpha.RangeLow == nil || alpha.RangeHigh == nil || alpha.RangeSealedNow == nil || alpha.RawRangeSealedNow == nil {
		t.Fatalf("Alpha band fields = (lo=%v hi=%v seal=%v rawSeal=%v), want all non-nil",
			alpha.RangeLow, alpha.RangeHigh, alpha.RangeSealedNow, alpha.RawRangeSealedNow)
	}
	if *alpha.RangeSealedNow != alphaSealed.ConservativeRating || *alpha.RawRangeSealedNow != alphaSealed.Rating {
		t.Errorf("Alpha seal preview = (cons=%.1f raw=%.1f), want (cons=%.1f raw=%.1f)",
			*alpha.RangeSealedNow, *alpha.RawRangeSealedNow, alphaSealed.ConservativeRating, alphaSealed.Rating)
	}
	if len(alpha.RangeDependsOn) == 0 {
		t.Errorf("Alpha RangeDependsOn empty, want Zeta")
	}

	beta, betaSealed := findRow(open, 11), findRow(sealed, 11)
	if math.Abs(betaSealed.ConservativeRating-beta.ConservativeRating) < 1.0 {
		t.Fatalf("test fixture did not produce >=1.0 2nd-order seal shift for Beta: open=%.1f sealed=%.1f",
			beta.ConservativeRating, betaSealed.ConservativeRating)
	}
	if beta.RangeLow == nil || beta.RangeHigh == nil || beta.RangeSealedNow == nil || beta.RawRangeSealedNow == nil {
		t.Fatalf("Beta (2nd-order ripple) band fields = (lo=%v hi=%v seal=%v rawSeal=%v), want all non-nil",
			beta.RangeLow, beta.RangeHigh, beta.RangeSealedNow, beta.RawRangeSealedNow)
	}
	if *beta.RangeSealedNow != betaSealed.ConservativeRating {
		t.Errorf("Beta RangeSealedNow = %.1f, want %.1f", *beta.RangeSealedNow, betaSealed.ConservativeRating)
	}
	if len(beta.RangeDependsOn) != 0 {
		t.Errorf("Beta RangeDependsOn = %+v, want empty (no direct uncalibrated opponent)", beta.RangeDependsOn)
	}

	iso := findRow(open, 30)
	if iso.RangeLow != nil || iso.RangeHigh != nil || iso.RangeSealedNow != nil || iso.RawRangeSealedNow != nil {
		t.Errorf("IsoA (isolated clique) band fields = (lo=%v hi=%v seal=%v rawSeal=%v), want all nil",
			iso.RangeLow, iso.RangeHigh, iso.RangeSealedNow, iso.RawRangeSealedNow)
	}

	for _, r := range sealed.Individual {
		if r.RangeSealedNow != nil || r.RawRangeSealedNow != nil {
			t.Errorf("%s sealed preview = (%v, %v), want nil", r.Name, r.RangeSealedNow, r.RawRangeSealedNow)
		}
	}

	t.Run("overall computes RangeSealedNow matching sealed overall", func(t *testing.T) {
		combined := append([]FinishedMatch{}, matches...)
		combined = append(combined,
			match3p(mid, [3]int64{10, 11, 12}, [3]string{"Alpha", "Beta", "Delta"}),
			match3p(mid+1, [3]int64{10, 11, 12}, [3]string{"Alpha", "Beta", "Delta"}),
			match3p(mid+2, [3]int64{10, 11, 12}, [3]string{"Alpha", "Beta", "Delta"}),
			match3p(mid+3, [3]int64{10, 11, 20}, [3]string{"Alpha", "Beta", "Zeta"}),
		)
		ovOpen := eng.RateMode(MatchOverall, combined, now, false)
		ovSealed := eng.RateMode(MatchOverall, combined, now, true)
		aOpen, aSeal := findRow(ovOpen, 10), findRow(ovSealed, 10)
		if aOpen.RangeSealedNow == nil {
			t.Fatalf("Alpha overall RangeSealedNow = nil, want %.1f", aSeal.ConservativeRating)
		}
		if *aOpen.RangeSealedNow != aSeal.ConservativeRating {
			t.Errorf("Alpha overall RangeSealedNow = %.1f, want %.1f", *aOpen.RangeSealedNow, aSeal.ConservativeRating)
		}
	})
}

func TestPostSealUncalProtection(t *testing.T) {
	cases := []struct {
		name               string
		calCredits, target int
		want               float64
	}{
		{"5-credit 0", 0, 5, 0.50},
		{"5-credit 1", 1, 5, 0.40},
		{"5-credit 2", 2, 5, 0.30},
		{"5-credit 3", 3, 5, 0.20},
		{"5-credit 4", 4, 5, 0.10},
		{"5-credit 5", 5, 5, 0.0},
		{"4-credit 0", 0, 4, 0.50},
		{"4-credit 1", 1, 4, 0.375},
		{"4-credit 4", 4, 4, 0.0},
		{"3-credit 0", 0, 3, 0.50},
		{"3-credit 1", 1, 3, 0.50 * (2.0 / 3.0)},
		{"3-credit 3", 3, 3, 0.0},
		{"negative clamped", -2, 5, 0.50},
		{"above target clamped", 7, 5, 0.0},
		{"zero target returns 0", 0, 0, 0.0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := PostSealUncalProtection(c.calCredits, c.target)
			if math.Abs(got-c.want) > 1e-9 {
				t.Errorf("PostSealUncalProtection(%d, %d) = %.6f, want %.6f", c.calCredits, c.target, got, c.want)
			}
		})
	}
}

func TestPostSealUncalUpsetProtection(t *testing.T) {
	base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	sealAt := base.Add(14 * 24 * time.Hour)
	s1, s2, s3 := 1, 2, 3
	mk1v1 := func(id int64, at time.Time, wID int64, wName string, lID int64, lName string) FinishedMatch {
		return FinishedMatch{
			MatchID:    id,
			Mode:       Match1v1,
			FinishedAt: at,
			Players: []FinishedPlayer{
				{PlayerID: wID, Name: wName, Result: "finished", Standing: &s1},
				{PlayerID: lID, Name: lName, Result: "finished", Standing: &s2},
			},
		}
	}
	mk3p := func(id int64, at time.Time, p1, p2, p3 int64, n1, n2, n3 string) FinishedMatch {
		return FinishedMatch{
			MatchID:    id,
			Mode:       Match3p,
			FinishedAt: at,
			Players: []FinishedPlayer{
				{PlayerID: p1, Name: n1, Result: "finished", Standing: &s1},
				{PlayerID: p2, Name: n2, Result: "finished", Standing: &s2},
				{PlayerID: p3, Name: n3, Result: "finished", Standing: &s3},
			},
		}
	}
	mk2v2 := func(id int64, at time.Time, a1, a2, b1, b2 int64, na1, na2, nb1, nb2 string, fixedA, fixedB bool) FinishedMatch {
		sc1, sc2 := 100, 50
		return FinishedMatch{
			MatchID:    id,
			Mode:       Match2v2,
			FinishedAt: at,
			Players: []FinishedPlayer{
				{PlayerID: a1, Name: na1, Team: 1, IsFixedPair: fixedA, Result: "finished", Score: &sc1},
				{PlayerID: a2, Name: na2, Team: 1, IsFixedPair: fixedA, Result: "finished", Score: &sc1},
				{PlayerID: b1, Name: nb1, Team: 2, IsFixedPair: fixedB, Result: "finished", Score: &sc2},
				{PlayerID: b2, Name: nb2, Team: 2, IsFixedPair: fixedB, Result: "finished", Score: &sc2},
			},
		}
	}
	findRow := func(s SeasonStandings, id int64) StandingRow {
		for _, r := range s.Individual {
			if r.PlayerID == id {
				return r
			}
		}
		t.Fatalf("player %d not found", id)
		return StandingRow{}
	}
	eng := NewRatingEngine()

	preSeal1v1 := []FinishedMatch{
		mk1v1(1, base.Add(1*time.Hour), 1, "Alice", 2, "Bob"),
		mk1v1(2, base.Add(2*time.Hour), 1, "Alice", 3, "Cara"),
		mk1v1(3, base.Add(3*time.Hour), 1, "Alice", 4, "Dan"),
		mk1v1(4, base.Add(4*time.Hour), 2, "Bob", 3, "Cara"),
		mk1v1(5, base.Add(5*time.Hour), 2, "Bob", 4, "Dan"),
		mk1v1(6, base.Add(6*time.Hour), 3, "Cara", 4, "Dan"),
		mk1v1(7, base.Add(7*time.Hour), 4, "Dan", 1, "Alice"),
		mk1v1(8, base.Add(8*time.Hour), 3, "Cara", 1, "Alice"),
		mk1v1(9, base.Add(9*time.Hour), 2, "Bob", 1, "Alice"),
		mk1v1(10, base.Add(10*time.Hour), 3, "Cara", 2, "Bob"),
		mk1v1(11, base.Add(11*time.Hour), 4, "Dan", 2, "Bob"),
		mk1v1(12, base.Add(12*time.Hour), 4, "Dan", 3, "Cara"),
	}

	t.Run("1v1 win vs 0-credit newcomer gives full 100 percent gain and respects opponent cap", func(t *testing.T) {
		alice := &ratingState{id: 1, name: "Alice", rating: 1550, rd: 100, vol: 0.06, calCredits: 5, hasRD: true}
		aliceWant := *alice
		newbie := &ratingState{id: 99, name: "Newbie", rating: 1500, rd: 350, vol: 0.06, calCredits: 0, hasRD: true}
		res := passResult{
			indiv:  map[int64]*ratingState{1: alice, 99: newbie},
			pairs:  map[pairKey]*ratingState{},
			deltas: map[MatchPlayerKey]MatchDelta{},
		}
		applyForwardMatches(&res, []FinishedMatch{
			mk1v1(100, sealAt.Add(time.Hour), 1, "Alice", 99, "Newbie"),
		}, updateGlicko2, MaxInactivityTier, CalibrationThreshold, CalibrationMaxPerOpponent)
		updateGlicko2(&aliceWant, []oppOutcome{{rating: 1500, rd: 350, score: 1, teamScale: 1, weight: 1}})
		if math.Abs(alice.rating-aliceWant.rating) > 1e-9 || math.Abs(alice.rd-aliceWant.rd) > 1e-9 {
			t.Errorf("Alice win vs newcomer = (%.4f, %.4f), want full Glicko-2 (%.4f, %.4f)", alice.rating, alice.rd, aliceWant.rating, aliceWant.rd)
		}

		// 3 rematches against Alice cap at 2 calibration credits.
		mCap := append(slices.Clone(preSeal1v1),
			mk1v1(100, sealAt.Add(time.Hour), 99, "Newbie", 1, "Alice"),
			mk1v1(101, sealAt.Add(2*time.Hour), 99, "Newbie", 1, "Alice"),
			mk1v1(102, sealAt.Add(3*time.Hour), 99, "Newbie", 1, "Alice"),
		)
		capRes := eng.RateModeAtSeal(Match1v1, mCap, sealAt.Add(4*time.Hour), sealAt)
		nb := findRow(capRes, 99)
		if nb.CalibrationGames != 2 || !nb.Provisional {
			t.Errorf("Newbie after 3 games vs Alice = (cal=%d, prov=%v), want (2, true)", nb.CalibrationGames, nb.Provisional)
		}
	})

	t.Run("1v1 loss vs 0-credit newcomer grants free 50 percent protection even without favorite status", func(t *testing.T) {
		alice := &ratingState{id: 1, name: "Alice", rating: 1550, rd: 100, vol: 0.06, calCredits: 5, hasRD: true}
		aliceWant := *alice
		newbie := &ratingState{id: 99, name: "Newbie", rating: 1500, rd: 350, vol: 0.06, calCredits: 0, hasRD: true}
		newbieWant := *newbie
		res := passResult{
			indiv:  map[int64]*ratingState{1: alice, 99: newbie},
			pairs:  map[pairKey]*ratingState{},
			deltas: map[MatchPlayerKey]MatchDelta{},
		}
		applyForwardMatches(&res, []FinishedMatch{
			mk1v1(100, sealAt.Add(time.Hour), 99, "Newbie", 1, "Alice"),
		}, updateGlicko2, MaxInactivityTier, CalibrationThreshold, CalibrationMaxPerOpponent)
		updateGlicko2(&aliceWant, []oppOutcome{{rating: 1500, rd: 350, score: 0, teamScale: 1, weight: 0.5}})
		updateGlicko2(&newbieWant, []oppOutcome{{rating: 1550, rd: 100, score: 1, teamScale: 1, weight: 1.0}})
		if math.Abs(alice.rating-aliceWant.rating) > 1e-9 || math.Abs(alice.vol-aliceWant.vol) > 1e-9 {
			t.Errorf("Alice protected loss = (r=%.4f, vol=%.6f), want 50%% protected (r=%.4f, vol=%.6f)", alice.rating, alice.vol, aliceWant.rating, aliceWant.vol)
		}
		if res.deltas[MatchPlayerKey{MatchID: 100, PlayerID: 1}].ShieldDelta != 0 || alice.upsetShield != 0 {
			t.Errorf("expected no shield charge delta, got delta=%d state=%d", res.deltas[MatchPlayerKey{MatchID: 100, PlayerID: 1}].ShieldDelta, alice.upsetShield)
		}
		if math.Abs(newbie.rating-newbieWant.rating) > 1e-9 {
			t.Errorf("Newbie win = %.4f, want full 100%% %.4f", newbie.rating, newbieWant.rating)
		}
	})

	t.Run("1v1 loss grows monotonically as opponent calibration increases", func(t *testing.T) {
		var prevLoss float64
		for _, credits := range []int{0, 2, 4, 5} {
			alice := &ratingState{id: 1, name: "Alice", rating: 1550, rd: 100, vol: 0.06, calCredits: 5, hasRD: true}
			newbie := &ratingState{id: 99, name: "Newbie", rating: 1500, rd: 200, vol: 0.06, calCredits: credits, hasRD: true}
			res := passResult{
				indiv:  map[int64]*ratingState{1: alice, 99: newbie},
				pairs:  map[pairKey]*ratingState{},
				deltas: map[MatchPlayerKey]MatchDelta{},
			}
			applyForwardMatches(&res, []FinishedMatch{
				mk1v1(100, sealAt.Add(time.Hour), 99, "Newbie", 1, "Alice"),
			}, updateGlicko2, MaxInactivityTier, CalibrationThreshold, CalibrationMaxPerOpponent)
			loss := 1550 - alice.rating
			if credits > 0 && loss <= prevLoss {
				t.Errorf("loss at %d credits (%.4f) should exceed loss at fewer credits (%.4f)", credits, loss, prevLoss)
			}
			prevLoss = loss
		}
	})

	t.Run("heavy favorite spends zero banked charges at 0 credits and only tops up gap at 4 credits", func(t *testing.T) {
		fav0 := &ratingState{id: 1, name: "Fav", rating: 2200, rd: 60, vol: 0.06, calCredits: 10, hasRD: true, upsetShield: 5}
		nb0 := &ratingState{id: 99, name: "Newbie", rating: 1500, rd: 100, vol: 0.06, calCredits: 0, hasRD: true}
		res0 := passResult{
			indiv:  map[int64]*ratingState{1: fav0, 99: nb0},
			pairs:  map[pairKey]*ratingState{},
			deltas: map[MatchPlayerKey]MatchDelta{},
		}
		applyForwardMatches(&res0, []FinishedMatch{
			mk1v1(100, sealAt.Add(time.Hour), 99, "Newbie", 1, "Fav"),
		}, updateGlicko2, MaxInactivityTier, CalibrationThreshold, CalibrationMaxPerOpponent)
		if fav0.upsetShield != 5 || res0.deltas[MatchPlayerKey{MatchID: 100, PlayerID: 1}].ShieldDelta != 0 {
			t.Errorf("at 0 credits: shield=%d delta=%d, want 5 (0)", fav0.upsetShield, res0.deltas[MatchPlayerKey{MatchID: 100, PlayerID: 1}].ShieldDelta)
		}

		fav4 := &ratingState{id: 1, name: "Fav", rating: 2200, rd: 60, vol: 0.06, calCredits: 10, hasRD: true, upsetShield: 5}
		fav4Want := *fav4
		nb4 := &ratingState{id: 99, name: "Newbie", rating: 1500, rd: 100, vol: 0.06, calCredits: 4, hasRD: true}
		res4 := passResult{
			indiv:  map[int64]*ratingState{1: fav4, 99: nb4},
			pairs:  map[pairKey]*ratingState{},
			deltas: map[MatchPlayerKey]MatchDelta{},
		}
		applyForwardMatches(&res4, []FinishedMatch{
			mk1v1(101, sealAt.Add(time.Hour), 99, "Newbie", 1, "Fav"),
		}, updateGlicko2, MaxInactivityTier, CalibrationThreshold, CalibrationMaxPerOpponent)
		updateGlicko2(&fav4Want, []oppOutcome{{rating: 1500, rd: 100, score: 0, teamScale: 1, weight: 0.5}})
		if fav4.upsetShield != 1 || res4.deltas[MatchPlayerKey{MatchID: 101, PlayerID: 1}].ShieldDelta != -4 {
			t.Errorf("at 4 credits: shield=%d delta=%d, want 1 (-4)", fav4.upsetShield, res4.deltas[MatchPlayerKey{MatchID: 101, PlayerID: 1}].ShieldDelta)
		}
		if math.Abs(fav4.rating-fav4Want.rating) > 1e-9 {
			t.Errorf("at 4 credits with 4 spent charges: rating=%.4f, want 50%% capped %.4f", fav4.rating, fav4Want.rating)
		}
	})

	t.Run("3p gives full gain vs calibrated opponent and 50 percent loss protection vs 0-credit seat", func(t *testing.T) {
		alice := &ratingState{id: 1, name: "Alice", rating: 1500, rd: 120, vol: 0.06, calCredits: 4, hasRD: true}
		aliceWant := *alice
		bob := &ratingState{id: 2, name: "Bob", rating: 1500, rd: 120, vol: 0.06, calCredits: 4, hasRD: true}
		nb := &ratingState{id: 99, name: "Newbie", rating: 1500, rd: 350, vol: 0.06, calCredits: 0, hasRD: true}
		res := passResult{
			indiv:  map[int64]*ratingState{1: alice, 2: bob, 99: nb},
			pairs:  map[pairKey]*ratingState{},
			deltas: map[MatchPlayerKey]MatchDelta{},
		}
		applyForwardMatches(&res, []FinishedMatch{
			mk3p(50, sealAt.Add(time.Hour), 99, 1, 2, "Newbie", "Alice", "Bob"),
		}, updateGlicko2, MaxInactivityTierFFA, CalibrationThreshold3p, 0)
		w3 := glickoDPairWeight(3)
		updateGlicko2(&aliceWant, []oppOutcome{
			{rating: 1500, rd: 120, score: 1, teamScale: 1, weight: w3},
			{rating: 1500, rd: 350, score: 0, teamScale: 1, weight: w3 * 0.5},
		})
		if math.Abs(alice.rating-aliceWant.rating) > 1e-9 {
			t.Errorf("3p Alice rating = %.4f, want %.4f", alice.rating, aliceWant.rating)
		}
	})

	t.Run("2v2 individual and fixed pair keep full win gain and get 50 percent loss protection", func(t *testing.T) {
		run2v2 := func(aliceTeamWins bool) (float64, float64, float64, float64, float64, float64) {
			a := &ratingState{id: 1, name: "Alice", rating: 1600, rd: 100, vol: 0.06, calCredits: 5, hasRD: true}
			b := &ratingState{id: 2, name: "Bob", rating: 1600, rd: 100, vol: 0.06, calCredits: 5, hasRD: true}
			n1 := &ratingState{id: 99, name: "N1", rating: 1500, rd: 350, vol: 0.06, calCredits: 0, hasRD: true}
			n2 := &ratingState{id: 100, name: "N2", rating: 1500, rd: 350, vol: 0.06, calCredits: 0, hasRD: true}
			fp := &ratingState{id: 0, name: "Alice", nameB: "Bob", rating: 1600, rd: 100, vol: 0.06, calCredits: 5, hasRD: true}
			res := passResult{
				indiv:  map[int64]*ratingState{1: a, 2: b, 99: n1, 100: n2},
				pairs:  map[pairKey]*ratingState{{low: 1, high: 2}: fp},
				deltas: map[MatchPlayerKey]MatchDelta{},
			}
			m := mk2v2(99, sealAt.Add(time.Hour), 99, 100, 1, 2, "N1", "N2", "Alice", "Bob", true, true)
			if aliceTeamWins {
				m = mk2v2(99, sealAt.Add(time.Hour), 1, 2, 99, 100, "Alice", "Bob", "N1", "N2", true, true)
			}
			applyForwardMatches(&res, []FinishedMatch{m}, updateGlicko2, MaxInactivityTier, CalibrationThreshold, CalibrationMaxPerOpponent)
			return a.rating, fp.rating, n1.rating, a.vol, fp.vol, n1.vol
		}
		aWin, fpWin, _, _, _, _ := run2v2(true)
		aLoss, fpLoss, n1Win, _, _, _ := run2v2(false)

		sqrt2 := math.Sqrt(2.0)
		wMate := (1.0 / sqrt2) * glickoG(100.0/glickoScale)
		aWantWin := &ratingState{rating: 1600, rd: 100, vol: 0.06}
		updateGlicko2(aWantWin, []oppOutcome{{rating: 1500, rd: 350, score: 1, teamScale: sqrt2, weight: wMate, selfRating: 1600, hasSelfRating: true}})
		aWantLoss := &ratingState{rating: 1600, rd: 100, vol: 0.06}
		updateGlicko2(aWantLoss, []oppOutcome{{rating: 1500, rd: 350, score: 0, teamScale: sqrt2, weight: wMate * 0.5, selfRating: 1600, hasSelfRating: true}})
		fpWantWin := &ratingState{rating: 1600, rd: 100, vol: 0.06}
		updateGlicko2(fpWantWin, []oppOutcome{{rating: 1500, rd: 350, score: 1, teamScale: 1, weight: 1}})
		fpWantLoss := &ratingState{rating: 1600, rd: 100, vol: 0.06}
		updateGlicko2(fpWantLoss, []oppOutcome{{rating: 1500, rd: 350, score: 0, teamScale: 1, weight: 0.5}})
		n1WantWin := &ratingState{rating: 1500, rd: 350, vol: 0.06}
		updateGlicko2(n1WantWin, []oppOutcome{{rating: 1600, rd: 100, score: 1, teamScale: sqrt2, weight: (1.0 / sqrt2) * glickoG(350.0/glickoScale), selfRating: 1500, hasSelfRating: true}})

		if math.Abs(aWin-aWantWin.rating) > 1e-9 || math.Abs(fpWin-fpWantWin.rating) > 1e-9 {
			t.Errorf("2v2 wins = (a=%.4f, fp=%.4f), want full (%.4f, %.4f)", aWin, fpWin, aWantWin.rating, fpWantWin.rating)
		}
		if math.Abs(aLoss-aWantLoss.rating) > 1e-9 || math.Abs(fpLoss-fpWantLoss.rating) > 1e-9 {
			t.Errorf("2v2 losses = (a=%.4f, fp=%.4f), want 50%% protected (%.4f, %.4f)", aLoss, fpLoss, aWantLoss.rating, fpWantLoss.rating)
		}
		if math.Abs(n1Win-n1WantWin.rating) > 1e-9 {
			t.Errorf("2v2 newcomer win = %.4f, want full %.4f", n1Win, n1WantWin.rating)
		}
	})

	t.Run("post-seal match against uncalibrated opponent still refreshes inactivity", func(t *testing.T) {
		m := append(slices.Clone(preSeal1v1), mk1v1(100, base.Add(16*24*time.Hour), 99, "Newbie", 1, "Alice"))
		without := eng.RateModeAtSeal(Match1v1, preSeal1v1, base.Add(16*24*time.Hour), sealAt)
		with := eng.RateModeAtSeal(Match1v1, m, base.Add(16*24*time.Hour), sealAt)
		if findRow(with, 1).InactivityTier >= findRow(without, 1).InactivityTier {
			t.Errorf("inactivity tier did not drop after post-seal game vs newcomer: with=%d, without=%d",
				findRow(with, 1).InactivityTier, findRow(without, 1).InactivityTier)
		}
	})
}
