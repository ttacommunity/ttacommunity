// Who meets whom in a blitz stepladder: the seed who chooses their opponent on the site, and the organiser swapping
// the opponents of a draft round.
package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// ErrBlitzNoChoice means choosing an opponent by a player whose choice it is not: only the higher of the two seeds
// joining a stepladder next chooses.
var ErrBlitzNoChoice = errors.New("choosing an opponent is not yours in this round")

// ErrBlitzChoiceEarly means choosing an opponent before the round has both its winners.
var ErrBlitzChoiceEarly = errors.New("you choose once both games have a winner")

// ErrBadBlitzChoice means choosing someone who did not win a match of the round.
var ErrBadBlitzChoice = errors.New("choose one of the round's two winners")

// ErrBlitzNoSwap means swapping opponents in a round other than a stepladder's draft in which two seeds join.
var ErrBlitzNoSwap = errors.New("opponents are swapped only in a stepladder's draft round, when two seeds join")

// ChooseBlitzOpponent records whom a stepladder's seed meets next, as the player whose session hashes to tokenHash, at
// now: match is the bye they sat the latest round out with, opponent the entrant. Until the next round is paired they
// may choose again. It returns ErrBlitzNoChoice, ErrBlitzChoiceEarly, ErrBadBlitzChoice, ErrBlitzRoundClosed, or the
// session's and match's errors as AnswerBlitzBestOf does.
func (s *PlayerStore) ChooseBlitzOpponent(ctx context.Context, tokenHash []byte, slug, edition string, match, opponent int64, now time.Time) error {
	var got string
	if err := s.pool.QueryRow(ctx, "SELECT choose_blitz_opponent($1, $2, $3, $4, $5, $6)", tokenHash, now, slug, edition, match, opponent).Scan(&got); err != nil {
		return fmt.Errorf("choosing an opponent: %w", err)
	}
	return answerError(got, "chosen")
}

// SwapBlitzOpponents gives each of the two seeds joining a stepladder's draft round the other's opponent. It returns
// ErrNoBlitzEdition, ErrNoBlitzRound or ErrBlitzNoSwap.
func (a *AdminStore) SwapBlitzOpponents(ctx context.Context, slug, edition string, roundID int64) error {
	return a.inBlitzEdition(ctx, slug, edition, func(tx pgx.Tx, edID int64) error {
		if _, _, err := blitzRoundOf(ctx, tx, edID, roundID); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `
			UPDATE blitz_matches m SET entry_b = o.entry_b, seed_b = o.seed_b
			FROM blitz_matches o, blitz_rounds r, blitz_editions e
			WHERE m.round_id = $1 AND o.round_id = $1 AND o.match_id <> m.match_id AND m.entry_b IS NOT NULL AND o.entry_b IS NOT NULL
			  AND r.round_id = $1 AND r.published_at IS NULL AND e.tournament_id = r.tournament_id AND e.stepladder
			  AND NOT m.third_place AND NOT o.third_place
			  AND r.number > e.swiss_rounds + 1`, roundID)
		if err != nil {
			return fmt.Errorf("swapping round %d's opponents: %w", roundID, err)
		}
		if tag.RowsAffected() == 0 {
			return ErrBlitzNoSwap
		}
		return nil
	})
}
