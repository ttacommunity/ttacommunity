// A linked player's answers about their own blitz match: best of 3, here, ready on CGE (blitz_cge_games.go) and a
// stepladder's opponent (blitz_stepladder.go).
// The player login writes them only through the database's functions, which check the session and the match.
package store

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ErrNotLinked means the account is not linked to a member yet.
var ErrNotLinked = errors.New("the account is not linked to a TTA username yet")

// ErrNotYourMatch means the signed-in player does not play in the match.
var ErrNotYourMatch = errors.New("only the match's players may do this")

// ErrBlitzRoundClosed means the match's round is over: the next round is paired, and only an admin changes it.
var ErrBlitzRoundClosed = errors.New("the next round is paired: ask an organiser to change this result")

// ErrBlitzBestOfNotOffered means best of 3 in a round that does not offer it.
var ErrBlitzBestOfNotOffered = errors.New("this round's matches are one game")

// ErrBlitzBestOfClosed means a match's games can no longer be agreed: they are, game 1 is in, or an organiser ruled.
var ErrBlitzBestOfClosed = errors.New("the match's games are settled: best of 3 is agreed before game 1")

// ErrBadBlitzBestOf means an answer about best of 3 that does not fit: one that is none, or accepting, declining or
// withdrawing a proposal that is not there to answer.
var ErrBadBlitzBestOf = errors.New("propose best of 3, or accept or decline the opponent's proposal, or withdraw your own")

// answerError turns what answer_blitz_best_of, blitz_ready, choose_blitz_opponent and set_blitz_match_time answer into an error, nil for want.
func answerError(got, want string) error {
	switch got {
	case want:
		return nil
	case "signed-out":
		return ErrNoSession
	case "not-linked":
		return ErrNotLinked
	case "banned":
		return ErrMemberBanned
	case "no-edition":
		return ErrNoBlitzEdition
	case "no-match":
		return ErrNoBlitzMatch
	case "not-yours":
		return ErrNotYourMatch
	case "bye":
		return ErrBlitzBye
	case "closed":
		return ErrBlitzRoundClosed
	case "not-needed":
		return ErrBlitzGameNotNeeded
	case "not-offered":
		return ErrBlitzBestOfNotOffered
	case "best-of-closed":
		return ErrBlitzBestOfClosed
	case "bad-best-of":
		return ErrBadBlitzBestOf
	case "no-choice":
		return ErrBlitzNoChoice
	case "undecided":
		return ErrBlitzChoiceEarly
	case "bad-choice":
		return ErrBadBlitzChoice
	case "started":
		return ErrBlitzGameStarted
	case "decided":
		return ErrBlitzTimeDecided
	case "past":
		return ErrBlitzTimePast
	case "changed":
		return ErrBlitzTimeChanged
	case "bad-time":
		return ErrBadBlitzTime
	}
	return fmt.Errorf("unexpected answer %q", got)
}

// AnswerBlitzBestOf answers for the match matchID whether to play best of 3, as the player whose session hashes to
// tokenHash, at now: propose it, accept or decline the opponent's proposal, or withdraw their own. A proposal answered
// by one of the opponent's is agreed. It returns ErrBadBlitzBestOf, ErrBlitzBestOfNotOffered, ErrBlitzBestOfClosed, or
// the session's and match's errors: ErrNoSession, ErrNotLinked, ErrMemberBanned, ErrNoBlitzEdition,
// ErrNoBlitzMatch, ErrNotYourMatch, ErrBlitzBye or ErrBlitzRoundClosed.
func (s *PlayerStore) AnswerBlitzBestOf(ctx context.Context, tokenHash []byte, slug, edition string, matchID int64, answer string, now time.Time) error {
	var got string
	if err := s.pool.QueryRow(ctx, "SELECT answer_blitz_best_of($1, $2, $3, $4, $5, $6)", tokenHash, now, slug, edition, matchID, answer).Scan(&got); err != nil {
		return fmt.Errorf("answering best of 3: %w", err)
	}
	return answerError(got, "answered")
}
