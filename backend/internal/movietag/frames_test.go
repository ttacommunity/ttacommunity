package movietag_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"ttacommunity/backend/internal/movies"
	"ttacommunity/backend/internal/movietag"
)

// fakeFrameStore lists needing, and keeps the players saved, the tries counted ("id" or "id final") and whether
// the waiting videos were linked.
type fakeFrameStore struct {
	needing []string
	players map[string][]string
	tries   []string
	linked  bool
}

func (f *fakeFrameStore) VideosNeedingFrames(_ context.Context, videoID string, limit int) ([]string, error) {
	if videoID != "" {
		if slices.Contains(f.needing, videoID) {
			return []string{videoID}, nil
		}
		return nil, nil
	}
	return f.needing[:min(limit, len(f.needing))], nil
}

func (f *fakeFrameStore) NoteFrameTry(_ context.Context, id string, final bool) error {
	if final {
		id += " final"
	}
	f.tries = append(f.tries, id)
	return nil
}

func (f *fakeFrameStore) SetVideoFramePlayers(_ context.Context, id string, players []string, _ time.Time) (bool, error) {
	if f.players == nil {
		f.players = map[string][]string{}
	}
	f.players[id] = players
	return true, nil
}

func (f *fakeFrameStore) LinkWaitingVideos(context.Context) (int, int, error) {
	f.linked = true
	return 5, 2, nil
}

// streams answers the Data API: every video asked for exists, and those named here are live or yet to start.
type streams []string

func (s streams) Videos(_ context.Context, ids []string) (map[string]movies.VideoDetails, error) {
	out := map[string]movies.VideoDetails{}
	for _, id := range ids {
		if id == "vidgone0000" {
			continue
		}
		v := movies.VideoDetails{VideoID: id, Title: "title of " + id}
		if slices.Contains(s, id) {
			v.Broadcast = movies.Broadcast{Content: "live"}
		}
		out[id] = v
	}
	return out, nil
}

// frameClaude answers each video by its id with players or an error, and keeps how many frames it was sent.
type frameClaude struct {
	players map[string][]string
	errs    map[string]error
	sent    map[string]int
}

func (f *frameClaude) ReadFrames(_ context.Context, v movies.VideoDetails, frames [][]byte) ([]string, error) {
	if f.sent == nil {
		f.sent = map[string]int{}
	}
	f.sent[v.VideoID] = len(frames)
	if v.Title != "title of "+v.VideoID {
		return nil, errors.New("asked without the video's text")
	}
	return f.players[v.VideoID], f.errs[v.VideoID]
}

func TestListLeavesOutStreamsNotOverAndVideosYouTubeNoLongerHas(t *testing.T) {
	s := &fakeFrameStore{needing: []string{"vid00000003", "vidlive0000", "vidgone0000", "vid00000001"}}
	f := movietag.Frames{Store: s, YouTube: streams{"vidlive0000"}}
	tests := []struct {
		name, video string
		want        []string
	}{
		{"every video", "", []string{"vid00000003", "vid00000001"}},
		{"one video", "vid00000001", []string{"vid00000001"}},
		{"one that is live", "vidlive0000", nil},
		{"one that needs none", "vid00000009", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := f.List(context.Background(), tt.video)
			if err != nil || !slices.Equal(got, tt.want) {
				t.Errorf("List(%q) = %q, %v, want %q", tt.video, got, err, tt.want)
			}
		})
	}
}

func TestReadSavesPlayersCountsTheOtherTriesAndLinks(t *testing.T) {
	s := &fakeFrameStore{}
	c := &frameClaude{
		players: map[string][]string{"vidplayers0": {"cat", "ann", "bob"}},
		errs:    map[string]error{"vidnotread0": movies.ErrNoReading},
	}
	taken := map[string][][]byte{
		"vidplayers0": {[]byte("a"), []byte("b")},
		"vidnopanel0": {[]byte("a")},
		"vidnotread0": {[]byte("a")},
	}
	ids := []string{"vidplayers0", "vidnopanel0", "vidnoframe0", "vidnotread0"}
	r, err := movietag.Frames{Store: s, YouTube: streams{}, Claude: c}.Read(context.Background(), ids,
		func(id string) ([][]byte, error) { return taken[id], nil }, now)
	if want := (movietag.FramesReport{Players: 1, NoPlayers: 1, NoFrames: 1, NotRead: 1, Linked: 2}); err != nil || r != want {
		t.Fatalf("Read = %+v, %v, want %+v", r, err, want)
	}
	if !slices.Equal(s.players["vidplayers0"], []string{"cat", "ann", "bob"}) || len(s.players) != 1 || c.sent["vidplayers0"] != 2 {
		t.Errorf("saved %v from %d frames, want cat, ann, bob for the one video, from its two frames", s.players, c.sent["vidplayers0"])
	}
	if want := []string{"vidnopanel0 final", "vidnoframe0", "vidnotread0"}; !slices.Equal(s.tries, want) {
		t.Errorf("tries counted = %q, want %q: only frames with no players end the tries", s.tries, want)
	}
	if _, asked := c.sent["vidnoframe0"]; asked || !s.linked {
		t.Errorf("Claude asked about a video with no frames: %v; waiting videos linked: %v; want false and true", asked, s.linked)
	}
}

func TestReadStopsWhenTheAPIFailsAndLinksWithNothingToRead(t *testing.T) {
	down := errors.New("the Claude API answered HTTP 401 (authentication_error)")
	s := &fakeFrameStore{}
	c := &frameClaude{errs: map[string]error{"vid00000001": down}}
	_, err := movietag.Frames{Store: s, YouTube: streams{}, Claude: c}.Read(context.Background(), []string{"vid00000001", "vid00000002"},
		func(string) ([][]byte, error) { return [][]byte{[]byte("a")}, nil }, now)
	if !errors.Is(err, down) || len(c.sent) != 1 || len(s.tries) != 0 {
		t.Errorf("Read: %v after %d requests and %d tries counted, want the API's error after one request, no try counted", err, len(c.sent), len(s.tries))
	}
	idle := &fakeFrameStore{}
	r, err := movietag.Frames{Store: idle, YouTube: streams{}, Claude: c}.Read(context.Background(), nil, nil, now)
	if err != nil || !idle.linked || r.Linked != 2 {
		t.Errorf("Read of no videos = %+v, %v, linked %v; want the waiting videos linked", r, err, idle.linked)
	}
}
