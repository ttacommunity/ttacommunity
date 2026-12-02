// Unit tests of when a Nostradamus round may change, from its state as read: no database.
package store

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestRoundRefusals(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	later, earlier := now.Add(time.Hour), now.Add(-time.Hour)
	tests := []struct {
		name string
		err  error
		why  string
	}{
		{"a draft's questions change", draftRefusal(false), ""},
		{"a published round's do not", draftRefusal(true), "the round is published"},
		{"an open round", openRefusal(true, false), ""},
		{"a draft is not open", openRefusal(false, false), "the round is a draft"},
		{"a closed round is not open", openRefusal(true, true), "the round is closed"},
		{"an outcome for a published round", outcomeRefusal(true, false), ""},
		{"no outcome for a draft", outcomeRefusal(false, false), "a draft's question has no outcome yet"},
		{"no outcome once closed", outcomeRefusal(true, true), "the round is closed"},
		{"closing a round past its deadline with every outcome", closeRefusal(true, false, &earlier, false, now), ""},
		{"closing a draft", closeRefusal(false, false, &earlier, false, now), "the round is not published"},
		{"closing it twice", closeRefusal(true, true, &earlier, false, now), "the round is closed already"},
		{"closing before the deadline", closeRefusal(true, false, &later, false, now), "the deadline has not passed"},
		{"closing at the deadline", closeRefusal(true, false, &now, false, now), ""},
		{"closing with an outcome missing", closeRefusal(true, false, &earlier, true, now), "every question needs its outcome first"},
		{"a bot's answers while open", botAnswersRefusal(true, true), ""},
		{"a player's answers", botAnswersRefusal(false, true), "only a bot's answers are given by an organiser"},
		{"a bot's answers once closed", botAnswersRefusal(true, false), "the round is not open for answers"},
		{"a deadline after now", deadlineRefusal(later, now), ""},
		{"a deadline now", deadlineRefusal(now, now), "the deadline must be after now"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.why == "" {
				if tt.err != nil {
					t.Errorf("= %v, want nil", tt.err)
				}
				return
			}
			if !errors.Is(tt.err, ErrNostradamusRoundState) || !strings.Contains(tt.err.Error(), tt.why) {
				t.Errorf("= %v, want ErrNostradamusRoundState saying %q", tt.err, tt.why)
			}
		})
	}
}

func TestNostradamusRefusal(t *testing.T) {
	for _, code := range []string{"23514", "23505", "22P02", "23502"} {
		err := nostradamusRefusal(fmt.Errorf("saving: %w", &pgconn.PgError{Code: code, Message: "the check said no"}))
		if !errors.Is(err, ErrBadNostradamus) || !strings.Contains(err.Error(), "the check said no") {
			t.Errorf("a refusal coded %s = %v, want ErrBadNostradamus with the database's reason", code, err)
		}
	}
	other := &pgconn.PgError{Code: "40001"}
	if err := nostradamusRefusal(other); !errors.Is(err, other) || errors.Is(err, ErrBadNostradamus) {
		t.Errorf("another database error = %v, want it as it was", err)
	}
	if err := nostradamusRefusal(nil); err != nil {
		t.Errorf("no error = %v, want nil", err)
	}
}
