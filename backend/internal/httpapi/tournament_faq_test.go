package httpapi

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"ttacommunity/backend/internal/store"
)

var faqLastGame = time.Date(2024, 5, 8, 0, 0, 0, 0, time.UTC)

func (f *fakeRatings) TournamentFAQ(context.Context) (store.TournamentFAQ, error) {
	return store.TournamentFAQ{
		Sections: []store.FAQSection{{Slug: "swiss", Title: "Swiss rounds", Body: "Paired by points."}},
		Tournaments: []store.FAQTournament{
			{Slug: "open", Name: "Open", Group: "Slams", Regulations: "- Five rounds", LastGame: &faqLastGame,
				CGE: &store.EditionRules{CGETournament: 4753, Name: "Open 2024", Description: "Swiss."}},
			{Slug: "cup", Name: "Cup"},
		},
	}, nil
}

func (f *fakeAdmins) AdminFAQSections(context.Context) ([]store.FAQSection, error) {
	return []store.FAQSection{{Slug: "swiss", Title: "Swiss rounds", Body: "Paired by points."}}, nil
}

func (f *fakeAdmins) AddFAQSection(_ context.Context, s store.FAQSection) error {
	switch {
	case s.Title == "":
		return store.BadFAQError{Rule: "a section's title is 1 to 100 characters"}
	case s.Slug == "swiss":
		return store.ErrFAQSlugTaken
	}
	f.notes = append(f.notes, "add faq "+s.Slug+" "+s.Title)
	return nil
}

func (f *fakeAdmins) SetFAQSection(_ context.Context, s store.FAQSection) error {
	if s.Slug != "swiss" {
		return store.ErrNoFAQSection
	}
	f.notes = append(f.notes, "set faq "+s.Slug+" "+s.Title)
	return nil
}

func (f *fakeAdmins) RemoveFAQSection(_ context.Context, slug string) error {
	if slug != "swiss" {
		return store.ErrNoFAQSection
	}
	f.notes = append(f.notes, "remove faq "+slug)
	return nil
}

func (f *fakeAdmins) SetFAQOrder(_ context.Context, slugs []string) error {
	if len(slugs) != 2 {
		return store.ErrNotEverySection
	}
	f.notes = append(f.notes, "order faq "+strings.Join(slugs, ","))
	return nil
}

func TestEveryoneReadsTheTournamentFAQ(t *testing.T) {
	rec, _ := serve(t, &fakeRatings{}, "/v1/tournament-faq")
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != cacheCurrent {
		t.Fatalf("GET /v1/tournament-faq = %d %q %s", rec.Code, rec.Header().Get("Cache-Control"), rec.Body)
	}
	wantJSON(t, rec.Body.Bytes(), "sections.0", `{"slug": "swiss", "title": "Swiss rounds", "body": "Paired by points."}`)
	wantJSON(t, rec.Body.Bytes(), "tournaments.0", `{"slug": "open", "name": "Open", "group": "Slams", "regulations": "- Five rounds",
		"last_game": "2024-05-08", "cge_rules": {"cge_tournament": 4753, "name": "Open 2024", "description": "Swiss.", "url": "https://account.czechgames.com/tournaments/detail/4753"}}`)
	wantJSON(t, rec.Body.Bytes(), "tournaments.1", `{"slug": "cup", "name": "Cup", "group": "", "regulations": ""}`)
}

func TestAnAdminWritesTheTournamentFAQ(t *testing.T) {
	const site, owner = "https://ttac-admin.example", "111111111111111111"
	f := &fakeAdmins{}
	if rec := adminDoAs(t, f, owner, http.MethodGet, "/v1/admin/tournament-faq", "", ""); rec.Code != http.StatusOK {
		t.Fatalf("GET = %d %s, want 200", rec.Code, rec.Body)
	} else {
		wantJSON(t, rec.Body.Bytes(), "0", `{"slug": "swiss", "title": "Swiss rounds"}`)
	}
	for _, step := range []struct {
		method, path, body string
		want               int
	}{
		{http.MethodPost, "/v1/admin/tournament-faq", `{"slug": "byes", "title": "Byes", "body": "A bye scores a win."}`, http.StatusCreated},
		{http.MethodPut, "/v1/admin/tournament-faq/swiss", `{"title": "Pairing", "body": "By points."}`, http.StatusNoContent},
		{http.MethodPut, "/v1/admin/tournament-faq-order", `{"sections": ["byes", "swiss"]}`, http.StatusNoContent},
		{http.MethodDelete, "/v1/admin/tournament-faq/swiss", "", http.StatusNoContent},
	} {
		if rec := adminDoAs(t, f, owner, step.method, step.path, site, step.body); rec.Code != step.want {
			t.Errorf("%s %s = %d %s, want %d", step.method, step.path, rec.Code, rec.Body, step.want)
		}
	}
	if want := "add faq byes Byes|set faq swiss Pairing|order faq byes,swiss|remove faq swiss"; strings.Join(f.notes, "|") != want {
		t.Errorf("changes = %q, want %q", f.notes, want)
	}
	want := []string{"tournament_faq.add byes", "tournament_faq.change swiss", "tournament_faq.order ", "tournament_faq.remove swiss"}
	if len(f.audits) != len(want) {
		t.Fatalf("audits = %q, want %q", f.audits, want)
	}
	for i, w := range want {
		if f.audits[i] != owner+" "+w {
			t.Errorf("audit %d = %q, want %q", i, f.audits[i], owner+" "+w)
		}
	}
}

func TestTournamentFAQChangesAreRefusedWhenTheyShouldBe(t *testing.T) {
	const site, owner, org = "https://ttac-admin.example", "111111111111111111", "222222222222222222"
	section := `{"slug": "byes", "title": "Byes", "body": "x"}`
	for _, tt := range []struct {
		name, who, method, path, origin, body string
		want                                  int
	}{
		{"an organiser lists", org, http.MethodGet, "/v1/admin/tournament-faq", "", "", http.StatusForbidden},
		{"an organiser adds", org, http.MethodPost, "/v1/admin/tournament-faq", site, section, http.StatusForbidden},
		{"an organiser orders", org, http.MethodPut, "/v1/admin/tournament-faq-order", site, `{"sections": ["a", "b"]}`, http.StatusForbidden},
		{"an organiser removes", org, http.MethodDelete, "/v1/admin/tournament-faq/swiss", site, "", http.StatusForbidden},
		{"another site", owner, http.MethodPost, "/v1/admin/tournament-faq", "https://evil.example", section, http.StatusForbidden},
		{"a rule broken", owner, http.MethodPost, "/v1/admin/tournament-faq", site, strings.Replace(section, `"Byes"`, `""`, 1), http.StatusBadRequest},
		{"an address taken", owner, http.MethodPost, "/v1/admin/tournament-faq", site, strings.Replace(section, `"byes"`, `"swiss"`, 1), http.StatusConflict},
		{"no such section changed", owner, http.MethodPut, "/v1/admin/tournament-faq/ladders", site, `{"title": "x", "body": "x"}`, http.StatusNotFound},
		{"no such section removed", owner, http.MethodDelete, "/v1/admin/tournament-faq/ladders", site, "", http.StatusNotFound},
		{"an order missing a section", owner, http.MethodPut, "/v1/admin/tournament-faq-order", site, `{"sections": ["swiss"]}`, http.StatusBadRequest},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeAdmins{}
			if rec := adminDoAs(t, f, tt.who, tt.method, tt.path, tt.origin, tt.body); rec.Code != tt.want {
				t.Errorf("%s %s = %d %s, want %d", tt.method, tt.path, rec.Code, rec.Body, tt.want)
			}
			if len(f.notes) != 0 || len(f.audits) != 0 {
				t.Errorf("changes %q, audits %q; want none", f.notes, f.audits)
			}
		})
	}
}
