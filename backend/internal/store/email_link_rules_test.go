// Unit tests of an email address's checks: no database.
package store

import (
	"errors"
	"strings"
	"testing"
)

func TestEmailAddressIsTrimmedAndLowerCasedOrRefused(t *testing.T) {
	tests := []struct {
		in, want string
		err      error
	}{
		{" Player.One@Example.TEST ", "player.one@example.test", nil},
		{"player+tta@example.test", "player+tta@example.test", nil},
		{"", "", ErrBadAddress},
		{"not an address", "", ErrBadAddress},
		{"Player One <player@example.test>", "", ErrBadAddress},
		{"player@one@example.test", "", ErrBadAddress},
		{strings.Repeat("a", 250) + "@example.test", "", ErrBadAddress},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := EmailAddress(tt.in)
			if got != tt.want || !errors.Is(err, tt.err) {
				t.Errorf("EmailAddress(%q) = %q, %v; want %q, %v", tt.in, got, err, tt.want, tt.err)
			}
		})
	}
}

func TestTooManyLinks(t *testing.T) {
	tests := []struct {
		name      string
		mine, all int
		want      bool
	}{
		{"few", linksPerAddress - 1, linksPerDay - 1, false},
		{"the address's limit", linksPerAddress, 0, true},
		{"the day's limit", 0, linksPerDay, true},
	}
	for _, tt := range tests {
		if got := tooManyLinks(tt.mine, tt.all); got != tt.want {
			t.Errorf("%s: tooManyLinks(%d, %d) = %v, want %v", tt.name, tt.mine, tt.all, got, tt.want)
		}
	}
}
