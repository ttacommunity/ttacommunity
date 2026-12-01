//go:build integration

package store

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

// gameKeys returns each game's season, stage, group and number, in the order given.
func gameKeys(games []CatalogueGame) []string {
	var out []string
	for _, g := range games {
		out = append(out, fmt.Sprintf("%s|%s|%s|%d", g.Season, g.Stage, g.Group, g.Game))
	}
	return out
}

func TestCatalogueGamesNarrowsBySeasonStageAndGroup(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	run := publishedRun(t, pool)
	addSampleGames(t, pool,
		game{"Wimbledon 2023 stage 1", "wimbledon", "2023", "Stage 1", "", 0, day("2023-07-15")},
		game{"Wimbledon 2024 Stage 1 - group 1 game 1", "wimbledon", "2024", "Stage 1", "group 1", 1, day("2024-07-01")},
		game{"Wimbledon 2024 Stage 1 - group 2 game 1", "wimbledon", "2024", "Stage 1", "group 2", 1, day("2024-07-03")},
		game{"Wimbledon 2024 Stage 7 - Final game 1", "wimbledon", "2024", "Stage 7", "Final", 1, day("2025-02-24")},
	)
	r := NewRatingsReader(asReader(t, pool))

	tests := []struct {
		name       string
		filter     CatalogueGamesFilter
		wantGames  []string
		wantGroups []string
	}{
		{"every game, newest first", CatalogueGamesFilter{},
			[]string{"2024|Stage 7|Final|1", "2024|Stage 1|group 2|1", "2024|Stage 1|group 1|1", "2023|Stage 1||0"}, nil},
		{"a season, with its groups", CatalogueGamesFilter{Season: "2024"},
			[]string{"2024|Stage 7|Final|1", "2024|Stage 1|group 2|1", "2024|Stage 1|group 1|1"}, []string{"Final", "group 1", "group 2"}},
		{"a stage", CatalogueGamesFilter{Season: "2024", Stage: "Stage 1"},
			[]string{"2024|Stage 1|group 2|1", "2024|Stage 1|group 1|1"}, []string{"group 1", "group 2"}},
		{"a group", CatalogueGamesFilter{Season: "2024", Stage: "Stage 1", Group: "group 2"},
			[]string{"2024|Stage 1|group 2|1"}, []string{"group 1", "group 2"}},
		{"a season with no such group", CatalogueGamesFilter{Season: "2023", Group: "group 9"}, nil, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := r.CatalogueGames(ctx, run, "wimbledon", tt.filter)
			if err != nil {
				t.Fatalf("CatalogueGames: %v", err)
			}
			if diff := cmp.Diff(tt.wantGames, gameKeys(got.Games)); diff != "" {
				t.Errorf("games (-want +got):\n%s", diff)
			}
			if got.Total != len(tt.wantGames) {
				t.Errorf("total = %d, want %d", got.Total, len(tt.wantGames))
			}
			if diff := cmp.Diff(tt.wantGroups, got.Groups); diff != "" {
				t.Errorf("groups (-want +got):\n%s", diff)
			}
		})
	}
}

func TestCatalogueGamesGivesSeatsStateAndCode(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	run := publishedRun(t, pool)
	addSampleGames(t, pool,
		game{"Intermezzo S24 - Bronze 1 game 1", "intermezzo", "24", "", "Bronze 1", 1, day("2024-01-02")},
		game{"Intermezzo S24 - Bronze 1 game 2", "intermezzo", "24", "", "Bronze 1", 2, day("2024-01-09")},
	)
	setSeats(t, pool, "%game 2", Seat{"ann", -1}, Seat{"bob", 2})
	setOutcome(t, pool, "%game 2", "ann", "timed_out")
	setGameState(t, pool, "%game 2", "never_played")
	setShareCode(t, pool, "Intermezzo S24 - Bronze 1 game 2", "ABCDEFGH")

	got, err := NewRatingsReader(asReader(t, pool)).CatalogueGames(ctx, run, "intermezzo", CatalogueGamesFilter{})
	if err != nil {
		t.Fatalf("CatalogueGames: %v", err)
	}
	if len(got.Games) != 2 {
		t.Fatalf("games = %+v, want both, the never-played one included", got.Games)
	}
	g := got.Games[0]
	if g.State != "never_played" || g.Code != "ABCDEFGH" {
		t.Errorf("newest game = %+v, want never played, code ABCDEFGH", g)
	}
	// Best place first; a timed-out seat has no culture; an outcome only where it is known.
	want := []GameSeat{{Name: "bob", Score: 2}, {Name: "ann", Score: 0, Outcome: "timed_out"}}
	if diff := cmp.Diff(want, g.Seats); diff != "" {
		t.Errorf("seats (-want +got):\n%s", diff)
	}
	if got.Games[1].State != "played" || got.Games[1].Code != "" {
		t.Errorf("older game = %+v, want played, no code", got.Games[1])
	}
}

func TestCatalogueGamesCountsAndFiltersCodes(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	run := publishedRun(t, pool)
	addSampleGames(t, pool,
		game{"Intermezzo S24 - Bronze 1 game 1", "intermezzo", "24", "", "Bronze 1", 1, day("2024-01-02")},
		game{"Intermezzo S24 - Bronze 1 game 2", "intermezzo", "24", "", "Bronze 1", 2, day("2024-01-09")},
		game{"Intermezzo S24 - Bronze 1 game 3", "intermezzo", "24", "", "Bronze 1", 3, day("2024-01-16")},
	)
	setShareCode(t, pool, "Intermezzo S24 - Bronze 1 game 1", "CODE1")
	setShareCode(t, pool, "Intermezzo S24 - Bronze 1 game 2", "CODE2")
	r := NewRatingsReader(asReader(t, pool))

	all, err := r.CatalogueGames(ctx, run, "intermezzo", CatalogueGamesFilter{})
	if err != nil {
		t.Fatalf("CatalogueGames: %v", err)
	}
	if all.Total != 3 || all.Coded != 2 {
		t.Errorf("all games: total %d, coded %d; want 3 and 2", all.Total, all.Coded)
	}
	coded, err := r.CatalogueGames(ctx, run, "intermezzo", CatalogueGamesFilter{Coded: true})
	if err != nil {
		t.Fatalf("CatalogueGames(coded): %v", err)
	}
	if diff := cmp.Diff([]string{"24||Bronze 1|2", "24||Bronze 1|1"}, gameKeys(coded.Games)); diff != "" {
		t.Errorf("coded games (-want +got):\n%s", diff)
	}
	if coded.Total != 2 || coded.Coded != 2 {
		t.Errorf("coded games: total %d, coded %d; want 2 and 2", coded.Total, coded.Coded)
	}
}

func TestCatalogueGamesPages(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	run := publishedRun(t, pool)
	var games []game
	for n := 1; n <= catalogueGamesPage+1; n++ {
		games = append(games, game{fmt.Sprintf("Intermezzo S24 - Bronze 1 game %d", n), "intermezzo", "24", "", "Bronze 1", n, day("2024-01-02").AddDate(0, 0, n)})
	}
	addSampleGames(t, pool, games...)
	r := NewRatingsReader(asReader(t, pool))

	first, err := r.CatalogueGames(ctx, run, "intermezzo", CatalogueGamesFilter{Page: 1})
	if err != nil {
		t.Fatalf("CatalogueGames(page 1): %v", err)
	}
	if first.Page != 1 || first.Pages != 2 || len(first.Games) != catalogueGamesPage || first.Total != catalogueGamesPage+1 {
		t.Errorf("page 1: page %d of %d, %d games of %d; want 1 of 2, %d of %d", first.Page, first.Pages, len(first.Games), first.Total, catalogueGamesPage, catalogueGamesPage+1)
	}
	past, err := r.CatalogueGames(ctx, run, "intermezzo", CatalogueGamesFilter{Page: 9})
	if err != nil {
		t.Fatalf("CatalogueGames(page 9): %v", err)
	}
	if past.Page != 2 || len(past.Games) != 1 || past.Games[0].Game != 1 {
		t.Errorf("a page past the last: page %d with %d games, want page 2 with the oldest game", past.Page, len(past.Games))
	}
}

func TestCatalogueGamesRefusesAHiddenTournament(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	run := publishedRun(t, pool)
	addSampleGames(t, pool, game{"Wimbledon 2024 Stage 1 - group 1 game 1", "wimbledon", "2024", "Stage 1", "group 1", 1, day("2024-07-01")})
	setTournament(t, pool, "wimbledon", TournamentSettings{Rated: ptr(false)})
	r := NewRatingsReader(asReader(t, pool))

	for _, slug := range []string{"wimbledon", "no_such_cup"} {
		t.Run(slug, func(t *testing.T) {
			if _, err := r.CatalogueGames(ctx, run, slug, CatalogueGamesFilter{}); !errors.Is(err, ErrTournamentNotFound) {
				t.Errorf("CatalogueGames(%q) = %v, want ErrTournamentNotFound", slug, err)
			}
		})
	}
}

func TestCatalogueGamesNarrowsToAPlayer(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	run := publishedRun(t, pool)
	addSampleGames(t, pool,
		game{"Intermezzo S24 - Bronze 1 game 1", "intermezzo", "24", "", "Bronze 1", 1, day("2024-01-02")},
		game{"Intermezzo S24 - Bronze 1 game 2", "intermezzo", "24", "", "Bronze 1", 2, day("2024-01-09")},
		game{"Intermezzo S25 - Bronze 2 game 1", "intermezzo", "25", "", "Bronze 2", 1, day("2024-05-01")},
	)
	setSeats(t, pool, "%S24 - Bronze 1 game 2", Seat{"ann", 1}, Seat{"bob", 2})
	r := NewRatingsReader(asReader(t, pool))

	// Every game has ann; bob plays one. A name matches whatever its case.
	for _, tt := range []struct {
		name   string
		filter CatalogueGamesFilter
		want   []string
	}{
		{"ANN", CatalogueGamesFilter{Player: "ANN"}, []string{"25||Bronze 2|1", "24||Bronze 1|2", "24||Bronze 1|1"}},
		{"bob", CatalogueGamesFilter{Player: "bob"}, []string{"24||Bronze 1|2"}},
		{"ann in S25", CatalogueGamesFilter{Player: "ann", Season: "25"}, []string{"25||Bronze 2|1"}},
		{"nobody", CatalogueGamesFilter{Player: "nobody"}, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := r.CatalogueGames(ctx, run, "intermezzo", tt.filter)
			if err != nil {
				t.Fatalf("CatalogueGames: %v", err)
			}
			if diff := cmp.Diff(tt.want, gameKeys(got.Games)); diff != "" {
				t.Errorf("games (-want +got):\n%s", diff)
			}
			if got.Total != len(tt.want) {
				t.Errorf("total = %d, want %d", got.Total, len(tt.want))
			}
		})
	}
}

func TestAnUnconfirmedGameIsListedButNotCounted(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	run := publishedRun(t, pool)
	addSampleGames(t, pool,
		game{"Intermezzo S24 - Bronze 1 game 1", "intermezzo", "24", "", "Bronze 1", 1, day("2024-01-02")},
		game{"Intermezzo S24 - Bronze 1 game 2", "intermezzo", "24", "", "Bronze 1", 2, day("2024-01-09")},
	)
	setGameState(t, pool, "Intermezzo S24 - Bronze 1 game 2", "unconfirmed")
	r := NewRatingsReader(asReader(t, pool))

	games, err := r.CatalogueGames(ctx, run, "intermezzo", CatalogueGamesFilter{})
	if err != nil {
		t.Fatalf("CatalogueGames: %v", err)
	}
	if len(games.Games) != 2 || games.Games[0].State != "unconfirmed" {
		t.Errorf("games = %+v, want both, the newest unconfirmed", games.Games)
	}
	withSpans(t, pool, run)
	view, err := r.Catalogue(ctx, run)
	if err != nil {
		t.Fatalf("Catalogue: %v", err)
	}
	if got := view.Tournaments[0].Span.Games; got != 1 {
		t.Errorf("intermezzo counts %d games, want 1: an unconfirmed game is not counted", got)
	}
}

func TestCatalogueGamesMarksWhichGamesAreRated(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	run := publishedRun(t, pool)
	addSampleGames(t, pool,
		game{"Wimbledon 2023 stage 1", "wimbledon", "2023", "Stage 1", "", 0, day("2023-07-15")},
		game{"Wimbledon 2024 Stage 1 - group 1 game 1", "wimbledon", "2024", "Stage 1", "group 1", 1, day("2024-07-01")},
		game{"Wimbledon 2024 Stage 1 - group 2 game 1", "wimbledon", "2024", "Stage 1", "group 2", 1, day("2024-07-03")},
		game{"Wimbledon 2024 Stage 7 - Final game 1", "wimbledon", "2024", "Stage 7", "Final", 1, day("2025-02-24")},
	)
	if err := NewAdminStore(pool).SetSeasonRated(ctx, "wimbledon", "2023", false); err != nil {
		t.Fatalf("SetSeasonRated: %v", err)
	}
	setSeats(t, pool, "%group 2 game 1", Seat{"ann", 3}, Seat{"bob", 2}, Seat{"cat", 1})
	setTournament(t, pool, "wimbledon", TournamentSettings{RatedPlayerCounts: []int{2}})
	setGameState(t, pool, "%Final game 1", "never_played")
	r := NewRatingsReader(asReader(t, pool))
	rated := func() map[string]bool {
		t.Helper()
		got, err := r.CatalogueGames(ctx, run, "wimbledon", CatalogueGamesFilter{})
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]bool{}
		for _, g := range got.Games {
			out[fmt.Sprintf("%s|%s|%s", g.Season, g.Stage, g.Group)] = g.Rated
		}
		return out
	}

	want := map[string]bool{
		"2023|Stage 1|":        false,
		"2024|Stage 1|group 1": true,
		"2024|Stage 1|group 2": false,
		"2024|Stage 7|Final":   false,
	}
	if diff := cmp.Diff(want, rated()); diff != "" {
		t.Errorf("rated games (-want +got):\n%s", diff)
	}
	setTournament(t, pool, "wimbledon", TournamentSettings{Rated: ptr(false), Visible: ptr(true)})
	if got := rated(); got["2024|Stage 1|group 1"] {
		t.Errorf("a game of a tournament in no ranking is rated: %v", got)
	}
}

func TestCatalogueGamesMasksDeletedAndBannedSeats(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	run := publishedRun(t, pool)
	addSampleGames(t, pool, game{"Wimbledon 2024 Stage 1 - group 1 game 1", "wimbledon", "2024", "Stage 1", "group 1", 1, day("2024-07-01")})
	setSeats(t, pool, "%game 1", Seat{"ann", 100}, Seat{"bob", 80})
	for _, q := range []string{
		"INSERT INTO player_accounts (cge_user, player_id, name, deleted) SELECT 1, player_id, 'ann', true FROM players WHERE name = 'ann'",
		"INSERT INTO player_accounts (cge_user, player_id, name, banned) SELECT 2, player_id, 'bob', true FROM players WHERE name = 'bob'",
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("setting up player account: %v", err)
		}
	}

	r := NewRatingsReader(asReader(t, pool))
	got, err := r.CatalogueGames(ctx, run, "wimbledon", CatalogueGamesFilter{})
	if err != nil {
		t.Fatalf("CatalogueGames: %v", err)
	}
	if len(got.Games) != 1 {
		t.Fatalf("games count = %d, want 1", len(got.Games))
	}
	wantSeats := []GameSeat{
		{Name: "Deleted player", Score: 100},
		{Name: "Deleted player", Score: 80},
	}
	if diff := cmp.Diff(wantSeats, got.Games[0].Seats); diff != "" {
		t.Errorf("masked seats (-want +got):\n%s", diff)
	}
}

func TestCatalogueGamesNarrowsByState(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	run := publishedRun(t, pool)
	addSampleGames(t, pool,
		game{"Intermezzo S24 - Bronze 1 game 1", "intermezzo", "24", "", "Bronze 1", 1, day("2024-01-02")},
		game{"Intermezzo S24 - Bronze 1 game 2", "intermezzo", "24", "", "Bronze 1", 2, day("2024-01-09")},
		game{"Intermezzo S24 - Bronze 1 game 3", "intermezzo", "24", "", "Bronze 1", 3, day("2024-01-09")},
	)
	setGameState(t, pool, "Intermezzo S24 - Bronze 1 game 2", "never_played")
	setGameState(t, pool, "Intermezzo S24 - Bronze 1 game 3", "unconfirmed")
	r := NewRatingsReader(asReader(t, pool))

	got, err := r.CatalogueGames(ctx, run, "intermezzo", CatalogueGamesFilter{State: "played"})
	if err != nil {
		t.Fatalf("CatalogueGames: %v", err)
	}
	if len(got.Games) != 1 || got.Total != 1 || got.Games[0].State != "played" {
		t.Fatalf("games = %+v, want only 1 played game", got.Games)
	}
}

func TestCatalogueGamesCountEachGamesShownVideos(t *testing.T) {
	_, pool := moviesFixtureAndOwner(t)
	ctx := context.Background()
	run := publishedRun(t, pool)
	s4, s5, _ := tagMovies(t, pool)
	a := NewAdminStore(asAdminLogin(t, pool))
	now := time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC)
	for _, video := range []string{"alice000028", "bob00000003"} {
		if err := a.SetVideoTagging(ctx, video, VideoTagging{Tags: []string{"commentary"}, GameID: &s4, By: "tagger"}, now); err != nil {
			t.Fatalf("SetVideoTagging %s: %v", video, err)
		}
	}
	got, err := NewRatingsReader(asReader(t, pool)).CatalogueGames(ctx, run, "worlds", CatalogueGamesFilter{Page: 1})
	if err != nil {
		t.Fatalf("CatalogueGames: %v", err)
	}
	videos := map[int64]int{}
	for _, g := range got.Games {
		videos[g.ID] = g.Videos
	}
	if diff := cmp.Diff(map[int64]int{s4: 2, s5: 1}, videos); diff != "" {
		t.Errorf("videos by game, a video not about TTA left out (-want +got):\n%s", diff)
	}
}

func TestCatalogueGamesOpenOnTheGamesPage(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	run := publishedRun(t, pool)
	games := []game{{"Wimbledon 2024 Stage 1 - group 1 game 1", "wimbledon", "2024", "Stage 1", "group 1", 1, day("2024-07-01")}}
	for n := 1; n <= catalogueGamesPage+1; n++ {
		games = append(games, game{fmt.Sprintf("Intermezzo S24 - Bronze 1 game %d", n), "intermezzo", "24", "", "Bronze 1", n, day("2024-01-02").AddDate(0, 0, n)})
	}
	addSampleGames(t, pool, games...)
	id := func(name string) int64 {
		var id int64
		if err := pool.QueryRow(ctx, "SELECT game_id FROM games WHERE name = $1", name).Scan(&id); err != nil {
			t.Fatalf("finding game %q: %v", name, err)
		}
		return id
	}
	oldest, newest, elsewhere := id("Intermezzo S24 - Bronze 1 game 1"), id("Intermezzo S24 - Bronze 1 game 51"), id("Wimbledon 2024 Stage 1 - group 1 game 1")
	r := NewRatingsReader(asReader(t, pool))

	tests := []struct {
		name     string
		filter   CatalogueGamesFilter
		wantPage int
	}{
		{"the oldest game is on the last page", CatalogueGamesFilter{Game: oldest, Page: 1}, 2},
		{"the newest game is on the first", CatalogueGamesFilter{Game: newest, Page: 2}, 1},
		{"the page holding it under the filter", CatalogueGamesFilter{Game: oldest, Group: "Bronze 1", Page: 1}, 2},
		{"a game the filter does not keep leaves the page asked", CatalogueGamesFilter{Game: elsewhere, Page: 2}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := r.CatalogueGames(ctx, run, "intermezzo", tt.filter)
			if err != nil {
				t.Fatalf("CatalogueGames: %v", err)
			}
			if got.Page != tt.wantPage {
				t.Errorf("page = %d, want %d", got.Page, tt.wantPage)
			}
		})
	}
}
