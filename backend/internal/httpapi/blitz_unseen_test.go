package httpapi

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"ttacommunity/backend/internal/store"
)

func TestAPlayersMenuCountsTheirUnseenBlitzNoticesUntilTheySeeTheirGame(t *testing.T) {
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	signIns := newFakeSignIns()
	signIns.sessions[string(hashToken("live-session"))] = store.Account{ID: 3, Provider: "cge", Username: "ann", Member: &store.LinkedMember{Name: "Ann"}}
	signIns.unseenBlitz = store.UnseenBlitz{Count: 2, Slug: "cup", Edition: "2027"}
	mux := NewMux(&fakeRatings{}, nil, signIns, nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler), &recordedRequests{}, func() time.Time { return now })
	send := func(method, path, origin string, signedIn bool) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, nil)
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if signedIn {
			req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "live-session"})
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	me := send(http.MethodGet, "/v1/me", "", true)
	if me.Code != http.StatusOK {
		t.Fatalf("GET /v1/me = %d %s, want 200", me.Code, me.Body)
	}
	wantJSON(t, me.Body.Bytes(), "unseen_blitz", `{"count": 2, "tournament": "cup", "edition": "2027"}`)

	for _, tt := range []struct {
		name     string
		origin   string
		signedIn bool
		want     int
	}{
		{"signed out", siteOrigin, false, http.StatusUnauthorized},
		{"from another site", "https://evil.example", true, http.StatusForbidden},
		{"from the site", siteOrigin, true, http.StatusNoContent},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := send(http.MethodPost, "/v1/me/blitz/seen", tt.origin, tt.signedIn); got.Code != tt.want {
				t.Errorf("POST /v1/me/blitz/seen = %d %s, want %d", got.Code, got.Body, tt.want)
			}
		})
	}
	want := "blitz_seen:" + string(hashToken("live-session"))
	if n := len(slices.DeleteFunc(slices.Clone(signIns.notes), func(s string) bool { return s != want })); n != 1 {
		t.Errorf("notes = %q, want one blitz_seen for the session", signIns.notes)
	}
}
