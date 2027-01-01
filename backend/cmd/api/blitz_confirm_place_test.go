package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"ttacommunity/backend/internal/cge"
	"ttacommunity/backend/internal/store"
)

// fakeStageStore holds one edition's CGE stage, and records what was saved.
type fakeStageStore struct {
	stage  store.BlitzCGEStage
	linked bool
	saved  [][]cge.StagePlayer
}

func (f *fakeStageStore) BlitzCGEStage(context.Context, string, string) (store.BlitzCGEStage, bool, error) {
	return f.stage, f.linked, nil
}

func (f *fakeStageStore) SaveCGEStagePlayers(_ context.Context, _, _ int, players []cge.StagePlayer, _ time.Time) (bool, error) {
	f.saved = append(f.saved, players)
	return true, nil
}

// fakeStagePlayers answers players, or err, and counts the calls.
type fakeStagePlayers struct {
	asked   int
	players []cge.StagePlayer
	err     error
}

func (f *fakeStagePlayers) StagePlayers(context.Context, int, int) ([]cge.StagePlayer, error) {
	f.asked++
	return f.players, f.err
}

func TestAnEditionsCGEStageIsReadOnlyWhenListedAndNotReadRecently(t *testing.T) {
	now := time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) *time.Time { at := now.Add(-d); return &at }
	tests := []struct {
		name   string
		stage  store.BlitzCGEStage
		linked bool
		cgeErr error
		asked  bool
		err    bool
	}{
		{"an edition linked to no CGE tournament", store.BlitzCGEStage{}, false, nil, false, false},
		{"a stage no read of CGE listed", store.BlitzCGEStage{Tournament: 6200}, true, nil, false, false},
		{"read 10 seconds ago", store.BlitzCGEStage{Tournament: 6200, Listed: true, ReadAt: ago(10 * time.Second)}, true, nil, false, false},
		{"read 40 seconds ago", store.BlitzCGEStage{Tournament: 6200, Listed: true, ReadAt: ago(40 * time.Second)}, true, nil, true, false},
		{"listed, never read", store.BlitzCGEStage{Tournament: 6200, Listed: true}, true, nil, true, false},
		{"CGE does not answer", store.BlitzCGEStage{Tournament: 6200, Listed: true}, true, errors.New("cge: 502"), true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := &fakeStageStore{stage: tt.stage, linked: tt.linked}
			app := &fakeStagePlayers{players: []cge.StagePlayer{{Player: cge.Player{ID: "p1"}, Status: "joined"}}, err: tt.cgeErr}
			err := (&blitzStages{store: st, cge: app}).RefreshBlitzStage(context.Background(), "us_open", "2027", now)
			if (err != nil) != tt.err || (app.asked == 1) != tt.asked {
				t.Fatalf("RefreshBlitzStage = %v with CGE asked %d times; want an error %v, asked %v", err, app.asked, tt.err, tt.asked)
			}
			if saved := len(st.saved) == 1; saved != (tt.asked && !tt.err) {
				t.Errorf("saved %d reads, want one only when CGE answered", len(st.saved))
			}
		})
	}
}
