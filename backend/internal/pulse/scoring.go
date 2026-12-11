// 2v2 team scoring for TTA Pulse matches.
package pulse

// TeamOutcome is the team result of a finished 2v2 match.
type TeamOutcome string

const (
	OutcomeTeam1Win TeamOutcome = "team1_win"
	OutcomeTeam2Win TeamOutcome = "team2_win"
	OutcomeDraw     TeamOutcome = "draw"
)

// PlayerResult holds one player's finished CGE result and team assignment.
type PlayerResult struct {
	PlayerID int64
	Team     int
	Result   string
	Score    *int
}

// TeamScore summarizes both teams' culture totals and the resulting outcome.
type TeamScore struct {
	Outcome    TeamOutcome
	Team1Score int
	Team2Score int
}

// Score2v2 computes the 2v2 team outcome: a timeout on one team forfeits that team,
// timeouts on both teams draw, and otherwise the higher culture sum wins (exact tie draws).
func Score2v2(players []PlayerResult) TeamScore {
	var out TeamScore
	var t1Timeout, t2Timeout bool
	for _, p := range players {
		switch p.Team {
		case 1:
			if p.Result == "timed_out" {
				t1Timeout = true
			}
			if p.Score != nil {
				out.Team1Score += *p.Score
			}
		case 2:
			if p.Result == "timed_out" {
				t2Timeout = true
			}
			if p.Score != nil {
				out.Team2Score += *p.Score
			}
		}
	}
	switch {
	case t1Timeout && t2Timeout:
		out.Outcome = OutcomeDraw
	case t1Timeout:
		out.Outcome = OutcomeTeam2Win
	case t2Timeout:
		out.Outcome = OutcomeTeam1Win
	case out.Team1Score > out.Team2Score:
		out.Outcome = OutcomeTeam1Win
	case out.Team2Score > out.Team1Score:
		out.Outcome = OutcomeTeam2Win
	default:
		out.Outcome = OutcomeDraw
	}
	return out
}
