// Feedback from players: a signed-in player sends it and sees how it stands; admins and organisers read it and mark it
// backlogged, actioned or denied with a note to the player, and an admin may delete it.
package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// The refusals of SendFeedback and ResolveFeedback.
var (
	ErrFeedbackEmpty   = errors.New("feedback has no message")
	ErrFeedbackTooLong = errors.New("feedback's message is over 2,000 characters")
	ErrFeedbackTooMany = errors.New("three feedback items are open already")
	ErrBadFeedback     = errors.New("feedback's kind, page or ruling is not one offered")
	ErrNoFeedback      = errors.New("no such feedback")
)

// Feedback is a player's feedback as admin lists it: who sent it (their member's name, "" while not linked), its
// kind (feedback or problem), the message, the page it came from, and its state (open, backlogged, actioned or
// denied) with the team's note to the player and when it was last ruled on.
type Feedback struct {
	ID                  int64
	Name                string
	Kind, Message, Page string
	State, Note         string
	CreatedAt           time.Time
	ResolvedAt          *time.Time
}

// SendFeedback keeps feedback of kind from the session's account, sent at at from page (a path on the site, or ""),
// and queues its post. It returns ErrNoSession, ErrFeedbackEmpty, ErrFeedbackTooLong, ErrFeedbackTooMany or
// ErrBadFeedback.
func (s *PlayerStore) SendFeedback(ctx context.Context, sessionHash []byte, kind, message, page string, at time.Time) error {
	var status string
	if err := s.pool.QueryRow(ctx, "SELECT send_feedback($1, $2, $3, $4, $5)", sessionHash, at.UTC(), kind, message, page).Scan(&status); err != nil {
		return fmt.Errorf("sending feedback: %w", err)
	}
	switch status {
	case "ok":
		return nil
	case "signed-out":
		return ErrNoSession
	case "empty":
		return ErrFeedbackEmpty
	case "too-long":
		return ErrFeedbackTooLong
	case "too-many":
		return ErrFeedbackTooMany
	case "bad":
		return ErrBadFeedback
	}
	return fmt.Errorf("sending feedback: unknown answer %q", status)
}

// Feedback returns the open feedback, newest first, then the backlogged, then the 200 last actioned or denied, each
// last ruled first.
func (a *AdminStore) Feedback(ctx context.Context) ([]Feedback, error) {
	rows, err := a.pool.Query(ctx, `
		SELECT * FROM (
		(SELECT f.feedback_id, coalesce(m.tta_name, ''), f.kind, f.message, f.page, f.state, f.note, f.created_at, f.resolved_at
		 FROM feedback f JOIN accounts ac USING (account_id) LEFT JOIN members m USING (member_id)
		 WHERE f.state IN ('open', 'backlogged'))
		UNION ALL
		(SELECT f.feedback_id, coalesce(m.tta_name, ''), f.kind, f.message, f.page, f.state, f.note, f.created_at, f.resolved_at
		 FROM feedback f JOIN accounts ac USING (account_id) LEFT JOIN members m USING (member_id)
		 WHERE f.state IN ('actioned', 'denied') ORDER BY f.resolved_at DESC, f.feedback_id DESC LIMIT 200)
		) f (id, name, kind, message, page, state, note, created_at, resolved_at)
		ORDER BY state = 'open' DESC, state = 'backlogged' DESC, resolved_at DESC NULLS FIRST, created_at DESC, id DESC`)
	if err != nil {
		return nil, fmt.Errorf("reading feedback: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Feedback, error) {
		var f Feedback
		return f, r.Scan(&f.ID, &f.Name, &f.Kind, &f.Message, &f.Page, &f.State, &f.Note, &f.CreatedAt, &f.ResolvedAt)
	})
	if err != nil {
		return nil, fmt.Errorf("reading feedback: %w", err)
	}
	return items, nil
}

// ResolveFeedback marks feedback id backlogged, actioned or denied at at, with the team's note to the player; a
// ruling may be changed. It returns ErrBadFeedback for another state or a note over 1,000 characters, or
// ErrNoFeedback.
func (a *AdminStore) ResolveFeedback(ctx context.Context, id int64, state, note string, at time.Time) error {
	if state != "backlogged" && state != "actioned" && state != "denied" {
		return ErrBadFeedback
	}
	note = strings.TrimSpace(note)
	if len([]rune(note)) > 1000 {
		return ErrBadFeedback
	}
	tag, err := a.pool.Exec(ctx, "UPDATE feedback SET state = $2, note = $3, resolved_at = $4 WHERE feedback_id = $1", id, state, note, at.UTC())
	if err != nil {
		return fmt.Errorf("ruling on feedback: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNoFeedback
	}
	return nil
}

// DeleteFeedback removes feedback id, with its post if not yet sent. It returns ErrNoFeedback.
func (a *AdminStore) DeleteFeedback(ctx context.Context, id int64) error {
	tag, err := a.pool.Exec(ctx, "DELETE FROM feedback WHERE feedback_id = $1", id)
	if err != nil {
		return fmt.Errorf("deleting feedback: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNoFeedback
	}
	return nil
}

// OwnFeedback is the feedback the account of the session hashing to tokenHash sent, newest first, as Data we keep
// lists it: empty for a session not live at now.
func (s *PlayerStore) OwnFeedback(ctx context.Context, tokenHash []byte, now time.Time) ([]KeptFeedback, error) {
	return keptFeedback(ctx, s.pool, tokenHash, now)
}
