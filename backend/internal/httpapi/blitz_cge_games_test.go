package httpapi

import (
	"net/http"
	"strings"
	"testing"

	"ttacommunity/backend/internal/store"
)

func TestAPlayerSaysTheyAreReady(t *testing.T) {
	tests := []struct {
		name     string
		starting bool
		want     string
	}{
		{"waiting for the opponent", false, `false`},
		{"both ready", true, `true`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeSignIns()
			f.readyStarts = tt.starting
			cookie := sessionFor(f, "token", member(1008, "bob"))
			rec := playerDo(t, f, http.MethodPost, "/v1/me/blitz/us_open/2026/matches/21/ready", siteOrigin, "", cookie)
			if rec.Code != http.StatusOK {
				t.Fatalf("POST ready = %d %s, want 200", rec.Code, rec.Body)
			}
			wantJSON(t, rec.Body.Bytes(), "starting", tt.want)
			if got, want := strings.Join(f.notes, "|"), "ready us_open 2026 21 by bob"; got != want {
				t.Errorf("what reached the store = %q, want %q", got, want)
			}
		})
	}
}

func TestReadyIsRefusedWithTheStatusItNeeds(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want int
	}{
		{"an ended session", store.ErrNoSession, http.StatusUnauthorized},
		{"someone else's match", store.ErrNotYourMatch, http.StatusForbidden},
		{"no such match", store.ErrNoBlitzMatch, http.StatusNotFound},
		{"games not made on CGE", store.ErrNoBlitzCGEGames, http.StatusConflict},
		{"already starting", store.ErrBlitzGameStarted, http.StatusConflict},
		{"the match is decided", store.ErrBlitzGameNotNeeded, http.StatusConflict},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeSignIns()
			f.reportErr = tt.err
			cookie := sessionFor(f, "token", member(1008, "bob"))
			if rec := playerDo(t, f, http.MethodPost, "/v1/me/blitz/us_open/2026/matches/21/ready", siteOrigin, "", cookie); rec.Code != tt.want {
				t.Errorf("POST ready = %d %s, want %d", rec.Code, rec.Body, tt.want)
			}
		})
	}
}

func TestReadyFromAnotherSiteNeverReachesTheStore(t *testing.T) {
	f := newFakeSignIns()
	cookie := sessionFor(f, "token", member(1008, "bob"))
	if rec := playerDo(t, f, http.MethodPost, "/v1/me/blitz/us_open/2026/matches/21/ready", "https://evil.example", "", cookie); rec.Code != http.StatusForbidden {
		t.Errorf("POST ready from another site = %d, want 403", rec.Code)
	}
	if len(f.notes) != 0 {
		t.Errorf("a refused ready reached the store: %q", f.notes)
	}
}

func TestAnOrganiserSetsHowGamesAreMadeOnCGE(t *testing.T) {
	const site, org = "https://ttac-admin.example", "222222222222222222"
	f := &fakeAdmins{}
	fourEntered(f)
	body := `{"speed": "liveBlitz", "card_set": "mix", "rules": "digital", "reserve_seconds": null, "ready_minutes": 5}`
	if rec := adminDoAs(t, f, org, http.MethodPut, "/v1/admin/blitz/us_open/2026/games", site, body); rec.Code != http.StatusNoContent {
		t.Fatalf("PUT games = %d %s, want 204", rec.Code, rec.Body)
	}
	if want := `games "liveBlitz" mix digital <nil> 5`; strings.Join(f.notes, "|") != want {
		t.Errorf("changes = %q, want %q", f.notes, want)
	}
	if len(f.audits) != 1 || f.audits[0] != org+" blitz.games us_open/2026" {
		t.Errorf("audits = %q, want the games set", f.audits)
	}
	rec := adminDoAs(t, f, org, http.MethodGet, "/v1/admin/blitz/us_open/2026", site, "")
	wantJSON(t, rec.Body.Bytes(), "games", body)
}

func TestSettingTheGamesIsRefusedWhenItShouldBe(t *testing.T) {
	const site, org = "https://ttac-admin.example", "222222222222222222"
	good := `{"speed": null, "card_set": "mix", "rules": "digital", "reserve_seconds": null, "ready_minutes": 5}`
	tests := []struct {
		name, path, origin, body string
		want                     int
	}{
		{"settings the database refuses", "/v1/admin/blitz/us_open/2026/games", site, `{"speed": null, "card_set": "mix", "rules": "digital", "reserve_seconds": null, "ready_minutes": 0}`, http.StatusBadRequest},
		{"no settings", "/v1/admin/blitz/us_open/2026/games", site, ``, http.StatusBadRequest},
		{"an unknown edition", "/v1/admin/blitz/us_open/2027/games", site, good, http.StatusNotFound},
		{"from another site", "/v1/admin/blitz/us_open/2026/games", "https://evil.example", good, http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeAdmins{}
			fourEntered(f)
			if rec := adminDoAs(t, f, org, http.MethodPut, tt.path, tt.origin, tt.body); rec.Code != tt.want {
				t.Errorf("PUT %s %s = %d %s, want %d", tt.path, tt.body, rec.Code, rec.Body, tt.want)
			}
			if len(f.notes)+len(f.audits) != 0 {
				t.Errorf("a refused change still changed something: %q %q", f.notes, f.audits)
			}
		})
	}
}
