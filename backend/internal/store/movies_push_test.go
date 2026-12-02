//go:build integration

package store

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"testing"
	"time"
)

// pushIDs are a push test's own channels and video: the channel it links and one it does not.
type pushIDs struct{ channel, unlinked, video string }

// pushSetup links a channel of the test's own on the shared database and returns its ids.
func pushSetup(t *testing.T) (*PlayerStore, *AdminStore, *RatingsReader, time.Time, pushIDs) {
	t.Helper()
	pool := shared(t)
	a := NewAdminStore(asAdminLogin(t, pool))
	now := time.Date(2026, 11, 15, 9, 0, 0, 0, time.UTC)
	ids := pushIDs{channel: fmt.Sprintf("UC%022d", cgeUser()), unlinked: fmt.Sprintf("UC%022d", cgeUser()), video: fmt.Sprintf("v%010d", cgeUser())}
	if _, err := a.AddMovieChannel(context.Background(), ids.channel, "Alice Casts", nil, false, now); err != nil {
		t.Fatalf("AddMovieChannel: %v", err)
	}
	return NewPlayerStore(asPlayerLogin(t, pool)), a, NewRatingsReader(asReader(t, pool)), now, ids
}

func pushed(ids pushIDs, title string, tta bool) PushedVideo {
	return PushedVideo{
		VideoID: ids.video, ChannelID: ids.channel, Title: title,
		PublishedAt: time.Date(2026, 11, 15, 8, 0, 0, 0, time.UTC), ThumbnailURL: "https://i.ytimg.com/vi/" + ids.video + "/hqdefault.jpg",
		TTA: tta, Reason: "test",
	}
}

// shownTitles lists the titles Movies shows from the test's linked channel.
func shownTitles(t *testing.T, r *RatingsReader, ids pushIDs) []string {
	t.Helper()
	feed, err := r.Movies(context.Background(), MoviesQuery{Channels: []string{ids.channel}})
	if err != nil {
		t.Fatalf("Movies: %v", err)
	}
	var titles []string
	for _, v := range feed.Videos {
		titles = append(titles, v.Title)
	}
	return titles
}

func TestConfirmMovieHubConfirmsOnlyWhatWeAsked(t *testing.T) {
	t.Parallel()
	t.Run("confirm movie hub confirms only what we asked", func(t *testing.T) {
		tests := []struct {
			name    string
			channel string
			mode    string
			want    bool
		}{
			{"subscribe to a linked channel", "linked", "subscribe", true},
			{"subscribe to an unlinked channel", "unlinked", "subscribe", false},
			{"unsubscribe from a linked channel", "linked", "unsubscribe", false},
			{"unsubscribe from an unlinked channel", "unlinked", "unsubscribe", true},
			{"an unknown mode", "linked", "denied", false},
		}
		p, _, _, now, ids := pushSetup(t)
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				channel := ids.channel
				if tt.channel == "unlinked" {
					channel = ids.unlinked
				}
				got, err := p.ConfirmMovieHub(context.Background(), channel, tt.mode, 432000, now)
				if err != nil {
					t.Fatalf("ConfirmMovieHub: %v", err)
				}
				if got != tt.want {
					t.Errorf("ConfirmMovieHub(%q, %q) = %v, want %v", tt.channel, tt.mode, got, tt.want)
				}
			})
		}
	})

	t.Run("confirm movie hub records the lease", func(t *testing.T) {
		p, a, _, now, ids := pushSetup(t)
		if _, err := p.ConfirmMovieHub(context.Background(), ids.channel, "subscribe", 432000, now); err != nil {
			t.Fatalf("ConfirmMovieHub: %v", err)
		}
		state, err := a.AdminMovies(context.Background())
		if err != nil {
			t.Fatalf("AdminMovies: %v", err)
		}
		i := slices.IndexFunc(state.Channels, func(c AdminVideoChannel) bool { return c.ChannelID == ids.channel })
		if i < 0 {
			t.Fatalf("channel %s not in admin's list", ids.channel)
		}
		ch := state.Channels[i]
		if ch.LeaseEndsAt == nil || !ch.LeaseEndsAt.Equal(now.Add(5*24*time.Hour)) {
			t.Errorf("lease ends at %v, want %v", ch.LeaseEndsAt, now.Add(5*24*time.Hour))
		}
		if ch.SubscribedAt == nil || !ch.SubscribedAt.Equal(now) {
			t.Errorf("subscribed at %v, want %v", ch.SubscribedAt, now)
		}
	})
}

func TestStorePushedVideoKeepsAnAdminsOverride(t *testing.T) {
	p, a, r, now, ids := pushSetup(t)
	ctx := context.Background()
	if err := p.StorePushedVideo(ctx, pushed(ids, "Through the Ages final", true), now); err != nil {
		t.Fatalf("StorePushedVideo: %v", err)
	}
	off := false
	if err := a.SetMovieVideoOverride(ctx, ids.video, &off); err != nil {
		t.Fatalf("SetMovieVideoOverride: %v", err)
	}
	if err := p.StorePushedVideo(ctx, pushed(ids, "Through the Ages final, recut", true), now.Add(time.Hour)); err != nil {
		t.Fatalf("StorePushedVideo again: %v", err)
	}
	if got := shownTitles(t, r, ids); len(got) != 0 {
		t.Errorf("shown = %q after an admin hid it, want none", got)
	}
}

func TestStorePushedVideoLeavesAnotherChannelsVideo(t *testing.T) {
	p, a, r, now, ids := pushSetup(t)
	ctx := context.Background()
	if _, err := a.AddMovieChannel(ctx, ids.unlinked, "Bob Plays", nil, false, now); err != nil {
		t.Fatalf("AddMovieChannel: %v", err)
	}
	if err := p.StorePushedVideo(ctx, pushed(ids, "Through the Ages final", true), now); err != nil {
		t.Fatalf("StorePushedVideo: %v", err)
	}
	other := pushed(ids, "Taken over", true)
	other.ChannelID = ids.unlinked
	if err := p.StorePushedVideo(ctx, other, now.Add(time.Hour)); err != nil {
		t.Fatalf("StorePushedVideo for the other channel: %v", err)
	}
	if got, want := shownTitles(t, r, ids), []string{"Through the Ages final"}; !slices.Equal(got, want) {
		t.Errorf("shown = %q, want %q", got, want)
	}
}

func TestMoviesTakesAGameIDPastEveryGamesAsUnknown(t *testing.T) {
	r := NewRatingsReader(asReader(t, shared(t)))
	if _, err := r.Movies(context.Background(), MoviesQuery{Game: math.MaxInt32 + 1}); !errors.Is(err, ErrNoGame) {
		t.Errorf("Movies(game past int4) = %v, want ErrNoGame", err)
	}
}
