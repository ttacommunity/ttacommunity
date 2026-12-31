package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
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
