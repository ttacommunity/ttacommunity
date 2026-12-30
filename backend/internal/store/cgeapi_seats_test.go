package store

import (
	"slices"
	"testing"

	"ttacommunity/backend/internal/cge"
)

func TestPlayedSeatsLeavesOutAPlayerDroppedBeforeTheStart(t *testing.T) {
	player := func(id string) *cge.Player { return &cge.Player{ID: id, Login: id} }
	timedOut := func(seat int, id string) cge.Seat {
		return cge.Seat{Seat: seat, Player: player(id), Result: "timed_out"}
	}
	done := func(seat int, id string) cge.Seat {
		one, score := 1, 180
		return cge.Seat{Seat: seat, Player: player(id), Result: "finished", Standing: &one, Score: &score}
	}
	standings := func(ids ...string) cge.Group {
		g := cge.Group{Name: "Group A", Type: "regular"}
		for _, id := range ids {
			g.Standings = append(g.Standings, cge.Standing{Player: *player(id)})
		}
		return g
	}
	abandoned := cge.Group{Name: "Abandoned", Type: "dropped", Players: []cge.Player{*player("cat")}}
	tests := []struct {
		name        string
		state       string
		seats       []cge.Seat
		stage       []cge.Group
		want        []string
		wantDropped int
	}{
		{"a player listed nowhere in the stage never played: the rest are seated from 1", "finished",
			[]cge.Seat{timedOut(1, "cat"), done(2, "ann"), timedOut(3, "bob")},
			[]cge.Group{standings("ann", "bob")}, []string{"1 ann", "2 bob"}, 1},
		{"a player who abandoned the tournament timed out", "finished", []cge.Seat{done(1, "ann"), timedOut(2, "cat")},
			[]cge.Group{standings("ann"), abandoned}, []string{"1 ann", "2 cat"}, 0},
		{"a player in the standings of another group of the stage timed out", "finished", []cge.Seat{done(1, "ann"), timedOut(2, "dan")},
			[]cge.Group{standings("ann"), {Name: "Group B", Standings: []cge.Standing{{Player: *player("dan")}}}}, []string{"1 ann", "2 dan"}, 0},
		{"a game still running keeps every seat", "running", []cge.Seat{done(1, "ann"), timedOut(2, "cat")},
			[]cge.Group{standings("ann")}, []string{"1 ann", "2 cat"}, 0},
		{"a stage with no groups read keeps every seat", "finished", []cge.Seat{done(1, "ann"), timedOut(2, "cat")},
			nil, []string{"1 ann", "2 cat"}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan := CGEAPIPlan{Skipped: map[string]int{}}

			games := playedSeats(&plan, cge.GameGroup{Name: "Group A", Games: []cge.Game{{Name: "Game 1", State: tt.state, ShareCode: "KALOBE", Players: tt.seats}}}, tt.stage)

			var seats []string
			for _, s := range games[0].Players {
				seats = append(seats, string(rune('0'+s.Seat))+" "+s.Player.ID)
			}
			if !slices.Equal(seats, tt.want) || plan.Dropped != tt.wantDropped {
				t.Errorf("seats = %v with %d left out, want %v with %d", seats, plan.Dropped, tt.want, tt.wantDropped)
			}
		})
	}
}

func TestPlayedSeatsCountsAndLeavesOutGamesWithNoShareCode(t *testing.T) {
	plan := CGEAPIPlan{Skipped: map[string]int{}}

	games := playedSeats(&plan, cge.GameGroup{Name: "Group A", Games: []cge.Game{
		{Name: "Game 1", State: "finished", ShareCode: "KALOBE"}, {Name: "Game 2", State: "running"}, {Name: "Game 3", State: "prepared"},
		{Name: "Game 4", State: "running"}, {Name: "Game 5", State: "cancelled"}}}, nil)

	if len(games) != 1 || games[0].ShareCode != "KALOBE" || plan.Skipped["running"] != 2 || plan.Skipped["prepared"] != 1 || plan.Skipped["cancelled"] != 1 {
		t.Errorf("games kept = %+v, left out %v; want the one with a share code, and 2 running, 1 prepared, 1 cancelled counted", games, plan.Skipped)
	}
}
