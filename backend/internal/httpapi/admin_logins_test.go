package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"ttacommunity/backend/internal/store"
)

// The fake's accounts: account 1 is linked by match to ann, by Discord and email; accounts 2 and 4 are not linked.
// Account 99 does not exist.
func (f *fakeAdmins) Accounts(context.Context) ([]store.AccountRow, error) {
	ann := int64(3)
	at := time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)
	return []store.AccountRow{
		{ID: 2, Logins: []store.AccountLogin{{Provider: "discord", Username: "player_two", SignedInAt: at}}, SignedInAt: at},
		{ID: 1, Logins: []store.AccountLogin{{Provider: "discord", Username: "player_one", DisplayName: "Player One", SignedInAt: at},
			{Provider: "email", Username: "player@example.test", Email: "player@example.test", SignedInAt: at.Add(time.Hour)}},
			MemberID: &ann, Member: "ann", LinkedHow: "match", SignedInAt: at.Add(time.Hour), AutoLink: true},
		{ID: 4, Logins: []store.AccountLogin{{Provider: "email", Username: "four@example.test", SignedInAt: at}}, SignedInAt: at},
	}, nil
}

func (f *fakeAdmins) UnlinkAccount(_ context.Context, account int64) error {
	if account != 1 {
		return store.ErrNoAccount
	}
	f.notes = append(f.notes, "unlink 1")
	return nil
}

func (f *fakeAdmins) RemoveAccount(_ context.Context, account int64) error {
	if account != 1 && account != 2 {
		return store.ErrNoAccount
	}
	f.notes = append(f.notes, fmt.Sprint("remove ", account))
	return nil
}

func TestAdminListsAccountsWithTheirWaysIn(t *testing.T) {
	rec := adminDo(t, &fakeAdmins{}, http.MethodGet, "/v1/admin/accounts", "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET accounts = %d %s", rec.Code, rec.Body)
	}
	wantJSON(t, rec.Body.Bytes(), "1.logins.0.provider", `"discord"`)
	wantJSON(t, rec.Body.Bytes(), "1.logins.1.provider", `"email"`)
	wantJSON(t, rec.Body.Bytes(), "1.logins.1.username", `"player@example.test"`)
	wantJSON(t, rec.Body.Bytes(), "1.logins.1.email", `"player@example.test"`)
	wantJSON(t, rec.Body.Bytes(), "0.linked_how", `null`)
	wantJSON(t, rec.Body.Bytes(), "1.member", `"ann"`)
	wantJSON(t, rec.Body.Bytes(), "1.linked_how", `"match"`)
	wantJSON(t, rec.Body.Bytes(), "0.signed_in_at", `"2026-10-18T12:00:00Z"`)
	wantJSON(t, rec.Body.Bytes(), "1.logins.1.signed_in_at", `"2026-10-18T13:00:00Z"`)
	wantJSON(t, rec.Body.Bytes(), "1.auto_link", `true`)
	wantJSON(t, rec.Body.Bytes(), "2.auto_link", `false`)
}

func TestUnlinkingAnAccount(t *testing.T) {
	tests := []struct {
		name, method, path, body string
		want                     int
		wantNote                 string
	}{
		{"unlinked", http.MethodDelete, "/v1/admin/accounts/1/member", "", http.StatusNoContent, "unlink 1"},
		{"unlinking an account that is not there", http.MethodDelete, "/v1/admin/accounts/99/member", "", http.StatusNotFound, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeAdmins{}
			rec := adminDo(t, f, tt.method, tt.path, "https://ttac-admin.example", tt.body)
			if rec.Code != tt.want {
				t.Errorf("%s %s = %d %s, want %d", tt.method, tt.path, rec.Code, rec.Body, tt.want)
			}
			if got := strings.Join(f.notes, "|"); got != tt.wantNote {
				t.Errorf("changes = %q, want %q", got, tt.wantNote)
			}
			if wantAudit := tt.wantNote != ""; (len(f.audits) == 1) != wantAudit {
				t.Errorf("audits = %q, want one %v", f.audits, wantAudit)
			}
		})
	}
}

func TestOnlyAnAdminRemovesAnAccount(t *testing.T) {
	f := &fakeAdmins{}
	if rec := adminDoAs(t, f, "222222222222222222", http.MethodDelete, "/v1/admin/accounts/1", "https://ttac-admin.example", ""); rec.Code != http.StatusForbidden {
		t.Errorf("an organiser removing an account = %d, want 403", rec.Code)
	}
	if rec := adminDoAs(t, f, "111111111111111111", http.MethodDelete, "/v1/admin/accounts/1", "https://ttac-admin.example", ""); rec.Code != http.StatusNoContent {
		t.Errorf("an admin removing an account = %d %s, want 204", rec.Code, rec.Body)
	}
	if rec := adminDoAs(t, f, "111111111111111111", http.MethodDelete, "/v1/admin/accounts/99", "https://ttac-admin.example", ""); rec.Code != http.StatusNotFound {
		t.Errorf("removing an account that is not there = %d, want 404", rec.Code)
	}
	if got := strings.Join(f.notes, "|"); got != "remove 1" {
		t.Errorf("changes = %q, want only the admin's removal", got)
	}
	if len(f.audits) != 1 || f.audits[0] != "111111111111111111 account.remove 1" {
		t.Errorf("audits = %q, want the admin's removal", f.audits)
	}
}
