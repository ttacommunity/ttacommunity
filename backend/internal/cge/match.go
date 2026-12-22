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
// the index of CGE's: first by CGE's name, then by share code, then by its players (SamePlayers), with their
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

// fit says whether a game of ours with none of CGE's names could be CGE's game g: SamePlayers, no other share
// code, and for a game of ours that was played, g finished with the same culture in every seat.
func fit(g Game, o OurGame, who func(Player) int64) int {
	seats, ok := pairSeats(g, o, who)
	if !ok || (g.ShareCode != "" && o.ShareCode != "" && g.ShareCode != o.ShareCode) {
		return noFit
	}
	if !o.Played {
		return fitsUnplayed
	}
	if g.State != "finished" {
		return noFit
	}
	for i, s := range g.Players {
		culture := 0.0
		if s.Result == "finished" && s.Score != nil {
			culture = float64(*s.Score)
		}
		if s.Player != nil && seats[i].Culture != culture {
			return noFit
		}
	}
	return fitsPlayed
}

// SamePlayers reports whether a game of ours with none of CGE's names has the players of CGE's game g: each one
// we can tell in a seat of ours, at the same starting position where ours records it, and each one we cannot
// tell (a deleted account, a login new to us) at the starting position of a seat of ours left over, with at least
// one we can tell. A seat of g without an account is none of ours.
func SamePlayers(g Game, o OurGame, who func(Player) int64) bool {
	_, ok := pairSeats(g, o, who)
	return ok
}

// SameScores reports whether our played game o holds, for each player of CGE's finished game g that who can tell,
// a seat with the culture CGE gives: the score of a player who finished, 0 for one who did not.
func SameScores(g Game, o OurGame, who func(Player) int64) bool {
	for _, s := range g.Players {
		if s.Player == nil || who(*s.Player) == 0 {
			continue
		}
		culture := 0.0
		if s.Result == "finished" && s.Score != nil {
			culture = float64(*s.Score)
		}
		player := who(*s.Player)
		if !slices.ContainsFunc(o.Seats, func(h OurSeat) bool { return h.Player == player && h.Culture == culture }) {
			return false
		}
	}
	return true
}

// pairSeats returns our seat for each of g's (none for a seat without an account), and whether SamePlayers holds.
func pairSeats(g Game, o OurGame, who func(Player) int64) ([]OurSeat, bool) {
	if o.Name != "" {
		return nil, false
	}
	left := slices.Clone(o.Seats)
	paired := make([]OurSeat, len(g.Players))
	take := func(i int, fits func(OurSeat) bool) bool {
		at := slices.IndexFunc(left, fits)
		if at < 0 {
			return false
		}
		paired[i] = left[at]
		left = slices.Delete(left, at, at+1)
		return true
	}
	told := 0
	for i, s := range g.Players {
		if s.Player == nil || who(*s.Player) == 0 {
			continue
		}
		player := who(*s.Player)
		if !take(i, func(h OurSeat) bool { return h.Player == player && (h.Position == 0 || h.Position == s.Seat) }) {
			return nil, false
		}
		told++
	}
	for i, s := range g.Players {
		if s.Player == nil || who(*s.Player) != 0 {
			continue
		}
		if !take(i, func(h OurSeat) bool { return h.Position == s.Seat }) {
			return nil, false
		}
	}
	return paired, told > 0 && len(left) == 0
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
