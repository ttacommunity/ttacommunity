// What a player may do about the time of their match: propose one, or accept the opponent's.
package blitz

import "time"

// TimeMatch is a match as one of its players sees it for its time: their side, the side proposing the latest time
// ("" for none), that time, whether it is agreed, and whether the match is decided, a bye, or in a round the next
// round followed.
type TimeMatch struct {
	Me, ProposedBy       string
	StartsAt             time.Time
	Agreed               bool
	Decided, Bye, Closed bool
}

// TimeActions returns what the player may do about the match's time at now: accept the opponent's proposal while it
// waits and is still ahead, and propose one (again); nil once the match is decided, closed, or a bye.
func TimeActions(m TimeMatch, now time.Time) []string {
	if m.Decided || m.Bye || m.Closed {
		return nil
	}
	if m.ProposedBy != "" && m.ProposedBy != m.Me && !m.Agreed && m.StartsAt.After(now) {
		return []string{"accept", "propose"}
	}
	return []string{"propose"}
}
