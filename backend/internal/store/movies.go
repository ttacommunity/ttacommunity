// Public Movies feed queries: active YouTube creators and chronological non-hidden videos.
package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// hasVideos is whether player p has a linked channel with a video the Movies page shows.
const hasVideos = `EXISTS (
	SELECT 1 FROM video_channels vc JOIN videos v USING (channel_id)
	WHERE vc.player_id = p.player_id AND coalesce(v.tta_override, v.is_tta)
)`

// MovieCreator is one YouTube creator listed in the Movies filter, with how many videos the page shows of theirs.
type MovieCreator struct {
	ChannelID string
	Name      string
	Player    *string
	Videos    int
}

// MovieVideo is one visible video in the public Movies feed, with its tags, the game it shows (nil for none or
// not yet in our data) or the Pulse match (nil for none), and what the video shows of its game: its players in
// starting order (hidden ones masked) and its share code, "" when not known.
type MovieVideo struct {
	VideoID       string
	ChannelID     string
	CreatorName   string
	CreatorPlayer *string
	Title         string
	PublishedAt   time.Time
	ThumbnailURL  string
	Tags          []string
	Game          *MovieGame
	PulseMatch    *MoviePulseMatch
	Players       []string
	Code          string
}

// MovieGame is the game a video shows: where it sits, and its players in starting order (seat order where the
// start is unknown), deleted or banned ones masked.
type MovieGame struct {
	GameID                                           int64
	Tournament, TournamentName, Season, Stage, Group string
	Number                                           int
	Name                                             string
	Players                                          []string
}

// MoviePulseMatch is the TTA Pulse match a video shows: its season, mode, name and finish, and its players in
// seat order, deleted or banned ones masked.
type MoviePulseMatch struct {
	MatchID                  int64
	Season, SeasonName, Mode string
	Name                     string
	FinishedAt               time.Time
	Players                  []string
}

// MovieTournament is one tournament, season and stage that shown videos' games are from, with how many.
type MovieTournament struct {
	Tournament, Name, Season, Stage string
	Videos                          int
}

// MoviesQuery picks a page of the Movies feed: the creators' channels or a player's (all when both are empty),
// words each in the title or the game's code, in any order (any title when empty), tags (any of each kind named),
// the game's tournament slug, season and stage, players who all played in it, one game or one Pulse match; then the sort (newest, oldest, title or creator;
// newest when empty) and the page. Empty fields do not narrow.
type MoviesQuery struct {
	Channels                  []string
	Player                    string
	Search                    string
	Tags                      []string
	Tournament, Season, Stage string
	Players                   []string
	Game                      int64
	PulseMatch                int64
	Sort                      string
	Page                      int
}

// MoviesFeed holds every creator, the tournaments shown videos are from, and one page of the chosen videos.
type MoviesFeed struct {
	Creators           []MovieCreator
	Tournaments        []MovieTournament
	Page, Pages, Total int
	Videos             []MovieVideo
}

// moviesPerPage is how many videos one page of the Movies feed holds.
const moviesPerPage = 24

// movieOrders maps each sort to its ORDER BY, each ending in video_id so pages never overlap.
var movieOrders = map[string]string{
	"":        "v.published_at DESC, v.video_id",
	"newest":  "v.published_at DESC, v.video_id",
	"oldest":  "v.published_at, v.video_id",
	"title":   "lower(v.title), v.video_id",
	"creator": "lower(vc.name), vc.channel_id, v.published_at DESC, v.video_id",
}

// placedGame joins a game g to its group, stage, season (s) and tournament (se).
const placedGame = `games g
	JOIN groups gr ON gr.group_id = g.group_id
	JOIN stages st ON st.stage_id = gr.stage_id
	JOIN tournaments s ON s.tournament_id = st.tournament_id
	JOIN series se ON se.series_id = s.series_id`

// moviesWhere is the condition a shown video v, with its tagging vt, meets to pass q's filters other than the
// creator, and its arguments, numbered from $1.
func moviesWhere(q MoviesQuery) (string, []any) {
	conds := []string{"coalesce(v.tta_override, v.is_tta)"}
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	for _, word := range strings.Fields(q.Search) {
		w := arg(word)
		conds = append(conds, "(strpos(lower(v.title), lower("+w+")) > 0 OR vt.share_code = upper("+w+
			") OR EXISTS (SELECT 1 FROM games g WHERE g.game_id = vt.game_id AND g.share_code = upper("+w+"))"+
			" OR EXISTS (SELECT 1 FROM pulse_matches m WHERE m.match_id = vt.pulse_match_id AND m.cge_game_code = upper("+w+")))")
	}
	for _, group := range VideoTagGroups {
		var chosen []string
		for _, t := range group {
			if slices.Contains(q.Tags, t) {
				chosen = append(chosen, t)
			}
		}
		if chosen != nil {
			conds = append(conds, "EXISTS (SELECT 1 FROM video_tags t WHERE t.video_id = v.video_id AND t.tag = ANY("+arg(chosen)+"))")
		}
	}
	if q.Game != 0 {
		conds = append(conds, "vt.game_id = "+arg(q.Game))
	}
	if q.PulseMatch != 0 {
		conds = append(conds, "vt.pulse_match_id = "+arg(q.PulseMatch))
	}
	if q.Tournament != "" {
		place := "se.slug = " + arg(q.Tournament)
		if q.Season != "" {
			place += " AND s.label = " + arg(q.Season)
		}
		if q.Stage != "" {
			place += " AND st.label = " + arg(q.Stage)
		}
		conds = append(conds, "EXISTS (SELECT 1 FROM "+placedGame+" WHERE g.game_id = vt.game_id AND "+place+")")
	}
	if len(q.Players) > 0 {
		names := lowerNames(q.Players)
		conds = append(conds, "(SELECT count(DISTINCT lower(p.name)) FROM players p WHERE lower(p.name) = ANY("+arg(names)+") AND "+
			"(p.player_id IN (SELECT player_id FROM seats WHERE game_id = vt.game_id) OR "+
			"p.player_id IN (SELECT player_id FROM pulse_match_players WHERE match_id = vt.pulse_match_id))) = "+arg(len(names)))
	}
	return strings.Join(conds, " AND "), args
}

// lowerNames returns names lowered, each once.
func lowerNames(names []string) []string {
	var out []string
	for _, n := range names {
		if l := strings.ToLower(strings.TrimSpace(n)); !slices.Contains(out, l) {
			out = append(out, l)
		}
	}
	return out
}

// Movies returns every creator, with their count of shown videos the filters keep, the tournaments shown videos
// are from, and one page of the chosen creators' videos the filters keep.
// It returns ErrNoChannel when a channel is not linked or the player has none, ErrTournamentNotFound for an
// unknown tournament, season or stage, ErrNoGame for an unknown game or Pulse match, and ErrNoPlayer for a player not known
// or hidden.
func (s *RatingsReader) Movies(ctx context.Context, q MoviesQuery) (MoviesFeed, error) {
	order, ok := movieOrders[q.Sort]
	if !ok {
		return MoviesFeed{}, fmt.Errorf("unknown movie sort %q", q.Sort)
	}
	if err := s.checkMovieFilters(ctx, q); err != nil {
		return MoviesFeed{}, err
	}
	where, args := moviesWhere(q)
	cRows, err := s.pool.Query(ctx, `
		SELECT vc.channel_id, vc.name, p.name, coalesce(n.videos, 0)
		FROM video_channels vc
		LEFT JOIN players p ON p.player_id = vc.player_id
		LEFT JOIN (SELECT v.channel_id, count(*)::int AS videos
		           FROM videos v LEFT JOIN video_tagging vt ON vt.video_id = v.video_id
		           WHERE `+where+` GROUP BY v.channel_id) n ON n.channel_id = vc.channel_id
		ORDER BY lower(vc.name), vc.channel_id`, args...)
	if err != nil {
		return MoviesFeed{}, fmt.Errorf("reading movie creators: %w", err)
	}
	creators, err := pgx.CollectRows(cRows, pgx.RowToStructByPos[MovieCreator])
	if err != nil {
		return MoviesFeed{}, fmt.Errorf("reading movie creators: %w", err)
	}

	chosen, err := chosenChannels(creators, q)
	if err != nil {
		return MoviesFeed{}, err
	}
	feed := MoviesFeed{Creators: creators, Total: movieTotal(creators, chosen)}
	feed.Page, feed.Pages = pageOfSize(feed.Total, q.Page, moviesPerPage)

	n := len(args)
	vRows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT v.video_id, v.channel_id, vc.name, p.name, v.title, v.published_at, v.thumbnail_url
		FROM videos v
		JOIN video_channels vc ON vc.channel_id = v.channel_id
		LEFT JOIN players p ON p.player_id = vc.player_id
		LEFT JOIN video_tagging vt ON vt.video_id = v.video_id
		WHERE %s AND ($%d::text[] IS NULL OR v.channel_id = ANY($%d))
		ORDER BY %s
		LIMIT $%d OFFSET $%d`, where, n+1, n+1, order, n+2, n+3),
		append(args, chosen, moviesPerPage, (feed.Page-1)*moviesPerPage)...)
	if err != nil {
		return MoviesFeed{}, fmt.Errorf("reading movie videos: %w", err)
	}
	feed.Videos, err = pgx.CollectRows(vRows, func(row pgx.CollectableRow) (MovieVideo, error) {
		var v MovieVideo
		err := row.Scan(&v.VideoID, &v.ChannelID, &v.CreatorName, &v.CreatorPlayer, &v.Title, &v.PublishedAt, &v.ThumbnailURL)
		return v, err
	})
	if err != nil {
		return MoviesFeed{}, fmt.Errorf("reading movie videos: %w", err)
	}
	if err := s.addMovieTagging(ctx, feed.Videos); err != nil {
		return MoviesFeed{}, err
	}
	if feed.Tournaments, err = s.movieTournaments(ctx); err != nil {
		return MoviesFeed{}, err
	}
	return feed, nil
}

// checkMovieFilters returns ErrTournamentNotFound, ErrNoGame or ErrNoPlayer when q names a tournament, season,
// stage, game or player that is not known (a hidden player counts as not known).
func (s *RatingsReader) checkMovieFilters(ctx context.Context, q MoviesQuery) error {
	names := lowerNames(q.Players)
	var place, game bool
	var players int
	err := s.pool.QueryRow(ctx, `
		SELECT $1 = '' OR EXISTS (SELECT 1 FROM series se
		                          LEFT JOIN tournaments s ON s.series_id = se.series_id
		                          LEFT JOIN stages st ON st.tournament_id = s.tournament_id
		                          WHERE se.slug = $1 AND ($2 = '' OR s.label = $2) AND ($3 = '' OR st.label = $3)),
		       ($4::bigint = 0 OR EXISTS (SELECT 1 FROM games WHERE game_id = $4::bigint))
		       AND ($6::bigint = 0 OR EXISTS (SELECT 1 FROM pulse_matches WHERE match_id = $6::bigint)),
		       (SELECT count(DISTINCT lower(p.name)) FROM players p WHERE lower(p.name) = ANY($5) AND `+notHiddenPlayer+`)`,
		q.Tournament, q.Season, q.Stage, q.Game, names, q.PulseMatch).Scan(&place, &game, &players)
	if err != nil {
		return fmt.Errorf("checking movie filters: %w", err)
	}
	return movieFilterRefusal(place, game, players, len(names))
}

// addMovieTagging fills in each video's tags, in VideoTagGroups' order, and game.
func (s *RatingsReader) addMovieTagging(ctx context.Context, videos []MovieVideo) error {
	if len(videos) == 0 {
		return nil
	}
	ids := make([]string, len(videos))
	at := map[string]int{}
	for i, v := range videos {
		ids[i], at[v.VideoID] = v.VideoID, i
	}
	rows, err := s.pool.Query(ctx, "SELECT video_id, tag FROM video_tags WHERE video_id = ANY($1)", ids)
	if err != nil {
		return fmt.Errorf("reading movie tags: %w", err)
	}
	pairs, err := pgx.CollectRows(rows, pgx.RowToStructByPos[struct{ Video, Tag string }])
	if err != nil {
		return fmt.Errorf("reading movie tags: %w", err)
	}
	for _, p := range pairs {
		videos[at[p.Video]].Tags = append(videos[at[p.Video]].Tags, p.Tag)
	}
	for i := range videos {
		sortVideoTags(videos[i].Tags)
	}

	kRows, err := s.pool.Query(ctx, "SELECT video_id, players, coalesce(share_code, '') FROM video_tagging WHERE video_id = ANY($1)", ids)
	if err != nil {
		return fmt.Errorf("reading movie players and codes: %w", err)
	}
	known, err := pgx.CollectRows(kRows, pgx.RowToStructByPos[struct {
		Video   string
		Players []string
		Code    string
	}])
	if err != nil {
		return fmt.Errorf("reading movie players and codes: %w", err)
	}
	var names []*string
	for _, k := range known {
		v := &videos[at[k.Video]]
		v.Players, v.Code = k.Players, k.Code
		for j := range v.Players {
			names = append(names, &v.Players[j])
		}
	}

	gRows, err := s.pool.Query(ctx, `
		SELECT vt.video_id, g.game_id, se.slug, se.name, s.label, st.label, gr.name, coalesce(g.game_number, 0),
		       ARRAY(SELECT p.name FROM seats x JOIN players p USING (player_id)
		             WHERE x.game_id = g.game_id ORDER BY x.starting_position NULLS LAST, x.seat)
		FROM video_tagging vt JOIN `+placedGame+` ON g.game_id = vt.game_id
		WHERE vt.video_id = ANY($1)`, ids)
	if err != nil {
		return fmt.Errorf("reading movie games: %w", err)
	}
	defer gRows.Close()
	for gRows.Next() {
		var id string
		var g MovieGame
		if err := gRows.Scan(&id, &g.GameID, &g.Tournament, &g.TournamentName, &g.Season, &g.Stage, &g.Group, &g.Number, &g.Players); err != nil {
			return fmt.Errorf("reading movie games: %w", err)
		}
		videos[at[id]].Game = &g
	}
	if err := gRows.Err(); err != nil {
		return fmt.Errorf("reading movie games: %w", err)
	}
	if err := s.addMoviePulseMatches(ctx, videos, at, ids); err != nil {
		return err
	}
	var games []int64
	for _, v := range videos {
		if v.Game != nil {
			games = append(games, v.Game.GameID)
		}
	}
	places, err := s.gamePlaces(ctx, games)
	if err != nil {
		return fmt.Errorf("reading movie games: %w", err)
	}
	for i := range videos {
		if m := videos[i].PulseMatch; m != nil {
			for j := range m.Players {
				names = append(names, &m.Players[j])
			}
		}
		if g := videos[i].Game; g != nil {
			g.Name = places[g.GameID].Name()
			for j := range g.Players {
				names = append(names, &g.Players[j])
			}
		}
	}
	return s.maskNames(ctx, names)
}

// addMoviePulseMatches fills in the Pulse match of each video (at gives its index by id, ids lists them) that
// shows one.
func (s *RatingsReader) addMoviePulseMatches(ctx context.Context, videos []MovieVideo, at map[string]int, ids []string) error {
	rows, err := s.pool.Query(ctx, `
		SELECT vt.video_id, m.match_id, se.slug, se.name, m.mode, m.game_name, m.finished_at,
		       ARRAY(SELECT p.name FROM pulse_match_players x JOIN players p USING (player_id)
		             WHERE x.match_id = m.match_id ORDER BY x.seat)
		FROM video_tagging vt JOIN pulse_matches m ON m.match_id = vt.pulse_match_id
		JOIN pulse_seasons se ON se.season_id = m.season_id
		WHERE vt.video_id = ANY($1)`, ids)
	if err != nil {
		return fmt.Errorf("reading movie Pulse matches: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var m MoviePulseMatch
		var finished *time.Time
		if err := rows.Scan(&id, &m.MatchID, &m.Season, &m.SeasonName, &m.Mode, &m.Name, &finished, &m.Players); err != nil {
			return fmt.Errorf("reading movie Pulse matches: %w", err)
		}
		if finished != nil {
			m.FinishedAt = finished.UTC()
		}
		videos[at[id]].PulseMatch = &m
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("reading movie Pulse matches: %w", err)
	}
	return nil
}

// movieTournaments lists each tournament, season and stage that shown videos' games are from, with how many.
func (s *RatingsReader) movieTournaments(ctx context.Context) ([]MovieTournament, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT se.slug, se.name, s.label, st.label, count(*)::int
		FROM videos v
		JOIN video_tagging vt ON vt.video_id = v.video_id
		JOIN `+placedGame+` ON g.game_id = vt.game_id
		WHERE coalesce(v.tta_override, v.is_tta)
		GROUP BY se.slug, se.name, s.label, st.label
		ORDER BY se.name, se.slug, length(s.label), s.label, st.label`)
	if err != nil {
		return nil, fmt.Errorf("reading movie tournaments: %w", err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowToStructByPos[MovieTournament])
	if err != nil {
		return nil, fmt.Errorf("reading movie tournaments: %w", err)
	}
	return got, nil
}

// chosenChannels returns the channels q names, or the player's, from creators; nil for every creator.
func chosenChannels(creators []MovieCreator, q MoviesQuery) ([]string, error) {
	if len(q.Channels) == 0 && q.Player == "" {
		return nil, nil
	}
	var chosen []string
	playerFound := false
	for _, c := range creators {
		ofPlayer := q.Player != "" && c.Player != nil && strings.EqualFold(*c.Player, q.Player)
		playerFound = playerFound || ofPlayer
		if ofPlayer || slices.Contains(q.Channels, c.ChannelID) {
			chosen = append(chosen, c.ChannelID)
		}
	}
	if q.Player != "" && !playerFound {
		return nil, ErrNoChannel
	}
	for _, id := range q.Channels {
		if !slices.ContainsFunc(creators, func(c MovieCreator) bool { return c.ChannelID == id }) {
			return nil, ErrNoChannel
		}
	}
	return chosen, nil
}

// MovieClassifying returns what a verdict on channelID's video needs: whether its every video counts, and every
// tournament's name. It returns ErrNoChannel when the channel is not linked.
func (s *RatingsReader) MovieClassifying(ctx context.Context, channelID string) (bool, []string, error) {
	var includeAll bool
	err := s.pool.QueryRow(ctx, "SELECT include_all FROM video_channels WHERE channel_id = $1", channelID).Scan(&includeAll)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil, ErrNoChannel
	}
	if err != nil {
		return false, nil, fmt.Errorf("reading a video channel: %w", err)
	}
	rows, err := s.pool.Query(ctx, "SELECT name FROM series WHERE btrim(name) <> '' ORDER BY name")
	if err != nil {
		return false, nil, fmt.Errorf("reading tournament names: %w", err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return false, nil, fmt.Errorf("reading tournament names: %w", err)
	}
	return includeAll, names, nil
}

// movieFilterRefusal refuses a Movies query whose tournament, season or stage (place) or game was not found, or
// with fewer of its wanted players found than it names.
func movieFilterRefusal(place, game bool, players, wanted int) error {
	switch {
	case !place:
		return ErrTournamentNotFound
	case !game:
		return ErrNoGame
	case players != wanted:
		return ErrNoPlayer
	}
	return nil
}

// movieTotal is how many videos the creators have, of the chosen channels only (nil for every one).
func movieTotal(creators []MovieCreator, chosen []string) int {
	total := 0
	for _, c := range creators {
		if chosen == nil || slices.Contains(chosen, c.ChannelID) {
			total += c.Videos
		}
	}
	return total
}

// sortVideoTags puts tags in the order VideoTagGroups lists them.
func sortVideoTags(tags []string) {
	every := slices.Concat(VideoTagGroups...)
	slices.SortFunc(tags, func(a, b string) int { return slices.Index(every, a) - slices.Index(every, b) })
}
