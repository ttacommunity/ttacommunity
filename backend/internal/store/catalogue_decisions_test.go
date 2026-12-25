// Unit tests of how the catalogue puts a tournament's seasons together after reading them: no database.
package store

import (
	"fmt"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestSeasonSlot(t *testing.T) {
	seasons := []CatalogueSeason{newSeason("1", GameSpan{}), newSeason("3", GameSpan{}), newSeason("2023 Play Off", GameSpan{})}
	tests := []struct {
		label string
		want  int
	}{
		{"2", 1},
		{"0", 0},
		{"4", 2},
		{"Special", 3},
	}
	for _, tt := range tests {
		if got := seasonSlot(seasons, tt.label); got != tt.want {
			t.Errorf("seasonSlot(1, 3, 2023 Play Off; %q) = %d, want %d: before the first with a higher leading number, else last", tt.label, got, tt.want)
		}
	}
}

func TestMarkBrackets(t *testing.T) {
	played := GameSpan{Games: 3}
	got := map[string]*CatalogueTournament{
		"cup":   {Bracket: true, Seasons: []CatalogueSeason{newSeason("2024", played), newSeason("2025", GameSpan{}), newSeason("2026", GameSpan{})}},
		"other": {Bracket: false, Seasons: []CatalogueSeason{newSeason("2024", played)}},
	}
	markBrackets(got, map[string]map[string]bool{"cup": {"2025": true}})
	var marks []string
	for _, slug := range []string{"cup", "other"} {
		for _, s := range got[slug].Seasons {
			marks = append(marks, fmt.Sprintf("%s %s %v", slug, s.Label, s.Bracket))
		}
	}
	want := []string{"cup 2024 true", "cup 2025 true", "cup 2026 false", "other 2024 false"}
	if diff := cmp.Diff(want, marks); diff != "" {
		t.Errorf("brackets: a season with games or a knockout, of a tournament shown as a bracket (-want +got):\n%s", diff)
	}
}

func TestApplyPodiums(t *testing.T) {
	last := day("2024-06-30")
	got := map[string]*CatalogueTournament{"league": {Seasons: []CatalogueSeason{
		newSeason("2022 (Age A)", GameSpan{Last: last}),
		newSeason("2023 Play Off", GameSpan{Last: last}),
		newSeason("2023", GameSpan{Last: last}),
		newSeason("2024", GameSpan{Last: last}),
		newSeason("2025", GameSpan{Last: last}),
		newSeason("2026", GameSpan{Last: last}),
	}}}
	place := func(label string, n int, name string) seasonPodium {
		return seasonPodium{slug: "league", label: label, place: PodiumPlace{Place: n, Name: name, Final: "Final", Source: "s"}}
	}
	applyPodiums(got,
		[]seasonPodium{place("2024", 1, "cup")},
		[]seasonPodium{place("2022", 1, "aged"), place("2023", 1, "placed"), place("2024", 1, "placed too")},
		[]seasonPodium{place("2023", 1, "worked out too"), place("2026", 1, "worked out"), place("2025", 1, "worked out, replaced")},
		[]seasonPodium{place("2025", 1, "admin"), place("2025", 2, "admin second")})
	names := map[string][]string{}
	for _, s := range got["league"].Seasons {
		for _, p := range s.Podium {
			names[s.Label] = append(names[s.Label], p.Name)
		}
	}
	want := map[string][]string{
		"2022 (Age A)": {"aged"},
		"2023":         {"placed"},
		"2024":         {"cup"},
		"2025":         {"admin", "admin second"},
		"2026":         {"worked out"},
	}
	if diff := cmp.Diff(want, names); diff != "" {
		t.Errorf("podiums: a cup's own, else placements by season number (not a play-off), else the one worked out, admin's over any (-want +got):\n%s", diff)
	}
	if p := got["league"].Seasons[2].Podium[0]; p.Final != "" || !p.Finished.Equal(last) {
		t.Errorf("a placement's podium = %+v, want no final and the season's last game as finished", p)
	}
}

func TestLatestPodiums(t *testing.T) {
	podium := []PodiumPlace{{Place: 1, Name: "ann", Finished: day("2023-05-01")}}
	tournaments := map[string]*CatalogueTournament{
		"cup": {Name: "Cup", SeasonName: "Edition", Seasons: []CatalogueSeason{
			{Label: "2023", Span: GameSpan{Games: 2, Last: day("2023-02-01")}, Podium: podium},
			{Label: "2024", Span: GameSpan{Games: 2, Last: day("2024-02-01")}, Podium: podium},
			{Label: "2025", Span: GameSpan{Games: 1, Last: day("2025-02-01")}},
		}},
		"recorded": {Name: "Recorded", Seasons: []CatalogueSeason{{Label: "2023", Podium: podium}}},
		"league":   {Name: "League", Seasons: []CatalogueSeason{{Label: "9", Span: GameSpan{Games: 1, Last: day("2024-08-01")}, Podium: podium}}},
		"none":     {Name: "None", Seasons: []CatalogueSeason{{Label: "1", Span: GameSpan{Games: 1}}}},
	}
	got := latestPodiums([]string{"recorded", "cup", "none", "league", "missing"}, tournaments, 2)
	var seen []string
	for _, p := range got {
		seen = append(seen, fmt.Sprintf("%s %s %s %s", p.Slug, p.Season, p.SeasonName, p.Finished.Format("2006-01-02")))
	}
	want := []string{"league 9  2024-08-01", "cup 2024 Edition 2024-02-01"}
	if diff := cmp.Diff(want, seen); diff != "" {
		t.Errorf("each one's latest season with a podium, finished on its last game or else its podium's, newest first, two shown (-want +got):\n%s", diff)
	}
}

func TestAssembleSeasons(t *testing.T) {
	seasons := []CatalogueSeason{newSeason("1", GameSpan{}), newSeason("2", GameSpan{})}
	organisers := assembleSeasons(seasons, []int64{10, 20},
		[]string{"2", "9"},
		[]seasonStage{{season: 20, stage: CatalogueStage{Label: "Final"}}, {season: 10, stage: CatalogueStage{Label: "Groups"}}},
		[]labelLink{{label: "1", link: CGELink{Tournament: 503}}, {label: "9", link: CGELink{Tournament: 9}}},
		[]labelNote{{label: "1", note: "First"}, {label: "2", stage: "Final", note: "Close"}, {label: "2", stage: "Nope", note: "lost"}},
		[]labelValue{{label: "2", value: "org"}, {label: "1", value: ""}})
	one, two := seasons[0], seasons[1]
	if !one.InChampions || two.InChampions {
		t.Errorf("in the champions: 1 %v, 2 %v; want only 2 left out", one.InChampions, two.InChampions)
	}
	if len(one.Stages) != 1 || one.Stages[0].Label != "Groups" || len(two.Stages) != 1 || two.Stages[0].Label != "Final" {
		t.Errorf("stages: 1 %+v, 2 %+v; want each season its own, by id", one.Stages, two.Stages)
	}
	if !cmp.Equal(one.CGE, []CGELink{{Tournament: 503}}) || len(two.CGE) != 0 {
		t.Errorf("CGE pages: 1 %v, 2 %v; want 503 on 1 alone, an unknown season's dropped", one.CGE, two.CGE)
	}
	if one.Note != "First" || two.Note != "" || two.Stages[0].Note != "Close" {
		t.Errorf("notes: 1 %q, 2 %q, 2's final %q; want a season's on it and a stage's on the stage", one.Note, two.Note, two.Stages[0].Note)
	}
	if one.Organiser != "" || two.Organiser != "org" || len(organisers) != 1 || organisers[0] != &seasons[1].Organiser {
		t.Errorf("organisers: 1 %q, 2 %q, %d to mask; want 2's alone", one.Organiser, two.Organiser, len(organisers))
	}
}
