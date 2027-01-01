package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ttacommunity/backend/internal/features"
	"ttacommunity/backend/internal/store"
)

// CurrentTournaments answers one invented tournament, and CurrentTournament that one alone.
func (f *fakeRatings) CurrentTournaments(context.Context) ([]store.CurrentTournament, error) {
	return []store.CurrentTournament{{CGETournament: 7, Name: "Winter Cup", State: "preparing"}}, nil
}

func (f *fakeRatings) CurrentTournament(_ context.Context, id int) (store.CurrentPlayers, bool, error) {
	return store.CurrentPlayers{Tournament: store.CurrentTournament{CGETournament: id, Name: "Winter Cup", State: "preparing"}}, id == 7, nil
}

func TestTheCurrentTournamentsAnswerOnlyWhileTheFeatureIsShown(t *testing.T) {
	for _, tt := range []struct {
		name, path string
		setting    features.Setting
		want       int
	}{
		{"the list, off", "/v1/current-tournaments", features.Off, http.StatusNotFound},
		{"the list, on", "/v1/current-tournaments", features.On, http.StatusOK},
		{"a tournament, off", "/v1/current-tournaments/7", features.Off, http.StatusNotFound},
		{"a tournament, on", "/v1/current-tournaments/7", features.On, http.StatusOK},
		{"a tournament CGE does not list", "/v1/current-tournaments/8", features.On, http.StatusNotFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ratings := &fakeRatings{featureSettings: map[string]store.FeatureSetting{"current-tournaments": set(tt.setting)}}
			rec := httptest.NewRecorder()
			NewMux(ratings, nil, nil, nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler), &recordedRequests{}, stepClock(time.Millisecond)).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))
			if rec.Code != tt.want {
				t.Errorf("GET %s = %d, want %d", tt.path, rec.Code, tt.want)
			}
		})
	}
}

// CurrentTournamentsOf answers tournament 7 for the CGE account "theirs" and 8 for player 5.
func (f *fakeRatings) CurrentTournamentsOf(_ context.Context, player int64, cgeID string) ([]store.OwnCurrentTournament, error) {
	var own []store.OwnCurrentTournament
	if cgeID == "theirs" {
		own = append(own, store.OwnCurrentTournament{CGETournament: 7, Waiting: true})
	}
	if player == 5 {
		own = append(own, store.OwnCurrentTournament{CGETournament: 8, EliminatedIn: "Stage 2"})
	}
	return own, nil
}

// OwnCGEID answers "theirs" for account 1.
func (f *fakeSignIns) OwnCGEID(_ context.Context, account int64) (string, error) {
	if account == 1 {
		return "theirs", nil
	}
	return "", nil
}

func TestMyCurrentTournamentsAreTheSignedInPlayersAlone(t *testing.T) {
	for _, tt := range []struct {
		name    string
		account *store.Account
		status  int
		want    string
	}{
		{"signs in with CGE", &store.Account{ID: 1}, http.StatusOK, `{"linked":true,"tournaments":[{"cge_tournament":7,"eliminated_in":null,"waiting":true}]}`},
		{"linked to a player", &store.Account{ID: 2, Member: &store.LinkedMember{PlayerID: 5}}, http.StatusOK, `{"linked":true,"tournaments":[{"cge_tournament":8,"eliminated_in":"Stage 2","waiting":false}]}`},
		{"neither", &store.Account{ID: 2}, http.StatusOK, `{"linked":false,"tournaments":[]}`},
		{"signed out", nil, http.StatusUnauthorized, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeSignIns()
			req := httptest.NewRequest(http.MethodGet, "/v1/me/current-tournaments", nil)
			req.Header.Set("Origin", siteOrigin)
			if tt.account != nil {
				req.AddCookie(sessionFor(f, "token", *tt.account))
			}
			ratings := &fakeRatings{featureSettings: map[string]store.FeatureSetting{"current-tournaments": set(features.On)}}
			rec := httptest.NewRecorder()
			NewMux(ratings, nil, f, nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler), &recordedRequests{}, stepClock(time.Millisecond)).ServeHTTP(rec, req)
			if rec.Code != tt.status {
				t.Fatalf("status = %d %s, want %d", rec.Code, rec.Body, tt.status)
			}
			if got := strings.TrimSpace(rec.Body.String()); tt.want != "" && got != tt.want {
				t.Errorf("got = %s, want %s", got, tt.want)
			}
			if got := rec.Header().Get("Cache-Control"); got != cacheNone {
				t.Errorf("Cache-Control = %q, want %q", got, cacheNone)
			}
		})
	}
}
