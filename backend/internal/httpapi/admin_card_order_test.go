package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

func TestAdminListsTheCardLists(t *testing.T) {
	rec := adminDo(t, &fakeAdmins{}, http.MethodGet, "/v1/admin/card-order", "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET = %d %s, want 200", rec.Code, rec.Body)
	}
	wantJSON(t, rec.Body.Bytes(), "1.group", `"cups"`)
	wantJSON(t, rec.Body.Bytes(), "1.cards.0.is_group", `true`)
}

func TestAdminOrdersAListOfCards(t *testing.T) {
	const site, org = "https://ttac-admin.example", "222222222222222222"
	f := &fakeAdmins{}
	rec := adminDo(t, f, http.MethodPut, "/v1/admin/card-order", site, `{"group": "cups", "cards": ["worlds", "wimbledon"]}`)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("PUT = %d %s, want 204", rec.Code, rec.Body)
	}
	if got, want := strings.Join(f.notes, "|"), "card order cups [worlds wimbledon]"; got != want {
		t.Errorf("changes = %q, want %q", got, want)
	}
	if got, want := strings.Join(f.audits, "|"), org+" tournament.card_order cups"; got != want {
		t.Errorf("audits = %q, want %q", got, want)
	}
}

func TestAdminRefusesACardOrderItCannotSave(t *testing.T) {
	tests := []struct {
		name, origin, body string
		want               int
	}{
		{"no such group", "https://ttac-admin.example", `{"group": "no_such", "cards": ["worlds"]}`, http.StatusNotFound},
		{"a card of another list", "https://ttac-admin.example", `{"group": "cups", "cards": ["no_such"]}`, http.StatusBadRequest},
		{"another site", "https://evil.example", `{"group": "cups", "cards": ["worlds"]}`, http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeAdmins{}
			if rec := adminDo(t, f, http.MethodPut, "/v1/admin/card-order", tt.origin, tt.body); rec.Code != tt.want {
				t.Errorf("PUT %s = %d %s, want %d", tt.body, rec.Code, rec.Body, tt.want)
			}
			if len(f.notes)+len(f.audits) != 0 {
				t.Errorf("changes %q, audits %q; want none", f.notes, f.audits)
			}
		})
	}
}
