// Unit tests of the titles admin may set: no database.
package store

import (
	"errors"
	"testing"
)

func TestCheckTitle(t *testing.T) {
	tests := []struct {
		name string
		o    TitleOverride
		want error
	}{
		{"a title the engine gives", TitleOverride{Title: "GM", Reason: "r"}, nil},
		{"no title", TitleOverride{Title: "", Reason: "taken away"}, nil},
		{"the World Champion's title", TitleOverride{Title: "WC", Reason: "r"}, ErrBadTitle},
		{"a title the engine does not give", TitleOverride{Title: "Legend", Reason: "r"}, ErrBadTitle},
		{"no reason", TitleOverride{Title: "GM", Reason: "  "}, ErrBadTitle},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := checkTitle(tt.o); !errors.Is(err, tt.want) {
				t.Errorf("checkTitle(%+v) = %v, want %v", tt.o, err, tt.want)
			}
		})
	}
	if got, _ := checkTitle(TitleOverride{Title: "GM", Reason: " Ruled "}); got.Reason != "Ruled" {
		t.Errorf("reason = %q, want it trimmed", got.Reason)
	}
}
