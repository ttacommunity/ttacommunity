// Unit tests of an account's request, refusal and refusal reason, put together from what was read: no database.
package store

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestAccountRequests(t *testing.T) {
	id, name, at := int64(7), "ann", time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	refusedName, reason := "bob", "Not you"
	req, refused := accountRequests(&id, &name, &at, "NZ", "Pacific/Auckland", &refusedName, &reason)
	if req == nil || req.ID != 7 || req.Name != "ann" || req.Country != "NZ" || req.Zone != "Pacific/Auckland" || !req.RequestedAt.Equal(at) {
		t.Errorf("request = %+v, want ann's of 7 with the country and zone given", req)
	}
	if refused == nil || refused.Name != "bob" || refused.Reason != "Not you" {
		t.Errorf("refused = %+v, want bob's with its reason", refused)
	}
	if req, refused := accountRequests(nil, nil, nil, "", "", nil, nil); req != nil || refused != nil {
		t.Errorf("nothing read = %+v, %+v; want neither", req, refused)
	}
}

func TestWithRequestMember(t *testing.T) {
	r := PendingRequest{Name: "ANN"}
	withRequestMember(&r, Member{Name: "Ann", DiscordName: "ann#1", Email: "ann@example.test", Country: "NZ", Zone: "UTC"})
	if r.Member != "Ann" || r.MemberDiscord != "ann#1" || r.MemberEmail != "ann@example.test" || r.MemberCountry != "NZ" || r.MemberZone != "UTC" {
		t.Errorf("request = %+v, want the member's details beside it", r)
	}
}

func TestCheckRefusalReason(t *testing.T) {
	for _, tt := range []struct {
		reason, want string
		err          error
	}{
		{" Ask on Discord ", "Ask on Discord", nil},
		{"", "", nil},
		{strings.Repeat("x", 500), strings.Repeat("x", 500), nil},
		{strings.Repeat("x", 501), "", ErrBadReason},
	} {
		if got, err := checkRefusalReason(tt.reason); got != tt.want || !errors.Is(err, tt.err) {
			t.Errorf("checkRefusalReason(%d characters) = %d characters, %v; want %d, %v", len(tt.reason), len(got), err, len(tt.want), tt.err)
		}
	}
}
