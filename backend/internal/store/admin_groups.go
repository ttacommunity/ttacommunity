// Groups in admin: a series holding related tournaments and groups, made, renamed and given its members.
package store

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ErrGroupCycle means a series would end up in itself, directly or through its members.
var ErrGroupCycle = errors.New("a tournament cannot be in itself or in one of its own members")

// ErrNotAGroup means a series that is not a group was asked to hold members or be renamed.
var ErrNotAGroup = errors.New("only a group holds other tournaments or is renamed")

// ErrBadGroup means a new group's or tournament's name has no letter, or its description is over 2000 characters.
var ErrBadGroup = errors.New("a name needs a letter, and a description at most 2000 characters")

// Group is a new group: its name, description, kind (league, cup, ladder; series for editions of one event, group
// for a group of groups) and the slugs of its members.
type Group struct {
	Name, Description, Kind string
	Members                 []string
}

// kinds are what a tournament is; groupKinds what only a group can be too.
var kinds, groupKinds = []string{"league", "cup", "ladder"}, []string{"series", "group"}

var notSlug = regexp.MustCompile(`[^a-z0-9]+`)

// groupSlug returns a slug from a name ("The Big Leagues!" gives the_big_leagues), or "" when it has no letter.
func groupSlug(name string) string {
	s := strings.Trim(notSlug.ReplaceAllString(strings.ToLower(name), "_"), "_")
	if s == "" || s[0] < 'a' || s[0] > 'z' {
		return ""
	}
	return s
}

// CreateGroup makes a group holding its members and returns its slug, taken from its name (with _2, _3 … when
// taken). It returns ErrBadGroup, ErrBadKind or ErrNoTournament for a member that does not exist, making nothing.
func (a *AdminStore) CreateGroup(ctx context.Context, g Group) (string, error) {
	g, base, err := checkNewGroup(g)
	if err != nil {
		return "", err
	}
	var slug string
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		var id int64
		var err error
		if slug, id, err = insertSeries(ctx, tx, base, g, true); err != nil {
			return err
		}
		for _, m := range g.Members {
			if err := setParent(ctx, tx, m, &id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrNoTournament) || errors.Is(err, ErrGroupCycle) {
			return "", err
		}
		return "", fmt.Errorf("making group %s: %w", g.Name, err)
	}
	return slug, nil
}

// SetMembers makes members exactly what the group holds: each is put in it, and any other it held taken out to the
// top. It returns ErrNotAGroup, ErrNoTournament or ErrGroupCycle, changing nothing.
func (a *AdminStore) SetMembers(ctx context.Context, group string, members []string) error {
	return pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		var id int64
		var isGroup bool
		if err := tx.QueryRow(ctx, "SELECT series_id, is_group FROM series WHERE slug = $1", group).Scan(&id, &isGroup); errors.Is(err, pgx.ErrNoRows) {
			return ErrNoTournament
		} else if err != nil {
			return fmt.Errorf("setting %s's members: %w", group, err)
		}
		if !isGroup {
			return ErrNotAGroup
		}
		if _, err := tx.Exec(ctx, "UPDATE series SET parent_id = NULL WHERE parent_id = $1 AND NOT slug = ANY($2)", id, members); err != nil {
			return fmt.Errorf("setting %s's members: %w", group, err)
		}
		for _, m := range members {
			if err := setParent(ctx, tx, m, &id); err != nil {
				return err
			}
		}
		return nil
	})
}

// setParent puts the series slug in the group parent, or takes it out of any for nil. It returns ErrNoTournament
// when slug does not exist, ErrNotAGroup when parent is not a group and ErrGroupCycle when it would be in itself.
func setParent(ctx context.Context, tx pgx.Tx, slug string, parent *int64) error {
	tag, err := tx.Exec(ctx, "UPDATE series SET parent_id = $2 WHERE slug = $1", slug, parent)
	if refused := parentRefusal(err); refused != err {
		return refused
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNoTournament
	}
	return nil
}

// checkNewGroup returns a new group with its name and description trimmed, and the slug its name gives; or
// ErrBadGroup for a name with no letter or a description over 2,000 characters, or ErrBadKind for an unknown kind.
func checkNewGroup(g Group) (Group, string, error) {
	g.Name, g.Description = strings.TrimSpace(g.Name), strings.TrimSpace(g.Description)
	base := groupSlug(g.Name)
	if base == "" || utf8.RuneCountInString(g.Description) > 2000 {
		return g, "", ErrBadGroup
	}
	if !slices.Contains(kinds, g.Kind) && !slices.Contains(groupKinds, g.Kind) {
		return g, "", ErrBadKind
	}
	return g, base, nil
}

// freeSlug is base, or base_2, base_3 and so on: the first not taken.
func freeSlug(base string, taken []string) string {
	slug := base
	for n := 2; slices.Contains(taken, slug); n++ {
		slug = base + "_" + strconv.Itoa(n)
	}
	return slug
}

// parentRefusal turns the database's refusal of a parent into ErrGroupCycle (a group inside itself) or ErrNotAGroup
// (a parent that is not a group); any other error is returned as it is.
func parentRefusal(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.ConstraintName == "series_no_cycle" {
		return ErrGroupCycle
	}
	if errors.As(err, &pg) && pg.ConstraintName == "series_parent_group" {
		return ErrNotAGroup
	}
	return err
}

// ErrMoveChangesRatings means a season's games would count in other rankings once moved.
var ErrMoveChangesRatings = errors.New("its games would count differently there: put the tournament in the same rankings, rating the same player counts, or set the season unrated first")

// ErrTournamentNotEmpty means a tournament still has seasons, or a group still holds tournaments.
var ErrTournamentNotEmpty = errors.New("only a tournament with no seasons, or a group holding nothing, is removed")

// ErrCGELinked means a CGE tournament is still linked to the tournament.
var ErrCGELinked = errors.New("a CGE tournament is linked to it: move the seasons holding its games first")

// CreateTournament makes a hidden tournament, which holds seasons, of a tournament's kind (league, cup, ladder), and
// returns its slug, taken from its name as a group's is. It returns ErrBadGroup or ErrBadKind.
func (a *AdminStore) CreateTournament(ctx context.Context, name, kind, description string) (string, error) {
	g, base, err := checkNewGroup(Group{Name: name, Kind: kind, Description: description})
	if err != nil {
		return "", err
	}
	if !slices.Contains(kinds, g.Kind) {
		return "", ErrBadKind
	}
	var slug string
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		var err error
		slug, _, err = insertSeries(ctx, tx, base, g, false)
		return err
	})
	if err != nil {
		return "", fmt.Errorf("making tournament %s: %w", g.Name, err)
	}
	return slug, nil
}

// RemoveTournament removes a tournament with no seasons, or a group holding nothing, with its settings, rankings and
// page text. It returns ErrNoTournament, ErrTournamentNotEmpty, or ErrCGELinked while a CGE tournament is linked to
// it (so CGE's next load would not make it again).
func (a *AdminStore) RemoveTournament(ctx context.Context, slug string) error {
	return pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		var id int64
		var holds, linked bool
		err := tx.QueryRow(ctx, `SELECT s.series_id,
			EXISTS (SELECT 1 FROM tournaments t WHERE t.series_id = s.series_id) OR EXISTS (SELECT 1 FROM series m WHERE m.parent_id = s.series_id),
			EXISTS (SELECT 1 FROM cge_tournaments c WHERE c.series_id = s.series_id)
			FROM series s WHERE s.slug = $1 FOR UPDATE`, slug).Scan(&id, &holds, &linked)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return ErrNoTournament
		case err != nil:
			return fmt.Errorf("removing %s: %w", slug, err)
		case holds:
			return ErrTournamentNotEmpty
		case linked:
			return ErrCGELinked
		}
		for _, table := range []string{"tournament_cards", "tournament_regulations", "tournament_stories"} {
			if _, err := tx.Exec(ctx, "DELETE FROM "+table+" WHERE tournament = $1", slug); err != nil {
				return fmt.Errorf("removing %s's %s: %w", slug, table, err)
			}
		}
		if _, err := tx.Exec(ctx, "DELETE FROM series WHERE series_id = $1", id); err != nil {
			return fmt.Errorf("removing %s: %w", slug, err)
		}
		return nil
	})
}

// insertSeries adds a series named as g, a group or not, under the first slug from base not taken, and returns its
// slug and id.
func insertSeries(ctx context.Context, tx pgx.Tx, base string, g Group, group bool) (string, int64, error) {
	rows, err := tx.Query(ctx, "SELECT slug FROM series WHERE slug = $1 OR slug ~ ('^' || $1 || '_[0-9]+$')", base)
	if err != nil {
		return "", 0, err
	}
	taken, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return "", 0, err
	}
	slug := freeSlug(base, taken)
	var id int64
	err = tx.QueryRow(ctx, `INSERT INTO series (slug, name, original_name, kind, description, is_group)
		VALUES ($1, $2, $2, $3, $4, $5) RETURNING series_id`, slug, g.Name, g.Kind, g.Description, group).Scan(&id)
	return slug, id, err
}
