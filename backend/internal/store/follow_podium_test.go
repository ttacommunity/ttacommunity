package store

import "testing"

func TestTheOrganisersPodiumLeavesItsPlacesToItsPlayers(t *testing.T) {
	rows := []TableRow{{Name: "ann", Place: ptrTo(1), Medal: 1}, {Name: "bob", Place: ptrTo(2), Medal: 2},
		{Name: "cat", Place: ptrTo(3), Medal: 3}, {Name: "dan", Place: ptrTo(3)}, {Name: "eve", Place: ptrTo(5)}}

	followPodium(rows)

	for i, want := range []int{1, 2, 3, 4, 5} {
		if *rows[i].Place != want {
			t.Errorf("%s's place = %d, want %d", rows[i].Name, *rows[i].Place, want)
		}
	}
}
