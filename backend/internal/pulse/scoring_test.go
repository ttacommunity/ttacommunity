// Tests for 2v2 team scoring rules (culture sum, exact ties, and timeout forfeits).
package pulse

import "testing"

func intPtr(v int) *int { return &v }

func TestScore2v2(t *testing.T) {
	cases := []struct {
		name      string
		players   []PlayerResult
		wantWin   TeamOutcome
		wantTeam1 int
		wantTeam2 int
	}{
		{
			name: "higher culture sum wins",
			players: []PlayerResult{
				{PlayerID: 1, Team: 1, Result: "finished", Score: intPtr(200)},
				{PlayerID: 2, Team: 1, Result: "finished", Score: intPtr(150)},
				{PlayerID: 3, Team: 2, Result: "finished", Score: intPtr(190)},
				{PlayerID: 4, Team: 2, Result: "finished", Score: intPtr(140)},
			},
			wantWin: OutcomeTeam1Win, wantTeam1: 350, wantTeam2: 330,
		},
		{
			name: "exact tie is a draw even if one player finished first",
			players: []PlayerResult{
				{PlayerID: 1, Team: 1, Result: "finished", Score: intPtr(210)},
				{PlayerID: 2, Team: 1, Result: "finished", Score: intPtr(130)},
				{PlayerID: 3, Team: 2, Result: "finished", Score: intPtr(175)},
				{PlayerID: 4, Team: 2, Result: "finished", Score: intPtr(165)},
			},
			wantWin: OutcomeDraw, wantTeam1: 340, wantTeam2: 340,
		},
		{
			name: "resigned negative score counts in team sum",
			players: []PlayerResult{
				{PlayerID: 1, Team: 1, Result: "finished", Score: intPtr(180)},
				{PlayerID: 2, Team: 1, Result: "resigned", Score: intPtr(-10)},
				{PlayerID: 3, Team: 2, Result: "finished", Score: intPtr(100)},
				{PlayerID: 4, Team: 2, Result: "finished", Score: intPtr(80)},
			},
			wantWin: OutcomeTeam2Win, wantTeam1: 170, wantTeam2: 180,
		},
		{
			name: "single teammate timeout loses for that team regardless of score",
			players: []PlayerResult{
				{PlayerID: 1, Team: 1, Result: "finished", Score: intPtr(300)},
				{PlayerID: 2, Team: 1, Result: "timed_out", Score: nil},
				{PlayerID: 3, Team: 2, Result: "finished", Score: intPtr(100)},
				{PlayerID: 4, Team: 2, Result: "finished", Score: intPtr(90)},
			},
			wantWin: OutcomeTeam2Win, wantTeam1: 300, wantTeam2: 190,
		},
		{
			name: "timeouts on both teams result in a draw",
			players: []PlayerResult{
				{PlayerID: 1, Team: 1, Result: "timed_out", Score: nil},
				{PlayerID: 2, Team: 1, Result: "finished", Score: intPtr(200)},
				{PlayerID: 3, Team: 2, Result: "timed_out", Score: nil},
				{PlayerID: 4, Team: 2, Result: "finished", Score: intPtr(150)},
			},
			wantWin: OutcomeDraw, wantTeam1: 200, wantTeam2: 150,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Score2v2(tc.players)
			if got.Outcome != tc.wantWin || got.Team1Score != tc.wantTeam1 || got.Team2Score != tc.wantTeam2 {
				t.Errorf("Score2v2() = %+v, want outcome=%q team1=%d team2=%d",
					got, tc.wantWin, tc.wantTeam1, tc.wantTeam2)
			}
		})
	}
}
