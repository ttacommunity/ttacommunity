//go:build integration

package store

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ownCatalogue narrows a catalogue to the tournaments b built and the CGE tournaments it numbered or linked.
func ownCatalogue(b built, v CatalogueView) CatalogueView {
	own := CatalogueView{Tournaments: []CatalogueEntry{}, CGE: []CGEEntry{}}
	for _, e := range v.Tournaments {
		if b.plain(e.Slug) != e.Slug {
			own.Tournaments = append(own.Tournaments, e)
		}
	}
	for _, c := range v.CGE {
		if b.plain(c.Tournament) != c.Tournament || (c.ID >= b.num(0) && c.ID < b.num(0)+10_000) {
			own.CGE = append(own.CGE, c)
		}
	}
	return own
}

// withOwnSpans records run's catalogue spans as withSpans does, then keeps only the tournaments b built, as if the run's
// catalogue held nothing else.
func withOwnSpans(t *testing.T, pool *pgxpool.Pool, run int64, b built) {
	t.Helper()
	withSpans(t, pool, run)
	if _, err := pool.Exec(context.Background(), `DELETE FROM catalogue_spans WHERE run_id = $1
		AND series_id NOT IN (SELECT series_id FROM series WHERE slug LIKE '%' || $2)`, run, strings.TrimPrefix(b.n("x"), "x")); err != nil {
		t.Fatalf("keeping run %d's spans of the test's own tournaments: %v", run, err)
	}
}

// ownLines takes b's suffixes back out of lines read back.
func ownLines(b built, lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = b.plain(l)
	}
	return out
}

// podiumLines gives each recent podium as "slug season finished names".
func podiumLines(ps []RecentPodium) []string {
	var got []string
	for _, p := range ps {
		var names []string
		for _, place := range p.Podium {
			names = append(names, place.Name)
		}
		got = append(got, fmt.Sprintf("%s %s %s %s", p.Slug, p.Season, p.Finished.Format(time.DateOnly), strings.Join(names, ",")))
	}
	return got
}

// podiumNames returns the names on each season's podium, in order.
func podiumNames(seasons []CatalogueSeason) [][]string {
	var got [][]string
	for _, s := range seasons {
		var names []string
		for _, p := range s.Podium {
			names = append(names, p.Name)
		}
		got = append(got, names)
	}
	return got
}
