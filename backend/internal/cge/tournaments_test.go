package cge_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"ttacommunity/backend/internal/cge"
	"ttacommunity/backend/internal/oauthtest"
)

// shared is a CGE Account that gives the test's application a token for reading tournaments, and answers the API
// with answer, which is told how many API requests came before.
func shared(t *testing.T, answer func(n int, w http.ResponseWriter, r *http.Request)) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	token := oauthtest.TokenHandler(t, map[string]string{"grant_type": "client_credentials", "scope": "tournaments:read deleted-players:read"}, func() any {
		return map[string]any{"access_token": "app-1", "token_type": "Bearer", "expires_in": 900}
	})
	mux.HandleFunc("POST /oauth/token", func(w http.ResponseWriter, r *http.Request) {
		if id, secret, ok := r.BasicAuth(); !ok || id != "test-client" || secret != "test-secret" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"invalid_client"}`))
			return
		}
		token(w, r)
	})
	n := 0
	mux.HandleFunc("GET /api/v1/", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer app-1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		n++
		answer(n-1, w, r)
	})
	s := httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s
}

// app is the application's client of s, with the pauses it takes recorded in pauses instead of waited.
func app(t *testing.T, s *httptest.Server, pauses *[]time.Duration) *cge.App {
	t.Helper()
	a, err := cge.NewApp(cge.Config{ClientID: "test-client", ClientSecret: "test-secret", URL: s.URL}, s.Client(),
		func(_ context.Context, d time.Duration) error {
			if pauses != nil {
				*pauses = append(*pauses, d)
			}
			return nil
		})
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	return a
}

func TestTournamentsReadsEveryPageOfThoseChangedSince(t *testing.T) {
	var asked []string
	s := shared(t, func(n int, w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.RequestURI())
		if n == 0 {
			_, _ = w.Write([]byte(`{"data": [{"id": 42, "name": "Winter Cup", "state": "running", "changed_at": "2026-11-03T18:22:05Z"}], "next_after": 42}`))
			return
		}
		_, _ = w.Write([]byte(`{"data": [{"id": 7, "name": "Spring Cup", "state": "finished", "changed_at": "2026-11-02T08:00:00Z"}], "next_after": null}`))
	})
	got, err := app(t, s, nil).Tournaments(context.Background(), time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("Tournaments: %v", err)
	}
	want := []cge.TournamentRef{
		{ID: 42, Name: "Winter Cup", State: "running", ChangedAt: time.Date(2026, 11, 3, 18, 22, 5, 0, time.UTC)},
		{ID: 7, Name: "Spring Cup", State: "finished", ChangedAt: time.Date(2026, 11, 2, 8, 0, 0, 0, time.UTC)},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Tournaments = %+v, want %+v", got, want)
	}
	wantAsked := []string{
		"/api/v1/tournaments?changed_since=2026-11-01T12%3A00%3A00Z&limit=500",
		"/api/v1/tournaments?after=42&changed_since=2026-11-01T12%3A00%3A00Z&limit=500",
	}
	if !slices.Equal(asked, wantAsked) {
		t.Errorf("Tournaments asked for %q, want %q", asked, wantAsked)
	}
}

func TestDeletedPlayersReadsOnFromTheLastDeletionUntilNoMore(t *testing.T) {
	var asked []string
	s := shared(t, func(n int, w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.RequestURI())
		if n == 0 {
			_, _ = w.Write([]byte(`{"data": [{"id": "3f9a0c5e1b7d42a8c6e0f19d2b4a7c35", "deleted_at": "2026-12-10T08:15:00Z"},
				{"id": "e27b5c90a14f6d38b2c0e9a7f15d4c63", "deleted_at": "2026-12-11T09:00:00Z"}], "has_more": true}`))
			return
		}
		_, _ = w.Write([]byte(`{"data": [{"id": "e27b5c90a14f6d38b2c0e9a7f15d4c63", "deleted_at": "2026-12-11T09:00:00Z"},
			{"id": "5d0c8e2a9f71b46c03e8d5a1b7f4c962", "deleted_at": "2026-12-12T10:30:00Z"}], "has_more": false}`))
	})
	got, err := app(t, s, nil).DeletedPlayers(context.Background(), time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("DeletedPlayers: %v", err)
	}
	want := []cge.Deleted{
		{ID: "3f9a0c5e1b7d42a8c6e0f19d2b4a7c35", DeletedAt: time.Date(2026, 12, 10, 8, 15, 0, 0, time.UTC)},
		{ID: "e27b5c90a14f6d38b2c0e9a7f15d4c63", DeletedAt: time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)},
		{ID: "5d0c8e2a9f71b46c03e8d5a1b7f4c962", DeletedAt: time.Date(2026, 12, 12, 10, 30, 0, 0, time.UTC)},
	}
	if !slices.Equal(got, want) {
		t.Errorf("DeletedPlayers = %+v, want %+v: each player once, oldest first", got, want)
	}
	wantAsked := []string{
		"/api/v1/deleted-players?limit=1000&since=2026-12-01T00%3A00%3A00Z",
		"/api/v1/deleted-players?limit=1000&since=2026-12-11T09%3A00%3A00Z",
	}
	if !slices.Equal(asked, wantAsked) {
		t.Errorf("DeletedPlayers asked for %q, want %q", asked, wantAsked)
	}
}

func TestDeletedPlayersStopsWhenAFullPageIsOfOneSecond(t *testing.T) {
	s := shared(t, func(_ int, w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data": [{"id": "3f9a0c5e1b7d42a8c6e0f19d2b4a7c35", "deleted_at": "2026-12-10T08:15:00Z"}], "has_more": true}`))
	})
	if got, err := app(t, s, nil).DeletedPlayers(context.Background(), time.Date(2026, 12, 10, 8, 15, 0, 0, time.UTC)); err == nil {
		t.Errorf("DeletedPlayers with more promised and no later deletion to ask from = %+v and no error, want an error, not an endless loop", got)
	}
}

func TestTournamentsWithNoTimeAsksForAll(t *testing.T) {
	var asked string
	s := shared(t, func(_ int, w http.ResponseWriter, r *http.Request) {
		asked = r.URL.RequestURI()
		_, _ = w.Write([]byte(`{"data": [], "next_after": null}`))
	})
	if _, err := app(t, s, nil).Tournaments(context.Background(), time.Time{}); err != nil {
		t.Fatalf("Tournaments: %v", err)
	}
	if want := "/api/v1/tournaments?limit=500"; asked != want {
		t.Errorf("Tournaments asked for %q, want %q", asked, want)
	}
}

func TestATournamentItsStagesAndGamesAreRead(t *testing.T) {
	answers := map[string]string{
		"/api/v1/tournaments/42": `{"id": 42, "name": "Winter Cup", "state": "running", "changed_at": "2026-11-03T18:22:05Z",
			"format": "stages", "stages_total": 3, "current_stage": 2, "organiser": {"id": "8b1e4d7a02c95f36e0a7d4c1b9f2e508", "login": "Organiser"},
			"moderators": [{"id": "c4a91f0e6d2b78a35e1f09c7d4b6a281", "login": "Mod"}],
			"created_at": "2026-10-01T10:00:00Z", "started_at": "2026-10-05T18:00:00Z", "finished_at": null, "winner": null}`,
		"/api/v1/tournaments/42/stages": `{"data": [
			{"number": 1, "state": "finished", "started_at": "2026-10-05T18:00:00Z", "finished_at": "2026-10-20T21:00:00Z"},
			{"number": 2, "state": "running", "started_at": "2026-10-21T18:00:00Z", "finished_at": null}]}`,
		"/api/v1/tournaments/42/stages/2": `{"number": 2, "state": "running", "started_at": "2026-10-21T18:00:00Z", "finished_at": null,
			"settings": {"players_in_group": 4, "groups": 8, "games_per_player": {"2": 0, "3": 0, "4": 3}, "scoring": {"4": [6, 3, 1, 0]},
				"timeout_penalty": -2, "ignore_ai_in_scoring": true,
				"tiebreakers": {"two_players": ["duelPositionsComparison"], "three_plus_players": ["positions", "winnerScore"]}, "winner_score_minimum": null},
			"groups": [
				{"id": 1873, "name": "Group A", "type": "regular", "state": "running", "games_finished": 5, "games_total": 6,
				 "standings": [{"position": 1, "player": {"id": "3f9a0c5e1b7d42a8c6e0f19d2b4a7c35", "login": "Player"}, "points": 12, "games_played": 2, "games_timed_out": 0}]},
				{"id": 1881, "name": "Bye Players Group", "type": "bye", "players": [{"id": "e27b5c90a14f6d38b2c0e9a7f15d4c63", "login": "Other"}]}]}`,
		"/api/v1/tournaments/42/stages/2/games": `{"groups": [{"id": 1873, "name": "Group A", "games": [
			{"name": "Group A - Game 1", "state": "finished", "finished_at": "2026-10-29T20:11:00Z", "share_code": "KALOBE", "players": [
				{"seat": 1, "player": {"id": "3f9a0c5e1b7d42a8c6e0f19d2b4a7c35", "login": "Player"}, "result": "finished", "standing": 1, "score": 187},
				{"seat": 2, "player": {"id": "5d0c8e2a9f71b46c03e8d5a1b7f4c962", "login": null}, "result": "timed_out", "standing": null, "score": null},
				{"seat": 3, "player": null, "result": "timed_out", "standing": null, "score": null}]},
			{"name": "Group A - Game 2", "state": "prepared", "finished_at": null, "share_code": null, "players": [
				{"seat": 1, "player": {"id": "e27b5c90a14f6d38b2c0e9a7f15d4c63", "login": "Other"}, "result": null, "standing": null, "score": null}]}]}]}`,
	}
	s := shared(t, func(_ int, w http.ResponseWriter, r *http.Request) {
		body, ok := answers[r.URL.RequestURI()]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(body))
	})
	a, ctx := app(t, s, nil), context.Background()

	tournament, err := a.Tournament(ctx, 42)
	if err != nil {
		t.Fatalf("Tournament: %v", err)
	}
	organiser := cge.Player{ID: "8b1e4d7a02c95f36e0a7d4c1b9f2e508", Login: "Organiser"}
	if tournament.Name != "Winter Cup" || tournament.Organiser == nil || *tournament.Organiser != organiser || tournament.FinishedAt != nil ||
		tournament.StartedAt == nil || !tournament.StartedAt.Equal(time.Date(2026, 10, 5, 18, 0, 0, 0, time.UTC)) {
		t.Errorf("Tournament = %+v, want Winter Cup by Organiser, started 2026-10-05 18:00 and not finished", tournament)
	}
	if mod := (cge.Player{ID: "c4a91f0e6d2b78a35e1f09c7d4b6a281", Login: "Mod"}); !slices.Equal(tournament.Moderators, []cge.Player{mod}) || tournament.Winner != nil {
		t.Errorf("Tournament's moderators = %+v and winner = %+v, want Mod alone and no winner", tournament.Moderators, tournament.Winner)
	}

	stages, err := a.Stages(ctx, 42)
	if err != nil {
		t.Fatalf("Stages: %v", err)
	}
	if len(stages) != 2 || stages[0].State != "finished" || stages[0].FinishedAt == nil || stages[1].Number != 2 || stages[1].FinishedAt != nil {
		t.Errorf("Stages = %+v, want stage 1 finished and stage 2 not", stages)
	}

	stage, err := a.Stage(ctx, 42, 2)
	if err != nil {
		t.Fatalf("Stage: %v", err)
	}
	player, other := cge.Player{ID: "3f9a0c5e1b7d42a8c6e0f19d2b4a7c35", Login: "Player"}, cge.Player{ID: "e27b5c90a14f6d38b2c0e9a7f15d4c63", Login: "Other"}
	if len(stage.Groups) != 2 || stage.Groups[0].Standings[0].Player != player || stage.Groups[0].Standings[0].Points != 12 ||
		stage.Groups[1].Type != "bye" || !slices.Equal(stage.Groups[1].Players, []cge.Player{other}) {
		t.Errorf("Stage's groups = %+v, want Group A led by Player on 12 points and a bye group of Other", stage.Groups)
	}

	if set := stage.Settings; set == nil || set.GamesPerPlayer[4] != 3 || !slices.Equal(set.Scoring[4], []float64{6, 3, 1, 0}) || set.TimeoutPenalty != -2 ||
		!set.IgnoreAI || !slices.Equal(set.Tiebreakers.ThreePlusPlayers, []string{"positions", "winnerScore"}) || set.WinnerScoreMinimum != nil {
		t.Errorf("Stage's settings = %+v, want 3 four-player games each on 6-3-1-0, -2 for a timeout, AI ignored, ties by positions then winnerScore", set)
	}

	groups, err := a.StageGames(ctx, 42, 2)
	if err != nil {
		t.Fatalf("StageGames: %v", err)
	}
	if len(groups) != 1 || len(groups[0].Games) != 2 {
		t.Fatalf("StageGames = %+v, want Group A's two games", groups)
	}
	if stage.Groups[0].ID != 1873 || groups[0].ID != 1873 {
		t.Errorf("Group A's id is %d in the stage and %d with its games, want CGE's 1873 in both", stage.Groups[0].ID, groups[0].ID)
	}
	played, prepared := groups[0].Games[0], groups[0].Games[1]
	if played.Name != "Group A - Game 1" || played.ShareCode != "KALOBE" || played.FinishedAt == nil ||
		played.Players[0].Player == nil || *played.Players[0].Player != player ||
		played.Players[0].Standing == nil || *played.Players[0].Standing != 1 || *played.Players[0].Score != 187 {
		t.Errorf("the played game = %+v, want Group A - Game 1, KALOBE, won by Player on 187", played)
	}
	deleted := cge.Player{ID: "5d0c8e2a9f71b46c03e8d5a1b7f4c962"}
	if seat := played.Players[1]; seat.Player == nil || *seat.Player != deleted || seat.Result != "timed_out" || seat.Standing != nil || seat.Score != nil {
		t.Errorf("the deleted account's seat = %+v, want its id with no login, timed out, no standing or score", seat)
	}
	if seat := played.Players[2]; seat.Player != nil {
		t.Errorf("the seat without an account = %+v, want no player", seat)
	}
	if prepared.State != "prepared" || prepared.ShareCode != "" || prepared.FinishedAt != nil || prepared.Players[0].Result != "" {
		t.Errorf("the prepared game = %+v, want no code, finish or result", prepared)
	}
}

func TestTheNamesOfGroupsAndGamesLoseTheWhiteSpaceAroundThem(t *testing.T) {
	answers := map[string]string{
		"/api/v1/tournaments/42/stages/1": `{"number": 1, "state": "finished", "groups": [{"id": 1, "name": "Group 184\n", "type": "regular", "standings": []}, {"id": 2, "name": " ", "type": "regular", "standings": []}]}`,
		"/api/v1/tournaments/42/stages/1/games": `{"groups": [{"id": 1, "name": "Group 184\n", "games": [
			{"name": "Winter  Cup Group 184\n game 4 ", "state": "cancelled", "finished_at": null, "share_code": null, "players": []}]}]}`,
	}
	s := shared(t, func(_ int, w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(answers[r.URL.RequestURI()]))
	})
	a := app(t, s, nil)

	stage, err := a.Stage(context.Background(), 42, 1)
	if err != nil {
		t.Fatalf("Stage: %v", err)
	}
	if len(stage.Groups) != 2 || stage.Groups[0].Name != "Group 184" || stage.Groups[1].Name != "" {
		t.Errorf("the stage's groups = %+v, want them named \"Group 184\" and \"\"", stage.Groups)
	}
	games, err := a.StageGames(context.Background(), 42, 1)
	if err != nil {
		t.Fatalf("StageGames: %v", err)
	}
	if len(games) != 1 || games[0].Name != "Group 184" || games[0].Games[0].Name != "Winter  Cup Group 184\n game 4" {
		t.Errorf("the games' group = %+v, want it named \"Group 184\" and its game's name trimmed at both ends only", games)
	}
}

func TestAGroupWithNoIDIsRefused(t *testing.T) {
	s := shared(t, func(_ int, w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"groups": [{"name": "Group A", "type": "regular", "games": []}]}`))
	})
	a := app(t, s, nil)

	if got, err := a.Stage(context.Background(), 42, 1); err == nil {
		t.Errorf("Stage of a group with no id = %+v and no error, want an error", got)
	}
	if got, err := a.StageGames(context.Background(), 42, 1); err == nil {
		t.Errorf("StageGames of a group with no id = %+v and no error, want an error", got)
	}
}

func TestRequestsAreASecondApart(t *testing.T) {
	s := shared(t, func(_ int, w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data": []}`))
	})
	var pauses []time.Duration
	a := app(t, s, &pauses)
	for range 3 {
		if _, err := a.Stages(context.Background(), 42); err != nil {
			t.Fatalf("Stages: %v", err)
		}
	}
	if want := []time.Duration{time.Second, time.Second}; !slices.Equal(pauses, want) {
		t.Errorf("three requests paused %v, want %v between them", pauses, want)
	}
	if got := a.Requests(); got != 3 {
		t.Errorf("Requests = %d, want 3", got)
	}
}

func TestARefusedRequest(t *testing.T) {
	tooMany := func(after string) func(http.ResponseWriter) {
		return func(w http.ResponseWriter) {
			if after != "" {
				w.Header().Set("Retry-After", after)
			}
			w.WriteHeader(http.StatusTooManyRequests)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": "too_many_requests"}})
		}
	}
	status := func(code int) func(http.ResponseWriter) {
		return func(w http.ResponseWriter) { w.WriteHeader(code) }
	}
	ok := func(w http.ResponseWriter) { _, _ = w.Write([]byte(`{"data": []}`)) }
	tests := []struct {
		name       string
		answers    []func(http.ResponseWriter)
		wantErr    bool
		wantPauses []time.Duration
		wantAsked  int
	}{
		{"too many, then answered: waits as long as CGE says", []func(http.ResponseWriter){tooMany("7"), ok}, false, []time.Duration{7 * time.Second}, 2},
		{"too many with no wait given: waits a minute", []func(http.ResponseWriter){tooMany(""), ok}, false, []time.Duration{time.Minute}, 2},
		{"too many with a wait of hours: waits five minutes", []func(http.ResponseWriter){tooMany("86400"), ok}, false, []time.Duration{5 * time.Minute}, 2},
		{"too many four times: gives up", []func(http.ResponseWriter){tooMany("1"), tooMany("1"), tooMany("1"), tooMany("1"), ok}, true,
			[]time.Duration{time.Second, time.Second, time.Second}, 4},
		{"not shared with us: no retry", []func(http.ResponseWriter){status(http.StatusNotFound), ok}, true, nil, 1},
		{"an answer that is not JSON", []func(http.ResponseWriter){func(w http.ResponseWriter) { _, _ = w.Write([]byte(`<html>`)) }}, true, nil, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := shared(t, func(n int, w http.ResponseWriter, _ *http.Request) { tt.answers[n](w) })
			var pauses []time.Duration
			a := app(t, s, &pauses)
			_, err := a.Stages(context.Background(), 42)
			if (err != nil) != tt.wantErr {
				t.Errorf("Stages = %v, want an error %v", err, tt.wantErr)
			}
			if !slices.Equal(pauses, tt.wantPauses) {
				t.Errorf("paused %v, want %v", pauses, tt.wantPauses)
			}
			if got := a.Requests(); got != tt.wantAsked {
				t.Errorf("Requests = %d, want %d", got, tt.wantAsked)
			}
		})
	}
}

func TestNewAppRefusesAConfigThatCouldLeakTheSecret(t *testing.T) {
	pause := func(context.Context, time.Duration) error { return nil }
	tests := []struct {
		name string
		cfg  cge.Config
		ok   bool
	}{
		{"CGE's own address", cge.Config{ClientID: "test-client", ClientSecret: "test-secret"}, true},
		{"a stub on this machine", cge.Config{ClientID: "test-client", ClientSecret: "test-secret", URL: "http://127.0.0.1:9000"}, true},
		{"no client id", cge.Config{ClientSecret: "test-secret"}, false},
		{"no client secret", cge.Config{ClientID: "test-client"}, false},
		{"another site as CGE", cge.Config{ClientID: "test-client", ClientSecret: "test-secret", URL: "https://account.czechgames.com.example.test"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := cge.NewApp(tt.cfg, http.DefaultClient, pause); (err == nil) != tt.ok {
				t.Errorf("NewApp = %v, want accepted %v", err, tt.ok)
			}
		})
	}
}

func TestAStagesPlayersAreReadInCGEsOrder(t *testing.T) {
	var asked string
	s := shared(t, func(_ int, w http.ResponseWriter, r *http.Request) {
		asked = r.URL.RequestURI()
		_, _ = w.Write([]byte(`{"data": [
			{"player": {"id": "3f9a0c5e1b7d42a8c6e0f19d2b4a7c35", "login": "Player"}, "status": "joined", "changed_at": "2026-10-02T09:14:00Z"},
			{"player": {"id": "e27b5c90a14f6d38b2c0e9a7f15d4c63", "login": null}, "status": "waiting", "changed_at": "2026-10-03T17:40:12Z"}]}`))
	})
	got, err := app(t, s, nil).StagePlayers(context.Background(), 42, 2)
	if err != nil {
		t.Fatalf("StagePlayers: %v", err)
	}
	want := []cge.StagePlayer{
		{Player: cge.Player{ID: "3f9a0c5e1b7d42a8c6e0f19d2b4a7c35", Login: "Player"}, Status: "joined", ChangedAt: time.Date(2026, 10, 2, 9, 14, 0, 0, time.UTC)},
		{Player: cge.Player{ID: "e27b5c90a14f6d38b2c0e9a7f15d4c63"}, Status: "waiting", ChangedAt: time.Date(2026, 10, 3, 17, 40, 12, 0, time.UTC)},
	}
	if !slices.Equal(got, want) {
		t.Errorf("StagePlayers = %+v, want %+v", got, want)
	}
	if asked != "/api/v1/tournaments/42/stages/2/players" {
		t.Errorf("StagePlayers asked for %q, want /api/v1/tournaments/42/stages/2/players", asked)
	}
}

func TestAStagesPlayersAreRefused(t *testing.T) {
	cases := []struct{ name, answer string }{
		{"with a status CGE's description lacks", `{"data": [{"player": {"id": "3f9a0c5e1b7d42a8c6e0f19d2b4a7c35", "login": "Player"}, "status": "maybe", "changed_at": "2026-10-02T09:14:00Z"}]}`},
		{"with a player without an id", `{"data": [{"player": {"id": "", "login": "Player"}, "status": "joined", "changed_at": "2026-10-02T09:14:00Z"}]}`},
		{"with a player listed twice", `{"data": [
			{"player": {"id": "3f9a0c5e1b7d42a8c6e0f19d2b4a7c35", "login": "Player"}, "status": "joined", "changed_at": "2026-10-02T09:14:00Z"},
			{"player": {"id": "3f9a0c5e1b7d42a8c6e0f19d2b4a7c35", "login": "Player"}, "status": "waiting", "changed_at": "2026-10-02T09:14:00Z"}]}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := shared(t, func(_ int, w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(c.answer)) })
			if got, err := app(t, s, nil).StagePlayers(context.Background(), 42, 2); err == nil {
				t.Errorf("StagePlayers = %+v, want an error", got)
			}
		})
	}
}
