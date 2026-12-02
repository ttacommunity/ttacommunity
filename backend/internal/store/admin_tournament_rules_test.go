// Unit tests of how admin's view of a tournament is put together from what was read: no database.
package store

import (
	"testing"
	"time"
)

func TestAddAdminRow(t *testing.T) {
	cup := AdminTournament{Slug: "cup", Name: "Cup", Seasons: []AdminSeason{}}
	league := AdminTournament{Slug: "league", Name: "League", Seasons: []AdminSeason{}}
	var out []AdminTournament
	out = addAdminRow(out, cup, &AdminSeason{Label: "2024", Stages: []AdminStage{}}, &AdminStage{Label: "Stage 1"})
	out = addAdminRow(out, cup, &AdminSeason{Label: "2024", Stages: []AdminStage{}}, &AdminStage{Label: "Stage 2"})
	out = addAdminRow(out, cup, &AdminSeason{Label: "2025", Stages: []AdminStage{}}, nil)
	out = addAdminRow(out, league, nil, nil)
	if len(out) != 2 || out[0].Slug != "cup" || out[1].Slug != "league" {
		t.Fatalf("tournaments = %d, want cup then league, each once", len(out))
	}
	if s := out[0].Seasons; len(s) != 2 || len(s[0].Stages) != 2 || s[0].Stages[1].Label != "Stage 2" || len(s[1].Stages) != 0 {
		t.Errorf("cup's seasons = %+v, want 2024 with two stages, then 2025 with none", s)
	}
	if len(out[1].Seasons) != 0 {
		t.Errorf("a tournament without seasons has %d, want none", len(out[1].Seasons))
	}
}

func TestWithSeasonCounts(t *testing.T) {
	tr := AdminTournament{Seasons: []AdminSeason{{Label: "2024", Stages: []AdminStage{{Label: "Stage 1"}, {Label: "Stage 2"}}}, {Label: "2025"}}}
	withSeasonCounts(&tr, []SeasonCount{{Season: "2024", Games: 9, Finished: 8, Players: 12, Stages: []StageCount{{Stage: "Stage 2", Number: 2, Games: 3, Finished: 3, Players: 4}}}})
	s := tr.Seasons[0]
	if s.Games != 9 || s.Finished != 8 || s.Players != 12 || s.Stages[1].Number != 2 || s.Stages[1].Games != 3 || s.Stages[0].Games != 0 {
		t.Errorf("2024 = %+v, want its counts and Stage 2's", s)
	}
	if tr.Seasons[1].Games != 0 {
		t.Errorf("2025 = %+v, want no counts", tr.Seasons[1])
	}
}

func TestWithSuggestions(t *testing.T) {
	ts := []AdminTournament{{Slug: "cup", Seasons: []AdminSeason{{Label: "2024"}, {Label: "2025"}}}}
	withSuggestions(ts, []suggestionRow{
		{slug: "cup", season: "2024", from: "the final's standings", place: 1, player: "ann"},
		{slug: "cup", season: "2024", from: "the final's standings", place: 2, player: "bob"},
		{slug: "other", season: "2024", from: "x", place: 1, player: "cy"},
	})
	s := ts[0].Seasons[0]
	if len(s.Suggested) != 2 || s.Suggested[1].Name != "bob" || s.SuggestedFrom != "the final's standings" || ts[0].Seasons[1].Suggested != nil {
		t.Errorf("suggestions = %+v from %q, and 2025's %v; want ann and bob for 2024 alone", s.Suggested, s.SuggestedFrom, ts[0].Seasons[1].Suggested)
	}
}

func TestWithAdminPodiums(t *testing.T) {
	ts := []AdminTournament{{Slug: "cup", Seasons: []AdminSeason{{Label: "2024"}}}}
	withAdminPodiums(ts, []adminPodiumRow{
		{slug: "cup", season: "2024", place: 1, name: "ann", note: "The ruling"},
		{slug: "cup", season: "2024", place: 2, name: "bob"},
		{slug: "cup", season: "1999", place: 1, name: "cy"},
	})
	s := ts[0].Seasons[0]
	if len(s.Podium) != 2 || s.Podium[1].Name != "bob" || s.PodiumNote != "The ruling" {
		t.Errorf("2024's podium = %+v, note %q; want ann and bob, the note kept", s.Podium, s.PodiumNote)
	}
}

func TestWithGameSpans(t *testing.T) {
	first, last := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC)
	ts := []AdminTournament{{Slug: "cup"}, {Slug: "empty"}}
	withGameSpans(ts, []gameSpanRow{{slug: "cup", games: 7, first: first, last: last}})
	if ts[0].Games != 7 || !ts[0].FirstGame.Equal(first) || !ts[0].LastGame.Equal(last) || ts[1].FirstGame != nil {
		t.Errorf("spans = %+v and %+v, want cup's 7 games and dates, none for empty", ts[0], ts[1])
	}
}
