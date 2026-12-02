// Unit tests of the rule that admin keeps at least one admin: no database.
package store

import (
	"errors"
	"testing"
)

func TestLastAdminRefusal(t *testing.T) {
	tests := []struct {
		name       string
		held, left int
		want       error
	}{
		{"one left", 2, 1, nil},
		{"none left", 1, 0, ErrLastAdmin},
		{"none before and none after", 0, 0, nil},
		{"the first added", 0, 1, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := lastAdminRefusal(tt.held, tt.left); !errors.Is(err, tt.want) {
				t.Errorf("lastAdminRefusal(%d held, %d left) = %v, want %v", tt.held, tt.left, err, tt.want)
			}
		})
	}
}
