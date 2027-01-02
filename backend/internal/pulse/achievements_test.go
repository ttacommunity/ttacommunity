package pulse

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

func testPlayer(id int64, score int, standing int) FinishedPlayer {
	st := standing
	sc := score
	return FinishedPlayer{
		PlayerID: id,
		Name:     fmt.Sprintf("Player%d", id),
		Result:   "finished",
		Standing: &st,
		Score:    &sc,
	}
}

func duel(id int64, at time.Time, winner, loser int64, winScore, loseScore int) FinishedMatch {
	return FinishedMatch{
		MatchID:    id,
		Mode:       Match1v1,
		FinishedAt: at,
		Players:    []FinishedPlayer{testPlayer(winner, winScore, 1), testPlayer(loser, loseScore, 2)},
	}
}

func hasAch(list []Achievement, code AchievementCode, mode string) (Achievement, bool) {
	for _, a := range list {
		if a.Code == code && (mode == "" || a.Mode == mode) {
			return a, true
		}
	}
	return Achievement{}, false
}

// roundRobin1v1 builds enough distinct-opponent matches so each of n players reaches 5 calibration credits.
func roundRobin1v1(startID int64, start time.Time, step time.Duration, n int, winScore func(w, l int) (int, int)) ([]FinishedMatch, int64) {
	var ms []FinishedMatch
	id := startID
	at := start
	for round := 0; round < 2; round++ {
		for i := 1; i <= n; i++ {
			for j := i + 1; j <= n; j++ {
				ws, ls := 100, 80
				if winScore != nil {
					ws, ls = winScore(i, j)
				}
				ms = append(ms, duel(id, at, int64(i), int64(j), ws, ls))
				id++
				at = at.Add(step)
			}
		}
	}
	return ms, id
}

func TestComputeAchievementsEligibilityGate(t *testing.T) {
	base := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	end := base.Add(30 * 24 * time.Hour)

	tests := []struct {
		name      string
		players   int
		wantBadge bool
		wantTop10 bool
	}{
		{name: "3 calibrated awards nothing", players: 3, wantBadge: false, wantTop10: false},
		{name: "4 calibrated awards podium and season awards", players: 4, wantBadge: true, wantTop10: false},
		{name: "9 calibrated awards podium but not top10", players: 9, wantBadge: true, wantTop10: false},
		{name: "10 calibrated awards top10", players: 10, wantBadge: true, wantTop10: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			matches, _ := roundRobin1v1(1, base, time.Hour, tt.players, nil)
			if tt.players == 3 {
				// 3p calibration with 3 players gives only 4 credits each under max-2-per-opp.
				matches = append(matches, duel(999, base.Add(20*time.Hour), 1, 2, 100, 90))
			}
			got := ComputeAchievements([]AchievementSeasonInput{{
				Slug: "s1", Name: "Season 1", StartsAt: base, EndsAt: end, Matches: matches,
			}}, end.Add(time.Hour))

			_, gold := hasAch(got["Player1"], AchSeasonGold, "1v1")
			if gold != tt.wantBadge {
				t.Fatalf("gold = %v, want %v (player1=%+v)", gold, tt.wantBadge, got["Player1"])
			}
			_, top10 := hasAch(got["Player5"], AchSeasonTop10, "1v1")
			if top10 != tt.wantTop10 {
				t.Fatalf("player5 top10 = %v, want %v (got=%+v)", top10, tt.wantTop10, got["Player5"])
			}
			for player, list := range got {
				for _, a := range list {
					if a.Mode == string(MatchOverall) {
						t.Fatalf("unexpected overall badge for %s: %+v", player, a)
					}
				}
			}
		})
	}
}

func TestComputeAchievementsDynamicWinRateAndAwards(t *testing.T) {
	base := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	end := base.Add(40 * 24 * time.Hour)
	// 4 players round-robin (2 rounds) -> 6 games each.
	matches, id := roundRobin1v1(1, base, 6*time.Hour, 4, func(w, l int) (int, int) {
		if w == 1 {
			return 200, 90
		}
		return 110, 80
	})
	// Player 2 gets 1 extra win against Player 3 and Player 4 so Player 2 is in top 30% by volume
	// while Player 1 has higher raw win rate (100%) on fewer games? No, both stay >= floor here.
	// Instead add 4 extra games for Player 2 and Player 3 (10 total) so topN=max(2, ceil(0.3*4))=2 -> floor=10!
	for k := 0; k < 2; k++ {
		at := base.Add(time.Duration(10+k) * 24 * time.Hour)
		matches = append(matches,
			duel(id, at, 2, 3, 120, 80),
			duel(id+1, at.Add(time.Hour), 2, 3, 120, 80),
		)
		id += 2
	}
	// Extra games on the same UTC day for Marathoner (Player 2 plays 4 games on day 10-11? Put 3 on day 15).
	day15 := base.Add(15 * 24 * time.Hour)
	matches = append(matches,
		duel(id, day15, 2, 4, 150, 90),
		duel(id+1, day15.Add(time.Hour), 2, 4, 150, 90),
		duel(id+2, day15.Add(2*time.Hour), 2, 4, 150, 90),
	)

	got := ComputeAchievements([]AchievementSeasonInput{{
		Slug: "s1", Name: "Season 1", StartsAt: base, EndsAt: end, Matches: matches,
	}}, end.Add(time.Hour))

	// Player 1 won every game played (6/6) -> Invincible, but excluded from Highest Win Rate by dynamic top-30% floor!
	if _, ok := hasAch(got["Player1"], AchInvincible, "1v1"); !ok {
		t.Fatalf("expected Player1 Invincible, got %+v", got["Player1"])
	}
	if _, ok := hasAch(got["Player1"], AchHighestWinRate, ""); ok {
		t.Fatalf("expected Player1 excluded from Highest Win Rate due to dynamic floor, got %+v", got["Player1"])
	}
	wr, ok := hasAch(got["Player2"], AchHighestWinRate, "")
	if !ok {
		t.Fatalf("expected Player2 Highest Win Rate, got %+v", got["Player2"])
	}
	if wr.Threshold < 9 {
		t.Fatalf("expected dynamic win-rate floor >= 9, got %d", wr.Threshold)
	}
	if _, ok := hasAch(got["Player1"], AchCultureKing, "1v1"); !ok {
		t.Fatalf("expected Player1 Culture King (200)")
	}
	if _, ok := hasAch(got["Player2"], AchMostGames, ""); !ok {
		t.Fatalf("expected Player2 Most Games")
	}
	if _, ok := hasAch(got["Player2"], AchMarathoner, ""); !ok {
		t.Fatalf("expected Player2 Marathoner")
	}
	if _, ok := hasAch(got["Player1"], AchFoundingSeason, ""); !ok {
		t.Fatalf("expected Player1 Founding Season")
	}
}

func TestComputeAchievementsNewcomerMostImprovedAndLiveMilestones(t *testing.T) {
	s1Start := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	s1End := s1Start.Add(30 * 24 * time.Hour)
	s2Start := s1End.Add(24 * time.Hour)
	s2End := s2Start.Add(30 * 24 * time.Hour)

	s1Matches, id := roundRobin1v1(1, s1Start, 4*time.Hour, 4, nil)
	// Season 2: Player 4 improves by beating everyone; Player 5 is a newcomer!
	s2Matches, _ := roundRobin1v1(id, s2Start, 4*time.Hour, 5, func(w, l int) (int, int) {
		return 130, 90
	})
	// Reverse Player 4 vs Player 1..3 in Season 2 so Player 4 jumps in rating.
	for i := range s2Matches {
		ps := s2Matches[i].Players
		if ps[1].PlayerID == 4 {
			s1, s2 := 2, 1
			ps[0].Standing = &s1
			ps[1].Standing = &s2
		}
	}

	// While Season 2 is still active: Founding Season unlocked live, Season 2 awards NOT unlocked yet.
	active := ComputeAchievements([]AchievementSeasonInput{
		{Slug: "s1", Name: "Season 1", StartsAt: s1Start, EndsAt: s1End, Matches: s1Matches},
		{Slug: "s2", Name: "Season 2", StartsAt: s2Start, EndsAt: s2End, Matches: s2Matches},
	}, s2Start.Add(10*24*time.Hour))
	if _, ok := hasAch(active["Player1"], AchFoundingSeason, ""); !ok {
		t.Fatalf("expected Founding Season live during S2")
	}
	if _, ok := hasAch(active["Player5"], AchBestNewcomer, ""); ok {
		t.Fatalf("did not expect Best Newcomer before S2 ends")
	}

	// After Season 2 ends: Best Newcomer goes to Player 5, Most Improved to Player 4.
	done := ComputeAchievements([]AchievementSeasonInput{
		{Slug: "s1", Name: "Season 1", StartsAt: s1Start, EndsAt: s1End, Matches: s1Matches},
		{Slug: "s2", Name: "Season 2", StartsAt: s2Start, EndsAt: s2End, Matches: s2Matches},
	}, s2End.Add(time.Hour))
	bn, ok := hasAch(done["Player5"], AchBestNewcomer, "1v1")
	if !ok {
		t.Fatalf("expected Player5 Best Newcomer on 1v1, got %+v", done["Player5"])
	}
	if bn.Mode != string(Match1v1) {
		t.Fatalf("expected Best Newcomer mode 1v1, got %q", bn.Mode)
	}
	mi, ok := hasAch(done["Player4"], AchMostImproved, "1v1")
	if !ok {
		t.Fatalf("expected Player4 Most Improved on 1v1, got %+v", done["Player4"])
	}
	if mi.Mode != string(Match1v1) {
		t.Fatalf("expected Most Improved mode 1v1, got %q", mi.Mode)
	}
	for player, list := range done {
		for _, a := range list {
			if a.Mode == string(MatchOverall) {
				t.Fatalf("unexpected overall badge for %s: %+v", player, a)
			}
		}
	}
}

func TestComputeAchievementsDeletedPlayerExcluded(t *testing.T) {
	base := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	end := base.Add(30 * 24 * time.Hour)
	matches, _ := roundRobin1v1(1, base, time.Hour, 4, nil)
	for i := range matches {
		for j := range matches[i].Players {
			if matches[i].Players[j].PlayerID == 1 {
				matches[i].Players[j].Name = "Deleted player"
			}
		}
	}
	got := ComputeAchievements([]AchievementSeasonInput{{
		Slug: "s1", Name: "Season 1", StartsAt: base, EndsAt: end, Matches: matches, DeletedName: "Deleted player",
	}}, end.Add(time.Hour))
	if len(got["Deleted player"]) != 0 {
		t.Fatalf("expected deleted player to have no badges, got %+v", got["Deleted player"])
	}
	// Only 3 visible players remain -> ineligible (< 4 calibrated).
	for _, name := range []string{"Player2", "Player3", "Player4"} {
		if a, ok := hasAch(got[name], AchSeasonGold, "1v1"); ok {
			t.Fatalf("unexpected gold for %s when only 3 visible players: %+v", name, a)
		}
	}
}

func TestComputeAchievementsGamesMilestoneAndTies(t *testing.T) {
	base := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	end := base.Add(30 * 24 * time.Hour)
	var matches []FinishedMatch
	for i := 1; i <= 25; i++ {
		matches = append(matches, duel(int64(i), base.Add(time.Duration(i)*time.Hour), 1, 2, 100, 90))
	}
	got := ComputeAchievements([]AchievementSeasonInput{{
		Slug: "s1", Name: "Season 1", StartsAt: base, EndsAt: end, Matches: matches,
	}}, base.Add(26*time.Hour))

	a, ok := hasAch(got["Player1"], AchGamesMilestone, "")
	if !ok || a.Tier != 25 {
		t.Fatalf("expected live games_milestone tier 25, got %+v (all=%+v)", a, got["Player1"])
	}
	if !slices.ContainsFunc(got["Player2"], func(x Achievement) bool { return x.Code == AchGamesMilestone && x.Tier == 25 }) {
		t.Fatalf("expected Player2 live games_milestone tier 25, got %+v", got["Player2"])
	}
}

func TestComputeAchievementsWaitsForRunningMatches(t *testing.T) {
	base := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	end := base.Add(30 * 24 * time.Hour)
	lateFinish := end.Add(3 * time.Hour)
	matches, id := roundRobin1v1(1, base, time.Hour, 4, nil)

	stillRunning := ComputeAchievements([]AchievementSeasonInput{{
		Slug: "s1", Name: "Season 1", StartsAt: base, EndsAt: end, HasRunningMatches: true, Matches: matches,
	}}, end.Add(time.Hour))
	if _, ok := hasAch(stillRunning["Player1"], AchSeasonGold, "1v1"); ok {
		t.Fatalf("did not expect Gold while a match is still running, got %+v", stillRunning["Player1"])
	}

	matches = append(matches, duel(id, lateFinish, 1, 2, 333, 90))
	settled := ComputeAchievements([]AchievementSeasonInput{{
		Slug: "s1", Name: "Season 1", StartsAt: base, EndsAt: end, HasRunningMatches: false, Matches: matches,
	}}, lateFinish.Add(time.Minute))
	ck, ok := hasAch(settled["Player1"], AchCultureKing, "1v1")
	if !ok || ck.Value != 333 {
		t.Fatalf("expected post-deadline match to count for Culture King 333, got %+v", ck)
	}
	if !ck.EarnedAt.Equal(lateFinish) {
		t.Fatalf("earned_at = %v, want %v", ck.EarnedAt, lateFinish)
	}
}
