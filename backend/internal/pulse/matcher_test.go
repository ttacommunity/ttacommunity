// Tests for TTA Pulse matchmaking: preferences, fixed/random 2v2, priority rules and seating.
package pulse

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
	"time"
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
		{MemberID: 1, Name: "P1", Rating: 1800, Modes: []PreferenceMode{Mode1v1}},
		{MemberID: 2, Name: "P2", Rating: 1200, Modes: []PreferenceMode{Mode1v1}},
		{MemberID: 3, Name: "P3", Rating: 1790, Modes: []PreferenceMode{Mode1v1}},
		{MemberID: 4, Name: "P4", Rating: 1210, Modes: []PreferenceMode{Mode1v1}},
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
		paired[m.Players[0].MemberID] = m.Players[1].MemberID
		paired[m.Players[1].MemberID] = m.Players[0].MemberID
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
			{MemberID: 1, Name: "A1", Rating: 1500, Modes: []PreferenceMode{Mode2v2Fixed, Mode1v1}, PartnerIDs: []int64{2}},
			{MemberID: 2, Name: "A2", Rating: 1520, Modes: []PreferenceMode{Mode1v1, Mode2v2Fixed}, PartnerIDs: []int64{1}},
			{MemberID: 3, Name: "B1", Rating: 1490, Modes: []PreferenceMode{Mode2v2Random}},
			{MemberID: 4, Name: "B2", Rating: 1510, Modes: []PreferenceMode{Mode2v2Random}},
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
			teamOf[p.MemberID] = p.Team
			fixedOf[p.MemberID] = p.IsFixedPair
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
			{MemberID: 1, Name: "A1", Rating: 1500, Modes: []PreferenceMode{Mode1v1}, FallbackModes: []PreferenceMode{Mode2v2Fixed}, PartnerIDs: []int64{2}},
			{MemberID: 2, Name: "A2", Rating: 1510, Modes: []PreferenceMode{Mode1v1}, FallbackModes: []PreferenceMode{Mode2v2Fixed}, PartnerIDs: []int64{1}},
		}
		res := Match(entries, DefaultConfig(), rand.New(rand.NewPCG(5, 6)))
		if len(res.Matches) != 1 || res.Matches[0].Mode != Match1v1 {
			t.Fatalf("matches = %+v, want single 1v1 match", res.Matches)
		}
	})

	t.Run("both partners tie 2v2_fixed and 1v1 in preferred so they team up in 2v2", func(t *testing.T) {
		entries := []Entry{
			{MemberID: 1, Name: "A1", Rating: 1500, Modes: []PreferenceMode{Mode1v1, Mode2v2Fixed}, PartnerIDs: []int64{2}},
			{MemberID: 2, Name: "A2", Rating: 1510, Modes: []PreferenceMode{Mode1v1, Mode2v2Fixed}, PartnerIDs: []int64{1}},
			{MemberID: 3, Name: "B1", Rating: 1500, Modes: []PreferenceMode{Mode2v2Random}},
			{MemberID: 4, Name: "B2", Rating: 1510, Modes: []PreferenceMode{Mode2v2Random}},
		}
		res := Match(entries, DefaultConfig(), rand.New(rand.NewPCG(5, 6)))
		if len(res.Matches) != 1 || res.Matches[0].Mode != Match2v2 {
			t.Fatalf("matches = %+v, want 2v2 match when both tie 2v2_fixed=1v1", res.Matches)
		}
	})

	t.Run("fixed pair falls back to 1v1 when no 2v2 opponents exist", func(t *testing.T) {
		entries := []Entry{
			{MemberID: 1, Name: "A1", Rating: 1500, Modes: []PreferenceMode{Mode2v2Fixed, Mode1v1}, PartnerIDs: []int64{2}},
			{MemberID: 2, Name: "A2", Rating: 1510, Modes: []PreferenceMode{Mode2v2Fixed, Mode1v1}, PartnerIDs: []int64{1}},
		}
		res := Match(entries, DefaultConfig(), rand.New(rand.NewPCG(7, 8)))
		if len(res.Matches) != 1 || res.Matches[0].Mode != Match1v1 {
			t.Fatalf("matches = %+v, want fallback 1v1 match", res.Matches)
		}
	})

	t.Run("non-mutual fixed partner is ignored", func(t *testing.T) {
		entries := []Entry{
			{MemberID: 1, Name: "A1", Rating: 1500, Modes: []PreferenceMode{Mode2v2Fixed}, PartnerIDs: []int64{2}},
			{MemberID: 2, Name: "A2", Rating: 1510, Modes: []PreferenceMode{Mode2v2Random}},
			{MemberID: 3, Name: "B1", Rating: 1500, Modes: []PreferenceMode{Mode2v2Random}},
			{MemberID: 4, Name: "B2", Rating: 1510, Modes: []PreferenceMode{Mode2v2Random}},
		}
		res := Match(entries, DefaultConfig(), rand.New(rand.NewPCG(9, 10)))
		if len(res.Matches) != 0 {
			t.Errorf("got %d matches, want 0 (player 1 only selected non-mutual 2v2_fixed)", len(res.Matches))
		}
	})
}

func TestMatchPrefers3pOverLeavingPlayerUnmatched(t *testing.T) {
	entries := []Entry{
		{MemberID: 1, Name: "P1", Rating: 1500, Modes: []PreferenceMode{Mode1v1, Mode3p}},
		{MemberID: 2, Name: "P2", Rating: 1510, Modes: []PreferenceMode{Mode1v1, Mode3p}},
		{MemberID: 3, Name: "P3", Rating: 1520, Modes: []PreferenceMode{Mode1v1, Mode3p}},
	}
	res := Match(entries, DefaultConfig(), rand.New(rand.NewPCG(11, 12)))
	if len(res.Matches) != 1 || res.Matches[0].Mode != Match3p || len(res.Unmatched) != 0 {
		t.Fatalf("got matches=%+v unmatched=%d, want one 3p match with 0 unmatched", res.Matches, len(res.Unmatched))
	}
}

func TestMatch2v2SeatingPolicies(t *testing.T) {
	entries := []Entry{
		{MemberID: 1, Name: "A1", Rating: 1500, Modes: []PreferenceMode{Mode2v2Fixed}, PartnerIDs: []int64{2}},
		{MemberID: 2, Name: "A2", Rating: 1500, Modes: []PreferenceMode{Mode2v2Fixed}, PartnerIDs: []int64{1}},
		{MemberID: 3, Name: "B1", Rating: 1500, Modes: []PreferenceMode{Mode2v2Fixed}, PartnerIDs: []int64{4}},
		{MemberID: 4, Name: "B2", Rating: 1500, Modes: []PreferenceMode{Mode2v2Fixed}, PartnerIDs: []int64{3}},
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
		{MemberID: 1, Name: "P1", Rating: 1500, Modes: []PreferenceMode{Mode1v1, Mode4p}, FallbackModes: []PreferenceMode{Mode2v2Random}},
		{MemberID: 2, Name: "P2", Rating: 1500, Modes: []PreferenceMode{Mode1v1, Mode4p}, FallbackModes: []PreferenceMode{Mode2v2Random}},
		{MemberID: 3, Name: "P3", Rating: 1500, Modes: []PreferenceMode{Mode1v1, Mode4p}, FallbackModes: []PreferenceMode{Mode2v2Random}},
		{MemberID: 4, Name: "P4", Rating: 1500, Modes: []PreferenceMode{Mode1v1, Mode4p}, FallbackModes: []PreferenceMode{Mode2v2Random}},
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
			{MemberID: 1, Name: "P1", Rating: 1500, Modes: []PreferenceMode{Mode2v2Fixed}, PartnerIDs: []int64{2, 3}},
			{MemberID: 2, Name: "P2", Rating: 1500, Modes: []PreferenceMode{Mode2v2Fixed}, PartnerIDs: []int64{1}},
			{MemberID: 3, Name: "P3", Rating: 1500, Modes: []PreferenceMode{Mode2v2Fixed}, PartnerIDs: []int64{1}},
			{MemberID: 4, Name: "P4", Rating: 1500, Modes: []PreferenceMode{Mode2v2Random}},
			{MemberID: 5, Name: "P5", Rating: 1500, Modes: []PreferenceMode{Mode2v2Random}},
		}
		res := Match(entries, DefaultConfig(), rand.New(rand.NewPCG(1, 2)))
		if len(res.Matches) != 1 || res.Matches[0].Mode != Match2v2 {
			t.Fatalf("matches = %+v, want 1 2v2 match", res.Matches)
		}
		teamOf := make(map[int64]int)
		for _, p := range res.Matches[0].Players {
			teamOf[p.MemberID] = p.Team
		}
		if teamOf[1] == 0 || teamOf[1] != teamOf[2] {
			t.Errorf("expected P1 paired with #1 partner P2, got teams %v", teamOf)
		}

		// P1 alone plays nobody.
		res2 := Match(entries[0:1], DefaultConfig(), nil)
		if len(res2.Matches) != 0 || len(res2.Unmatched) != 1 || res2.Unmatched[0].MemberID != 1 {
			t.Errorf("P1 alone: matches = %+v, unmatched = %+v; want no match and P1 unmatched", res2.Matches, res2.Unmatched)
		}

		// Now remove P2: P1 should fall through to mutual #2 partner P3.
		withoutP2 := []Entry{entries[0], entries[2], entries[3], entries[4]}
		res3 := Match(withoutP2, DefaultConfig(), rand.New(rand.NewPCG(1, 2)))
		if len(res3.Matches) != 1 || res3.Matches[0].Mode != Match2v2 {
			t.Fatalf("without P2 matches = %+v, want 1 2v2 match", res3.Matches)
		}
		teamOf3 := make(map[int64]int)
		for _, p := range res3.Matches[0].Players {
			teamOf3[p.MemberID] = p.Team
		}
		if teamOf3[1] == 0 || teamOf3[1] != teamOf3[3] {
			t.Errorf("expected P1 paired with fallback #2 partner P3, got teams %v", teamOf3)
		}
	})

	t.Run("one-sided partner list cannot force a 2v2_random player into a fixed team", func(t *testing.T) {
		entries := []Entry{
			{MemberID: 1, Name: "P1", Rating: 1400, Modes: []PreferenceMode{Mode2v2Fixed}, PartnerIDs: []int64{2}},
			{MemberID: 2, Name: "TopPlayer", Rating: 1900, Modes: []PreferenceMode{Mode2v2Random}},
			{MemberID: 3, Name: "P3", Rating: 1500, Modes: []PreferenceMode{Mode2v2Random}},
			{MemberID: 4, Name: "P4", Rating: 1500, Modes: []PreferenceMode{Mode2v2Random}},
		}
		res := Match(entries, DefaultConfig(), rand.New(rand.NewPCG(1, 2)))
		if len(res.Matches) != 0 {
			t.Fatalf("expected 0 matches (only 3 random players and no mutual fixed pair), got %+v", res.Matches)
		}
	})
}

func TestFallbackModesAreUsedOnlyForThoseNoPreferredMatchTakes(t *testing.T) {
	prefer := func(id int64, rating float64, modes []PreferenceMode, fallback ...PreferenceMode) Entry {
		return Entry{MemberID: id, Name: fmt.Sprint("m", id), Rating: rating, Modes: modes, FallbackModes: fallback}
	}
	tests := []struct {
		name      string
		entries   []Entry
		want      []string
		unmatched int
	}{
		{"a preferred 3-player game forms though two could fall back to 1v1", []Entry{
			prefer(1, 1500, []PreferenceMode{Mode3p}, Mode1v1), prefer(2, 1505, []PreferenceMode{Mode3p}, Mode1v1),
			prefer(3, 1900, []PreferenceMode{Mode3p}), prefer(4, 1905, []PreferenceMode{Mode3p}),
		}, []string{"3p"}, 1},
		{"a fallback is used when no preferred game can form", []Entry{
			prefer(1, 1500, []PreferenceMode{Mode3p}, Mode1v1), prefer(2, 1510, []PreferenceMode{Mode1v1}),
		}, []string{"1v1"}, 0},
		{"two who prefer 1v1 play it, not a 2v2 that is only their fallback", []Entry{
			{MemberID: 1, Name: "m1", Rating: 1500, Modes: []PreferenceMode{Mode2v2Fixed}, PartnerIDs: []int64{2}},
			{MemberID: 2, Name: "m2", Rating: 1500, Modes: []PreferenceMode{Mode2v2Fixed}, PartnerIDs: []int64{1}},
			prefer(3, 1100, []PreferenceMode{Mode1v1}, Mode2v2Random), prefer(4, 1100, []PreferenceMode{Mode1v1}, Mode2v2Random),
		}, []string{"1v1"}, 2},
		{"those a preferred game leaves over fall back together", []Entry{
			prefer(1, 1500, []PreferenceMode{Mode1v1}), prefer(2, 1500, []PreferenceMode{Mode1v1}),
			prefer(3, 1500, []PreferenceMode{Mode4p}, Mode1v1), prefer(4, 1500, []PreferenceMode{Mode3p}, Mode1v1),
		}, []string{"1v1", "1v1"}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for seed := uint64(1); seed <= 20; seed++ {
				res := Match(tt.entries, Config{}, rand.New(rand.NewPCG(seed, seed)))
				var got []string
				for _, m := range res.Matches {
					got = append(got, string(m.Mode))
				}
				slices.Sort(got)
				if !slices.Equal(got, tt.want) || len(res.Unmatched) != tt.unmatched {
					t.Fatalf("seed %d: matches %v with %d unmatched, want %v with %d", seed, got, len(res.Unmatched), tt.want, tt.unmatched)
				}
			}
		})
	}
}

func TestRematchAvoidProbDecaysWithGamesAndTime(t *testing.T) {
	immediate := RematchAvoidProb(0, 0)
	if math.Abs(immediate-0.95) > 1e-9 {
		t.Errorf("RematchAvoidProb(0, 0) = %v, want 0.95", immediate)
	}
	afterGames := RematchAvoidProb(3, 0)
	if !(afterGames < immediate && afterGames > 0) {
		t.Errorf("after 3 games = %v, want strictly between 0 and %v", afterGames, immediate)
	}
	afterTime := RematchAvoidProb(0, 24*time.Hour)
	if !(afterTime < immediate && afterTime > 0) {
		t.Errorf("after 24h = %v, want strictly between 0 and %v", afterTime, immediate)
	}
	afterBoth := RematchAvoidProb(3, 24*time.Hour)
	if !(afterBoth < afterGames && afterBoth < afterTime) {
		t.Errorf("after both = %v, want less than games=%v and time=%v", afterBoth, afterGames, afterTime)
	}
}

func TestMatchSitoutPriorityIncludesLeftOutPlayer(t *testing.T) {
	// P1 has lower rating gap from P2 than P2 does from P3, or equal gaps; P3 sat out last slot.
	entries := []Entry{
		{MemberID: 1, Name: "P1", Rating: 1500, Modes: []PreferenceMode{Mode1v1}},
		{MemberID: 2, Name: "P2", Rating: 1505, Modes: []PreferenceMode{Mode1v1}},
		{MemberID: 3, Name: "P3", Rating: 1560, Modes: []PreferenceMode{Mode1v1}, Priority: 1},
	}
	res := Match(entries, DefaultConfig(), rand.New(rand.NewPCG(1, 2)))
	if len(res.Matches) != 1 || len(res.Unmatched) != 1 {
		t.Fatalf("got %d matches, %d unmatched; want 1, 1", len(res.Matches), len(res.Unmatched))
	}
	if res.Unmatched[0].MemberID != 1 {
		t.Errorf("unmatched = %d, want 1 (P3 with sit-out priority must play)", res.Unmatched[0].MemberID)
	}
}

func TestMatchRematchVarianceAvoidsRepeatButNeverBlocksTwoPlayers(t *testing.T) {
	t.Run("two players still play even after just meeting", func(t *testing.T) {
		entries := []Entry{
			{MemberID: 1, Name: "P1", Rating: 1500, Modes: []PreferenceMode{Mode1v1}},
			{MemberID: 2, Name: "P2", Rating: 1500, Modes: []PreferenceMode{Mode1v1}},
		}
		cfg := Config{
			History: map[PairKey]LastMeeting{
				NewPairKey(1, 2): {GamesAfter: 0, Age: 0},
			},
		}
		res := Match(entries, cfg, rand.New(rand.NewPCG(1, 2)))
		if len(res.Matches) != 1 || len(res.Unmatched) != 0 {
			t.Fatalf("got %d matches, %d unmatched; want 1, 0", len(res.Matches), len(res.Unmatched))
		}
	})

	t.Run("four players usually avoid immediate rematch across seeds", func(t *testing.T) {
		// P1&P2 are slightly closer in rating than P2&P3, and P1&P2 just played.
		entries := []Entry{
			{MemberID: 1, Name: "P1", Rating: 1500, Modes: []PreferenceMode{Mode1v1}},
			{MemberID: 2, Name: "P2", Rating: 1502, Modes: []PreferenceMode{Mode1v1}},
			{MemberID: 3, Name: "P3", Rating: 1510, Modes: []PreferenceMode{Mode1v1}},
			{MemberID: 4, Name: "P4", Rating: 1512, Modes: []PreferenceMode{Mode1v1}},
		}
		cfg := Config{
			History: map[PairKey]LastMeeting{
				NewPairKey(1, 2): {GamesAfter: 0, Age: 0},
				NewPairKey(3, 4): {GamesAfter: 0, Age: 0},
			},
		}
		rematches := 0
		const trials = 200
		for seed := uint64(1); seed <= trials; seed++ {
			res := Match(entries, cfg, rand.New(rand.NewPCG(seed, seed+7)))
			for _, m := range res.Matches {
				pk := NewPairKey(m.Players[0].MemberID, m.Players[1].MemberID)
				if pk == NewPairKey(1, 2) || pk == NewPairKey(3, 4) {
					rematches++
					break
				}
			}
		}
		// With p_override=0.95 on both pairs, both would have to fail to trigger for a rematch (~0.25%),
		// well below 20% even if only one triggers.
		if rematches > 25 {
			t.Errorf("rematches = %d/%d, expected strict rating override to avoid most immediate rematches", rematches, trials)
		}
	})
}

func TestMatch2v2RematchAvoidanceSplitsTeamsDifferently(t *testing.T) {
	entries := []Entry{
		{MemberID: 1, Name: "P1", Rating: 1500, Modes: []PreferenceMode{Mode2v2Random}},
		{MemberID: 2, Name: "P2", Rating: 1502, Modes: []PreferenceMode{Mode2v2Random}},
		{MemberID: 3, Name: "P3", Rating: 1504, Modes: []PreferenceMode{Mode2v2Random}},
		{MemberID: 4, Name: "P4", Rating: 1506, Modes: []PreferenceMode{Mode2v2Random}},
	}
	// Default balanced split is (1,4) vs (2,3). Penalize those exact opponent pairs heavily via recent meetings.
	cfg := Config{
		History: map[PairKey]LastMeeting{
			NewPairKey(1, 2): {GamesAfter: 0, Age: 0},
			NewPairKey(1, 3): {GamesAfter: 0, Age: 0},
			NewPairKey(4, 2): {GamesAfter: 0, Age: 0},
			NewPairKey(4, 3): {GamesAfter: 0, Age: 0},
		},
	}
	altSplits := 0
	const trials = 100
	for seed := uint64(1); seed <= trials; seed++ {
		res := Match(entries, cfg, rand.New(rand.NewPCG(seed, seed+13)))
		teamOf := map[int64]int{}
		for _, p := range res.Matches[0].Players {
			teamOf[p.MemberID] = p.Team
		}
		if teamOf[1] != teamOf[4] {
			altSplits++
		}
	}
	if altSplits < 80 {
		t.Errorf("altSplits = %d/%d, want >= 80 to avoid repeated 2v2 opponents", altSplits, trials)
	}
}

func TestMatchUsesFFAFallbackToAvoidStrandingPlayers(t *testing.T) {
	tests := []struct {
		name      string
		entries   []Entry
		wantModes []string
		unmatched int
	}{
		{
			name: "five 1v1 players where three allow 3p fallback form 3p and 1v1 so nobody sits out",
			entries: []Entry{
				{MemberID: 1, Name: "P1", Rating: 1500, Modes: []PreferenceMode{Mode1v1}, FallbackModes: []PreferenceMode{Mode3p}},
				{MemberID: 2, Name: "P2", Rating: 1505, Modes: []PreferenceMode{Mode1v1}, FallbackModes: []PreferenceMode{Mode3p}},
				{MemberID: 3, Name: "P3", Rating: 1510, Modes: []PreferenceMode{Mode1v1}, FallbackModes: []PreferenceMode{Mode3p}},
				{MemberID: 4, Name: "P4", Rating: 1515, Modes: []PreferenceMode{Mode1v1}},
				{MemberID: 5, Name: "P5", Rating: 1520, Modes: []PreferenceMode{Mode1v1}},
			},
			wantModes: []string{"1v1", "3p"},
			unmatched: 0,
		},
		{
			name: "three 1v1 players who all allow 3p fallback form a 3p game",
			entries: []Entry{
				{MemberID: 1, Name: "P1", Rating: 1500, Modes: []PreferenceMode{Mode1v1}, FallbackModes: []PreferenceMode{Mode3p}},
				{MemberID: 2, Name: "P2", Rating: 1510, Modes: []PreferenceMode{Mode1v1}, FallbackModes: []PreferenceMode{Mode3p}},
				{MemberID: 3, Name: "P3", Rating: 1520, Modes: []PreferenceMode{Mode1v1}, FallbackModes: []PreferenceMode{Mode3p}},
			},
			wantModes: []string{"3p"},
			unmatched: 0,
		},
		{
			name: "four players where two prefer 4p and two prefer 1v1 with 4p fallback form a 4p game",
			entries: []Entry{
				{MemberID: 1, Name: "P1", Rating: 1500, Modes: []PreferenceMode{Mode1v1}, FallbackModes: []PreferenceMode{Mode4p}},
				{MemberID: 2, Name: "P2", Rating: 1505, Modes: []PreferenceMode{Mode1v1}, FallbackModes: []PreferenceMode{Mode4p}},
				{MemberID: 3, Name: "P3", Rating: 1510, Modes: []PreferenceMode{Mode4p}},
				{MemberID: 4, Name: "P4", Rating: 1515, Modes: []PreferenceMode{Mode4p}},
			},
			wantModes: []string{"4p"},
			unmatched: 0,
		},
		{
			name: "five 1v1 players where four allow 4p fallback keep two 1v1s because 4p does not seat more players",
			entries: []Entry{
				{MemberID: 1, Name: "P1", Rating: 1500, Modes: []PreferenceMode{Mode1v1}, FallbackModes: []PreferenceMode{Mode4p}},
				{MemberID: 2, Name: "P2", Rating: 1505, Modes: []PreferenceMode{Mode1v1}, FallbackModes: []PreferenceMode{Mode4p}},
				{MemberID: 3, Name: "P3", Rating: 1510, Modes: []PreferenceMode{Mode1v1}, FallbackModes: []PreferenceMode{Mode4p}},
				{MemberID: 4, Name: "P4", Rating: 1515, Modes: []PreferenceMode{Mode1v1}, FallbackModes: []PreferenceMode{Mode4p}},
				{MemberID: 5, Name: "P5", Rating: 1520, Modes: []PreferenceMode{Mode1v1}},
			},
			wantModes: []string{"1v1", "1v1"},
			unmatched: 1,
		},
		{
			name: "five 1v1 players with no 3p or 4p fallback still form two 1v1s and leave one out",
			entries: []Entry{
				{MemberID: 1, Name: "P1", Rating: 1500, Modes: []PreferenceMode{Mode1v1}},
				{MemberID: 2, Name: "P2", Rating: 1505, Modes: []PreferenceMode{Mode1v1}},
				{MemberID: 3, Name: "P3", Rating: 1510, Modes: []PreferenceMode{Mode1v1}},
				{MemberID: 4, Name: "P4", Rating: 1515, Modes: []PreferenceMode{Mode1v1}},
				{MemberID: 5, Name: "P5", Rating: 1520, Modes: []PreferenceMode{Mode1v1}},
			},
			wantModes: []string{"1v1", "1v1"},
			unmatched: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for seed := uint64(1); seed <= 20; seed++ {
				res := Match(tt.entries, DefaultConfig(), rand.New(rand.NewPCG(seed, seed+3)))
				var got []string
				for _, m := range res.Matches {
					got = append(got, string(m.Mode))
				}
				slices.Sort(got)
				if !slices.Equal(got, tt.wantModes) || len(res.Unmatched) != tt.unmatched {
					t.Fatalf("seed %d: matches %v with %d unmatched, want %v with %d", seed, got, len(res.Unmatched), tt.wantModes, tt.unmatched)
				}
			}
		})
	}
}

func TestMatchAvoidsGreedyMiddlePeeling(t *testing.T) {
	makeEntries := func(mode PreferenceMode, ratings ...float64) []Entry {
		out := make([]Entry, len(ratings))
		for i, r := range ratings {
			out[i] = Entry{MemberID: int64(i + 1), Name: fmt.Sprintf("P%d", i+1), Rating: r, Modes: []PreferenceMode{mode}}
		}
		return out
	}
	maxSpread := func(res Result, entries []Entry) float64 {
		rating := make(map[int64]float64, len(entries))
		for _, e := range entries {
			rating[e.MemberID] = e.Rating
		}
		worst := 0.0
		for _, m := range res.Matches {
			lo, hi := math.Inf(1), math.Inf(-1)
			for _, p := range m.Players {
				r := rating[p.MemberID]
				lo = math.Min(lo, r)
				hi = math.Max(hi, r)
			}
			worst = math.Max(worst, hi-lo)
		}
		return worst
	}
	tests := []struct {
		name          string
		entries       []Entry
		wantMatches   int
		wantUnmatched int
		wantMaxSpread float64
		wantSeatedIDs []int64
	}{
		{
			name:          "1v1 four players avoid peeling middle pair",
			entries:       makeEntries(Mode1v1, 1300, 1500, 1600, 1800),
			wantMatches:   2,
			wantUnmatched: 0,
			wantMaxSpread: 200,
		},
		{
			name:          "1v1 six players partition contiguously",
			entries:       makeEntries(Mode1v1, 1200, 1450, 1500, 1520, 1600, 1900),
			wantMatches:   3,
			wantUnmatched: 0,
			wantMaxSpread: 300,
		},
		{
			name:          "1v1 five players with equal priority skip an extreme",
			entries:       makeEntries(Mode1v1, 1300, 1550, 1600, 1850, 2200),
			wantMatches:   2,
			wantUnmatched: 1,
			wantMaxSpread: 350,
		},
		{
			name: "1v1 five players seat priority player and sit out far outlier",
			entries: []Entry{
				{MemberID: 1, Name: "P1", Rating: 1300, Modes: []PreferenceMode{Mode1v1}, Priority: 1},
				{MemberID: 2, Name: "P2", Rating: 1550, Modes: []PreferenceMode{Mode1v1}},
				{MemberID: 3, Name: "P3", Rating: 1600, Modes: []PreferenceMode{Mode1v1}},
				{MemberID: 4, Name: "P4", Rating: 1850, Modes: []PreferenceMode{Mode1v1}},
				{MemberID: 5, Name: "P5", Rating: 2200, Modes: []PreferenceMode{Mode1v1}},
			},
			wantMatches:   2,
			wantUnmatched: 1,
			wantMaxSpread: 250,
			wantSeatedIDs: []int64{1},
		},
		{
			name:          "3p six players partition into two contiguous tables",
			entries:       makeEntries(Mode3p, 1100, 1450, 1500, 1520, 1550, 1900),
			wantMatches:   2,
			wantUnmatched: 0,
			wantMaxSpread: 400,
		},
		{
			name:          "4p eight players partition into two contiguous tables",
			entries:       makeEntries(Mode4p, 1100, 1400, 1480, 1500, 1510, 1520, 1600, 1900),
			wantMatches:   2,
			wantUnmatched: 0,
			wantMaxSpread: 400,
		},
		{
			name:          "2v2 random eight players partition into two contiguous tables",
			entries:       makeEntries(Mode2v2Random, 1100, 1400, 1480, 1500, 1510, 1520, 1600, 1900),
			wantMatches:   2,
			wantUnmatched: 0,
			wantMaxSpread: 400,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res := Match(tc.entries, DefaultConfig(), rand.New(rand.NewPCG(42, 99)))
			if len(res.Matches) != tc.wantMatches || len(res.Unmatched) != tc.wantUnmatched {
				t.Fatalf("got %d matches, %d unmatched; want %d, %d", len(res.Matches), len(res.Unmatched), tc.wantMatches, tc.wantUnmatched)
			}
			if got := maxSpread(res, tc.entries); got > tc.wantMaxSpread {
				t.Errorf("max rating spread = %.0f, want <= %.0f (matches: %+v)", got, tc.wantMaxSpread, res.Matches)
			}
			for _, id := range tc.wantSeatedIDs {
				seated := false
				for _, m := range res.Matches {
					for _, p := range m.Players {
						if p.MemberID == id {
							seated = true
						}
					}
				}
				if !seated {
					t.Errorf("priority player %d was left unmatched", id)
				}
			}
		})
	}
}

func TestMatchSealedSeparatesCalibratedAndUncalibrated(t *testing.T) {
	mk := func(id int64, r float64, cal bool, mode PreferenceMode, prio int) Entry {
		return Entry{MemberID: id, Name: fmt.Sprintf("P%d", id), Rating: r, Calibrated: cal, Modes: []PreferenceMode{mode}, Priority: prio}
	}
	sameCal := func(m MatchProposal, byID map[int64]Entry) bool {
		first := byID[m.Players[0].MemberID].Calibrated
		for _, p := range m.Players[1:] {
			if byID[p.MemberID].Calibrated != first {
				return false
			}
		}
		return true
	}
	toMap := func(entries []Entry) map[int64]Entry {
		out := make(map[int64]Entry, len(entries))
		for _, e := range entries {
			out[e.MemberID] = e
		}
		return out
	}

	t.Run("1v1 interleaved ratings separate when sealed and pair closest when open", func(t *testing.T) {
		entries := []Entry{
			mk(1, 1620, false, Mode1v1, 0),
			mk(2, 1630, true, Mode1v1, 0),
			mk(3, 1640, false, Mode1v1, 0),
			mk(4, 1650, true, Mode1v1, 0),
		}
		byID := toMap(entries)
		sealed := Match(entries, Config{Seating2v2: SeatingRandom, SeparateCalibrated: true}, rand.New(rand.NewPCG(1, 2)))
		if len(sealed.Matches) != 2 || len(sealed.Unmatched) != 0 {
			t.Fatalf("sealed: got %d matches, %d unmatched", len(sealed.Matches), len(sealed.Unmatched))
		}
		for _, m := range sealed.Matches {
			if !sameCal(m, byID) {
				t.Errorf("sealed mixed calibrated and uncalibrated players: %+v", m.Players)
			}
		}
		open := Match(entries, DefaultConfig(), rand.New(rand.NewPCG(1, 2)))
		if len(open.Matches) != 2 {
			t.Fatalf("open: got %d matches", len(open.Matches))
		}
		mixedCount := 0
		for _, m := range open.Matches {
			if !sameCal(m, byID) {
				mixedCount++
			}
		}
		if mixedCount != 2 {
			t.Errorf("open: expected closest-rating pairs to mix, got %d mixed matches", mixedCount)
		}
	})

	t.Run("3p interleaved ratings separate into calibrated and uncalibrated tables", func(t *testing.T) {
		entries := []Entry{
			mk(1, 1500, true, Mode3p, 0),
			mk(2, 1510, false, Mode3p, 0),
			mk(3, 1600, true, Mode3p, 0),
			mk(4, 1610, false, Mode3p, 0),
			mk(5, 1700, true, Mode3p, 0),
			mk(6, 1710, false, Mode3p, 0),
		}
		byID := toMap(entries)
		res := Match(entries, Config{Seating2v2: SeatingRandom, SeparateCalibrated: true}, rand.New(rand.NewPCG(3, 4)))
		if len(res.Matches) != 2 || len(res.Unmatched) != 0 {
			t.Fatalf("got %d matches, %d unmatched", len(res.Matches), len(res.Unmatched))
		}
		for _, m := range res.Matches {
			if !sameCal(m, byID) {
				t.Errorf("3p sealed mixed calibrated and uncalibrated players: %+v", m.Players)
			}
		}
	})

	t.Run("two players still match even when one is uncalibrated", func(t *testing.T) {
		entries := []Entry{
			mk(1, 1600, true, Mode1v1, 0),
			mk(2, 1600, false, Mode1v1, 0),
		}
		res := Match(entries, Config{Seating2v2: SeatingRandom, SeparateCalibrated: true}, rand.New(rand.NewPCG(5, 6)))
		if len(res.Matches) != 1 || len(res.Unmatched) != 0 {
			t.Fatalf("got %d matches, %d unmatched; want 1, 0", len(res.Matches), len(res.Unmatched))
		}
	})

	t.Run("extreme rating gap above penalty overrides separation", func(t *testing.T) {
		entries := []Entry{
			mk(1, 2000, true, Mode1v1, 0),
			mk(2, 1990, false, Mode1v1, 0),
			mk(3, 1300, true, Mode1v1, 0),
			mk(4, 1290, false, Mode1v1, 0),
		}
		res := Match(entries, Config{Seating2v2: SeatingRandom, SeparateCalibrated: true}, rand.New(rand.NewPCG(7, 8)))
		if len(res.Matches) != 2 || len(res.Unmatched) != 0 {
			t.Fatalf("got %d matches, %d unmatched", len(res.Matches), len(res.Unmatched))
		}
		byID := toMap(entries)
		for _, m := range res.Matches {
			if math.Abs(byID[m.Players[0].MemberID].Rating-byID[m.Players[1].MemberID].Rating) > 20 {
				t.Errorf("expected rating closeness to override separation on 700pt gap, got %+v", m.Players)
			}
		}
	})

	t.Run("sit-out priority beats separation penalty", func(t *testing.T) {
		entries := []Entry{
			mk(1, 1600, true, Mode1v1, 0),
			mk(2, 1700, true, Mode1v1, 0),
			mk(3, 1650, false, Mode1v1, 1),
		}
		res := Match(entries, Config{Seating2v2: SeatingRandom, SeparateCalibrated: true}, rand.New(rand.NewPCG(9, 10)))
		if len(res.Matches) != 1 || len(res.Unmatched) != 1 {
			t.Fatalf("got %d matches, %d unmatched; want 1, 1", len(res.Matches), len(res.Unmatched))
		}
		if res.Unmatched[0].MemberID == 3 {
			t.Errorf("priority uncalibrated player 3 was left unmatched")
		}
	})
}

func TestMatchQueueWaitPriority(t *testing.T) {
	base := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	at := func(mins int) time.Time { return base.Add(time.Duration(mins) * time.Minute) }
	unmatchedID := func(res Result) int64 {
		if len(res.Unmatched) != 1 {
			t.Fatalf("got %d unmatched, want 1 (%+v)", len(res.Unmatched), res.Unmatched)
		}
		return res.Unmatched[0].MemberID
	}

	t.Run("equal ratings seat the two earliest joiners across seeds", func(t *testing.T) {
		entries := []Entry{
			{MemberID: 1, Name: "P1", Rating: 1500, Modes: []PreferenceMode{Mode1v1}, JoinedAt: at(-25)},
			{MemberID: 2, Name: "P2", Rating: 1500, Modes: []PreferenceMode{Mode1v1}, JoinedAt: at(-20)},
			{MemberID: 3, Name: "P3", Rating: 1500, Modes: []PreferenceMode{Mode1v1}, JoinedAt: at(-1)},
		}
		for seed := uint64(1); seed <= 20; seed++ {
			res := Match(entries, DefaultConfig(), rand.New(rand.NewPCG(seed, seed+5)))
			if got := unmatchedID(res); got != 3 {
				t.Fatalf("seed %d: unmatched = %d, want 3 (latest joiner)", seed, got)
			}
		}
	})

	t.Run("roughly equally fair match favours longer wait over slightly tighter gap", func(t *testing.T) {
		entries := []Entry{
			{MemberID: 1, Name: "P1", Rating: 1500, Modes: []PreferenceMode{Mode1v1}, JoinedAt: at(-25)},
			{MemberID: 2, Name: "P2", Rating: 1525, Modes: []PreferenceMode{Mode1v1}, JoinedAt: at(-2)},
			{MemberID: 3, Name: "P3", Rating: 1535, Modes: []PreferenceMode{Mode1v1}, JoinedAt: at(-1)},
		}
		res := Match(entries, DefaultConfig(), rand.New(rand.NewPCG(1, 2)))
		if got := unmatchedID(res); got != 3 {
			t.Errorf("unmatched = %d, want 3 (P1+P2 should play ahead of slightly tighter P2+P3)", got)
		}
	})

	t.Run("middle-rated latecomer is skipped so earlier joiners play", func(t *testing.T) {
		entries := []Entry{
			{MemberID: 1, Name: "P1", Rating: 1500, Modes: []PreferenceMode{Mode1v1}, JoinedAt: at(-25)},
			{MemberID: 2, Name: "P2", Rating: 1510, Modes: []PreferenceMode{Mode1v1}, JoinedAt: at(-1)},
			{MemberID: 3, Name: "P3", Rating: 1520, Modes: []PreferenceMode{Mode1v1}, JoinedAt: at(-25)},
		}
		res := Match(entries, DefaultConfig(), rand.New(rand.NewPCG(3, 4)))
		if got := unmatchedID(res); got != 2 {
			t.Errorf("unmatched = %d, want 2 (middle latecomer)", got)
		}
	})

	t.Run("large rating gap still overrides wait time for fairness", func(t *testing.T) {
		entries := []Entry{
			{MemberID: 1, Name: "P1", Rating: 1300, Modes: []PreferenceMode{Mode1v1}, JoinedAt: at(-25)},
			{MemberID: 2, Name: "P2", Rating: 1700, Modes: []PreferenceMode{Mode1v1}, JoinedAt: at(-2)},
			{MemberID: 3, Name: "P3", Rating: 1710, Modes: []PreferenceMode{Mode1v1}, JoinedAt: at(-1)},
		}
		res := Match(entries, DefaultConfig(), rand.New(rand.NewPCG(5, 6)))
		if got := unmatchedID(res); got != 1 {
			t.Errorf("unmatched = %d, want 1 (fairer P2+P3 must still beat 400pt gap)", got)
		}
	})

	t.Run("sit-out priority beats queue wait time", func(t *testing.T) {
		entries := []Entry{
			{MemberID: 1, Name: "P1", Rating: 1500, Modes: []PreferenceMode{Mode1v1}, JoinedAt: at(-25)},
			{MemberID: 2, Name: "P2", Rating: 1500, Modes: []PreferenceMode{Mode1v1}, JoinedAt: at(-24)},
			{MemberID: 3, Name: "P3", Rating: 1500, Modes: []PreferenceMode{Mode1v1}, JoinedAt: at(-1), Priority: 1},
		}
		res := Match(entries, DefaultConfig(), rand.New(rand.NewPCG(7, 8)))
		if got := unmatchedID(res); got != 2 {
			t.Errorf("unmatched = %d, want 2 (P3 has sit-out priority and P1 waited longest among remaining)", got)
		}
	})

	t.Run("rematch avoidance beats wait time while keeping longest waiter", func(t *testing.T) {
		entries := []Entry{
			{MemberID: 1, Name: "P1", Rating: 1500, Modes: []PreferenceMode{Mode1v1}, JoinedAt: at(-25)},
			{MemberID: 2, Name: "P2", Rating: 1500, Modes: []PreferenceMode{Mode1v1}, JoinedAt: at(-24)},
			{MemberID: 3, Name: "P3", Rating: 1500, Modes: []PreferenceMode{Mode1v1}, JoinedAt: at(-1)},
		}
		cfg := Config{
			History: map[PairKey]LastMeeting{
				NewPairKey(1, 2): {GamesAfter: 0, Age: 0},
			},
		}
		p2Out := 0
		const trials = 100
		for seed := uint64(1); seed <= trials; seed++ {
			res := Match(entries, cfg, rand.New(rand.NewPCG(seed, seed+11)))
			if got := unmatchedID(res); got == 2 {
				p2Out++
			}
		}
		if p2Out < 80 {
			t.Errorf("P2 unmatched = %d/%d, want >= 80 (avoid P1 vs P2 rematch and keep earliest waiter P1)", p2Out, trials)
		}
	})

	t.Run("3p odd queue skips interior latecomer", func(t *testing.T) {
		entries := []Entry{
			{MemberID: 1, Name: "P1", Rating: 1500, Modes: []PreferenceMode{Mode3p}, JoinedAt: at(-25)},
			{MemberID: 2, Name: "P2", Rating: 1510, Modes: []PreferenceMode{Mode3p}, JoinedAt: at(-1)},
			{MemberID: 3, Name: "P3", Rating: 1520, Modes: []PreferenceMode{Mode3p}, JoinedAt: at(-25)},
			{MemberID: 4, Name: "P4", Rating: 1530, Modes: []PreferenceMode{Mode3p}, JoinedAt: at(-25)},
		}
		res := Match(entries, DefaultConfig(), rand.New(rand.NewPCG(9, 10)))
		if len(res.Matches) != 1 || res.Matches[0].Mode != Match3p {
			t.Fatalf("matches = %+v, want one 3p match", res.Matches)
		}
		if got := unmatchedID(res); got != 2 {
			t.Errorf("unmatched = %d, want 2 (interior latecomer)", got)
		}
	})

	t.Run("2v2 random opponents for fixed pair favour earliest joiners", func(t *testing.T) {
		entries := []Entry{
			{MemberID: 1, Name: "F1", Rating: 1500, Modes: []PreferenceMode{Mode2v2Fixed}, PartnerIDs: []int64{2}, JoinedAt: at(-5)},
			{MemberID: 2, Name: "F2", Rating: 1500, Modes: []PreferenceMode{Mode2v2Fixed}, PartnerIDs: []int64{1}, JoinedAt: at(-5)},
			{MemberID: 3, Name: "R1", Rating: 1500, Modes: []PreferenceMode{Mode2v2Random}, JoinedAt: at(-25)},
			{MemberID: 4, Name: "R2", Rating: 1500, Modes: []PreferenceMode{Mode2v2Random}, JoinedAt: at(-20)},
			{MemberID: 5, Name: "R3", Rating: 1500, Modes: []PreferenceMode{Mode2v2Random}, JoinedAt: at(-1)},
		}
		res := Match(entries, DefaultConfig(), rand.New(rand.NewPCG(13, 14)))
		if len(res.Matches) != 1 || res.Matches[0].Mode != Match2v2 {
			t.Fatalf("matches = %+v, want one 2v2 match", res.Matches)
		}
		if got := unmatchedID(res); got != 5 {
			t.Errorf("unmatched = %d, want 5 (latest random joiner)", got)
		}
	})

	t.Run("tied preferred modes stay random when everyone plays despite staggered join times", func(t *testing.T) {
		entries := []Entry{
			{MemberID: 1, Name: "P1", Rating: 1500, Modes: []PreferenceMode{Mode1v1, Mode4p}, JoinedAt: at(-25)},
			{MemberID: 2, Name: "P2", Rating: 1500, Modes: []PreferenceMode{Mode1v1, Mode4p}, JoinedAt: at(-15)},
			{MemberID: 3, Name: "P3", Rating: 1500, Modes: []PreferenceMode{Mode1v1, Mode4p}, JoinedAt: at(-5)},
			{MemberID: 4, Name: "P4", Rating: 1500, Modes: []PreferenceMode{Mode1v1, Mode4p}, JoinedAt: at(-1)},
		}
		seen1v1, seen4p := false, false
		for seed := uint64(1); seed <= 30; seed++ {
			res := Match(entries, DefaultConfig(), rand.New(rand.NewPCG(seed, seed+1)))
			for _, m := range res.Matches {
				if m.Mode == Match1v1 {
					seen1v1 = true
				} else if m.Mode == Match4p {
					seen4p = true
				}
			}
		}
		if !seen1v1 || !seen4p {
			t.Errorf("across 30 seeds saw 1v1=%v 4p=%v, want both chosen randomly", seen1v1, seen4p)
		}
	})

	t.Run("empty-slot priority scales gradually at one-third per cycle", func(t *testing.T) {
		cases := []struct {
			name          string
			entries       []Entry
			wantUnmatched int64
		}{
			{
				name: "1 empty slot (~167) beats 110pt rating gap difference",
				entries: []Entry{
					{MemberID: 1, Name: "P1", Rating: 1500, Modes: []PreferenceMode{Mode1v1}, EmptySlots: 1},
					{MemberID: 2, Name: "P2", Rating: 1620, Modes: []PreferenceMode{Mode1v1}},
					{MemberID: 3, Name: "P3", Rating: 1630, Modes: []PreferenceMode{Mode1v1}},
				},
				wantUnmatched: 3,
			},
			{
				name: "1 empty slot (~167) does not break 590pt rating gap difference",
				entries: []Entry{
					{MemberID: 1, Name: "P1", Rating: 1200, Modes: []PreferenceMode{Mode1v1}, EmptySlots: 1},
					{MemberID: 2, Name: "P2", Rating: 1800, Modes: []PreferenceMode{Mode1v1}},
					{MemberID: 3, Name: "P3", Rating: 1810, Modes: []PreferenceMode{Mode1v1}},
				},
				wantUnmatched: 1,
			},
			{
				name: "2 empty slots (~334) beat 290pt rating gap difference",
				entries: []Entry{
					{MemberID: 1, Name: "P1", Rating: 1500, Modes: []PreferenceMode{Mode1v1}, EmptySlots: 2},
					{MemberID: 2, Name: "P2", Rating: 1800, Modes: []PreferenceMode{Mode1v1}},
					{MemberID: 3, Name: "P3", Rating: 1810, Modes: []PreferenceMode{Mode1v1}},
				},
				wantUnmatched: 3,
			},
			{
				name: "2 empty slots (~334) do not break 450pt rating gap difference",
				entries: []Entry{
					{MemberID: 1, Name: "P1", Rating: 1200, Modes: []PreferenceMode{Mode1v1}, EmptySlots: 2},
					{MemberID: 2, Name: "P2", Rating: 1660, Modes: []PreferenceMode{Mode1v1}},
					{MemberID: 3, Name: "P3", Rating: 1670, Modes: []PreferenceMode{Mode1v1}},
				},
				wantUnmatched: 1,
			},
			{
				name: "3 empty slots (500 cap) beat 450pt rating gap difference",
				entries: []Entry{
					{MemberID: 1, Name: "P1", Rating: 1500, Modes: []PreferenceMode{Mode1v1}, EmptySlots: 3},
					{MemberID: 2, Name: "P2", Rating: 1960, Modes: []PreferenceMode{Mode1v1}},
					{MemberID: 3, Name: "P3", Rating: 1970, Modes: []PreferenceMode{Mode1v1}},
				},
				wantUnmatched: 3,
			},
			{
				name: "5 empty slots stay capped at 500 and do not beat 550pt gap difference",
				entries: []Entry{
					{MemberID: 1, Name: "P1", Rating: 1200, Modes: []PreferenceMode{Mode1v1}, EmptySlots: 5},
					{MemberID: 2, Name: "P2", Rating: 1760, Modes: []PreferenceMode{Mode1v1}},
					{MemberID: 3, Name: "P3", Rating: 1770, Modes: []PreferenceMode{Mode1v1}},
				},
				wantUnmatched: 1,
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				res := Match(tc.entries, DefaultConfig(), rand.New(rand.NewPCG(17, 19)))
				if got := unmatchedID(res); got != tc.wantUnmatched {
					t.Errorf("unmatched = %d, want %d", got, tc.wantUnmatched)
				}
			})
		}
	})

	t.Run("full sit-out priority beats empty-slot waits", func(t *testing.T) {
		cases := []struct {
			name          string
			entries       []Entry
			wantUnmatched int64
		}{
			{
				name: "one empty-slot waiter and full sit-out both play ahead of newcomer",
				entries: []Entry{
					{MemberID: 1, Name: "P1", Rating: 1500, Modes: []PreferenceMode{Mode1v1}, EmptySlots: 1},
					{MemberID: 2, Name: "P2", Rating: 1500, Modes: []PreferenceMode{Mode1v1}},
					{MemberID: 3, Name: "P3", Rating: 1500, Modes: []PreferenceMode{Mode1v1}, Priority: 1},
				},
				wantUnmatched: 2,
			},
			{
				name: "full sit-out always plays ahead of two single empty-slot waiters",
				entries: []Entry{
					{MemberID: 1, Name: "P1", Rating: 1500, Modes: []PreferenceMode{Mode1v1}, EmptySlots: 1},
					{MemberID: 2, Name: "P2", Rating: 1500, Modes: []PreferenceMode{Mode1v1}, EmptySlots: 1},
					{MemberID: 3, Name: "P3", Rating: 1500, Modes: []PreferenceMode{Mode1v1}, Priority: 1},
				},
				wantUnmatched: 2,
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				entries := tc.entries
				if tc.name == "full sit-out always plays ahead of two single empty-slot waiters" {
					for seed := uint64(1); seed <= 20; seed++ {
						res := Match(entries, DefaultConfig(), rand.New(rand.NewPCG(seed, seed+3)))
						if got := unmatchedID(res); got == 3 {
							t.Fatalf("seed %d: full sit-out player 3 was left unmatched", seed)
						}
					}
					return
				}
				res := Match(entries, DefaultConfig(), rand.New(rand.NewPCG(23, 29)))
				if got := unmatchedID(res); got != tc.wantUnmatched {
					t.Errorf("unmatched = %d, want %d", got, tc.wantUnmatched)
				}
			})
		}
	})
}

func TestMatchTimeoutLowPriority(t *testing.T) {
	base := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	at := func(mins int) time.Time { return base.Add(time.Duration(mins) * time.Minute) }

	cases := []struct {
		name          string
		entries       []Entry
		cfg           Config
		wantMatches   int
		wantUnmatched []int64
	}{
		{
			name: "1v1 odd pool sits out low-priority player regardless of rating, priority, empty slots and wait",
			entries: []Entry{
				{MemberID: 1, Name: "Low", Rating: 1500, Modes: []PreferenceMode{Mode1v1}, Priority: 5, EmptySlots: 3, JoinedAt: at(-25), LowPriority: true},
				{MemberID: 2, Name: "CleanA", Rating: 1500, Modes: []PreferenceMode{Mode1v1}, JoinedAt: at(-1)},
				{MemberID: 3, Name: "CleanB", Rating: 2200, Modes: []PreferenceMode{Mode1v1}, JoinedAt: at(-1)},
			},
			cfg:           Config{Seating2v2: SeatingRandom, SeparateCalibrated: true},
			wantMatches:   1,
			wantUnmatched: []int64{1},
		},
		{
			name: "1v1 even pool still matches low-priority player when nobody sits out",
			entries: []Entry{
				{MemberID: 1, Name: "Low", Rating: 1500, Modes: []PreferenceMode{Mode1v1}, LowPriority: true},
				{MemberID: 2, Name: "CleanA", Rating: 1500, Modes: []PreferenceMode{Mode1v1}},
				{MemberID: 3, Name: "CleanB", Rating: 1600, Modes: []PreferenceMode{Mode1v1}},
				{MemberID: 4, Name: "CleanC", Rating: 1700, Modes: []PreferenceMode{Mode1v1}},
			},
			wantMatches:   2,
			wantUnmatched: nil,
		},
		{
			name: "1v1 5p pool skips low-priority player sitting in the rating middle",
			entries: []Entry{
				{MemberID: 1, Name: "C1", Rating: 1400, Modes: []PreferenceMode{Mode1v1}},
				{MemberID: 2, Name: "C2", Rating: 1450, Modes: []PreferenceMode{Mode1v1}},
				{MemberID: 3, Name: "LowMid", Rating: 1500, Modes: []PreferenceMode{Mode1v1}, Priority: 3, JoinedAt: at(-25), LowPriority: true},
				{MemberID: 4, Name: "C3", Rating: 1550, Modes: []PreferenceMode{Mode1v1}},
				{MemberID: 5, Name: "C4", Rating: 1600, Modes: []PreferenceMode{Mode1v1}},
			},
			wantMatches:   2,
			wantUnmatched: []int64{3},
		},
		{
			name: "3p 4p pool sits out low-priority player",
			entries: []Entry{
				{MemberID: 1, Name: "Low", Rating: 1500, Modes: []PreferenceMode{Mode3p}, Priority: 4, JoinedAt: at(-25), LowPriority: true},
				{MemberID: 2, Name: "C1", Rating: 1500, Modes: []PreferenceMode{Mode3p}, JoinedAt: at(-1)},
				{MemberID: 3, Name: "C2", Rating: 1800, Modes: []PreferenceMode{Mode3p}, JoinedAt: at(-1)},
				{MemberID: 4, Name: "C3", Rating: 2100, Modes: []PreferenceMode{Mode3p}, JoinedAt: at(-1)},
			},
			wantMatches:   1,
			wantUnmatched: []int64{1},
		},
		{
			name: "4p 5p pool sits out low-priority player",
			entries: []Entry{
				{MemberID: 1, Name: "Low", Rating: 1500, Modes: []PreferenceMode{Mode4p}, Priority: 4, JoinedAt: at(-25), LowPriority: true},
				{MemberID: 2, Name: "C1", Rating: 1400, Modes: []PreferenceMode{Mode4p}},
				{MemberID: 3, Name: "C2", Rating: 1500, Modes: []PreferenceMode{Mode4p}},
				{MemberID: 4, Name: "C3", Rating: 1700, Modes: []PreferenceMode{Mode4p}},
				{MemberID: 5, Name: "C4", Rating: 2000, Modes: []PreferenceMode{Mode4p}},
			},
			wantMatches:   1,
			wantUnmatched: []int64{1},
		},
		{
			name: "2v2 random 5p pool sits out low-priority player",
			entries: []Entry{
				{MemberID: 1, Name: "Low", Rating: 1500, Modes: []PreferenceMode{Mode2v2Random}, Priority: 4, JoinedAt: at(-25), LowPriority: true},
				{MemberID: 2, Name: "C1", Rating: 1400, Modes: []PreferenceMode{Mode2v2Random}},
				{MemberID: 3, Name: "C2", Rating: 1500, Modes: []PreferenceMode{Mode2v2Random}},
				{MemberID: 4, Name: "C3", Rating: 1700, Modes: []PreferenceMode{Mode2v2Random}},
				{MemberID: 5, Name: "C4", Rating: 2000, Modes: []PreferenceMode{Mode2v2Random}},
			},
			wantMatches:   1,
			wantUnmatched: []int64{1},
		},
		{
			name: "fixed 2v2 teams sit out the team containing a low-priority player",
			entries: []Entry{
				{MemberID: 1, Name: "L1", Rating: 1500, Modes: []PreferenceMode{Mode2v2Fixed}, PartnerIDs: []int64{2}, Priority: 4, JoinedAt: at(-25), LowPriority: true},
				{MemberID: 2, Name: "L2", Rating: 1500, Modes: []PreferenceMode{Mode2v2Fixed}, PartnerIDs: []int64{1}, Priority: 4, JoinedAt: at(-25)},
				{MemberID: 3, Name: "A1", Rating: 1500, Modes: []PreferenceMode{Mode2v2Fixed}, PartnerIDs: []int64{4}, JoinedAt: at(-1)},
				{MemberID: 4, Name: "A2", Rating: 1500, Modes: []PreferenceMode{Mode2v2Fixed}, PartnerIDs: []int64{3}, JoinedAt: at(-1)},
				{MemberID: 5, Name: "B1", Rating: 1900, Modes: []PreferenceMode{Mode2v2Fixed}, PartnerIDs: []int64{6}, JoinedAt: at(-1)},
				{MemberID: 6, Name: "B2", Rating: 1900, Modes: []PreferenceMode{Mode2v2Fixed}, PartnerIDs: []int64{5}, JoinedAt: at(-1)},
			},
			wantMatches:   1,
			wantUnmatched: []int64{1, 2},
		},
		{
			name: "fixed 2v2 team picks clean random opponents over low-priority random player",
			entries: []Entry{
				{MemberID: 1, Name: "F1", Rating: 1500, Modes: []PreferenceMode{Mode2v2Fixed}, PartnerIDs: []int64{2}},
				{MemberID: 2, Name: "F2", Rating: 1500, Modes: []PreferenceMode{Mode2v2Fixed}, PartnerIDs: []int64{1}},
				{MemberID: 3, Name: "LowR", Rating: 1500, Modes: []PreferenceMode{Mode2v2Random}, Priority: 4, JoinedAt: at(-25), LowPriority: true},
				{MemberID: 4, Name: "CleanR1", Rating: 1700, Modes: []PreferenceMode{Mode2v2Random}, JoinedAt: at(-1)},
				{MemberID: 5, Name: "CleanR2", Rating: 1800, Modes: []PreferenceMode{Mode2v2Random}, JoinedAt: at(-1)},
			},
			wantMatches:   1,
			wantUnmatched: []int64{3},
		},
		{
			name: "two low-priority players in 3p 1v1 pool always play the clean player and break ties normally",
			entries: []Entry{
				{MemberID: 1, Name: "Clean", Rating: 1500, Modes: []PreferenceMode{Mode1v1}, JoinedAt: at(-1)},
				{MemberID: 2, Name: "LowEarly", Rating: 1500, Modes: []PreferenceMode{Mode1v1}, JoinedAt: at(-25), LowPriority: true},
				{MemberID: 3, Name: "LowLate", Rating: 1500, Modes: []PreferenceMode{Mode1v1}, JoinedAt: at(-2), LowPriority: true},
			},
			wantMatches:   1,
			wantUnmatched: []int64{3},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := tc.cfg
			if cfg.Seating2v2 == "" {
				cfg = DefaultConfig()
			}
			for seed := uint64(1); seed <= 10; seed++ {
				res := Match(tc.entries, cfg, rand.New(rand.NewPCG(seed, seed+7)))
				if len(res.Matches) != tc.wantMatches {
					t.Fatalf("seed %d: matches = %d, want %d", seed, len(res.Matches), tc.wantMatches)
				}
				got := make([]int64, len(res.Unmatched))
				for i, u := range res.Unmatched {
					got[i] = u.MemberID
				}
				slices.Sort(got)
				if !slices.Equal(got, tc.wantUnmatched) {
					t.Fatalf("seed %d: unmatched = %v, want %v", seed, got, tc.wantUnmatched)
				}
			}
		})
	}
}
