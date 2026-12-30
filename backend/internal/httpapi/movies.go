// Public Movies feed and signed-in player's seen marker.
package httpapi

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"ttacommunity/backend/internal/movies"
	"ttacommunity/backend/internal/store"
)

// moviesQuery reads GetMovies' parameters, or says which one is refused.
func moviesQuery(p GetMoviesParams) (store.MoviesQuery, string) {
	q := store.MoviesQuery{Page: 1}
	if p.Page != nil {
		q.Page = *p.Page
	}
	if q.Page < 1 {
		return q, "bad parameter: page"
	}
	if p.Sort != nil {
		if !p.Sort.Valid() {
			return q, "bad parameter: sort"
		}
		q.Sort = string(*p.Sort)
	}
	if p.Creator != nil {
		if len(*p.Creator) > 50 {
			return q, "bad parameter: creator"
		}
		for _, c := range *p.Creator {
			if id, ok := movies.ParseChannelID(c); !ok || id != c {
				return q, "bad parameter: creator"
			}
		}
		q.Channels = *p.Creator
	}
	if p.Player != nil {
		q.Player = strings.TrimSpace(*p.Player)
		if q.Player == "" || utf8.RuneCountInString(*p.Player) > 200 {
			return q, "bad parameter: player"
		}
	}
	if p.Q != nil {
		if utf8.RuneCountInString(*p.Q) > 100 {
			return q, "bad parameter: q"
		}
		q.Search = strings.TrimSpace(*p.Q)
	}
	if msg := movieFilters(p, &q); msg != "" {
		return q, msg
	}
	return q, ""
}

// movieFilters reads GetMovies' tag, place, players and game filters into q, or says which one is refused.
func movieFilters(p GetMoviesParams, q *store.MoviesQuery) string {
	if p.Tag != nil {
		if len(*p.Tag) > 13 {
			return "bad parameter: tag"
		}
		for _, t := range *p.Tag {
			if !t.Valid() {
				return "bad parameter: tag"
			}
			q.Tags = append(q.Tags, string(t))
		}
	}
	var ok bool
	if q.Tournament, ok = placeFilter(p.Tournament, 100, true); !ok {
		return "bad parameter: tournament"
	}
	if q.Season, ok = placeFilter(p.Season, 50, q.Tournament != ""); !ok {
		return "bad parameter: season"
	}
	if q.Stage, ok = placeFilter(p.Stage, 100, q.Season != ""); !ok {
		return "bad parameter: stage"
	}
	if p.Players != nil {
		names, ok := playerNames(*p.Players)
		if !ok {
			return "bad parameter: players"
		}
		q.Players = names
	}
	if p.Game != nil {
		if *p.Game < 1 {
			return "bad parameter: game"
		}
		q.Game = *p.Game
	}
	if p.PulseMatch != nil {
		if *p.PulseMatch < 1 || p.Game != nil {
			return "bad parameter: pulse_match"
		}
		q.PulseMatch = *p.PulseMatch
	}
	return ""
}

// placeFilter trims a tournament, season or stage filter of up to max letters, which allowed says may be given;
// false when it is refused. An absent filter is "".
func placeFilter(v *string, max int, allowed bool) (string, bool) {
	if v == nil {
		return "", true
	}
	t := strings.TrimSpace(*v)
	return t, allowed && t != "" && utf8.RuneCountInString(*v) <= max
}

// playerNames trims up to four player names, each of 1 to 200 letters; false when one is refused.
func playerNames(names []string) ([]string, bool) {
	if len(names) > 4 {
		return nil, false
	}
	var out []string
	for _, n := range names {
		t := strings.TrimSpace(n)
		if t == "" || utf8.RuneCountInString(n) > 200 {
			return nil, false
		}
		out = append(out, t)
	}
	return out, true
}

// GetMovies returns one page of the Movies feed: the chosen creators' videos in the chosen order, and every creator.
func (s *server) GetMovies(ctx context.Context, req GetMoviesRequestObject) (GetMoviesResponseObject, error) {
	q, msg := moviesQuery(req.Params)
	if msg != "" {
		return GetMovies400JSONResponse{badRequestBody(msg)}, nil
	}
	feed, err := s.ratings.Movies(ctx, q)
	switch {
	case errors.Is(err, store.ErrNoChannel):
		return GetMovies404JSONResponse{notFound404("no linked channel for that creator or player")}, nil
	case errors.Is(err, store.ErrTournamentNotFound):
		return GetMovies404JSONResponse{notFound404("no such tournament, season or stage")}, nil
	case errors.Is(err, store.ErrNoGame):
		return GetMovies404JSONResponse{notFound404("no such game")}, nil
	case errors.Is(err, store.ErrNoPlayer):
		return GetMovies404JSONResponse{notFound404("no player has that name")}, nil
	case err != nil:
		return nil, err
	}
	creators := make([]MovieCreator, len(feed.Creators))
	for i, c := range feed.Creators {
		creators[i] = MovieCreator{ChannelId: c.ChannelID, Name: c.Name, Player: c.Player, Videos: c.Videos}
	}
	videos := make([]MovieVideo, len(feed.Videos))
	for i, v := range feed.Videos {
		videos[i] = MovieVideo{
			VideoId:       v.VideoID,
			ChannelId:     v.ChannelID,
			CreatorName:   v.CreatorName,
			CreatorPlayer: v.CreatorPlayer,
			Title:         v.Title,
			PublishedAt:   v.PublishedAt,
			ThumbnailUrl:  v.ThumbnailURL,
			Tags:          make([]VideoTag, len(v.Tags)),
			Game:          movieGame(v.Game),
			PulseMatch:    moviePulseMatch(v.PulseMatch),
			Players:       v.Players,
		}
		if videos[i].Players == nil {
			videos[i].Players = []string{}
		}
		if v.Code != "" {
			videos[i].ShareCode = &v.Code
		}
		for j, t := range v.Tags {
			videos[i].Tags[j] = VideoTag(t)
		}
	}
	tournaments := make([]MovieTournament, len(feed.Tournaments))
	for i, t := range feed.Tournaments {
		tournaments[i] = MovieTournament{Tournament: t.Tournament, Name: t.Name, Season: t.Season, Stage: t.Stage, Videos: t.Videos}
	}
	return GetMovies200JSONResponse{
		Body: MoviesFeed{Creators: creators, Tournaments: tournaments, Page: feed.Page, Pages: feed.Pages, Total: feed.Total,
			Videos: videos},
		Headers: GetMovies200ResponseHeaders{CacheControl: cacheCurrent},
	}, nil
}

// movieGame is the API's form of the game a video shows, or nil for none.
func movieGame(g *store.MovieGame) *MovieGame {
	if g == nil {
		return nil
	}
	return &MovieGame{MatchId: g.GameID, Tournament: g.Tournament, TournamentName: g.TournamentName, Season: g.Season,
		Stage: g.Stage, Group: g.Group, Game: nonZero(g.Number), Name: g.Name, Players: g.Players}
}

// moviePulseMatch is the API's form of the Pulse match a video shows, or nil for none.
func moviePulseMatch(m *store.MoviePulseMatch) *MoviePulseMatch {
	if m == nil {
		return nil
	}
	return &MoviePulseMatch{MatchId: m.MatchID, Season: m.Season, SeasonName: m.SeasonName, Mode: PulseMatchMode(m.Mode),
		Name: m.Name, FinishedAt: m.FinishedAt, Players: m.Players}
}

// nonZero is n, or nil when n is 0.
func nonZero(n int) *int {
	if n == 0 {
		return nil
	}
	return &n
}

func (s *server) PostMyMoviesSeen(ctx context.Context, _ PostMyMoviesSeenRequestObject) (PostMyMoviesSeenResponseObject, error) {
	l, err := accountFrom(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.signIns.MarkMoviesSeen(ctx, l.ID, s.now().UTC().Truncate(time.Second)); err != nil {
		return nil, err
	}
	return PostMyMoviesSeen204Response{}, nil
}
