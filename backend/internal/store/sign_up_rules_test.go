// Unit tests of when sign-ups may open, and of what the database's sign-up answers mean: no database.
package store

import (
	"errors"
	"testing"
	"time"
)

func TestSignUpsRefusal(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	past, later := now, now.Add(time.Hour)
	open := func(closes *time.Time) SignUps { return SignUps{Open: true, ClosesAt: closes} }
	tests := []struct {
		name                  string
		blitz, shown, started bool
		s                     SignUps
		want                  error
	}{
		{"opening", true, true, false, open(&later), nil},
		{"opening with no closing time", true, true, false, open(nil), nil},
		{"not a Blitz edition", false, true, false, open(nil), ErrSignUpsNotOffered},
		{"closing a tournament that is not Blitz", false, true, false, SignUps{}, ErrSignUpsNotOffered},
		{"hidden", true, false, false, open(nil), ErrSignUpsHidden},
		{"round 1 paired", true, true, true, open(nil), ErrSignUpsStarted},
		{"a closing time not after now", true, true, false, open(&past), ErrBadSignUps},
		{"closing, hidden and started", true, false, true, SignUps{ClosesAt: &past}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := signUpsRefusal(tt.blitz, tt.shown, tt.started, tt.s, now); !errors.Is(err, tt.want) {
				t.Errorf("signUpsRefusal = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestSignUpError(t *testing.T) {
	for refusal, want := range map[string]error{
		"signed-out": ErrNoSession, "banned": ErrMemberBanned, "no-edition": ErrNoBlitzEdition,
		"closed": ErrSignUpsClosed, "name-needed": ErrSignUpNameNeeded, "no-cge": ErrNoCGESignIn, "paired": ErrWithdrawPaired, "pending": nil, "entered": nil, "waiting": nil,
		"withdrawn": nil,
	} {
		if err := signUpError(refusal); !errors.Is(err, want) {
			t.Errorf("signUpError(%s) = %v, want %v", refusal, err, want)
		}
	}
	if err := signUpError("something new"); err == nil {
		t.Errorf("signUpError(something new) = nil, want an error")
	}
}

func TestLimitRefusal(t *testing.T) {
	tests := []struct {
		name    string
		limit   *int
		entered int
		want    error
	}{
		{"no limit", nil, 40, nil},
		{"at the players entered", new(8), 8, nil},
		{"above them", new(32), 8, nil},
		{"below them", new(7), 8, ErrSignUpsLimitBelow},
		{"one player", new(1), 0, ErrBadSignUpsLimit},
		{"over a thousand", new(1001), 0, ErrBadSignUpsLimit},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := limitRefusal(tt.limit, tt.entered); !errors.Is(err, tt.want) {
				t.Errorf("limitRefusal = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestSwapRefusal(t *testing.T) {
	tests := []struct {
		name                 string
		waiting, cge, banned bool
		want                 error
	}{
		{"waiting, with a CGE sign-in", true, true, false, nil},
		{"not on the waiting list", false, true, false, ErrNotWaiting},
		{"without a CGE sign-in", true, false, false, ErrNoCGESignIn},
		{"banned", true, true, true, ErrMemberBanned},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := swapRefusal(tt.waiting, tt.cge, tt.banned); !errors.Is(err, tt.want) {
				t.Errorf("swapRefusal = %v, want %v", err, tt.want)
			}
		})
	}
}
