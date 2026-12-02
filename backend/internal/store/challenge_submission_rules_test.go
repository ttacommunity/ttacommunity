// Unit tests of what a player sends for the challenges and what the database's answers mean: no database.
package store

import (
	"errors"
	"testing"
	"ttacommunity/backend/internal/challenges"
)

func TestEntriesBody(t *testing.T) {
	body, err := entriesBody([]challenges.Submission{{Challenge: "1ai", Domination: 2, ProofURL: "https://discord.com/x"}, {Challenge: "2ai"}})
	want := `[{"challenge":"1ai","domination":2,"proof_url":"https://discord.com/x"},{"challenge":"2ai","domination":0,"proof_url":null}]`
	if err != nil || string(body) != want {
		t.Errorf("entriesBody = %s, %v; want %s, no proof as null", body, err, want)
	}
}

func TestChallengeAnswer(t *testing.T) {
	tests := []struct {
		got     string
		want    int
		wantErr error
	}{
		{"saved:2", 2, nil},
		{"signed-out", 0, ErrNoSession},
		{"not-linked", 0, ErrNotLinked},
		{"banned", 0, ErrMemberBanned},
		{"bad", 0, ErrBadChallengeEntries},
		{"bad-proof", 0, ErrBadProofURL},
	}
	for _, tt := range tests {
		if n, err := challengeAnswer(tt.got); n != tt.want || !errors.Is(err, tt.wantErr) {
			t.Errorf("challengeAnswer(%s) = %d, %v; want %d, %v", tt.got, n, err, tt.want, tt.wantErr)
		}
	}
	for _, bad := range []string{"saved:x", "something new"} {
		if _, err := challengeAnswer(bad); err == nil {
			t.Errorf("challengeAnswer(%s) = nil error, want one", bad)
		}
	}
}
