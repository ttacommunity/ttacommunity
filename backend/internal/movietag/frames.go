package movietag

import (
	"context"
	"errors"
	"time"

	"ttacommunity/backend/internal/movies"
)

// framesPerRun is how many videos one run of the frames job takes frames for at most.
const framesPerRun = 20

// FrameStore is what reading frames reads and writes, through the admin login.
type FrameStore interface {
	VideosNeedingFrames(ctx context.Context, videoID string, limit int) ([]string, error)
	NoteFrameTry(ctx context.Context, videoID string, final bool) error
	SetVideoFramePlayers(ctx context.Context, videoID string, players []string, now time.Time) (bool, error)
	LinkWaitingVideos(ctx context.Context) (checked, linked int, err error)
}

// FrameClaude reads a game's players, in starting order, from a video's frames.
type FrameClaude interface {
	ReadFrames(ctx context.Context, v movies.VideoDetails, frames [][]byte) ([]string, error)
}

// Frames finds the players of videos' games in their frames, and links the videos waiting for their games.
type Frames struct {
	Store   FrameStore
	YouTube YouTube
	Claude  FrameClaude
}

// FramesReport counts what reading frames did: videos whose players were saved, whose frames show no players,
// whose frames were not taken, and whose answer could not be used; and the waiting videos linked to their games.
type FramesReport struct {
	Players, NoPlayers, NoFrames, NotRead, Linked int
}

// List returns the videos whose frames are to be taken now, newest first, 20 at most: those the tagger tagged
// with no replay code, game or players and with tries left (videoID alone when it is not ""), leaving out a
// stream that is live or yet to start and a video YouTube no longer has.
func (f Frames) List(ctx context.Context, videoID string) ([]string, error) {
	ids, err := f.Store.VideosNeedingFrames(ctx, videoID, framesPerRun)
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	details, err := f.YouTube.Videos(ctx, ids)
	if err != nil {
		return nil, err
	}
	var ready []string
	for _, id := range ids {
		if v, ok := details[id]; ok && !v.Broadcast.LiveOrUpcoming() {
			ready = append(ready, id)
		}
	}
	return ready, nil
}

// Read has Claude read the frames taken of each of ids (frames returns a video's, none when none were taken),
// saves the players it finds, counts a try for the rest, and then links every waiting video it can. An answer
// that cannot be used is counted and the run carries on; the API's or the store's failure ends it.
func (f Frames) Read(ctx context.Context, ids []string, frames func(videoID string) ([][]byte, error), now time.Time) (FramesReport, error) {
	var r FramesReport
	var details map[string]movies.VideoDetails
	if len(ids) > 0 {
		var err error
		if details, err = f.YouTube.Videos(ctx, ids); err != nil {
			return r, err
		}
	}
	for _, id := range ids {
		if err := f.one(ctx, id, details[id], frames, now, &r); err != nil {
			return r, err
		}
	}
	_, linked, err := f.Store.LinkWaitingVideos(ctx)
	r.Linked = linked
	return r, err
}

// one reads a video's frames into r: its players saved, or a try counted, the last one when its frames show no
// players.
func (f Frames) one(ctx context.Context, id string, v movies.VideoDetails, frames func(string) ([][]byte, error), now time.Time, r *FramesReport) error {
	images, err := frames(id)
	if err != nil {
		return err
	}
	if len(images) == 0 {
		r.NoFrames++
		return f.Store.NoteFrameTry(ctx, id, false)
	}
	players, err := f.Claude.ReadFrames(ctx, v, images)
	switch {
	case errors.Is(err, movies.ErrNoReading):
		r.NotRead++
		return f.Store.NoteFrameTry(ctx, id, false)
	case err != nil:
		return err
	case len(players) == 0:
		r.NoPlayers++
		return f.Store.NoteFrameTry(ctx, id, true)
	}
	saved, err := f.Store.SetVideoFramePlayers(ctx, id, players, now)
	if saved {
		r.Players++
	}
	return err
}
