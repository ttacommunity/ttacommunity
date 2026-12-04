// Unit tests of the community leaderboard's edition rules and layout: no database.
package store

import (
	"fmt"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestApplyEditionChange(t *testing.T) {
	current := CommunityEdition{Slug: "e25", Name: "Race", Title: "T", Year: 2025, CountingEvents: 8, Visible: true, SortOrder: 3}
	name, hidden := "Race renamed", false
	got := applyEditionChange(current, CommunityEditionChange{Name: &name, Visible: &hidden})
	want := current
	want.Name, want.Visible = name, false
	if got != want {
		t.Errorf("applyEditionChange = %+v, want only the name and visibility changed: %+v", got, want)
	}
	if got := applyEditionChange(current, CommunityEditionChange{}); got != current {
		t.Errorf("an empty change = %+v, want %+v unchanged", got, current)
	}
}

func TestCheckNewEdition(t *testing.T) {
	tests := []struct {
		name       string
		in         CommunityEdition
		wantEvents int
		wantErr    bool
	}{
		{name: "counting events given", in: CommunityEdition{Slug: "e25", Name: "Race", CountingEvents: 5}, wantEvents: 5},
		{name: "none given counts eight", in: CommunityEdition{Slug: "e25", Name: "Race"}, wantEvents: 8},
		{name: "a negative count counts eight", in: CommunityEdition{Slug: "e25", Name: "Race", CountingEvents: -1}, wantEvents: 8},
		{name: "no slug", in: CommunityEdition{Slug: " ", Name: "Race"}, wantErr: true},
		{name: "no name", in: CommunityEdition{Slug: "e25", Name: ""}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := checkNewEdition(tt.in)
			if (err != nil) != tt.wantErr || (err == nil && got.CountingEvents != tt.wantEvents) {
				t.Errorf("checkNewEdition(%+v) = %d events, %v; want %d, error %v", tt.in, got.CountingEvents, err, tt.wantEvents, tt.wantErr)
			}
		})
	}
}

func TestEventMaximum(t *testing.T) {
	tables := []pointsTable{{Code: "wrld", From: 2024, Top: 2500}, {Code: "wrld", From: 2026, Top: 3000}, {Code: "ic_{}", From: 2026, Top: 1000}}
	tests := []struct {
		name, event string
		year        int
		want        any
	}{
		{"the latest table from or before the year", "wrld", 2025, 2500},
		{"a later table once in force", "wrld", 2026, 3000},
		{"the earliest when every table is later", "ic_30", 2025, 1000},
		{"no table for the event", "qd", 2025, "none"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := orNone(eventMaximum(tt.event, tt.year, tables)); got != tt.want {
				t.Errorf("eventMaximum(%s, %d) = %v, want %v", tt.event, tt.year, got, tt.want)
			}
		})
	}
}

func TestSeasonsDesc(t *testing.T) {
	tests := []struct {
		name string
		cols []string
		want string
	}{
		{"one season", []string{"rl_05"}, "Season 5"},
		{"several seasons, by number", []string{"rl_08", "rl_05", "rl_06"}, "Sum of 3 seasons, 5–8"},
		{"no seasons", []string{"wrld"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := seasonsDesc(tt.cols); got != tt.want {
				t.Errorf("seasonsDesc(%q) = %q, want %q", tt.cols, got, tt.want)
			}
		})
	}
}

func TestCommunityEventName(t *testing.T) {
	tests := []struct{ code, want string }{
		{"wrld", "World Championship"},
		{"ic_33", "International Season 33"},
		{"im_09", "Intermezzo Season 9"},
		{"rl_05", "Royal League Season 5"},
		{"wmbl", "Wimbledon Open"},
		{"aus", "Australian Open"},
		{"snail", "Snail Cup"},
		{"sl", "Sodium Ladder"},
		{"ml", "Mercurial Ladder"},
		{"eif", "Eiffel Tower Cup"},
		{"qd", "Quick & Dirty (Swiss)"},
		{"ldrb", "Leaderboard Trophy"},
		{"surv", "Survivors Cup"},
		{"zz", "zz"},
	}
	for _, tt := range tests {
		if got := communityEventName(tt.code); got != tt.want {
			t.Errorf("communityEventName(%q) = %q, want %q", tt.code, got, tt.want)
		}
	}
}

func TestEditionLayoutNamesAndOrdersItsColumns(t *testing.T) {
	ed := CommunityEdition{Slug: "e25", Name: "Race", Year: 2025, CountingEvents: 6}
	got := editionLayout(ed, "", "", []string{"qd", "rl_05", "ic_31", "wrld", "ic_30", "zz"}, nil)
	var cols []string
	for _, c := range got.Categories {
		for _, col := range c.Columns {
			cols = append(cols, fmt.Sprintf("%s: %s / %s (%s)", col.ID, col.Name, col.Short, c.Category))
		}
	}
	want := []string{
		"wrld: World Championship / Worlds (World Championship)",
		"ic_30: International Season 30 / IC 30 (International Championship (4-Player League))",
		"ic_31: International Season 31 / IC 31 (International Championship (4-Player League))",
		"rl_05: Royal League Season 5 / RL 5 (Royal League (2-Player League))",
		"qd: Quick & Dirty (Swiss) / Q&D (Invitational & Rapid Cups)",
	}
	if diff := cmp.Diff(want, cols); diff != "" {
		t.Errorf("columns, in the sheet's order by kind then season, an unknown event in none (-want +got):\n%s", diff)
	}
	if wantOrder := []string{"wrld", "ic_30", "ic_31", "rl_05", "qd", "zz"}; !cmp.Equal(got.SheetOrder, wantOrder) {
		t.Errorf("sheet order = %q, want %q", got.SheetOrder, wantOrder)
	}
	if got.CountingEvents != 6 || got.Info.ID != "e25" {
		t.Errorf("counting events %d, info %+v; want the edition's", got.CountingEvents, got.Info)
	}
}

func TestEditionLayoutSumsEachTournamentsMaximum(t *testing.T) {
	tables := []pointsTable{{Code: "wrld", From: 2024, Top: 2500}, {Code: "ic_{}", From: 2024, Top: 1000}}
	got := editionLayout(CommunityEdition{Year: 2025}, "ann", "Reigning World Champion (2024)", []string{"wrld", "ic_30", "ic_31", "qd"}, tables)
	sums := map[string]any{}
	descs := map[string]string{}
	for _, s := range got.Summary {
		sums[s.ID], descs[s.ID] = orNone(s.MaxPts), s.Desc
	}
	if want := map[string]any{"wrld": 2500, "ic": 2000, "qd": "none"}; !cmp.Equal(sums, want) {
		t.Errorf("summary maxima = %v, want %v: each column's, summed, none when one has none", sums, want)
	}
	if descs["wrld"] != "World Championship (won by ann)" || descs["ic"] != "Sum of 2 seasons, 30–31" {
		t.Errorf("summary descriptions = %q", descs)
	}
	if got.Info.WC != "ann" || got.Info.WCDesc != "Reigning World Champion (2024)" {
		t.Errorf("champion = %q, %q; want the one given", got.Info.WC, got.Info.WCDesc)
	}
}
