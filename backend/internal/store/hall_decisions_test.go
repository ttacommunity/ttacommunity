// Unit tests of how the Hall of Fame counts a tournament's podiums and champions after reading them: no database.
package store

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestHallPodiums(t *testing.T) {
	last := day("2024-06-30")
	recorded := day("2024-07-04")
	seasons := []CatalogueSeason{
		{Label: "2023", InChampions: true, Span: GameSpan{Games: 3, Last: last}},
		{Label: "2024", InChampions: true, Span: GameSpan{Games: 3, Last: last}, Podium: []PodiumPlace{
			{Place: 1, Name: "ann", Finished: recorded}, {Place: 2, Name: "bob", Finished: recorded}, {Place: 2, Name: "cat", Finished: recorded}}},
		{Label: "2024 Play Off", Span: GameSpan{Games: 1, Last: last}, Podium: []PodiumPlace{{Place: 1, Name: "dan"}}},
	}
	got := hallPodiums(seasons)
	want := []HallPodium{
		{Season: "2024", InChampions: true, Finished: recorded, Places: []HallPlace{{Place: 1, Players: []string{"ann"}}, {Place: 2, Players: []string{"bob"}}, {Place: 2, Players: []string{"cat"}}}},
		{Season: "2024 Play Off", Finished: last, Places: []HallPlace{{Place: 1, Players: []string{"dan"}}}},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("each season with a podium, finished when its podium says or else on its last game (-want +got):\n%s", diff)
	}
}

func TestTeamPlaces(t *testing.T) {
	team := func(place int, a, b string) HallPlace { return HallPlace{Place: place, Players: []string{a, b}} }
	tests := []struct {
		name             string
		worked, recorded []HallPlace
		want             []HallPlace
	}{
		{name: "the places the games gave", worked: []HallPlace{team(2, "cat", "dan"), team(0, "eve", "fay"), team(1, "ann", "bob")},
			want: []HallPlace{team(1, "ann", "bob"), team(2, "cat", "dan")}},
		{name: "a recorded place fills the one the games left empty",
			worked:   []HallPlace{team(1, "ann", "bob"), team(2, "cat", "dan"), team(0, "eve", "fay")},
			recorded: []HallPlace{team(3, "eve", "fay")},
			want:     []HallPlace{team(1, "ann", "bob"), team(2, "cat", "dan"), team(3, "eve", "fay")}},
		{name: "a recorded place is held by its team alone",
			worked:   []HallPlace{team(1, "ann", "bob"), team(2, "cat", "dan"), team(0, "eve", "fay")},
			recorded: []HallPlace{team(1, "eve", "fay")},
			want:     []HallPlace{team(1, "eve", "fay"), team(2, "cat", "dan")}},
		{name: "a team recorded at another place leaves the one its games gave",
			worked:   []HallPlace{team(1, "ann", "bob"), team(2, "cat", "dan")},
			recorded: []HallPlace{team(3, "ann", "bob")},
			want:     []HallPlace{team(2, "cat", "dan"), team(3, "ann", "bob")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if diff := cmp.Diff(tt.want, teamPlaces(tt.worked, tt.recorded)); diff != "" {
				t.Errorf("teamPlaces (-want +got):\n%s", diff)
			}
		})
	}
}

func TestMostPodiums(t *testing.T) {
	podium := func(first, second, third []string) HallPodium {
		return HallPodium{Places: []HallPlace{{Place: 1, Players: first}, {Place: 2, Players: second}, {Place: 3, Players: third}}}
	}
	team := func(place int, name string, players ...string) HallPodium {
		return HallPodium{Places: []HallPlace{{Place: place, Players: players, Team: name}}}
	}
	one := func(name string) []string { return []string{name} }
	podiums := []HallPodium{
		podium(one("ann"), one("bob"), one("cat")),
		podium(one("bob"), one("ann"), one(DeletedPlayer)),
		podium(one("ann"), one(DeletedPlayer), one("dan")),
		podium([]string{"eve", "fay"}, []string{"ann", DeletedPlayer}, one("cat")),
		team(1, "Owls", "gus", "hal"),
		team(1, "", "gus", "hal"),
		team(1, "Larks", "gus", "hal"),
		team(1, "Owls", "gus", "hal"),
		team(1, "Wrens", "gus", "hal"),
	}
	got := mostPodiums(podiums, 5)
	want := []HallMedals{
		{Players: []string{"gus", "hal"}, Team: "Wrens", Earlier: []string{"Owls", "Larks"}, Gold: 5},
		{Players: one("ann"), Earlier: []string{}, Gold: 2, Silver: 1},
		{Players: one("bob"), Earlier: []string{}, Gold: 1, Silver: 1},
		{Players: []string{"eve", "fay"}, Earlier: []string{}, Gold: 1},
		{Players: one("cat"), Earlier: []string{}, Bronze: 2},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("most golds, then silvers, then bronzes, a team as one under its latest name with its other names after, latest first, "+
			"deleted players and their teams left out, five shown (-want +got):\n%s", diff)
	}
}

func TestMostWins(t *testing.T) {
	champions := []HallChampion{
		{Season: "1", Players: []string{"ann"}},
		{Season: "2", Players: []string{"bob", "cat"}},
		{Season: "3", Players: []string{"bob"}},
		{Season: "4", Players: []string{DeletedPlayer, "dan"}},
		{Season: "5", Players: []string{"ann"}},
		{Season: "6", Players: []string{DeletedPlayer}},
	}
	got := mostWins(champions, 3)
	want := []HallWins{{"ann", 2}, {"bob", 1.5}, {"cat", 0.5}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("most seasons won, a shared one split evenly, level by name, deleted players left out, three shown (-want +got):\n%s", diff)
	}
}
