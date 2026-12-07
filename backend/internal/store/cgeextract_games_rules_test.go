// Unit tests of how the extract load names, dates and places the games only CGE has: no database.
package store

import (
	"testing"
	"time"
	"ttacommunity/backend/internal/cgeextract"
)

func TestGameState(t *testing.T) {
	finished := []cgeextract.Seat{{FinishStatus: cgeextract.Finished}, {FinishStatus: "timeout"}}
	resigned := []cgeextract.Seat{{FinishStatus: cgeextract.Resigned}}
	none := []cgeextract.Seat{{FinishStatus: "timeout"}, {FinishStatus: ""}}
	tests := []struct {
		name string
		g    cgeextract.Game
		want string
	}{
		{"cancelled", cgeextract.Game{State: "cancelled", Seats: finished}, "never_played"},
		{"running", cgeextract.Game{State: "running"}, "running"},
		{"prepared", cgeextract.Game{State: "prepared"}, "prepared"},
		{"ended with a finisher", cgeextract.Game{State: "finished", Seats: finished}, "played"},
		{"ended with a resignation", cgeextract.Game{State: "finished", Seats: resigned}, "played"},
		{"ended with no one finishing", cgeextract.Game{State: "finished", Seats: none}, "never_played"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := gameState(tt.g); got != tt.want {
				t.Errorf("gameState = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGameDate(t *testing.T) {
	at := func(s string) *time.Time { d, _ := time.Parse(time.RFC3339, s); return &d }
	x := cgeextract.Extract{
		Stages:      map[int]cgeextract.Stage{7: {Started: at("2024-03-03T10:00:00Z")}},
		Tournaments: map[int]cgeextract.Tournament{9: {Started: at("2024-02-02T10:00:00Z"), Created: at("2024-01-01T10:00:00Z")}},
	}
	latest := *at("2025-06-06T23:30:00Z")
	tests := []struct {
		name string
		g    cgeextract.Game
		want string
	}{
		{"its finish", cgeextract.Game{FinishedAt: at("2024-05-05T23:59:00+02:00"), StartedAt: at("2024-04-04T10:00:00Z")}, "2024-05-05"},
		{"else its start", cgeextract.Game{StartedAt: at("2024-04-04T10:00:00Z"), StageID: 7}, "2024-04-04"},
		{"else its stage's start", cgeextract.Game{StageID: 7, TournamentID: 9}, "2024-03-03"},
		{"else its tournament's start", cgeextract.Game{TournamentID: 9}, "2024-02-02"},
		{"else the latest finish in the delivery", cgeextract.Game{TournamentID: 99}, "2025-06-06"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := gameDate(tt.g, x, latest).Format(time.DateOnly); got != tt.want {
				t.Errorf("gameDate = %s, want %s (the UTC day)", got, tt.want)
			}
		})
	}
}

func TestLatestFinish(t *testing.T) {
	a, b := time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC), time.Date(2025, 3, 4, 0, 0, 0, 0, time.UTC)
	if got := latestFinish([]cgeextract.Game{{FinishedAt: &a}, {}, {FinishedAt: &b}}); !got.Equal(b) {
		t.Errorf("latestFinish = %v, want %v", got, b)
	}
	if got := latestFinish(nil); !got.IsZero() {
		t.Errorf("latestFinish(none) = %v, want zero", got)
	}
}

func TestGameNamePrefixes(t *testing.T) {
	if got := withoutGameNumber("Worlds 2024 Stage 2 - group 1 game 12"); got != "Worlds 2024 Stage 2 - group 1" {
		t.Errorf("withoutGameNumber = %q", got)
	}
	if got, ok := siblingPrefix("Worlds 2024 Stage 2 - group 1 game 1", "group 3"); !ok || got != "Worlds 2024 Stage 2 - group 3" {
		t.Errorf("siblingPrefix = %q, %v; want the stage's prefix with this group", got, ok)
	}
	if _, ok := siblingPrefix("Worlds final game 1", "group 3"); ok {
		t.Error("a sibling with no ' - ' gives a prefix, want none")
	}
	g := cgeextract.Game{StageNumber: 2, GroupName: "group 1", Seats: []cgeextract.Seat{{TournamentName: "Spring Cup"}}}
	if got := fallbackPrefix(g); got != "Spring Cup Stage 2 - group 1" {
		t.Errorf("fallbackPrefix = %q", got)
	}
	g.GroupName = ""
	if got := fallbackPrefix(g); got != "Spring Cup Stage 2" {
		t.Errorf("fallbackPrefix without a group = %q", got)
	}
}

func TestStageLabels(t *testing.T) {
	tests := []struct {
		name                  string
		linked, hidden        bool
		offsets               []int
		number                int
		wantSeason, wantStage string
		wantOK                bool
	}{
		{name: "a stage of a linked tournament", linked: true, number: 3, wantStage: "Stage 3", wantOK: true},
		{name: "a hidden series' first season", hidden: true, number: 2, wantSeason: "1", wantStage: "Stage 2", wantOK: true},
		{name: "one offset numbers the season", offsets: []int{10}, number: 2, wantSeason: "12", wantStage: "", wantOK: true},
		{name: "no offset places nothing", offsets: nil, number: 2},
		{name: "two offsets place nothing", offsets: []int{1, 2}, number: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			season, stage, ok := stageLabels(tt.linked, tt.hidden, tt.offsets, tt.number)
			if season != tt.wantSeason || stage != tt.wantStage || ok != tt.wantOK {
				t.Errorf("stageLabels = %q, %q, %v; want %q, %q, %v", season, stage, ok, tt.wantSeason, tt.wantStage, tt.wantOK)
			}
		})
	}
}

func TestNextStageLabel(t *testing.T) {
	tests := []struct {
		name    string
		earlier []numberedStage
		number  int
		want    string
	}{
		{"no earlier stage", nil, 3, "Stage 3"},
		{"earlier stages unrenamed", []numberedStage{{1, "Stage 1"}, {2, "Stage 2"}}, 3, "Stage 3"},
		{"one earlier round, counted on from it", []numberedStage{{2, "Round 1"}}, 4, "Round 3"},
		{"rounds after a named first stage", []numberedStage{{1, "Qualification"}, {2, "Round 1"}, {3, "Round 2"}}, 7, "Round 6"},
		{"every other round (odd games)", []numberedStage{{1, "Round 1"}, {2, "Round 3"}}, 4, "Round 7"},
		{"every other round (even games)", []numberedStage{{1, "Round 2"}, {2, "Round 4"}}, 3, "Round 6"},
		{"two words", []numberedStage{{1, "Round 1"}, {2, "Final 5"}}, 3, "Stage 3"},
		{"numbers off one line", []numberedStage{{1, "Round 1"}, {2, "Round 2"}, {3, "Round 5"}}, 4, "Stage 4"},
		{"numbers falling", []numberedStage{{1, "Round 3"}, {2, "Round 1"}}, 3, "Stage 3"},
		{"no earlier stage numbered", []numberedStage{{1, "Qualification"}, {2, "Grand Final"}}, 3, "Stage 3"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := nextStageLabel(tt.earlier, tt.number); got != tt.want {
				t.Errorf("nextStageLabel(%v, %d) = %q, want %q", tt.earlier, tt.number, got, tt.want)
			}
		})
	}
}

func TestLabelNumber(t *testing.T) {
	tests := []struct {
		label  string
		want   int
		wantOK bool
	}{
		{"24", 24, true},
		{"4 (2026)", 4, true},
		{"2023", 2023, true},
		{"Grand Prix 2023", 0, false},
		{"", 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.label, func(t *testing.T) {
			if got, ok := labelNumber(tt.label); got != tt.want || ok != tt.wantOK {
				t.Errorf("labelNumber(%q) = %d, %v; want %d, %v", tt.label, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestDistinctStageLabel(t *testing.T) {
	taken := map[string]int{"Stage 3": 5860, "Round 1": 0}
	tests := []struct {
		name, label string
		cge         int
		want        string
	}{
		{"a free label", "Stage 4", 5894, "Stage 4"},
		{"its own CGE tournament's", "Stage 3", 5860, "Stage 3"},
		{"another CGE tournament's", "Stage 3", 5894, "Stage 3 (French Open 2026 (even games))"},
		{"a stage linked to no CGE tournament", "Round 1", 5894, "Round 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := distinctStageLabel(tt.label, taken, tt.cge, "French Open 2026 (even games)"); got != tt.want {
				t.Errorf("distinctStageLabel(%q, CGE %d) = %q, want %q", tt.label, tt.cge, got, tt.want)
			}
		})
	}
}
