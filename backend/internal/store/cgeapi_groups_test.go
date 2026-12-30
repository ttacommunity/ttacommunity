package store

import (
	"maps"
	"testing"
)

func TestTellGroupsNeverGuessesWhichGroupOfOursCGEsIs(t *testing.T) {
	const untold = -1
	theirs := func(names ...string) map[int]CGEAPIGroup {
		groups := map[int]CGEAPIGroup{}
		for i, name := range names {
			groups[i+1] = CGEAPIGroup{ID: i + 1, Tournament: 42, Stage: 2, Name: name}
		}
		return groups
	}
	noID := func(id int64, stage int, name string) noIDGroup {
		return noIDGroup{id: id, tournament: 42, stage: stage, name: name}
	}
	tests := []struct {
		name   string
		theirs map[int]CGEAPIGroup
		held   map[int]int64
		linked map[int][]int64
		noID   []noIDGroup
		want   map[int]int64
	}{
		{"the group with the id, though its games sit in another", theirs("Oak"), map[int]int64{1: 7}, map[int][]int64{1: {8}}, []noIDGroup{noID(8, 2, "Oak")}, map[int]int64{1: 7}},
		{"the group its linked games sit in, whatever its name", theirs("Oak"), nil, map[int][]int64{1: {7}}, []noIDGroup{noID(7, 2, "Elm"), noID(8, 2, "Oak")}, map[int]int64{1: 7}},
		{"two of one name, each told by its games", theirs("Oak", "Oak"), nil, map[int][]int64{1: {8}, 2: {7}}, []noIDGroup{noID(7, 2, "Oak"), noID(8, 2, "Oak")}, map[int]int64{1: 8, 2: 7}},
		{"the only group of the stage with its name", theirs("Oak"), nil, nil, []noIDGroup{noID(7, 2, "Oak"), noID(8, 3, "Oak")}, map[int]int64{1: 7}},
		{"two of ours have its name", theirs("Oak"), nil, nil, []noIDGroup{noID(7, 2, "Oak"), noID(8, 2, "Oak")}, map[int]int64{1: untold}},
		{"two of CGE's have the name of ours", theirs("Oak", "Oak"), nil, nil, []noIDGroup{noID(7, 2, "Oak")}, map[int]int64{1: untold, 2: untold}},
		{"its linked games sit in two of ours", theirs("Oak"), nil, map[int][]int64{1: {7, 8}}, []noIDGroup{noID(7, 2, "Elm"), noID(8, 2, "Fir")}, map[int]int64{1: untold}},
		{"two of CGE's share one of ours", theirs("Oak", "Fir"), nil, map[int][]int64{1: {7}, 2: {7}}, []noIDGroup{noID(7, 2, "Elm")}, map[int]int64{1: untold, 2: untold}},
		{"a linked game sits in a group with another id: CGE's is new to us", theirs("Oak"), nil, map[int][]int64{1: {7}}, nil, map[int]int64{1: 0}},
		{"none of ours is like it: new to us", theirs("Oak"), nil, nil, []noIDGroup{noID(7, 2, "Elm")}, map[int]int64{1: 0}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := map[int]int64{}
			for id, g := range tellGroups(tt.theirs, tt.held, tt.linked, tt.noID) {
				got[id] = g.Ours
				if g.Untold {
					got[id] = untold
				}
			}
			if !maps.Equal(got, tt.want) {
				t.Errorf("our group by CGE's id = %v, want %v (0 is new to us, -1 cannot be told)", got, tt.want)
			}
		})
	}
}
