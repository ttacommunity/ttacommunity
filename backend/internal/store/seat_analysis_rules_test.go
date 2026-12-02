// Unit tests of how seat statistics are added up and laid out, from the rows a run recorded: no database.
package store

import "testing"

func TestTallySeatCounts(t *testing.T) {
	tiers := tallySeatCounts([]seatCountRow{
		{tier: "grandmaster", players: 2, seat: 1, place: 1, count: 3, wins: 3, winShares: 3},
		{tier: "master", players: 2, seat: 1, place: 1, count: 2, wins: 1, draws: 1, winShares: 1.5},
		{tier: "master", players: 2, seat: 1, place: 2, count: 4},
	})
	all := tiers["all"]
	if got := all.places[[3]int{2, 1, 1}]; got != 5 {
		t.Errorf("all tiers' 2P seat 1 firsts = %d, want 5: every tier's added", got)
	}
	if got := all.winShares[[2]int{2, 1}]; got != 4.5 {
		t.Errorf("all tiers' 2P seat 1 win shares = %v, want 4.5", got)
	}
	if m := tiers["master"]; m.places[[3]int{2, 1, 2}] != 4 || m.wins[[2]int{2, 1}] != 1 || m.draws[[2]int{2, 1}] != 1 {
		t.Errorf("master = %+v, want its own rows only", m)
	}
	if _, ok := tiers["beginner"]; !ok {
		t.Error("a tier without rows is missing, want it empty")
	}
}

func TestSeatTier(t *testing.T) {
	tiers := tallySeatCounts([]seatCountRow{{tier: "master", players: 2, seat: 1, place: 1, count: 1}})
	if got := seatTier(tiers, "master").places[[3]int{2, 1, 1}]; got != 1 {
		t.Errorf("seatTier(master) firsts = %d, want master's", got)
	}
	if got := seatTier(tiers, "legend").places[[3]int{2, 1, 1}]; got != 1 {
		t.Errorf("seatTier(an unknown tier) firsts = %d, want all tiers'", got)
	}
}

func TestSeatGroups(t *testing.T) {
	c := tallySeatCounts([]seatCountRow{
		{tier: "master", players: 2, seat: 1, place: 1, count: 1, wins: 1, winShares: 1},
		{tier: "master", players: 2, seat: 1, place: 2, count: 2, winShares: 0},
		{tier: "master", players: 2, seat: 2, place: 1, count: 2, wins: 2, winShares: 2},
		{tier: "master", players: 2, seat: 2, place: 2, count: 1},
		{tier: "master", players: 3, seat: 1, place: 1, count: 1, draws: 1, winShares: 1.0 / 3},
	})["all"]
	both := seatGroups(c, 0)
	if len(both) != 3 || both[0].PlayerCount != 2 || both[2].PlayerCount != 4 {
		t.Fatalf("every format = %d groups, want 2P, 3P and 4P", len(both))
	}
	duel := both[0]
	if duel.TotalGames != 3 || duel.Seats[0].Games != 3 || duel.Seats[0].Wins != 1 || duel.Seats[0].WinRate != 33.33 {
		t.Errorf("2P = %d games, seat 1 %+v; want 3 games, seat 1 3 games, 1 win, 33.33%%", duel.TotalGames, duel.Seats[0])
	}
	if p := duel.Seats[0].Places; len(p) != 2 || p[1].Count != 2 || p[1].Rate != 66.67 {
		t.Errorf("seat 1's places = %+v, want second twice, 66.67%%", p)
	}
	if trio := both[1].Seats[0]; trio.WinRate != 33.33 || trio.Draws != 1 {
		t.Errorf("3P seat 1 = %+v, want a third of a win in a tie: 33.33%%, a draw", trio)
	}
	if empty := both[2].Seats[0]; empty.Games != 0 || empty.WinRate != 0 || empty.Places[0].Rate != 0 {
		t.Errorf("4P seat 1 with no games = %+v, want zeros", empty)
	}
	if one := seatGroups(c, 3); len(one) != 1 || one[0].PlayerCount != 3 {
		t.Errorf("format 3 = %+v, want the 3P group alone", one)
	}
}
