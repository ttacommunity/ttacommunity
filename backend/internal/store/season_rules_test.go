// Unit tests of the checks on a season's podium, label and penalty before they are saved: no database.
package store

import (
	"errors"
	"strings"
	"testing"
)

func TestCheckPodium(t *testing.T) {
	tests := []struct {
		name   string
		podium []PodiumEntry
		want   error
	}{
		{name: "three places", podium: []PodiumEntry{{1, "ann"}, {2, "bob"}, {3, "cy"}}},
		{name: "a shared first, then third", podium: []PodiumEntry{{1, "ann"}, {1, "bob"}, {3, "cy"}}},
		{name: "a first alone", podium: []PodiumEntry{{1, "ann"}}},
		{name: "none", podium: nil, want: ErrBadPodium},
		{name: "a fourth place", podium: []PodiumEntry{{1, "ann"}, {4, "bob"}}, want: ErrBadPodium},
		{name: "place 0", podium: []PodiumEntry{{0, "ann"}}, want: ErrBadPodium},
		{name: "a name twice", podium: []PodiumEntry{{1, "ann"}, {2, " ann "}}, want: ErrBadPodium},
		{name: "a blank name", podium: []PodiumEntry{{1, " "}}, want: ErrBadPodium},
		{name: "a second after a shared first", podium: []PodiumEntry{{1, "ann"}, {1, "bob"}, {2, "cy"}}, want: ErrBadPodium},
		{name: "a third after a three-way second", podium: []PodiumEntry{{1, "a"}, {2, "b"}, {2, "c"}, {2, "d"}, {3, "e"}}, want: ErrBadPodium},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := checkPodium(tt.podium); !errors.Is(err, tt.want) {
				t.Errorf("checkPodium(%v) = %v, want %v", tt.podium, err, tt.want)
			}
		})
	}
}

func TestSeasonLabel(t *testing.T) {
	for typed, want := range map[string]string{" 2026 ": "2026", "Season 5": "5", "season  5": "5", "2023 Play Off": "2023 Play Off"} {
		if got := seasonLabel(typed); got != want {
			t.Errorf("seasonLabel(%q) = %q, want %q", typed, got, want)
		}
	}
}

func TestCheckPenalty(t *testing.T) {
	tests := []struct {
		season  string
		penalty float64
		want    int
		err     error
	}{
		{"5", -0.5, 5, nil},
		{"5", 0, 5, nil},
		{"5", 0.5, 0, ErrBadPenalty},
		{"2023 Play Off", -0.5, 0, ErrBadPenalty},
		{"0", -0.5, 0, ErrBadPenalty},
	}
	for _, tt := range tests {
		got, err := checkPenalty(tt.season, tt.penalty)
		if got != tt.want || !errors.Is(err, tt.err) {
			t.Errorf("checkPenalty(%q, %v) = %d, %v; want %d, %v", tt.season, tt.penalty, got, err, tt.want, tt.err)
		}
	}
}

func TestMoveLabel(t *testing.T) {
	tests := []struct {
		season, newLabel, want string
		bad                    bool
	}{
		{"2024", "", "2024", false},
		{"2024", " Season 7 ", "7", false},
		{"2024", strings.Repeat("x", 65), "", true},
		{"Season ", " ", "", true},
	}
	for _, tt := range tests {
		got, err := moveLabel(tt.season, tt.newLabel)
		if got != tt.want || (err != nil) != tt.bad {
			t.Errorf("moveLabel(%q, %q) = %q, %v; want %q, error %v", tt.season, tt.newLabel, got, err, tt.want, tt.bad)
		}
	}
}
