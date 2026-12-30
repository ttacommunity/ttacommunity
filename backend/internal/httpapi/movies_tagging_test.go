package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"ttacommunity/backend/internal/store"
)

func (f *fakeRatings) GameCandidates(_ context.Context, q store.GameCandidatesQuery) ([]store.GameCandidate, error) {
	f.calls++
	f.gotCandidates = q
	return []store.GameCandidate{{
		GameID: 41, Date: time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC), Code: "ABCDEFGHIJ", Tournament: "worlds",
		TournamentName: "World Championship", Season: "2024", Stage: "Stage 4", Group: "Lower 12", Number: 3, OrderMatches: true,
		Seats: []store.CandidateSeat{{Name: "cat", Start: 1, Place: 3, Score: 101}, {Name: "ann", Start: 0, Place: 1, Score: 250}},
	}}, nil
}

func (readsOnly) GameCandidates(_ context.Context, _ store.GameCandidatesQuery) ([]store.GameCandidate, error) {
	return nil, nil
}

func (f *fakeAdmins) SetVideoTagging(_ context.Context, videoID string, vt store.VideoTagging, _ time.Time) error {
	if f.moviesErr != nil {
		return f.moviesErr
	}
	game := "none"
	if vt.GameID != nil {
		game = fmt.Sprint(*vt.GameID)
	}
	f.notes = append(f.notes, fmt.Sprintf("tagging %s: %s, game %s, players %s, code %q, by %s, %q", videoID, strings.Join(vt.Tags, "+"), game,
		strings.Join(vt.Players, "+"), vt.Code, vt.By, vt.Note))
	return nil
}

func (f *fakeAdmins) LinkWaitingVideos(_ context.Context) (int, int, error) {
	if f.moviesErr != nil {
		return 0, 0, f.moviesErr
	}
	f.notes = append(f.notes, "recheck")
	return 5, 2, nil
}

func TestMoviesPassesTheFiltersToTheStore(t *testing.T) {
	tests := []struct {
		name string
		path string
		want store.MoviesQuery
	}{
		{"tags", "/v1/movies?tag=commentary&tag=3p", store.MoviesQuery{Page: 1, Tags: []string{"commentary", "3p"}}},
		{"a tournament's season and stage", "/v1/movies?tournament=worlds&season=2024&stage=Stage%204",
			store.MoviesQuery{Page: 1, Tournament: "worlds", Season: "2024", Stage: "Stage 4"}},
		{"players, trimmed", "/v1/movies?players=%20ann%20&players=bob", store.MoviesQuery{Page: 1, Players: []string{"ann", "bob"}}},
		{"one game", "/v1/movies?game=41", store.MoviesQuery{Page: 1, Game: 41}},
		{"one Pulse match", "/v1/movies?pulse_match=7", store.MoviesQuery{Page: 1, PulseMatch: 7}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeRatings{}
			rec, _ := serve(t, f, tt.path)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s = %d %s", tt.path, rec.Code, rec.Body)
			}
			if fmt.Sprint(f.gotMovies) != fmt.Sprint(tt.want) {
				t.Errorf("GET %s: got query = %+v, want %+v", tt.path, f.gotMovies, tt.want)
			}
		})
	}
}

func TestMoviesRefusesBadFilters(t *testing.T) {
	tests := []struct {
		name string
		path string
	}{
		{"a tag not on the list", "/v1/movies?tag=invented"},
		{"a tag no longer offered", "/v1/movies?tag=own%20game"},
		{"cast, now commentary", "/v1/movies?tag=cast"},
		{"a season without a tournament", "/v1/movies?season=2024"},
		{"a stage without a season", "/v1/movies?tournament=worlds&stage=Stage%204"},
		{"a blank tournament", "/v1/movies?tournament=%20"},
		{"a tournament too long", "/v1/movies?tournament=" + strings.Repeat("a", 101)},
		{"five players", "/v1/movies?players=a&players=b&players=c&players=d&players=e"},
		{"a blank player", "/v1/movies?players=ann&players=%20"},
		{"a player name too long", "/v1/movies?players=" + strings.Repeat("a", 201)},
		{"game zero", "/v1/movies?game=0"},
		{"Pulse match zero", "/v1/movies?pulse_match=0"},
		{"a game and a Pulse match", "/v1/movies?game=41&pulse_match=7"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeRatings{}
			rec, _ := serve(t, f, tt.path)
			if rec.Code != http.StatusBadRequest {
				t.Errorf("GET %s = %d, want 400", tt.path, rec.Code)
			}
			if f.calls != 0 {
				t.Errorf("GET %s reached the store", tt.path)
			}
		})
	}
}

func TestMoviesForAnUnknownFilterIsNotFound(t *testing.T) {
	for _, err := range []error{store.ErrTournamentNotFound, store.ErrNoGame, store.ErrNoPlayer} {
		rec, _ := serve(t, &fakeRatings{moviesErr: err}, "/v1/movies?tournament=nope")
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET /v1/movies when the store says %v = %d, want 404", err, rec.Code)
		}
	}
}

func TestMoviesFeedCarriesTagsGamesAndTournaments(t *testing.T) {
	rec, _ := serve(t, &fakeRatings{}, "/v1/movies")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/movies = %d %s", rec.Code, rec.Body)
	}
	wantJSON(t, rec.Body.Bytes(), "videos.0", `{"tags": ["review", "3p"]}`)
	wantJSON(t, rec.Body.Bytes(), "videos.0.game", `{"match_id": 41, "tournament": "worlds", "season": "2024", "game": 3, "players": ["cat", "ann", "bob"]}`)
	wantJSON(t, rec.Body.Bytes(), "videos.1", `{"tags": [], "game": null}`)
	wantJSON(t, rec.Body.Bytes(), "tournaments.0", `{"tournament": "worlds", "name": "World Championship", "season": "2024", "stage": "Stage 4", "videos": 1}`)
}

func TestAnAdminSetsAVideosTagging(t *testing.T) {
	const site, owner, org = "https://ttac-admin.example", "111111111111111111", "222222222222222222"
	tests := []struct {
		name     string
		who      string
		body     string
		storeErr error
		want     int
		wantNote string
	}{
		{"tags and a game", owner, `{"tags": ["commentary", "3p"], "match_id": 41, "by": "tagger", "note": "frame at 10:00"}`, nil,
			http.StatusNoContent, `tagging vid00000001: commentary+3p, game 41, players , code "", by tagger, "frame at 10:00"`},
		{"no game", owner, `{"tags": ["guide"], "match_id": null, "by": "admin"}`, nil,
			http.StatusNoContent, `tagging vid00000001: guide, game none, players , code "", by admin, ""`},
		{"players and a code, trimmed", owner, `{"tags": [], "match_id": null, "players": [" cat ", "ann"], "share_code": " abcdefghij ", "by": "tagger"}`, nil,
			http.StatusNoContent, `tagging vid00000001: , game none, players cat+ann, code "abcdefghij", by tagger, ""`},
		{"five players", owner, `{"tags": [], "match_id": null, "players": ["a", "b", "c", "d", "e"], "by": "admin"}`, nil, http.StatusBadRequest, ""},
		{"a blank player", owner, `{"tags": [], "match_id": null, "players": ["a", " "], "by": "admin"}`, nil, http.StatusBadRequest, ""},
		{"a code that is not one", owner, `{"tags": [], "match_id": null, "share_code": "x", "by": "admin"}`, store.ErrBadCode, http.StatusBadRequest, ""},
		{"not an admin", org, `{"tags": [], "match_id": null, "by": "admin"}`, nil, http.StatusForbidden, ""},
		{"a tag not on the list", owner, `{"tags": ["invented"], "match_id": null, "by": "admin"}`, nil, http.StatusBadRequest, ""},
		{"a tag no longer offered", owner, `{"tags": ["own game"], "match_id": null, "by": "admin"}`, nil, http.StatusBadRequest, ""},
		{"cast, now commentary", owner, `{"tags": ["cast"], "match_id": null, "by": "admin"}`, nil, http.StatusBadRequest, ""},
		{"nobody decided", owner, `{"tags": [], "match_id": null, "by": "someone"}`, nil, http.StatusBadRequest, ""},
		{"a tag twice", owner, `{"tags": ["commentary", "commentary"], "match_id": null, "by": "admin"}`, nil, http.StatusBadRequest, ""},
		{"a note too long", owner, `{"tags": [], "match_id": null, "by": "admin", "note": "` + strings.Repeat("a", 501) + `"}`, nil, http.StatusBadRequest, ""},
		{"an unknown video", owner, `{"tags": [], "match_id": null, "by": "admin"}`, store.ErrNoVideo, http.StatusNotFound, ""},
		{"an unknown game", owner, `{"tags": [], "match_id": 9, "by": "admin"}`, store.ErrNoGame, http.StatusBadRequest, ""},
		{"the tagger after an admin", owner, `{"tags": [], "match_id": null, "by": "tagger"}`, store.ErrAdminTagged, http.StatusConflict, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeAdmins{moviesErr: tt.storeErr}
			rec := adminDoAs(t, f, tt.who, http.MethodPut, "/v1/admin/movies/videos/vid00000001/tagging", site, tt.body)
			if rec.Code != tt.want {
				t.Fatalf("PUT tagging = %d %s, want %d", rec.Code, rec.Body, tt.want)
			}
			got := ""
			for _, n := range f.notes {
				if strings.HasPrefix(n, "tagging") {
					got = n
				}
			}
			if got != tt.wantNote {
				t.Errorf("got store call %q, want %q", got, tt.wantNote)
			}
		})
	}
}

func TestAnAdminAsksForAGamesCandidates(t *testing.T) {
	const owner, org = "111111111111111111", "222222222222222222"
	f := &fakeRatings{}
	rec := adminDoWith(t, f, &fakeAdmins{}, owner, http.MethodGet,
		"/v1/admin/movies/game-candidates?players=cat&players=%20ann%20&near=2024-03-12&tournament=worlds", "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET game-candidates = %d %s", rec.Code, rec.Body)
	}
	if got := fmt.Sprintf("%v %s %s", f.gotCandidates.Players, f.gotCandidates.Near.Format(time.DateOnly), f.gotCandidates.Tournament); got != "[cat ann] 2024-03-12 worlds" {
		t.Errorf("got query %q, want [cat ann] 2024-03-12 worlds", got)
	}
	wantJSON(t, rec.Body.Bytes(), "0", `{"match_id": 41, "date": "2024-03-01", "replay_code": "ABCDEFGHIJ", "game": 3, "order_matches": true}`)
	wantJSON(t, rec.Body.Bytes(), "0.seats.0", `{"name": "cat", "start": 1, "place": 3, "score": 101}`)
	wantJSON(t, rec.Body.Bytes(), "0.seats.1", `{"start": null}`)

	for _, tt := range []struct{ name, who, path string }{
		{"not an admin", org, "/v1/admin/movies/game-candidates?players=cat"},
		{"five players", owner, "/v1/admin/movies/game-candidates?players=a&players=b&players=c&players=d&players=e"},
		{"a blank player", owner, "/v1/admin/movies/game-candidates?players=%20"},
		{"no players", owner, "/v1/admin/movies/game-candidates"},
	} {
		f := &fakeRatings{}
		rec := adminDoWith(t, f, &fakeAdmins{}, tt.who, http.MethodGet, tt.path, "", "")
		if rec.Code != http.StatusForbidden && rec.Code != http.StatusBadRequest {
			t.Errorf("%s: GET = %d, want 403 or 400", tt.name, rec.Code)
		}
		if f.calls != 0 {
			t.Errorf("%s: reached the store", tt.name)
		}
	}
}

func TestAnAdminRechecksTheVideosWaitingForTheirGames(t *testing.T) {
	const site, owner, org = "https://ttac-admin.example", "111111111111111111", "222222222222222222"
	f := &fakeAdmins{}
	rec := adminDoAs(t, f, owner, http.MethodPost, "/v1/admin/movies/recheck", site, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("POST recheck = %d %s", rec.Code, rec.Body)
	}
	wantJSON(t, rec.Body.Bytes(), "", `{"checked": 5, "linked": 2}`)
	if len(f.audits) != 1 {
		t.Errorf("got %d audit rows, want 1", len(f.audits))
	}
	for _, tt := range []struct{ name, who, origin string }{{"not an admin", org, site}, {"another site", owner, "https://evil.example"}} {
		f := &fakeAdmins{}
		if rec := adminDoAs(t, f, tt.who, http.MethodPost, "/v1/admin/movies/recheck", tt.origin, ""); rec.Code != http.StatusForbidden {
			t.Errorf("%s: POST recheck = %d, want 403", tt.name, rec.Code)
		}
		if len(f.notes) != 0 {
			t.Errorf("%s: reached the store", tt.name)
		}
	}
}

func TestTheFeedAndAdminShowWhatAVideoKnowsOfItsGame(t *testing.T) {
	rec, _ := serve(t, &fakeRatings{}, "/v1/movies")
	wantJSON(t, rec.Body.Bytes(), "videos.1", `{"players": ["dan", "eve"], "share_code": "ABCDEFGHIJ"}`)
	wantJSON(t, rec.Body.Bytes(), "videos.0", `{"players": [], "share_code": null}`)

	a := adminDoAs(t, &fakeAdmins{}, "111111111111111111", http.MethodGet, "/v1/admin/movies/channels", "", "")
	wantJSON(t, a.Body.Bytes(), "videos.0.tagging", `{"tags": ["commentary"], "match_id": null, "players": ["dan"], "share_code": "ABCDEFGHIJ", "by": "admin", "note": "read"}`)
}
