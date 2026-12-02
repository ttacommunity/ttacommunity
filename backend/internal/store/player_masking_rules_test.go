// Unit tests of how hidden players' names are masked: no database.
package store

import (
	"slices"
	"testing"
)

func TestDistinctNames(t *testing.T) {
	ann, bob, ann2 := "ann", "bob", "ann"
	if got := distinctNames([]*string{&ann, &bob, &ann2}); !slices.Equal(got, []string{"ann", "bob"}) {
		t.Errorf("distinctNames = %q, want each once, in order", got)
	}
}

func TestMask(t *testing.T) {
	ann, bob, ann2 := "ann", "bob", "ann"
	mask([]*string{&ann, &bob, &ann2}, map[string]bool{"ann": true})
	if ann != DeletedPlayer || ann2 != DeletedPlayer || bob != "bob" {
		t.Errorf("masked = %q, %q, %q; want each of ann's seats hidden and bob kept", ann, bob, ann2)
	}
}

func TestNameSet(t *testing.T) {
	if nameSet(nil) != nil {
		t.Error("nameSet(none) is a set, want nil")
	}
	if got := nameSet([]string{"ann", "bob"}); len(got) != 2 || !got["ann"] || !got["bob"] {
		t.Errorf("nameSet = %v, want ann and bob", got)
	}
}
