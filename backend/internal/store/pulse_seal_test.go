package store

import (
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
		wantAsOf, wantSeal time.Time
	}{
		{"during a long season, the ratings seal two weeks before its end", at("2031-02-01"), at("2031-01-01"), at("2031-04-01"), at("2031-02-01"), at("2031-03-18")},
		{"after a season's end it is rated as of the end", at("2031-05-01"), at("2031-01-01"), at("2031-04-01"), at("2031-04-01"), at("2031-03-18")},
		{"a season of two weeks or less seals at its end", at("2031-01-03"), at("2031-01-01"), at("2031-01-10"), at("2031-01-03"), at("2031-01-10")},
		{"with no time to rate as of, nothing seals", time.Time{}, at("2031-01-01"), at("2031-04-01"), time.Time{}, time.Time{}},
		{"a season with no end never seals", at("2031-02-01"), at("2031-01-01"), time.Time{}, at("2031-02-01"), time.Time{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			asOf, seal := pulseSealTimes(c.asOf, c.start, c.end)
			if !asOf.Equal(c.wantAsOf) || !seal.Equal(c.wantSeal) {
				t.Errorf("pulseSealTimes = %v, %v, want %v, %v", asOf, seal, c.wantAsOf, c.wantSeal)
			}
		})
	}
}
