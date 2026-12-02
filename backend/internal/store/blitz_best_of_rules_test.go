// Unit tests of when a round or match may be set to best of 3: no database.
package store

import (
	"errors"
	"testing"
)

func TestRoundBestOfRefusal(t *testing.T) {
	tests := []struct {
		name   string
		kind   string
		agreed bool
		bestOf int
		want   error
	}{
		{"a knockout round of 3", "knockout", false, 3, nil},
		{"a knockout round back to 1", "knockout", false, 1, nil},
		{"a Swiss round of 3", "swiss", false, 3, ErrBlitzBestOfNotOffered},
		{"a Swiss round of 1", "swiss", false, 1, nil},
		{"back to 1 with a match agreed", "knockout", true, 1, ErrBlitzBestOfAgreed},
		{"3 with a match agreed", "knockout", true, 3, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := roundBestOfRefusal(tt.kind, tt.agreed, tt.bestOf); !errors.Is(err, tt.want) {
				t.Errorf("roundBestOfRefusal = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestMatchBestOfRefusal(t *testing.T) {
	tests := []struct {
		name            string
		offered, played bool
		games           int
		want            error
	}{
		{"3 where offered", true, false, 3, nil},
		{"3 where not offered", false, false, 3, ErrBlitzBestOfNotOffered},
		{"back to 1 once a second game is played", true, true, 1, ErrBlitzBestOfPlayed},
		{"3 once a second game is played", true, true, 3, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := matchBestOfRefusal(tt.offered, tt.played, tt.games); !errors.Is(err, tt.want) {
				t.Errorf("matchBestOfRefusal = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestValidBestOf(t *testing.T) {
	for games, want := range map[int]error{1: nil, 3: nil, 2: ErrBadBlitzBestOf, 0: ErrBadBlitzBestOf, 5: ErrBadBlitzBestOf} {
		if err := validBestOf(games); !errors.Is(err, want) {
			t.Errorf("validBestOf(%d) = %v, want %v", games, err, want)
		}
	}
}
