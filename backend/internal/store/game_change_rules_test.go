// Unit tests of the checks on an admin's game change, and of the refusals the database's answers mean: no database.
package store

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestCheckGameEntry(t *testing.T) {
	seats := []GameSeatEntry{{Player: "ann"}, {Player: "bob"}}
	when := time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name     string
		entry    GameEntry
		wantCode string
		want     error
	}{
		{name: "a game", entry: GameEntry{Code: " NEWGAME1 ", Date: when, Seats: seats}, wantCode: "NEWGAME1"},
		{name: "no code", entry: GameEntry{Code: " ", Date: when, Seats: seats}, want: ErrBadGameEntry},
		{name: "no date", entry: GameEntry{Code: "NEWGAME1", Seats: seats}, want: ErrBadGameEntry},
		{name: "one seat", entry: GameEntry{Code: "NEWGAME1", Date: when, Seats: seats[:1]}, want: ErrBadGameEntry},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, err := checkGameEntry(tt.entry)
			if code != tt.wantCode || !errors.Is(err, tt.want) {
				t.Errorf("checkGameEntry = %q, %v; want %q, %v", code, err, tt.wantCode, tt.want)
			}
		})
	}
}

func TestRepeatsAPlayer(t *testing.T) {
	if repeatsAPlayer([]int64{1, 2, 3}) {
		t.Error("three players = a repeat, want none")
	}
	if !repeatsAPlayer([]int64{1, 2, 1}) {
		t.Error("a player twice = no repeat, want one")
	}
}

func TestCheckChangeReason(t *testing.T) {
	if got, err := checkChangeReason("  A ruling "); err != nil || got != "A ruling" {
		t.Errorf("checkChangeReason = %q, %v; want the reason trimmed", got, err)
	}
	for _, bad := range []string{" ", strings.Repeat("x", 1001)} {
		if _, err := checkChangeReason(bad); !errors.Is(err, ErrBadGameEntry) {
			t.Errorf("checkChangeReason(%d characters) = %v, want ErrBadGameEntry", len(bad), err)
		}
	}
}

func TestChangeableState(t *testing.T) {
	for state, want := range map[string]error{"played": nil, "running": nil, "removed": ErrGameChanged, "replaced": ErrGameChanged} {
		if err := changeableState(state); !errors.Is(err, want) {
			t.Errorf("changeableState(%s) = %v, want %v", state, err, want)
		}
	}
}

func TestGameChangeRefusal(t *testing.T) {
	tests := []struct {
		name string
		pg   *pgconn.PgError
		want error
	}{
		{"no such change", &pgconn.PgError{Code: "P0002"}, ErrNoGameChange},
		{"an added game the load took", &pgconn.PgError{Code: "55006"}, ErrAddedGameLoaded},
		{"a game changed since", &pgconn.PgError{ConstraintName: "game_changes_game_id_fkey"}, ErrChangedSince},
		{"a code held", &pgconn.PgError{ConstraintName: "games_share_code_key"}, ErrCodeHeld},
		{"a number held", &pgconn.PgError{ConstraintName: "games_group_number"}, ErrNumberHeld},
		{"a game changed already", &pgconn.PgError{ConstraintName: "game_changes_game_id_key"}, ErrGameChanged},
		{"a check refused", &pgconn.PgError{Code: "23514"}, ErrBadGameEntry},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := gameChangeRefusal(fmt.Errorf("changing: %w", tt.pg)); !errors.Is(err, tt.want) {
				t.Errorf("gameChangeRefusal = %v, want %v", err, tt.want)
			}
		})
	}
	other := errors.New("down")
	if err := gameChangeRefusal(other); err != other {
		t.Errorf("an error not the database's = %v, want it as it was", err)
	}
	if err := gameChangeRefusal(nil); err != nil {
		t.Errorf("no error = %v, want nil", err)
	}
}
