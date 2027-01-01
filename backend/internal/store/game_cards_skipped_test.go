package store

import (
	"testing"
	"time"

	"ttacommunity/backend/internal/ttacards"
)

func TestComputeCardStatsAndDetailSkippedCards(t *testing.T) {
	day := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	seats := []cardStatsSeatRow{
		// Game 1 reaches Age III via Seat 1's Internet.
		{gameID: 1, gameName: "Age III game", date: day, seat: 1, playerID: 1, player: "Ann", place: 1, culture: 200, hasCards: true,
			leaders: []string{"moses"}, wonders: []string{"internet"}},
		{gameID: 1, gameName: "Age III game", date: day, seat: 2, playerID: 2, player: "Bob", place: 2, culture: 160, hasCards: true,
			leaders: []string{"homer", "isaac_newton"}, wonders: []string{"pyramids"}},
		// Game 2 ends early in Age I (max age across all seats is Age I).
		{gameID: 2, gameName: "Early resign", date: day, seat: 1, playerID: 1, player: "Ann", place: 1, culture: 40, hasCards: true,
			leaders: []string{"homer", "saladin"}, wonders: nil},
		{gameID: 2, gameName: "Early resign", date: day, seat: 2, playerID: 2, player: "Bob", place: 2, culture: 20, hasCards: true,
			leaders: []string{"moses"}, wonders: nil},
	}

	_, _, allStats := computeCardStats(CardStatsFilter{}, seats, nil, nil)
	byID := map[string]CardStat{}
	for _, s := range allStats {
		byID[s.ID] = s
	}

	wantApps := map[string]int{
		"none_leader_a":   0,
		"none_wonder_a":   3, // Ann g1, Ann g2, Bob g2
		"none_leader_i":   3, // Ann g1, Bob g1, Bob g2 (Ann g2 has Saladin)
		"none_wonder_i":   4, // Both games reached Age I; no Age I wonders
		"none_leader_ii":  1, // Ann g1 only (Bob g1 has Newton; g2 stopped in Age I)
		"none_wonder_ii":  2, // Ann g1, Bob g1 (g2 stopped in Age I)
		"none_leader_iii": 2, // Ann g1, Bob g1 (g2 stopped in Age I)
		"none_wonder_iii": 1, // Bob g1 only (Ann g1 has Internet; g2 stopped in Age I)
	}
	for id, want := range wantApps {
		if got := byID[id].Appearances; got != want {
			t.Errorf("%s appearances = %d, want %d", id, got, want)
		}
	}

	// Filtering to Age A Wonders returns the 8 real wonders plus No Age A Wonder (9 rows).
	_, _, ageAWonders := computeCardStats(CardStatsFilter{Kind: "wonder", Age: "A"}, seats, nil, nil)
	if len(ageAWonders) != 9 {
		t.Fatalf("Age A wonders count = %d, want 9", len(ageAWonders))
	}

	// Player filter still sees opponent cards for the game's max age (Bob g1 reached Age III via Ann).
	_, _, bobStats := computeCardStats(CardStatsFilter{Player: "Bob"}, seats, nil, nil)
	bobByID := map[string]CardStat{}
	for _, s := range bobStats {
		bobByID[s.ID] = s
	}
	if got := bobByID["none_wonder_iii"].Appearances; got != 1 {
		t.Errorf("Bob none_wonder_iii = %d, want 1 (Ann reached Age III)", got)
	}
	if got := bobByID["none_leader_ii"].Appearances; got != 0 {
		t.Errorf("Bob none_leader_ii = %d, want 0 (Bob has Newton in g1, g2 stopped in Age I)", got)
	}

	// Detail & combo queries support synthetic skipped cards.
	noAWonder, ok := ttacards.LookupStatCard("none_wonder_a")
	if !ok {
		t.Fatal("missing none_wonder_a")
	}
	moses, ok := ttacards.LookupStatCard("moses")
	if !ok {
		t.Fatal("missing moses")
	}
	detail := computeCardDetail(noAWonder, nil, CardStatsFilter{}, seats, nil, nil, 1)
	if detail.Stats.Appearances != 3 || detail.Games.Total != 3 {
		t.Errorf("detail none_wonder_a = apps:%d total:%d, want 3, 3", detail.Stats.Appearances, detail.Games.Total)
	}
	combo := computeCardDetail(moses, []ttacards.Card{noAWonder}, CardStatsFilter{}, seats, nil, nil, 1)
	if combo.Stats.Appearances != 2 || combo.Games.Total != 2 {
		t.Errorf("combo moses+none_wonder_a = apps:%d total:%d, want 2, 2", combo.Stats.Appearances, combo.Games.Total)
	}
}
