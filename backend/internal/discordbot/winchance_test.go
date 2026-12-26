package discordbot_test

import (
	"strings"
	"testing"

	"ttacommunity/backend/internal/discordbot"
)

func TestWinChanceTextListsThePlayersInThePredictedOrder(t *testing.T) {
	players := []discordbot.WinChancer{
		{Name: "Alpha", Source: "format", Places: []float64{0.40, 0.60, 0}},
		{Name: "Bravo", Source: "format", Places: []float64{0.45, 0.10, 0.45}},
		{Name: "Cedar", Source: "format", Places: []float64{0.15, 0.30, 0.55}},
	}
	text := discordbot.WinChanceText(players, []int{1, 0, 2}, false, "https://ttac.example")
	for _, want := range []string{"\n1st Bravo 45%", "\n2nd Alpha 60%", "\n3rd Cedar 55%"} {
		if !strings.Contains(text, want) {
			t.Errorf("WinChanceText = %q, want it to contain %q", text, want)
		}
	}
}

func TestWinChanceTextListsEachPlaceWithItsChance(t *testing.T) {
	players := []discordbot.WinChancer{
		{Name: "Alpha", Source: "format", Places: []float64{0.004, 0.25, 0.746}},
		{Name: "Bra_vo", Source: "all_formats", Places: []float64{0.996, 0.004, 0}},
		{Name: "Cedar", Source: "format", FewGames: true, Places: []float64{0, 0.746, 0.254}},
	}
	text := discordbot.WinChanceText(players, []int{1, 2, 0}, false, "https://ttac.example")
	tests := []struct{ name, want string }{
		{"the heading names the format and seating", "**Prediction** · 3-player · seats unknown"},
		{"the favourite first, its other places after, and why it is unsure", "\n1st Bra\\_vo >99% (2nd <1%, 3rd <1%) · no 3-player rating\n"},
		{"the second place's chance, then the others in place order", "\n2nd Cedar 75% (1st <1%, 3rd 25%) · few games\n"},
		{"the last place's chance", "\n3rd Alpha 75% (1st <1%, 2nd 25%)\n"},
		{"a link to the full table", "\n[View full table](<https://ttac.example/ratings/compare/?player=Alpha&player=Bra_vo&player=Cedar&tab=win-chance>)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !strings.Contains(text, tt.want) {
				t.Errorf("WinChanceText = %q, want it to contain %q", text, tt.want)
			}
		})
	}
}

func TestWinChanceTextMarksSeatsInOrder(t *testing.T) {
	players := []discordbot.WinChancer{
		{Name: "Alpha", Source: "default", Places: []float64{0.004, 0.996}},
		{Name: "Bravo", Source: "format", Places: []float64{0.996, 0.004}},
	}
	text := discordbot.WinChanceText(players, []int{1, 0}, true, "https://ttac.example/")
	for _, want := range []string{"seats in the order given", "2nd Alpha >99% (1st <1%) · unrated", "/ratings/compare/?player=Alpha&player=Bravo&seated=1&tab=win-chance>)"} {
		if !strings.Contains(text, want) {
			t.Errorf("WinChanceText = %q, want it to contain %q", text, want)
		}
	}
}

func TestWinChanceTextKeepsABracketInANameInsideTheLink(t *testing.T) {
	players := []discordbot.WinChancer{
		{Name: "Alpha)", Source: "format", Places: []float64{0.6, 0.4}},
		{Name: "Bravo", Source: "format", Places: []float64{0.4, 0.6}},
	}
	text := discordbot.WinChanceText(players, []int{0, 1}, false, "https://ttac.example")
	if want := "(<https://ttac.example/ratings/compare/?player=Alpha%29&player=Bravo&tab=win-chance>)"; !strings.Contains(text, want) {
		t.Errorf("WinChanceText = %q, want it to contain %q", text, want)
	}
}

func TestChanceText(t *testing.T) {
	tests := []struct {
		chance float64
		want   string
	}{
		{0.004, "<1%"},
		{0.005, "1%"},
		{0.4949, "49%"},
		{0.995, "99%"},
		{0.9951, ">99%"},
	}
	for _, tt := range tests {
		if got := discordbot.ChanceText(tt.chance); got != tt.want {
			t.Errorf("ChanceText(%v) = %q, want %q", tt.chance, got, tt.want)
		}
	}
}
