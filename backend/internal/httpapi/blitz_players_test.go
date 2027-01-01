package httpapi

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ttacommunity/backend/internal/blitz"
	"ttacommunity/backend/internal/store"
)

// gameOf names a game other than the first in a fake's notes, as " game <n>".
func gameOf(number int) string {
	if number == 1 {
		return ""
	}
	return fmt.Sprintf(" game %d", number)
}

func (f *fakeSignIns) AnswerBlitzBestOf(_ context.Context, hash []byte, slug, edition string, match int64, answer string, _ time.Time) error {
	if f.reportErr != nil {
		return f.reportErr
	}
	f.notes = append(f.notes, fmt.Sprintf("best of %s %s %d by %s: %s", slug, edition, match, f.sessions[string(hash)].Username, answer))
	return nil
}

func (f *fakeSignIns) ChooseBlitzOpponent(_ context.Context, hash []byte, slug, edition string, match, opponent int64, _ time.Time) error {
	if f.reportErr != nil {
		return f.reportErr
	}
	f.notes = append(f.notes, fmt.Sprintf("opponent %s %s %d by %s: %d", slug, edition, match, f.sessions[string(hash)].Username, opponent))
	return nil
}

func (f *fakeSignIns) ReadyForBlitzGame(_ context.Context, hash []byte, slug, edition string, match int64, _ time.Time) (bool, error) {
	if f.reportErr != nil {
		return false, f.reportErr
	}
	f.notes = append(f.notes, fmt.Sprintf("ready %s %s %d by %s", slug, edition, match, f.sessions[string(hash)].Username))
	return f.readyStarts, nil
}

// playerDoWith is playerDo for a route that also reads ratings.
func playerDoWith(t *testing.T, ratings Ratings, signIns SignIns, method, path, origin, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	NewMux(ratings, nil, signIns, nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler), &recordedRequests{}, stepClock(time.Millisecond)).ServeHTTP(rec, req)
	return rec
}

// reportsEdition is us_open 2026 with Ann (entrant 7, member 1007) v bob (8, member 1008) in published round 1, and
// Cy (9, member 1009) on the bye; change adjusts Ann's match.
func reportsEdition(change func(ed *store.BlitzEdition, m *store.BlitzMatch)) *store.BlitzEdition {
	at := time.Date(2026, 10, 12, 12, 0, 0, 0, time.UTC)
	bob := int64(8)
	ed := store.BlitzEdition{
		BlitzEditionRow: store.BlitzEditionRow{Slug: "us_open", Name: "US Open", Edition: "2026", Format: store.DefaultBlitzFormat,
			Points: blitz.FIDEScoring, Round: new(1), PairedRound: new(1)},
		Entrants: []store.BlitzEntrant{
			{ID: 7, MemberID: 1007, Name: "Ann", Zone: "UTC", Status: "active"},
			{ID: 8, MemberID: 1008, Name: "bob", Zone: "UTC", Status: "active"},
			{ID: 9, MemberID: 1009, Name: "Cy", Zone: "UTC", Status: "active"},
		},
		Rounds: []store.BlitzRound{{ID: 101, Number: 1, Kind: "swiss", Method: "timezone", PublishedAt: &at, BestOf: 1,
			Matches: []store.BlitzMatch{{ID: 21, A: 7, B: &bob, BestOf: 1}, {ID: 22, A: 9, BestOf: 1}}}},
	}
	if change != nil {
		change(&ed, &ed.Rounds[0].Matches[0])
	}
	return &ed
}

// annWon makes Ann's match a 50–40 game she won.
func annWon(_ *store.BlitzEdition, m *store.BlitzMatch) {
	at, game := time.Date(2026, 10, 13, 20, 0, 0, 0, time.UTC), int64(500)
	m.Result, m.GameID, m.DecidedAt = "a", &game, &at
	m.Game = &store.BlitzGame{ShareCode: "REP-1", A: store.BlitzSide{Culture: 50, Outcome: "finished"}, B: store.BlitzSide{Culture: 40, Outcome: "finished"}, Finished: at}
	*m = withGames(*m, "a")
}

// withGames gives a match one game, as the store reads it, its first game as m's with result (none for ""), and makes
// it one game.
func withGames(m store.BlitzMatch, result string) store.BlitzMatch {
	m.BestOf, m.Games = 1, []store.BlitzMatchGame{}
	if m.Game != nil {
		m.Games = []store.BlitzMatchGame{{Number: 1, GameID: *m.GameID, Game: *m.Game, Result: result}}
	}
	return m
}

// oneEach makes Ann's match a best of 3 at one game each: Ann won game 1, bob game 2.
func oneEach(ed *store.BlitzEdition, m *store.BlitzMatch) {
	ed.Rounds[0].BestOf = 3
	at := time.Date(2026, 10, 13, 20, 0, 0, 0, time.UTC)
	game := store.BlitzGame{ShareCode: "BO3-1", A: store.BlitzSide{Culture: 50, Outcome: "finished"}, B: store.BlitzSide{Culture: 40, Outcome: "finished"}, Finished: at}
	m.BestOf, m.Games = 3, []store.BlitzMatchGame{
		{Number: 1, GameID: 500, Game: game, Result: "a"},
		{Number: 2, GameID: 501, Game: game, Result: "b"},
	}
}

func member(id int64, name string) store.Account {
	return store.Account{ID: id, Provider: "discord", Username: strings.ToLower(name), Member: &store.LinkedMember{ID: id, Name: name}}
}

func TestAPlayerReadsTheirMatchAndWhatTheyMayDo(t *testing.T) {
	tests := []struct {
		name    string
		account store.Account
		edition *store.BlitzEdition
		want    map[string]string // JSON paths in the answer
	}{
		{"not linked", store.Account{ID: 1, Provider: "discord", Username: "newcomer"}, reportsEdition(nil),
			map[string]string{"match": `null`}},
		{"not entered", member(1050, "Eve"), reportsEdition(annWon), map[string]string{"match": `null`}},
		{"undecided", member(1008, "bob"), reportsEdition(nil), map[string]string{
			"match.id": `21`, "match.round": `1`, "match.a": `"Ann"`, "match.b": `"bob"`, "match.me": `"b"`, "match.result": `null`,
			"match.games": `[]`, "match.next_game": `1`}},
		{"a game played", member(1007, "Ann"), reportsEdition(annWon), map[string]string{
			"match.me": `"a"`, "match.result": `"a"`, "match.games.0.result": `"a"`, "match.games.0.game.share_code": `"REP-1"`, "match.next_game": `null`}},
		{"an organiser's ruling", member(1008, "bob"), reportsEdition(func(_ *store.BlitzEdition, m *store.BlitzMatch) {
			at := time.Date(2026, 10, 13, 20, 0, 0, 0, time.UTC)
			m.Result, m.Ruling, m.DecidedAt = "b", "Ann did not show", &at
		}), map[string]string{"match.ruled": `true`, "match.next_game": `null`}},
		{"the next round paired", member(1008, "bob"), reportsEdition(func(ed *store.BlitzEdition, _ *store.BlitzMatch) {
			ed.PairedRound = new(2)
		}), map[string]string{"match.id": `21`, "match.next_game": `null`}},
		{"a bye", member(1009, "Cy"), reportsEdition(nil), map[string]string{"match.id": `22`, "match.b": `null`, "match.next_game": `null`}},
		{"a one-game round", member(1008, "bob"), reportsEdition(nil), map[string]string{
			"match.best_of": `1`, "match.best_of_offered": `false`, "match.best_of_actions": `[]`, "match.next_game": `1`, "match.games": `[]`}},
		{"the opponent's proposal", member(1008, "bob"), reportsEdition(func(ed *store.BlitzEdition, m *store.BlitzMatch) {
			ed.Rounds[0].BestOf, m.ProposedBy = 3, new(int64(7))
		}), map[string]string{"match.best_of_offered": `true`, "match.proposed_by": `"a"`, "match.best_of_actions": `["accept", "decline"]`}},
		{"their own proposal", member(1007, "Ann"), reportsEdition(func(ed *store.BlitzEdition, m *store.BlitzMatch) {
			ed.Rounds[0].BestOf, m.ProposedBy = 3, new(int64(7))
		}), map[string]string{"match.best_of_actions": `["withdraw"]`}},
		{"a best of 3 at one game each", member(1008, "bob"), reportsEdition(oneEach), map[string]string{
			"match.best_of": `3`, "match.best_of_actions": `[]`, "match.next_game": `3`,
			"match.games.0.number": `1`, "match.games.0.result": `"a"`, "match.games.1.number": `2`, "match.games.1.result": `"b"`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeSignIns()
			cookie := sessionFor(f, "token", tt.account)
			rec := playerDoWith(t, &fakeRatings{blitzEdition: tt.edition}, f, http.MethodGet, "/v1/me/blitz/us_open/2026", siteOrigin, "", cookie)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET = %d %s, want 200", rec.Code, rec.Body)
			}
			for path, want := range tt.want {
				wantJSON(t, rec.Body.Bytes(), path, want)
			}
			if got := rec.Header().Get("Cache-Control"); got != cacheNone {
				t.Errorf("Cache-Control = %q, want %q", got, cacheNone)
			}
		})
	}
}

func TestAPlayersMatchIsRefusedWhenItShouldBe(t *testing.T) {
	f := newFakeSignIns()
	cookie := sessionFor(f, "token", member(1008, "bob"))
	ratings := &fakeRatings{blitzEdition: reportsEdition(nil)}
	tests := []struct {
		name, path string
		cookies    []*http.Cookie
		want       int
	}{
		{"signed out", "/v1/me/blitz/us_open/2026", nil, http.StatusUnauthorized},
		{"no such edition", "/v1/me/blitz/us_open/2025", []*http.Cookie{cookie}, http.StatusNotFound},
		{"a bad tournament", "/v1/me/blitz/US%20Open/2026", []*http.Cookie{cookie}, http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if rec := playerDoWith(t, ratings, f, http.MethodGet, tt.path, siteOrigin, "", tt.cookies...); rec.Code != tt.want {
				t.Errorf("GET %s = %d %s, want %d", tt.path, rec.Code, rec.Body, tt.want)
			}
		})
	}
}

func TestAPlayersBestOfAnswerReachesTheStore(t *testing.T) {
	f := newFakeSignIns()
	cookie := sessionFor(f, "token", member(1008, "bob"))
	if rec := playerDo(t, f, http.MethodPost, "/v1/me/blitz/us_open/2026/matches/21/best-of", siteOrigin, `{"answer": "propose"}`, cookie); rec.Code != http.StatusNoContent {
		t.Errorf("POST best-of = %d %s, want 204", rec.Code, rec.Body)
	}
	if got, want := strings.Join(f.notes, "|"), "best of us_open 2026 21 by bob: propose"; got != want {
		t.Errorf("what reached the store = %q, want %q", got, want)
	}
}

func TestBestOfAnswersAreRefusedWithTheStatusTheyNeed(t *testing.T) {
	tests := []struct {
		name, body string
		err        error
		want       int
	}{
		{"an answer that does not fit", `{"answer": "accept"}`, store.ErrBadBlitzBestOf, http.StatusBadRequest},
		{"a round of one-game matches", `{"answer": "propose"}`, store.ErrBlitzBestOfNotOffered, http.StatusConflict},
		{"settled", `{"answer": "propose"}`, store.ErrBlitzBestOfClosed, http.StatusConflict},
		{"someone else's match", `{"answer": "propose"}`, store.ErrNotYourMatch, http.StatusForbidden},
		{"an answer that is none", `{"answer": "maybe"}`, nil, http.StatusBadRequest},
		{"no answer", ``, nil, http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeSignIns()
			f.reportErr = tt.err
			cookie := sessionFor(f, "token", member(1008, "bob"))
			if rec := playerDo(t, f, http.MethodPost, "/v1/me/blitz/us_open/2026/matches/21/best-of", siteOrigin, tt.body, cookie); rec.Code != tt.want {
				t.Errorf("POST best-of %s = %d %s, want %d", tt.body, rec.Code, rec.Body, tt.want)
			}
			if tt.err == nil && len(f.notes) != 0 {
				t.Errorf("a refused answer reached the store: %q", f.notes)
			}
		})
	}
}

func TestTheSiteShowsWhenResultsChanged(t *testing.T) {
	played, _ := serve(t, &fakeRatings{run: store.PublishedRun{ID: 7}, blitzEdition: reportsEdition(annWon)}, "/v1/blitz/us_open/2026")
	if played.Code != http.StatusOK {
		t.Fatalf("GET = %d %s", played.Code, played.Body)
	}
	wantJSON(t, played.Body.Bytes(), "rounds.0.matches.0.result", `"a"`)
	wantJSON(t, played.Body.Bytes(), "results_updated_at", `"2026-10-13T20:00:00Z"`)
	rec, _ := serve(t, &fakeRatings{run: store.PublishedRun{ID: 7}, blitzEdition: reportsEdition(nil)}, "/v1/blitz/us_open/2026")
	wantJSON(t, rec.Body.Bytes(), "results_updated_at", `null`)
}

func (f *fakeSignIns) SetBlitzMatchTime(_ context.Context, hash []byte, slug, edition string, match int64, answer string, starts time.Time, message string, _ time.Time) error {
	if f.reportErr != nil {
		return f.reportErr
	}
	f.notes = append(f.notes, fmt.Sprintf("time %s %s %d by %s: %s %s %q", slug, edition, match, f.sessions[string(hash)].Username, answer, starts.Format(time.RFC3339), message))
	return nil
}

func (f *fakeSignIns) BlitzMatchTime(context.Context, []byte, int64, time.Time) (*store.BlitzMatchTime, error) {
	return f.matchTime, nil
}
