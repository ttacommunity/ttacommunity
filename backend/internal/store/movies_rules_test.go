// Unit tests of the Movies page's choices about what it read: no database.
package store

import (
	"errors"
	"slices"
	"testing"
)

func TestLowerNames(t *testing.T) {
	if got := lowerNames([]string{" Ann ", "ann", "BOB"}); !slices.Equal(got, []string{"ann", "bob"}) {
		t.Errorf("lowerNames = %q, want each once, trimmed and lower-cased", got)
	}
}

func TestChosenChannels(t *testing.T) {
	ann := "Ann"
	creators := []MovieCreator{{ChannelID: "UC1", Player: &ann}, {ChannelID: "UC2"}, {ChannelID: "UC3"}}
	tests := []struct {
		name string
		q    MoviesQuery
		want []string
		err  error
	}{
		{name: "no choice is every channel", q: MoviesQuery{}, want: nil},
		{name: "channels chosen", q: MoviesQuery{Channels: []string{"UC3", "UC2"}}, want: []string{"UC2", "UC3"}},
		{name: "a player's channels, any case", q: MoviesQuery{Player: "aNN"}, want: []string{"UC1"}},
		{name: "a player with no channel", q: MoviesQuery{Player: "bob"}, err: ErrNoChannel},
		{name: "an unknown channel", q: MoviesQuery{Channels: []string{"UC9"}}, err: ErrNoChannel},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := chosenChannels(creators, tt.q)
			if !errors.Is(err, tt.err) || !slices.Equal(got, tt.want) {
				t.Errorf("chosenChannels = %q, %v; want %q, %v", got, err, tt.want, tt.err)
			}
		})
	}
}

func TestMovieFilterRefusal(t *testing.T) {
	tests := []struct {
		name            string
		place, game     bool
		players, wanted int
		want            error
	}{
		{"every filter found", true, true, 2, 2, nil},
		{"an unknown tournament, season or stage", false, true, 0, 0, ErrTournamentNotFound},
		{"an unknown game", true, false, 0, 0, ErrNoGame},
		{"a player not found", true, true, 1, 2, ErrNoPlayer},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := movieFilterRefusal(tt.place, tt.game, tt.players, tt.wanted); !errors.Is(err, tt.want) {
				t.Errorf("movieFilterRefusal = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestMovieTotal(t *testing.T) {
	creators := []MovieCreator{{ChannelID: "UC1", Videos: 5}, {ChannelID: "UC2", Videos: 3}}
	if got := movieTotal(creators, nil); got != 8 {
		t.Errorf("every channel's total = %d, want 8", got)
	}
	if got := movieTotal(creators, []string{"UC2"}); got != 3 {
		t.Errorf("the chosen channel's total = %d, want 3", got)
	}
}

func TestPageOfSize(t *testing.T) {
	tests := []struct {
		total, asked, size, wantPage, wantPages int
	}{
		{0, 1, 24, 1, 1},
		{25, 2, 24, 2, 2},
		{25, 9, 24, 2, 2},
		{25, 0, 24, 1, 2},
	}
	for _, tt := range tests {
		if page, pages := pageOfSize(tt.total, tt.asked, tt.size); page != tt.wantPage || pages != tt.wantPages {
			t.Errorf("pageOfSize(%d, %d, %d) = %d, %d; want %d, %d", tt.total, tt.asked, tt.size, page, pages, tt.wantPage, tt.wantPages)
		}
	}
}

func TestSortVideoTags(t *testing.T) {
	every := slices.Concat(VideoTagGroups...)
	if len(every) < 3 {
		t.Fatalf("VideoTagGroups lists %d tags, want three or more for this test", len(every))
	}
	tags := []string{every[2], every[0], every[1]}
	sortVideoTags(tags)
	if !slices.Equal(tags, every[:3]) {
		t.Errorf("sortVideoTags = %q, want the tag list's own order %q", tags, every[:3])
	}
}
