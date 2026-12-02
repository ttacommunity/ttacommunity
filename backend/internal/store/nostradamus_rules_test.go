// Unit tests of how a Nostradamus game's rounds and standings are put together from what was read: no database.
package store

import (
	"slices"
	"testing"
)

func TestAddRoundRow(t *testing.T) {
	q1, q2 := int64(10), int64(11)
	label, prompt, kind := "Q", "Who wins?", "pick"
	points, near, picks, last := 5, 2, 1, false
	question := func(id *int64) roundRow {
		return roundRow{id: id, label: &label, prompt: &prompt, kind: &kind, points: &points, near: &near, picks: &picks, last: &last,
			choices: []string{"ann", "bob"}, seeds: []int{1, 2}, ranks: []int{3, 4}, values: []string{"ann"}, answers: []int{7}}
	}
	var rounds []NostradamusRound
	r1 := question(&q1)
	r1.round = NostradamusRound{ID: 1, Label: "R1"}
	r2 := question(&q2)
	r2.round = NostradamusRound{ID: 1, Label: "R1"}
	empty := roundRow{round: NostradamusRound{ID: 2, Label: "R2"}}
	for _, row := range []roundRow{r1, r2, empty} {
		rounds = addRoundRow(rounds, row)
	}
	if len(rounds) != 2 || len(rounds[0].Questions) != 2 || len(rounds[1].Questions) != 0 {
		t.Fatalf("rounds = %+v, want R1 with two questions and R2 with none", rounds)
	}
	q := rounds[0].Questions[0]
	if q.ID != 10 || q.Points != 5 || len(q.Choices) != 2 || q.Choices[1].Seed != 2 || q.Choices[1].LeaderboardRank != 4 || q.Counts[0].Answers != 7 {
		t.Errorf("first question = %+v, want its choices with seeds and ranks, and its counts", q)
	}
}

func TestAddStandingRow(t *testing.T) {
	var scored []string
	var standings []NostradamusStanding
	last := int64(-1)
	rows := []standingRow{
		{id: 1, standing: NostradamusStanding{Name: "ann"}, score: NostradamusRoundScore{Label: "R1", Points: 5}},
		{id: 1, standing: NostradamusStanding{Name: "ann"}, score: NostradamusRoundScore{Label: "R2", Points: 3}},
		{id: 2, standing: NostradamusStanding{Name: "bob"}, score: NostradamusRoundScore{Label: "R1", Points: 4}},
	}
	for _, r := range rows {
		scored, standings, last = addStandingRow(scored, standings, last, r)
	}
	if len(standings) != 2 || standings[0].Total != 8 || len(standings[0].Rounds) != 2 || standings[1].Total != 4 {
		t.Errorf("standings = %+v, want ann 8 over two rounds, bob 4", standings)
	}
	if !slices.Equal(scored, []string{"R1", "R2"}) {
		t.Errorf("scored = %q, want each round once, in order", scored)
	}
}

func TestEditionFinished(t *testing.T) {
	for _, tt := range []struct{ marked, tournament, want bool }{{false, false, false}, {true, false, true}, {false, true, true}} {
		e := NostradamusEdition{MarkedFinished: tt.marked, TournamentFinished: tt.tournament}
		if got := editionFinished(e); got != tt.want {
			t.Errorf("editionFinished(marked %v, tournament %v) = %v, want %v", tt.marked, tt.tournament, got, tt.want)
		}
	}
}
