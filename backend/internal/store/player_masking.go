// Masking players with a deleted or banned CGE account: their names hidden, or shown as DeletedPlayer. An account
// is deleted when the extract says so, or when CGE's API told us the player deleted it.
package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// DeletedPlayer is what a player whose CGE accounts are deleted or banned is masked as.
const DeletedPlayer = "Deleted player"

// hiddenPlayer is true when the player whose id is in column has any deleted or banned CGE account.
func hiddenPlayer(column string) string {
	return `(EXISTS (SELECT 1 FROM player_accounts pa WHERE pa.player_id = ` + column + ` AND (pa.deleted OR pa.banned))
	OR EXISTS (SELECT 1 FROM cge_ids ci WHERE ci.player_id = ` + column + ` AND ci.deleted_at IS NOT NULL))`
}

// notHiddenPlayer excludes players who have any deleted or banned CGE account.
var notHiddenPlayer = `NOT ` + hiddenPlayer("p.player_id")

// shownPlayer is the name of the players row aliased p as a public answer gives it: DeletedPlayer for a player
// with a deleted or banned CGE account, NULL where the row is missing.
func shownPlayer(p string) string {
	return `CASE WHEN ` + hiddenPlayer(p+".player_id") + ` THEN '` + DeletedPlayer + `' ELSE ` + p + `.name END`
}

// cgeOrganiser is the name of CGE tournament c's organiser: the name held, else that of their account a.
const cgeOrganiser = `coalesce(nullif(c.organiser, ''), a.name, '')`

// organiserHidden is true when the player of a CGE tournament's organiser account a has a deleted or banned
// CGE account.
var organiserHidden = hiddenPlayer("a.player_id")

// seasonCGEOrganiser is the organiser, as name gives it from c and a, of season se's latest CGE tournament, or ”.
func seasonCGEOrganiser(name string) string {
	return `coalesce((SELECT ` + name + ` FROM cge_tournaments c LEFT JOIN player_accounts a ON a.cge_user = c.organiser_user
	WHERE c.tournament_id = se.tournament_id ORDER BY c.cge_tournament DESC LIMIT 1), '')`
}

// hiddenName is true when the name in column is, ignoring case, a player with any deleted or banned CGE account.
func hiddenName(column string) string {
	return `EXISTS (SELECT 1 FROM players hp WHERE lower(hp.name) = lower(` + column + `) AND ` + hiddenPlayer("hp.player_id") + `)`
}

// HiddenNames returns the subset of names whose players, matched ignoring case, have a deleted or banned
// CGE account: the names a public answer shows as DeletedPlayer or leaves out.
func (r *RatingsReader) HiddenNames(ctx context.Context, names []string) (map[string]bool, error) {
	if len(names) == 0 {
		return nil, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT DISTINCT n FROM unnest($1::text[]) n WHERE `+hiddenName("n"), names)
	if err != nil {
		return nil, fmt.Errorf("checking hidden players: %w", err)
	}
	hidden, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("checking hidden players: %w", err)
	}
	return nameSet(hidden), nil
}

// maskNames replaces each of names whose player has a deleted or banned CGE account with DeletedPlayer.
func (r *RatingsReader) maskNames(ctx context.Context, names []*string) error {
	hidden, err := r.HiddenNames(ctx, distinctNames(names))
	if err != nil {
		return err
	}
	mask(names, hidden)
	return nil
}

// maskMatchSeats replaces the names of seats whose players are deleted or banned with DeletedPlayer.
func (r *RatingsReader) maskMatchSeats(ctx context.Context, matches []PlayerMatch) error {
	var names []*string
	for i := range matches {
		for j := range matches[i].Seats {
			names = append(names, &matches[i].Seats[j].Name)
		}
	}
	return r.maskNames(ctx, names)
}

// nameSet holds each name, or is nil for none.
func nameSet(names []string) map[string]bool {
	if len(names) == 0 {
		return nil
	}
	set := make(map[string]bool, len(names))
	for _, n := range names {
		set[n] = true
	}
	return set
}

// distinctNames is each name names point at, once, in order.
func distinctNames(names []*string) []string {
	var list []string
	seen := map[string]bool{}
	for _, n := range names {
		if !seen[*n] {
			seen[*n] = true
			list = append(list, *n)
		}
	}
	return list
}

// mask replaces each name that is hidden with DeletedPlayer.
func mask(names []*string, hidden map[string]bool) {
	for _, n := range names {
		if hidden[*n] {
			*n = DeletedPlayer
		}
	}
}
