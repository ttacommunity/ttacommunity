// Which of CGE's tournaments a blitz edition takes its players from: the ones it may take, and admin's choice.
package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ErrNotACGEChoice means the CGE tournament is not one the edition can take: its sign-ups were never read, CGE
// finished it, or another of our tournaments has it.
var ErrNotACGEChoice = errors.New("not a CGE tournament the edition can take: read its sign-ups first, and it must be unfinished and not another tournament's")

// ErrBlitzCGELinkLocked means the edition has a round, so the CGE tournament it takes its players from no longer changes.
var ErrBlitzCGELinkLocked = errors.New("the edition has a round: its CGE tournament no longer changes")

// CGEChoice is a CGE tournament an edition can take its players from: CGE's id and its name when its sign-ups were read.
type CGEChoice struct {
	Tournament int
	Name       string
}

// BlitzCGEChoices returns the CGE tournament the edition is linked to (nil for none) and the ones it can take, by name.
func (a *AdminStore) BlitzCGEChoices(ctx context.Context, slug, edition string) (*int, []CGEChoice, error) {
	var linked *int
	var choices []CGEChoice
	err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		id, err := blitzEditionID(ctx, tx, slug, edition)
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT blitz_cge_tournament($1)", id).Scan(&linked); err != nil {
			return fmt.Errorf("reading the edition's CGE tournament: %w", err)
		}
		rows, err := tx.Query(ctx, "SELECT cge_tournament, name FROM blitz_cge_choices($1)", id)
		if err != nil {
			return fmt.Errorf("reading the edition's CGE choices: %w", err)
		}
		choices, err = pgx.CollectRows(rows, pgx.RowToStructByPos[CGEChoice])
		return err
	})
	return linked, choices, err
}

// LinkBlitzCGE links the edition to CGE tournament cge, one of its choices, and no other; nil unlinks it. It returns
// ErrNoBlitzEdition, ErrBlitzCGELinkLocked once the edition has a round, or ErrNotACGEChoice.
func (a *AdminStore) LinkBlitzCGE(ctx context.Context, slug, edition string, cge *int) error {
	return pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		id, err := blitzEditionID(ctx, tx, slug, edition)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "SELECT link_blitz_cge($1, $2)", id, cge)
		var pg *pgconn.PgError
		switch {
		case errors.As(err, &pg) && pg.Code == "55000":
			return ErrBlitzCGELinkLocked
		case errors.As(err, &pg) && pg.Code == "22023":
			return ErrNotACGEChoice
		case err != nil:
			return fmt.Errorf("linking the edition to CGE: %w", err)
		}
		return nil
	})
}
