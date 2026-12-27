//go:build integration

package store

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// addCard adds a shown tournament, or a group when group is set, named name under parent ("" for the top level).
func addCard(t *testing.T, pool *pgxpool.Pool, slug, name, parent string, group bool) {
	t.Helper()
	exec(t, pool, "adding a card", `INSERT INTO series (slug, name, is_group, kind, visible, parent_id)
		VALUES ($1, $2, $3, CASE WHEN $3 THEN 'group' ELSE 'cup' END, NOT $3, (SELECT series_id FROM series WHERE slug = NULLIF($4, '')))`,
		slug, name, group, parent)
}

// listOf returns the cards of group's list, by slug made plain, in order; nil when admin has no such list.
func listOf(t *testing.T, a *AdminStore, b built, group string) []string {
	t.Helper()
	lists, err := a.CardLists(context.Background())
	if err != nil {
		t.Fatalf("CardLists: %v", err)
	}
	var got []string
	for _, l := range lists {
		if l.Group == group {
			for _, c := range l.Cards {
				got = append(got, b.plain(c.Slug))
			}
		}
	}
	return got
}

func TestACardGoesToTheBottomOfItsList(t *testing.T) {
	pool := shared(t)
	b := build(pool, "cards")
	a := NewAdminStore(asAdminLogin(t, pool))
	addCard(t, pool, b.n("cups"), b.n("Cups"), "", true)
	addCard(t, pool, b.n("zebra"), b.n("Zebra Open"), b.n("cups"), false)
	addCard(t, pool, b.n("apple"), b.n("Apple Cup"), b.n("cups"), false)
	addCard(t, pool, b.n("stray"), b.n("Aardvark Cup"), "", false)

	steps := []struct {
		name, add, move, to string
		want                []string
	}{
		{"made in turn", "", "", "", []string{"zebra", "apple"}},
		{"a new group", "minis", "", "", []string{"zebra", "apple", "minis"}},
		{"a tournament moved in", "", "stray", "cups", []string{"zebra", "apple", "minis", "stray"}},
		{"moved out and back", "", "zebra", "", []string{"apple", "minis", "stray"}},
		{"back", "", "zebra", "cups", []string{"apple", "minis", "stray", "zebra"}},
		{"put where it already is", "", "apple", "cups", []string{"apple", "minis", "stray", "zebra"}},
	}
	for _, st := range steps {
		if st.add != "" {
			addCard(t, pool, b.n(st.add), b.n("Minis"), b.n("cups"), true)
			addCard(t, pool, b.n("mini_one"), b.n("Mini One"), b.n(st.add), false)
		}
		if st.move != "" {
			moveInto(t, pool, b.n(st.move), map[bool]string{true: "", false: b.n(st.to)}[st.to == ""])
		}
		if got := listOf(t, a, b, b.n("cups")); !slices.Equal(got, st.want) {
			t.Errorf("%s: cups = %q, want %q", st.name, got, st.want)
		}
	}
}

func TestSetCardOrderOrdersAListAndLeavesUnlistedCardsInPlace(t *testing.T) {
	pool := shared(t)
	b := build(pool, "cards")
	ctx := context.Background()
	a := NewAdminStore(asAdminLogin(t, pool))
	addCard(t, pool, b.n("cups"), b.n("Cups"), "", true)
	for _, s := range []string{"one", "hidden", "two", "three"} {
		addCard(t, pool, b.n(s), b.n(s), b.n("cups"), false)
	}
	setShown(t, pool, b.n("hidden"), false)

	if err := a.SetCardOrder(ctx, b.n("cups"), []string{b.n("three"), b.n("one"), b.n("two")}); err != nil {
		t.Fatalf("SetCardOrder: %v", err)
	}
	if got, want := listOf(t, a, b, b.n("cups")), []string{"three", "one", "two"}; !slices.Equal(got, want) {
		t.Errorf("cups = %q, want %q", got, want)
	}
	places := map[string]int{}
	rows, err := pool.Query(ctx, "SELECT slug, card_place FROM series WHERE slug = ANY($1)", []string{b.n("three"), b.n("hidden"), b.n("one")})
	if err != nil {
		t.Fatalf("reading places: %v", err)
	}
	for rows.Next() {
		var slug string
		var p int
		if err := rows.Scan(&slug, &p); err != nil {
			t.Fatalf("reading places: %v", err)
		}
		places[b.plain(slug)] = p
	}
	if !(places["three"] < places["hidden"] && places["hidden"] < places["one"]) {
		t.Errorf("places %v, want the hidden card still second of four, between three and one", places)
	}
}

func TestSetCardOrderRefusesAnotherList(t *testing.T) {
	tests := []struct {
		name, group string
		cards       []string
		want        error
	}{
		{"no such group", "no_such", []string{"one", "two"}, ErrNoTournament},
		{"a tournament for a group", "one", []string{"one", "two"}, ErrNoTournament},
		{"a card of another list", "cups", []string{"two", "one", "other"}, ErrNotInList},
		{"a card twice", "cups", []string{"two", "one", "two"}, ErrNotInList},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool := shared(t)
			b := build(pool, "cards")
			a := NewAdminStore(asAdminLogin(t, pool))
			addCard(t, pool, b.n("cups"), b.n("Cups"), "", true)
			addCard(t, pool, b.n("one"), b.n("One"), b.n("cups"), false)
			addCard(t, pool, b.n("two"), b.n("Two"), b.n("cups"), false)
			addCard(t, pool, b.n("other"), b.n("Other"), "", false)
			var slugs []string
			for _, c := range tt.cards {
				slugs = append(slugs, b.n(c))
			}

			if err := a.SetCardOrder(context.Background(), b.n(tt.group), slugs); !errors.Is(err, tt.want) {
				t.Errorf("SetCardOrder(%s, %q) = %v, want %v", tt.group, tt.cards, err, tt.want)
			}
			if got, want := listOf(t, a, b, b.n("cups")), []string{"one", "two"}; !slices.Equal(got, want) {
				t.Errorf("cups = %q, want %q unchanged", got, want)
			}
		})
	}
}

func TestCardListsAreTheSitesLists(t *testing.T) {
	pool := alone(t) // the front page's list is every top-level card
	b := build(pool, "cards")
	ctx := context.Background()
	a := NewAdminStore(asAdminLogin(t, pool))
	addCard(t, pool, "carded", "Carded Open", "", false)
	addCard(t, pool, "no_card", "No Card Open", "", false)
	addCard(t, pool, "hidden", "Hidden Open", "", false)
	addCard(t, pool, "cups", "Cups", "", true)
	addCard(t, pool, "empty", "Empty", "", true)
	addCard(t, pool, "in_cups", "In Cups", "cups", false)
	addCard(t, pool, "hidden_in_cups", "Hidden In Cups", "cups", false)
	addCard(t, pool, "minis", "Minis", "cups", true)
	addCard(t, pool, "mini", "Mini", "minis", false)
	addCard(t, pool, "unseen", "Unseen", "cups", true)
	addCard(t, pool, "unseen_mini", "Unseen Mini", "unseen", false)
	exec(t, pool, "turning cards on", "UPDATE series SET card_shown = true WHERE slug IN ('carded', 'hidden', 'cups', 'empty')")
	for _, s := range []string{"hidden", "hidden_in_cups", "unseen_mini"} {
		setShown(t, pool, s, false)
	}

	lists, err := a.CardLists(ctx)
	if err != nil {
		t.Fatalf("CardLists: %v", err)
	}
	var got []string
	for _, l := range lists {
		got = append(got, l.Group+":")
		for _, c := range l.Cards {
			got = append(got, c.Slug)
		}
	}
	if want := []string{":", "carded", "cups", "cups:", "in_cups", "minis", "minis:", "mini"}; !slices.Equal(got, want) {
		t.Errorf("lists = %q, want %q", got, want)
	}

	if err := a.SetCardOrder(ctx, "", []string{"cups", "carded"}); err != nil {
		t.Fatalf("SetCardOrder at the top level: %v", err)
	}
	if got, want := listOf(t, a, b, ""), []string{"cups", "carded"}; !slices.Equal(got, want) {
		t.Errorf("the front page = %q, want %q", got, want)
	}
}

func TestCataloguePlacesEachCard(t *testing.T) {
	pool := shared(t)
	run := publishedRun(t, pool)
	b := build(pool, "cards")
	ctx := context.Background()
	addSeries(t, pool, b.n("worlds"), b.n("wimbledon"))
	addGroup(t, pool, b.n("cups"), b.n("Cups"), "")
	addGroup(t, pool, b.n("minis"), b.n("Minis"), "")
	moveInto(t, pool, b.n("worlds"), b.n("cups"))
	moveInto(t, pool, b.n("wimbledon"), b.n("minis"))
	moveInto(t, pool, b.n("minis"), b.n("cups"))
	withOwnSpans(t, pool, run, b)

	view, err := NewRatingsReader(asReader(t, pool)).Catalogue(ctx, run)
	if err != nil {
		t.Fatalf("Catalogue: %v", err)
	}
	places := map[string]int{}
	for _, e := range ownCatalogue(b, view).Tournaments {
		places[b.plain(e.Slug)] = e.Place
	}
	for _, g := range view.Groups {
		places[b.plain(g.Slug)] = g.Place
	}
	if places["worlds"] >= places["minis"] {
		t.Errorf("places in cups: worlds %d, minis %d; want worlds, put there first, above", places["worlds"], places["minis"])
	}
}
