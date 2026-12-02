// Unit tests of a bot command's settings as saved: no database.
package store

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestCommandResults(t *testing.T) {
	if commandResults(CommandSettings{}) != nil {
		t.Error("no rows given is kept as a number, want none")
	}
	if got := commandResults(CommandSettings{Results: 5}); got == nil || *got != 5 {
		t.Errorf("commandResults(5) = %v, want 5", got)
	}
}

func TestCommandRefusal(t *testing.T) {
	if err := commandRefusal(&pgconn.PgError{Code: "23514"}); !errors.Is(err, ErrBadCommandSetting) {
		t.Errorf("the table's check = %v, want ErrBadCommandSetting", err)
	}
	other := &pgconn.PgError{Code: "23505"}
	if err := commandRefusal(other); err != other {
		t.Errorf("another refusal = %v, want it as it was", err)
	}
}
