package store

import (
	"maps"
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
		{"a player in the standings timed out", "finished", []cge.Seat{timedOut(1, "ann"), done(2, "bob")},
			[]cge.Group{standings("ann", "bob")}, []string{"1 ann", "2 bob"}, 0},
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

func TestGroupsToldByTheGamesLinkedByShareCode(t *testing.T) {
	game := func(code string) cge.Game { return cge.Game{Name: "game " + code, State: "finished", ShareCode: code} }
	answer := func(groups ...cge.GameGroup) []CGEAPITournament {
		return []CGEAPITournament{{Tournament: cge.Tournament{TournamentRef: cge.TournamentRef{ID: 42}},
			Stages: []CGEAPIStage{{StageRef: cge.StageRef{Number: 2}, Groups: groups}}}}
	}
	ours := func(group int64) codedGame { return codedGame{group: group} }
	tests := []struct {
		name        string
		groups      []cge.GameGroup
		coded       map[string]codedGame
		wantTold    map[string]int64
		wantNames   map[int64]string
		wantClashes []string
	}{
		{"every linked game of a CGE group in one group of ours: that is its group",
			[]cge.GameGroup{{Name: "Best Baron 1", Games: []cge.Game{game("KALOBE"), game("ZISUTE"), game("NEWONE")}}},
			map[string]codedGame{"KALOBE": ours(7), "ZISUTE": ours(7)},
			map[string]int64{"42/2/Best Baron 1": 7}, map[int64]string{7: "Best Baron 1"}, nil},
		{"a CGE group's linked games in two of ours tell none",
			[]cge.GameGroup{{Name: "Best Baron 1", Games: []cge.Game{game("KALOBE"), game("ZISUTE")}}},
			map[string]codedGame{"KALOBE": ours(7), "ZISUTE": ours(8)},
			map[string]int64{}, map[int64]string{}, []string{"42/2/Best Baron 1"}},
		{"two CGE groups sharing one of ours tell none",
			[]cge.GameGroup{{Name: "Best Baron 1", Games: []cge.Game{game("KALOBE")}}, {Name: "Best Baron 2", Games: []cge.Game{game("ZISUTE")}}},
			map[string]codedGame{"KALOBE": ours(7), "ZISUTE": ours(7)},
			map[string]int64{}, map[int64]string{}, []string{"42/2/Best Baron 1", "42/2/Best Baron 2"}},
		{"a CGE group with no linked game tells none, and is no clash",
			[]cge.GameGroup{{Name: "Best Baron 1", Games: []cge.Game{game("NEWONE")}}},
			map[string]codedGame{}, map[string]int64{}, map[int64]string{}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan := CGEAPIPlan{}

			told := groupsTold(&plan, answer(tt.groups...), tt.coded)

			if !maps.Equal(told, tt.wantTold) || !maps.Equal(plan.GroupNames, tt.wantNames) || !slices.Equal(plan.GroupClashes, tt.wantClashes) {
				t.Errorf("told %v, names %v, clashes %v; want %v, %v, %v", told, plan.GroupNames, plan.GroupClashes, tt.wantTold, tt.wantNames, tt.wantClashes)
			}
		})
	}
}
