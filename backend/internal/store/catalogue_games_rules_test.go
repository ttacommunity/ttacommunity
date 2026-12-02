// Unit tests of the games page's paging, seat order and natural sort: no database.
package store

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestByPlace(t *testing.T) {
	timedOut := "timed_out"
	got := byPlace([]string{"ann", "bob", "cat"}, []float64{0, 120, 90}, []int16{3, 1, 2}, []*string{&timedOut, nil, nil})
	want := []GameSeat{{Name: "bob", Score: 120}, {Name: "cat", Score: 90}, {Name: "ann", Outcome: "timed_out"}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("seats, best place first, an outcome only where known (-want +got):\n%s", diff)
	}
	if got := byPlace([]string{"ann", "bob"}, []float64{1, 2}, []int16{1, 1}, nil); got[0].Name != "ann" || got[1].Outcome != "" {
		t.Errorf("a shared place without outcomes = %+v, want the order read kept", got)
	}
}

func TestNaturally(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"Bronze 2", "Bronze 10", -1},
		{"Bronze 10", "Bronze 2", 1},
		{"Bronze 1", "Bronze 1", 0},
		{"Bronze", "Silver", -1},
		{"Group 1", "Group 1b", -1},
	}
	for _, tt := range tests {
		if got := naturally(tt.a, tt.b); got != tt.want {
			t.Errorf("naturally(%q, %q) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestSeatNamesOf(t *testing.T) {
	games := []CatalogueGame{{Seats: []GameSeat{{Name: "ann"}, {Name: "bob"}}}, {Seats: []GameSeat{{Name: "cat"}}}}
	names := seatNamesOf(games)
	if len(names) != 3 {
		t.Fatalf("names = %d, want every seat's", len(names))
	}
	*names[2] = "Deleted player"
	if games[1].Seats[0].Name != "Deleted player" {
		t.Error("masking a name left its seat unchanged, want each name to point at its seat")
	}
}
