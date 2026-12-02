// Unit tests of the ratings readers' choices about what they were asked and read: no database.
package store

import (
	"errors"
	"testing"
)

func TestTitleAndPeak(t *testing.T) {
	gm, reason, wc, year, count := "GM", "Rated 2400", "WC", 2023, 2
	title, peak := titleAndPeak(&gm, &count, &reason, &wc, &year)
	if title == nil || title.Code != "GM" || title.Count != 2 || title.Reason != "Rated 2400" || peak == nil || peak.Code != "WC" || *peak.Year != 2023 {
		t.Errorf("titleAndPeak = %+v, %+v; want the GM title twice and the WC peak of 2023", title, peak)
	}
	if title, peak := titleAndPeak(nil, nil, nil, nil, nil); title != nil || peak != nil {
		t.Errorf("titleAndPeak(nothing) = %+v, %+v; want none", title, peak)
	}
}

func TestRankingOrDefault(t *testing.T) {
	for given, want := range map[string]string{"": "community", "superblitz": "superblitz"} {
		if got := rankingOrDefault([]string{given}); got != want {
			t.Errorf("rankingOrDefault(%q) = %q, want %q", given, got, want)
		}
	}
	if got := rankingOrDefault(nil); got != "community" {
		t.Errorf("rankingOrDefault(none) = %q, want community", got)
	}
}

func TestCheckWindow(t *testing.T) {
	for _, w := range DeltaWindows {
		if err := checkWindow(w); err != nil {
			t.Errorf("checkWindow(%s) = %v, want nil", w, err)
		}
	}
	if err := checkWindow("decade"); !errors.Is(err, ErrBadWindow) {
		t.Errorf("checkWindow(decade) = %v, want ErrBadWindow", err)
	}
}
