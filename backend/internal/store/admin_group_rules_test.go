// Unit tests of a new group's slug and checks, and of a badge's label: no database.
package store

import (
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestGroupSlug(t *testing.T) {
	for name, want := range map[string]string{
		"The Big Leagues": "the_big_leagues", "  The big leagues! ": "the_big_leagues", "Quick & Dirty 2": "quick_dirty_2",
		"2024!": "", " ": "", "Ünïcode Cup": "n_code_cup",
	} {
		if got := groupSlug(name); got != want {
			t.Errorf("groupSlug(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestCheckNewGroup(t *testing.T) {
	tests := []struct {
		name string
		g    Group
		want error
	}{
		{"a league group", Group{Name: "Leagues", Kind: "league"}, nil},
		{"a series", Group{Name: "Quick and Dirty", Kind: "series"}, nil},
		{"no name", Group{Name: " ", Kind: "cup"}, ErrBadGroup},
		{"a name with no letters", Group{Name: "2024!", Kind: "cup"}, ErrBadGroup},
		{"a long description", Group{Name: "Cups", Kind: "cup", Description: strings.Repeat("x", 2001)}, ErrBadGroup},
		{"no such kind", Group{Name: "Cups", Kind: "bowl"}, ErrBadKind},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, _, err := checkNewGroup(tt.g); !errors.Is(err, tt.want) {
				t.Errorf("checkNewGroup = %v, want %v", err, tt.want)
			}
		})
	}
	g, base, _ := checkNewGroup(Group{Name: " Cups ", Kind: "cup", Description: " Knockouts. "})
	if g.Name != "Cups" || g.Description != "Knockouts." || base != "cups" {
		t.Errorf("checked = %+v, slug %q; want the name and description trimmed, slug cups", g, base)
	}
}

func TestFreeSlug(t *testing.T) {
	tests := []struct {
		taken []string
		want  string
	}{
		{nil, "cups"},
		{[]string{"cups"}, "cups_2"},
		{[]string{"cups", "cups_2", "cups_4"}, "cups_3"},
		{[]string{"cups_2"}, "cups"},
	}
	for _, tt := range tests {
		if got := freeSlug("cups", tt.taken); got != tt.want {
			t.Errorf("freeSlug(cups, taken %q) = %q, want %q", tt.taken, got, tt.want)
		}
	}
}

func TestParentRefusal(t *testing.T) {
	for constraint, want := range map[string]error{"series_no_cycle": ErrGroupCycle, "series_parent_group": ErrNotAGroup} {
		if err := parentRefusal(&pgconn.PgError{ConstraintName: constraint}); !errors.Is(err, want) {
			t.Errorf("a refusal by %s = %v, want %v", constraint, err, want)
		}
	}
	other := &pgconn.PgError{ConstraintName: "series_slug_key"}
	if err := parentRefusal(other); err != other {
		t.Errorf("another refusal = %v, want it as it was", err)
	}
}

func TestCleanBadge(t *testing.T) {
	if got, err := cleanBadge(Badge{Label: " Organiser ", Description: " Runs cups "}); err != nil || got.Label != "Organiser" || got.Description != "Runs cups" {
		t.Errorf("cleanBadge = %+v, %v; want label and description trimmed", got, err)
	}
	for _, label := range []string{" ", "Seventeen letters", strings.Repeat("é", 17)} {
		if _, err := cleanBadge(Badge{Label: label}); !errors.Is(err, ErrBadBadge) {
			t.Errorf("cleanBadge(%q) = %v, want ErrBadBadge", label, err)
		}
	}
	if _, err := cleanBadge(Badge{Label: strings.Repeat("é", 16)}); err != nil {
		t.Errorf("a 16-character label = %v, want nil", err)
	}
}

func TestLabelTaken(t *testing.T) {
	if err := labelTaken(&pgconn.PgError{Code: "23505"}); !errors.Is(err, ErrBadgeExists) {
		t.Errorf("a label taken = %v, want ErrBadgeExists", err)
	}
	if err := labelTaken(nil); err != nil {
		t.Errorf("labelTaken(nil) = %v, want nil", err)
	}
}
