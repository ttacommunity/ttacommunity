package store

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestBadText(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"a NUL byte or bytes that are not UTF-8", fmt.Errorf("looking up a player: %w", &pgconn.PgError{Code: "22021"}), true},
		{"another refusal by Postgres", fmt.Errorf("looking up a player: %w", &pgconn.PgError{Code: "23505"}), false},
		{"an error that is not Postgres's", errors.New("dial tcp: refused"), false},
		{"no error", nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := BadText(tt.err); got != tt.want {
				t.Errorf("BadText(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}
