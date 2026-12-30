// Package movietag saves what Gemini reads in a Movies video as the tagger's: its tags and replay code from its
// text, for the api (a video YouTube just pushed) and the daily job (every shown video still without tags), and
// its players in starting order from its frames, for the frames job.
package movietag

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"ttacommunity/backend/internal/movies"
	"ttacommunity/backend/internal/store"
)

// perRun is how many untagged videos one run tags at most: the most ids one videos.list call takes.
const perRun = 50

// noteLimit is how long a tagging's note may be.
const noteLimit = 500

// Store is what tagging reads and writes, through the admin login.
type Store interface {
	MovieVideoUntagged(ctx context.Context, videoID string) (bool, error)
	UntaggedMovieVideos(ctx context.Context, limit int) ([]string, error)
	SetVideoTagging(ctx context.Context, videoID string, vt store.VideoTagging, now time.Time) error
}

// YouTube is the Data API, read for a video's description, which we do not keep.
type YouTube interface {
	Videos(ctx context.Context, ids []string) (map[string]movies.VideoDetails, error)
}

// Gemini reads a video's text for its tags, replay code and players.
type TextReader interface {
	ReadText(ctx context.Context, v movies.VideoDetails, tags []string) (movies.TextReading, error)
}

// Tagger tags videos from their text.
type Tagger struct {
	Store   Store
	YouTube YouTube
	Reader  TextReader
}

// Report counts what a run over the untagged videos did: those tagged, and those whose answer could not be used.
type Report struct {
	Tagged, NotRead int
}

// Pushed tags videoID from its text at now. It reports whether it did (not when the Movies page does not show
// it, it already has tags, or YouTube no longer has it), and whether its frames are now to be read: when it was
// tagged and its text gave no replay code. movies.ErrNoReading when Gemini's answer cannot be used.
func (t Tagger) Pushed(ctx context.Context, videoID string, now time.Time) (tagged, needsFrames bool, err error) {
	untagged, err := t.Store.MovieVideoUntagged(ctx, videoID)
	if err != nil || !untagged {
		return false, false, err
	}
	details, err := t.YouTube.Videos(ctx, []string{videoID})
	if err != nil {
		return false, false, err
	}
	v, ok := details[videoID]
	if !ok {
		return false, false, nil
	}
	code, tagged, err := t.text(ctx, v, now)
	return tagged, tagged && code == "", err
}

// Untagged tags up to 50 shown videos that have no tags, newest first. An answer that cannot be used is counted
// and the run carries on; the API's or the store's failure ends it.
func (t Tagger) Untagged(ctx context.Context, now time.Time) (Report, error) {
	var r Report
	ids, err := t.Store.UntaggedMovieVideos(ctx, perRun)
	if err != nil || len(ids) == 0 {
		return r, err
	}
	details, err := t.YouTube.Videos(ctx, ids)
	if err != nil {
		return r, err
	}
	for _, id := range ids {
		v, ok := details[id]
		if !ok {
			continue
		}
		_, tagged, err := t.text(ctx, v, now)
		switch {
		case errors.Is(err, movies.ErrNoReading):
			r.NotRead++
		case err != nil:
			return r, err
		case tagged:
			r.Tagged++
		}
	}
	return r, nil
}

// text saves what Gemini reads in v's text as the tagger's, without a code the store refuses, and returns the
// code saved and whether it saved: not when an admin tagged the video meanwhile.
func (t Tagger) text(ctx context.Context, v movies.VideoDetails, now time.Time) (string, bool, error) {
	read, err := t.Reader.ReadText(ctx, v, slices.Concat(store.VideoTagGroups...))
	if err != nil {
		return "", false, err
	}
	vt := store.VideoTagging{Tags: read.Tags, Code: read.Code, By: "tagger", Note: note(read, "")}
	err = t.Store.SetVideoTagging(ctx, v.VideoID, vt, now)
	if errors.Is(err, store.ErrBadCode) {
		vt.Code, vt.Note = "", note(read, read.Code)
		err = t.Store.SetVideoTagging(ctx, v.VideoID, vt, now)
	}
	if errors.Is(err, store.ErrAdminTagged) {
		return "", false, nil
	}
	return vt.Code, err == nil, err
}

// note says for an admin what Gemini read in the text besides the tags: the players it names, and badCode, a
// code that is not a replay code.
func note(read movies.TextReading, badCode string) string {
	parts := []string{"Gemini read the video's text."}
	if len(read.Players) > 0 {
		parts = append(parts, fmt.Sprintf("Players it names, in no order: %s.", strings.Join(read.Players, ", ")))
	}
	if badCode != "" {
		parts = append(parts, fmt.Sprintf("It gives %q, which is not a replay code.", badCode))
	}
	n := []rune(strings.Join(parts, " "))
	if len(n) > noteLimit {
		n = n[:noteLimit]
	}
	return string(n)
}
