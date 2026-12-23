package cge

import (
	"testing"
)

func seat(n int, id string, result string, score int) Seat {
	s := Seat{Seat: n, Player: &Player{ID: id, Login: id}, Result: result}
	if result == "finished" {
		s.Score = &score
	}
	return s
}

func ours(id int64, name, code string, played bool, seats ...OurSeat) OurGame {
	return OurGame{ID: id, Name: name, ShareCode: code, Played: played, Seats: seats}
}

func TestSeatPlayers(t *testing.T) {
	who := func(p Player) int64 { return map[string]int64{"ann": 1}[p.ID] }
	game := Game{Players: []Seat{seat(1, "ann", "", 0), seat(2, "new-id", "", 0), {Seat: 3}}}
	tests := []struct {
		name string
		ours []OurSeat
		want []int64
	}{
		{"a player we know is theirs, one we do not is our seat's at the same starting position",
			[]OurSeat{{Player: 2, Position: 2}, {Player: 1, Position: 1}}, []int64{1, 2, 0}},
		{"with no starting positions of ours, the one player left over is the one seat left over",
			[]OurSeat{{Player: 2}, {Player: 1}}, []int64{1, 2, 0}},
		{"a player known as another than our seat's is kept as known",
			[]OurSeat{{Player: 5, Position: 1}, {Player: 2, Position: 2}}, []int64{1, 2, 0}},
		{"with no game of ours, only the players we know",
			nil, []int64{1, 0, 0}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := SeatPlayers(game, tt.ours, who)
			if len(got) != len(tt.want) {
				t.Fatalf("SeatPlayers = %v, want %v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("SeatPlayers = %v, want %v", got, tt.want)
					break
				}
			}
		})
	}
}

func TestSamePlayers(t *testing.T) {
	who := func(p Player) int64 { return map[string]int64{"ann": 1, "bob": 2}[p.ID] }
	game := Game{State: "finished", Players: []Seat{seat(1, "ann", "finished", 200), seat(2, "bob", "finished", 150)}}
	tests := []struct {
		name string
		ours OurGame
		want bool
	}{
		{"the same players in the same seats, with other scores", ours(10, "", "", true, OurSeat{Player: 1, Position: 1, Culture: 90}, OurSeat{Player: 2, Position: 2, Culture: 80}), true},
		{"a player more", ours(10, "", "", true, OurSeat{Player: 1, Position: 1}, OurSeat{Player: 2, Position: 2}, OurSeat{Player: 3, Position: 3}), false},
		{"the seats the other way round", ours(10, "", "", true, OurSeat{Player: 2, Position: 1}, OurSeat{Player: 1, Position: 2}), false},
		{"a game that has one of CGE's names", ours(10, "Group A - Game 7", "", true, OurSeat{Player: 1, Position: 1}, OurSeat{Player: 2, Position: 2}), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SamePlayers(game, tt.ours, who); got != tt.want {
				t.Errorf("SamePlayers = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSameScores(t *testing.T) {
	who := func(p Player) int64 { return map[string]int64{"ann": 1, "bob": 2}[p.ID] }
	held := ours(7, "", "KALOBE", true, OurSeat{Player: 1, Position: 1, Culture: 200}, OurSeat{Player: 2, Position: 2, Culture: 150})
	gaveUp := ours(8, "", "KALOBE", true, OurSeat{Player: 1, Position: 1, Culture: 200}, OurSeat{Player: 2, Position: 2, Culture: 0})
	tests := []struct {
		name  string
		seats []Seat
		ours  OurGame
		want  bool
	}{
		{"each player's score is ours", []Seat{seat(1, "ann", "finished", 200), seat(2, "bob", "finished", 150)}, held, true},
		{"a score that is not ours", []Seat{seat(1, "ann", "finished", 201), seat(2, "bob", "finished", 150)}, held, false},
		{"a player who did not finish counts 0", []Seat{seat(1, "ann", "finished", 200), seat(2, "bob", "resigned", 90)}, gaveUp, true},
		{"a player who did not finish, where ours holds a score", []Seat{seat(1, "ann", "finished", 200), seat(2, "bob", "resigned", 90)}, held, false},
		{"a player we cannot tell is left out", []Seat{seat(1, "ann", "finished", 200), seat(2, "stranger", "finished", 3)}, held, true},
		{"a player ours has no seat for", []Seat{seat(1, "ann", "finished", 200), seat(2, "bob", "finished", 150)},
			ours(9, "", "KALOBE", true, OurSeat{Player: 1, Position: 1, Culture: 200}), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SameScores(Game{State: "finished", Players: tt.seats}, tt.ours, who); got != tt.want {
				t.Errorf("SameScores = %v, want %v", got, tt.want)
			}
		})
	}
}
