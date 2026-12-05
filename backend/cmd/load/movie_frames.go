// The Movies frames job, in two steps around the container that takes the frames: list writes which videos'
// frames to take, and read has Claude read the players from the frames taken, then links the waiting videos.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"ttacommunity/backend/internal/movies"
	"ttacommunity/backend/internal/movietag"
	"ttacommunity/backend/internal/store"
)

const (
	// frameList is the file, in the job's shared folder, that names the videos whose frames to take.
	frameList = "videos.txt"
	// framesPerVideo and frameBytes bound what is read of one video: its first frames, each of a sane size.
	framesPerVideo = 3
	frameBytes     = 4 << 20
)

// videoID is a YouTube video's id, the only thing a line of the list or a frame's name may start with.
var videoID = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

// framesConfig is what the frames job needs from its environment.
type framesConfig struct {
	databaseURL, youtubeKey string
	// claudeKey is ANTHROPIC_API_KEY; without it the job takes and reads no frames.
	claudeKey string
}

// String names the type without its secrets.
func (c framesConfig) String() string { return "framesConfig{secrets: redacted}" }

// GoString names the type without its secrets, for %#v.
func (c framesConfig) GoString() string { return c.String() }

// framesConfigFrom reads RATINGS_ADMIN_DATABASE_URL and YOUTUBE_API_KEY, an error when either is missing, and
// ANTHROPIC_API_KEY, which may be.
func framesConfigFrom(getenv func(string) string) (framesConfig, error) {
	c := framesConfig{
		databaseURL: getenv("RATINGS_ADMIN_DATABASE_URL"),
		youtubeKey:  getenv("YOUTUBE_API_KEY"),
		claudeKey:   getenv("ANTHROPIC_API_KEY"),
	}
	for name, v := range map[string]string{"RATINGS_ADMIN_DATABASE_URL": c.databaseURL, "YOUTUBE_API_KEY": c.youtubeKey} {
		if v == "" {
			return framesConfig{}, fmt.Errorf("%s is not set", name)
		}
	}
	return c, nil
}

// writeFrameList writes ids, one a line, as dir's list, readable by the container that takes the frames.
func writeFrameList(dir string, ids []string) error {
	var lines strings.Builder
	for _, id := range ids {
		lines.WriteString(id + "\n")
	}
	return os.WriteFile(filepath.Join(dir, frameList), []byte(lines.String()), 0o644)
}

// readFrameList returns the videos dir's list names, refusing a line that is not a video's id.
func readFrameList(dir string) ([]string, error) {
	raw, err := os.ReadFile(filepath.Join(dir, frameList))
	if err != nil {
		return nil, fmt.Errorf("reading the list of videos: %w", err)
	}
	ids := strings.Fields(string(raw))
	for _, id := range ids {
		if !videoID.MatchString(id) {
			return nil, errors.New("the list of videos has a line that is not a video's id")
		}
	}
	return ids, nil
}

// takenFrames returns the frames taken of video in dir (files named <video>-<seconds>.jpg), in name order: three
// at most, leaving out an empty file and one too large to be a frame.
func takenFrames(dir, video string) ([][]byte, error) {
	if !videoID.MatchString(video) {
		return nil, errors.New("not a video's id")
	}
	names, err := filepath.Glob(filepath.Join(dir, video+"-*.jpg"))
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	var frames [][]byte
	for _, name := range names {
		info, err := os.Stat(name)
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > frameBytes {
			continue
		}
		frame, err := os.ReadFile(name)
		if err != nil {
			return nil, fmt.Errorf("reading a frame: %w", err)
		}
		if frames = append(frames, frame); len(frames) == framesPerVideo {
			break
		}
	}
	return frames, nil
}

// noFramesAtAll reports whether frames were asked of several videos and taken of none, which is the tools
// failing (YouTube changed, the image is stale), not one video's trouble.
func noFramesAtAll(asked int, r movietag.FramesReport) bool {
	return asked > 1 && r.NoFrames == asked
}

// runMovieFrames runs one step of the job at now in dir, the folder its containers share: "list" (video alone
// when it is not "") or "read". Without ANTHROPIC_API_KEY it lists nothing and reads nothing.
func runMovieFrames(now time.Time, step, dir, video string) error {
	if step != "list" && step != "read" {
		return errors.New("-step is list or read")
	}
	if video != "" && !videoID.MatchString(video) {
		return errors.New("-video is not a video's id")
	}
	cfg, err := framesConfigFrom(os.Getenv)
	if err != nil {
		return err
	}
	if cfg.claudeKey == "" {
		fmt.Println("no frames are read: ANTHROPIC_API_KEY is not set")
		if step == "list" {
			return writeFrameList(dir, nil)
		}
		return nil
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := store.OpenPool(ctx, cfg.databaseURL)
	if err != nil {
		return errors.New("opening the admin pool failed")
	}
	defer pool.Close()
	admin := store.NewAdminStore(pool)
	if err := admin.CheckLimits(ctx); err != nil {
		return err
	}
	f := movietag.Frames{
		Store:   admin,
		YouTube: movies.NewYouTube(nil, movies.DataAPI, cfg.youtubeKey),
		Claude:  movies.NewClaude(nil, movies.ClaudeAPI, cfg.claudeKey),
	}
	if step == "list" {
		ids, err := f.List(ctx, video)
		if err != nil {
			return err
		}
		fmt.Printf("videos whose frames to take: %d\n", len(ids))
		return writeFrameList(dir, ids)
	}
	ids, err := readFrameList(dir)
	if err != nil {
		return err
	}
	r, err := f.Read(ctx, ids, func(id string) ([][]byte, error) { return takenFrames(dir, id) }, now.UTC().Truncate(time.Second))
	fmt.Printf("videos: %d; players saved: %d, no players shown: %d, no frames taken: %d, not read: %d; waiting videos linked: %d\n",
		len(ids), r.Players, r.NoPlayers, r.NoFrames, r.NotRead, r.Linked)
	if err == nil && noFramesAtAll(len(ids), r) {
		return fmt.Errorf("no frames were taken of any of %d videos", len(ids))
	}
	return err
}
