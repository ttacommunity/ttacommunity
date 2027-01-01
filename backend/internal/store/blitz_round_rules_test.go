// Unit tests of the rules a Blitz round's matches follow, applied to what was read: no database.
package store

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

func TestCheckMatches(t *testing.T) {
	ann, bob, cy, dee, unknown := int64(1), int64(2), int64(3), int64(4), int64(99)
	names := map[int64]string{ann: "Ann", bob: "Bob", cy: "Cy", dee: "Dee"}
	plays := map[int64]bool{ann: true, bob: true, cy: true, dee: false}
	met := map[[2]int64]bool{{ann, bob}: true}
	slot, seed := 1, 1
	tests := []struct {
		name     string
		matches  []BlitzMatch
		knockout bool
		complete bool
		want     error
		named    string
	}{
		{name: "a full Swiss round", matches: []BlitzMatch{{A: ann, B: &cy}, {A: bob}}, complete: true},
		{name: "a draft may leave someone out", matches: []BlitzMatch{{A: ann, B: &cy}}},
		{name: "someone who does not play it", matches: []BlitzMatch{{A: ann, B: &dee}}, want: ErrBadBlitzMatch, named: "Dee"},
		{name: "an entrant twice", matches: []BlitzMatch{{A: cy, B: &bob}, {A: cy}}, want: ErrBadBlitzMatch, named: "Cy"},
		{name: "an unknown entrant", matches: []BlitzMatch{{A: ann, B: &unknown}}, want: ErrBadBlitzMatch, named: "entrant 99"},
		{name: "a Swiss repeat, either way round", matches: []BlitzMatch{{A: bob, B: &ann}}, want: ErrBlitzRepeat, named: "Ann"},
		{name: "published with someone left out", matches: []BlitzMatch{{A: ann, B: &cy}}, complete: true, want: ErrBlitzRoundIncomplete, named: "Bob"},
		{name: "a knockout may repeat a pair", matches: []BlitzMatch{{A: ann, B: &bob, Slot: &slot, SeedA: &seed, SeedB: &seed}}, knockout: true, complete: true},
		{name: "a knockout match without its seeds", matches: []BlitzMatch{{A: ann, B: &cy, Slot: &slot}}, knockout: true, want: ErrBadBlitzMatch},
		{name: "a knockout bye without its slot and seed", matches: []BlitzMatch{{A: ann}}, knockout: true, want: ErrBadBlitzMatch},
		{name: "a seed sitting a knockout round out", matches: []BlitzMatch{{A: ann, Slot: &slot, SeedA: &seed}}, knockout: true, complete: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkMatches(tt.matches, tt.knockout, tt.complete, names, plays, met)
			if !errors.Is(err, tt.want) || (err != nil && !strings.Contains(err.Error(), tt.named)) {
				t.Errorf("checkMatches = %v, want %v naming %q", err, tt.want, tt.named)
			}
		})
	}
}

func TestFreshMatches(t *testing.T) {
	ann, bob, cy, dee := int64(1), int64(2), int64(3), int64(4)
	decided := []BlitzMatch{{ID: 7, A: ann, B: &bob}}
	tests := []struct {
		name      string
		matches   []BlitzMatch
		wantFresh []BlitzMatch
		wantLost  *BlitzMatch
	}{
		{name: "the decided match kept, the rest new", matches: []BlitzMatch{{A: ann, B: &bob}, {A: cy, B: &dee}},
			wantFresh: []BlitzMatch{{A: cy, B: &dee}}},
		{name: "the decided match left out", matches: []BlitzMatch{{A: ann, B: &cy}, {A: bob, B: &dee}},
			wantLost: &decided[0]},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fresh, lost := freshMatches(tt.matches, decided)
			if !cmp.Equal(fresh, tt.wantFresh) || !cmp.Equal(lost, tt.wantLost) {
				t.Errorf("freshMatches = %+v, %+v; want %+v, %+v", fresh, lost, tt.wantFresh, tt.wantLost)
			}
		})
	}
}

func TestRoundPairs(t *testing.T) {
	ann, bob, cy := int64(1), int64(2), int64(3)
	a := roundPairs([]BlitzMatch{{A: bob, B: &ann}, {A: cy}})
	b := roundPairs([]BlitzMatch{{A: cy}, {A: ann, B: &bob}})
	if a != b || a != "1 2, bye 3" {
		t.Errorf("roundPairs = %q and %q, want the same pairs in one order whatever the matches' and sides' order: %q", a, b, "1 2, bye 3")
	}
}

func TestReplacementRefusal(t *testing.T) {
	ann, bob := int64(1), int64(2)
	decided := "a"
	tests := []struct {
		name      string
		m         replaceable
		out       int64
		outStatus string
		want      error
	}{
		{name: "a dropped player in a match still to play", m: replaceable{a: ann, b: &bob}, out: bob, outStatus: "dropped"},
		{name: "a match with a result", m: replaceable{a: ann, b: &bob, result: &decided}, out: bob, outStatus: "dropped", want: ErrBlitzMatchDecided},
		{name: "a match with a game", m: replaceable{a: ann, b: &bob, played: true}, out: bob, outStatus: "dropped", want: ErrBlitzMatchDecided},
		{name: "a player not in the match", m: replaceable{a: ann, b: &bob}, out: 9, outStatus: "dropped", want: ErrBadBlitzMatch},
		{name: "a player who has not dropped", m: replaceable{a: ann, b: &bob}, out: ann, outStatus: "active", want: ErrBlitzNotDropped},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := replacementRefusal(tt.m, tt.out, tt.outStatus); !errors.Is(err, tt.want) {
				t.Errorf("replacementRefusal = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestMatchWithGames(t *testing.T) {
	bob, slot, seed := int64(2), 3, 4
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	games := []BlitzMatchGame{{Number: 1, GameID: 70, Game: BlitzGame{ShareCode: "ABC"}}, {Number: 2, GameID: 71}}
	got := matchWithGames(BlitzMatch{ID: 5, A: 1, B: &bob, Slot: &slot, SeedA: &seed, SeedB: &seed, Result: "a", DecidedAt: &at, BestOf: 3}, games)
	if got.GameID == nil || *got.GameID != 70 || got.Game.ShareCode != "ABC" {
		t.Errorf("first game = %v %+v, want game 70's as the match's own", got.GameID, got.Game)
	}
	if len(got.Games) != 2 || *got.B != 2 || *got.Slot != 3 || got.BestOf != 3 || !got.DecidedAt.Equal(at) {
		t.Errorf("match = %+v, want its games, sides, slot, best of and decision kept", got)
	}
	if rest := matchWithGames(BlitzMatch{ID: 7, A: 1, Slot: &slot, SeedA: &seed}, nil); rest.SeedA == nil || *rest.SeedA != 4 || rest.SeedB != nil {
		t.Errorf("a seed sitting a knockout round out = %+v, want their seed and no opponent's", rest)
	}
	if none := matchWithGames(BlitzMatch{ID: 6, A: 1}, nil); none.Games == nil || len(none.Games) != 0 || none.GameID != nil || none.B != nil {
		t.Errorf("a bye with no games = %+v, want an empty games list and no game", none)
	}
}
