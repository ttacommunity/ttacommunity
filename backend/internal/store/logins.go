// Admin's side of player sign-in: the accounts with their ways in, and unlinking or removing an account. The
// player's side is in players.go.
package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// AccountRow is an account as admin lists it: its ways in, the member it is linked to and how, and when it last
// signed in.
type AccountRow struct {
	ID         int64
	Logins     []AccountLogin
	MemberID   *int64
	Member     string
	LinkedHow  string
	SignedInAt time.Time
	// AutoLink is off once an admin unlinked it: it is not linked by a recorded name or email again.
	AutoLink bool
}

// AccountLogin is a way into an account as admin sees it, with the address we may write to through it, if any.
type AccountLogin struct {
	Provider    string    `json:"provider"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
	Email       string    `json:"email"`
	SignedInAt  time.Time `json:"signed_in_at"`
}

// ErrNoAccount means no account has that id.
var ErrNoAccount = errors.New("no such account")

// ErrNoLogin means the account has no way in of that kind.
var ErrNoLogin = errors.New("no such way in")

// ErrMemberHasAccount means another account is linked to the member.
var ErrMemberHasAccount = errors.New("the member is linked to another account")

// Accounts lists every account by its first way in's username.
func (a *AdminStore) Accounts(ctx context.Context) ([]AccountRow, error) {
	rows, err := a.pool.Query(ctx, `
		SELECT a.account_id, w.logins, w.signed_in_at, a.member_id, coalesce(m.tta_name, ''),
			coalesce(a.linked_how, ''), a.auto_link
		FROM accounts a
		JOIN LATERAL (SELECT json_agg(json_build_object('provider', provider, 'username', username, 'display_name', display_name,
		                                                'email', CASE provider WHEN 'email' THEN subject ELSE email END,
		                                                'signed_in_at', signed_in_at) ORDER BY provider) AS logins,
		                     max(signed_in_at) AS signed_in_at, min(lower(username)) AS first_name
		              FROM logins WHERE account_id = a.account_id) w ON true
		LEFT JOIN members m ON m.member_id = a.member_id
		WHERE w.logins IS NOT NULL
		ORDER BY w.first_name, a.account_id`)
	if err != nil {
		return nil, fmt.Errorf("listing accounts: %w", err)
	}
	got, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (AccountRow, error) {
		var l AccountRow
		return l, row.Scan(&l.ID, &l.Logins, &l.SignedInAt, &l.MemberID, &l.Member, &l.LinkedHow, &l.AutoLink)
	})
	if err != nil {
		return nil, fmt.Errorf("listing accounts: %w", err)
	}
	return got, nil
}

// UnlinkAccount takes an account's member away, keeping its ways in, and stops it being linked by a recorded name
// or email again. It returns ErrNoAccount.
func (a *AdminStore) UnlinkAccount(ctx context.Context, account int64) error {
	tag, err := a.pool.Exec(ctx, `
		UPDATE accounts SET member_id = NULL, linked_how = NULL, linked_at = NULL, auto_link = false WHERE account_id = $1`, account)
	if err != nil {
		return fmt.Errorf("unlinking an account: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNoAccount
	}
	return nil
}

// RemoveAccount deletes an account with its ways in, sessions and links. It returns ErrNoAccount.
func (a *AdminStore) RemoveAccount(ctx context.Context, account int64) error {
	tag, err := a.pool.Exec(ctx, "DELETE FROM accounts WHERE account_id = $1", account)
	if err != nil {
		return fmt.Errorf("removing an account: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNoAccount
	}
	return nil
}
