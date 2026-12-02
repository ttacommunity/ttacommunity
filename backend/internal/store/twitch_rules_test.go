// Unit tests of what the database's refusals of a Twitch feed mean: no database.
package store

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestTwitchFeedRefusal(t *testing.T) {
	for code, want := range map[string]error{"23514": ErrBadTwitchFeed, "23505": ErrTwitchFeedExists} {
		if err := twitchFeedRefusal(&pgconn.PgError{Code: code}); !errors.Is(err, want) {
			t.Errorf("a refusal coded %s = %v, want %v", code, err, want)
		}
	}
	other := &pgconn.PgError{Code: "23502"}
	if err := twitchFeedRefusal(other); err != other {
		t.Errorf("another refusal = %v, want it as it was", err)
	}
}
