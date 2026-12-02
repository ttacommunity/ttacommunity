// Unit tests of what a player sends to Nostradamus and what the database's answers mean: no database.
package store

import (
	"errors"
	"testing"
)

func TestNostradamusPlayerError(t *testing.T) {
	for refusal, want := range map[string]error{
		"signed-out": ErrNoSession, "not-linked": ErrNotLinked, "banned": ErrMemberBanned, "no-edition": ErrNoNostradamus,
		"not-entered": ErrNotEntered, "not-open": ErrRoundNotOpen, "past-deadline": ErrPastDeadline, "bad": ErrBadNostradamus,
		"few-tokens": ErrFewTokens, "pending": nil, "entered": nil,
	} {
		if err := nostradamusPlayerError(refusal); !errors.Is(err, want) {
			t.Errorf("nostradamusPlayerError(%s) = %v, want %v", refusal, err, want)
		}
	}
}

func TestAnswersBody(t *testing.T) {
	body, err := answersBody([]NostradamusGiven{{Question: 3, Answer: []string{"Ann"}, Tokens: 2}, {Question: 4}})
	if want := `[{"question":3,"answer":["Ann"],"tokens":2},{"question":4,"answer":[],"tokens":0}]`; err != nil || string(body) != want {
		t.Errorf("answersBody = %s, %v; want %s, no answer as an empty list", body, err, want)
	}
}

func TestSavedCount(t *testing.T) {
	tests := []struct {
		got     string
		want    int
		saved   bool
		wantErr bool
	}{
		{"saved:3", 3, true, false},
		{"saved:x", 0, true, true},
		{"not-open", 0, false, false},
	}
	for _, tt := range tests {
		n, saved, err := savedCount(tt.got)
		if n != tt.want || saved != tt.saved || (err != nil) != tt.wantErr {
			t.Errorf("savedCount(%q) = %d, %v, %v; want %d, %v, error %v", tt.got, n, saved, err, tt.want, tt.saved, tt.wantErr)
		}
	}
}
