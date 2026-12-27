package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"ttacommunity/backend/internal/store"
)

func (f *fakeAdmins) Inbox(_ context.Context) ([]store.InboxItem, error) {
	f.inboxAsked = true
	return f.inbox, nil
}

func TestTheInboxIsAdminsAndOrganisersAndNoOneElses(t *testing.T) {
	waiting := []store.InboxItem{{Kind: "pulse_pact_reports", Count: 2}}
	tests := []struct {
		name, who string
		want      int
		items     []AdminInboxItem
	}{
		{"an admin", "111111111111111111", http.StatusOK, []AdminInboxItem{{Kind: AdminInboxItemKindPulsePactReports, Count: 2}}},
		{"an organiser", "222222222222222222", http.StatusOK, []AdminInboxItem{{Kind: AdminInboxItemKindPulsePactReports, Count: 2}}},
		{"someone not in admin", "333333333333333333", http.StatusForbidden, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeAdmins{inbox: waiting}
			rec := adminDoAs(t, f, tt.who, http.MethodGet, "/v1/admin/inbox", "", "")
			if rec.Code != tt.want {
				t.Fatalf("GET /v1/admin/inbox as %s = %d %s, want %d", tt.name, rec.Code, rec.Body, tt.want)
			}
			if tt.want != http.StatusOK {
				if f.inboxAsked {
					t.Errorf("a refused request still read the inbox")
				}
				return
			}
			var got AdminInbox
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("decoding %s: %v", rec.Body, err)
			}
			if !slices.Equal(got.Items, tt.items) {
				t.Errorf("items = %+v, want %+v", got.Items, tt.items)
			}
			if rec.Header().Get("Cache-Control") != "no-store" {
				t.Errorf("Cache-Control = %q, want no-store", rec.Header().Get("Cache-Control"))
			}
		})
	}
}

func TestAnEmptyInboxIsAnEmptyListNotNull(t *testing.T) {
	rec := adminDoAs(t, &fakeAdmins{}, "111111111111111111", http.MethodGet, "/v1/admin/inbox", "", "")
	if rec.Code != http.StatusOK || rec.Body.String() != "{\"items\":[]}\n" {
		t.Errorf("GET /v1/admin/inbox with nothing open = %d %q, want 200 {\"items\":[]}", rec.Code, rec.Body)
	}
}
