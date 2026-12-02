// Unit tests of when a feed's failing and recovery are told: no database.
package store

import "testing"

func TestFeedNotices(t *testing.T) {
	for failures, want := range map[int][2]bool{
		0: {false, false}, FeedFailuresNotified - 1: {false, false}, FeedFailuresNotified: {true, true}, FeedFailuresNotified + 1: {false, true},
	} {
		if got := [2]bool{failingTold(failures), recoveryTold(failures)}; got != want {
			t.Errorf("after %d failures: failing told, recovery told = %v, want %v", failures, got, want)
		}
	}
}
