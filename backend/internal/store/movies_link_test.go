//go:build integration

package store

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// linkGame adds a played game on day, loaded from source, whose players take their starting positions in the
// order given, with a share code when code is not "", and returns its id.
func linkGame(t *testing.T, pool *pgxpool.Pool, source string, day time.Time, code string, players ...string) int64 {
	t.Helper()
	ctx := context.Background()
	ensurePlayers(t, pool, players...)
	var id int64
	err := pool.QueryRow(ctx, `
		WITH batch AS (INSERT INTO import_batches (source) VALUES ($1) RETURNING batch_id)
		INSERT INTO games (batch_id, source_file, source_line, name, date, share_code)
		SELECT batch_id, 'link.csv', 1, $2, $3, nullif($4, '') FROM batch RETURNING game_id`,
		source, unique("link game"), day, code).Scan(&id)
	if err != nil {
		t.Fatalf("adding a %s game: %v", source, err)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO seats (game_id, seat, player_id, culture, place, starting_position)
		SELECT $1, x.n, p.player_id, 0, x.n, x.n - 1
		FROM unnest($2::text[]) WITH ORDINALITY AS x(name, n) JOIN players p ON p.name = x.name`, id, players)
	if err != nil {
		t.Fatalf("seating a %s game: %v", source, err)
	}
	return id
}

func TestAWaitingVideoIsLinkedToItsGame(t *testing.T) {
	pool := alone(t) // the newest game of CGE's extract is a fact of the whole database
	ctx := context.Background()
	a := NewAdminStore(asAdminLogin(t, pool))
	day := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	const channel = "UC0000000000000000000115"
	if _, err := a.AddMovieChannel(ctx, channel, "Invented Caster", nil, false, day); err != nil {
		t.Fatalf("AddMovieChannel: %v", err)
	}
	type played struct {
		source  string
		before  int
		code    string
		players []string
	}
	tests := []struct {
		name    string
		tags    []string
		players []string
		code    string
		games   []played
		// stale and fresh are the game linked (an index into games, -1 for none) while CGE's extract ends on
		// the video's day, and once it goes past it.
		stale, fresh int
	}{
		{name: "the one game of its players in their order, from the extract", tags: []string{"tournament game"}, players: []string{"l1a", "l1b"},
			games: []played{{"load", 10, "", []string{"l1a", "l1b"}}}, stale: -1, fresh: 0},
		{name: "the one game of its players in their order, recorded here", tags: []string{"tournament game"}, players: []string{"L2A", "l2b"},
			games: []played{{"admin", 1, "", []string{"l2a", "l2b"}}}, stale: 0, fresh: 0},
		{name: "a game in another starting order", tags: []string{"tournament game"}, players: []string{"l3a", "l3b"},
			games: []played{{"admin", 1, "", []string{"l3b", "l3a"}}}, stale: -1, fresh: -1},
		{name: "a game of more players", tags: []string{"tournament game"}, players: []string{"l4a", "l4b"},
			games: []played{{"admin", 1, "", []string{"l4a", "l4b", "l4c"}}}, stale: -1, fresh: -1},
		{name: "a game 90 days before", tags: []string{"tournament game"}, players: []string{"l5a", "l5b"},
			games: []played{{"admin", 90, "", []string{"l5a", "l5b"}}}, stale: 0, fresh: 0},
		{name: "a game 91 days before", tags: []string{"tournament game"}, players: []string{"l6a", "l6b"},
			games: []played{{"admin", 91, "", []string{"l6a", "l6b"}}}, stale: -1, fresh: -1},
		{name: "two games in that order", tags: []string{"tournament game"}, players: []string{"l7a", "l7b"},
			games: []played{{"admin", 1, "", []string{"l7a", "l7b"}}, {"admin", 5, "", []string{"l7a", "l7b"}}}, stale: -1, fresh: -1},
		{name: "a game recorded here and one from the extract, in that order", tags: []string{"tournament game"}, players: []string{"l8a", "l8b"},
			games: []played{{"admin", 1, "", []string{"l8a", "l8b"}}, {"load", 5, "", []string{"l8a", "l8b"}}}, stale: -1, fresh: -1},
		{name: "a video not tagged a tournament game", tags: []string{"casual game"}, players: []string{"l9a", "l9b"},
			games: []played{{"admin", 1, "", []string{"l9a", "l9b"}}}, stale: -1, fresh: -1},
		{name: "a replay code, whatever the tags and the extract", tags: []string{"casual game"}, code: "LINKCODEAA",
			games: []played{{"load", 200, "LINKCODEAA", []string{"l10a", "l10b"}}}, stale: 0, fresh: 0},
	}
	linkGame(t, pool, "load", day, "", "other1", "other2")
	ids := make([][]int64, len(tests))
	videos := make([]string, len(tests))
	for i, tt := range tests {
		for _, g := range tt.games {
			ids[i] = append(ids[i], linkGame(t, pool, g.source, day.AddDate(0, 0, -g.before), g.code, g.players...))
		}
		videos[i] = fmt.Sprintf("link%07d", i)
		v := PushedVideo{VideoID: videos[i], ChannelID: channel, Title: tt.name, PublishedAt: day.Add(12 * time.Hour), ThumbnailURL: "x", TTA: true, Reason: "invented"}
		if err := a.SaveMovieVideo(ctx, v, day); err != nil {
			t.Fatalf("SaveMovieVideo: %v", err)
		}
		if err := a.SetVideoTagging(ctx, videos[i], VideoTagging{Tags: tt.tags, Players: tt.players, Code: tt.code, By: "tagger"}, day); err != nil {
			t.Fatalf("SetVideoTagging %q: %v", tt.name, err)
		}
	}
	linked := func(i int) int {
		var game *int64
		if err := pool.QueryRow(ctx, "SELECT game_id FROM video_tagging WHERE video_id = $1", videos[i]).Scan(&game); err != nil {
			t.Fatalf("reading video %s's game: %v", videos[i], err)
		}
		if game == nil {
			return -1
		}
		return slices.Index(ids[i], *game)
	}
	for i, tt := range tests {
		if got := linked(i); got != tt.stale {
			t.Errorf("%s, the extract ending on the video's day: linked game %d, want %d", tt.name, got, tt.stale)
		}
	}
	linkGame(t, pool, "load", day.AddDate(0, 0, 1), "", "other1", "other2")
	if _, _, err := a.LinkWaitingVideos(ctx); err != nil {
		t.Fatalf("LinkWaitingVideos: %v", err)
	}
	for i, tt := range tests {
		if got := linked(i); got != tt.fresh {
			t.Errorf("%s, the extract past the video's day: linked game %d, want %d", tt.name, got, tt.fresh)
		}
	}
}

func TestFramesAreReadOnlyForTheTaggersVideosWithoutACodeGameOrPlayers(t *testing.T) {
	_, a, _, now, ids := pushSetup(t)
	ctx := context.Background()
	hide := false
	tests := []struct {
		name    string
		tagging *VideoTagging
		hidden  bool
		tries   int
		want    bool
	}{
		{name: "the tagger's, with tags alone", tagging: &VideoTagging{Tags: []string{"tournament game"}, By: "tagger"}, want: true},
		{name: "tried twice", tagging: &VideoTagging{By: "tagger"}, tries: 2, want: true},
		{name: "tried three times", tagging: &VideoTagging{By: "tagger"}, tries: 3},
		{name: "with a replay code", tagging: &VideoTagging{Code: "FRAMECODEA", By: "tagger"}},
		{name: "with players", tagging: &VideoTagging{Players: []string{"ann", "bob"}, By: "tagger"}},
		{name: "an admin's", tagging: &VideoTagging{By: "admin"}},
		{name: "not tagged yet"},
		{name: "hidden by an admin", tagging: &VideoTagging{By: "tagger"}, hidden: true},
	}
	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id := fmt.Sprintf("%s%d", ids.video[:10], i)
			v := PushedVideo{VideoID: id, ChannelID: ids.channel, Title: tt.name, PublishedAt: now, ThumbnailURL: "x", TTA: true, Reason: "invented"}
			if err := a.SaveMovieVideo(ctx, v, now); err != nil {
				t.Fatalf("SaveMovieVideo: %v", err)
			}
			if tt.tagging != nil {
				if err := a.SetVideoTagging(ctx, id, *tt.tagging, now); err != nil {
					t.Fatalf("SetVideoTagging: %v", err)
				}
			}
			if tt.hidden {
				if err := a.SetMovieVideoOverride(ctx, id, &hide); err != nil {
					t.Fatalf("SetMovieVideoOverride: %v", err)
				}
			}
			for range tt.tries {
				if err := a.NoteFrameTry(ctx, id, false); err != nil {
					t.Fatalf("NoteFrameTry: %v", err)
				}
			}
			one, err := a.VideosNeedingFrames(ctx, id, 10)
			if err != nil {
				t.Fatalf("VideosNeedingFrames: %v", err)
			}
			all, err := a.VideosNeedingFrames(ctx, "", 100000)
			if err != nil {
				t.Fatalf("VideosNeedingFrames: %v", err)
			}
			if slices.Contains(one, id) != tt.want || slices.Contains(all, id) != tt.want {
				t.Errorf("asked alone: %v, among all: %v, want both %v", slices.Contains(one, id), slices.Contains(all, id), tt.want)
			}
		})
	}
}

func TestPlayersReadFromFramesAreSavedOnceWithTheirCount(t *testing.T) {
	_, a, _, now, ids := pushSetup(t)
	ctx := context.Background()
	v := PushedVideo{VideoID: ids.video, ChannelID: ids.channel, Title: "A final", PublishedAt: now, ThumbnailURL: "x", TTA: true, Reason: "invented"}
	if err := a.SaveMovieVideo(ctx, v, now); err != nil {
		t.Fatalf("SaveMovieVideo: %v", err)
	}
	if err := a.SetVideoTagging(ctx, ids.video, VideoTagging{Tags: []string{"tournament game", "2p"}, By: "tagger", Note: "Claude read the video's text."}, now); err != nil {
		t.Fatalf("SetVideoTagging: %v", err)
	}
	read := func() (players, tags []string, tries int) {
		t.Helper()
		err := a.pool.QueryRow(ctx, `SELECT players, frame_tries, array(SELECT tag FROM video_tags t WHERE t.video_id = vt.video_id ORDER BY tag)
			FROM video_tagging vt WHERE video_id = $1`, ids.video).Scan(&players, &tries, &tags)
		if err != nil {
			t.Fatalf("reading the video's tagging: %v", err)
		}
		return players, tags, tries
	}
	saved, err := a.SetVideoFramePlayers(ctx, ids.video, []string{"cat", "ann", "bob"}, now)
	players, tags, tries := read()
	if err != nil || !saved || !slices.Equal(players, []string{"cat", "ann", "bob"}) || !slices.Equal(tags, []string{"3p", "tournament game"}) || tries != 1 {
		t.Fatalf("SetVideoFramePlayers = %v, %v leaving players %q, tags %q and %d tries; want the three in order, 3p for 2p, one try", saved, err, players, tags, tries)
	}
	saved, err = a.SetVideoFramePlayers(ctx, ids.video, []string{"dan", "eve"}, now)
	if players, _, _ := read(); err != nil || saved || !slices.Equal(players, []string{"cat", "ann", "bob"}) {
		t.Errorf("a second reading = %v, %v leaving players %q, want it refused and the first kept", saved, err, players)
	}
	if err := a.NoteFrameTry(ctx, ids.video, true); err != nil {
		t.Fatalf("NoteFrameTry: %v", err)
	}
	if _, _, tries := read(); tries < 3 {
		t.Errorf("after a final try %d tries are counted, want no more to be made (3 or more)", tries)
	}
}
