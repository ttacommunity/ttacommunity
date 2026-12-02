// Unit tests of when a round's deadline may no longer move: no database.
package store

import "testing"

func TestRoundFinished(t *testing.T) {
	tests := []struct {
		name           string
		games, decided int
		want           bool
	}{
		{"every game decided", 4, 4, true},
		{"a game undecided", 4, 3, false},
		{"no games but byes", 0, 0, false},
	}
	for _, tt := range tests {
		if got := roundFinished(tt.games, tt.decided); got != tt.want {
			t.Errorf("%s: roundFinished(%d, %d) = %v, want %v", tt.name, tt.games, tt.decided, got, tt.want)
		}
	}
}
