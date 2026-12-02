// Unit tests of the decisions about players' sign-ins, sessions and details: no database.
package store

import (
	"errors"
	"testing"
	"time"
)

func TestContactEmail(t *testing.T) {
	tests := []struct {
		name string
		id   Identity
		want string
	}{
		{"Microsoft's, trimmed and lower-cased", Identity{Provider: "microsoft", Email: " Ann@Example.TEST "}, "ann@example.test"},
		{"Google's", Identity{Provider: "google", Email: "ann@example.test"}, "ann@example.test"},
		{"Discord's is never kept", Identity{Provider: "discord", Email: "ann@example.test"}, ""},
		{"an email link's is never kept", Identity{Provider: "email", Email: "ann@example.test"}, ""},
		{"no at sign", Identity{Provider: "google", Email: "ann.example.test"}, ""},
		{"two at signs", Identity{Provider: "google", Email: "a@b@example.test"}, ""},
		{"a space inside", Identity{Provider: "google", Email: "a nn@example.test"}, ""},
		{"nothing before the at sign", Identity{Provider: "google", Email: "@example.test"}, ""},
		{"nothing after it", Identity{Provider: "google", Email: "ann@"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := contactEmail(tt.id); got != tt.want {
				t.Errorf("contactEmail(%s, %q) = %q, want %q", tt.id.Provider, tt.id.Email, got, tt.want)
			}
		})
	}
}

func TestLoginRefusal(t *testing.T) {
	mine, other := int64(5), int64(6)
	tests := []struct {
		name    string
		owner   *int64
		hasKind bool
		want    error
	}{
		{name: "a new way in", owner: nil},
		{name: "one this account holds already", owner: &mine},
		{name: "one another account holds", owner: &other, want: ErrLoginTaken},
		{name: "a second of a kind", owner: nil, hasKind: true, want: ErrHasLoginOfKind},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := loginRefusal(tt.owner, mine, tt.hasKind); !errors.Is(err, tt.want) {
				t.Errorf("loginRefusal = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestRemoveLoginResult(t *testing.T) {
	tests := []struct {
		got  string
		want error
	}{
		{"removed", nil},
		{"signed-out", ErrNoSession},
		{"none", ErrNoLogin},
		{"last", ErrLastLogin},
	}
	for _, tt := range tests {
		if err := removeLoginResult(tt.got); !errors.Is(err, tt.want) {
			t.Errorf("removeLoginResult(%q) = %v, want %v", tt.got, err, tt.want)
		}
	}
	if err := removeLoginResult("odd"); err == nil {
		t.Error("removeLoginResult(an answer the database never gives) = nil, want an error")
	}
}

func TestSessionState(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name            string
		expires         time.Time
		live, wantRenew bool
	}{
		{"just made", now.Add(SessionLife), true, false},
		{"due for renewal", now.Add(SessionLife - sessionRenewal - time.Minute), true, true},
		{"not yet due", now.Add(SessionLife - sessionRenewal + time.Minute), true, false},
		{"ending now", now, false, false},
		{"ended", now.Add(-time.Minute), false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			live, renew := sessionState(tt.expires, now)
			if live != tt.live || renew != tt.wantRenew {
				t.Errorf("sessionState(expires %v) = live %v, renew %v; want %v, %v", tt.expires.Sub(now), live, renew, tt.live, tt.wantRenew)
			}
		})
	}
}

func TestCheckLinkName(t *testing.T) {
	if got, err := checkLinkName("  Ann  "); err != nil || got != "Ann" {
		t.Errorf("checkLinkName = %q, %v; want Ann trimmed", got, err)
	}
	for _, bad := range []string{" ", string(make([]rune, 101))} {
		if _, err := checkLinkName(bad); !errors.Is(err, ErrBadLinkName) {
			t.Errorf("checkLinkName(%d characters) = %v, want ErrBadLinkName", len([]rune(bad)), err)
		}
	}
}

func TestCleanOwnDetails(t *testing.T) {
	tests := []struct {
		name                  string
		country, zone         *string
		wantCountry, wantZone *string
		want                  error
	}{
		{name: "nothing", country: nil, zone: nil},
		{name: "a country in any case, trimmed", country: ptr(" nz "), wantCountry: ptr("NZ")},
		{name: "a country cleared", country: ptr(""), wantCountry: ptr("")},
		{name: "a zone, trimmed", zone: ptr(" Pacific/Auckland "), wantZone: ptr("Pacific/Auckland")},
		{name: "not a country", country: ptr("XX"), want: ErrBadMember},
		{name: "an empty zone", zone: ptr(" "), want: ErrBadMember},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			country, zone, err := cleanOwnDetails(tt.country, tt.zone)
			if !errors.Is(err, tt.want) {
				t.Fatalf("cleanOwnDetails = %v, want %v", err, tt.want)
			}
			if err == nil && (stringOf(country) != stringOf(tt.wantCountry) || stringOf(zone) != stringOf(tt.wantZone) || (country == nil) != (tt.wantCountry == nil)) {
				t.Errorf("cleanOwnDetails = %v, %v; want %v, %v", stringOf(country), stringOf(zone), stringOf(tt.wantCountry), stringOf(tt.wantZone))
			}
		})
	}
}

// stringOf returns what p points to, or "<nil>".
func stringOf(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}
