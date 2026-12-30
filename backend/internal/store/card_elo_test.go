package store

import (
	"fmt"
	"math"
	"testing"
	"time"
)

func synthRatings(ids []int64, playerCount int, month string, byID map[int64]Rated) map[histRatingKey]Rated {
	out := make(map[histRatingKey]Rated, len(ids))
	for _, id := range ids {
		r, ok := byID[id]
		if !ok {
			r = Rated{Rating: 1500, RD: 60}
		}
		out[histRatingKey{playerID: id, playerCount: playerCount, monthStart: month}] = r
	}
	return out
}

func make2PGame(gid int64, date time.Time, p1, p2 int64, p1Place, p2Place int, l1, w1, l2, w2 []string) []cardStatsSeatRow {
	return []cardStatsSeatRow{
		{
			gameID: gid, gameName: "Test", date: date, rated: true,
			seat: 1, startingSeat: 1, playerID: p1, player: fmt.Sprintf("P%d", p1),
			place: p1Place, culture: 100, hasCards: true, leaders: l1, wonders: w1,
		},
		{
			gameID: gid, gameName: "Test", date: date, rated: true,
			seat: 2, startingSeat: 2, playerID: p2, player: fmt.Sprintf("P%d", p2),
			place: p2Place, culture: 100, hasCards: true, leaders: l2, wonders: w2,
		},
	}
}

func TestComputeCardEloGuardsAndMinPairs(t *testing.T) {
	d := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	ratings := synthRatings([]int64{1, 2}, 2, "2026-06-01", nil)
	var seats []cardStatsSeatRow
	for i := int64(1); i <= 20; i++ {
		seats = append(seats, make2PGame(i, d, 1, 2, 1, 2, []string{"moses"}, nil, []string{"homer"}, nil)...)
	}

	// Below minimum pairs returns nil.
	if got := computeCardElo(CardStatsFilter{}, seats[:2*5], ratings, nil); got != nil {
		t.Fatalf("expected nil below min pairs, got %v", got)
	}

	// Player-, seat-, and matchup-filtered slices return nil.
	cases := []struct {
		name string
		f    CardStatsFilter
	}{
		{name: "player filter", f: CardStatsFilter{Player: "P1"}},
		{name: "seat filter", f: CardStatsFilter{Seat: 1}},
		{name: "matchup filter", f: CardStatsFilter{Matchup: "favorite"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := computeCardElo(tc.f, seats, ratings, nil); got != nil {
				t.Fatalf("expected nil for %s, got %v", tc.name, got)
			}
		})
	}
}

func TestComputeCardEloOpponentDeconfounding(t *testing.T) {
	d := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	ratings := synthRatings([]int64{1, 2}, 2, "2026-06-01", nil)
	var seats []cardStatsSeatRow
	gid := int64(1)

	// Moses beats Aristotle and Homer equally in direct games, while Homer beats Aristotle rarely.
	// Wait: make Aristotle a strong leader (beats Homer 80% of the time) and Moses beat Aristotle 50%
	// while Cleopatra only beats Homer 50%. Raw win rate matches for Moses vs Cleopatra (50%),
	// but Card Elo should rank Moses clearly above Cleopatra.
	for i := 0; i < 40; i++ {
		p1Place, p2Place := 1, 2
		if i%5 == 0 {
			p1Place, p2Place = 2, 1
		}
		// Alternate seats so seat order cancels out completely.
		if i%2 == 0 {
			seats = append(seats, make2PGame(gid, d, 1, 2, p1Place, p2Place, []string{"aristotle"}, nil, []string{"homer"}, nil)...)
		} else {
			seats = append(seats, make2PGame(gid, d, 1, 2, p2Place, p1Place, []string{"homer"}, nil, []string{"aristotle"}, nil)...)
		}
		gid++
	}
	for i := 0; i < 20; i++ {
		p1Place, p2Place := 1, 2
		if i%2 == 1 {
			p1Place, p2Place = 2, 1
		}
		// Moses goes 50% against strong Aristotle.
		if i%2 == 0 {
			seats = append(seats, make2PGame(gid, d, 1, 2, p1Place, p2Place, []string{"moses"}, nil, []string{"aristotle"}, nil)...)
		} else {
			seats = append(seats, make2PGame(gid, d, 1, 2, p2Place, p1Place, []string{"aristotle"}, nil, []string{"moses"}, nil)...)
		}
		gid++
	}
	for i := 0; i < 20; i++ {
		p1Place, p2Place := 1, 2
		if i%2 == 1 {
			p1Place, p2Place = 2, 1
		}
		// Cleopatra goes 50% against weak Homer.
		if i%2 == 0 {
			seats = append(seats, make2PGame(gid, d, 1, 2, p1Place, p2Place, []string{"cleopatra"}, nil, []string{"homer"}, nil)...)
		} else {
			seats = append(seats, make2PGame(gid, d, 1, 2, p2Place, p1Place, []string{"homer"}, nil, []string{"cleopatra"}, nil)...)
		}
		gid++
	}

	est := computeCardElo(CardStatsFilter{}, seats, ratings, nil)
	if est == nil {
		t.Fatal("expected estimates, got nil")
	}
	if est["moses"].Elo <= est["cleopatra"].Elo+10 {
		t.Fatalf("expected Moses Elo > Cleopatra Elo + 10 (deconfounded), got moses=%.1f cleopatra=%.1f", est["moses"].Elo, est["cleopatra"].Elo)
	}
	if est["aristotle"].Elo <= est["homer"].Elo+20 {
		t.Fatalf("expected Aristotle Elo > Homer Elo + 20, got aristotle=%.1f homer=%.1f", est["aristotle"].Elo, est["homer"].Elo)
	}
}

func TestComputeCardEloRatingBiasImmunity(t *testing.T) {
	d := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	// Player 1 is +350 Elo stronger than Player 2 (~88% expected win rate).
	ratings := synthRatings([]int64{1, 2}, 2, "2026-06-01", map[int64]Rated{
		1: {Rating: 1850, RD: 50},
		2: {Rating: 1500, RD: 50},
	})
	var seats []cardStatsSeatRow
	// Match expected rate (~87.5% = 7/8): Player 1 always holds Moses, Player 2 holds Homer.
	for i := int64(1); i <= 40; i++ {
		p1Place, p2Place := 1, 2
		if i%8 == 0 {
			p1Place, p2Place = 2, 1
		}
		if i%2 == 0 {
			seats = append(seats, make2PGame(i, d, 1, 2, p1Place, p2Place, []string{"moses"}, nil, []string{"homer"}, nil)...)
		} else {
			seats = append(seats, make2PGame(i, d, 2, 1, p2Place, p1Place, []string{"homer"}, nil, []string{"moses"}, nil)...)
		}
	}

	est := computeCardElo(CardStatsFilter{}, seats, ratings, nil)
	if est == nil {
		t.Fatal("expected estimates, got nil")
	}
	if math.Abs(est["moses"].Elo) > 10 || math.Abs(est["homer"].Elo) > 10 {
		t.Fatalf("expected near-zero Card Elo when win rate matches Glicko expectation, got moses=%.1f homer=%.1f", est["moses"].Elo, est["homer"].Elo)
	}
}

func TestComputeCardEloSeatOrderIsolation(t *testing.T) {
	d := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	ratings := synthRatings([]int64{1, 2}, 2, "2026-06-01", nil)
	var seats []cardStatsSeatRow
	gid := int64(1)
	// Seat 1 always wins 75% of the time regardless of cards.
	// Moses plays Seat 1 twice as often as Homer, with the same 75% Seat 1 win rate in every matchup.
	for i := 0; i < 64; i++ {
		s1Win := (i/4)%4 != 0
		p1, p2 := 1, 2
		if !s1Win {
			p1, p2 = 2, 1
		}
		switch i % 4 {
		case 0, 1:
			seats = append(seats, make2PGame(gid, d, 1, 2, p1, p2, []string{"moses"}, nil, []string{"homer"}, nil)...)
		case 2:
			seats = append(seats, make2PGame(gid, d, 1, 2, p1, p2, []string{"homer"}, nil, []string{"moses"}, nil)...)
		case 3:
			seats = append(seats, make2PGame(gid, d, 1, 2, p1, p2, []string{"aristotle"}, nil, []string{"cleopatra"}, nil)...)
		}
		gid++
	}
	est := computeCardElo(CardStatsFilter{}, seats, ratings, nil)
	if est == nil {
		t.Fatal("expected estimates, got nil")
	}
	if math.Abs(est["moses"].Elo-est["homer"].Elo) > 25 {
		t.Fatalf("expected seat-order effect to be absorbed, got moses=%.1f homer=%.1f", est["moses"].Elo, est["homer"].Elo)
	}
}

func TestComputeCardEloSmallSampleShrinkage(t *testing.T) {
	d := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	ratings := synthRatings([]int64{1, 2}, 2, "2026-06-01", nil)
	var seats []cardStatsSeatRow
	gid := int64(1)
	// 12 background games for stability + 3 wins in a row for boudica.
	for i := 0; i < 12; i++ {
		p1, p2 := 1, 2
		if i%2 == 1 {
			p1, p2 = 2, 1
		}
		seats = append(seats, make2PGame(gid, d, 1, 2, p1, p2, []string{"moses"}, nil, []string{"homer"}, nil)...)
		gid++
	}
	for i := 0; i < 3; i++ {
		seats = append(seats, make2PGame(gid, d, 1, 2, 1, 2, []string{"boudica"}, nil, []string{"cleopatra"}, nil)...)
		gid++
	}
	est := computeCardElo(CardStatsFilter{}, seats, ratings, nil)
	if est == nil {
		t.Fatal("expected estimates, got nil")
	}
	b := est["boudica"]
	if b.Elo <= 0 || b.Elo >= 35 {
		t.Fatalf("expected 3-0 card to be shrunk positively below 35 Elo, got %.1f ± %.1f", b.Elo, b.SE)
	}
	if b.SE <= 30 {
		t.Fatalf("expected wide SE for 3-game sample, got %.1f", b.SE)
	}
}

func TestComputeCardEloSpeed1000Games(t *testing.T) {
	d := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	ratings := synthRatings([]int64{1, 2}, 2, "2026-06-01", nil)
	leaders := []string{"moses", "homer", "aristotle", "cleopatra", "boudica", "hammurabi", "julius_caesar", "alexander_the_great"}
	var seats []cardStatsSeatRow
	for i := 1; i <= 1000; i++ {
		l1 := leaders[i%len(leaders)]
		l2 := leaders[(i*3+1)%len(leaders)]
		p1, p2 := 1, 2
		if i%3 == 0 {
			p1, p2 = 2, 1
		}
		seats = append(seats, make2PGame(int64(i), d, 1, 2, p1, p2, []string{l1}, nil, []string{l2}, nil)...)
	}

	start := time.Now()
	est := computeCardElo(CardStatsFilter{}, seats, ratings, nil)
	elapsed := time.Since(start)
	if est == nil {
		t.Fatal("expected estimates, got nil")
	}
	if elapsed > 100*time.Millisecond {
		t.Fatalf("computeCardElo on 1000 2P games took %s, want < 100ms", elapsed)
	}
}

func TestComputeCardEloIgnoresUnknownStartingSeat(t *testing.T) {
	d := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	ratings := synthRatings([]int64{1, 2}, 2, "2026-06-01", nil)
	var seats []cardStatsSeatRow
	// Storage seat always equals finishing place (seat 1 always wins), while startingSeat is unknown (0).
	// Moses wins 50% and Homer wins 50%, so both should stay near 0 Elo despite seat=place.
	for i := int64(1); i <= 40; i++ {
		if i%2 == 0 {
			seats = append(seats,
				cardStatsSeatRow{gameID: i, gameName: "Test", date: d, rated: true, seat: 1, startingSeat: 0, playerID: 1, player: "P1", place: 1, culture: 100, hasCards: true, leaders: []string{"moses"}},
				cardStatsSeatRow{gameID: i, gameName: "Test", date: d, rated: true, seat: 2, startingSeat: 0, playerID: 2, player: "P2", place: 2, culture: 90, hasCards: true, leaders: []string{"homer"}},
			)
		} else {
			seats = append(seats,
				cardStatsSeatRow{gameID: i, gameName: "Test", date: d, rated: true, seat: 1, startingSeat: 0, playerID: 2, player: "P2", place: 1, culture: 100, hasCards: true, leaders: []string{"homer"}},
				cardStatsSeatRow{gameID: i, gameName: "Test", date: d, rated: true, seat: 2, startingSeat: 0, playerID: 1, player: "P1", place: 2, culture: 90, hasCards: true, leaders: []string{"moses"}},
			)
		}
	}
	// Add a strong card vs weak card where storage seat is inverted against startingSeat to prove
	// unknown startingSeat does not trigger a fake seat bonus.
	est := computeCardElo(CardStatsFilter{}, seats, ratings, nil)
	if est == nil {
		t.Fatal("expected estimates, got nil")
	}
	if math.Abs(est["moses"].Elo) > 5 || math.Abs(est["homer"].Elo) > 5 {
		t.Fatalf("expected near-zero Card Elo when startingSeat is unknown, got moses=%.1f homer=%.1f", est["moses"].Elo, est["homer"].Elo)
	}
	// Also test asymmetric storage seat=place with 50% win rate: card in storage seat 2 more often must not get boosted.
	var asym []cardStatsSeatRow
	for i := int64(1); i <= 40; i++ {
		if i <= 30 {
			// Winner stored in seat 1, loser in seat 2. Split wins 50/50 between moses and homer.
			wCard, lCard := "moses", "homer"
			if i%2 == 0 {
				wCard, lCard = "homer", "moses"
			}
			asym = append(asym,
				cardStatsSeatRow{gameID: i, gameName: "Test", date: d, rated: true, seat: 1, startingSeat: 0, playerID: 1, player: "P1", place: 1, culture: 100, hasCards: true, leaders: []string{wCard}},
				cardStatsSeatRow{gameID: i, gameName: "Test", date: d, rated: true, seat: 2, startingSeat: 0, playerID: 2, player: "P2", place: 2, culture: 90, hasCards: true, leaders: []string{lCard}},
			)
		} else {
			// Winner stored in seat 1 (always aristotle), loser in seat 2 (always cleopatra).
			asym = append(asym,
				cardStatsSeatRow{gameID: i, gameName: "Test", date: d, rated: true, seat: 1, startingSeat: 0, playerID: 1, player: "P1", place: 1, culture: 100, hasCards: true, leaders: []string{"aristotle"}},
				cardStatsSeatRow{gameID: i, gameName: "Test", date: d, rated: true, seat: 2, startingSeat: 0, playerID: 2, player: "P2", place: 2, culture: 90, hasCards: true, leaders: []string{"cleopatra"}},
			)
		}
	}
	estAsym := computeCardElo(CardStatsFilter{}, asym, ratings, nil)
	if estAsym == nil {
		t.Fatal("expected asymmetric estimates, got nil")
	}
	if estAsym["aristotle"].Elo <= estAsym["cleopatra"].Elo+20 {
		t.Fatalf("expected aristotle (10-0) well above cleopatra (0-10) when startingSeat=0, got aristotle=%.1f cleopatra=%.1f", estAsym["aristotle"].Elo, estAsym["cleopatra"].Elo)
	}
}

func TestCardStatsStartingSeatFilter(t *testing.T) {
	d := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	ratings := synthRatings([]int64{1, 2}, 2, "2026-06-01", nil)
	rows := []cardStatsSeatRow{
		// Storage seat=1 is homer, but real startingSeat=2; moses has storage seat=2, startingSeat=1.
		{gameID: 1, gameName: "Known", date: d, rated: true, seat: 1, startingSeat: 2, playerID: 1, player: "P1", place: 1, culture: 100, hasCards: true, leaders: []string{"homer"}},
		{gameID: 1, gameName: "Known", date: d, rated: true, seat: 2, startingSeat: 1, playerID: 2, player: "P2", place: 2, culture: 90, hasCards: true, leaders: []string{"moses"}},
		// Unknown startingSeat=0 must be excluded when filtering by Seat: 1.
		{gameID: 2, gameName: "Unknown", date: d, rated: true, seat: 1, startingSeat: 0, playerID: 1, player: "P1", place: 1, culture: 100, hasCards: true, leaders: []string{"aristotle"}},
		{gameID: 2, gameName: "Unknown", date: d, rated: true, seat: 2, startingSeat: 0, playerID: 2, player: "P2", place: 2, culture: 90, hasCards: true, leaders: []string{"cleopatra"}},
	}
	games, baseline, cards := computeCardStats(CardStatsFilter{Seat: 1}, rows, ratings, nil)
	if games != 1 || baseline.LoggedSeats != 1 {
		t.Fatalf("Seat=1 filter got games=%d seats=%d, want 1 and 1", games, baseline.LoggedSeats)
	}
	apps := map[string]int{}
	for _, c := range cards {
		if c.Appearances > 0 {
			apps[c.ID] = c.Appearances
		}
	}
	if apps["moses"] != 1 || apps["homer"] != 0 || apps["aristotle"] != 0 {
		t.Fatalf("Seat=1 filter matched unexpected cards: %v", apps)
	}
}
