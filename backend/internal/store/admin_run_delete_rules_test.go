// Unit tests of when a run may be deleted, and of what the database's refusals mean: no database.
package store

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestDeleteRefusal(t *testing.T) {
	tests := []struct {
		name                          string
		status                        string
		protected, current, engineRun bool
		want                          error
	}{
		{"a complete run", "complete", false, false, false, nil},
		{"a protected run", "complete", true, false, false, ErrRunProtected},
		{"the current run", "complete", false, true, false, ErrRunCurrent},
		{"protected comes first", "complete", true, true, false, ErrRunProtected},
		{"running while the engine runs", "running", false, false, true, ErrRunRunning},
		{"running with no engine: it crashed", "running", false, false, false, nil},
		{"a failed run while the engine runs another", "failed", false, false, true, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := deleteRefusal(tt.status, tt.protected, tt.current, tt.engineRun); !errors.Is(err, tt.want) {
				t.Errorf("deleteRefusal = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestRunBusy(t *testing.T) {
	for _, code := range []string{"40P01", "55P03"} {
		if err := runBusy(&pgconn.PgError{Code: code}); !errors.Is(err, ErrRunBusy) {
			t.Errorf("a refusal coded %s = %v, want ErrRunBusy", code, err)
		}
	}
	other := &pgconn.PgError{Code: "23503"}
	if err := runBusy(other); err != other {
		t.Errorf("another refusal = %v, want it as it was", err)
	}
}

func TestUnmarksRun(t *testing.T) {
	for err, want := range map[error]bool{ErrRunProtected: true, ErrRunCurrent: true, ErrRunNotDeleting: false, nil: false} {
		if got := unmarksRun(err); got != want {
			t.Errorf("unmarksRun(%v) = %v, want %v", err, got, want)
		}
	}
}
