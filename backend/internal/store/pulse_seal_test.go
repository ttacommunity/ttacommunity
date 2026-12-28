package store

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestPulseSealTimes(t *testing.T) {
	at := func(s string) time.Time {
		got, err := time.Parse(time.DateOnly, s)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	cases := []struct {
		name               string
		asOf, start, end   time.Time
		sealLeadDays       int
		wantAsOf, wantSeal time.Time
	}{
		{"during a long season, the ratings seal two weeks before its end", at("2031-02-01"), at("2031-01-01"), at("2031-04-01"), 14, at("2031-02-01"), at("2031-03-18")},
		{"after a season's end it is rated as of the end", at("2031-05-01"), at("2031-01-01"), at("2031-04-01"), 14, at("2031-04-01"), at("2031-03-18")},
		{"a short season with default 14-day cutoff seals at its end", at("2031-01-03"), at("2031-01-01"), at("2031-01-10"), 14, at("2031-01-03"), at("2031-01-10")},
		{"an 8-day season with 2-day cutoff seals two days before its end", at("2031-01-03"), at("2031-01-01"), at("2031-01-09"), 2, at("2031-01-03"), at("2031-01-07")},
		{"a long season with 0-day cutoff seals at its end", at("2031-02-01"), at("2031-01-01"), at("2031-04-01"), 0, at("2031-02-01"), at("2031-04-01")},
		{"with no time to rate as of, nothing seals", time.Time{}, at("2031-01-01"), at("2031-04-01"), 14, time.Time{}, time.Time{}},
		{"a season with no end never seals", at("2031-02-01"), at("2031-01-01"), time.Time{}, 14, at("2031-02-01"), time.Time{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			asOf, seal := pulseSealTimes(c.asOf, c.start, c.end, c.sealLeadDays)
			if !asOf.Equal(c.wantAsOf) || !seal.Equal(c.wantSeal) {
				t.Errorf("pulseSealTimes = %v, %v, want %v, %v", asOf, seal, c.wantAsOf, c.wantSeal)
			}
		})
	}
}

func TestPulseSeasonClosingRefusalErrors(t *testing.T) {
	cases := []struct {
		code string
		want string
	}{
		{"season-closing", "final 2 weeks"},
		{"season-closing:14", "final 2 weeks"},
		{"season-closing:2", "final 2 days"},
		{"season-closing:1", "final day"},
	}
	for _, c := range cases {
		t.Run(c.code, func(t *testing.T) {
			err := pulseRefusalError(c.code)
			if !errors.Is(err, ErrPulseSeasonClosing) {
				t.Fatalf("pulseRefusalError(%q) = %v, want ErrPulseSeasonClosing", c.code, err)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("pulseRefusalError(%q) message = %q, want substring %q", c.code, err.Error(), c.want)
			}
		})
	}
}
