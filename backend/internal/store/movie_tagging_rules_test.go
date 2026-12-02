// Unit tests of a video's tagging checks and of how game candidates are asked for and matched: no database.
package store

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestAskedPlayers(t *testing.T) {
	asked, sorted := askedPlayers([]string{" CAT ", "ann", "Bob"})
	if !slices.Equal(asked, []string{"cat", "ann", "bob"}) || !slices.Equal(sorted, []string{"ann", "bob", "cat"}) {
		t.Errorf("askedPlayers = %q, %q; want lower case and trimmed, in the order given and sorted", asked, sorted)
	}
}

func TestNearDay(t *testing.T) {
	if nearDay(nil) != nil {
		t.Error("nearDay(nil) is a day, want none")
	}
	at := time.Date(2024, 3, 12, 23, 30, 0, 0, time.FixedZone("AEDT", 11*3600))
	if got := nearDay(&at); !got.Equal(time.Date(2024, 3, 12, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("nearDay(%v) = %v, want the UTC day", at, got)
	}
}

func TestOrderMatches(t *testing.T) {
	seats := []CandidateSeat{{Name: "Cat", Start: 1}, {Name: "ann", Start: 2}, {Name: "bob", Start: 3}}
	tests := []struct {
		name  string
		seats []CandidateSeat
		asked []string
		want  bool
	}{
		{"in starting order, any case", seats, []string{"cat", "ann", "bob"}, true},
		{"in another order", seats, []string{"ann", "bob", "cat"}, false},
		{"fewer asked", seats, []string{"cat", "ann"}, false},
		{"no starting order known", []CandidateSeat{{Name: "cat"}, {Name: "ann"}}, []string{"cat", "ann"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := orderMatches(tt.seats, tt.asked); got != tt.want {
				t.Errorf("orderMatches = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestTaggingRefusal(t *testing.T) {
	for _, tt := range []struct {
		video, game bool
		want        error
	}{{true, true, nil}, {false, true, ErrNoVideo}, {false, false, ErrNoVideo}, {true, false, ErrNoGame}} {
		if err := taggingRefusal(tt.video, tt.game); !errors.Is(err, tt.want) {
			t.Errorf("taggingRefusal(video %v, game %v) = %v, want %v", tt.video, tt.game, err, tt.want)
		}
	}
}

func TestCodeRefusal(t *testing.T) {
	if err := codeRefusal(&pgconn.PgError{ConstraintName: "video_tagging_share_code_check"}); !errors.Is(err, ErrBadCode) {
		t.Errorf("the share code's check = %v, want ErrBadCode", err)
	}
	other := &pgconn.PgError{ConstraintName: "video_tags_tag_check"}
	if err := codeRefusal(other); err != other {
		t.Errorf("another refusal = %v, want it as it was", err)
	}
}
