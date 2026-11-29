//go:build integration

package store

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pressly/goose/v3"

	"ttacommunity/backend/internal/matchcsv"
)

// taggedGames places three games and returns their ids: worlds 2024 Stage 4 (ann, bob, cat; cat starts, then
// ann, then bob), worlds 2024 Stage 5 (ann, dan) and Intermezzo 24 (bob, cat).
func taggedGames(t *testing.T, pool *pgxpool.Pool) (s4, s5, im int64) {
	t.Helper()
	return taggedGamesFrom(t, pool, time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC))
}

// taggedGamesFrom is taggedGames with the first game played on day, the second 10 days later, the third 20.
func taggedGamesFrom(t *testing.T, pool *pgxpool.Pool, day time.Time) (s4, s5, im int64) {
	t.Helper()
	ctx := context.Background()
	games := []matchcsv.Match{
		{File: "m.csv", Line: 2, Tournament: "Worlds 2024 Stage 4 - Lower 12 game 3", Date: day,
			Players: []matchcsv.Player{{Name: "ann", Score: 3}, {Name: "bob", Score: 2}, {Name: "cat", Score: 1}}},
		{File: "m.csv", Line: 3, Tournament: "Worlds 2024 Stage 5 - Upper 1 game 1", Date: day.AddDate(0, 0, 10),
			Players: []matchcsv.Player{{Name: "ann", Score: 2}, {Name: "dan", Score: 1}}},
		{File: "m.csv", Line: 4, Tournament: "Intermezzo S24 - Bronze 1 game 3", Date: day.AddDate(0, 0, 20),
			Players: []matchcsv.Player{{Name: "bob", Score: 2}, {Name: "cat", Score: 1}}},
	}
	if _, err := LoadMatches(ctx, pool, games, nil); err != nil {
		t.Fatalf("LoadMatches: %v", err)
	}
	if _, err := ClassifyMatches(ctx, pool); err != nil {
		t.Fatalf("ClassifyMatches: %v", err)
	}
	id := func(name string) int64 {
		var id int64
		if err := pool.QueryRow(ctx, "SELECT game_id FROM games WHERE name = $1", name).Scan(&id); err != nil {
			t.Fatalf("finding game %q: %v", name, err)
		}
		return id
	}
	s4, s5, im = id(games[0].Tournament), id(games[1].Tournament), id(games[2].Tournament)
	_, err := pool.Exec(ctx, `
		UPDATE seats s SET starting_position = x.pos
		FROM players p, (VALUES ('cat', 0), ('ann', 1), ('bob', 2)) AS x(name, pos)
		WHERE s.game_id = $1 AND p.player_id = s.player_id AND p.name = x.name`, s4)
	if err != nil {
		t.Fatalf("setting starting positions: %v", err)
	}
	return s4, s5, im
}

// tagMovies tags four of moviesFixture's videos with taggedGames' games, as the tagger.
func tagMovies(t *testing.T, pool *pgxpool.Pool) (s4, s5, im int64) {
	t.Helper()
	s4, s5, im = taggedGames(t, pool)
	a := NewAdminStore(asAdminLogin(t, pool))
	now := time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)
	for _, v := range []struct {
		id   string
		game int64
		tags []string
	}{
		{"alice000030", s4, []string{"review", "tournament game", "3p"}},
		{"alice000029", s5, []string{"commentary", "tournament game", "2p"}},
		{"bob00000001", im, []string{"review", "tournament game", "2p", "live"}},
		{"bob00000002", 0, []string{"guide"}},
	} {
		var game *int64
		if v.game != 0 {
			game = &v.game
		}
		if err := a.SetVideoTagging(context.Background(), v.id, VideoTagging{Tags: v.tags, GameID: game, By: "tagger"}, now); err != nil {
			t.Fatalf("SetVideoTagging %s: %v", v.id, err)
		}
	}
	return s4, s5, im
}

func TestMoviesFiltersByTagsTournamentPlayersAndGame(t *testing.T) {
	pub, pool := moviesFixtureAndOwner(t)
	_, s5, _ := tagMovies(t, pool)
	tests := []struct {
		name      string
		q         MoviesQuery
		wantTotal int
		wantFirst string
	}{
		{"one tag", MoviesQuery{Tags: []string{"guide"}}, 1, "bob00000002"},
		{"tags of one kind, any of them", MoviesQuery{Tags: []string{"review", "commentary"}}, 3, "bob00000001"},
		{"tags of two kinds, both", MoviesQuery{Tags: []string{"commentary", "3p"}}, 0, ""},
		{"a tournament", MoviesQuery{Tournament: "worlds"}, 2, "alice000030"},
		{"a tournament's season and stage", MoviesQuery{Tournament: "worlds", Season: "2024", Stage: "Stage 5"}, 1, "alice000029"},
		{"a player, in any case", MoviesQuery{Players: []string{"ANN"}}, 2, "alice000030"},
		{"every player named is in the game", MoviesQuery{Players: []string{"ann", "cat"}}, 1, "alice000030"},
		{"two players in two games", MoviesQuery{Players: []string{"bob", "cat"}}, 2, "bob00000001"},
		{"one game", MoviesQuery{Game: s5}, 1, "alice000029"},
		{"a filter and a creator", MoviesQuery{Tournament: "worlds", Channels: []string{bobChannel}}, 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			feed, err := pub.Movies(context.Background(), tt.q)
			if err != nil {
				t.Fatalf("Movies(%+v): %v", tt.q, err)
			}
			if feed.Total != tt.wantTotal || len(feed.Videos) != tt.wantTotal {
				t.Fatalf("got total %d with %d on the page, want %d", feed.Total, len(feed.Videos), tt.wantTotal)
			}
			if tt.wantTotal > 0 && feed.Videos[0].VideoID != tt.wantFirst {
				t.Errorf("got first = %q, want %q", feed.Videos[0].VideoID, tt.wantFirst)
			}
		})
	}
}

func TestMoviesCountsEachCreatorUnderTheFilters(t *testing.T) {
	pub, pool := moviesFixtureAndOwner(t)
	tagMovies(t, pool)
	feed, err := pub.Movies(context.Background(), MoviesQuery{Tournament: "worlds"})
	if err != nil {
		t.Fatalf("Movies: %v", err)
	}
	got := map[string]int{}
	for _, c := range feed.Creators {
		got[c.ChannelID] = c.Videos
	}
	if got[aliceChannel] != 2 || got[bobChannel] != 0 {
		t.Errorf("got counts %v, want Alice 2 and Bob 0", got)
	}
}

func TestMoviesVideoCarriesItsTagsAndGame(t *testing.T) {
	pub, pool := moviesFixtureAndOwner(t)
	s4, _, _ := tagMovies(t, pool)
	feed, err := pub.Movies(context.Background(), MoviesQuery{Game: s4})
	if err != nil || len(feed.Videos) != 1 {
		t.Fatalf("Movies(game %d) = %d videos, %v; want 1", s4, len(feed.Videos), err)
	}
	v := feed.Videos[0]
	if want := []string{"review", "tournament game", "3p"}; !slices.Equal(v.Tags, want) {
		t.Errorf("got tags %q, want %q", v.Tags, want)
	}
	if v.Game == nil {
		t.Fatal("got no game, want worlds 2024 Stage 4")
	}
	g := *v.Game
	if g.GameID != s4 || g.Tournament != "worlds" || g.TournamentName != "World Championship" || g.Season != "2024" ||
		g.Stage != "Stage 4" || g.Group != "Lower 12" || g.Number != 3 {
		t.Errorf("got game %+v, want game %d of worlds 2024 Stage 4, Lower 12, game 3", g, s4)
	}
	if want := []string{"cat", "ann", "bob"}; !slices.Equal(g.Players, want) {
		t.Errorf("got players %q, want %q in starting order", g.Players, want)
	}
}

func TestMoviesMasksADeletedPlayerOfAVideosGame(t *testing.T) {
	pub, owner := moviesFixtureAndOwner(t)
	s4, _, _ := tagMovies(t, owner)
	if _, err := owner.Exec(context.Background(), `
		INSERT INTO player_accounts (cge_user, player_id, name, deleted)
		SELECT 900001, player_id, name, true FROM players WHERE name = 'bob'`); err != nil {
		t.Fatalf("deleting bob's account: %v", err)
	}
	feed, err := pub.Movies(context.Background(), MoviesQuery{Game: s4})
	if err != nil || len(feed.Videos) != 1 || feed.Videos[0].Game == nil {
		t.Fatalf("Movies(game %d): %v", s4, err)
	}
	if want := []string{"cat", "ann", DeletedPlayer}; !slices.Equal(feed.Videos[0].Game.Players, want) {
		t.Errorf("got players %q, want %q", feed.Videos[0].Game.Players, want)
	}
	if _, err := pub.Movies(context.Background(), MoviesQuery{Players: []string{"bob"}}); !errors.Is(err, ErrNoPlayer) {
		t.Errorf("Movies(players bob) error = %v, want ErrNoPlayer for a hidden player", err)
	}
}

func TestMoviesRefusesUnknownFilters(t *testing.T) {
	pub, pool := moviesFixtureAndOwner(t)
	tagMovies(t, pool)
	tests := []struct {
		name string
		q    MoviesQuery
		want error
	}{
		{"an unknown tournament", MoviesQuery{Tournament: "nope"}, ErrTournamentNotFound},
		{"an unknown season", MoviesQuery{Tournament: "worlds", Season: "1999"}, ErrTournamentNotFound},
		{"an unknown stage", MoviesQuery{Tournament: "worlds", Season: "2024", Stage: "Stage 9"}, ErrTournamentNotFound},
		{"an unknown game", MoviesQuery{Game: 999999999}, ErrNoGame},
		{"an unknown player", MoviesQuery{Players: []string{"ann", "nobody"}}, ErrNoPlayer},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := pub.Movies(context.Background(), tt.q); !errors.Is(err, tt.want) {
				t.Errorf("Movies(%+v) error = %v, want %v", tt.q, err, tt.want)
			}
		})
	}
}

func TestMoviesListsTheTournamentsItsVideosShow(t *testing.T) {
	pub, pool := moviesFixtureAndOwner(t)
	tagMovies(t, pool)
	feed, err := pub.Movies(context.Background(), MoviesQuery{})
	if err != nil {
		t.Fatalf("Movies: %v", err)
	}
	var got []string
	for _, tr := range feed.Tournaments {
		got = append(got, tr.Tournament+"|"+tr.Name+"|"+tr.Season+"|"+tr.Stage)
	}
	want := []string{"intermezzo|Intermezzo|24|", "worlds|World Championship|2024|Stage 4", "worlds|World Championship|2024|Stage 5"}
	if !slices.Equal(got, want) {
		t.Errorf("got tournaments %q, want %q", got, want)
	}
}

func TestSetVideoTaggingKeepsAnAdminsCorrection(t *testing.T) {
	pub, owner := moviesFixtureAndOwner(t)
	s4, s5, _ := tagMovies(t, owner)
	a := NewAdminStore(asAdminLogin(t, owner))
	ctx := context.Background()
	now := time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC)
	tags := func() []string {
		feed, err := pub.Movies(ctx, MoviesQuery{Search: "Game 30"})
		if err != nil || len(feed.Videos) != 1 {
			t.Fatalf("Movies: %d videos, %v", len(feed.Videos), err)
		}
		return feed.Videos[0].Tags
	}

	if err := a.SetVideoTagging(ctx, "alice000030", VideoTagging{Tags: []string{"commentary"}, GameID: &s5, By: "tagger"}, now); err != nil {
		t.Fatalf("tagger retagging: %v", err)
	}
	if got := tags(); !slices.Equal(got, []string{"commentary"}) {
		t.Errorf("after the tagger retags, got %q, want [commentary]", got)
	}
	if err := a.SetVideoTagging(ctx, "alice000030", VideoTagging{Tags: []string{"review", "3p"}, GameID: &s4, By: "admin"}, now); err != nil {
		t.Fatalf("admin correcting: %v", err)
	}
	if err := a.SetVideoTagging(ctx, "alice000030", VideoTagging{Tags: []string{"news"}, By: "tagger"}, now); !errors.Is(err, ErrAdminTagged) {
		t.Errorf("tagger after admin: error = %v, want ErrAdminTagged", err)
	}
	if got := tags(); !slices.Equal(got, []string{"review", "3p"}) {
		t.Errorf("after the tagger is refused, got %q, want the admin's [review 3p]", got)
	}
	if err := a.SetVideoTagging(ctx, "alice000030", VideoTagging{Tags: []string{"review"}, By: "admin"}, now); err != nil {
		t.Errorf("admin correcting again: %v", err)
	}
}

func TestSetVideoTaggingRefusesWhatIsNotThere(t *testing.T) {
	_, owner := moviesFixtureAndOwner(t)
	a := NewAdminStore(asAdminLogin(t, owner))
	missing := int64(999999999)
	tests := []struct {
		name  string
		video string
		vt    VideoTagging
		want  error
	}{
		{"an unknown video", "nobody00001", VideoTagging{Tags: []string{"commentary"}, By: "tagger"}, ErrNoVideo},
		{"an unknown game", "alice000001", VideoTagging{Tags: []string{"commentary"}, GameID: &missing, By: "tagger"}, ErrNoGame},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := a.SetVideoTagging(context.Background(), tt.video, tt.vt, time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC))
			if !errors.Is(err, tt.want) {
				t.Errorf("SetVideoTagging error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestVideoTagsRefuseATagNotOnTheList(t *testing.T) {
	_, owner := moviesFixtureAndOwner(t)
	a := NewAdminStore(asAdminLogin(t, owner))
	err := a.SetVideoTagging(context.Background(), "alice000001", VideoTagging{Tags: []string{"invented"}, By: "tagger"}, time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC))
	if err == nil {
		t.Error("SetVideoTagging with an invented tag: got no error, want the database's refusal")
	}
}

func TestGameCandidatesFindTheGamesOfExactlyThesePlayers(t *testing.T) {
	pub, pool := moviesFixtureAndOwner(t)
	s4, s5, _ := taggedGames(t, pool)
	around := time.Date(2024, 3, 12, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name      string
		q         GameCandidatesQuery
		wantGames []int64
		wantOrder bool
	}{
		{"the players in starting order", GameCandidatesQuery{Players: []string{"CAT", "ann", "bob"}}, []int64{s4}, true},
		{"the players in another order", GameCandidatesQuery{Players: []string{"ann", "bob", "cat"}}, []int64{s4}, false},
		{"fewer players than the game had", GameCandidatesQuery{Players: []string{"ann", "bob"}}, nil, false},
		{"near a date", GameCandidatesQuery{Players: []string{"ann", "dan"}, Near: &around}, []int64{s5}, false},
		{"long after the game", GameCandidatesQuery{Players: []string{"ann", "dan"}, Near: ptr(around.AddDate(2, 0, 0))}, nil, false},
		{"in a tournament", GameCandidatesQuery{Players: []string{"ann", "dan"}, Tournament: "intermezzo"}, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := pub.GameCandidates(context.Background(), tt.q)
			if err != nil {
				t.Fatalf("GameCandidates(%+v): %v", tt.q, err)
			}
			var ids []int64
			for _, g := range got {
				ids = append(ids, g.GameID)
			}
			if !slices.Equal(ids, tt.wantGames) {
				t.Fatalf("got games %v, want %v", ids, tt.wantGames)
			}
			if len(got) == 1 && got[0].OrderMatches != tt.wantOrder {
				t.Errorf("got order matches %v, want %v", got[0].OrderMatches, tt.wantOrder)
			}
		})
	}
}

func TestGameCandidatesGiveEachSeatsStartPlaceAndScore(t *testing.T) {
	pub, pool := moviesFixtureAndOwner(t)
	s4, _, _ := taggedGames(t, pool)
	got, err := pub.GameCandidates(context.Background(), GameCandidatesQuery{Players: []string{"cat", "ann", "bob"}})
	if err != nil || len(got) != 1 {
		t.Fatalf("GameCandidates: %d games, %v", len(got), err)
	}
	g := got[0]
	if g.GameID != s4 || g.Tournament != "worlds" || g.Season != "2024" || g.Stage != "Stage 4" || g.Group != "Lower 12" || g.Number != 3 {
		t.Errorf("got %+v, want game %d of worlds 2024 Stage 4, Lower 12, game 3", g, s4)
	}
	want := []CandidateSeat{{Name: "cat", Start: 1, Place: 3, Score: 1}, {Name: "ann", Start: 2, Place: 1, Score: 3}, {Name: "bob", Start: 3, Place: 2, Score: 2}}
	if !slices.Equal(g.Seats, want) {
		t.Errorf("got seats %+v, want %+v", g.Seats, want)
	}
}

func TestVideoTaggingMigratesDownAndBackUp(t *testing.T) {
	_, owner := moviesFixtureAndOwner(t)
	tagMovies(t, owner)
	ctx := context.Background()
	if err := withRatingsMigrations(owner, func(p *goose.Provider) error { _, err := p.DownTo(ctx, 108); return err }); err != nil {
		t.Fatalf("migrating down to 108: %v", err)
	}
	if got := rowsOf(t, owner, "SELECT count(*)::text FROM pg_tables WHERE tablename IN ('video_tagging', 'video_tags')"); len(got) != 1 || got[0] != "0" {
		t.Errorf("tagging tables after the Down = %q, want none", got)
	}
	if err := withRatingsMigrations(owner, func(p *goose.Provider) error { _, err := p.Up(ctx); return err }); err != nil {
		t.Fatalf("migrating back up: %v", err)
	}
	if got := rowsOf(t, owner, "SELECT count(*)::text FROM video_tagging"); len(got) != 1 || got[0] != "0" {
		t.Errorf("video_tagging after the Up = %q, want an empty table", got)
	}
}

func TestAWaitingVideoIsLinkedOnceItsGameArrives(t *testing.T) {
	pub, owner := moviesFixtureAndOwner(t)
	a := NewAdminStore(asAdminLogin(t, owner))
	ctx := context.Background()
	now := time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC)
	set := func(video string, vt VideoTagging) {
		t.Helper()
		if err := a.SetVideoTagging(ctx, video, vt, now); err != nil {
			t.Fatalf("SetVideoTagging %s: %v", video, err)
		}
	}
	set("alice000030", VideoTagging{Tags: []string{"review"}, Players: []string{"Cat", "ann", "bob"}, By: "tagger"})
	set("alice000029", VideoTagging{Tags: []string{"commentary"}, Code: "ABCDEFGHIJ", By: "tagger"})
	set("alice000028", VideoTagging{Tags: []string{"commentary"}, Players: []string{"bob", "cat"}, By: "tagger"})

	feed, err := pub.Movies(ctx, MoviesQuery{Search: "Game 30"})
	if err != nil || len(feed.Videos) != 1 {
		t.Fatalf("Movies: %d videos, %v", len(feed.Videos), err)
	}
	if v := feed.Videos[0]; v.Game != nil || !slices.Equal(v.Players, []string{"Cat", "ann", "bob"}) {
		t.Errorf("before its game arrives, got game %v and players %q, want none and the players read", v.Game, v.Players)
	}

	s4, s5, _ := taggedGamesFrom(t, owner, time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC))
	if _, err := owner.Exec(ctx, "UPDATE games SET share_code = 'ABCDEFGHIJ' WHERE game_id = $1", s5); err != nil {
		t.Fatalf("giving game %d a code: %v", s5, err)
	}
	checked, linked, err := a.LinkWaitingVideos(ctx)
	if err != nil {
		t.Fatalf("LinkWaitingVideos: %v", err)
	}
	if checked != 3 || linked != 2 {
		t.Errorf("got %d checked and %d linked, want 3 and 2 (bob and cat's game has no starting order)", checked, linked)
	}
	for _, tt := range []struct {
		search string
		want   int64
	}{{"Game 30", s4}, {"Game 29", s5}, {"Game 28", 0}} {
		feed, err := pub.Movies(ctx, MoviesQuery{Search: tt.search})
		if err != nil || len(feed.Videos) != 1 {
			t.Fatalf("Movies(%s): %d videos, %v", tt.search, len(feed.Videos), err)
		}
		var got int64
		if g := feed.Videos[0].Game; g != nil {
			got = g.GameID
		}
		if got != tt.want {
			t.Errorf("%s: got game %d, want %d", tt.search, got, tt.want)
		}
	}
}

func TestAWaitingVideoIsNotLinkedToAGameLongBeforeIt(t *testing.T) {
	_, owner := moviesFixtureAndOwner(t)
	a := NewAdminStore(asAdminLogin(t, owner))
	ctx := context.Background()
	taggedGames(t, owner)
	if err := a.SetVideoTagging(ctx, "alice000030", VideoTagging{Players: []string{"cat", "ann", "bob"}, By: "tagger"}, time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("SetVideoTagging: %v", err)
	}
	if _, linked, err := a.LinkWaitingVideos(ctx); err != nil || linked != 0 {
		t.Errorf("LinkWaitingVideos = %d linked, %v; want none for a game over 400 days before the video", linked, err)
	}
}

func TestSettingAKnownGamesCodeLinksTheVideoAtOnce(t *testing.T) {
	pub, owner := moviesFixtureAndOwner(t)
	a := NewAdminStore(asAdminLogin(t, owner))
	ctx := context.Background()
	s4, _, _ := taggedGames(t, owner)
	if _, err := owner.Exec(ctx, "UPDATE games SET share_code = 'KLMNOPQRST' WHERE game_id = $1", s4); err != nil {
		t.Fatalf("giving game %d a code: %v", s4, err)
	}
	if err := a.SetVideoTagging(ctx, "alice000030", VideoTagging{Code: "KLMNOPQRST", By: "admin"}, time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("SetVideoTagging: %v", err)
	}
	feed, err := pub.Movies(ctx, MoviesQuery{Game: s4})
	if err != nil || len(feed.Videos) != 1 || feed.Videos[0].Code != "KLMNOPQRST" {
		t.Errorf("Movies(game %d): %d videos, %v; want the video, with its code", s4, len(feed.Videos), err)
	}
}

func TestSetVideoTaggingRefusesACodeThatIsNotOne(t *testing.T) {
	_, owner := moviesFixtureAndOwner(t)
	a := NewAdminStore(asAdminLogin(t, owner))
	for _, code := range []string{"SHORT", "TOOLONGCODEX", "ABCD1234"} {
		err := a.SetVideoTagging(context.Background(), "alice000001", VideoTagging{Code: code, By: "admin"}, time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC))
		if !errors.Is(err, ErrBadCode) {
			t.Errorf("SetVideoTagging with code %q: error = %v, want ErrBadCode", code, err)
		}
	}
}

func TestMoviesMasksAHiddenPlayerAWaitingVideoNames(t *testing.T) {
	pub, owner := moviesFixtureAndOwner(t)
	a := NewAdminStore(asAdminLogin(t, owner))
	ctx := context.Background()
	addPlayers(t, owner, "eve")
	if _, err := owner.Exec(ctx, `INSERT INTO player_accounts (cge_user, player_id, name, banned)
		SELECT 900002, player_id, name, true FROM players WHERE name = 'eve'`); err != nil {
		t.Fatalf("banning eve: %v", err)
	}
	if err := a.SetVideoTagging(ctx, "alice000030", VideoTagging{Players: []string{"ann", "EVE"}, By: "tagger"}, time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("SetVideoTagging: %v", err)
	}
	feed, err := pub.Movies(ctx, MoviesQuery{Search: "Game 30"})
	if err != nil || len(feed.Videos) != 1 {
		t.Fatalf("Movies: %v", err)
	}
	if want := []string{"ann", DeletedPlayer}; !slices.Equal(feed.Videos[0].Players, want) {
		t.Errorf("got players %q, want %q", feed.Videos[0].Players, want)
	}
}

func TestAdminMoviesShowsEachVideosTagging(t *testing.T) {
	_, owner := moviesFixtureAndOwner(t)
	a := NewAdminStore(asAdminLogin(t, owner))
	ctx := context.Background()
	if err := a.SetVideoTagging(ctx, "alice000030", VideoTagging{Tags: []string{"commentary", "3p"}, Players: []string{"cat", "ann", "bob"}, Code: "abcdefghij", By: "admin", Note: "frame at 10:00"},
		time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("SetVideoTagging: %v", err)
	}
	state, err := a.AdminMovies(ctx)
	if err != nil {
		t.Fatalf("AdminMovies: %v", err)
	}
	byID := map[string]AdminVideo{}
	for _, v := range state.Videos {
		byID[v.VideoID] = v
	}
	if byID["alice000029"].Tagging != nil {
		t.Errorf("an untagged video: got tagging %+v, want none", byID["alice000029"].Tagging)
	}
	got := byID["alice000030"].Tagging
	if got == nil {
		t.Fatal("a tagged video: got no tagging")
	}
	if !slices.Equal(got.Tags, []string{"commentary", "3p"}) || got.GameID != nil || !slices.Equal(got.Players, []string{"cat", "ann", "bob"}) ||
		got.Code != "ABCDEFGHIJ" || got.By != "admin" || got.Note != "frame at 10:00" {
		t.Errorf("got tagging %+v, want commentary and 3p, no game, cat ann bob, ABCDEFGHIJ, by admin, its note", *got)
	}
}

func TestMoviesSearchFindsAGameCode(t *testing.T) {
	pub, pool := moviesFixtureAndOwner(t)
	s4, _, _ := tagMovies(t, pool)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, "UPDATE games SET share_code = 'KLMNOPQRST' WHERE game_id = $1", s4); err != nil {
		t.Fatalf("setting the game's code: %v", err)
	}
	a := NewAdminStore(asAdminLogin(t, pool))
	if err := a.SetVideoTagging(ctx, "bob00000002", VideoTagging{Tags: []string{"guide"}, Code: "ABCDEFGHIJ", By: "admin"}, time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("SetVideoTagging: %v", err)
	}
	tests := []struct {
		name, search string
		want         []string
	}{
		{"its game's code, in any case", "klmnopqrst", []string{"alice000030"}},
		{"the code a video waits with", "ABCDEFGHIJ", []string{"bob00000002"}},
		{"a code and a title word", "KLMNOPQRST game", []string{"alice000030"}},
		{"never part of a code", "KLMNO", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			feed, err := pub.Movies(ctx, MoviesQuery{Search: tt.search})
			if err != nil {
				t.Fatalf("Movies(%q): %v", tt.search, err)
			}
			var got []string
			for _, v := range feed.Videos {
				got = append(got, v.VideoID)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("Movies(%q) = %q, want %q", tt.search, got, tt.want)
			}
		})
	}
}
