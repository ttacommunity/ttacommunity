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
	game := func(code string, seats ...cge.Seat) cge.Game {
		return cge.Game{Name: "Group A game " + code, State: "finished", ShareCode: code, Players: seats}
	}
	row := func(id string, timedOut int) cge.Standing {
		return cge.Standing{Player: *player(id), GamesPlayed: 1, GamesTimedOut: timedOut}
	}
	tests := []struct {
		name        string
		games       []cge.Game
		standings   []cge.Standing
		wantSeats   [][]string
		wantDropped int
		wantUnsure  []string
	}{
		{"a time-out the standings count stays",
			[]cge.Game{game("KALOBE", timedOut(1, "ann"), done(2, "bob"))}, []cge.Standing{row("ann", 1), row("bob", 0)},
			[][]string{{"1 ann", "2 bob"}}, 0, nil},
		{"a time-out the standings count no game for is left out, the rest seated from 1",
			[]cge.Game{game("KALOBE", timedOut(1, "cat"), done(2, "ann"), timedOut(3, "bob"))}, []cge.Standing{row("ann", 0), row("bob", 1), row("cat", 0)},
			[][]string{{"1 ann", "2 bob"}}, 1, nil},
		{"a time-out of a player the standings do not list is left out",
			[]cge.Game{game("KALOBE", done(1, "ann"), timedOut(2, "bob"), timedOut(3, "cat"))}, []cge.Standing{row("ann", 0), row("bob", 1)},
			[][]string{{"1 ann", "2 bob"}}, 1, nil},
		{"time-outs in two games where the standings count one: neither game can be told",
			[]cge.Game{game("KALOBE", done(1, "ann"), timedOut(2, "bob")), game("ZISUTE", done(1, "ann"), timedOut(2, "bob"))},
			[]cge.Standing{row("ann", 0), row("bob", 1)},
			[][]string{{"1 ann", "2 bob"}, {"1 ann", "2 bob"}}, 0, []string{"KALOBE", "ZISUTE"}},
		{"a group with no standings keeps every seat",
			[]cge.Game{game("KALOBE", done(1, "ann"), timedOut(2, "bob"))}, nil,
			[][]string{{"1 ann", "2 bob"}}, 0, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan := CGEAPIPlan{Skipped: map[string]int{}}

			games, unsure := playedSeats(&plan, cge.GameGroup{Name: "Group A", Games: tt.games}, []cge.Group{{Name: "Group A", Standings: tt.standings}})

			var seats [][]string
			for _, g := range games {
				var of []string
				for _, s := range g.Players {
					of = append(of, string(rune('0'+s.Seat))+" "+s.Player.ID)
				}
				seats = append(seats, of)
			}
			if !slices.EqualFunc(seats, tt.wantSeats, slices.Equal[[]string]) || plan.Dropped != tt.wantDropped {
				t.Errorf("seats = %v with %d left out, want %v with %d", seats, plan.Dropped, tt.wantSeats, tt.wantDropped)
			}
			for _, code := range tt.wantUnsure {
				if !unsure[code] {
					t.Errorf("game %s is not marked unsure, want it held", code)
				}
			}
			if len(unsure) != len(tt.wantUnsure) {
				t.Errorf("unsure games = %v, want %v", unsure, tt.wantUnsure)
			}
		})
	}
}

func TestPlayedSeatsCountsAndLeavesOutGamesWithNoShareCode(t *testing.T) {
	plan := CGEAPIPlan{Skipped: map[string]int{}}

	games, _ := playedSeats(&plan, cge.GameGroup{Name: "Group A", Games: []cge.Game{
		{Name: "Game 1", State: "finished", ShareCode: "KALOBE"}, {Name: "Game 2", State: "running"}, {Name: "Game 3", State: "prepared"},
		{Name: "Game 4", State: "running"}, {Name: "Game 5", State: "cancelled"}}}, nil)

	if len(games) != 1 || games[0].ShareCode != "KALOBE" || plan.Skipped["running"] != 2 || plan.Skipped["prepared"] != 1 || plan.Skipped["cancelled"] != 1 {
		t.Errorf("games kept = %+v, left out %v; want the one with a share code, and 2 running, 1 prepared, 1 cancelled counted", games, plan.Skipped)
	}
}
