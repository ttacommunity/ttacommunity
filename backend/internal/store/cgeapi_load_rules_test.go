package store

import "testing"

func TestGameNumber(t *testing.T) {
	tests := []struct {
		name, game string
		taken      []int
		want       int
	}{
		{"the number CGE's name ends with", "Group A - Game 7", []int{1, 2}, 7},
		{"one more than the group's highest when a game has that number", "Group A - Game 2", []int{1, 2, 9}, 10},
		{"one more than the group's highest when the name ends with no number", "Final", []int{1, 2}, 3},
		{"1 in an empty group for a name with no number", "Final", nil, 1},
		{"not 0", "Game 0", nil, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := gameNumber(tt.game, tt.taken); got != tt.want {
				t.Errorf("gameNumber(%q, %v) = %d, want %d", tt.game, tt.taken, got, tt.want)
			}
		})
	}
}
