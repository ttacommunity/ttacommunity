// Unit tests of the checks on a YouTube channel's name and player before they are saved: no database.
package store

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestCleanChannelName(t *testing.T) {
	if got, err := cleanChannelName(" Alice Casts "); err != nil || got != "Alice Casts" {
		t.Errorf("cleanChannelName = %q, %v; want it trimmed", got, err)
	}
	if _, err := cleanChannelName("  "); err == nil {
		t.Error("an empty name passes, want it refused")
	}
}

func TestChannelNameChange(t *testing.T) {
	if got, err := channelNameChange(nil); got != nil || err != nil {
		t.Errorf("no name = %v, %v; want no change", got, err)
	}
	if got, err := channelNameChange(ptr(" Bob Plays ")); err != nil || *got != "Bob Plays" {
		t.Errorf("a name = %v, %v; want it trimmed", got, err)
	}
	if _, err := channelNameChange(ptr(" ")); err == nil {
		t.Error("an empty name passes, want it refused")
	}
}

func TestAskedPlayer(t *testing.T) {
	for _, tt := range []struct {
		player *string
		want   string
		ok     bool
	}{{nil, "", false}, {ptr("  "), "", false}, {ptr(" Ann "), "Ann", true}} {
		if got, ok := askedPlayer(tt.player); got != tt.want || ok != tt.ok {
			t.Errorf("askedPlayer = %q, %v; want %q, %v", got, ok, tt.want, tt.ok)
		}
	}
}

func TestChannelRefusal(t *testing.T) {
	if err := channelRefusal(&pgconn.PgError{Code: "23505"}); !errors.Is(err, ErrChannelExists) {
		t.Errorf("a channel added twice = %v, want ErrChannelExists", err)
	}
	other := &pgconn.PgError{Code: "23503"}
	if err := channelRefusal(other); err != other {
		t.Errorf("another refusal = %v, want it as it was", err)
	}
}
