// Tests for the CGE Account API games client and in-memory mock.
package cge

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCredentialsRedactsSecret(t *testing.T) {
	c := Credentials{ClientID: "ttac-app", ClientSecret: "super-secret-value"}
	got := c.String()
	if strings.Contains(got, "super-secret-value") {
		t.Errorf("Credentials.String() = %q, must not contain secret", got)
	}
	if !strings.Contains(got, "ttac-app") {
		t.Errorf("Credentials.String() = %q, want client_id included", got)
	}
}

func TestHTTPClientCachesTokenAndCreatesStartsGetsGame(t *testing.T) {
	var tokenCalls atomic.Int32
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/oauth/token":
			tokenCalls.Add(1)
			user, pass, ok := r.BasicAuth()
			if !ok || user != "app-id" || pass != "app-secret" {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":"invalid_client","error_description":"bad creds"}`))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"token_type":"Bearer","expires_in":900,"access_token":"tok-1"}`))

		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/games":
			if got := r.Header.Get("Authorization"); got != "Bearer tok-1" {
				t.Errorf("Authorization = %q, want Bearer tok-1", got)
			}
			var req CreateGameRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatalf("decode CreateGameRequest: %v", err)
			}
			if len(req.Players) != 2 || req.Speed != "superBlitz" || req.Reference != "pulse-1" {
				t.Errorf("unexpected create request: %+v", req)
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"code":"KALOBE","reference":"pulse-1","name":"TTA Pulse - NO PACTS","state":"prepared","settings":{"speed":"superBlitz","card_set":"mix","rules":"digital"},"created_at":"2026-12-10T12:00:00Z","started_at":null,"finished_at":null,"players":[{"seat":1,"player":{"id":"3f9a0c5e1b7d42a8c6e0f19d2b4a7c35","login":"Alpha"},"result":null,"standing":null,"score":null},{"seat":2,"player":{"id":"e27b5c90a14f6d38b2c0e9a7f15d4c63","login":"Beta"},"result":null,"standing":null,"score":null}]}`))

		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/games/KALOBE/start":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"code":"KALOBE","reference":"pulse-1","name":"TTA Pulse - NO PACTS","state":"prepared","settings":{"speed":"superBlitz","card_set":"mix","rules":"digital"},"created_at":"2026-12-10T12:00:00Z","started_at":null,"finished_at":null,"players":[{"seat":1,"player":{"id":"3f9a0c5e1b7d42a8c6e0f19d2b4a7c35","login":"Alpha"},"result":null,"standing":null,"score":null},{"seat":2,"player":{"id":"e27b5c90a14f6d38b2c0e9a7f15d4c63","login":"Beta"},"result":null,"standing":null,"score":null}]}`))

		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/games/KALOBE":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"code":"KALOBE","reference":"pulse-1","name":"TTA Pulse - NO PACTS","state":"finished","settings":{"speed":"superBlitz","card_set":"mix","rules":"digital"},"created_at":"2026-12-10T12:00:00Z","started_at":"2026-12-10T12:00:05Z","finished_at":"2026-12-10T12:35:00Z","players":[{"seat":1,"player":{"id":"3f9a0c5e1b7d42a8c6e0f19d2b4a7c35","login":"Alpha"},"result":"finished","standing":1,"score":187},{"seat":2,"player":{"id":"e27b5c90a14f6d38b2c0e9a7f15d4c63","login":"Beta"},"result":"resigned","standing":2,"score":-9}]}`))

		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewHTTPClient(GamesConfig{
		BaseURL:     srv.URL,
		Credentials: Credentials{ClientID: "app-id", ClientSecret: "app-secret"},
		HTTPClient:  srv.Client(),
		Now:         func() time.Time { return now },
	})

	ctx := context.Background()
	created, err := client.CreateGame(ctx, CreateGameRequest{
		Players:   []string{"Alpha", "Beta"},
		Speed:     "superBlitz",
		CardSet:   "mix",
		Rules:     "digital",
		Name:      "TTA Pulse - NO PACTS",
		Reference: "pulse-1",
	})
	if err != nil {
		t.Fatalf("CreateGame: %v", err)
	}
	if created.Code != "KALOBE" || created.State != "prepared" {
		t.Errorf("created = %+v, want code=KALOBE state=prepared", created)
	}

	if _, err := client.StartGame(ctx, "KALOBE"); err != nil {
		t.Fatalf("StartGame: %v", err)
	}

	finished, err := client.GetGame(ctx, "KALOBE")
	if err != nil {
		t.Fatalf("GetGame: %v", err)
	}
	if want := (Player{ID: "3f9a0c5e1b7d42a8c6e0f19d2b4a7c35", Login: "Alpha"}); len(finished.Players) != 2 || finished.Players[0].Player != want {
		t.Errorf("the finished game's first player = %+v, want %+v", finished.Players, want)
	}
	if finished.State != "finished" || len(finished.Players) != 2 || finished.Players[0].Score == nil || *finished.Players[0].Score != 187 {
		t.Errorf("finished = %+v, want finished with score 187", finished)
	}
	if got := tokenCalls.Load(); got != 1 {
		t.Errorf("tokenCalls = %d, want 1 (token should be cached)", got)
	}

	// Advancing past expiry triggers a fresh token request.
	now = now.Add(15 * time.Minute)
	if _, err := client.GetGame(ctx, "KALOBE"); err != nil {
		t.Fatalf("GetGame after expiry: %v", err)
	}
	if got := tokenCalls.Load(); got != 2 {
		t.Errorf("tokenCalls after expiry = %d, want 2", got)
	}
}

func TestHTTPClientMapsAPIErrors(t *testing.T) {
	cases := []struct {
		name       string
		status     int
		retryAfter string
		body       string
		wantCode   string
	}{
		{
			name:     "player not linked",
			status:   http.StatusUnprocessableEntity,
			body:     `{"error":{"code":"player_not_linked","message":"Beta has not approved games"}}`,
			wantCode: "player_not_linked",
		},
		{
			name:     "expansion missing",
			status:   http.StatusUnprocessableEntity,
			body:     `{"error":{"code":"expansion_missing","message":"Beta lacks expansion"}}`,
			wantCode: "expansion_missing",
		},
		{
			name:       "rate limited",
			status:     http.StatusTooManyRequests,
			retryAfter: "12",
			body:       `{"error":{"code":"too_many_requests","message":"slow down"}}`,
			wantCode:   "too_many_requests",
		},
		{
			name:     "invalid state on start",
			status:   http.StatusConflict,
			body:     `{"error":{"code":"invalid_state","message":"already started"}}`,
			wantCode: "invalid_state",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/oauth/token" {
					_, _ = w.Write([]byte(`{"token_type":"Bearer","expires_in":900,"access_token":"tok"}`))
					return
				}
				if tc.retryAfter != "" {
					w.Header().Set("Retry-After", tc.retryAfter)
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			client := NewHTTPClient(GamesConfig{
				BaseURL:     srv.URL,
				Credentials: Credentials{ClientID: "id", ClientSecret: "sec"},
				HTTPClient:  srv.Client(),
			})

			_, err := client.CreateGame(context.Background(), CreateGameRequest{
				Players: []string{"Alpha", "Beta"},
				Speed:   "superBlitz",
				CardSet: "mix",
				Rules:   "digital",
			})
			var apiErr *APIError
			if !errors.As(err, &apiErr) {
				t.Fatalf("err = %v, want *APIError", err)
			}
			if apiErr.Status != tc.status || apiErr.Code != tc.wantCode {
				t.Errorf("APIError = (%d, %q), want (%d, %q)", apiErr.Status, apiErr.Code, tc.status, tc.wantCode)
			}
			if tc.retryAfter == "12" && apiErr.RetryAfter != 12*time.Second {
				t.Errorf("RetryAfter = %v, want 12s", apiErr.RetryAfter)
			}
		})
	}
}

func TestMockClientLifecycleAndIdempotency(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	mock := NewMockClient(func() time.Time { return now })
	ctx := context.Background()

	req := CreateGameRequest{
		Players:   []string{"Alpha", "Beta"},
		Speed:     "superBlitz",
		CardSet:   "mix",
		Rules:     "digital",
		Name:      "Pulse 1v1 - NO PACTS",
		Reference: "pulse-ref-1",
	}
	g1, err := mock.CreateGame(ctx, req)
	if err != nil {
		t.Fatalf("CreateGame: %v", err)
	}
	// Repeating the same reference returns the existing game without creating a second one.
	g2, err := mock.CreateGame(ctx, req)
	if err != nil {
		t.Fatalf("CreateGame retry: %v", err)
	}
	if g1.Code != g2.Code {
		t.Errorf("idempotent retry code = %q, want %q", g2.Code, g1.Code)
	}

	started, err := mock.StartGame(ctx, g1.Code)
	if err != nil {
		t.Fatalf("StartGame: %v", err)
	}
	if started.State != "running" {
		t.Errorf("started.State = %q, want running", started.State)
	}
	if _, err := mock.StartGame(ctx, g1.Code); err == nil {
		t.Errorf("second StartGame succeeded, want invalid_state error")
	}

	s1, s2 := 150, 120
	st1, st2 := 1, 2
	r1, r2 := "finished", "finished"
	if err := mock.FinishGame(g1.Code, []ManagedGamePlayer{
		{Seat: 1, Player: Player{Login: "Alpha"}, Result: &r1, Standing: &st1, Score: &s1},
		{Seat: 2, Player: Player{Login: "Beta"}, Result: &r2, Standing: &st2, Score: &s2},
	}); err != nil {
		t.Fatalf("FinishGame: %v", err)
	}

	got, err := mock.GetGame(ctx, g1.Code)
	if err != nil {
		t.Fatalf("GetGame: %v", err)
	}
	if got.State != "finished" || got.Players[0].Score == nil || *got.Players[0].Score != 150 {
		t.Errorf("got = %+v, want finished with score 150", got)
	}
}

// gamesServer answers the token request, and every other request with handle.
func gamesServer(t *testing.T, handle http.HandlerFunc) *HTTPClient {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth/token" {
			_, _ = w.Write([]byte(`{"token_type":"Bearer","expires_in":900,"access_token":"tok"}`))
			return
		}
		handle(w, r)
	}))
	t.Cleanup(srv.Close)
	return NewHTTPClient(GamesConfig{BaseURL: srv.URL, Credentials: Credentials{ClientID: "id", ClientSecret: "secret"}, HTTPClient: srv.Client()})
}

func TestListGamesReadsEveryPageOfTheGamesChangedSince(t *testing.T) {
	var asked []string
	c := gamesServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/games" {
			t.Errorf("%s %s, want GET /api/v1/games", r.Method, r.URL.Path)
		}
		asked = append(asked, r.URL.Query().Get("changed_since")+" after="+r.URL.Query().Get("after"))
		if r.URL.Query().Get("after") == "" {
			_, _ = w.Write([]byte(`{"data":[{"code":"KALOBE","reference":"pulse-1-1","state":"running","age":"II","changed_at":"2031-02-01T12:40:00Z",
				"players":[{"seat":1,"player":{"id":"3f9a0c5e1b7d42a8c6e0f19d2b4a7c35","login":"Ann"}}]}],"next_after":"page-2"}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"code":"MIRUNA","reference":"pulse-1-2","state":"finished","age":"IV"}],"next_after":null}`))
	})
	since := time.Date(2031, 2, 1, 12, 30, 0, 0, time.UTC)
	games, err := c.ListGames(context.Background(), since)
	if err != nil {
		t.Fatalf("ListGames: %v", err)
	}
	if want := []string{"2031-02-01T12:30:00Z after=", "2031-02-01T12:30:00Z after=page-2"}; strings.Join(asked, "; ") != strings.Join(want, "; ") {
		t.Errorf("asked = %q, want %q", asked, want)
	}
	if len(games) != 2 || games[0].Code != "KALOBE" || games[0].Age == nil || *games[0].Age != "II" || games[0].Players[0].Player.Login != "Ann" || games[1].State != "finished" {
		t.Errorf("games = %+v, want KALOBE in age II with Ann seated, then MIRUNA finished", games)
	}
}

func TestCancelGameCancelsByCode(t *testing.T) {
	c := gamesServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/games/KALOBE/cancel" {
			t.Errorf("%s %s, want POST /api/v1/games/KALOBE/cancel", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"code":"KALOBE","state":"cancelled"}`))
	})
	g, err := c.CancelGame(context.Background(), " kalobe ")
	if err != nil || g.State != "cancelled" {
		t.Errorf("CancelGame = %+v, %v; want the cancelled game", g, err)
	}
}
