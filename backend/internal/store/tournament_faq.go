// The tournaments FAQ: its own sections, written and ordered in admin, and the tournaments the site shows in its
// cards, each with its format and regulations.
package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// FAQSection is one of the FAQ's own sections: its slug (its address on the page), title and markdown text.
type FAQSection struct {
	Slug, Title, Body string
}

// FAQTournament is a tournament the site shows in its cards: its group's name ("" for none) and its format and
// regulations as admin wrote them, "" for none.
type FAQTournament struct {
	Slug, Name, Group, Regulations string
	// LastGame is its last game in the site's current run; nil for none.
	LastGame *time.Time
	// CGE is its newest edition's description on CGE, for when admin wrote no regulations; nil for none.
	CGE *EditionRules
}

// TournamentFAQ is the FAQ as the site shows it: the sections in admin's order, then the tournaments in the
// cards' order.
type TournamentFAQ struct {
	Sections    []FAQSection
	Tournaments []FAQTournament
}

// ErrNoFAQSection means no FAQ section has that slug.
var ErrNoFAQSection = errors.New("no such FAQ section")

// ErrFAQSlugTaken means another FAQ section has that slug.
var ErrFAQSlugTaken = errors.New("another FAQ section has that address")

// ErrNotEverySection refuses a FAQ order that does not name every section once.
var ErrNotEverySection = errors.New("the order names every FAQ section, once")

// BadFAQError is a section breaking one of the table's rules, as an admin is told of it.
type BadFAQError struct{ Rule string }

func (e BadFAQError) Error() string { return e.Rule }

// faqRules are the table's checks, by constraint name, as an admin is told of them.
var faqRules = map[string]string{
	"tournament_faq_slug_check":  "a section's address is lower-case letters and digits, in words joined by -, at most 40 characters",
	"tournament_faq_title_check": "a section's title is 1 to 100 characters",
	"tournament_faq_body_check":  "a section's text is 1 to 20,000 characters",
}

// faqRule turns a check or unique violation into the error an admin is told.
func faqRule(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		if msg, ok := faqRules[pg.ConstraintName]; ok && pg.Code == "23514" {
			return BadFAQError{Rule: msg}
		}
		if pg.Code == "23505" {
			return ErrFAQSlugTaken
		}
	}
	return err
}

// cardTournaments lists, in the order of the site's cards, every shown tournament reached from the top-level cards
// admin has turned on, through the groups holding shown tournaments.
const cardTournaments = `WITH RECURSIVE shown AS (SELECT t.series_id FROM series t WHERE NOT t.is_group AND ` + shownSeries + `),
		` + groupsHoldingShown + `,
		tree AS (
			SELECT s.series_id, s.is_group, ARRAY[s.card_place] AS path FROM series s
			WHERE s.parent_id IS NULL AND s.card_shown
				AND (s.series_id IN (SELECT series_id FROM shown) OR s.series_id IN (SELECT series_id FROM up))
			UNION ALL
			SELECT c.series_id, c.is_group, tree.path || c.card_place FROM series c JOIN tree ON c.parent_id = tree.series_id
			WHERE c.series_id IN (SELECT series_id FROM shown) OR c.series_id IN (SELECT series_id FROM up))
		SELECT s.slug, s.name, coalesce(p.name, ''), coalesce(r.text, ''),
		       (SELECT sp.last_game FROM catalogue_spans sp
		        WHERE sp.run_id = (SELECT cr.run_id FROM current_run cr JOIN rankings k USING (ranking_id) WHERE k.slug = 'community')
		          AND sp.series_id = s.series_id AND sp.tournament_id IS NULL AND sp.stage_id IS NULL),
		       e.cge_tournament, e.name, e.description
		FROM tree JOIN series s USING (series_id) LEFT JOIN series p ON p.series_id = s.parent_id
		LEFT JOIN tournament_regulations r ON r.tournament = s.slug
		LEFT JOIN LATERAL (SELECT c.cge_tournament, c.name, c.description FROM cge_tournaments c
		                   WHERE c.series_id = s.series_id AND c.description <> ''
		                   ORDER BY coalesce(c.started, c.created, c.finished) DESC NULLS LAST, c.cge_tournament DESC LIMIT 1) e ON true
		WHERE NOT tree.is_group ORDER BY tree.path, s.name, s.slug`

// TournamentFAQ returns the FAQ's sections and the tournaments in the site's cards.
func (s *RatingsReader) TournamentFAQ(ctx context.Context) (TournamentFAQ, error) {
	var faq TournamentFAQ
	err := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead}, func(tx pgx.Tx) error {
		var err error
		if faq.Sections, err = faqSections(ctx, tx); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, cardTournaments)
		if err != nil {
			return err
		}
		faq.Tournaments, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (FAQTournament, error) {
			var x FAQTournament
			var id *int
			var name, description *string
			if err := r.Scan(&x.Slug, &x.Name, &x.Group, &x.Regulations, &x.LastGame, &id, &name, &description); err != nil {
				return x, err
			}
			if id != nil {
				x.CGE = &EditionRules{CGETournament: *id, Name: *name, Description: *description}
			}
			return x, nil
		})
		return err
	})
	if err != nil {
		return TournamentFAQ{}, fmt.Errorf("reading the tournaments FAQ: %w", err)
	}
	return faq, nil
}

// faqSections returns every section in admin's order.
func faqSections(ctx context.Context, q pgx.Tx) ([]FAQSection, error) {
	rows, err := q.Query(ctx, "SELECT slug, title, body FROM tournament_faq_sections ORDER BY place, section_id")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[FAQSection])
}

// AdminFAQSections returns every section in admin's order.
func (a *AdminStore) AdminFAQSections(ctx context.Context) ([]FAQSection, error) {
	var out []FAQSection
	err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		var err error
		out, err = faqSections(ctx, tx)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("reading the FAQ sections: %w", err)
	}
	return out, nil
}

// cleanSection trims a section's slug, title and text.
func cleanSection(f FAQSection) FAQSection {
	return FAQSection{Slug: strings.TrimSpace(f.Slug), Title: strings.TrimSpace(f.Title), Body: strings.TrimSpace(f.Body)}
}

// AddFAQSection adds a section at the bottom, or returns a BadFAQError or ErrFAQSlugTaken.
func (a *AdminStore) AddFAQSection(ctx context.Context, f FAQSection) error {
	f = cleanSection(f)
	if _, err := a.pool.Exec(ctx, "INSERT INTO tournament_faq_sections (slug, title, body) VALUES ($1, $2, $3)", f.Slug, f.Title, f.Body); err != nil {
		return fmt.Errorf("adding a FAQ section: %w", faqRule(err))
	}
	return nil
}

// SetFAQSection changes the title and text of the section f.Slug, or returns ErrNoFAQSection or a BadFAQError.
func (a *AdminStore) SetFAQSection(ctx context.Context, f FAQSection) error {
	f = cleanSection(f)
	tag, err := a.pool.Exec(ctx, "UPDATE tournament_faq_sections SET title = $2, body = $3 WHERE slug = $1", f.Slug, f.Title, f.Body)
	if err != nil {
		return fmt.Errorf("changing a FAQ section: %w", faqRule(err))
	}
	if tag.RowsAffected() == 0 {
		return ErrNoFAQSection
	}
	return nil
}

// RemoveFAQSection removes a section, or returns ErrNoFAQSection.
func (a *AdminStore) RemoveFAQSection(ctx context.Context, slug string) error {
	tag, err := a.pool.Exec(ctx, "DELETE FROM tournament_faq_sections WHERE slug = $1", slug)
	if err != nil {
		return fmt.Errorf("removing a FAQ section: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNoFAQSection
	}
	return nil
}

// SetFAQOrder puts the sections in the order of slugs, or returns ErrNotEverySection.
func (a *AdminStore) SetFAQOrder(ctx context.Context, slugs []string) error {
	var outcome string
	if err := a.pool.QueryRow(ctx, "SELECT set_faq_order($1)", slugs).Scan(&outcome); err != nil {
		return fmt.Errorf("ordering the FAQ sections: %w", err)
	}
	if outcome != "ok" {
		return ErrNotEverySection
	}
	return nil
}
