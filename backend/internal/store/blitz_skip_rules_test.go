// Unit tests of which round a Blitz entrant's skip is for: no database.
package store

import (
	"errors"
	"testing"
)

func TestNextSkipRound(t *testing.T) {
	tests := []struct {
		name                   string
		swissMade, swissRounds int
		last                   int
		kind                   string
		published              bool
		wantNumber             int
		wantDraft              bool
		want                   error
	}{
		{"before round 1", 0, 5, 0, "", true, 1, false, nil},
		{"after a published Swiss round", 2, 5, 2, "swiss", true, 3, false, nil},
		{"a draft Swiss round", 3, 5, 3, "swiss", false, 3, true, nil},
		{"every Swiss round made", 5, 5, 5, "swiss", true, 0, false, ErrBlitzSkipNotSwiss},
		{"a draft knockout round", 5, 5, 6, "knockout", false, 0, false, ErrBlitzSkipNotSwiss},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			number, draft, err := nextSkipRound(tt.swissMade, tt.swissRounds, tt.last, tt.kind, tt.published)
			if number != tt.wantNumber || draft != tt.wantDraft || !errors.Is(err, tt.want) {
				t.Errorf("nextSkipRound = %d, draft %v, %v; want %d, draft %v, %v", number, draft, err, tt.wantNumber, tt.wantDraft, tt.want)
			}
		})
	}
}

func TestSkipRefusal(t *testing.T) {
	for status, want := range map[string]error{"active": nil, "dropped": ErrBlitzEntrantDropped} {
		if err := skipRefusal(status); !errors.Is(err, want) {
			t.Errorf("skipRefusal(%s) = %v, want %v", status, err, want)
		}
	}
}

func TestUnskipRefusal(t *testing.T) {
	if err := unskipRefusal(false); !errors.Is(err, ErrNoBlitzEntrant) {
		t.Errorf("an unknown entrant = %v, want ErrNoBlitzEntrant", err)
	}
	if err := unskipRefusal(true); !errors.Is(err, ErrBlitzNotSkipping) {
		t.Errorf("an entrant not skipping = %v, want ErrBlitzNotSkipping", err)
	}
}

func TestGroupSkips(t *testing.T) {
	got := groupSkips([]entrySkip{{id: 1, number: 2}, {id: 2, number: 2}, {id: 1, number: 3}})
	if len(got) != 2 || len(got[1]) != 2 || got[1][1] != 3 || len(got[2]) != 1 {
		t.Errorf("groupSkips = %v, want entrant 1 skipping 2 and 3, entrant 2 skipping 2", got)
	}
}
