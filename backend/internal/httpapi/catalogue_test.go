package httpapi

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"ttacommunity/backend/internal/store"
)

type fakeCatalogue struct {
	fakeRatings
	view                store.CatalogueView
	tournament          store.CatalogueTournament
	games               store.CatalogueGames
	bracket             store.SeasonBracket
	gotSeason           string
	podiums             []store.RecentPodium
	err                 error
	gotSlug             string
	groups              []store.StageGroup
	tables              store.SeasonTables
	gotStage            [2]string
	gotFilter           store.CatalogueGamesFilter
	gotPlayed, gotShown int
}

func (f *fakeCatalogue) RecentPodiums(_ context.Context, run int64, played, shown int) ([]store.RecentPodium, error) {
	f.calls++
	f.gotRun, f.gotPlayed, f.gotShown = run, played, shown
	return f.podiums, f.err
}

func (f *fakeCatalogue) CatalogueGames(_ context.Context, run int64, slug string, filter store.CatalogueGamesFilter) (store.CatalogueGames, error) {
	f.calls++
	f.gotRun, f.gotSlug, f.gotFilter = run, slug, filter
	return f.games, f.err
}

func (f *fakeCatalogue) SeasonBracket(_ context.Context, run int64, slug, season string) (store.SeasonBracket, error) {
	f.calls++
	f.gotRun, f.gotSlug, f.gotSeason = run, slug, season
	return f.bracket, f.err
}

func (f *fakeCatalogue) Catalogue(_ context.Context, run int64) (store.CatalogueView, error) {
	f.calls++
	f.gotRun = run
	return f.view, f.err
}

func (f *fakeCatalogue) CatalogueStageGroups(_ context.Context, run int64, slug, season, stage string) ([]store.StageGroup, error) {
	f.calls++
	f.gotRun, f.gotSlug, f.gotStage = run, slug, [2]string{season, stage}
	return f.groups, f.err
}

func (f *fakeCatalogue) SeasonTables(_ context.Context, run int64, slug, season string, stage *string) (store.SeasonTables, error) {
	f.calls++
	f.gotRun, f.gotSlug, f.gotStage = run, slug, [2]string{season}
	if stage != nil {
		f.gotStage[1] = *stage
	}
	return f.tables, f.err
}

func (f *fakeCatalogue) CatalogueTournament(_ context.Context, run int64, slug string) (store.CatalogueTournament, error) {
	f.calls++
	f.gotRun, f.gotSlug = run, slug
	return f.tournament, f.err
}

func span(games, players int, first, last string) store.GameSpan {
	parse := func(s string) time.Time { d, _ := time.Parse(time.DateOnly, s); return d }
	return store.GameSpan{Games: games, Players: players, First: parse(first), Last: parse(last)}
}

func TestCatalogue(t *testing.T) {
	finished, _ := time.Parse(time.DateOnly, "2025-11-19")
	current, total, state := 3, 8, "running"
	f := &fakeCatalogue{view: store.CatalogueView{
		Tournaments: []store.CatalogueEntry{
			{Slug: "intermezzo", Name: "Intermezzo", Seasons: 30, Rankings: []string{"community"}, Bracket: true, Span: span(25342, 1900, "2019-03-10", "2026-05-31")},
		},
		CGE: []store.CGEEntry{
			{ID: 5373, Name: "Nations Cup", Status: "finished", Finished: &finished, Tournament: "nations_cup"},
			{ID: 5982, Name: "Snail Cup", Status: "running", State: &state, CurrentStage: &current, StagesTotal: &total},
		},
	}}
	rec, _ := serve(t, f, "/v1/runs/7/catalogue")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET catalogue = %d %s", rec.Code, rec.Body)
	}
	body := rec.Body.Bytes()
	wantJSON(t, body, "run_id", `7`)
	wantJSON(t, body, "cge_tournaments.0", `{"cge_tournament":5373,"finished":"2025-11-19","name":"Nations Cup","organiser":"","rated":false,
		"started":null,"status":"finished","tournament":"nations_cup","url":"https://account.czechgames.com/tournaments/detail/5373",
		"state":null,"current_stage":null,"stages_total":null}`)
	wantJSON(t, body, "cge_tournaments.1", `{"cge_tournament":5982,"state":"running","current_stage":3,"stages_total":8}`)
	wantJSON(t, body, "tournaments", `[{"slug":"intermezzo","name":"Intermezzo","first_game":"2019-03-10","last_game":"2026-05-31",
		"games":25342,"players":1900,"seasons":30,"rankings":["community"],"bracket":true}]`)
	if rec.Header().Get("Cache-Control") != "public, max-age=300" || f.gotRun != 7 {
		t.Errorf("GET catalogue: Cache-Control %q, asked run %d", rec.Header().Get("Cache-Control"), f.gotRun)
	}
}

func TestCatalogueEmptyIsAnArray(t *testing.T) {
	rec, _ := serve(t, &fakeCatalogue{}, "/v1/runs/7/catalogue")
	if !strings.Contains(rec.Body.String(), `"tournaments":[]`) || !strings.Contains(rec.Body.String(), `"cge_tournaments":[]`) {
		t.Errorf("GET an empty catalogue: %s, want an empty array", rec.Body.String())
	}
}

func TestCatalogueTournament(t *testing.T) {
	finished, _ := time.Parse(time.DateOnly, "2025-02-24")
	f := &fakeCatalogue{tournament: store.CatalogueTournament{Slug: "wimbledon", Name: "Wimbledon", Seasons: []store.CatalogueSeason{{
		Label: "2024", InChampions: true, Bracket: true, Span: span(632, 128, "2024-07-01", "2025-02-24"),
		Stages: []store.CatalogueStage{{Label: "Stage 7", Span: span(5, 2, "2025-02-03", "2025-02-24"), Note: "Played at the club."}},
		Podium: []store.PodiumPlace{{Place: 1, Name: "sora", Finished: finished, Source: "CGE /tournaments/detail/4991/7"}},
		CGE:    []store.CGELink{{Tournament: 4991}, {Tournament: 19, Season: 20}},
		Note:   "The first held in two halves.", Organiser: "Ember_Wolf",
	}}, Ladder: true, TopTierWins: []store.LadderWin{{Name: "wren", Wins: 10, Source: "Hall of Fame"}, {Name: "Grebe", Wins: 3.5, Source: "Hall of Fame"}},
		Players: []string{"Grebe", "sora"}, Rules: []store.EditionRules{{CGETournament: 4991, Name: "Wimbledon 2024", Description: "2p knock-out."}}, Bracket: true}}
	rec, _ := serve(t, f, "/v1/runs/7/catalogue/wimbledon")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET a tournament = %d %s", rec.Code, rec.Body)
	}
	body := rec.Body.Bytes()
	wantJSON(t, body, "run_id", `7`)
	wantJSON(t, body, "slug", `"wimbledon"`)
	wantJSON(t, body, "name", `"Wimbledon"`)
	wantJSON(t, body, "ladder", `true`)
	wantJSON(t, body, "bracket", `true`)
	wantJSON(t, body, "players", `["Grebe","sora"]`)
	wantJSON(t, body, "rules", `[{"cge_tournament":4991,"description":"2p knock-out.","name":"Wimbledon 2024",
		"url":"https://account.czechgames.com/tournaments/detail/4991"}]`)
	wantJSON(t, body, "seasons.0", `{"label":"2024","first_game":"2024-07-01","last_game":"2025-02-24","games":632,"players":128,
		"note":"The first held in two halves.", "organiser":"Ember_Wolf",
		"cge_pages":["https://account.czechgames.com/tournaments/detail/4991","https://account.czechgames.com/tournaments/detail/19/20"]}`)
	wantJSON(t, body, "seasons.0.bracket", `true`)
	wantJSON(t, body, "seasons.0.podium", `[{"final":"","finished":"2025-02-24","name":"sora","place":1,"source":"CGE /tournaments/detail/4991/7"}]`)
	wantJSON(t, body, "seasons.0.stages", `[{"first_game":"2025-02-03","games":5,"label":"Stage 7","last_game":"2025-02-24",
		"note":"Played at the club.","players":2,"progress":null}]`)
	wantJSON(t, body, "top_tier_wins", `[{"name":"wren","source":"Hall of Fame","wins":10},{"name":"Grebe","source":"Hall of Fame","wins":3.5}]`)
	wantJSON(t, body, "stories", `[]`)
	wantJSON(t, body, "game_records", `[]`)
	if rec.Header().Get("Cache-Control") != "public, max-age=300" || f.gotRun != 7 || f.gotSlug != "wimbledon" {
		t.Errorf("GET a tournament: Cache-Control %q; asked run %d, %q", rec.Header().Get("Cache-Control"), f.gotRun, f.gotSlug)
	}
}

func TestRecentPodiums(t *testing.T) {
	finished, _ := time.Parse(time.DateOnly, "2025-02-24")
	f := &fakeCatalogue{podiums: []store.RecentPodium{
		{Slug: "wimbledon", Name: "Wimbledon", Season: "2024", Finished: finished,
			Podium: []store.PodiumPlace{{Place: 1, Name: "sora", Finished: finished, Source: "CGE"}}},
		{Slug: "slow_burn", Name: "Slow Burn", Season: "3", SeasonName: "Edition", Finished: finished, Podium: []store.PodiumPlace{}},
	}}
	rec, _ := serve(t, f, "/v1/runs/7/podiums")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET podiums = %d %s", rec.Code, rec.Body)
	}
	body := rec.Body.Bytes()
	wantJSON(t, body, "run_id", `7`)
	wantJSON(t, body, "podiums.0", `{"slug":"wimbledon","name":"Wimbledon","season":"2024","season_name":"Season","finished":"2025-02-24",
		"podium":[{"final":"","finished":"2025-02-24","name":"sora","place":1,"source":"CGE"}]}`)
	wantJSON(t, body, "podiums.1.season_name", `"Edition"`)
	if rec.Header().Get("Cache-Control") != "public, max-age=300" || f.gotRun != 7 || f.gotPlayed != 12 || f.gotShown != 8 {
		t.Errorf("GET podiums: Cache-Control %q; asked run %d for %d of the %d played last, want 8 of 12",
			rec.Header().Get("Cache-Control"), f.gotRun, f.gotShown, f.gotPlayed)
	}
}

func TestRecentPodiumsEmptyIsAnArray(t *testing.T) {
	rec, _ := serve(t, &fakeCatalogue{}, "/v1/runs/7/podiums")
	if !strings.Contains(rec.Body.String(), `"podiums":[]`) {
		t.Errorf("GET no podiums: %s, want an empty array", rec.Body.String())
	}
}

func TestCatalogueTournamentNamesItsSeasonsAndStages(t *testing.T) {
	for _, tt := range []struct {
		name, season, stage, wantSeason, wantStage string
	}{
		{"the defaults", "", "", `"Season"`, `"Stage"`},
		{"its own words", "Edition", "Season", `"Edition"`, `"Season"`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeCatalogue{tournament: store.CatalogueTournament{Slug: "slow_burn", Name: "Slow Burn", SeasonName: tt.season, StageName: tt.stage}}
			rec, _ := serve(t, f, "/v1/runs/7/catalogue/slow_burn")
			wantJSON(t, rec.Body.Bytes(), "season_name", tt.wantSeason)
			wantJSON(t, rec.Body.Bytes(), "stage_name", tt.wantStage)
		})
	}
}

func TestCatalogueGames(t *testing.T) {
	d, _ := time.Parse(time.DateOnly, "2025-02-24")
	f := &fakeCatalogue{games: store.CatalogueGames{Total: 2, Coded: 1, Page: 1, Pages: 1, Groups: []string{"Final"}, Games: []store.CatalogueGame{
		{ID: 9, Date: d, Season: "2024", Stage: "Stage 7", Group: "Final", Game: 1, State: "played", Code: "HEKANUJIMA", Videos: 2,
			Seats:  []store.GameSeat{{Name: "alder440", Score: 112, Outcome: "finished"}, {Name: "kittiwake", Score: -5, Outcome: "timed_out"}},
			Ruling: &store.GameRuling{Reason: "The last move did not count", Points: []float64{2, 5}}},
		{ID: 8, Date: d, Season: "2024", Stage: "Stage 7", CGEName: "Stage 7B Game 1", State: "never_played", Seats: []store.GameSeat{{Name: "ann", Score: 0}}},
	}}}
	rec, _ := serve(t, f, "/v1/runs/7/catalogue/wimbledon/games?season=2024&stage=Stage+7&group=Final&player=alder440&coded=true&state=played&page=2&game=9")
	want := `{"coded":1,"games":[` +
		`{"cge_name":null,"date":"2025-02-24","game":1,"group":"Final","match_id":9,"rated":false,"replay_code":"HEKANUJIMA","ruling":{"points":[2,5],"reason":"The last move did not count"},"season":"2024",` +
		`"seats":[{"name":"alder440","outcome":"finished","score":112},{"name":"kittiwake","outcome":"timed_out","score":-5}],"stage":"Stage 7","state":"played","videos":2},` +
		`{"cge_name":"Stage 7B Game 1","date":"2025-02-24","game":null,"group":"","match_id":8,"rated":false,"replay_code":null,"ruling":null,"season":"2024",` +
		`"seats":[{"name":"ann","outcome":null,"score":0}],"stage":"Stage 7","state":"never_played","videos":0}],` +
		`"groups":["Final"],"page":1,"pages":1,"run_id":7,"slug":"wimbledon","total":2}`
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusOK || got != want {
		t.Errorf("GET games: %d %s\nwant 200 %s", rec.Code, got, want)
	}
	wantFilter := store.CatalogueGamesFilter{Season: "2024", Stage: "Stage 7", Group: "Final", Player: "alder440", Coded: true, State: "played", Page: 2, Game: 9}
	if rec.Header().Get("Cache-Control") != "public, max-age=300" || f.gotRun != 7 || f.gotSlug != "wimbledon" || f.gotFilter != wantFilter {
		t.Errorf("GET games: Cache-Control %q; asked run %d, %q, %+v", rec.Header().Get("Cache-Control"), f.gotRun, f.gotSlug, f.gotFilter)
	}
}

func TestCatalogueGamesDefaultsAndEmpty(t *testing.T) {
	f := &fakeCatalogue{games: store.CatalogueGames{Page: 1, Pages: 1}}
	rec, _ := serve(t, f, "/v1/runs/7/catalogue/wimbledon/games")
	if f.gotFilter != (store.CatalogueGamesFilter{Page: 1}) {
		t.Errorf("GET games with no filters asked %+v, want page 1 only", f.gotFilter)
	}
	if body := rec.Body.String(); !strings.Contains(body, `"games":[]`) || !strings.Contains(body, `"groups":[]`) {
		t.Errorf("GET no games: %s, want empty arrays", body)
	}
}

func TestSeasonBracket(t *testing.T) {
	six := 6.0
	f := &fakeCatalogue{bracket: store.SeasonBracket{Season: "2024", Rounds: []store.BracketRound{
		{Stage: "Stage 1", Groups: []store.BracketGroup{{Name: "group 1", Number: 1, State: "played", Seats: []store.BracketSeat{
			{Entrant: 1, Name: "ann", Place: 1, Points: &six, Outcome: "finished", Next: 1},
			{Entrant: 2, Name: "bob", Place: 4},
		}}}},
		{Stage: "Stage 2", Groups: []store.BracketGroup{{Name: "Final", Number: 1, State: "running", Seats: []store.BracketSeat{}}}},
	}}}
	rec, _ := serve(t, f, "/v1/runs/7/catalogue/wimbledon/bracket?season=2024")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET bracket = %d %s", rec.Code, rec.Body)
	}
	body := rec.Body.Bytes()
	wantJSON(t, body, "", `{"run_id": 7, "slug": "wimbledon", "season": "2024"}`)
	wantJSON(t, body, "rounds.0.groups.0", `{"name": "group 1", "number": 1, "state": "played"}`)
	wantJSON(t, body, "rounds.0.groups.0.seats.0", `{"entrant": 1, "name": "ann", "place": 1, "points": 6, "outcome": "finished", "next": 1}`)
	wantJSON(t, body, "rounds.0.groups.0.seats.1", `{"entrant": 2, "name": "bob", "place": 4, "next": 0}`)
	wantJSON(t, body, "rounds.1.groups.0.seats", `[]`)
	if rec.Header().Get("Cache-Control") != "public, max-age=300" || f.gotRun != 7 || f.gotSlug != "wimbledon" || f.gotSeason != "2024" {
		t.Errorf("GET bracket: Cache-Control %q; asked run %d, %q, %q", rec.Header().Get("Cache-Control"), f.gotRun, f.gotSlug, f.gotSeason)
	}
}

func TestSeasonBracketOfABlitzKnockout(t *testing.T) {
	f := &fakeCatalogue{bracket: store.SeasonBracket{Season: "2026", Live: true, Rounds: []store.BracketRound{
		{Stage: "Qualifiers", Qualifiers: true, Groups: []store.BracketGroup{{Name: "seed 1", Number: 1, State: "played", Seats: []store.BracketSeat{
			{Entrant: 1, Name: "ann", Seed: 1, Place: 1, Next: 1},
		}}}},
		{Stage: "Round 2", Groups: []store.BracketGroup{{Name: "match 1", Number: 1, State: "prepared", Seats: []store.BracketSeat{
			{Entrant: 1, Name: "ann", Seed: 1},
		}}}},
	}, ThirdPlace: &store.BracketGroup{Name: "third-place match", Number: 1, State: "prepared", Seats: []store.BracketSeat{{Entrant: 2, Name: "bob", Seed: 4}}}}}
	rec, _ := serve(t, f, "/v1/runs/7/catalogue/us_open/bracket?season=2026")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET bracket = %d %s", rec.Code, rec.Body)
	}
	body := rec.Body.Bytes()
	wantJSON(t, body, "rounds.0", `{"stage": "Qualifiers", "qualifiers": true}`)
	wantJSON(t, body, "rounds.1", `{"stage": "Round 2", "qualifiers": false}`)
	wantJSON(t, body, "rounds.0.groups.0.seats.0", `{"name": "ann", "seed": 1}`)
	wantJSON(t, body, "third_place", `{"name": "third-place match", "state": "prepared"}`)
	wantJSON(t, body, "third_place.seats.0", `{"name": "bob", "seed": 4}`)
	if got := rec.Header().Get("Cache-Control"); got != cacheCurrent {
		t.Errorf("a blitz bracket's Cache-Control = %q, want %q: its results change as they are recorded", got, cacheCurrent)
	}
}

func TestCatalogueRefusals(t *testing.T) {
	for path, msg := range map[string]string{
		"/v1/runs/0/catalogue":                                                     "bad parameter: run",
		"/v1/runs/0/podiums":                                                       "bad parameter: run",
		"/v1/runs/0/catalogue/wimbledon":                                           "bad parameter: run",
		"/v1/runs/7/catalogue/Wimbledon":                                           "bad parameter: tournament",
		"/v1/runs/7/catalogue/9cup":                                                "bad parameter: tournament",
		"/v1/runs/0/catalogue/wimbledon/games":                                     "bad parameter: run",
		"/v1/runs/7/catalogue/Wimbledon/games":                                     "bad parameter: tournament",
		"/v1/runs/7/catalogue/wimbledon/games?page=0":                              "bad parameter: page",
		"/v1/runs/7/catalogue/wimbledon/games?state=invalid":                       "bad parameter: state",
		"/v1/runs/7/catalogue/wimbledon/games?game=0":                              "bad parameter: game",
		"/v1/runs/7/catalogue/wimbledon/games?season=" + strings.Repeat("x", 65):   "bad parameter: season",
		"/v1/runs/7/catalogue/wimbledon/games?player=" + strings.Repeat("x", 65):   "bad parameter: player",
		"/v1/runs/0/catalogue/wimbledon/bracket?season=2024":                       "bad parameter: run",
		"/v1/runs/7/catalogue/Wimbledon/bracket?season=2024":                       "bad parameter: tournament",
		"/v1/runs/7/catalogue/wimbledon/bracket?season=" + strings.Repeat("x", 65): "bad parameter: season",
	} {
		f := &fakeCatalogue{}
		rec, _ := serve(t, f, path)
		if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusBadRequest || got != `{"error":"`+msg+`"}` || f.calls != 0 {
			t.Errorf("GET %s: %d %s; want 400 %q before the store", path, rec.Code, got, msg)
		}
	}
	for path, err := range map[string]error{
		"/v1/runs/9/catalogue":                               store.ErrRunNotFound,
		"/v1/runs/9/podiums":                                 store.ErrRunNotFound,
		"/v1/runs/9/catalogue/wimbledon":                     store.ErrRunNotFound,
		"/v1/runs/7/catalogue/snail_cup":                     store.ErrTournamentNotFound,
		"/v1/runs/7/catalogue/snail_cup/games":               store.ErrTournamentNotFound,
		"/v1/runs/7/catalogue/snail_cup/bracket?season=2024": store.ErrTournamentNotFound,
	} {
		rec, _ := serve(t, &fakeCatalogue{err: err}, path)
		if rec.Code != http.StatusNotFound || rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("GET %s: %d %q, want 404 no-store", path, rec.Code, rec.Header().Get("Cache-Control"))
		}
	}
}

func TestCatalogueTournamentSendsNoDatesForASeasonWithoutGames(t *testing.T) {
	f := &fakeCatalogue{tournament: store.CatalogueTournament{Slug: "international", Name: "International", Seasons: []store.CatalogueSeason{{
		Label: "1", Stages: []store.CatalogueStage{}, Podium: []store.PodiumPlace{}, CGE: []store.CGELink{}, Note: "Before the app.",
	}}}}
	rec, _ := serve(t, f, "/v1/runs/7/catalogue/international")
	if !strings.Contains(rec.Body.String(), `"first_game":null,"games":0,"in_champions":false,"label":"1","last_game":null,"note":"Before the app.","organiser":null`) {
		t.Errorf("a season without games = %s, want null dates, its note and no organiser", rec.Body)
	}
}

func TestCatalogueTournamentSendsCGEsProgressAndAStageWithoutGames(t *testing.T) {
	current, total := 2, 8
	f := &fakeCatalogue{tournament: store.CatalogueTournament{Slug: "wimbledon", Name: "Wimbledon", Seasons: []store.CatalogueSeason{{
		Label: "2031", Span: span(6, 4, "2031-03-01", "2031-03-05"), CurrentStage: &current, StagesTotal: &total,
		Progress: &store.CGEProgress{State: "running", Prepared: 4, Running: 2, Finished: 7},
		Stages:   []store.CatalogueStage{{Label: "Stage 2", Progress: &store.CGEProgress{State: "prepared", Prepared: 4}}},
	}}}}
	rec, _ := serve(t, f, "/v1/runs/7/catalogue/wimbledon")
	body := rec.Body.Bytes()
	wantJSON(t, body, "seasons.0", `{"label":"2031","current_stage":2,"stages_total":8,
		"progress":{"state":"running","prepared":4,"running":2,"cancelled":0,"finished":7}}`)
	wantJSON(t, body, "seasons.0.stages", `[{"label":"Stage 2","games":0,"players":0,"first_game":null,"last_game":null,"note":null,
		"progress":{"state":"prepared","prepared":4,"running":0,"cancelled":0,"finished":0}}]`)
}

func TestCatalogueStageGroups(t *testing.T) {
	f := &fakeCatalogue{groups: []store.StageGroup{
		{Name: "Group B", Progress: &store.CGEProgress{State: "prepared", Prepared: 4}, Players: []string{"Deleted player", "wren"}, PlayerCount: 2},
		{Name: "Pool", Players: []string{}, PlayerCount: 1180},
	}}
	rec, _ := serve(t, f, "/v1/runs/7/catalogue/wimbledon/groups?season=2031&stage=Stage+2")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET a stage's groups = %d %s", rec.Code, rec.Body)
	}
	body := rec.Body.Bytes()
	wantJSON(t, body, "", `{"run_id":7,"slug":"wimbledon","season":"2031","stage":"Stage 2"}`)
	wantJSON(t, body, "groups", `[{"name":"Group B","players":["Deleted player","wren"],"player_count":2,
		"progress":{"state":"prepared","prepared":4,"running":0,"cancelled":0,"finished":0}},{"name":"Pool","players":[],"player_count":1180,"progress":null}]`)
	if rec.Header().Get("Cache-Control") != "public, max-age=300" || f.gotRun != 7 || f.gotSlug != "wimbledon" || f.gotStage != [2]string{"2031", "Stage 2"} {
		t.Errorf("GET a stage's groups: Cache-Control %q; asked run %d, %q, %q", rec.Header().Get("Cache-Control"), f.gotRun, f.gotSlug, f.gotStage)
	}
}

func TestCatalogueStageGroupsRefusesWhatItCannotFind(t *testing.T) {
	tests := []struct {
		name, path string
		err        error
		want       int
	}{
		{"no season", "/v1/runs/7/catalogue/wimbledon/groups", nil, http.StatusBadRequest},
		{"an empty season", "/v1/runs/7/catalogue/wimbledon/groups?season=", nil, http.StatusBadRequest},
		{"a stage too long", "/v1/runs/7/catalogue/wimbledon/groups?season=1&stage=" + strings.Repeat("x", 65), nil, http.StatusBadRequest},
		{"a bad tournament", "/v1/runs/7/catalogue/Wimbledon/groups?season=1", nil, http.StatusBadRequest},
		{"an unknown stage", "/v1/runs/7/catalogue/wimbledon/groups?season=1&stage=Stage+9", store.ErrTournamentNotFound, http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeCatalogue{err: tt.err}
			rec, _ := serve(t, f, tt.path)
			if rec.Code != tt.want || (tt.want == http.StatusBadRequest && f.calls != 0) {
				t.Errorf("GET %s = %d after %d store calls, want %d and a refused request never reaching the store", tt.path, rec.Code, f.calls, tt.want)
			}
		})
	}
}

func TestCatalogueSeasonTables(t *testing.T) {
	first := 1
	f := &fakeCatalogue{tables: store.SeasonTables{Groups: []store.GroupTable{{Name: "Gold 1", Division: "Gold", Top: true, Rows: []store.TableRow{
		{Name: "wren", Place: &first, Points: 4.5, Games: 7, Placings: [4]int{4, 1, 0, 2}, TableSize: 4, Medal: 1}, {Name: "Deleted player"}}}}}}
	rec, _ := serve(t, f, "/v1/runs/7/catalogue/league/tables?season=3")
	if rec.Code != http.StatusOK || f.gotRun != 7 || f.gotSlug != "league" || f.gotStage[0] != "3" {
		t.Fatalf("GET a season's tables = %d %s; asked run %d, %q, %q", rec.Code, rec.Body, f.gotRun, f.gotSlug, f.gotStage[0])
	}
	wantJSON(t, rec.Body.Bytes(), "groups", `[{"name":"Gold 1","division":"Gold","top_division":true,"tiebreaker":false,"finished":false,"players":[
		{"name":"wren","place":1,"medal":"gold","standing":null,"points":4.5,"games":7,"placings":[4,1,0,2],"table_size":4},
		{"name":"Deleted player","place":null,"medal":null,"standing":null,"points":0,"games":0,"placings":[0,0,0,0],"table_size":0}]}]`)
}

func TestCatalogueSeasonTablesOfTeams(t *testing.T) {
	f := &fakeCatalogue{tables: store.SeasonTables{Teams: []store.TeamTable{{Name: "Oak 1", Division: "Oak", Top: true, Finished: true, Rows: []store.TeamRow{
		{Name: "Red", Place: 1, Points: 7, Medal: 1, Ruling: "drew lots", Players: []store.TeamPlayer{{Name: "wren", Points: 7, Counted: true}, {Name: "finch", Points: 1}}}, {Name: "Blue", Place: 2}}}}}}
	rec, _ := serve(t, f, "/v1/runs/7/catalogue/league/tables?season=3")
	wantJSON(t, rec.Body.Bytes(), "groups", `[]`)
	wantJSON(t, rec.Body.Bytes(), "teams", `[{"name":"Oak 1","division":"Oak","top_division":true,"finished":true,"teams":[
		{"name":"Red","place":1,"medal":"gold","points":7,"ruling":"drew lots","players":[{"name":"wren","points":7,"counted":true},{"name":"finch","points":1,"counted":false}]},
		{"name":"Blue","place":2,"medal":null,"points":0,"ruling":null,"players":[]}]}]`)
}

func TestCatalogueSeasonTablesOfAPool(t *testing.T) {
	f := &fakeCatalogue{tables: store.SeasonTables{Stages: []string{"Pool", "Final"}, Stage: "Pool", ByMatches: true, Places: 2,
		Groups: []store.GroupTable{{Rows: []store.TableRow{{Name: "wren", Standing: "through"}}}}}}
	rec, _ := serve(t, f, "/v1/runs/7/catalogue/cup/tables?season=3&stage=Pool")
	if rec.Code != http.StatusOK || f.gotStage != [2]string{"3", "Pool"} {
		t.Fatalf("GET a stage's tables = %d %s; asked %q", rec.Code, rec.Body, f.gotStage)
	}
	for path, want := range map[string]string{"stages": `["Pool","Final"]`, "stage": `"Pool"`, "ranked_by": `"matches"`, "places": `2`, "groups.0.players.0.standing": `"through"`} {
		wantJSON(t, rec.Body.Bytes(), path, want)
	}
}

func TestCatalogueSeasonTablesOfGroupsWithoutATable(t *testing.T) {
	one, two, score := 1, 2, 244.0
	f := &fakeCatalogue{tables: store.SeasonTables{Stages: []string{"Stage 2"}, Stage: "Stage 2", Games: []store.GameGroup{
		{Name: "Low 1", Status: store.GroupFinished, Players: []store.GroupPlayer{{Name: "finch"}, {Name: "wren"}}, Games: []store.GroupGame{{Number: &one, State: "played",
			Seats: []store.GroupSeat{{Name: "wren", Place: &one, Score: &score, Outcome: "finished"}, {Name: "finch", Place: &two, Outcome: "resigned"}}}}},
		{Name: "Low 2", Status: store.GroupRunning, Match: true, Players: []store.GroupPlayer{{Name: "wren", Won: 1}, {Name: "finch"}}, Games: []store.GroupGame{{State: "running", Seats: []store.GroupSeat{{Name: "wren"}}}}}}}}
	rec, _ := serve(t, f, "/v1/runs/7/catalogue/cup/tables?season=3")
	wantJSON(t, rec.Body.Bytes(), "groups", `[]`)
	wantJSON(t, rec.Body.Bytes(), "game_groups", `[
		{"name":"Low 1","status":"finished","match":false,"players":[{"name":"finch","won":null},{"name":"wren","won":null}],"games":[{"number":1,"state":"played","seats":[
			{"name":"wren","place":1,"score":244,"outcome":"finished"},{"name":"finch","place":2,"score":null,"outcome":"resigned"}]}]},
		{"name":"Low 2","status":"running","match":true,"players":[{"name":"wren","won":1},{"name":"finch","won":0}],"games":[{"number":null,"state":"running","seats":[
			{"name":"wren","place":null,"score":null,"outcome":null}]}]}]`)
}

func TestCatalogueSeasonTablesRefusesWhatItCannotFind(t *testing.T) {
	tests := []struct {
		name, path string
		err        error
		want       int
	}{
		{"no season", "/v1/runs/7/catalogue/league/tables", nil, http.StatusBadRequest},
		{"a season too long", "/v1/runs/7/catalogue/league/tables?season=" + strings.Repeat("x", 65), nil, http.StatusBadRequest},
		{"a stage too long", "/v1/runs/7/catalogue/league/tables?season=1&stage=" + strings.Repeat("x", 65), nil, http.StatusBadRequest},
		{"a bad tournament", "/v1/runs/7/catalogue/League/tables?season=1", nil, http.StatusBadRequest},
		{"a season without standings", "/v1/runs/7/catalogue/league/tables?season=9", store.ErrTournamentNotFound, http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeCatalogue{err: tt.err}
			rec, _ := serve(t, f, tt.path)
			if rec.Code != tt.want || (tt.want == http.StatusBadRequest && f.calls != 0) {
				t.Errorf("GET %s = %d after %d store calls, want %d and a refused request never reaching the store", tt.path, rec.Code, f.calls, tt.want)
			}
		})
	}
}

func TestCatalogueSendsNoDatesForATournamentWithoutGames(t *testing.T) {
	f := &fakeCatalogue{view: store.CatalogueView{Tournaments: []store.CatalogueEntry{{Slug: "poker_cup", Name: "Poker Cup", Rankings: []string{}}}}}
	rec, _ := serve(t, f, "/v1/runs/7/catalogue")
	wantJSON(t, rec.Body.Bytes(), "tournaments.0", `{"slug":"poker_cup","name":"Poker Cup","first_game":null,"last_game":null,
		"games":0,"players":0,"seasons":0,"rankings":[],"bracket":false}`)
}

func TestCatalogueSendsEachTournamentsGroupAndTheGroups(t *testing.T) {
	f := &fakeCatalogue{view: store.CatalogueView{
		Tournaments: []store.CatalogueEntry{{Slug: "wimbledon", Name: "Wimbledon", Parent: "grand_slams", Place: 3, Rankings: []string{}}},
		Groups:      []store.CatalogueGroup{{Slug: "grand_slams", Name: "Grand Slams", CardShown: true, Place: 2, Card: store.Card{Icon: "🏆"}, Players: 12}},
	}}
	rec, _ := serve(t, f, "/v1/runs/7/catalogue")
	body := rec.Body.Bytes()
	wantJSON(t, body, "tournaments.0.parent", `"grand_slams"`)
	wantJSON(t, body, "tournaments.0.card_shown", `false`)
	wantJSON(t, body, "tournaments.0.place", `3`)
	wantJSON(t, body, "groups.0.place", `2`)
	wantJSON(t, body, "groups.0", `{"slug":"grand_slams","name":"Grand Slams","parent":"","card_shown":true,"card":{"icon":"🏆"},"players":12}`)
}

func TestCatalogueTournamentSendsRegulationsOnlyWhenWritten(t *testing.T) {
	for _, tt := range []struct {
		name, regulations, want string
		sent                    bool
	}{
		{"regulations written", "Best of three.", `"regulations":"Best of three."`, true},
		{"no regulations", "", `"regulations"`, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeCatalogue{tournament: store.CatalogueTournament{Slug: "wimbledon", Name: "Wimbledon", Regulations: tt.regulations}}
			rec, _ := serve(t, f, "/v1/runs/7/catalogue/wimbledon")
			if rec.Code != http.StatusOK {
				t.Fatalf("GET = %d %s, want 200", rec.Code, rec.Body)
			}
			if got := strings.Contains(rec.Body.String(), tt.want); got != tt.sent {
				t.Errorf("body = %s, want %s sent: %v", rec.Body, tt.want, tt.sent)
			}
		})
	}
}

func TestCatalogueSendsEachTournamentsCard(t *testing.T) {
	card := store.Card{Icon: "🎾", Tagline: "Grass-court slam", Summary: "Played each July.", Subtitle: "Knock-out", Cadence: "Annual"}
	f := &fakeCatalogue{
		view:       store.CatalogueView{Tournaments: []store.CatalogueEntry{{Slug: "wimbledon", Name: "Wimbledon", Rankings: []string{}, Card: card}}},
		tournament: store.CatalogueTournament{Slug: "wimbledon", Name: "Wimbledon", Card: card},
	}
	want := `"card":{"cadence":"Annual","icon":"🎾","subtitle":"Knock-out","summary":"Played each July.","tagline":"Grass-court slam"}`
	for _, path := range []string{"/v1/runs/7/catalogue", "/v1/runs/7/catalogue/wimbledon"} {
		rec, _ := serve(t, f, path)
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("GET %s = %s, want the card", path, rec.Body)
		}
	}
}
