// Unit tests of what publishing a run queues: no database.
package store

import (
	"slices"
	"testing"
)

func TestPublishNotices(t *testing.T) {
	before := int64(7)
	tests := []struct {
		name                 string
		published, community bool
		before               *int64
		want                 []string
	}{
		{"a community run after another", true, true, &before, []string{"ratings_run", "ratings_top10"}},
		{"the first community run", true, true, nil, []string{"ratings_run"}},
		{"another ranking's run", true, false, &before, nil},
		{"a run published before", false, true, &before, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := publishNotices(tt.published, tt.community, tt.before); !slices.Equal(got, tt.want) {
				t.Errorf("publishNotices = %q, want %q", got, tt.want)
			}
		})
	}
}
