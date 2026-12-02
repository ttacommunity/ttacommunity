// Unit tests of how a series' stage counts add up to its seasons: no database.
package store

import "testing"

func TestAddStageCount(t *testing.T) {
	var out []SeasonCount
	for _, r := range []stageCountRow{
		{season: "2024", seasonPlayers: 9, stage: StageCount{Stage: "Stage 1", Number: 1, Games: 4, Finished: 3, Players: 8}},
		{season: "2024", seasonPlayers: 9, stage: StageCount{Stage: "Final", Number: 2, Games: 1, Finished: 1, Players: 4}},
		{season: "2025", seasonPlayers: 2, stage: StageCount{Stage: "", Number: 1, Games: 2, Players: 2}},
	} {
		out = addStageCount(out, r)
	}
	if len(out) != 2 || out[0].Games != 5 || out[0].Finished != 4 || out[0].Players != 9 || len(out[0].Stages) != 2 {
		t.Errorf("2024 = %+v, want 5 games, 4 finished, the season's 9 players, two stages", out[0])
	}
	if len(out) == 2 && (out[1].Season != "2025" || out[1].Games != 2 || out[1].Finished != 0) {
		t.Errorf("2025 = %+v, want 2 games, none finished", out[1])
	}
}
