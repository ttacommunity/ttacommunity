package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ttacommunity/backend/internal/movietag"
)

func TestTheFramesJobNeedsItsDatabaseAndDataAPIButNotClaude(t *testing.T) {
	full := map[string]string{
		"RATINGS_ADMIN_DATABASE_URL": "postgres://invented",
		"YOUTUBE_API_KEY":            "invented-key",
		"ANTHROPIC_API_KEY":          "invented-claude-key",
	}
	tests := []struct {
		name, unset   string
		wantErrNaming string
	}{
		{"all set", "", ""},
		{"no database", "RATINGS_ADMIN_DATABASE_URL", "RATINGS_ADMIN_DATABASE_URL"},
		{"no Data API key", "YOUTUBE_API_KEY", "YOUTUBE_API_KEY"},
		{"no Claude key, so no frames", "ANTHROPIC_API_KEY", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := framesConfigFrom(func(k string) string {
				if k == tt.unset {
					return ""
				}
				return full[k]
			})
			if (err != nil) != (tt.wantErrNaming != "") || (err != nil && !strings.Contains(err.Error(), tt.wantErrNaming)) {
				t.Fatalf("framesConfigFrom error = %v, want one naming %q", err, tt.wantErrNaming)
			}
			if s := fmt.Sprintf("%v %+v %#v", cfg, cfg, cfg); strings.Contains(s, "invented") {
				t.Errorf("the config prints a secret: %s", s)
			}
		})
	}
}

func TestTheFrameListIsReadBackAndRefusesWhatIsNotAVideo(t *testing.T) {
	dir := t.TempDir()
	want := []string{"vid00000001", "vid-_000002"}
	if err := writeFrameList(dir, want); err != nil {
		t.Fatalf("writeFrameList: %v", err)
	}
	if got, err := readFrameList(dir); err != nil || !slices.Equal(got, want) {
		t.Errorf("readFrameList = %q, %v, want %q", got, err, want)
	}
	if err := writeFrameList(dir, nil); err != nil {
		t.Fatalf("writeFrameList of none: %v", err)
	}
	if got, err := readFrameList(dir); err != nil || len(got) != 0 {
		t.Errorf("readFrameList of an empty list = %q, %v, want none", got, err)
	}
	for _, line := range []string{"../../etc/passwd", "vid0000000", "vid00000001 --exec"} {
		if err := os.WriteFile(filepath.Join(dir, frameList), []byte(line+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if got, err := readFrameList(dir); err == nil {
			t.Errorf("readFrameList with the line %q = %q, want it refused", line, got)
		}
	}
	if _, err := readFrameList(t.TempDir()); err == nil {
		t.Error("readFrameList without a list succeeded, want an error")
	}
}

func TestTakenFramesAreTheVideosOwnInOrderAndBounded(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"vid00000001-0300.jpg": "at 5:00",
		"vid00000001-0600.jpg": "at 10:00",
		"vid00000001-0900.jpg": "at 15:00",
		"vid00000001-1200.jpg": "a fourth",
		"vid00000001-0100.jpg": "",
		"vid00000002-0600.jpg": "another video's",
		"vid00000001-0600.txt": "not a frame",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "vid00000003-0600.jpg"), make([]byte, frameBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, video string
		want        []string
		wantErr     bool
	}{
		{name: "its first three, the empty one left out", video: "vid00000001", want: []string{"at 5:00", "at 10:00", "at 15:00"}},
		{name: "another video's", video: "vid00000002", want: []string{"another video's"}},
		{name: "a frame too large", video: "vid00000003"},
		{name: "a video with none", video: "vid00000009"},
		{name: "not a video's id", video: "../vid000001", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			frames, err := takenFrames(dir, tt.video)
			var got []string
			for _, f := range frames {
				got = append(got, string(f))
			}
			if (err != nil) != tt.wantErr || !slices.Equal(got, tt.want) {
				t.Errorf("takenFrames(%q) = %q, %v, want %q and an error: %v", tt.video, got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestNoFramesOfSeveralVideosFailsTheJob(t *testing.T) {
	tests := []struct {
		name  string
		asked int
		r     movietag.FramesReport
		want  bool
	}{
		{"several asked, none taken", 3, movietag.FramesReport{NoFrames: 3}, true},
		{"several asked, one taken", 3, movietag.FramesReport{NoFrames: 2, Players: 1}, false},
		{"one asked, none taken", 1, movietag.FramesReport{NoFrames: 1}, false},
		{"none asked", 0, movietag.FramesReport{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := noFramesAtAll(tt.asked, tt.r); got != tt.want {
				t.Errorf("noFramesAtAll(%d, %+v) = %v, want %v", tt.asked, tt.r, got, tt.want)
			}
		})
	}
}
