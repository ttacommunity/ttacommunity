package movietag_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"ttacommunity/backend/internal/movies"
	"ttacommunity/backend/internal/movietag"
	"ttacommunity/backend/internal/store"
)

var now = time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)

// fakeStore holds the untagged videos' ids and keeps what is saved; refuse answers a save of a video with err.
type fakeStore struct {
	untagged []string
	saved    map[string]store.VideoTagging
	refuse   map[string]error
}

func (f *fakeStore) MovieVideoUntagged(_ context.Context, id string) (bool, error) {
	return slices.Contains(f.untagged, id), nil
}

func (f *fakeStore) UntaggedMovieVideos(_ context.Context, limit int) ([]string, error) {
	return f.untagged[:min(limit, len(f.untagged))], nil
}

func (f *fakeStore) SetVideoTagging(_ context.Context, id string, vt store.VideoTagging, _ time.Time) error {
	if vt.Code != "" && len(vt.Code) < 8 {
		return store.ErrBadCode
	}
	if err := f.refuse[id]; err != nil {
		return err
	}
	if f.saved == nil {
		f.saved = map[string]store.VideoTagging{}
	}
	f.saved[id] = vt
	return nil
}

// fakeYouTube has the videos with these ids, each titled by its id.
type fakeYouTube []string

func (f fakeYouTube) Videos(_ context.Context, ids []string) (map[string]movies.VideoDetails, error) {
	out := map[string]movies.VideoDetails{}
	for _, id := range ids {
		if slices.Contains(f, id) {
			out[id] = movies.VideoDetails{VideoID: id, Title: "title of " + id}
		}
	}
	return out, nil
}

// fakeClaude answers each video by its id, with a reading or an error, and keeps the ids it was asked.
type fakeClaude struct {
	readings map[string]movies.TextReading
	errs     map[string]error
	asked    []string
}

func (f *fakeClaude) ReadText(_ context.Context, v movies.VideoDetails, tags []string) (movies.TextReading, error) {
	f.asked = append(f.asked, v.VideoID)
	if !slices.Contains(tags, "tournament game") {
		return movies.TextReading{}, errors.New("asked without the tag list")
	}
	return f.readings[v.VideoID], f.errs[v.VideoID]
}

func TestPushedSavesClaudesReadingAsTheTaggers(t *testing.T) {
	s := &fakeStore{untagged: []string{"vid00000001"}}
	c := &fakeClaude{readings: map[string]movies.TextReading{
		"vid00000001": {Tags: []string{"tournament game", "2p"}, Code: "ABCDEFGHIJ", Players: []string{"ann", "bob"}},
	}}
	tagged, frames, err := movietag.Tagger{Store: s, YouTube: fakeYouTube{"vid00000001"}, Claude: c}.Pushed(context.Background(), "vid00000001", now)
	if err != nil || !tagged || frames {
		t.Fatalf("Pushed = %v, %v, %v, want it tagged and, with a replay code, no frames asked for", tagged, frames, err)
	}
	got := s.saved["vid00000001"]
	if !slices.Equal(got.Tags, []string{"tournament game", "2p"}) || got.Code != "ABCDEFGHIJ" || got.By != "tagger" {
		t.Errorf("saved %+v, want the tags and code read, by the tagger", got)
	}
	if got.Players != nil || got.GameID != nil {
		t.Errorf("saved players %v and game %v, want neither: the text gives no starting order", got.Players, got.GameID)
	}
	if !strings.Contains(got.Note, "ann, bob") {
		t.Errorf("note = %q, want the players the text names", got.Note)
	}
}

func TestPushedAsksClaudeOnlyForAShownVideoWithoutTags(t *testing.T) {
	tests := []struct {
		name     string
		untagged []string
		youtube  fakeYouTube
		claude   fakeClaude
		refuse   map[string]error
		tagged   bool
		asked    int
		err      error
	}{
		{name: "a video that has tags, or is not shown", youtube: fakeYouTube{"vid00000001"}},
		{name: "a video YouTube no longer has", untagged: []string{"vid00000001"}},
		{name: "an answer that cannot be used", untagged: []string{"vid00000001"}, youtube: fakeYouTube{"vid00000001"},
			claude: fakeClaude{errs: map[string]error{"vid00000001": movies.ErrNoReading}}, asked: 1, err: movies.ErrNoReading},
		{name: "an admin tagging it meanwhile", untagged: []string{"vid00000001"}, youtube: fakeYouTube{"vid00000001"},
			refuse: map[string]error{"vid00000001": store.ErrAdminTagged}, asked: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &fakeStore{untagged: tt.untagged, refuse: tt.refuse}
			tagged, frames, err := movietag.Tagger{Store: s, YouTube: tt.youtube, Claude: &tt.claude}.Pushed(context.Background(), "vid00000001", now)
			if tagged != tt.tagged || frames || !errors.Is(err, tt.err) || len(tt.claude.asked) != tt.asked || len(s.saved) != 0 {
				t.Errorf("Pushed = %v, %v, %v after %d requests to Claude and %d saves, want %v, no frames, %v, %d and none",
					tagged, frames, err, len(tt.claude.asked), len(s.saved), tt.tagged, tt.err, tt.asked)
			}
		})
	}
}

func TestACodeTheStoreRefusesIsLeftOutAndNoted(t *testing.T) {
	s := &fakeStore{untagged: []string{"vid00000001"}}
	c := &fakeClaude{readings: map[string]movies.TextReading{"vid00000001": {Tags: []string{"casual game"}, Code: "ABC"}}}
	tagged, frames, err := movietag.Tagger{Store: s, YouTube: fakeYouTube{"vid00000001"}, Claude: c}.Pushed(context.Background(), "vid00000001", now)
	got := s.saved["vid00000001"]
	if err != nil || !tagged || !frames || got.Code != "" || !slices.Equal(got.Tags, []string{"casual game"}) || !strings.Contains(got.Note, `"ABC"`) {
		t.Errorf("Pushed = %v, %v, %v saving %+v, want the tags saved without the code, the code in the note, and frames asked for", tagged, frames, err, got)
	}
}

func TestUntaggedTagsTheVideosWithoutTagsAndCountsWhatItCouldNotRead(t *testing.T) {
	s := &fakeStore{untagged: []string{"vid00000003", "vid00000002", "vid00000001"}}
	c := &fakeClaude{
		readings: map[string]movies.TextReading{"vid00000003": {Tags: []string{"guide"}}, "vid00000001": {}},
		errs:     map[string]error{"vid00000002": movies.ErrNoReading},
	}
	r, err := movietag.Tagger{Store: s, YouTube: fakeYouTube{"vid00000001", "vid00000002", "vid00000003"}, Claude: c}.Untagged(context.Background(), now)
	if err != nil || r != (movietag.Report{Tagged: 2, NotRead: 1}) {
		t.Fatalf("Untagged = %+v, %v, want 2 tagged and 1 not read", r, err)
	}
	if _, saved := s.saved["vid00000001"]; !saved {
		t.Error("a video Claude found no tag for was not saved, so it would be sent again")
	}
}

func TestUntaggedStopsWhenTheAPIFails(t *testing.T) {
	down := errors.New("the Claude API answered HTTP 401 (authentication_error)")
	s := &fakeStore{untagged: []string{"vid00000002", "vid00000001"}}
	c := &fakeClaude{errs: map[string]error{"vid00000002": down}}
	r, err := movietag.Tagger{Store: s, YouTube: fakeYouTube{"vid00000001", "vid00000002"}, Claude: c}.Untagged(context.Background(), now)
	if !errors.Is(err, down) || r.Tagged != 0 || len(c.asked) != 1 {
		t.Errorf("Untagged = %+v, %v after %d requests, want the API's error after one", r, err, len(c.asked))
	}
}
