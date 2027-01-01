package blitz_test

import (
	"slices"
	"testing"
	"time"

	"ttacommunity/backend/internal/blitz"
)

func TestWhatAPlayerMayDoAboutTheirMatchsTime(t *testing.T) {
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	later, earlier := now.Add(time.Hour), now.Add(-time.Hour)
	tests := []struct {
		name  string
		match blitz.TimeMatch
		want  []string
	}{
		{"nothing proposed", blitz.TimeMatch{Me: "a"}, []string{"propose"}},
		{"their own proposal", blitz.TimeMatch{Me: "a", ProposedBy: "a", StartsAt: later}, []string{"propose"}},
		{"the opponent's proposal", blitz.TimeMatch{Me: "b", ProposedBy: "a", StartsAt: later}, []string{"accept", "propose"}},
		{"the opponent's proposal, passed", blitz.TimeMatch{Me: "b", ProposedBy: "a", StartsAt: earlier}, []string{"propose"}},
		{"agreed", blitz.TimeMatch{Me: "b", ProposedBy: "a", StartsAt: later, Agreed: true}, []string{"propose"}},
		{"decided", blitz.TimeMatch{Me: "b", ProposedBy: "a", StartsAt: later, Decided: true}, nil},
		{"a bye", blitz.TimeMatch{Me: "a", Bye: true}, nil},
		{"the next round paired", blitz.TimeMatch{Me: "b", ProposedBy: "a", StartsAt: later, Closed: true}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := blitz.TimeActions(tt.match, now); !slices.Equal(got, tt.want) {
				t.Errorf("TimeActions(%+v) = %q, want %q", tt.match, got, tt.want)
			}
		})
	}
}
