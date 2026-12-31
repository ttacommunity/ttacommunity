package cge

import (
	"encoding/json"
	"testing"
)

func TestAStagesPlaces(t *testing.T) {
	for _, tt := range []struct {
		name, settings string
		want           int
	}{
		{"8 groups of 4", `{"players_in_group": 4, "groups": 8}`, 32},
		{"as many groups as the players need", `{"players_in_group": 4, "groups": null}`, 0},
		{"no settings", `null`, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var s Stage
			if err := json.Unmarshal([]byte(`{"settings": `+tt.settings+`}`), &s); err != nil {
				t.Fatal(err)
			}
			got := 0
			if p := s.Settings.Places(); p != nil {
				got = *p
			}
			if got != tt.want {
				t.Errorf("places (0 for no limit) = %d, want %d", got, tt.want)
			}
		})
	}
}
