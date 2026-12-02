// Unit tests of the checks on a member's details and of the refusals the database's answers mean: no database.
package store

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestValidMember(t *testing.T) {
	long := func(n int) string { return strings.Repeat("x", n) }
	tests := []struct {
		name string
		m    Member
		want bool
	}{
		{"a member", Member{Name: "Ann", Zone: "UTC"}, true},
		{"every detail", Member{Name: "Ann", DiscordName: "ann#1", Email: "ann@example.test", Country: "nz", Zone: "Pacific/Auckland"}, true},
		{"no name", Member{Name: " ", Zone: "UTC"}, false},
		{"a long name", Member{Name: long(101), Zone: "UTC"}, false},
		{"a long Discord name", Member{Name: "Ann", DiscordName: long(101), Zone: "UTC"}, false},
		{"a long email", Member{Name: "Ann", Email: long(255), Zone: "UTC"}, false},
		{"a country that is not a code", Member{Name: "Ann", Country: "Germany", Zone: "UTC"}, false},
		{"a code that is no country", Member{Name: "Ann", Country: "ZZ", Zone: "UTC"}, false},
		{"no zone", Member{Name: "Ann"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := tt.m
			if got := validMember(&m); got != tt.want {
				t.Errorf("validMember = %v, want %v", got, tt.want)
			}
		})
	}
	m := Member{Name: " Ann ", Country: " nz ", Zone: " UTC "}
	if validMember(&m); m.Name != "Ann" || m.Country != "NZ" || m.Zone != "UTC" {
		t.Errorf("tidied = %+v, want each field trimmed and the country in capitals", m)
	}
}

func TestMemberChangeProbe(t *testing.T) {
	probe, ok := memberChangeProbe(MemberChange{Name: ptr(" Bob "), Country: ptr("de")})
	if !ok || probe.Name != "Bob" || probe.Country != "DE" {
		t.Errorf("memberChangeProbe = %+v, %v; want the given fields tidied and valid", probe, ok)
	}
	if _, ok := memberChangeProbe(MemberChange{Zone: ptr(" ")}); ok {
		t.Error("an empty zone passes, want it refused")
	}
	if _, ok := memberChangeProbe(MemberChange{}); !ok {
		t.Error("a change of nothing is refused, want it allowed")
	}
}

func TestCheckBanReason(t *testing.T) {
	if got, err := checkBanReason(" Cheating "); err != nil || got != "Cheating" {
		t.Errorf("checkBanReason = %q, %v; want it trimmed", got, err)
	}
	for _, bad := range []string{" ", strings.Repeat("x", 1001)} {
		if _, err := checkBanReason(bad); !errors.Is(err, ErrBadMember) {
			t.Errorf("checkBanReason(%d characters) = %v, want ErrBadMember", len(bad), err)
		}
	}
}

func TestRemoveMemberRefusal(t *testing.T) {
	signedIn := &pgconn.PgError{Code: "23503", ConstraintName: "accounts_member_id_fkey"}
	inUse := &pgconn.PgError{Code: "23503", ConstraintName: "blitz_entries_member_id_fkey"}
	if err := removeMemberRefusal(fmt.Errorf("x: %w", signedIn)); !errors.Is(err, ErrMemberSignedIn) {
		t.Errorf("a member with a sign-in = %v, want ErrMemberSignedIn", err)
	}
	if err := removeMemberRefusal(inUse); !errors.Is(err, ErrMemberInUse) {
		t.Errorf("a member in use = %v, want ErrMemberInUse", err)
	}
	other := errors.New("down")
	if err := removeMemberRefusal(other); err != other {
		t.Errorf("another error = %v, want it as it was", err)
	}
}
