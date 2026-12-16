// Tests for TTA Pulse matchmaking: preferences, fixed/random 2v2, priority rules and seating.
package pulse

import (
	"math/rand/v2"
	"testing"
)

func TestValidatePreferences(t *testing.T) {
	cases := []struct {
		name      string
		playerID  int64
		preferred []PreferenceMode
		fallback  []PreferenceMode
		partnerID int64
		wantErr   bool
	}{
		{"valid single 1v1", 1, []PreferenceMode{Mode1v1}, nil, 0, false},
		{"valid tiered with fixed partner", 1, []PreferenceMode{Mode2v2Fixed, Mode1v1}, []PreferenceMode{Mode3p}, 2, false},
		{"valid fallback only", 1, nil, []PreferenceMode{Mode4p}, 0, false},
		{"empty modes", 1, nil, nil, 0, true},
		{"duplicate across tiers", 1, []PreferenceMode{Mode1v1}, []PreferenceMode{Mode1v1}, 0, true},
		{"unknown mode", 1, []PreferenceMode{"5p"}, nil, 0, true},
		{"fixed without partner", 1, []PreferenceMode{Mode2v2Fixed}, nil, 0, true},
		{"partner without fixed", 1, []PreferenceMode{Mode1v1}, nil, 2, true},
		{"self partner", 1, []PreferenceMode{Mode2v2Fixed}, nil, 1, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidatePreferences(tc.playerID, tc.preferred, tc.fallback, tc.partnerID)
			if (err != nil) != tc.wantErr {
				t.Errorf("ValidatePreferences() err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func TestMatch1v1PairsClosestRatings(t *testing.T) {
	entries := []Entry{
		{PlayerID: 1, CGELogin: "P1", Rating: 1800, Modes: []PreferenceMode{Mode1v1}},
		{PlayerID: 2, CGELogin: "P2", Rating: 1200, Modes: []PreferenceMode{Mode1v1}},
		{PlayerID: 3, CGELogin: "P3", Rating: 1790, Modes: []PreferenceMode{Mode1v1}},
		{PlayerID: 4, CGELogin: "P4", Rating: 1210, Modes: []PreferenceMode{Mode1v1}},
	}
	res := Match(entries, DefaultConfig(), rand.New(rand.NewPCG(1, 2)))
	if len(res.Matches) != 2 || len(res.Unmatched) != 0 {
		t.Fatalf("got %d matches, %d unmatched; want 2, 0", len(res.Matches), len(res.Unmatched))
	}
	// Check that 1&3 are paired and 2&4 are paired.
	paired := map[int64]int64{}
	for _, m := range res.Matches {
		if m.Mode != Match1v1 || len(m.Players) != 2 {
			t.Fatalf("unexpected match: %+v", m)
		}
		paired[m.Players[0].PlayerID] = m.Players[1].PlayerID
		paired[m.Players[1].PlayerID] = m.Players[0].PlayerID
	}
	if paired[1] != 3 || paired[2] != 4 {
		t.Errorf("pairings = %v, want 1<->3 and 2<->4", paired)
	}
}

func TestMatchFixed2v2VsRandom2v2AndPriorityRule(t *testing.T) {
	t.Run("fixed pair with 2v2_fixed above 1v1 teams up against random pair", func(t *testing.T) {
		entries := []Entry{
			// Player 1 prefers 2v2_fixed over 1v1; Player 2 prefers 1v1 over 2v2_fixed.
			// Because at least one prefers 2v2_fixed, they stay together as a fixed 2v2 team.
			{PlayerID: 1, CGELogin: "A1", Rating: 1500, Modes: []PreferenceMode{Mode2v2Fixed, Mode1v1}, PartnerID: 2},
			{PlayerID: 2, CGELogin: "A2", Rating: 1520, Modes: []PreferenceMode{Mode1v1, Mode2v2Fixed}, PartnerID: 1},
			{PlayerID: 3, CGELogin: "B1", Rating: 1490, Modes: []PreferenceMode{Mode2v2Random}},
			{PlayerID: 4, CGELogin: "B2", Rating: 1510, Modes: []PreferenceMode{Mode2v2Random}},
		}
		res := Match(entries, DefaultConfig(), rand.New(rand.NewPCG(3, 4)))
		if len(res.Matches) != 1 || len(res.Unmatched) != 0 {
			t.Fatalf("got %d matches, %d unmatched; want 1, 0", len(res.Matches), len(res.Unmatched))
		}
		m := res.Matches[0]
		if m.Mode != Match2v2 || len(m.Players) != 4 {
			t.Fatalf("match = %+v, want 2v2 with 4 players", m)
		}
		teamOf := map[int64]int{}
		fixedOf := map[int64]bool{}
		for _, p := range m.Players {
			teamOf[p.PlayerID] = p.Team
			fixedOf[p.PlayerID] = p.IsFixedPair
		}
		if teamOf[1] != teamOf[2] || teamOf[3] != teamOf[4] || teamOf[1] == teamOf[3] {
			t.Errorf("teams = %v, want {1,2} vs {3,4}", teamOf)
		}
		if !fixedOf[1] || !fixedOf[2] || fixedOf[3] || fixedOf[4] {
			t.Errorf("fixed flags = %v, want 1&2 fixed and 3&4 random", fixedOf)
		}
	})

	t.Run("both partners prefer 1v1 over fallback 2v2_fixed so they play 1v1", func(t *testing.T) {
		entries := []Entry{
			{PlayerID: 1, CGELogin: "A1", Rating: 1500, Modes: []PreferenceMode{Mode1v1}, FallbackModes: []PreferenceMode{Mode2v2Fixed}, PartnerID: 2},
			{PlayerID: 2, CGELogin: "A2", Rating: 1510, Modes: []PreferenceMode{Mode1v1}, FallbackModes: []PreferenceMode{Mode2v2Fixed}, PartnerID: 1},
		}
		res := Match(entries, DefaultConfig(), rand.New(rand.NewPCG(5, 6)))
		if len(res.Matches) != 1 || res.Matches[0].Mode != Match1v1 {
			t.Fatalf("matches = %+v, want single 1v1 match", res.Matches)
		}
	})

	t.Run("both partners tie 2v2_fixed and 1v1 in preferred so they team up in 2v2", func(t *testing.T) {
		entries := []Entry{
			{PlayerID: 1, CGELogin: "A1", Rating: 1500, Modes: []PreferenceMode{Mode1v1, Mode2v2Fixed}, PartnerID: 2},
			{PlayerID: 2, CGELogin: "A2", Rating: 1510, Modes: []PreferenceMode{Mode1v1, Mode2v2Fixed}, PartnerID: 1},
			{PlayerID: 3, CGELogin: "B1", Rating: 1500, Modes: []PreferenceMode{Mode2v2Random}},
			{PlayerID: 4, CGELogin: "B2", Rating: 1510, Modes: []PreferenceMode{Mode2v2Random}},
		}
		res := Match(entries, DefaultConfig(), rand.New(rand.NewPCG(5, 6)))
		if len(res.Matches) != 1 || res.Matches[0].Mode != Match2v2 {
			t.Fatalf("matches = %+v, want 2v2 match when both tie 2v2_fixed=1v1", res.Matches)
		}
	})

	t.Run("fixed pair falls back to 1v1 when no 2v2 opponents exist", func(t *testing.T) {
		entries := []Entry{
			{PlayerID: 1, CGELogin: "A1", Rating: 1500, Modes: []PreferenceMode{Mode2v2Fixed, Mode1v1}, PartnerID: 2},
			{PlayerID: 2, CGELogin: "A2", Rating: 1510, Modes: []PreferenceMode{Mode2v2Fixed, Mode1v1}, PartnerID: 1},
		}
		res := Match(entries, DefaultConfig(), rand.New(rand.NewPCG(7, 8)))
		if len(res.Matches) != 1 || res.Matches[0].Mode != Match1v1 {
			t.Fatalf("matches = %+v, want fallback 1v1 match", res.Matches)
		}
	})

	t.Run("non-mutual fixed partner is ignored", func(t *testing.T) {
		entries := []Entry{
			{PlayerID: 1, CGELogin: "A1", Rating: 1500, Modes: []PreferenceMode{Mode2v2Fixed}, PartnerID: 2},
			{PlayerID: 2, CGELogin: "A2", Rating: 1510, Modes: []PreferenceMode{Mode2v2Random}},
			{PlayerID: 3, CGELogin: "B1", Rating: 1500, Modes: []PreferenceMode{Mode2v2Random}},
			{PlayerID: 4, CGELogin: "B2", Rating: 1510, Modes: []PreferenceMode{Mode2v2Random}},
		}
		res := Match(entries, DefaultConfig(), rand.New(rand.NewPCG(9, 10)))
		if len(res.Matches) != 0 {
			t.Errorf("got %d matches, want 0 (player 1 only selected non-mutual 2v2_fixed)", len(res.Matches))
		}
	})
}

func TestMatchPrefers3pOverLeavingPlayerUnmatched(t *testing.T) {
	entries := []Entry{
		{PlayerID: 1, CGELogin: "P1", Rating: 1500, Modes: []PreferenceMode{Mode1v1, Mode3p}},
		{PlayerID: 2, CGELogin: "P2", Rating: 1510, Modes: []PreferenceMode{Mode1v1, Mode3p}},
		{PlayerID: 3, CGELogin: "P3", Rating: 1520, Modes: []PreferenceMode{Mode1v1, Mode3p}},
	}
	res := Match(entries, DefaultConfig(), rand.New(rand.NewPCG(11, 12)))
	if len(res.Matches) != 1 || res.Matches[0].Mode != Match3p || len(res.Unmatched) != 0 {
		t.Fatalf("got matches=%+v unmatched=%d, want one 3p match with 0 unmatched", res.Matches, len(res.Unmatched))
	}
}

func TestMatch2v2SeatingPolicies(t *testing.T) {
	entries := []Entry{
		{PlayerID: 1, CGELogin: "A1", Rating: 1500, Modes: []PreferenceMode{Mode2v2Fixed}, PartnerID: 2},
		{PlayerID: 2, CGELogin: "A2", Rating: 1500, Modes: []PreferenceMode{Mode2v2Fixed}, PartnerID: 1},
		{PlayerID: 3, CGELogin: "B1", Rating: 1500, Modes: []PreferenceMode{Mode2v2Fixed}, PartnerID: 4},
		{PlayerID: 4, CGELogin: "B2", Rating: 1500, Modes: []PreferenceMode{Mode2v2Fixed}, PartnerID: 3},
	}

	t.Run("abab alternates teams", func(t *testing.T) {
		res := Match(entries, Config{Seating2v2: SeatingABAB}, rand.New(rand.NewPCG(1, 2)))
		p := res.Matches[0].Players
		if p[0].Team != p[2].Team || p[1].Team != p[3].Team || p[0].Team == p[1].Team {
			t.Errorf("ABAB teams = [%d %d %d %d], want alternating", p[0].Team, p[1].Team, p[2].Team, p[3].Team)
		}
	})

	t.Run("abba seats second team back to back", func(t *testing.T) {
		res := Match(entries, Config{Seating2v2: SeatingABBA}, rand.New(rand.NewPCG(1, 2)))
		p := res.Matches[0].Players
		if p[0].Team != p[3].Team || p[1].Team != p[2].Team || p[0].Team == p[1].Team {
			t.Errorf("ABBA teams = [%d %d %d %d], want ABBA", p[0].Team, p[1].Team, p[2].Team, p[3].Team)
		}
	})
}

func TestMatchTiedPreferredModesVaryRandomlyAndBeatFallback(t *testing.T) {
	// 4 equal-rated players with 1v1 = 4p (Preferred) and 2v2_random (Fallback).
	entries := []Entry{
		{PlayerID: 1, CGELogin: "P1", Rating: 1500, Modes: []PreferenceMode{Mode1v1, Mode4p}, FallbackModes: []PreferenceMode{Mode2v2Random}},
		{PlayerID: 2, CGELogin: "P2", Rating: 1500, Modes: []PreferenceMode{Mode1v1, Mode4p}, FallbackModes: []PreferenceMode{Mode2v2Random}},
		{PlayerID: 3, CGELogin: "P3", Rating: 1500, Modes: []PreferenceMode{Mode1v1, Mode4p}, FallbackModes: []PreferenceMode{Mode2v2Random}},
		{PlayerID: 4, CGELogin: "P4", Rating: 1500, Modes: []PreferenceMode{Mode1v1, Mode4p}, FallbackModes: []PreferenceMode{Mode2v2Random}},
	}
	seen1v1, seen4p := false, false
	for seed := uint64(1); seed <= 30; seed++ {
		res := Match(entries, DefaultConfig(), rand.New(rand.NewPCG(seed, seed+1)))
		for _, m := range res.Matches {
			switch m.Mode {
			case Match1v1:
				seen1v1 = true
			case Match4p:
				seen4p = true
			default:
				t.Fatalf("seed %d chose fallback mode %q when preferred modes fit", seed, m.Mode)
			}
		}
	}
	if !seen1v1 || !seen4p {
		t.Errorf("across 30 seeds saw 1v1=%v 4p=%v, want both chosen randomly", seen1v1, seen4p)
	}
}

func TestMatchOrderedMutualPartnersAndNoForceRandom(t *testing.T) {
	t.Run("prefers higher mutual partner rank and falls through when #1 is absent", func(t *testing.T) {
		// P1 prefers [P2, P3]; both P2 and P3 prefer [P1]; P4 and P5 are 2v2_random opponents.
		entries := []Entry{
			{PlayerID: 1, CGELogin: "P1", Rating: 1500, Modes: []PreferenceMode{Mode2v2Fixed}, PartnerIDs: []int64{2, 3}},
			{PlayerID: 2, CGELogin: "P2", Rating: 1500, Modes: []PreferenceMode{Mode2v2Fixed}, PartnerIDs: []int64{1}},
			{PlayerID: 3, CGELogin: "P3", Rating: 1500, Modes: []PreferenceMode{Mode2v2Fixed}, PartnerIDs: []int64{1}},
			{PlayerID: 4, CGELogin: "P4", Rating: 1500, Modes: []PreferenceMode{Mode2v2Random}},
			{PlayerID: 5, CGELogin: "P5", Rating: 1500, Modes: []PreferenceMode{Mode2v2Random}},
		}
		res := Match(entries, DefaultConfig(), rand.New(rand.NewPCG(1, 2)))
		if len(res.Matches) != 1 || res.Matches[0].Mode != Match2v2 {
			t.Fatalf("matches = %+v, want 1 2v2 match", res.Matches)
		}
		teamOf := make(map[int64]int)
		for _, p := range res.Matches[0].Players {
			teamOf[p.PlayerID] = p.Team
		}
		if teamOf[1] == 0 || teamOf[1] != teamOf[2] {
			t.Errorf("expected P1 paired with #1 partner P2, got teams %v", teamOf)
		}

		// Now remove P2: P1 should fall through to mutual #2 partner P3.
		res2 := Match(entries[0:1], DefaultConfig(), nil)
		_ = res2
		withoutP2 := []Entry{entries[0], entries[2], entries[3], entries[4]}
		res3 := Match(withoutP2, DefaultConfig(), rand.New(rand.NewPCG(1, 2)))
		if len(res3.Matches) != 1 || res3.Matches[0].Mode != Match2v2 {
			t.Fatalf("without P2 matches = %+v, want 1 2v2 match", res3.Matches)
		}
		teamOf3 := make(map[int64]int)
		for _, p := range res3.Matches[0].Players {
			teamOf3[p.PlayerID] = p.Team
		}
		if teamOf3[1] == 0 || teamOf3[1] != teamOf3[3] {
			t.Errorf("expected P1 paired with fallback #2 partner P3, got teams %v", teamOf3)
		}
	})

	t.Run("one-sided partner list cannot force a 2v2_random player into a fixed team", func(t *testing.T) {
		entries := []Entry{
			{PlayerID: 1, CGELogin: "P1", Rating: 1400, Modes: []PreferenceMode{Mode2v2Fixed}, PartnerIDs: []int64{2}},
			{PlayerID: 2, CGELogin: "TopPlayer", Rating: 1900, Modes: []PreferenceMode{Mode2v2Random}},
			{PlayerID: 3, CGELogin: "P3", Rating: 1500, Modes: []PreferenceMode{Mode2v2Random}},
			{PlayerID: 4, CGELogin: "P4", Rating: 1500, Modes: []PreferenceMode{Mode2v2Random}},
		}
		res := Match(entries, DefaultConfig(), rand.New(rand.NewPCG(1, 2)))
		if len(res.Matches) != 0 {
			t.Fatalf("expected 0 matches (only 3 random players and no mutual fixed pair), got %+v", res.Matches)
		}
	})
}
