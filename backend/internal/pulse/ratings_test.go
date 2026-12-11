// Tests for the pluggable TTA Pulse season rating engine (1v1, 3p/4p, 2v2 individual & fixed pairs, rulings).
package pulse

import (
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
