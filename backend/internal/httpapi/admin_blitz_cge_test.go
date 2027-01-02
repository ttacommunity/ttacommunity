package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"testing"

	"ttacommunity/backend/internal/store"
)

func (f *fakeAdmins) BlitzCGEChoices(_ context.Context, slug, edition string) (*int, []store.CGEChoice, error) {
	if slug != "us_open" || edition != "2026" {
		return nil, nil, store.ErrNoBlitzEdition
	}
	return f.cgeLinked, []store.CGEChoice{{Tournament: 6033, Name: "US Open"}, {Tournament: 6084, Name: "Winter Cup"}}, nil
}

func (f *fakeAdmins) LinkBlitzCGE(_ context.Context, slug, edition string, cge *int) error {
	if slug != "us_open" || edition != "2026" {
		return store.ErrNoBlitzEdition
	}
	if f.cgeErr != nil {
		return f.cgeErr
	}
	f.cgeLinked = cge
	f.notes = append(f.notes, fmt.Sprintf("cge %v", cge))
	return nil
}

func TestAnOrganiserLinksAnEditionToCGEThenUnlinksIt(t *testing.T) {
	const site, path = "https://ttac-admin.example", "/v1/admin/blitz/us_open/2026/cge"
	f := discordFixture()
	do := func(method, body string, want int) string {
		t.Helper()
		rec := adminDo(t, f, method, path, site, body)
		if rec.Code != want {
			t.Fatalf("%s %s %s = %d %s, want %d", method, path, body, rec.Code, rec.Body, want)
		}
		return rec.Body.String()
	}
	choices := `[{"cge_tournament": 6033, "name": "US Open"}, {"cge_tournament": 6084, "name": "Winter Cup"}]`
	wantJSON(t, []byte(do(http.MethodGet, "", http.StatusOK)), "choices", choices)
	do(http.MethodPut, `{"cge_tournament": 6033}`, http.StatusNoContent)
	wantJSON(t, []byte(do(http.MethodGet, "", http.StatusOK)), "cge_tournament", "6033")
	do(http.MethodDelete, "", http.StatusNoContent)
	wantJSON(t, []byte(do(http.MethodGet, "", http.StatusOK)), "cge_tournament", "null")
	want := []string{"222222222222222222 blitz.cge us_open/2026", "222222222222222222 blitz.cge.unlink us_open/2026"}
	if !slices.Equal(f.audits, want) {
		t.Errorf("audits = %q, want %q", f.audits, want)
	}
}

func TestALinkToCGEIsRefusedWithItsReason(t *testing.T) {
	tests := []struct {
		name, path, origin, body string
		err                      error
		want                     int
	}{
		{"not one of its choices", "/v1/admin/blitz/us_open/2026/cge", "https://ttac-admin.example", `{"cge_tournament": 7000}`, store.ErrNotACGEChoice, http.StatusConflict},
		{"an edition with a round", "/v1/admin/blitz/us_open/2026/cge", "https://ttac-admin.example", `{"cge_tournament": 6033}`, store.ErrBlitzCGELinkLocked, http.StatusConflict},
		{"no such edition", "/v1/admin/blitz/us_open/2019/cge", "https://ttac-admin.example", `{"cge_tournament": 6033}`, nil, http.StatusNotFound},
		{"a body without the tournament", "/v1/admin/blitz/us_open/2026/cge", "https://ttac-admin.example", `{}`, nil, http.StatusBadRequest},
		{"an id that is not CGE's", "/v1/admin/blitz/us_open/2026/cge", "https://ttac-admin.example", `{"cge_tournament": 0}`, nil, http.StatusBadRequest},
		{"another site", "/v1/admin/blitz/us_open/2026/cge", "https://elsewhere.example", `{"cge_tournament": 6033}`, nil, http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := discordFixture()
			f.cgeErr = tt.err
			if rec := adminDo(t, f, http.MethodPut, tt.path, tt.origin, tt.body); rec.Code != tt.want {
				t.Errorf("PUT %s %s = %d %s, want %d", tt.path, tt.body, rec.Code, rec.Body, tt.want)
			}
			if f.cgeLinked != nil || len(f.audits) > 0 {
				t.Errorf("refused, yet linked %v with audits %q", f.cgeLinked, f.audits)
			}
		})
	}
}
