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

func TestAsOnePanel(t *testing.T) {
	podium := func(season, finished string) HallPodium { return HallPodium{Season: season, Finished: day(finished)} }
	champion := func(season, decided string) HallChampion { return HallChampion{Season: season, Decided: day(decided)} }
	span := func(games int, first, last string) GameSpan {
		return GameSpan{Games: games, Players: 5, First: day(first), Last: day(last)}
	}
	hills := HallTournament{Slug: "hills", Name: "Hills", Rated: true, Seasons: 3, SeasonName: "Season", Span: span(10, "2023-02-01", "2025-03-01"),
		Podiums: []HallPodium{podium("1", "2023-03-01"), podium("2", "2025-03-01")}, Champions: []HallChampion{champion("3", "2025-01-01")}}
	cup := HallTournament{Slug: "cup", Name: "Hill Cup", Seasons: 1, SeasonName: "Season", Span: span(4, "2022-01-01", "2024-03-01"),
		Podiums: []HallPodium{podium("2024", "2024-03-01")}, Champions: []HallChampion{champion("2024", "2024-02-01")}}
	unplayed := HallTournament{Slug: "cup", Name: "Hill Cup", SeasonName: "Edition"}
	lakes, seas := HallTournament{Slug: "lakes"}, HallTournament{Slug: "seas"}
	mountains := HallTournament{Slug: "mountains", Name: "Mountains", Group: true, Span: GameSpan{Players: 7}}
	panel := func(seasons int, s GameSpan, podiums []HallPodium, champions []HallChampion) HallTournament {
		p := mountains
		p.Rated, p.Seasons, p.SeasonName, p.Podiums, p.Champions = true, seasons, "Season", podiums, champions
		p.Span = GameSpan{Games: s.Games, Players: 7, First: s.First, Last: s.Last}
		return p
	}
	tests := []struct {
		name        string
		tournaments []HallTournament
		want        []HallTournament
	}{
		{"where the first of them was, its seasons in the order finished and named with their tournament",
			[]HallTournament{lakes, cup, seas, hills},
			[]HallTournament{lakes, panel(4, span(14, "2022-01-01", "2025-03-01"),
				[]HallPodium{podium("Hills 1", "2023-03-01"), podium("Hill Cup 2024", "2024-03-01"), podium("Hills 2", "2025-03-01")},
				[]HallChampion{champion("Hill Cup 2024", "2024-02-01"), champion("Hills 3", "2025-01-01")}), seas}},
		{"seasons with different words are seasons, and one with no games moves no date",
			[]HallTournament{unplayed, hills},
			[]HallTournament{panel(3, span(10, "2023-02-01", "2025-03-01"),
				[]HallPodium{podium("Hills 1", "2023-03-01"), podium("Hills 2", "2025-03-01")}, []HallChampion{champion("Hills 3", "2025-01-01")})}},
		{"none of them there", []HallTournament{lakes, seas}, []HallTournament{lakes, seas}},
		{"a tournament whose only season is its first is named alone",
			[]HallTournament{{Slug: "cup", Name: "Hill Cup", Seasons: 1, SeasonName: "Edition", Span: span(4, "2022-01-01", "2022-03-01"),
				Podiums: []HallPodium{podium("1", "2022-03-01")}, Champions: []HallChampion{champion("1", "2022-02-01")}}},
			[]HallTournament{{Slug: "mountains", Name: "Mountains", Group: true, Seasons: 1, SeasonName: "Edition",
				Span:    GameSpan{Games: 4, Players: 7, First: day("2022-01-01"), Last: day("2022-03-01")},
				Podiums: []HallPodium{podium("Hill Cup", "2022-03-01")}, Champions: []HallChampion{champion("Hill Cup", "2022-02-01")}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := asOnePanel(tt.tournaments, hallPanel{HallTournament: mountains, tournaments: []string{"hills", "cup"}})
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("asOnePanel (-want +got):\n%s", diff)
			}
		})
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

func TestSeasonsWon(t *testing.T) {
	first := func(players ...string) []HallPlace {
		places := []HallPlace{{Place: 2, Players: []string{"zed"}}}
		for _, name := range players {
			places = append(places, HallPlace{Place: 1, Players: []string{name}})
		}
		return places
	}
	podiums := []HallPodium{
		{Season: "Cup 1", InChampions: true, Finished: day("2024-01-01"), Places: first("ann")},
		{Season: "Cup 2", InChampions: true, Finished: day("2025-01-01"), Places: first("bob", "cat")},
		{Season: "Cup 2 Play Off", Finished: day("2025-02-01"), Places: first("dan")},
	}
	champions := []HallChampion{{Season: "Hills 1", Decided: day("2024-06-01"), Players: []string{"ann"}}}
	tests := []struct {
		name string
		t    HallTournament
		want []HallChampion
	}{
		{"a group's champions and its podiums' golds, a shared one whole, without a season left out of the champions",
			HallTournament{Group: true, Podiums: podiums, Champions: champions},
			[]HallChampion{champions[0], {Season: "Cup 1", Decided: day("2024-01-01"), Players: []string{"ann"}},
				{Season: "Cup 2", Decided: day("2025-01-01"), Players: []string{"bob", "cat"}}}},
		{"a group with no champions has its podiums alone", HallTournament{Group: true, Podiums: podiums}, nil},
		{"a tournament of its own has its champions alone", HallTournament{Podiums: podiums, Champions: champions}, champions},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if diff := cmp.Diff(tt.want, seasonsWon(tt.t)); diff != "" {
				t.Errorf("seasonsWon (-want +got):\n%s", diff)
			}
		})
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
