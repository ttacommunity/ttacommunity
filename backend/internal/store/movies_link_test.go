//go:build integration

package store

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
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
		{name: "with one player's name, as a title gives one", tagging: &VideoTagging{Players: []string{"ann"}, By: "tagger"}, want: true},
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
	if err := a.SetVideoTagging(ctx, ids.video, VideoTagging{Tags: []string{"tournament game", "2p"}, By: "tagger", Note: "Gemini read the video's text."}, now); err != nil {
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

func TestPlayersReadFromFramesReplaceTheOneNameATitleGave(t *testing.T) {
	_, a, _, now, ids := pushSetup(t)
	ctx := context.Background()
	v := PushedVideo{VideoID: ids.video, ChannelID: ids.channel, Title: "Pulse vs ann", PublishedAt: now, ThumbnailURL: "x", TTA: true, Reason: "invented"}
	if err := a.SaveMovieVideo(ctx, v, now); err != nil {
		t.Fatalf("SaveMovieVideo: %v", err)
	}
	if err := a.SetVideoTagging(ctx, ids.video, VideoTagging{Tags: []string{"pulse"}, Players: []string{"ann"}, By: "tagger"}, now); err != nil {
		t.Fatalf("SetVideoTagging: %v", err)
	}
	saved, err := a.SetVideoFramePlayers(ctx, ids.video, []string{"bob", "ann"}, now)
	var players []string
	if err := a.pool.QueryRow(ctx, "SELECT players FROM video_tagging WHERE video_id = $1", ids.video).Scan(&players); err != nil {
		t.Fatalf("reading the video's players: %v", err)
	}
	if err != nil || !saved || !slices.Equal(players, []string{"bob", "ann"}) {
		t.Errorf("SetVideoFramePlayers = %v, %v leaving players %q, want bob and ann saved", saved, err, players)
	}
}

// pulseCode returns a share code of 10 letters that no other test uses.
func pulseCode() string {
	code, v := "", uniqueN.Add(1)
	for range 8 {
		code, v = string(rune('A'+v%26))+code, v/26
	}
	return "PU" + code
}

// linkPulseMatch adds a Pulse match in state, finished at finished, with a CGE code when code is not "", its
// players seated in the order given, in a season of its own, and returns its id.
func linkPulseMatch(t *testing.T, pool *pgxpool.Pool, state string, finished time.Time, code string, players ...string) int64 {
	t.Helper()
	ids := pulsePlayers(t, pool, players...)
	slot := pulseOpenSlot(t, pool, "s"+snowflake())
	var match int64
	err := pool.QueryRow(context.Background(), `
		WITH m AS (INSERT INTO pulse_matches (season_id, slot_id, mode, reference, game_name, state, cge_game_code, finished_at)
		           SELECT season_id, slot_id, '1v1', $1, 'Pulse game', $2, nullif($3, ''), $4 FROM pulse_slots WHERE slot_id = $5 RETURNING match_id),
		     p AS (INSERT INTO pulse_match_players (match_id, seat, player_id, result, standing, score)
		           SELECT match_id, x.n, x.player, 'finished', x.n, 0 FROM m, unnest($6::bigint[]) WITH ORDINALITY AS x(player, n))
		SELECT match_id FROM m`, "ref-"+snowflake(), state, code, finished, slot, ids).Scan(&match)
	if err != nil {
		t.Fatalf("adding a Pulse match: %v", err)
	}
	return match
}

func TestAPulseVideoIsLinkedToItsPulseMatch(t *testing.T) {
	pool := shared(t)
	ctx := context.Background()
	a := NewAdminStore(asAdminLogin(t, pool))
	day := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	channel := fmt.Sprintf("UC%022d", cgeUser())
	if _, err := a.AddMovieChannel(ctx, channel, "Invented Caster", nil, false, day); err != nil {
		t.Fatalf("AddMovieChannel: %v", err)
	}
	n := names()
	codeA, codeB := pulseCode(), pulseCode()
	type match struct {
		state   string
		hours   int // before the video, or after it when negative
		code    string
		players []string
	}
	tests := []struct {
		name    string
		tags    []string
		players []string
		code    string
		matches []match
		want    int // an index into matches, -1 for none
	}{
		{name: "the code of a finished match, whatever the tags", tags: []string{"casual game"}, code: codeA,
			matches: []match{{"finished", 2000 * 24, codeA, []string{n("a1"), n("a2")}}}, want: 0},
		{name: "the code of a cancelled match", tags: []string{"pulse"}, code: codeB,
			matches: []match{{"cancelled", 2, codeB, []string{n("b1"), n("b2")}}}, want: -1},
		{name: "its players' one finished match", tags: []string{"pulse"}, players: []string{n("c1"), n("c2")},
			matches: []match{{"finished", 3 * 24, "", []string{n("c1"), n("c2")}}}, want: 0},
		{name: "its players in another seat order and case", tags: []string{"pulse"}, players: []string{strings.ToUpper(n("d2")), n("d1")},
			matches: []match{{"finished", 3, "", []string{n("d1"), n("d2")}}}, want: 0},
		{name: "the latest of its players' matches before the video", tags: []string{"pulse"}, players: []string{n("e1"), n("e2")},
			matches: []match{{"finished", 5 * 24, "", []string{n("e1"), n("e2")}}, {"finished", 2 * 24, "", []string{n("e1"), n("e2")}}, {"finished", -1, "", []string{n("e1"), n("e2")}}}, want: 1},
		{name: "a match 90 days before", tags: []string{"pulse"}, players: []string{n("f1"), n("f2")},
			matches: []match{{"finished", 90 * 24, "", []string{n("f1"), n("f2")}}}, want: 0},
		{name: "a match 91 days before", tags: []string{"pulse"}, players: []string{n("g1"), n("g2")},
			matches: []match{{"finished", 91 * 24, "", []string{n("g1"), n("g2")}}}, want: -1},
		{name: "a match of more players", tags: []string{"pulse"}, players: []string{n("h1"), n("h2")},
			matches: []match{{"finished", 3, "", []string{n("h1"), n("h2"), n("h3")}}}, want: -1},
		{name: "a match still running", tags: []string{"pulse"}, players: []string{n("i1"), n("i2")},
			matches: []match{{"running", 3, "", []string{n("i1"), n("i2")}}}, want: -1},
		{name: "a video not tagged pulse", tags: []string{"casual game"}, players: []string{n("j1"), n("j2")},
			matches: []match{{"finished", 3, "", []string{n("j1"), n("j2")}}}, want: -1},
	}
	for _, tt := range tests {
		var ids []int64
		for _, m := range tt.matches {
			finished := day.Add(-time.Duration(m.hours) * time.Hour)
			if m.state != "finished" {
				finished = time.Time{}
			}
			ids = append(ids, linkPulseMatch(t, pool, m.state, finished, m.code, m.players...))
		}
		video := fmt.Sprintf("p%010d", cgeUser())
		v := PushedVideo{VideoID: video, ChannelID: channel, Title: tt.name, PublishedAt: day, ThumbnailURL: "x", TTA: true, Reason: "invented"}
		if err := a.SaveMovieVideo(ctx, v, day); err != nil {
			t.Fatalf("SaveMovieVideo: %v", err)
		}
		if err := a.SetVideoTagging(ctx, video, VideoTagging{Tags: tt.tags, Players: tt.players, Code: tt.code, By: "tagger"}, day); err != nil {
			t.Fatalf("SetVideoTagging %q: %v", tt.name, err)
		}
		var got *int64
		if err := pool.QueryRow(ctx, "SELECT pulse_match_id FROM video_tagging WHERE video_id = $1", video).Scan(&got); err != nil {
			t.Fatalf("reading video %s's Pulse match: %v", video, err)
		}
		gotAt := -1
		if got != nil {
			gotAt = slices.Index(ids, *got)
		}
		if gotAt != tt.want {
			t.Errorf("%s: linked match %d, want %d", tt.name, gotAt, tt.want)
		}
	}
}

func TestTheMoviesFeedShowsAndFindsAPulseVideosMatch(t *testing.T) {
	pool := shared(t)
	ctx := context.Background()
	a := NewAdminStore(asAdminLogin(t, pool))
	r := NewRatingsReader(asReader(t, pool))
	day := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	channel := fmt.Sprintf("UC%022d", cgeUser())
	if _, err := a.AddMovieChannel(ctx, channel, "Invented Caster", nil, false, day); err != nil {
		t.Fatalf("AddMovieChannel: %v", err)
	}
	n := names()
	code := pulseCode()
	match := linkPulseMatch(t, pool, "finished", day.Add(-time.Hour), code, n("ann"), n("bob"))
	video := fmt.Sprintf("p%010d", cgeUser())
	v := PushedVideo{VideoID: video, ChannelID: channel, Title: "Pulse vs bob", PublishedAt: day, ThumbnailURL: "x", TTA: true, Reason: "invented"}
	if err := a.SaveMovieVideo(ctx, v, day); err != nil {
		t.Fatalf("SaveMovieVideo: %v", err)
	}
	if err := a.SetVideoTagging(ctx, video, VideoTagging{Tags: []string{"pulse"}, Players: []string{n("bob"), n("ann")}, By: "tagger"}, day); err != nil {
		t.Fatalf("SetVideoTagging: %v", err)
	}
	tests := []struct {
		name string
		q    MoviesQuery
	}{
		{name: "its creator's videos", q: MoviesQuery{Channels: []string{channel}}},
		{name: "a player of its match", q: MoviesQuery{Channels: []string{channel}, Players: []string{n("ann")}}},
		{name: "its match's code", q: MoviesQuery{Channels: []string{channel}, Search: strings.ToLower(code)}},
		{name: "its match", q: MoviesQuery{PulseMatch: match}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			feed, err := r.Movies(ctx, tt.q)
			if err != nil || len(feed.Videos) != 1 {
				t.Fatalf("Movies = %d videos, %v; want the Pulse video", len(feed.Videos), err)
			}
			m := feed.Videos[0].PulseMatch
			if m == nil || m.MatchID != match || !slices.Equal(m.Players, []string{n("ann"), n("bob")}) {
				t.Errorf("got Pulse match %+v, want match %d with ann and bob in their seats", m, match)
			}
		})
	}
}

func TestTheMoviesFeedForAPulseMatch(t *testing.T) {
	pool := shared(t)
	r := NewRatingsReader(asReader(t, pool))
	n := names()
	unseen := linkPulseMatch(t, pool, "finished", time.Date(2026, 12, 20, 11, 0, 0, 0, time.UTC), "", n("ann"), n("bob"))
	feed, err := r.Movies(context.Background(), MoviesQuery{PulseMatch: unseen})
	if err != nil || len(feed.Videos) != 0 {
		t.Errorf("a match no video shows: %d videos, %v; want none", len(feed.Videos), err)
	}
	if _, err := r.Movies(context.Background(), MoviesQuery{PulseMatch: math.MaxInt64}); !errors.Is(err, ErrNoGame) {
		t.Errorf("an unknown match: %v, want ErrNoGame", err)
	}
}

func TestPulseMatchesCountAndFindTheirShownVideos(t *testing.T) {
	pool := shared(t)
	ctx := context.Background()
	n := names()
	day := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	channel := fmt.Sprintf("UC%022d", cgeUser())
	exec(t, pool, "a channel", "INSERT INTO video_channels (channel_id, name) VALUES ($1, 'Invented Caster')", channel)
	video := func(match int64, tta bool) {
		id := fmt.Sprintf("p%010d", cgeUser())
		exec(t, pool, "a video", `INSERT INTO videos (video_id, channel_id, title, published_at, thumbnail_url, is_tta, tta_reason)
			VALUES ($1, $2, 'Pulse', $3, 'x', $4, 'invented')`, id, channel, day, tta)
		exec(t, pool, "its tagging", "INSERT INTO video_tagging (video_id, pulse_match_id, set_by, set_at) VALUES ($1, $2, 'tagger', $3)", id, match, day)
	}
	twice := linkPulseMatch(t, pool, "finished", day, "", n("ann"), n("bob"))
	hidden := linkPulseMatch(t, pool, "finished", day, "", n("ann"), n("bob"))
	none := linkPulseMatch(t, pool, "finished", day, "", n("ann"), n("bob"))
	video(twice, true)
	video(twice, true)
	video(hidden, false)

	r := NewRatingsReader(asReader(t, pool))
	for _, tt := range []struct {
		name      string
		withVideo bool
		want      map[int64]int
	}{
		{"every match", false, map[int64]int{twice: 2, hidden: 0, none: 0}},
		{"only those with a video", true, map[int64]int{twice: 2}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := r.PulseMatchesPage(ctx, PulseMatchFilter{Players: []string{n("ann")}, WithVideo: tt.withVideo}, signInAt)
			if err != nil {
				t.Fatalf("PulseMatchesPage: %v", err)
			}
			videos := map[int64]int{}
			for _, m := range got.Matches {
				videos[m.MatchID] = m.Videos
			}
			if !maps.Equal(videos, tt.want) || got.Total != len(tt.want) {
				t.Errorf("videos by match = %v of %d, want %v", videos, got.Total, tt.want)
			}
		})
	}
}

func TestSavingAVideoAgainLinksItsNewPulseMatch(t *testing.T) {
	pool := shared(t)
	ctx := context.Background()
	a := NewAdminStore(asAdminLogin(t, pool))
	day := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	channel := fmt.Sprintf("UC%022d", cgeUser())
	if _, err := a.AddMovieChannel(ctx, channel, "Invented Caster", nil, false, day); err != nil {
		t.Fatalf("AddMovieChannel: %v", err)
	}
	n := names()
	first := linkPulseMatch(t, pool, "finished", day.Add(-2*time.Hour), pulseCode(), n("ann"), n("bob"))
	second := linkPulseMatch(t, pool, "finished", day.Add(-time.Hour), pulseCode(), n("ann"), n("bob"))
	video := fmt.Sprintf("p%010d", cgeUser())
	v := PushedVideo{VideoID: video, ChannelID: channel, Title: "Pulse vs bob", PublishedAt: day, ThumbnailURL: "x", TTA: true, Reason: "invented"}
	if err := a.SaveMovieVideo(ctx, v, day); err != nil {
		t.Fatalf("SaveMovieVideo: %v", err)
	}
	var got *int64
	for _, m := range []int64{first, second} {
		var code string
		if err := pool.QueryRow(ctx, "SELECT cge_game_code FROM pulse_matches WHERE match_id = $1", m).Scan(&code); err != nil {
			t.Fatalf("reading match %d's code: %v", m, err)
		}
		if err := a.SetVideoTagging(ctx, video, VideoTagging{Tags: []string{"pulse"}, Code: code, By: "admin"}, day); err != nil {
			t.Fatalf("SetVideoTagging with %s: %v", code, err)
		}
	}
	if err := pool.QueryRow(ctx, "SELECT pulse_match_id FROM video_tagging WHERE video_id = $1", video).Scan(&got); err != nil {
		t.Fatalf("reading the video's Pulse match: %v", err)
	}
	if got == nil {
		t.Fatalf("after saving the second match's code the video shows no match, want %d", second)
	}
	if *got != second {
		t.Errorf("after saving the second match's code the video shows match %d, want %d", *got, second)
	}
}
