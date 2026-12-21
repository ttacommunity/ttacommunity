package store

import (
	"math"
	"testing"
	"time"

	"ttacommunity/backend/internal/ratingdelta"
	"ttacommunity/backend/internal/ttacards"
)

func TestComputeCardStatsSimpsonParadoxAndGlicko(t *testing.T) {
	day := time.Date(2026, 5, 10, 0, 0, 0, 0, time.UTC)
	month := "2026-05-01"

	// Build a mixed 2P + 4P dataset exhibiting Simpson's Paradox for "colosseum":
	//   2P baseline: 1 win out of 2 (50% win). "bach" wins 1/2 (50%) -> 0% delta in 2P.
	//     Wait, let's make "colosseum" appear in 1 2P game (1 win = 100%, above 2P avg 75%)
	//     and 4 4P games (2 wins = 50%, above 4P avg 40%):
	//   - In 2P: 3 games total where target wins 2/3 (66.7%). Let "colosseum" play 1 of them (win = 100%, delta = +33.3%).
	//            Let "bach" play the other 2 (1 win = 50%, delta = -16.7%).
	//   - In 4P: 5 games total where target wins 1/5 (20.0%). Let "colosseum" play 2 (1 win = 50%, delta = +30.0%).
	//            Let "pyramids" play the other 3 (0 wins = 0%, delta = -20.0%).
	// Wait: raw win rate for "colosseum" = 2/3 = 66.7%, whereas blended = 3/8 = 37.5%. To create true Simpson's Paradox:
	//   Make "colosseum" appear mostly in 4P (harder win rate) and "bach" mostly in 2P (easier win rate):
	//   - 2P: 4 games, target wins 3/4 (75.0%):
	//       g1 (bach): win (1.0)
	//       g2 (bach): win (1.0)
	//       g3 (bach): loss (0.0)
	//       g4 (colosseum): win (1.0)  -> colosseum in 2P: +0.25 over 0.75 baseline
	//   - 4P: 4 games, target wins 1/4 (25.0%):
	//       g5 (colosseum): win (1.0)  -> colosseum in 4P: +0.75 over 0.25 baseline
	//       g6 (colosseum): loss (0.0)
	//       g7 (colosseum): loss (0.0)
	//       g8 (pyramids): loss (0.0)
	// Blended baseline = 4/8 = 50.0%.
	// Raw win rate of colosseum = 2/4 = 50.0% (looks flat vs blended 50%!),
	// but Option B format-adjusted delta = (0.25 + 0.75 - 0.25 - 0.25) / 4 = +0.125 (+12.5%)!
	// Raw win rate of bach = 2/3 = 66.7% (looks +16.7% vs blended 50%!),
	// but Option B format-adjusted delta = (0.25 + 0.25 - 0.75) / 3 = -0.0833 (-8.3%)!

	var rows []cardStatsSeatRow
	add2P := func(gid int64, win bool, wonder string) {
		p1Place, p2Place := 1, 2
		if !win {
			p1Place, p2Place = 2, 1
		}
		rows = append(rows,
			cardStatsSeatRow{gameID: gid, date: day, seat: 1, playerID: 1, player: "Ann", place: p1Place, hasCards: true, wonders: []string{wonder}},
			cardStatsSeatRow{gameID: gid, date: day, seat: 2, playerID: 2, player: "Bob", place: p2Place, hasCards: false},
		)
	}
	add4P := func(gid int64, place int, wonder string) {
		places := []int{1, 2, 3, 4}
		p := 0
		for i := 0; i < 4; i++ {
			sp := place
			if i > 0 {
				if places[p] == place {
					p++
				}
				sp = places[p]
				p++
			}
			rows = append(rows, cardStatsSeatRow{
				gameID: gid, date: day, seat: i + 1, playerID: int64(i + 1), player: "P",
				place: sp, hasCards: i == 0, wonders: func() []string {
					if i == 0 {
						return []string{wonder}
					}
					return nil
				}(),
			})
		}
		rows[len(rows)-4].player = "Ann"
	}

	add2P(1, true, "acropolis")
	add2P(2, true, "acropolis")
	add2P(3, false, "acropolis")
	add2P(4, true, "colosseum")
	add4P(5, 1, "colosseum")
	add4P(6, 4, "colosseum")
	add4P(7, 4, "colosseum")
	add4P(8, 4, "pyramids")

	// Continuous Glicko-D ratings: Ann is favored over Bob (1800 vs 1500) in 2P.
	ratings := map[histRatingKey]Rated{
		{playerID: 1, playerCount: 2, monthStart: month}: {Rating: 1800, RD: 40},
		{playerID: 2, playerCount: 2, monthStart: month}: {Rating: 1500, RD: 40},
		{playerID: 1, playerCount: 4, monthStart: month}: {Rating: 1600, RD: 40},
		{playerID: 2, playerCount: 4, monthStart: month}: {Rating: 1600, RD: 40},
		{playerID: 3, playerCount: 4, monthStart: month}: {Rating: 1600, RD: 40},
		{playerID: 4, playerCount: 4, monthStart: month}: {Rating: 1600, RD: 40},
	}

	games, baseline, cards := computeCardStats(CardStatsFilter{Player: "Ann"}, rows, ratings, nil)
	if games != 8 || baseline.LoggedSeats != 8 || math.Abs(baseline.WinRate-0.5) > 1e-9 {
		t.Fatalf("unexpected games/baseline: games=%d baseline=%+v", games, baseline)
	}
	if baseline.GlickoSeats != 8 || baseline.GlickoDelta == nil {
		t.Fatalf("expected 8 Glicko-rated seats, got %+v", baseline)
	}

	byID := map[string]CardStat{}
	for _, c := range cards {
		byID[c.ID] = c
	}
	col := byID["colosseum"]
	acr := byID["acropolis"]
	if col.WinRateDelta == nil || math.Abs(*col.WinRateDelta-0.125) > 1e-6 {
		t.Fatalf("colosseum WinRateDelta = %v, want +0.125", col.WinRateDelta)
	}
	if acr.WinRateDelta == nil || math.Abs(*acr.WinRateDelta-(-1.0/12.0)) > 1e-6 {
		t.Fatalf("acropolis WinRateDelta = %v, want -0.0833", acr.WinRateDelta)
	}

	// Verify Glicko delta for acropolis (3 2P games: 2 wins, 1 loss as heavy favorite).
	exp2P := ratingdelta.Expected(ratingdelta.Rating{Rating: 1800, RD: 40}, ratingdelta.Rating{Rating: 1500, RD: 40})
	wantAcrGlicko := ((1 - exp2P) + (1 - exp2P) + (0 - exp2P)) / 3.0
	if acr.GlickoDelta == nil || math.Abs(*acr.GlickoDelta-wantAcrGlicko) > 1e-6 || acr.GlickoAppearances != 3 {
		t.Fatalf("acropolis GlickoDelta = %v (apps=%d), want %.6f (apps=3)", acr.GlickoDelta, acr.GlickoAppearances, wantAcrGlicko)
	}

	// Tier filter: top_15 threshold 1620 includes 2P (avg 1650) and excludes 4P (avg 1600).
	min1620 := 1620.0
	tiers := []CardStatsTierOption{{ID: "top_15", Label: "Top 15 (1620+)", MinRating: &min1620}}
	tierGames, _, _ := computeCardStats(CardStatsFilter{Player: "Ann", Tier: "top_15"}, rows, ratings, tiers)
	if tierGames != 4 {
		t.Fatalf("top_15 games = %d, want 4", tierGames)
	}

	// Matchup filter: "favorite" keeps only the 4 2P games where Ann (1800) vs Bob (1500) is >55% expected.
	favGames, _, _ := computeCardStats(CardStatsFilter{Player: "Ann", Matchup: "favorite"}, rows, ratings, tiers)
	if favGames != 4 {
		t.Fatalf("favorite games = %d, want 4", favGames)
	}
	evenGames, _, _ := computeCardStats(CardStatsFilter{Player: "Ann", Matchup: "even"}, rows, ratings, tiers)
	if evenGames != 4 {
		t.Fatalf("even games = %d, want 4", evenGames)
	}
	dogGames, _, _ := computeCardStats(CardStatsFilter{Player: "Ann", Matchup: "underdog"}, rows, ratings, tiers)
	if dogGames != 0 {
		t.Fatalf("underdog games = %d, want 0", dogGames)
	}
}

func TestComputeCardDetailComboAndOrdering(t *testing.T) {
	d1 := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2026, 8, 15, 0, 0, 0, 0, time.UTC)
	d3 := time.Date(2026, 9, 10, 0, 0, 0, 0, time.UTC)

	rows := []cardStatsSeatRow{
		// g1 (2P, oldest): Ann holds hammurabi + pyramids (wins).
		{gameID: 1, gameName: "Game 1", date: d1, rated: true, seat: 1, playerID: 1, player: "Ann", place: 1, culture: 210, hasCards: true, leaders: []string{"hammurabi"}, wonders: []string{"pyramids"}},
		{gameID: 1, gameName: "Game 1", date: d1, rated: true, seat: 2, playerID: 2, player: "Bob", place: 2, culture: 160, hasCards: true, leaders: []string{"homer"}},
		// g2 (2P, middle): Ann holds hammurabi, Bob holds pyramids -> MUST NOT match combo!
		{gameID: 2, gameName: "Game 2", date: d2, rated: true, seat: 1, playerID: 1, player: "Ann", place: 2, culture: 150, hasCards: true, leaders: []string{"hammurabi"}},
		{gameID: 2, gameName: "Game 2", date: d2, rated: true, seat: 2, playerID: 2, player: "Bob", place: 1, culture: 200, hasCards: true, wonders: []string{"pyramids"}},
		// g3 (3P, newest, SuperBlitz): Bob holds hammurabi + pyramids (2nd place = 0.5).
		{gameID: 3, gameName: "Game 3", date: d3, rated: true, superBlitz: true, seat: 1, playerID: 1, player: "Ann", place: 1, culture: 230, hasCards: true, leaders: []string{"moses"}},
		{gameID: 3, gameName: "Game 3", date: d3, rated: true, superBlitz: true, seat: 2, playerID: 2, player: "Bob", place: 2, culture: 190, hasCards: true, leaders: []string{"hammurabi"}, wonders: []string{"pyramids"}},
		{gameID: 3, gameName: "Game 3", date: d3, rated: true, superBlitz: true, seat: 3, playerID: 3, player: "Cam", place: 3, culture: 140, hasCards: true, leaders: []string{"cleopatra"}},
	}

	ham := cardByIDForTest("hammurabi")
	pyr := cardByIDForTest("pyramids")
	res := computeCardDetail(ham, []ttacards.Card{pyr}, CardStatsFilter{}, rows, nil, nil, 1)
	if res.Stats.Appearances != 2 || res.Stats.Wins != 1 {
		t.Fatalf("combo stats = %+v, want appearances=2 wins=1", res.Stats)
	}
	if math.Abs(res.Stats.AvgScore-0.75) > 1e-6 {
		t.Fatalf("combo avg_score = %.4f, want 0.75", res.Stats.AvgScore)
	}
	if res.Games.Total != 2 || len(res.Games.Items) != 2 {
		t.Fatalf("combo games total=%d len=%d, want 2", res.Games.Total, len(res.Games.Items))
	}
	// Newest first: g3 (Bob, SuperBlitz) before g1 (Ann).
	if res.Games.Items[0].GameID != 3 || !res.Games.Items[0].SuperBlitz || res.Games.Items[0].Holder.Player != "Bob" {
		t.Fatalf("first game = %+v, want g3 Bob SuperBlitz", res.Games.Items[0])
	}
	if res.Games.Items[1].GameID != 1 || res.Games.Items[1].Holder.Player != "Ann" {
		t.Fatalf("second game = %+v, want g1 Ann", res.Games.Items[1])
	}
	// Verify by_format breakdown has 2p=1, 3p=1, 4p=0.
	if len(res.ByFormat) != 3 || res.ByFormat[0].Appearances != 1 || res.ByFormat[1].Appearances != 1 || res.ByFormat[2].Appearances != 0 {
		t.Fatalf("by_format = %+v, want [1, 1, 0]", res.ByFormat)
	}
}

func TestRankingSlugCandidates(t *testing.T) {
	cases := []struct {
		timeFilter string
		wantFirst  string
	}{
		{"", "community_superblitz"},
		{"all", "community_superblitz"},
		{"rest", "community"},
		{"superblitz", "superblitz"},
	}
	for _, tc := range cases {
		got := rankingSlugCandidates(tc.timeFilter)
		if len(got) == 0 || got[0] != tc.wantFirst {
			t.Errorf("rankingSlugCandidates(%q) = %v, want first=%q", tc.timeFilter, got, tc.wantFirst)
		}
	}
}

func cardByIDForTest(id string) ttacards.Card {
	c, ok := ttacards.Lookup(id)
	if !ok {
		panic("missing card: " + id)
	}
	return c
}
