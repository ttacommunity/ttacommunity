package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"ttacommunity/backend/internal/store"
)

// anUnsubscribeToken is the one token the fake knows.
const anUnsubscribeToken = "00000000-0000-4000-8000-000000000001"

func (f *fakeSignIns) BlitzNotifications(context.Context, int64) (store.BlitzNotifications, error) {
	return f.blitzNotify, nil
}

func (f *fakeSignIns) SetBlitzNotifications(_ context.Context, _ int64, c store.BlitzNotificationsChange) (store.BlitzNotifications, error) {
	for _, s := range []struct {
		to   *bool
		from *bool
	}{{&f.blitzNotify.Email, c.Email}, {&f.blitzNotify.Discord, c.Discord}, {&f.blitzNotify.Push, c.Push}} {
		if s.from != nil {
			*s.to = *s.from
		}
	}
	return f.blitzNotify, nil
}

func (f *fakeSignIns) UnsubscribeBlitzEmails(_ context.Context, token string) (bool, error) {
	if token != anUnsubscribeToken {
		return false, nil
	}
	f.unsubscribed++
	return true, nil
}

func TestAPlayerChangesHowTheyHearOfTheirBlitzGames(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       int
		saved      store.BlitzNotifications
	}{
		{"email off, devices on", `{"email":false,"push":true}`, http.StatusOK, store.BlitzNotifications{Push: true}},
		{"Discord alone", `{"discord":true}`, http.StatusOK, store.BlitzNotifications{Email: true, Discord: true}},
		{"nothing to change", `{}`, http.StatusBadRequest, store.BlitzNotifications{Email: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeSignIns()
			f.blitzNotify = store.BlitzNotifications{Email: true}
			rec := playerDo(t, f, http.MethodPatch, "/v1/me/blitz/notifications", siteOrigin, tc.body, sessionFor(f, "token", store.Account{ID: 7}))
			if rec.Code != tc.want {
				t.Fatalf("PATCH %s = %d %s, want %d", tc.body, rec.Code, rec.Body, tc.want)
			}
			if f.blitzNotify != tc.saved {
				t.Errorf("saved %+v, want %+v", f.blitzNotify, tc.saved)
			}
		})
	}
}

func TestAPlayerReadsHowTheyHearOfTheirBlitzGames(t *testing.T) {
	f := newFakeSignIns()
	f.blitzNotify = store.BlitzNotifications{Email: true, Push: true}
	rec := playerDo(t, f, http.MethodGet, "/v1/me/blitz/notifications", siteOrigin, "", sessionFor(f, "token", store.Account{ID: 7}))
	var got BlitzNotifications
	if err := json.Unmarshal(rec.Body.Bytes(), &got); rec.Code != http.StatusOK || err != nil {
		t.Fatalf("GET = %d %s, want 200", rec.Code, rec.Body)
	}
	if got != (BlitzNotifications{Email: true, Push: true}) {
		t.Errorf("GET = %+v, want email and devices", got)
	}
}

func TestBlitzNotificationsNeedASignIn(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPatch} {
		f := newFakeSignIns()
		if rec := playerDo(t, f, method, "/v1/me/blitz/notifications", siteOrigin, `{"email":false}`); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s signed out = %d, want 401", method, rec.Code)
		}
	}
}

func TestAnEmailsLinkStopsBlitzEmails(t *testing.T) {
	for _, tc := range []struct {
		name, origin, body string
		want, stopped      int
	}{
		{"its token, from the site", siteOrigin, `{"token":"` + anUnsubscribeToken + `"}`, http.StatusNoContent, 1},
		{"a token nobody has", siteOrigin, `{"token":"00000000-0000-4000-8000-000000000009"}`, http.StatusNotFound, 0},
		{"no token", siteOrigin, `{}`, http.StatusBadRequest, 0},
		{"its token, from another site", "https://elsewhere.test", `{"token":"` + anUnsubscribeToken + `"}`, http.StatusForbidden, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeSignIns()
			rec := playerDo(t, f, http.MethodPost, "/v1/auth/email/unsubscribe", tc.origin, tc.body)
			if rec.Code != tc.want || f.unsubscribed != tc.stopped {
				t.Errorf("POST %s = %d %s, %d stopped, want %d, %d", tc.body, rec.Code, rec.Body, f.unsubscribed, tc.want, tc.stopped)
			}
		})
	}
}

func TestAMailAppsUnsubscribeButtonStopsBlitzEmails(t *testing.T) {
	for _, tc := range []struct {
		name, method, token string
		want, stopped       int
	}{
		{"its token, posted with no Origin", http.MethodPost, anUnsubscribeToken, http.StatusOK, 1},
		{"a token nobody has", http.MethodPost, "00000000-0000-4000-8000-000000000009", http.StatusNotFound, 0},
		{"its token, opened by a link scanner", http.MethodGet, anUnsubscribeToken, http.StatusMethodNotAllowed, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeSignIns()
			rec := playerDo(t, f, tc.method, "/v1/auth/unsubscribe/"+tc.token, "", "List-Unsubscribe=One-Click")
			if rec.Code != tc.want || f.unsubscribed != tc.stopped {
				t.Errorf("%s = %d %s, %d stopped, want %d, %d", tc.method, rec.Code, rec.Body, f.unsubscribed, tc.want, tc.stopped)
			}
		})
	}
}
