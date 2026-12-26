package httpapi

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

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
		{"not linked", store.ErrNotLinked, http.StatusForbidden},
		{"banned", store.ErrMemberBanned, http.StatusForbidden},
		{"someone else's match", store.ErrNotYourMatch, http.StatusForbidden},
		{"a bye", store.ErrBlitzBye, http.StatusConflict},
		{"no such edition", store.ErrNoBlitzEdition, http.StatusNotFound},
		{"no such match", store.ErrNoBlitzMatch, http.StatusNotFound},
		{"the next round paired", store.ErrBlitzRoundClosed, http.StatusConflict},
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

func (f *fakeRatings) BlitzCGEGame(context.Context, int64, time.Time) (*store.BlitzCGEGame, error) {
	return f.cgeGame, nil
}

func TestAPlayerSeesTheirMatchsGameOnCGEFromTheirSide(t *testing.T) {
	annUntil, starts := time.Date(2026, 10, 13, 20, 5, 0, 0, time.UTC), time.Date(2026, 10, 13, 20, 6, 0, 0, time.UTC)
	tests := []struct {
		name    string
		account store.Account
		edition *store.BlitzEdition
		game    *store.BlitzCGEGame
		want    map[string]string
	}{
		{"nobody ready yet", member(1008, "bob"), reportsEdition(nil), nil, map[string]string{"match.cge": `{"game": null}`}},
		{"the opponent ready", member(1008, "bob"), reportsEdition(nil), &store.BlitzCGEGame{Number: 1, State: "ready", ReadyUntilA: &annUntil}, map[string]string{
			"match.cge.game.my_ready_until": `null`, "match.cge.game.their_ready_until": `"2026-10-13T20:05:00Z"`}},
		{"their own ready", member(1007, "Ann"), reportsEdition(nil), &store.BlitzCGEGame{Number: 1, State: "ready", ReadyUntilA: &annUntil}, map[string]string{
			"match.cge.game.my_ready_until": `"2026-10-13T20:05:00Z"`, "match.cge.game.their_ready_until": `null`}},
		{"counting down", member(1008, "bob"), reportsEdition(nil), &store.BlitzCGEGame{Number: 1, State: "counting", StartsAt: &starts}, map[string]string{
			"match.cge.game.state": `"counting"`, "match.cge.game.starts_at": `"2026-10-13T20:06:00Z"`, "match.cge.game.first": `null`}},
		{"running, they go first", member(1008, "bob"), reportsEdition(nil), &store.BlitzCGEGame{Number: 1, State: "running", First: "b", Age: "II"}, map[string]string{
			"match.cge.game": `{"number": 1, "state": "running", "my_ready_until": null, "their_ready_until": null, "starts_at": null, "first": "me", "age": "II"}`}},
		{"running, the opponent goes first", member(1008, "bob"), reportsEdition(nil), &store.BlitzCGEGame{Number: 1, State: "running", First: "a"}, map[string]string{
			"match.cge.game.first": `"opponent"`, "match.cge.game.age": `null`}},
		{"a bye", member(1009, "Cy"), reportsEdition(nil), nil, map[string]string{"match.b": `null`, "match.cge": `null`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeSignIns()
			cookie := sessionFor(f, "token", tt.account)
			rec := playerDoWith(t, &fakeRatings{blitzEdition: tt.edition, cgeGame: tt.game}, f, http.MethodGet, "/v1/me/blitz/us_open/2026", siteOrigin, "", cookie)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET = %d %s, want 200", rec.Code, rec.Body)
			}
			for path, want := range tt.want {
				wantJSON(t, rec.Body.Bytes(), path, want)
			}
			if code, ok := jsonAt(rec.Body.Bytes(), "match.cge.game.code"); ok {
				t.Errorf("the game's code = %v, want none until it is finished", code)
			}
		})
	}
}
