package httpapi

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"ttacommunity/backend/internal/store"
)

func TestAPlayerReadsTheirMatchsTimeAndWhatTheyMayDo(t *testing.T) {
	ahead := time.Date(2099, 1, 2, 18, 0, 0, 0, time.UTC)
	proposed := time.Date(2026, 10, 12, 13, 0, 0, 0, time.UTC)
	byAnn := &store.BlitzMatchTime{ProposedBy: 7, StartsAt: ahead, Message: "<b>Evening?</b>", ProposedAt: proposed}
	agreed := &store.BlitzMatchTime{ProposedBy: 7, StartsAt: ahead, ProposedAt: proposed, AgreedAt: &proposed}
	tests := []struct {
		name    string
		account store.Account
		time    *store.BlitzMatchTime
		edition *store.BlitzEdition
		want    map[string]string
	}{
		{"nothing proposed", member(1008, "bob"), nil, reportsEdition(nil), map[string]string{"match.time": `null`, "match.time_actions": `["propose"]`}},
		{"the opponent's proposal", member(1008, "bob"), byAnn, reportsEdition(nil), map[string]string{
			"match.time.proposed_by": `"a"`, "match.time.starts_at": `"2099-01-02T18:00:00Z"`, "match.time.message": `"\u003cb\u003eEvening?\u003c/b\u003e"`,
			"match.time.agreed": `false`, "match.time_actions": `["accept", "propose"]`}},
		{"their own proposal", member(1007, "Ann"), byAnn, reportsEdition(nil), map[string]string{"match.time.proposed_by": `"a"`, "match.time_actions": `["propose"]`}},
		{"agreed", member(1008, "bob"), agreed, reportsEdition(nil), map[string]string{"match.time.agreed": `true`, "match.time_actions": `["propose"]`}},
		{"decided", member(1008, "bob"), byAnn, reportsEdition(annWon), map[string]string{"match.time_actions": `[]`}},
		{"a bye", member(1009, "Cy"), nil, reportsEdition(nil), map[string]string{"match.time": `null`, "match.time_actions": `[]`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeSignIns()
			f.matchTime = tt.time
			cookie := sessionFor(f, "token", tt.account)
			rec := playerDoWith(t, &fakeRatings{blitzEdition: tt.edition}, f, http.MethodGet, "/v1/me/blitz/us_open/2026", siteOrigin, "", cookie)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET = %d %s, want 200", rec.Code, rec.Body)
			}
			for path, want := range tt.want {
				wantJSON(t, rec.Body.Bytes(), path, want)
			}
		})
	}
}

func TestAPlayersTimeAnswerReachesTheStore(t *testing.T) {
	tests := []struct {
		name, body, want string
	}{
		{"a proposal", `{"answer": "propose", "starts_at": "2099-01-02T19:00:00+01:00", "message": "after work?"}`,
			`time us_open 2026 21 by bob: propose 2099-01-02T18:00:00Z "after work?"`},
		{"an acceptance", `{"answer": "accept", "starts_at": "2099-01-02T18:00:00Z"}`, `time us_open 2026 21 by bob: accept 2099-01-02T18:00:00Z ""`},
		{"a message of 280 letters", `{"answer": "propose", "starts_at": "2099-01-02T18:00:00Z", "message": "` + strings.Repeat("é", 280) + `"}`,
			`time us_open 2026 21 by bob: propose 2099-01-02T18:00:00Z "` + strings.Repeat("é", 280) + `"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeSignIns()
			cookie := sessionFor(f, "token", member(1008, "bob"))
			if rec := playerDo(t, f, http.MethodPost, "/v1/me/blitz/us_open/2026/matches/21/time", siteOrigin, tt.body, cookie); rec.Code != http.StatusNoContent {
				t.Fatalf("POST time = %d %s, want 204", rec.Code, rec.Body)
			}
			if got := strings.Join(f.notes, "|"); got != tt.want {
				t.Errorf("what reached the store = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTimeAnswersAreRefusedWithTheStatusTheyNeed(t *testing.T) {
	propose := `{"answer": "propose", "starts_at": "2099-01-02T18:00:00Z"}`
	tests := []struct {
		name, body, origin string
		err                error
		want               int
	}{
		{"an answer that does not fit", `{"answer": "accept", "starts_at": "2099-01-02T18:00:00Z"}`, siteOrigin, store.ErrBadBlitzTime, http.StatusBadRequest},
		{"a time passed", propose, siteOrigin, store.ErrBlitzTimePast, http.StatusBadRequest},
		{"the match decided", propose, siteOrigin, store.ErrBlitzTimeDecided, http.StatusConflict},
		{"the proposal changed", propose, siteOrigin, store.ErrBlitzTimeChanged, http.StatusConflict},
		{"the next round paired", propose, siteOrigin, store.ErrBlitzRoundClosed, http.StatusConflict},
		{"someone else's match", propose, siteOrigin, store.ErrNotYourMatch, http.StatusForbidden},
		{"a bye", propose, siteOrigin, store.ErrBlitzBye, http.StatusBadRequest},
		{"an answer that is none", `{"answer": "decline", "starts_at": "2099-01-02T18:00:00Z"}`, siteOrigin, nil, http.StatusBadRequest},
		{"no time", `{"answer": "propose"}`, siteOrigin, nil, http.StatusBadRequest},
		{"a message of 281 letters", `{"answer": "propose", "starts_at": "2099-01-02T18:00:00Z", "message": "` + strings.Repeat("a", 281) + `"}`, siteOrigin, nil, http.StatusBadRequest},
		{"another site", propose, "https://evil.example", nil, http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeSignIns()
			f.reportErr = tt.err
			cookie := sessionFor(f, "token", member(1008, "bob"))
			if rec := playerDo(t, f, http.MethodPost, "/v1/me/blitz/us_open/2026/matches/21/time", tt.origin, tt.body, cookie); rec.Code != tt.want {
				t.Errorf("POST time %s = %d %s, want %d", tt.body, rec.Code, rec.Body, tt.want)
			}
			if tt.err == nil && len(f.notes) != 0 {
				t.Errorf("a refused answer reached the store: %q", f.notes)
			}
		})
	}
}

func TestAnAgreedTimeShowsOnTheEditionsPage(t *testing.T) {
	at := time.Date(2099, 1, 2, 18, 0, 0, 0, time.UTC)
	rec, _ := serve(t, &fakeRatings{blitzEdition: reportsEdition(func(_ *store.BlitzEdition, m *store.BlitzMatch) { m.AgreedTime = &at })}, "/v1/blitz/us_open/2026")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET = %d %s, want 200", rec.Code, rec.Body)
	}
	wantJSON(t, rec.Body.Bytes(), "rounds.0.matches.0.agreed_time", `"2099-01-02T18:00:00Z"`)
	wantJSON(t, rec.Body.Bytes(), "rounds.0.matches.1.agreed_time", `null`)
}
