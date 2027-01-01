// How a player hears of their blitz games: by email, Discord message and their devices, each its own switch on
// their account, and the unsubscribe link an email carries.
package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// BlitzNotifications are an account's switches for its blitz games.
type BlitzNotifications struct {
	Email, Discord, Push bool
}

// BlitzNotificationsChange is a change to them: a nil switch is left as it is.
type BlitzNotificationsChange struct {
	Email, Discord, Push *bool
}

// BlitzNotifications reads account's switches; an account that does not exist is ErrNoSession.
func (s *PlayerStore) BlitzNotifications(ctx context.Context, account int64) (BlitzNotifications, error) {
	var n BlitzNotifications
	err := s.pool.QueryRow(ctx, "SELECT blitz_email, blitz_discord, blitz_push FROM accounts WHERE account_id = $1", account).
		Scan(&n.Email, &n.Discord, &n.Push)
	if errors.Is(err, pgx.ErrNoRows) {
		return n, ErrNoSession
	}
	if err != nil {
		return n, fmt.Errorf("reading blitz notifications: %w", err)
	}
	return n, nil
}

// SetBlitzNotifications changes account's switches by c and returns them as saved; an account that does not exist
// is ErrNoSession.
func (s *PlayerStore) SetBlitzNotifications(ctx context.Context, account int64, c BlitzNotificationsChange) (BlitzNotifications, error) {
	var n BlitzNotifications
	err := s.pool.QueryRow(ctx, `
		UPDATE accounts SET blitz_email = coalesce($2, blitz_email), blitz_discord = coalesce($3, blitz_discord),
		    blitz_push = coalesce($4, blitz_push)
		WHERE account_id = $1 RETURNING blitz_email, blitz_discord, blitz_push`, account, c.Email, c.Discord, c.Push).
		Scan(&n.Email, &n.Discord, &n.Push)
	if errors.Is(err, pgx.ErrNoRows) {
		return n, ErrNoSession
	}
	if err != nil {
		return n, fmt.Errorf("saving blitz notifications: %w", err)
	}
	return n, nil
}

// UnsubscribeBlitzEmails turns off the blitz emails of the account an email's unsubscribe token belongs to, and
// reports whether one does; a token that is not one is false.
func (s *PlayerStore) UnsubscribeBlitzEmails(ctx context.Context, token string) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, "SELECT blitz_unsubscribe($1::uuid)", token).Scan(&ok)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "22P02" {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("unsubscribing from blitz emails: %w", err)
	}
	return ok, nil
}
