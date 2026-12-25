// Unit tests of the checks a tournament's settings, card and stories pass before they are saved: no database.
package store

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestCleanTournamentSettings(t *testing.T) {
	long := func(n int) *string { return ptr(strings.Repeat("x", n)) }
	tests := []struct {
		name string
		s    TournamentSettings
		want error
	}{
		{name: "nothing to change", s: TournamentSettings{}},
		{name: "a kind", s: TournamentSettings{Kind: "league"}},
		{name: "a group's kind", s: TournamentSettings{Kind: "series"}},
		{name: "an unknown kind", s: TournamentSettings{Kind: "tour"}, want: ErrBadKind},
		{name: "an empty name", s: TournamentSettings{Name: ptr(" ")}, want: ErrBadGroup},
		{name: "a name too long", s: TournamentSettings{Name: long(101)}, want: ErrBadGroup},
		{name: "player counts outside 2 to 4", s: TournamentSettings{RatedPlayerCounts: []int{2, 5}}, want: ErrBadPlayerCounts},
		{name: "no player count", s: TournamentSettings{RatedPlayerCounts: []int{}}, want: ErrBadPlayerCounts},
		{name: "a place missing", s: TournamentSettings{Points: map[int][]float64{3: {5, 2}}}, want: ErrBadScoring},
		{name: "a worse place scoring more", s: TournamentSettings{Points: map[int][]float64{3: {2, 5, 0}}}, want: ErrBadScoring},
		{name: "negative points", s: TournamentSettings{Points: map[int][]float64{2: {2, -1}}}, want: ErrBadScoring},
		{name: "five players", s: TournamentSettings{Points: map[int][]float64{5: {5, 4, 3, 2, 1}}}, want: ErrBadScoring},
		{name: "points cleared", s: TournamentSettings{Points: map[int][]float64{3: nil}}},
		{name: "a 33-character season name", s: TournamentSettings{SeasonName: long(33)}, want: ErrBadLevelName},
		{name: "a 33-character stage name", s: TournamentSettings{StageName: long(33)}, want: ErrBadLevelName},
		{name: "a description too long", s: TournamentSettings{Description: long(2001)}, want: ErrBadGroup},
		{name: "a tier above 7", s: TournamentSettings{Divisions: []Division{{"Gold", 8}}}, want: ErrBadLeagueRules},
		{name: "a tier below 1", s: TournamentSettings{Divisions: []Division{{"Gold", 0}}}, want: ErrBadLeagueRules},
		{name: "a division listed twice", s: TournamentSettings{Divisions: []Division{{"Gold", 1}, {" Gold", 2}}}, want: ErrBadLeagueRules},
		{name: "a division without a name", s: TournamentSettings{Divisions: []Division{{" ", 1}}}, want: ErrBadLeagueRules},
		{name: "negative games", s: TournamentSettings{RecordMinGames: new(-1)}, want: ErrBadLeagueRules},
		{name: "too many games", s: TournamentSettings{RecordMinGames: new(101)}, want: ErrBadLeagueRules},
		{name: "a podium source", s: TournamentSettings{PodiumSource: ptr("recorded")}},
		{name: "the top group as podium source", s: TournamentSettings{PodiumSource: ptr("top_group")}},
		{name: "every stage as podium source", s: TournamentSettings{PodiumSource: ptr("all_stages")}},
		{name: "the podium source cleared", s: TournamentSettings{PodiumSource: ptr("")}},
		{name: "an unknown podium source", s: TournamentSettings{PodiumSource: ptr("vote")}, want: ErrBadPodiumSource},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := cleanTournamentSettings(&tt.s); !errors.Is(err, tt.want) {
				t.Errorf("cleanTournamentSettings = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestCleanTournamentSettingsTidiesWhatItKeeps(t *testing.T) {
	s := TournamentSettings{
		Name:              ptr(" Cup "),
		TopDivisions:      []string{" Gold ", "Silver", "", "Gold"},
		RatedPlayerCounts: []int{4, 2, 4},
		SeasonName:        ptr(" Edition "),
		Description:       ptr(" A cup. "),
		Divisions:         []Division{{" Gold ", 1}, {"Silver", 2}},
	}
	if err := cleanTournamentSettings(&s); err != nil {
		t.Fatalf("cleanTournamentSettings: %v", err)
	}
	if *s.Name != "Cup" || *s.SeasonName != "Edition" || *s.Description != "A cup." {
		t.Errorf("name %q, season name %q, description %q; want each trimmed", *s.Name, *s.SeasonName, *s.Description)
	}
	if !slices.Equal(s.TopDivisions, []string{"Gold", "Silver"}) || !slices.Equal(s.RatedPlayerCounts, []int{2, 4}) {
		t.Errorf("top divisions %q, player counts %v; want each once, trimmed and in order", s.TopDivisions, s.RatedPlayerCounts)
	}
	if s.Divisions[0].Name != "Gold" {
		t.Errorf("divisions = %+v, want names trimmed", s.Divisions)
	}
}

func TestKindAllowed(t *testing.T) {
	tests := []struct {
		kind    string
		isGroup bool
		want    bool
	}{
		{"league", false, true},
		{"", false, true},
		{"series", true, true},
		{"group", true, true},
		{"series", false, false},
		{"group", false, false},
	}
	for _, tt := range tests {
		if got := kindAllowed(tt.kind, tt.isGroup); got != tt.want {
			t.Errorf("kindAllowed(%q, group %v) = %v, want %v: a group's kinds only for a group", tt.kind, tt.isGroup, got, tt.want)
		}
	}
}

func TestCleanCard(t *testing.T) {
	got, err := cleanCard(Card{Icon: " 🏆 ", Tagline: " A cup ", Subtitle: " Since 2020 "})
	if err != nil || got.Icon != "🏆" || got.Tagline != "A cup" || got.Subtitle != "Since 2020" {
		t.Errorf("cleanCard = %+v, %v; want each field trimmed", got, err)
	}
	for _, c := range []Card{
		{Icon: strings.Repeat("x", 9)}, {Tagline: strings.Repeat("x", 61)}, {Summary: strings.Repeat("x", 1001)},
		{Subtitle: strings.Repeat("x", 61)}, {Cadence: strings.Repeat("x", 61)},
	} {
		if _, err := cleanCard(c); !errors.Is(err, ErrBadCard) {
			t.Errorf("cleanCard(a field one over its limit) = %v, want ErrBadCard", err)
		}
	}
}

func TestCleanStories(t *testing.T) {
	story := Story{Player: " ann ", Badge: "Champion", Title: " A title ", Text: " The story. "}
	got, err := cleanStories([]Story{story})
	if err != nil || got[0].Player != "ann" || got[0].Title != "A title" || got[0].Text != "The story." {
		t.Errorf("cleanStories = %+v, %v; want each field trimmed", got, err)
	}
	thirteen := make([]Story, 13)
	for i := range thirteen {
		thirteen[i] = story
	}
	for _, list := range [][]Story{
		thirteen,
		{{Title: "t", Text: "s"}},
		{{Player: "ann", Text: "s"}},
		{{Player: "ann", Title: "t"}},
		{{Player: "ann", Title: strings.Repeat("x", 121), Text: "s"}},
		{{Player: "ann", Title: "t", Text: strings.Repeat("x", 1001)}},
		{{Player: "ann", Badge: strings.Repeat("x", 61), Title: "t", Text: "s"}},
		{{Player: strings.Repeat("x", 201), Title: "t", Text: "s"}},
	} {
		if _, err := cleanStories(list); !errors.Is(err, ErrBadStory) {
			t.Errorf("cleanStories(%d stories, the first %+.20v) = %v, want ErrBadStory", len(list), list[0], err)
		}
	}
}
