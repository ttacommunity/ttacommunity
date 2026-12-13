package cge

import "slices"

// OurSeat is a seat of a game we hold: its player, its starting position (1 for the first player, 0 when not
// known) and its culture, 0 unless it finished.
type OurSeat struct {
	Player   int64
	Position int
	Culture  float64
}

// OurGame is a game we hold in a group: CGE's name for it ("" when an extract loaded it, which carries none), its
// share code ("" for none), whether it has been played, and its seats.
type OurGame struct {
	ID        int64
	Name      string
	ShareCode string
	Played    bool
	Seats     []OurSeat
}

// How well a game of ours fits one of CGE's by its players.
const (
	noFit = iota
	fitsUnplayed
	fitsPlayed
)

// MatchGames matches a CGE group's games to ours of that group, each of ours once, and returns our game's id by
// the index of CGE's: first by CGE's name, then by share code, then by the players in their seats, with their
// scores for a game we hold as played, before one not played yet. who gives our player for CGE's, 0 when we
// cannot tell. Games alike in all of that are matched in order.
func MatchGames(games []Game, ours []OurGame, who func(Player) int64) map[int]int64 {
	matched := map[int]int64{}
	used := map[int64]bool{}
	pass := func(fits func(Game, OurGame) bool) {
		for i, g := range games {
			if _, done := matched[i]; done {
				continue
			}
			for _, o := range ours {
				if !used[o.ID] && fits(g, o) {
					matched[i], used[o.ID] = o.ID, true
					break
				}
			}
		}
	}
	pass(func(g Game, o OurGame) bool { return o.Name != "" && o.Name == g.Name })
	pass(func(g Game, o OurGame) bool { return o.Name == "" && o.ShareCode != "" && o.ShareCode == g.ShareCode })
	pass(func(g Game, o OurGame) bool { return fit(g, o, who) == fitsPlayed })
	pass(func(g Game, o OurGame) bool { return fit(g, o, who) == fitsUnplayed })
	return matched
}

// fit says whether a game of ours with none of CGE's names could be CGE's game g: the same players, each known
// to us, in the same starting positions where ours records them, no other share code, and for a game of ours
// that was played, g finished with the same culture in every seat.
func fit(g Game, o OurGame, who func(Player) int64) int {
	if o.Name != "" || (g.ShareCode != "" && o.ShareCode != "" && g.ShareCode != o.ShareCode) {
		return noFit
	}
	if o.Played && g.State != "finished" {
		return noFit
	}
	left := slices.Clone(o.Seats)
	for _, s := range g.Players {
		if s.Player == nil {
			continue
		}
		player := who(*s.Player)
		at := slices.IndexFunc(left, func(h OurSeat) bool {
			return player != 0 && h.Player == player && (h.Position == 0 || h.Position == s.Seat)
		})
		if at < 0 {
			return noFit
		}
		culture := 0.0
		if s.Result == "finished" && s.Score != nil {
			culture = float64(*s.Score)
		}
		if o.Played && left[at].Culture != culture {
			return noFit
		}
		left = slices.Delete(left, at, at+1)
	}
	if len(left) > 0 {
		return noFit
	}
	if o.Played {
		return fitsPlayed
	}
	return fitsUnplayed
}

// SeatPlayers returns our player for each seat of CGE's game g, 0 for a seat without an account or a player we
// cannot tell: the player who gives, else the player of our matched game's seat (ours, nil when unmatched) at the
// same starting position, else, when one of CGE's players and one of ours are left over, that one.
func SeatPlayers(g Game, ours []OurSeat, who func(Player) int64) []int64 {
	players := make([]int64, len(g.Players))
	taken := map[int64]bool{}
	for i, s := range g.Players {
		if s.Player != nil {
			players[i] = who(*s.Player)
			taken[players[i]] = true
		}
	}
	var unknown []int
	for i, s := range g.Players {
		if s.Player == nil || players[i] != 0 {
			continue
		}
		at := slices.IndexFunc(ours, func(h OurSeat) bool { return h.Position == s.Seat && !taken[h.Player] })
		if at < 0 {
			unknown = append(unknown, i)
			continue
		}
		players[i], taken[ours[at].Player] = ours[at].Player, true
	}
	var free []int64
	for _, h := range ours {
		if !taken[h.Player] {
			free = append(free, h.Player)
		}
	}
	if len(unknown) == 1 && len(free) == 1 {
		players[unknown[0]] = free[0]
	}
	return players
}
