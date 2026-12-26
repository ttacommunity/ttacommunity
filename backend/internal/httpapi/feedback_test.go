package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"ttacommunity/backend/internal/store"
)

func (f *fakeSignIns) SendFeedback(_ context.Context, _ []byte, kind, message, page string, _ time.Time) error {
	if f.feedbackErr != nil {
		return f.feedbackErr
	}
	f.feedbackSent = append(f.feedbackSent, kind+" "+message+" "+page)
	return nil
}

func (f *fakeAdmins) Feedback(_ context.Context) ([]store.Feedback, error) {
	f.feedbackAsked = true
	return f.feedback, nil
}

func (f *fakeAdmins) DeleteFeedback(_ context.Context, id int64) error {
	if f.feedbackErr != nil {
		return f.feedbackErr
	}
	f.notes = append(f.notes, fmt.Sprint("feedback deleted ", id))
	return nil
}

func (f *fakeSignIns) OwnFeedback(_ context.Context, _ []byte, _ time.Time) ([]store.KeptFeedback, error) {
	return f.ownFeedback, nil
}

func (f *fakeAdmins) ResolveFeedback(_ context.Context, id int64, state, note string, _ time.Time) error {
	if f.feedbackErr != nil {
		return f.feedbackErr
	}
	f.notes = append(f.notes, "feedback "+state+" "+note)
	return nil
}

// sendFeedback posts body to /v1/me/feedback from origin with a live session, as signIns answers.
func sendFeedback(t *testing.T, signIns *fakeSignIns, origin, body string) *httptest.ResponseRecorder {
	t.Helper()
	signIns.sessions[string(hashToken("live-session"))] = store.Account{ID: 1, Provider: "discord", Username: "player"}
	mux := NewMux(&fakeRatings{}, nil, signIns, nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler), &recordedRequests{}, time.Now)
	req := httptest.NewRequest(http.MethodPost, "/v1/me/feedback", strings.NewReader(body))
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "live-session"})
	req.Header.Set("Origin", origin)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestAPlayerSendsFeedbackAndIsToldWhyNot(t *testing.T) {
	body := `{"kind": "problem", "message": "The board is blank", "page": "/ratings/"}`
	tests := []struct {
		name     string
		storeErr error
		want     int
	}{
		{"kept", nil, http.StatusNoContent},
		{"signed out", store.ErrNoSession, http.StatusUnauthorized},
		{"an empty message", store.ErrFeedbackEmpty, http.StatusBadRequest},
		{"a message too long", store.ErrFeedbackTooLong, http.StatusBadRequest},
		{"a page not on the site", store.ErrBadFeedback, http.StatusBadRequest},
		{"three open already", store.ErrFeedbackTooMany, http.StatusConflict},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			signIns := newFakeSignIns()
			signIns.feedbackErr = tt.storeErr
			rec := sendFeedback(t, signIns, signIns.SiteOrigin(), body)
			if rec.Code != tt.want {
				t.Fatalf("POST /v1/me/feedback with the store answering %v = %d %s, want %d", tt.storeErr, rec.Code, rec.Body, tt.want)
			}
			if tt.want == http.StatusNoContent && !slices.Equal(signIns.feedbackSent, []string{"problem The board is blank /ratings/"}) {
				t.Errorf("sent = %q, want the problem from /ratings/", signIns.feedbackSent)
			}
		})
	}
}

func TestFeedbackFromAnotherSiteIsRefusedBeforeTheStore(t *testing.T) {
	signIns := newFakeSignIns()
	rec := sendFeedback(t, signIns, "https://evil.example", `{"kind": "feedback", "message": "Hi", "page": "/"}`)
	if rec.Code != http.StatusForbidden || len(signIns.feedbackSent) != 0 {
		t.Errorf("POST /v1/me/feedback from another origin = %d, sent %q; want 403 and nothing sent", rec.Code, signIns.feedbackSent)
	}
}

func TestAdminsAndOrganisersReadFeedbackAndNoOneElse(t *testing.T) {
	kept := []store.Feedback{{ID: 4, Name: "Ann", Kind: "problem", Message: "Blank", Page: "/ratings/", State: "open", CreatedAt: time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC)}}
	tests := []struct {
		name, who string
		want      int
	}{
		{"an admin", "111111111111111111", http.StatusOK},
		{"an organiser", "222222222222222222", http.StatusOK},
		{"someone not in admin", "333333333333333333", http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeAdmins{feedback: kept}
			rec := adminDoAs(t, f, tt.who, http.MethodGet, "/v1/admin/feedback", "", "")
			if rec.Code != tt.want {
				t.Fatalf("GET /v1/admin/feedback as %s = %d %s, want %d", tt.name, rec.Code, rec.Body, tt.want)
			}
			if tt.want != http.StatusOK {
				if f.feedbackAsked {
					t.Errorf("a refused request still read the feedback")
				}
				return
			}
			var got AdminFeedbackList
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("decoding %s: %v", rec.Body, err)
			}
			if len(got.Items) != 1 || got.Items[0].Id != 4 || got.Items[0].Player != "Ann" || got.Items[0].Page != "/ratings/" {
				t.Errorf("items = %+v, want Ann's problem from /ratings/", got.Items)
			}
		})
	}
}

func TestRulingOnFeedbackIsAuditedAndToldWhyNot(t *testing.T) {
	tests := []struct {
		name     string
		storeErr error
		want     int
	}{
		{"ruled on", nil, http.StatusNoContent},
		{"a note too long", store.ErrBadFeedback, http.StatusBadRequest},
		{"no such feedback", store.ErrNoFeedback, http.StatusNotFound},
		{"the database failing", errors.New("connection lost"), http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeAdmins{feedbackErr: tt.storeErr}
			rec := adminDoAs(t, f, "222222222222222222", http.MethodPost, "/v1/admin/feedback/4/resolve", "https://ttac-admin.example",
				`{"state": "actioned", "note": "Fixed"}`)
			if rec.Code != tt.want {
				t.Fatalf("POST resolve with the store answering %v = %d %s, want %d", tt.storeErr, rec.Code, rec.Body, tt.want)
			}
			wantAudits := 0
			if tt.want == http.StatusNoContent {
				wantAudits = 1
			}
			if len(f.audits) != wantAudits || (wantAudits == 1 && f.audits[0] != "222222222222222222 feedback.rule 4") {
				t.Errorf("audits = %q, want %d of feedback.rule 4", f.audits, wantAudits)
			}
		})
	}
}

func TestOnlyAnAdminDeletesFeedback(t *testing.T) {
	tests := []struct {
		name, who string
		storeErr  error
		want      int
		deleted   bool
	}{
		{"an admin", "111111111111111111", nil, http.StatusNoContent, true},
		{"an organiser", "222222222222222222", nil, http.StatusForbidden, false},
		{"an admin, feedback gone", "111111111111111111", store.ErrNoFeedback, http.StatusNotFound, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeAdmins{feedbackErr: tt.storeErr}
			rec := adminDoAs(t, f, tt.who, http.MethodDelete, "/v1/admin/feedback/4", "https://ttac-admin.example", "")
			if rec.Code != tt.want {
				t.Fatalf("DELETE /v1/admin/feedback/4 as %s = %d %s, want %d", tt.name, rec.Code, rec.Body, tt.want)
			}
			if deleted := slices.Contains(f.notes, "feedback deleted 4"); deleted != tt.deleted || len(f.audits) != map[bool]int{true: 1}[tt.deleted] {
				t.Errorf("deleted = %v, audits %q; want deleted %v and audited only then", deleted, f.audits, tt.deleted)
			}
		})
	}
}

func TestAPlayerReadsTheirFeedbackWithTheTeamsNote(t *testing.T) {
	signIns := newFakeSignIns()
	signIns.sessions[string(hashToken("live-session"))] = store.Account{ID: 1, Provider: "discord", Username: "player"}
	signIns.ownFeedback = []store.KeptFeedback{{ID: 9, Kind: "problem", Message: "Blank", Page: "/", State: "denied", Note: "Works for us", CreatedAt: time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC)}}
	mux := NewMux(&fakeRatings{}, nil, signIns, nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler), &recordedRequests{}, time.Now)
	for _, tt := range []struct {
		name, cookie string
		want         int
	}{{"signed in", "live-session", http.StatusOK}, {"signed out", "", http.StatusUnauthorized}} {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/v1/me/feedback", nil)
			if tt.cookie != "" {
				req.AddCookie(&http.Cookie{Name: sessionCookie, Value: tt.cookie})
			}
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Fatalf("GET /v1/me/feedback %s = %d %s, want %d", tt.name, rec.Code, rec.Body, tt.want)
			}
			if tt.want != http.StatusOK {
				return
			}
			var got MyFeedbackList
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("decoding %s: %v", rec.Body, err)
			}
			if len(got.Items) != 1 || got.Items[0].Id != 9 || got.Items[0].State != "denied" || got.Items[0].Note != "Works for us" {
				t.Errorf("items = %+v, want #9 denied with the team's note", got.Items)
			}
		})
	}
}
