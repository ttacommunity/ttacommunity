// Admin's order of the tournament cards: the lists the site shows (All tournaments and each group's page), and
// writing one list's order.
package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// ErrNotInList refuses an order naming a card that is not in its list, or naming one twice.
var ErrNotInList = errors.New("each card must be in the list, once")

// CardList is one list of cards the site shows, in its order: Group "" is All tournaments, else a group's page.
type CardList struct {
	Group, Name string
	Cards       []OrderedCard
}

// OrderedCard is one card of a list: a tournament, or a group of them.
type OrderedCard struct {
	Slug, Name string
	IsGroup    bool
}

// groupsHoldingShown lists, as up(series_id), every group holding a shown tournament at any depth: the groups the
// site shows.
const groupsHoldingShown = `up AS (
			SELECT t.parent_id AS series_id FROM series t WHERE NOT t.is_group AND t.parent_id IS NOT NULL AND ` + shownSeries + `
			UNION
			SELECT g.parent_id FROM series g JOIN up USING (series_id) WHERE g.parent_id IS NOT NULL)`

// CardLists returns All tournaments' list, of the top-level cards admin has turned on, then each shown group's,
// by name: each with the cards the site shows there, in their order.
func (a *AdminStore) CardLists(ctx context.Context) ([]CardList, error) {
	rows, err := a.pool.Query(ctx, `
		WITH RECURSIVE `+groupsHoldingShown+`,
		cards AS (
			SELECT t.series_id, t.parent_id, t.slug, t.name, false AS is_group, t.card_shown, t.card_place
			FROM series t WHERE NOT t.is_group AND `+shownSeries+`
			UNION ALL
			SELECT g.series_id, g.parent_id, g.slug, g.name, true, g.card_shown, g.card_place FROM series g JOIN up USING (series_id))
		SELECT coalesce(p.slug, ''), coalesce(p.name, ''), c.slug, c.name, c.is_group
		FROM cards c LEFT JOIN series p ON p.series_id = c.parent_id
		WHERE c.parent_id IS NOT NULL OR c.card_shown
		ORDER BY p.series_id IS NOT NULL, p.name, p.slug, c.card_place, c.name, c.slug`)
	if err != nil {
		return nil, fmt.Errorf("listing the cards: %w", err)
	}
	type row struct {
		Group, GroupName string
		Card             OrderedCard
	}
	got, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var x row
		return x, r.Scan(&x.Group, &x.GroupName, &x.Card.Slug, &x.Card.Name, &x.Card.IsGroup)
	})
	if err != nil {
		return nil, fmt.Errorf("listing the cards: %w", err)
	}
	lists := []CardList{{Group: "", Cards: []OrderedCard{}}}
	for _, x := range got {
		if last := &lists[len(lists)-1]; last.Group == x.Group {
			last.Cards = append(last.Cards, x.Card)
			continue
		}
		lists = append(lists, CardList{Group: x.Group, Name: x.GroupName, Cards: []OrderedCard{x.Card}})
	}
	return lists, nil
}

// SetCardOrder puts cards, the slugs of cards directly in group ("" for the top level), in that order, among the
// places they hold: ErrNoTournament when group is no group, ErrNotInList when a card is not in it or comes twice.
func (a *AdminStore) SetCardOrder(ctx context.Context, group string, cards []string) error {
	var answer string
	if err := a.pool.QueryRow(ctx, "SELECT set_card_order($1, $2)", group, cards).Scan(&answer); err != nil {
		return fmt.Errorf("ordering the cards: %w", err)
	}
	switch answer {
	case "ok":
		return nil
	case "no-group":
		return ErrNoTournament
	case "not-in-list":
		return ErrNotInList
	}
	return fmt.Errorf("ordering the cards: unexpected answer %q", answer)
}
