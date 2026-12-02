// Unit tests of a player's Blitz report before it is sent, and of what the database's answers mean: no database.
package store

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

func TestCheckReport(t *testing.T) {
	when := time.Date(2026, 5, 1, 20, 0, 0, 0, time.UTC)
	done := func(culture float64, turn int) BlitzSide {
		return BlitzSide{Culture: culture, Outcome: "finished", Turn: turn}
	}
	tests := []struct {
		name string
		g    BlitzGame
		want error
	}{
		{"a game", BlitzGame{ShareCode: "X", A: done(50, 1), B: done(40, 2), Finished: when}, nil},
		{"no share code", BlitzGame{ShareCode: " ", A: done(50, 1), B: done(40, 2), Finished: when}, ErrBlitzShareCodeNeeded},
		{"a game out of bounds", BlitzGame{ShareCode: "X", A: done(-1, 1), B: done(40, 2), Finished: when}, ErrBadBlitzGame},
		{"no turn order", BlitzGame{ShareCode: "X", A: done(50, 0), B: done(40, 0), Finished: when}, ErrBadBlitzGame},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := tt.g
			if err := checkReport(&g); !errors.Is(err, tt.want) {
				t.Errorf("checkReport = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestReportSides(t *testing.T) {
	g := BlitzGame{A: BlitzSide{Culture: 50, Outcome: "finished", Turn: 2}, B: BlitzSide{Culture: 70, Outcome: "resigned", Turn: 1}}
	result, sides, err := reportSides(g)
	if err != nil || result != "a" {
		t.Fatalf("reportSides = %q, %v; want a, B having resigned", result, err)
	}
	var got []map[string]any
	if err := json.Unmarshal(sides, &got); err != nil {
		t.Fatalf("reading the sides: %v", err)
	}
	want := []map[string]any{
		{"outcome": "finished", "culture": 50.0, "place": 1.0, "position": 1.0},
		{"outcome": "resigned", "culture": 0.0, "place": 2.0, "position": 0.0},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("sides, each turn as a position from 0 and a resigned side's culture 0 (-want +got):\n%s", diff)
	}
}

func TestCheckFlag(t *testing.T) {
	if err := checkFlag("Wrong culture"); err != nil {
		t.Errorf("checkFlag(a reason) = %v, want nil", err)
	}
	if err := checkFlag("   "); !errors.Is(err, ErrBadBlitzFlag) {
		t.Errorf("checkFlag(spaces) = %v, want ErrBadBlitzFlag", err)
	}
}

func TestReportError(t *testing.T) {
	tests := []struct {
		got  string
		want error
	}{
		{"reported", nil},
		{"signed-out", ErrNoSession},
		{"not-linked", ErrNotLinked},
		{"banned", ErrMemberBanned},
		{"no-edition", ErrNoBlitzEdition},
		{"no-match", ErrNoBlitzMatch},
		{"not-yours", ErrNotYourMatch},
		{"bye", ErrBlitzBye},
		{"closed", ErrBlitzRoundClosed},
		{"locked", ErrBlitzResultLocked},
		{"bad", ErrBadBlitzFlag},
		{"ahead", ErrBlitzFinishedAhead},
		{"no-game", ErrNoBlitzGame},
		{"not-needed", ErrBlitzGameNotNeeded},
		{"not-offered", ErrBlitzBestOfNotOffered},
		{"best-of-closed", ErrBlitzBestOfClosed},
		{"bad-best-of", ErrBadBlitzBestOf},
	}
	for _, tt := range tests {
		if err := reportError(tt.got, "reported"); !errors.Is(err, tt.want) {
			t.Errorf("reportError(%s) = %v, want %v", tt.got, err, tt.want)
		}
	}
	var taken *BlitzShareCodeError
	if err := reportError("taken:42", "reported"); !errors.As(err, &taken) || taken.GameID != 42 {
		t.Errorf("reportError(taken:42) = %v, want the game holding the code", err)
	}
	if err := reportError("taken:x", "reported"); err == nil || errors.As(err, &taken) {
		t.Errorf("reportError(taken:x) = %v, want an error reading the game", err)
	}
	if err := reportError("something new", "reported"); err == nil {
		t.Error("reportError(an unknown answer) = nil, want an error")
	}
}
