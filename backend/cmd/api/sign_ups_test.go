package main

import (
	"slices"
	"testing"
)

func TestTheSyncsArgumentsForAReadOfSignUps(t *testing.T) {
	tests := []struct {
		name              string
		tournament, stage int
		want              []string
	}{
		{"every tournament", 0, 0, []string{"-sign-ups"}},
		{"one tournament", 61, 0, []string{"-sign-ups", "-tournament", "61"}},
		{"one stage", 61, 4, []string{"-sign-ups", "-tournament", "61", "-stage", "4"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := signUpsArgs(tt.tournament, tt.stage); !slices.Equal(got, tt.want) {
				t.Errorf("signUpsArgs(%d, %d) = %q, want %q", tt.tournament, tt.stage, got, tt.want)
			}
		})
	}
}
