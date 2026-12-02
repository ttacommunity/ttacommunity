// Players' challenge entries: a signed-in player linked to a member submits their own dominations, through the
// database's submit_challenge_entries, which checks the session, the link and the challenges.
package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"ttacommunity/backend/internal/challenges"
)

// ErrBadChallengeEntries means a submission the database refused: a challenge not in the list, or one challenge twice.
var ErrBadChallengeEntries = errors.New("an entry names a challenge not in the list, or one twice")

// ErrBadProofURL means a proof the database refused: not a message link in the TtA Discord.
var ErrBadProofURL = errors.New("the proof must be a message link in the TtA Discord")

// SubmitChallengeEntries saves entries, checked by challenges.CheckSubmissions, as the member the session hashing to
// tokenHash is linked to, at now, and returns how many it saved. It returns ErrNoSession, ErrNotLinked,
// ErrMemberBanned, ErrBadChallengeEntries or ErrBadProofURL, saving none.
func (s *PlayerStore) SubmitChallengeEntries(ctx context.Context, tokenHash []byte, entries []challenges.Submission, now time.Time) (int, error) {
	body, err := entriesBody(entries)
	if err != nil {
		return 0, fmt.Errorf("submitting challenge entries: %w", err)
	}
	var got string
	if err := s.pool.QueryRow(ctx, "SELECT submit_challenge_entries($1, $2, $3)", tokenHash, now, body).Scan(&got); err != nil {
		return 0, fmt.Errorf("submitting challenge entries: %w", err)
	}
	return challengeAnswer(got)
}

// entriesBody is a player's challenge entries as JSON for submit_challenge_entries, with no proof sent as null.
func entriesBody(entries []challenges.Submission) ([]byte, error) {
	type entry struct {
		Challenge  string  `json:"challenge"`
		Domination int     `json:"domination"`
		ProofURL   *string `json:"proof_url"`
	}
	list := make([]entry, len(entries))
	for i, e := range entries {
		list[i] = entry{Challenge: e.Challenge, Domination: e.Domination}
		if e.ProofURL != "" {
			list[i].ProofURL = &e.ProofURL
		}
	}
	return json.Marshal(list)
}

// challengeAnswer reads submit_challenge_entries' answer: the entries saved, or the refusal it names.
func challengeAnswer(got string) (int, error) {
	if n, ok := strings.CutPrefix(got, "saved:"); ok {
		return strconv.Atoi(n)
	}
	switch got {
	case "signed-out":
		return 0, ErrNoSession
	case "not-linked":
		return 0, ErrNotLinked
	case "banned":
		return 0, ErrMemberBanned
	case "bad":
		return 0, ErrBadChallengeEntries
	case "bad-proof":
		return 0, ErrBadProofURL
	}
	return 0, fmt.Errorf("submitting challenge entries: unexpected answer %q", got)
}
