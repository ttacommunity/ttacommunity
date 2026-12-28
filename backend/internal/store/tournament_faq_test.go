//go:build integration

package store

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// faqSlug is a unique section slug for the test, as the slug rule allows.
func faqSlug(b built, name string) string { return "faq-" + strings.ReplaceAll(b.n(name), "_", "-") }

// addSection adds a FAQ section, failing the test on an error.
func addSection(t *testing.T, a *AdminStore, slug, title string) {
	t.Helper()
	if err := a.AddFAQSection(context.Background(), FAQSection{Slug: slug, Title: title, Body: "Text of " + title}); err != nil {
		t.Fatalf("AddFAQSection(%q): %v", slug, err)
	}
}

// sectionSlugs returns the slugs of the sections the site reads, in their order.
func sectionSlugs(t *testing.T, r *RatingsReader) []string {
	t.Helper()
	faq, err := r.TournamentFAQ(context.Background())
	if err != nil {
		t.Fatalf("TournamentFAQ: %v", err)
	}
	var got []string
	for _, s := range faq.Sections {
		got = append(got, s.Slug)
	}
	return got
}

func TestFAQSectionsComeInAdminsOrderANewOneAtTheBottom(t *testing.T) {
	pool := alone(t) // set_faq_order orders every section of the table
	a, r := NewAdminStore(asAdminLogin(t, pool)), NewRatingsReader(asReader(t, pool))
	addSection(t, a, "swiss", "Swiss rounds")
	addSection(t, a, "byes", "Byes")
	addSection(t, a, "sportsmanship", "Sportsmanship")
	if got, want := sectionSlugs(t, r), []string{"swiss", "byes", "sportsmanship"}; !slices.Equal(got, want) {
		t.Errorf("as added = %q, want %q", got, want)
	}
	if err := a.SetFAQOrder(context.Background(), []string{"sportsmanship", "swiss", "byes"}); err != nil {
		t.Fatalf("SetFAQOrder: %v", err)
	}
	addSection(t, a, "no-shows", "No-shows")
	if got, want := sectionSlugs(t, r), []string{"sportsmanship", "swiss", "byes", "no-shows"}; !slices.Equal(got, want) {
		t.Errorf("after the order and a new section = %q, want %q", got, want)
	}
}

func TestSetFAQOrderRefusesAnOrderThatIsNotEverySectionOnce(t *testing.T) {
	pool := alone(t) // set_faq_order orders every section of the table
	a := NewAdminStore(asAdminLogin(t, pool))
	addSection(t, a, "swiss", "Swiss rounds")
	addSection(t, a, "byes", "Byes")
	for _, tt := range []struct {
		name  string
		slugs []string
	}{
		{"none at all", nil},
		{"one missing", []string{"byes"}},
		{"one twice", []string{"byes", "byes"}},
		{"one unknown", []string{"byes", "ladders"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if err := a.SetFAQOrder(context.Background(), tt.slugs); !errors.Is(err, ErrNotEverySection) {
				t.Errorf("SetFAQOrder(%q) = %v, want ErrNotEverySection", tt.slugs, err)
			}
		})
	}
}

func TestAFAQSectionBreakingARuleIsRefusedWithTheRule(t *testing.T) {
	pool := shared(t)
	b := build(pool, "faq")
	a := NewAdminStore(asAdminLogin(t, pool))
	slug := faqSlug(b, "taken")
	addSection(t, a, slug, "Taken")
	long := strings.Repeat("x", 20001)
	for _, tt := range []struct {
		name string
		s    FAQSection
		want error
	}{
		{"a slug in capitals", FAQSection{Slug: "Swiss", Title: "Swiss", Body: "x"}, BadFAQError{Rule: faqRules["tournament_faq_slug_check"]}},
		{"no title", FAQSection{Slug: faqSlug(b, "untitled"), Title: " ", Body: "x"}, BadFAQError{Rule: faqRules["tournament_faq_title_check"]}},
		{"no text", FAQSection{Slug: faqSlug(b, "empty"), Title: "Empty", Body: " \n "}, BadFAQError{Rule: faqRules["tournament_faq_body_check"]}},
		{"text too long", FAQSection{Slug: faqSlug(b, "long"), Title: "Long", Body: long}, BadFAQError{Rule: faqRules["tournament_faq_body_check"]}},
		{"a slug taken", FAQSection{Slug: slug, Title: "Again", Body: "x"}, ErrFAQSlugTaken},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if err := a.AddFAQSection(context.Background(), tt.s); !errors.Is(err, tt.want) {
				t.Errorf("AddFAQSection(%s) = %v, want %v", tt.name, err, tt.want)
			}
		})
	}
}

func TestAFAQSectionIsChangedAndRemovedByItsSlug(t *testing.T) {
	pool := shared(t)
	b := build(pool, "faq")
	a := NewAdminStore(asAdminLogin(t, pool))
	ctx := context.Background()
	slug := faqSlug(b, "rounds")
	addSection(t, a, slug, "Rounds")
	if err := a.SetFAQSection(ctx, FAQSection{Slug: slug, Title: "  Swiss rounds ", Body: "Paired by points."}); err != nil {
		t.Fatalf("SetFAQSection: %v", err)
	}
	got, err := a.AdminFAQSections(ctx)
	if err != nil {
		t.Fatalf("AdminFAQSections: %v", err)
	}
	i := slices.IndexFunc(got, func(s FAQSection) bool { return s.Slug == slug })
	if i < 0 || got[i].Title != "Swiss rounds" || got[i].Body != "Paired by points." {
		t.Errorf("after SetFAQSection, sections = %+v, want %s titled \"Swiss rounds\"", got, slug)
	}
	if err := a.RemoveFAQSection(ctx, slug); err != nil {
		t.Fatalf("RemoveFAQSection: %v", err)
	}
	for _, tt := range []struct {
		name string
		do   func() error
	}{
		{"changed", func() error { return a.SetFAQSection(ctx, FAQSection{Slug: slug, Title: "x", Body: "x"}) }},
		{"removed", func() error { return a.RemoveFAQSection(ctx, slug) }},
	} {
		t.Run(tt.name+" once gone", func(t *testing.T) {
			if err := tt.do(); !errors.Is(err, ErrNoFAQSection) {
				t.Errorf("%s a removed section = %v, want ErrNoFAQSection", tt.name, err)
			}
		})
	}
}

func TestTheFAQListsTheCardsTournamentsInTheSitesOrderWithTheirRegulations(t *testing.T) {
	pool := shared(t)
	b := build(pool, "faq")
	ctx := context.Background()
	a, r := NewAdminStore(asAdminLogin(t, pool)), NewRatingsReader(asReader(t, pool))
	addCard(t, pool, b.n("slams"), b.n("Slams"), "", true)
	addCard(t, pool, b.n("open"), b.n("Open"), b.n("slams"), false)
	addCard(t, pool, b.n("cup"), b.n("Cup"), b.n("slams"), false)
	addCard(t, pool, b.n("hidden"), b.n("Hidden"), b.n("slams"), false)
	setShown(t, pool, b.n("hidden"), false)
	addCard(t, pool, b.n("league"), b.n("League"), "", false)
	exec(t, pool, "showing the cards", "UPDATE series SET card_shown = true WHERE slug = ANY($1)", []string{b.n("slams"), b.n("league")})
	if err := a.SetCardOrder(ctx, b.n("slams"), []string{b.n("cup"), b.n("open")}); err != nil {
		t.Fatalf("SetCardOrder: %v", err)
	}
	if err := a.SetRegulations(ctx, b.n("cup"), "- Swiss rounds"); err != nil {
		t.Fatalf("SetRegulations: %v", err)
	}

	faq, err := r.TournamentFAQ(ctx)
	if err != nil {
		t.Fatalf("TournamentFAQ: %v", err)
	}
	var got []string
	regulations := map[string]string{}
	for _, x := range faq.Tournaments {
		if b.plain(x.Slug) != x.Slug {
			got = append(got, b.plain(x.Slug))
			regulations[b.plain(x.Slug)] = x.Regulations
		}
	}
	if want := []string{"cup", "open"}; !slices.Equal(got[:min(2, len(got))], want) || !slices.Contains(got, "league") || slices.Contains(got, "hidden") {
		t.Errorf("tournaments = %q, want the shown ones, cup then open together, and league", got)
	}
	if regulations["cup"] != "- Swiss rounds" || regulations["open"] != "" {
		t.Errorf("regulations = %q, want cup's text and none for open", regulations)
	}
}

func TestAFAQTournamentCarriesItsLastGameInTheSitesRunAndCGEsNewestDescription(t *testing.T) {
	pool := alone(t) // it sets the site's current run
	ctx := context.Background()
	r := NewRatingsReader(asReader(t, pool))
	addCard(t, pool, "open", "Open", "", false)
	addCard(t, pool, "cup", "Cup", "", false)
	exec(t, pool, "showing the cards", "UPDATE series SET card_shown = true WHERE slug IN ('open', 'cup')")
	older, current := publishedRun(t, pool), publishedRun(t, pool)
	exec(t, pool, "recording the runs' spans", `
		INSERT INTO catalogue_spans (run_id, series_id, games, players, first_game, last_game)
		SELECT x.run, s.series_id, 1, 2, DATE '2023-01-01', x.last FROM series s
		JOIN (VALUES ($1::bigint, DATE '2025-03-01'), ($2::bigint, DATE '2024-05-08')) AS x(run, last) ON s.slug = 'open'`, older, current)
	makeCurrent(t, pool, current)
	day := func(d string) *time.Time { v, _ := time.Parse(time.DateOnly, d); return &v }
	addCGETournaments(t, pool,
		cgeTournament{ID: 900001, Name: "Open 2023", Status: "finished", Started: day("2023-02-01"), Description: "Old rules.", Tournament: "open"},
		cgeTournament{ID: 900002, Name: "Open 2024", Status: "finished", Started: day("2024-02-01"), Description: "New rules.", Tournament: "open"})

	faq, err := r.TournamentFAQ(ctx)
	if err != nil {
		t.Fatalf("TournamentFAQ: %v", err)
	}
	got := map[string]FAQTournament{}
	for _, x := range faq.Tournaments {
		got[x.Slug] = x
	}
	if last := got["open"].LastGame; last == nil || last.Format(time.DateOnly) != "2024-05-08" {
		t.Errorf("open's last game = %v, want 2024-05-08, the current run's", last)
	}
	if got["cup"].LastGame != nil {
		t.Errorf("cup's last game = %v, want none: it has no games", got["cup"].LastGame)
	}
	if c := got["open"].CGE; c == nil || c.CGETournament != 900002 || c.Name != "Open 2024" || c.Description != "New rules." {
		t.Errorf("open's CGE description = %+v, want Open 2024's", c)
	}
	if got["cup"].CGE != nil {
		t.Errorf("cup's CGE description = %+v, want none", got["cup"].CGE)
	}
}
