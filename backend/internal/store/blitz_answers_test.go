// Unit tests of what the database's answers to a blitz player mean: no database.
package store

import (
	"errors"
	"testing"
)

func TestAnswerError(t *testing.T) {
	tests := []struct {
		got  string
		want error
	}{
		{"answered", nil},
		{"signed-out", ErrNoSession},
		{"not-linked", ErrNotLinked},
		{"banned", ErrMemberBanned},
		{"no-edition", ErrNoBlitzEdition},
		{"no-match", ErrNoBlitzMatch},
		{"not-yours", ErrNotYourMatch},
		{"bye", ErrBlitzBye},
		{"closed", ErrBlitzRoundClosed},
		{"not-needed", ErrBlitzGameNotNeeded},
		{"not-offered", ErrBlitzBestOfNotOffered},
		{"best-of-closed", ErrBlitzBestOfClosed},
		{"bad-best-of", ErrBadBlitzBestOf},
		{"started", ErrBlitzGameStarted},
		{"no-choice", ErrBlitzNoChoice},
		{"undecided", ErrBlitzChoiceEarly},
		{"bad-choice", ErrBadBlitzChoice},
		{"decided", ErrBlitzTimeDecided},
		{"past", ErrBlitzTimePast},
		{"changed", ErrBlitzTimeChanged},
		{"bad-time", ErrBadBlitzTime},
	}
	for _, tt := range tests {
		if err := answerError(tt.got, "answered"); !errors.Is(err, tt.want) {
			t.Errorf("answerError(%s) = %v, want %v", tt.got, err, tt.want)
		}
	}
	if err := answerError("something new", "answered"); err == nil {
		t.Error("answerError(an unknown answer) = nil, want an error")
	}
}
