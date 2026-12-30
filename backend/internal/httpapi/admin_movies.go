// Admin management of YouTube creator channels and overrides of videos' verdicts.
package httpapi

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"ttacommunity/backend/internal/enginejob"
	"ttacommunity/backend/internal/movies"
	"ttacommunity/backend/internal/store"
)

const onlyAdminsMovies = "only admins manage movie channels"

func (s *server) GetAdminMovieChannels(ctx context.Context, _ GetAdminMovieChannelsRequestObject) (GetAdminMovieChannelsResponseObject, error) {
	if _, ok, err := adminOnly(ctx); err != nil {
		return nil, err
	} else if !ok {
		return GetAdminMovieChannels403JSONResponse{forbidden(onlyAdminsMovies)}, nil
	}
	state, err := s.admins.AdminMovies(ctx)
	if err != nil {
		return nil, err
	}
	channels := make([]AdminVideoChannel, len(state.Channels))
	for i, c := range state.Channels {
		channels[i] = AdminVideoChannel{
			ChannelId:    c.ChannelID,
			Name:         c.Name,
			Player:       c.Player,
			IncludeAll:   c.IncludeAll,
			CreatedAt:    c.CreatedAt,
			SubscribedAt: c.SubscribedAt,
			LeaseEndsAt:  c.LeaseEndsAt,
			LastPushAt:   c.LastPushAt,
			LastError:    c.LastError,
			LastErrorAt:  c.LastErrorAt,
			VideoCount:   c.VideoCount,
			VideosFound:  c.VideosFound,
		}
	}
	videos := make([]AdminVideo, len(state.Videos))
	for i, v := range state.Videos {
		videos[i] = AdminVideo{
			VideoId:      v.VideoID,
			ChannelId:    v.ChannelID,
			CreatorName:  v.CreatorName,
			Title:        v.Title,
			PublishedAt:  v.PublishedAt,
			ThumbnailUrl: v.ThumbnailURL,
			IsTta:        v.IsTTA,
			TtaReason:    v.TTAReason,
			TtaOverride:  v.TTAOverride,
			Shown:        v.Shown,
			Tagging:      apiTagging(v.Tagging),
		}
	}
	running, err := s.admins.MovieJobGoing(ctx)
	if err != nil && !errors.Is(err, enginejob.ErrNotSetUp) {
		s.log.Error("asking the cluster whether the Movies job is going failed; it is shown as not running", "err", err)
	}
	return GetAdminMovieChannels200JSONResponse{
		Body:    AdminMoviesState{Channels: channels, Videos: videos, JobRunning: running && err == nil},
		Headers: GetAdminMovieChannels200ResponseHeaders{CacheControl: cacheNone},
	}, nil
}

func (s *server) PostAdminMovieChannel(ctx context.Context, req PostAdminMovieChannelRequestObject) (PostAdminMovieChannelResponseObject, error) {
	me, ok, err := adminOnly(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return PostAdminMovieChannel403JSONResponse{forbidden(onlyAdminsMovies)}, nil
	}
	if req.Body == nil || strings.TrimSpace(req.Body.Channel) == "" || strings.TrimSpace(req.Body.Name) == "" {
		return PostAdminMovieChannel400JSONResponse{badRequest400("channel and creator name are required")}, nil
	}
	channelID, err := s.admins.ResolveMovieChannel(ctx, req.Body.Channel)
	for _, refused := range []error{movies.ErrNotAChannel, movies.ErrNoSuchChannel, movies.ErrNoYouTube} {
		if errors.Is(err, refused) {
			return PostAdminMovieChannel400JSONResponse{badRequest400(refused.Error())}, nil
		}
	}
	if err != nil {
		return nil, err
	}
	now := s.now().UTC().Truncate(time.Second)
	var ch store.AdminVideoChannel
	err = s.admins.Change(ctx, func(tx Admins) error {
		var err error
		ch, err = tx.AddMovieChannel(ctx, channelID, req.Body.Name, req.Body.Player, req.Body.IncludeAll, now)
		if err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "movie.channel.add", channelID, map[string]any{"name": ch.Name})
	})
	switch {
	case errors.Is(err, store.ErrChannelExists):
		return PostAdminMovieChannel409JSONResponse{conflict409("that YouTube channel is already added")}, nil
	case errors.Is(err, store.ErrNoPlayerName):
		return PostAdminMovieChannel400JSONResponse{badRequest400("no player with that name")}, nil
	case err != nil:
		return nil, err
	}
	return PostAdminMovieChannel201JSONResponse{
		ChannelId:  ch.ChannelID,
		Name:       ch.Name,
		Player:     ch.Player,
		IncludeAll: ch.IncludeAll,
		CreatedAt:  ch.CreatedAt,
		VideoCount: ch.VideoCount,
	}, nil
}

func (s *server) PatchAdminMovieChannel(ctx context.Context, req PatchAdminMovieChannelRequestObject) (PatchAdminMovieChannelResponseObject, error) {
	me, ok, err := adminOnly(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return PatchAdminMovieChannel403JSONResponse{forbidden(onlyAdminsMovies)}, nil
	}
	if req.Body == nil {
		return PatchAdminMovieChannel400JSONResponse{badRequest400("request body is required")}, nil
	}
	clearPlayer := req.Body.Player != nil && strings.TrimSpace(*req.Body.Player) == ""
	err = s.admins.Change(ctx, func(tx Admins) error {
		if err := tx.UpdateMovieChannel(ctx, req.ChannelId, req.Body.Name, req.Body.Player, clearPlayer, req.Body.IncludeAll); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "movie.channel.update", req.ChannelId, nil)
	})
	switch {
	case errors.Is(err, store.ErrNoChannel):
		return PatchAdminMovieChannel404JSONResponse{notFound404("no such YouTube channel")}, nil
	case errors.Is(err, store.ErrNoPlayerName):
		return PatchAdminMovieChannel400JSONResponse{badRequest400("no player with that name")}, nil
	case err != nil:
		return nil, err
	}
	return PatchAdminMovieChannel204Response{}, nil
}

func (s *server) DeleteAdminMovieChannel(ctx context.Context, req DeleteAdminMovieChannelRequestObject) (DeleteAdminMovieChannelResponseObject, error) {
	me, ok, err := adminOnly(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return DeleteAdminMovieChannel403JSONResponse{forbidden(onlyAdminsMovies)}, nil
	}
	err = s.admins.Change(ctx, func(tx Admins) error {
		if err := tx.DeleteMovieChannel(ctx, req.ChannelId); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "movie.channel.delete", req.ChannelId, nil)
	})
	if errors.Is(err, store.ErrNoChannel) {
		return DeleteAdminMovieChannel404JSONResponse{notFound404("no such YouTube channel")}, nil
	}
	if err != nil {
		return nil, err
	}
	return DeleteAdminMovieChannel204Response{}, nil
}

func (s *server) PatchAdminMovieVideo(ctx context.Context, req PatchAdminMovieVideoRequestObject) (PatchAdminMovieVideoResponseObject, error) {
	me, ok, err := adminOnly(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return PatchAdminMovieVideo403JSONResponse{forbidden(onlyAdminsMovies)}, nil
	}
	if req.Body == nil {
		return PatchAdminMovieVideo400JSONResponse{badRequest400("request body is required")}, nil
	}
	err = s.admins.Change(ctx, func(tx Admins) error {
		if err := tx.SetMovieVideoOverride(ctx, req.VideoId, req.Body.Override); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "movie.video.override", req.VideoId, map[string]any{"override": req.Body.Override})
	})
	if errors.Is(err, store.ErrNoVideo) {
		return PatchAdminMovieVideo404JSONResponse{notFound404("no such video")}, nil
	}
	if err != nil {
		return nil, err
	}
	return PatchAdminMovieVideo204Response{}, nil
}

func (s *server) PostAdminMoviesRun(ctx context.Context, req PostAdminMoviesRunRequestObject) (PostAdminMoviesRunResponseObject, error) {
	me, ok, err := adminOnly(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return PostAdminMoviesRun403JSONResponse{forbidden(onlyAdminsMovies)}, nil
	}
	channel := ""
	if req.Body != nil && req.Body.Channel != nil {
		channel = strings.TrimSpace(*req.Body.Channel)
	}
	// The Job starts before the commit, so it runs unaudited only if the audit row or the commit fails.
	var job string
	err = s.admins.Change(ctx, func(tx Admins) error {
		var err error
		if job, err = tx.StartMovieJob(ctx, channel); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "movie.run", job, map[string]any{"channel": channel})
	})
	switch {
	case errors.Is(err, store.ErrNoChannel):
		return PostAdminMoviesRun404JSONResponse{notFound404("no such YouTube channel")}, nil
	case errors.Is(err, enginejob.ErrRunning):
		return PostAdminMoviesRun409JSONResponse{conflict409("a Movies job is already going")}, nil
	case errors.Is(err, enginejob.ErrNotSetUp):
		return PostAdminMoviesRun503JSONResponse{NotSetUpJSONResponse{Body: Error{Error: "starting the Movies job is not set up here"}, Headers: NotSetUpResponseHeaders{CacheControl: cacheNone}}}, nil
	case err != nil:
		return nil, err
	}
	return PostAdminMoviesRun202JSONResponse{Job: job}, nil
}

func (s *server) PutAdminMovieVideoTagging(ctx context.Context, req PutAdminMovieVideoTaggingRequestObject) (PutAdminMovieVideoTaggingResponseObject, error) {
	me, ok, err := adminOnly(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return PutAdminMovieVideoTagging403JSONResponse{forbidden(onlyAdminsMovies)}, nil
	}
	vt, msg := videoTagging(req.Body)
	if msg != "" {
		return PutAdminMovieVideoTagging400JSONResponse{badRequest400(msg)}, nil
	}
	err = s.admins.Change(ctx, func(tx Admins) error {
		if err := tx.SetVideoTagging(ctx, req.VideoId, vt, s.now().UTC().Truncate(time.Second)); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "movie.video.tagging", req.VideoId, map[string]any{"tags": vt.Tags, "game": vt.GameID, "by": vt.By})
	})
	switch {
	case errors.Is(err, store.ErrNoVideo):
		return PutAdminMovieVideoTagging404JSONResponse{notFound404("no such video")}, nil
	case errors.Is(err, store.ErrNoGame):
		return PutAdminMovieVideoTagging400JSONResponse{badRequest400("no such game")}, nil
	case errors.Is(err, store.ErrBadCode):
		return PutAdminMovieVideoTagging400JSONResponse{badRequest400(store.ErrBadCode.Error())}, nil
	case errors.Is(err, store.ErrAdminTagged):
		return PutAdminMovieVideoTagging409JSONResponse{conflict409(store.ErrAdminTagged.Error())}, nil
	case err != nil:
		return nil, err
	}
	return PutAdminMovieVideoTagging204Response{}, nil
}

// videoTagging reads a tagging request, or says why it is refused.
func videoTagging(b *VideoTagging) (store.VideoTagging, string) {
	if b == nil {
		return store.VideoTagging{}, "request body is required"
	}
	if !b.By.Valid() {
		return store.VideoTagging{}, "by must be tagger or admin"
	}
	vt := store.VideoTagging{GameID: b.MatchId, By: string(b.By)}
	if len(b.Tags) > 13 {
		return store.VideoTagging{}, "too many tags"
	}
	for _, t := range b.Tags {
		if !t.Valid() {
			return store.VideoTagging{}, "unknown tag"
		}
		if slices.Contains(vt.Tags, string(t)) {
			return store.VideoTagging{}, "a tag is given twice"
		}
		vt.Tags = append(vt.Tags, string(t))
	}
	if b.Note != nil {
		if utf8.RuneCountInString(*b.Note) > 500 {
			return store.VideoTagging{}, "note is too long"
		}
		vt.Note = strings.TrimSpace(*b.Note)
	}
	if b.Players != nil {
		names, ok := playerNames(*b.Players)
		if !ok {
			return store.VideoTagging{}, "up to four players, none blank"
		}
		vt.Players = names
	}
	if b.ShareCode != nil {
		vt.Code = strings.TrimSpace(*b.ShareCode)
	}
	return vt, ""
}

// apiTagging is the API's form of a video's tagging, or nil when it is not tagged.
func apiTagging(vt *store.VideoTagging) *VideoTagging {
	if vt == nil {
		return nil
	}
	out := VideoTagging{Tags: make([]VideoTag, len(vt.Tags)), MatchId: vt.GameID, PulseMatchId: vt.PulseMatchID, By: VideoTaggingBy(vt.By), Note: &vt.Note, Players: &vt.Players}
	for i, t := range vt.Tags {
		out.Tags[i] = VideoTag(t)
	}
	if vt.Code != "" {
		out.ShareCode = &vt.Code
	}
	return &out
}

func (s *server) PostAdminMoviesRecheck(ctx context.Context, _ PostAdminMoviesRecheckRequestObject) (PostAdminMoviesRecheckResponseObject, error) {
	me, ok, err := adminOnly(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return PostAdminMoviesRecheck403JSONResponse{forbidden(onlyAdminsMovies)}, nil
	}
	var checked, linked int
	err = s.admins.Change(ctx, func(tx Admins) error {
		var err error
		if checked, linked, err = tx.LinkWaitingVideos(ctx); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "movie.recheck", "", map[string]any{"checked": checked, "linked": linked})
	})
	if err != nil {
		return nil, err
	}
	return PostAdminMoviesRecheck200JSONResponse{Checked: checked, Linked: linked}, nil
}

func (s *server) GetAdminMovieGameCandidates(ctx context.Context, req GetAdminMovieGameCandidatesRequestObject) (GetAdminMovieGameCandidatesResponseObject, error) {
	if _, ok, err := adminOnly(ctx); err != nil {
		return nil, err
	} else if !ok {
		return GetAdminMovieGameCandidates403JSONResponse{forbidden(onlyAdminsMovies)}, nil
	}
	names, ok := playerNames(req.Params.Players)
	if !ok || len(names) == 0 {
		return GetAdminMovieGameCandidates400JSONResponse{badRequest400("bad parameter: players")}, nil
	}
	q := store.GameCandidatesQuery{Players: names}
	if req.Params.Near != nil {
		near := req.Params.Near.Time
		q.Near = &near
	}
	if req.Params.Tournament != nil {
		if q.Tournament, ok = placeFilter(req.Params.Tournament, 100, true); !ok {
			return GetAdminMovieGameCandidates400JSONResponse{badRequest400("bad parameter: tournament")}, nil
		}
	}
	games, err := s.ratings.GameCandidates(ctx, q)
	if err != nil {
		return nil, err
	}
	out := make([]GameCandidate, len(games))
	for i, g := range games {
		out[i] = GameCandidate{MatchId: g.GameID, Date: openapi_types.Date{Time: g.Date}, Tournament: g.Tournament,
			TournamentName: g.TournamentName, Season: g.Season, Stage: g.Stage, Group: g.Group, Game: nonZero(g.Number),
			OrderMatches: g.OrderMatches, Seats: make([]CandidateSeat, len(g.Seats))}
		if g.Code != "" {
			out[i].ReplayCode = &g.Code
		}
		for j, st := range g.Seats {
			out[i].Seats[j] = CandidateSeat{Name: st.Name, Start: nonZero(st.Start), Place: st.Place, Score: st.Score}
		}
	}
	return GetAdminMovieGameCandidates200JSONResponse{Body: out, Headers: GetAdminMovieGameCandidates200ResponseHeaders{CacheControl: cacheNone}}, nil
}
