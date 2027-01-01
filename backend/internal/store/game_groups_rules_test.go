package store

import (
	"fmt"
	"strings"
	"testing"
)

// seated is a game in state with a seat for each player id, given with its place and outcome; place 0 is none.
func seated(state string, seats ...GroupSeat) GroupGame {
	return GroupGame{State: state, Seats: seats}
}

// seatOf is a seat of the player id, named by a letter, at place.
func seatOf(id int64, place int) GroupSeat {
	s := GroupSeat{id: id, Name: string(rune('a' + id - 1))}
	if place > 0 {
		s.Place = &place
	}
	return s
}

// groupLine writes a group's status, players with their games won, and the games' seats.
func groupLine(g GameGroup) string {
	var parts []string
	for _, p := range g.Players {
		parts = append(parts, fmt.Sprintf("%s%d", p.Name, p.Won))
	}
	line := fmt.Sprintf("%s match=%v %s", g.Status, g.Match, strings.Join(parts, " "))
	for _, x := range g.Games {
		line += " | "
		for _, s := range x.Seats {
			line += s.Name
		}
	}
	return line
}

func TestAGroupIsAMatchWhenTheSamePlayersMeetInEveryGame(t *testing.T) {
	a, b, c := GroupPlayer{id: 1, Name: "a"}, GroupPlayer{id: 2, Name: "b"}, GroupPlayer{id: 3, Name: "c"}
	tests := []struct {
		name    string
		state   string
		members []GroupPlayer
		games   []GroupGame
		want    string
	}{
		{"no game yet", "prepared", []GroupPlayer{a, b}, nil, "waiting match=false a0 b0"},
		{"one game, its seats in place order", "finished", []GroupPlayer{a, b}, []GroupGame{seated("played", seatOf(2, 1), seatOf(1, 2))}, "finished match=false a0 b0 | ba"},
		{"a match, its winner first in every game", "finished", []GroupPlayer{a, b},
			[]GroupGame{seated("played", seatOf(2, 1), seatOf(1, 2)), seated("played", seatOf(1, 1), seatOf(2, 2)), seated("played", seatOf(2, 1), seatOf(1, 2))},
			"finished match=true b2 a1 | ba | ba | ba"},
		{"a level game counts for nobody", "finished", []GroupPlayer{a, b},
			[]GroupGame{seated("played", seatOf(1, 1), seatOf(2, 1)), seated("played", seatOf(2, 1), seatOf(1, 2))}, "finished match=true b1 a0 | ba | ba"},
		{"a match with a game going", "running", []GroupPlayer{a, b},
			[]GroupGame{seated("played", seatOf(2, 1), seatOf(1, 2)), seated("running", seatOf(1, 0), seatOf(2, 0))}, "running match=true b1 a0 | ba | ba"},
		{"separate games between different players", "finished", []GroupPlayer{a, b, c},
			[]GroupGame{seated("played", seatOf(1, 1), seatOf(2, 2)), seated("played", seatOf(3, 1), seatOf(1, 2))}, "finished match=false a0 b0 c0 | ab | ca"},
		{"a game left going in a finished group is dropped", "finished", []GroupPlayer{a, b},
			[]GroupGame{seated("played", seatOf(1, 1), seatOf(2, 2)), seated("running", seatOf(1, 0), seatOf(2, 0))}, "finished match=false a0 b0 | ab"},
		{"a player who sat in without being a member", "finished", []GroupPlayer{a}, []GroupGame{seated("played", seatOf(3, 1), seatOf(1, 2))}, "finished match=false a0 c0 | ca"},
		{"games CGE has no state for, all played", "", nil, []GroupGame{seated("played", seatOf(1, 1))}, "finished match=false a0 | a"},
		{"games CGE has no state for, one going", "", nil, []GroupGame{seated("played", seatOf(1, 1)), seated("running", seatOf(2, 0))}, "running match=false a0 b0 | a | b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := groupLine(newGameGroup("A", tt.state, tt.members, tt.games)); got != tt.want {
				t.Errorf("got = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestChosenStageOpensOnTheOneBeingPlayed(t *testing.T) {
	over, going, whole := stageChoice{label: "Stage 1"}, stageChoice{label: "Stage 2", running: true}, stageChoice{}
	tests := []struct {
		name    string
		choices []stageChoice
		stage   *string
		want    int
	}{
		{"the stage being played before the whole season", []stageChoice{over, going, whole}, nil, 1},
		{"the last once all are over", []stageChoice{over, whole}, nil, 1},
		{"the stage asked for", []stageChoice{over, going}, ptrTo("Stage 1"), 0},
		{"an unknown stage", []stageChoice{over, going}, ptrTo("Stage 9"), -1},
		{"a season without players", nil, nil, -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := chosenStage(tt.choices, tt.stage); got != tt.want {
				t.Errorf("got = %d, want %d", got, tt.want)
			}
		})
	}
}
