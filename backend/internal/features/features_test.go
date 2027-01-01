package features

import (
	"regexp"
	"testing"
)

// keyFormat is what the feature_settings table takes as a key: a feature with another could never be set.
var keyFormat = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func TestEveryFeatureCanBeSetAndToldApartInAdmin(t *testing.T) {
	seen := map[string]bool{}
	for _, f := range All {
		if !keyFormat.MatchString(f.Key) {
			t.Errorf("feature %q: its key is not lower-case words joined by -", f.Key)
		}
		if seen[f.Key] {
			t.Errorf("feature %q: its key is used twice", f.Key)
		}
		seen[f.Key] = true
		if f.Name == "" || f.About == "" {
			t.Errorf("feature %q: it has no name or description for admin", f.Key)
		}
	}
}
