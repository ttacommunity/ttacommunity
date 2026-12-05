// The Movies wiring: the Data API key, hub secret and Claude key from config, a pushed video's verdict from its
// channel, the tournaments' names and what the Data API says of it, and its tags from Claude.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"ttacommunity/backend/internal/enginejob"
	"ttacommunity/backend/internal/httpapi"
	"ttacommunity/backend/internal/movies"
	"ttacommunity/backend/internal/movietag"
	"ttacommunity/backend/internal/store"
)

// openYouTube returns a Data API client with YOUTUBE_API_KEY, or nil without one.
func openYouTube(getenv func(string) string) *movies.YouTube {
	key := getenv("YOUTUBE_API_KEY")
	if key == "" {
		return nil
	}
	return movies.NewYouTube(nil, movies.DataAPI, key)
}

// tagTimeout is how long tagging one pushed video may take: the Data API's answer, Claude's and the save.
const tagTimeout = 3 * time.Minute

// openTagger returns what tags a pushed video from its text, or nil without ANTHROPIC_API_KEY, the admin login
// or the Data API, which the description is read from.
func openTagger(getenv func(string) string, admin *store.AdminStore, youtube *movies.YouTube) *movietag.Tagger {
	key := getenv("ANTHROPIC_API_KEY")
	if key == "" || admin == nil || youtube == nil {
		return nil
	}
	return &movietag.Tagger{Store: admin, YouTube: youtube, Claude: movies.NewClaude(nil, movies.ClaudeAPI, key)}
}

// framesContainer is the frames job's container that takes the video to read: the one that lists what to take.
const framesContainer = "list"

// openFrames returns what starts the frames job for one video, beside any going, or nil without
// MOVIE_FRAMES_CRONJOB; inCluster makes the starter for a CronJob.
func openFrames(getenv func(string) string, inCluster func(string) (*enginejob.Starter, error)) (func(ctx context.Context, videoID string) error, error) {
	cj := getenv("MOVIE_FRAMES_CRONJOB")
	if cj == "" {
		return nil, nil
	}
	starter, err := inCluster(cj)
	if err != nil {
		return nil, err
	}
	starter.Overlap, starter.Container = true, framesContainer
	return func(ctx context.Context, videoID string) error {
		_, err := starter.StartWith(ctx, "-video", videoID)
		return err
	}, nil
}

// startMovieJob starts a Movies Job through starter, for channelID alone when it is set (store.ErrNoChannel when
// channels does not link it), else for every channel.
func startMovieJob(ctx context.Context, channels interface {
	MovieJobChannel(ctx context.Context, channelID string) (store.MovieJobChannel, error)
}, starter interface {
	StartWith(ctx context.Context, args ...string) (string, error)
}, channelID string) (string, error) {
	if channelID == "" {
		return starter.StartWith(ctx)
	}
	if _, err := channels.MovieJobChannel(ctx, channelID); err != nil {
		return "", err
	}
	return starter.StartWith(ctx, "-channel", channelID)
}

// openMovieHub returns the hub's callback's dependencies, or nil (the callback a 404) without MOVIES_HUB_SECRET.
// A secret shorter than movies.MinHubSecret, or one without a Data API client, refuses to start.
func openMovieHub(getenv func(string) string, players *store.PlayerStore, ratings *store.RatingsReader, youtube *movies.YouTube, tagger *movietag.Tagger, frames func(context.Context, string) error, log *slog.Logger) (httpapi.MovieHub, error) {
	secret := getenv("MOVIES_HUB_SECRET")
	if secret == "" {
		return nil, nil
	}
	if len(secret) < movies.MinHubSecret {
		return nil, fmt.Errorf("MOVIES_HUB_SECRET must be at least %d bytes", movies.MinHubSecret)
	}
	if youtube == nil {
		return nil, errors.New("MOVIES_HUB_SECRET is set without YOUTUBE_API_KEY, which pushed videos are classified with")
	}
	d := &movieHubDeps{PlayerStore: players, classifying: ratings, videos: youtube, now: time.Now, log: log, secret: []byte(secret)}
	if tagger != nil {
		d.tag, d.frames = tagger.Pushed, frames
	}
	return d, nil
}

// movieHubDeps stores what the hub pushes through the player login, deciding verdicts from the read login and
// the Data API; tag, nil when tagging is off, tags a stored video from its text, and frames, nil when the frames
// job is not set up, starts the job that reads a video's players from its frames.
type movieHubDeps struct {
	*store.PlayerStore
	classifying interface {
		MovieClassifying(ctx context.Context, channelID string) (bool, []string, error)
	}
	videos interface {
		Videos(ctx context.Context, ids []string) (map[string]movies.VideoDetails, error)
	}
	tag    func(ctx context.Context, videoID string, now time.Time) (tagged, needsFrames bool, err error)
	frames func(ctx context.Context, videoID string) error
	now    func() time.Time
	log    *slog.Logger
	secret []byte
}

// TagPushed tags videoID from its text in the background, so the hub is answered at once, and starts the frames
// job for a video whose text gave no replay code. What fails here is left to the daily jobs.
func (d *movieHubDeps) TagPushed(videoID string) {
	if d.tag == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), tagTimeout)
		defer cancel()
		_, needsFrames, err := d.tag(ctx, videoID, d.now().UTC().Truncate(time.Second))
		if err != nil {
			d.log.Warn("a pushed video was not tagged", "err", err)
			return
		}
		if needsFrames && d.frames != nil {
			if err := d.frames(ctx, videoID); err != nil {
				d.log.Warn("the frames job was not started for a pushed video", "err", err)
			}
		}
	}()
}

// Secret is the hub secret pushes are signed with.
func (d *movieHubDeps) Secret() []byte { return d.secret }

// String names the type without its secret.
func (d *movieHubDeps) String() string { return "movieHubDeps{secret: redacted}" }

// GoString names the type without its secret, for %#v.
func (d *movieHubDeps) GoString() string { return d.String() }

// ClassifyPushed decides whether a pushed video is about TTA from its title, description and tags, and whether it
// is a live or scheduled stream. When the Data API fails or no longer shows the video, it decides from the title
// alone and leaves DetailsFetchedAt unset, for the daily job to try again.
func (d *movieHubDeps) ClassifyPushed(ctx context.Context, e movies.PushedEntry, at time.Time) (store.PushedVideo, error) {
	v := store.PushedVideo{
		VideoID: e.VideoID, ChannelID: e.ChannelID, Title: e.Title, PublishedAt: e.PublishedAt,
		ThumbnailURL: movies.Thumbnail(e.VideoID),
	}
	includeAll, tournaments, err := d.classifying.MovieClassifying(ctx, e.ChannelID)
	if errors.Is(err, store.ErrNoChannel) {
		return v, nil
	}
	if err != nil {
		return store.PushedVideo{}, err
	}
	text := movies.VideoText{Title: e.Title}
	details, err := d.videos.Videos(ctx, []string{e.VideoID})
	if err != nil {
		d.log.Warn("a pushed video's details were not read; classified by its title", "err", err)
	}
	if got, ok := details[e.VideoID]; ok {
		text.Description, text.Tags = got.Description, got.Tags
		v.DetailsFetchedAt = &at
		v.Stream = got.Broadcast.LiveOrUpcoming()
	}
	verdict := movies.Classify(text, includeAll, tournaments)
	v.TTA, v.Reason = verdict.TTA, verdict.Reason
	return v, nil
}
