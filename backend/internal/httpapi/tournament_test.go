package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"ttacommunity/backend/internal/store"
)

// fakeTournaments is the store behind this file's routes: a series' page, the Hall of Fame, a player's
// achievements and the community leaderboard. Each read fails with err when it is set.
type fakeTournaments struct {
	fakeRatings
	series   store.TournamentSeries
	hof      store.HallOfFame
	summary  *store.AchievementSummary
	records  []store.TournamentRecord
	results  []store.PlayerResult
	rows     []store.CommunityRow
	layout   store.CommunityEditionLayout
	editions []store.CommunityEdition
	err      error

	gotSeries, asked, edition string
}

func (f *fakeTournaments) TournamentSeries(_ context.Context, run int64, series string) (store.TournamentSeries, error) {
	f.calls++
	f.gotRun, f.gotSeries = run, series
	return f.series, f.err
}

func (f *fakeTournaments) HallOfFame(_ context.Context, run int64) (store.HallOfFame, error) {
	f.calls++
	f.gotRun = run
	return f.hof, f.err
}

func (f *fakeTournaments) PlayerAchievements(_ context.Context, run int64, name string) (string, *store.AchievementSummary, []store.TournamentRecord, error) {
	f.calls++
	f.gotRun, f.asked = run, name
	return "Ann", f.summary, f.records, f.err
}

func (f *fakeTournaments) PlayerResults(_ context.Context, run int64, name string) (string, []store.PlayerResult, error) {
	f.calls++
	f.gotRun, f.asked = run, name
	return "Ann", f.results, f.err
}

func (f *fakeTournaments) CommunityLeaderboard(_ context.Context, run int64, edition string) ([]store.CommunityRow, error) {
	f.calls++
	f.gotRun, f.edition = run, edition
	return f.rows, f.err
}

// CommunityLeaderboardLayout knows every edition but 2019.
func (f *fakeTournaments) CommunityLeaderboardLayout(_ context.Context, run int64, edition string) (store.CommunityEditionLayout, error) {
	if f.err != nil {
		return store.CommunityEditionLayout{}, f.err
	}
	if edition == "2019" {
		return store.CommunityEditionLayout{}, store.ErrNoCommunityEdition
	}
	f.gotRun, f.edition = run, edition
	return f.layout, nil
}

func (f *fakeTournaments) CommunityEditions(_ context.Context) ([]store.CommunityEdition, error) {
	return f.editions, f.err
}

func TestTournamentSeries(t *testing.T) {
	day := time.Date(2025, 10, 20, 0, 0, 0, 0, time.UTC)
	wc, six, two, one := "WC", 6, 2, 1
	games, wins, rate := 90, 54, 59.3
	f := &fakeTournaments{series: store.TournamentSeries{
		Games: 31674, Seasons: 34,
		Board: []store.TrophyRow{
			{Name: "ann", WorldChampion: true, Title: &wc, Gold: &six, Silver: &two, Bronze: &one},
			{Name: "eve", Games: &games, Wins: &wins, WinRate: &rate},
		},
		SeasonRecords: []store.SeasonRecord{{
			Name: "bob", Points: 36, Games: 7, Placings: []int{6, 1, 0, 0}, Season: 31, Division: "Grandmaster", LastPlayed: day,
		}},
		GameRecords: []store.GameRecord{{
			Name: "cat", WorldChampion: true, Score: 388, Opponents: []store.Seat{{Name: "dan", Score: 334}},
			Tournament: "International S29 - Grandmaster game 2", Date: day,
		}},
	}}
	rec, _ := serve(t, f, "/v1/runs/7/tournaments/international")
	want := `{"board":[{"bronze":1,"details":null,"games":null,"gold":6,"name":"ann","silver":2,"title":"WC","win_rate":null,"wins":null,"world_champion":true},` +
		`{"bronze":null,"details":null,"games":90,"gold":null,"name":"eve","silver":null,"title":null,"win_rate":59.3,"wins":54,"world_champion":false}],` +
		`"game_records":[{"date":"2025-10-20","name":"cat","opponents":[{"name":"dan","score":334}],"score":388,` +
		`"tournament":"International S29 - Grandmaster game 2","world_champion":true}],"games":31674,"run_id":7,` +
		`"season_records":[{"division":"Grandmaster","games":7,"last_played":"2025-10-20","name":"bob","placings":[6,1,0,0],` +
		`"points":36,"season":31,"world_champion":false}],"seasons":34,"series":"international"}`
	if rec.Code != http.StatusOK {
		t.Errorf("GET series: %d %s, want 200", rec.Code, rec.Body)
	}
	wantJSON(t, rec.Body.Bytes(), "", want)
	if rec.Header().Get("Cache-Control") != "public, max-age=300" || f.gotRun != 7 || f.gotSeries != "international" {
		t.Errorf("GET series: Cache-Control %q; asked run %d series %q", rec.Header().Get("Cache-Control"), f.gotRun, f.gotSeries)
	}
}

func TestTournamentSeriesGivesThePageAsAdminWritesIt(t *testing.T) {
	first := time.Date(2020, 6, 30, 0, 0, 0, 0, time.UTC)
	f := &fakeTournaments{series: store.TournamentSeries{
		Circuit: store.Circuit{Slug: "grand_slams", Name: "Grand Slams & Cups", FirstGame: &first,
			Card: store.Card{Icon: "🎾", Tagline: "Cups", Summary: "All the cups.", Subtitle: "Open", Cadence: "Yearly"}},
		Stories: []store.Story{{Player: "ann", Badge: "Champion", Title: "Won", Text: "Won it all."}},
		Members: []store.SeriesMember{{Slug: "wimbledon", Name: "Wimbledon", Format: "Knockout duels."}},
	}}
	rec, _ := serve(t, f, "/v1/runs/7/tournaments/grand_slams")
	body := rec.Body.Bytes()
	wantJSON(t, body, "name", `"Grand Slams & Cups"`)
	wantJSON(t, body, "card", `{"icon":"🎾","tagline":"Cups","summary":"All the cups.","subtitle":"Open","cadence":"Yearly"}`)
	wantJSON(t, body, "first_game", `"2020-06-30"`)
	wantJSON(t, body, "stories", `[{"player":"ann","badge":"Champion","title":"Won","text":"Won it all."}]`)
	wantJSON(t, body, "members", `[{"slug":"wimbledon","name":"Wimbledon","format":"Knockout duels."}]`)
}

func TestTournamentSeriesWithoutPageTextLeavesItEmpty(t *testing.T) {
	rec, _ := serve(t, &fakeTournaments{}, "/v1/runs/7/tournaments/ladders")
	body := rec.Body.Bytes()
	wantJSON(t, body, "first_game", `null`)
	wantJSON(t, body, "stories", `[]`)
	wantJSON(t, body, "members", `[]`)
}

func TestTournamentSeriesLeavesOutAMembersFormatWhenItHasNone(t *testing.T) {
	f := &fakeTournaments{series: store.TournamentSeries{Members: []store.SeriesMember{{Slug: "sodium_ladder", Name: "Sodium Ladder"}}}}
	rec, _ := serve(t, f, "/v1/runs/7/tournaments/ladders")
	if strings.Contains(rec.Body.String(), `"format"`) {
		t.Errorf("GET series whose member has no format in brief: %s, want no format key", rec.Body.String())
	}
}

func TestHallOfFameGivesEachCircuitsCard(t *testing.T) {
	first := time.Date(2017, 9, 25, 0, 0, 0, 0, time.UTC)
	f := &fakeTournaments{hof: store.HallOfFame{Circuits: []store.Circuit{
		{Slug: "grand_slams", Name: "Grand Slams", Card: store.Card{Icon: "🎾"}},
		{Slug: "ladders", Name: "Ladders", FirstGame: &first},
	}}}
	rec, _ := serve(t, f, "/v1/runs/7/tournaments")
	wantJSON(t, rec.Body.Bytes(), "circuits", `[
		{"series":"grand_slams","name":"Grand Slams","card":{"icon":"🎾","tagline":"","summary":"","subtitle":"","cadence":""},"first_game":null},
		{"series":"ladders","name":"Ladders","first_game":"2017-09-25"}]`)
}

func TestHallOfFameGivesEachTournamentItsPodiumsAndChampions(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 3, d, 0, 0, 0, 0, time.UTC) }
	f := &fakeTournaments{hof: store.HallOfFame{Tournaments: []store.HallTournament{
		{Slug: "pairs", Name: "Pairs", Teams: true, Seasons: 1, SeasonName: "Edition", Span: store.GameSpan{Games: 4, Players: 8, First: day(1), Last: day(9)},
			Podiums:     []store.HallPodium{{Season: "Pairs 1", InChampions: true, Finished: day(9), Places: []store.HallPlace{{Place: 1, Players: []string{"ann", "bob"}, Team: "Owls"}}}},
			MostPodiums: []store.HallMedals{{Players: []string{"ann", "bob"}, Team: "Owls", Earlier: []string{"Larks"}, Gold: 1}}},
		{Slug: "ladder", Name: "Ladder", Rated: true, Group: true, Seasons: 2, SeasonName: "Round",
			Champions: []store.HallChampion{{Season: "Round 2", Decided: day(5), Players: []string{"cat", "dan"}}},
			MostWins:  []store.HallWins{{Name: "cat", Wins: 0.5}}},
	}}}
	rec, _ := serve(t, f, "/v1/runs/7/tournaments")
	wantJSON(t, rec.Body.Bytes(), "tournaments", `[
		{"slug":"pairs","name":"Pairs","rated":false,"teams":true,"group":false,"seasons":1,"season_name":"Edition","games":4,"players":8,
		 "first_game":"2026-03-01","last_game":"2026-03-09",
		 "podiums":[{"season":"Pairs 1","in_champions":true,"finished":"2026-03-09","places":[{"place":1,"players":["ann","bob"],"team":"Owls"}]}],
		 "most_podiums":[{"players":["ann","bob"],"team":"Owls","earlier_teams":["Larks"],"gold":1,"silver":0,"bronze":0}],"champions":[],"most_wins":[]},
		{"slug":"ladder","rated":true,"teams":false,"group":true,"season_name":"Round","first_game":null,"last_game":null,"podiums":[],"most_podiums":[],
		 "champions":[{"season":"Round 2","decided":"2026-03-05","players":["cat","dan"]}],"most_wins":[{"name":"cat","wins":0.5}]}]`)
}

func TestTournamentSeriesKnowsEachSeries(t *testing.T) {
	for _, series := range []string{"international", "intermezzo", "royal_league", "worlds", "grand_slams", "ladders"} {
		t.Run(series, func(t *testing.T) {
			f := &fakeTournaments{}
			rec, _ := serve(t, f, "/v1/runs/7/tournaments/"+series)
			if rec.Code != http.StatusOK || f.gotSeries != series {
				t.Errorf("GET %s: %d, asked for %q", series, rec.Code, f.gotSeries)
			}
		})
	}
}

func TestTournamentSeriesEmptyListsAreArrays(t *testing.T) {
	rec, _ := serve(t, &fakeTournaments{}, "/v1/runs/7/tournaments/international")
	for _, want := range []string{`"board":[]`, `"season_records":[]`, `"game_records":[]`} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("GET series with no results: %s, want %s", rec.Body.String(), want)
		}
	}
}

func TestTournamentRoutesRefuseWithoutReadingResults(t *testing.T) {
	tests := []struct {
		name, path string
		code       int
		msg        string
	}{
		{"an unknown series", "/v1/runs/7/tournaments/snail_cup", http.StatusBadRequest, "unknown series"},
		{"a series in capitals", "/v1/runs/7/tournaments/International", http.StatusBadRequest, "unknown series"},
		{"a series of a bad run", "/v1/runs/0/tournaments/international", http.StatusBadRequest, "bad parameter: run"},
		{"the Hall of Fame of a bad run", "/v1/runs/0/tournaments", http.StatusBadRequest, "bad parameter: run"},
		{"achievements of a bad run", "/v1/runs/0/players/ann/achievements", http.StatusBadRequest, "bad parameter: run"},
		{"results of a bad run", "/v1/runs/0/players/ann/results", http.StatusBadRequest, "bad parameter: run"},
		{"achievements of a long name", "/v1/runs/7/players/" + strings.Repeat("a", 201) + "/achievements", http.StatusBadRequest, "bad parameter: name"},
		{"a leaderboard of a bad run", "/v1/runs/0/community/2024", http.StatusBadRequest, "bad parameter: run"},
		{"an unknown leaderboard edition", "/v1/runs/7/community/2019", http.StatusNotFound, "no such community edition"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeTournaments{}
			rec, _ := serve(t, f, tt.path)
			if got := strings.TrimSpace(rec.Body.String()); rec.Code != tt.code || got != `{"error":"`+tt.msg+`"}` {
				t.Errorf("GET %s: %d %s, want %d %q", tt.path, rec.Code, got, tt.code, tt.msg)
			}
			if f.calls != 0 {
				t.Errorf("GET %s read results %d times, want none", tt.path, f.calls)
			}
		})
	}
}

func TestTournamentRoutesAnswerNotFound(t *testing.T) {
	tests := []struct {
		path string
		err  error
	}{
		{"/v1/runs/9/tournaments/international", store.ErrRunNotFound},
		{"/v1/runs/9/tournaments", store.ErrRunNotFound},
		{"/v1/runs/7/players/zed/results", store.ErrPlayerNotFound},
		{"/v1/runs/7/players/zed/achievements", store.ErrRunNotFound},
		{"/v1/runs/7/players/zed/achievements", store.ErrPlayerNotFound},
		{"/v1/runs/9/community/2024", store.ErrRunNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.path+" "+tt.err.Error(), func(t *testing.T) {
			rec, _ := serve(t, &fakeTournaments{err: tt.err}, tt.path)
			if rec.Code != http.StatusNotFound || rec.Header().Get("Cache-Control") != "no-store" {
				t.Errorf("GET %s with %v: %d %q, want 404 no-store", tt.path, tt.err, rec.Code, rec.Header().Get("Cache-Control"))
			}
		})
	}
}

func TestHallOfFame(t *testing.T) {
	one, cup := 1, "2025 Wimbledon TTA Champion"
	f := &fakeTournaments{hof: store.HallOfFame{
		Series:     []store.SeriesCount{{Series: "worlds", Games: 31121, Seasons: 5}},
		Legends:    []store.Legend{{Name: "ann", WorldChampion: true, WorldTitles: 1, InternationalTitles: 6, Gold: 7, Silver: 2}},
		GrandSlams: []store.TrophyRow{{Name: "bob", Gold: &one, Silver: &one, Bronze: &one, Details: &cup}},
	}}
	rec, _ := serve(t, f, "/v1/runs/7/tournaments")
	want := `{"grand_slams":[{"bronze":1,"details":"2025 Wimbledon TTA Champion","games":null,"gold":1,"name":"bob","silver":1,"title":null,"win_rate":null,"wins":null,"world_champion":false}],` +
		`"ladders":[],"legends":[{"bronze":0,"gold":7,"intermezzo_titles":0,"international_titles":6,"name":"ann","royal_league_titles":0,"silver":2,"world_champion":true,"world_titles":1}],` +
		`"run_id":7,"series":[{"games":31121,"seasons":5,"series":"worlds"}]}`
	if rec.Code != http.StatusOK {
		t.Errorf("GET Hall of Fame: %d %s, want 200", rec.Code, rec.Body)
	}
	wantJSON(t, rec.Body.Bytes(), "", want)
	if rec.Header().Get("Cache-Control") != "public, max-age=300" || f.gotRun != 7 {
		t.Errorf("GET Hall of Fame: Cache-Control %q, asked run %d", rec.Header().Get("Cache-Control"), f.gotRun)
	}
}

func TestPlayerAchievements(t *testing.T) {
	gold := "gold"
	f := &fakeTournaments{
		summary: &store.AchievementSummary{WorldTitles: 1, Gold: 2, Silver: 1, Accolades: []string{"2024 World Champion"}},
		records: []store.TournamentRecord{
			{Tournament: "Quick and Dirty (Q&D)", Season: "Career Trophy Hall of Fame", Division: "Championship",
				Placement: "2 Gold, 0 Silver, 1 Bronze", Points: "3 Medals", Medal: &gold,
				Details: "Q&D Hall of Fame Medalist", FinishDate: "Career / All-Time", Career: true},
			{Tournament: "TCL Round 31", Season: "Tournament", Division: "Main", Placement: "1 / 2", Points: "80 pts",
				Details: "Competed in Main • Record", FinishDate: "2024-01-02"},
		},
	}
	rec, _ := serve(t, f, "/v1/runs/7/players/ann/achievements")
	want := `{"name":"Ann","records":[` +
		`{"career":true,"details":"Q\u0026D Hall of Fame Medalist","division":"Championship","finish_date":"Career / All-Time","medal":"gold","placement":"2 Gold, 0 Silver, 1 Bronze","points":"3 Medals","season":"Career Trophy Hall of Fame","tournament":"Quick and Dirty (Q\u0026D)"},` +
		`{"career":false,"details":"Competed in Main • Record","division":"Main","finish_date":"2024-01-02","medal":null,"placement":"1 / 2","points":"80 pts","season":"Tournament","tournament":"TCL Round 31"}],` +
		`"run_id":7,"summary":{"accolades":["2024 World Champion"],"bronze":0,"gold":2,"intermezzo_titles":0,"international_titles":0,"royal_league_titles":0,"silver":1,"world_titles":1}}`
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusOK || got != want {
		t.Errorf("GET achievements: %d %s\nwant 200 %s", rec.Code, got, want)
	}
	if rec.Header().Get("Cache-Control") != "public, max-age=300" || f.gotRun != 7 || f.asked != "ann" {
		t.Errorf("GET achievements: Cache-Control %q, asked run %d for %q", rec.Header().Get("Cache-Control"), f.gotRun, f.asked)
	}
}

func TestPlayerResultsGiveAMedalByNameAndNothingForWhatIsMissing(t *testing.T) {
	place, field, rank := 1, 7, 11
	finished := time.Date(2025, 11, 30, 0, 0, 0, 0, time.UTC)
	f := &fakeTournaments{results: []store.PlayerResult{
		{Slug: "wimbledon", Edition: "2025", Shown: true, Medal: 1, Place: &place, Field: &field, Finished: &finished, LastPlayed: finished, Rank: &rank},
		{Slug: "wimbledon", Edition: "2026", Shown: true, LastPlayed: finished},
	}}
	rec, _ := serve(t, f, "/v1/runs/7/players/ann/results")
	var got struct {
		Results []struct {
			Edition         string
			Medal, Finished *string
			Place, Rank     *int
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK || len(got.Results) != 2 {
		t.Fatalf("GET results: %d %s (%v), want 200 and 2 results", rec.Code, rec.Body, err)
	}
	if r := got.Results[0]; r.Medal == nil || *r.Medal != "gold" || r.Finished == nil || *r.Finished != "2025-11-30" || r.Rank == nil || *r.Rank != 11 {
		t.Errorf("a finished result = %s, want gold, finished 2025-11-30, rank 11", rec.Body)
	}
	if r := got.Results[1]; r.Medal != nil || r.Finished != nil || r.Place != nil || r.Rank != nil {
		t.Errorf("a running result = %s, want no medal, finish, place or rank", rec.Body)
	}
	if rec.Header().Get("Cache-Control") != "public, max-age=300" || f.gotRun != 7 || f.asked != "ann" {
		t.Errorf("GET results: Cache-Control %q, asked run %d for %q", rec.Header().Get("Cache-Control"), f.gotRun, f.asked)
	}
}

func TestPlayerAchievementsWithoutMedalsOrRecords(t *testing.T) {
	rec, _ := serve(t, &fakeTournaments{}, "/v1/runs/7/players/ann/achievements")
	if got, want := strings.TrimSpace(rec.Body.String()), `{"name":"Ann","records":[],"run_id":7,"summary":null}`; rec.Code != http.StatusOK || got != want {
		t.Errorf("GET achievements of a player with none: %d %s, want 200 %s", rec.Code, got, want)
	}
}

func TestCommunityLeaderboard(t *testing.T) {
	pl, gm, most := "PL", "SGM", 1600
	f := &fakeTournaments{
		layout: store.CommunityEditionLayout{
			Info: store.CommunityEditionInfo{
				ID: "race26", Name: "Race to 2026", Title: "Race to 2026 Title", Short: "Race26",
				Badge: "⭐ Community", Year: 2026, WC: "p1", WCDesc: "Reigning World Champion (2025)",
				Maintainer: "dee", MaintainerNote: "Note",
			},
			CountingEvents: 8,
			Categories: []store.CommunityCategory{{
				Category: "World Championship", BadgeClass: "badge-gold",
				Columns: []store.CommunityEventColumn{{ID: "wrld", Name: "World Championship", Short: "WC", MaxPts: &most}},
			}},
			Summary: []store.CommunityTournamentSummary{{
				ID: "wc_sum", Name: "World Championship", Short: "WC", Cols: []string{"wrld"}, BadgeClass: "badge-gold", Desc: "WC",
			}},
		},
		rows: []store.CommunityRow{
			{Rank: 1, Name: "ann", Country: &pl, Title: &gm, Points: 7657, Events: 11, Scores: map[string]float64{"wrld": 1600, "ic_24": 1000}},
			{Rank: 2, Name: "bob", Points: 6687.5, Events: 13, Scores: map[string]float64{}},
		},
	}
	rec, _ := serve(t, f, "/v1/runs/7/community/race26")
	want := `{"categories":[{"badge_class":"badge-gold","category":"World Championship","columns":[{"id":"wrld","max_pts":1600,"name":"World Championship","short":"WC"}]}],"counting_events":8,"edition":"race26","info":{"badge":"⭐ Community","id":"race26","maintainer":"dee","maintainer_note":"Note","name":"Race to 2026","short":"Race26","title":"Race to 2026 Title","wc":"p1","wc_desc":"Reigning World Champion (2025)","year":2026},"rows":[{"country":"PL","events":11,"name":"ann","points":7657,"rank":1,"scores":{"ic_24":1000,"wrld":1600},"title":"SGM"},{"country":null,"events":13,"name":"bob","points":6687.5,"rank":2,"scores":{},"title":null}],"run_id":7,"summary":[{"badge_class":"badge-gold","cols":["wrld"],"desc":"WC","id":"wc_sum","max_pts":null,"name":"World Championship","short":"WC"}]}`
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusOK || got != want {
		t.Errorf("GET community: %d %s\nwant 200 %s", rec.Code, got, want)
	}
	if rec.Header().Get("Cache-Control") != "public, max-age=300" || f.gotRun != 7 || f.edition != "race26" {
		t.Errorf("GET community: Cache-Control %q, asked run %d edition %q", rec.Header().Get("Cache-Control"), f.gotRun, f.edition)
	}
}

func TestCommunityEditions(t *testing.T) {
	f := &fakeTournaments{
		editions: []store.CommunityEdition{{
			Slug: "race26", Name: "Race to 2026", Title: "Race to 2026 Title", ShortName: "Race26",
			Badge: "⭐ Community", Maintainer: "dee", MaintainerNote: "Note", Year: 2026,
			CountingEvents: 8, Visible: true, SortOrder: 1,
		}},
	}
	rec, _ := serve(t, f, "/v1/community/editions")
	want := `[{"badge":"⭐ Community","counting_events":8,"maintainer":"dee","maintainer_note":"Note","name":"Race to 2026","short_name":"Race26","slug":"race26","sort_order":1,"title":"Race to 2026 Title","visible":true,"year":2026}]`
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusOK || got != want {
		t.Errorf("GET /v1/community/editions: %d %s\nwant 200 %s", rec.Code, got, want)
	}
	if rec.Header().Get("Cache-Control") != "public, max-age=60" {
		t.Errorf("GET /v1/community/editions: Cache-Control %q", rec.Header().Get("Cache-Control"))
	}
}
