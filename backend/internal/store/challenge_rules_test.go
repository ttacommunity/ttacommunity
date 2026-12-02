// Unit tests of the challenges' rules about what was read or given: no database.
package store

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"ttacommunity/backend/internal/challenges"
)

func TestCheckChallengeEntryChange(t *testing.T) {
	yes, no := true, false
	tests := []struct {
		name string
		c    ChallengeEntryChange
		want error
	}{
		{name: "a domination", c: ChallengeEntryChange{Domination: new(120)}},
		{name: "the lowest domination", c: ChallengeEntryChange{Domination: new(challenges.MinDomination)}},
		{name: "below the lowest", c: ChallengeEntryChange{Domination: new(challenges.MinDomination - 1)}, want: ErrBadChallengeEntry},
		{name: "above the highest", c: ChallengeEntryChange{Domination: new(challenges.MaxDomination + 1)}, want: ErrBadChallengeEntry},
		{name: "hidden with a reason", c: ChallengeEntryChange{Hidden: &yes, HiddenReason: ptr("A duplicate")}},
		{name: "hidden without a reason", c: ChallengeEntryChange{Hidden: &yes}, want: ErrBadChallengeEntry},
		{name: "hidden with a blank reason", c: ChallengeEntryChange{Hidden: &yes, HiddenReason: ptr(" ")}, want: ErrBadChallengeEntry},
		{name: "shown again without one", c: ChallengeEntryChange{Hidden: &no}},
		{name: "a reason too long", c: ChallengeEntryChange{HiddenReason: ptr(strings.Repeat("x", 501))}, want: ErrBadChallengeEntry},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := checkChallengeEntryChange(tt.c); !errors.Is(err, tt.want) {
				t.Errorf("checkChallengeEntryChange = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestCleanMergeNames(t *testing.T) {
	from, to, err := cleanMergeNames(" old name ", "  New   Name ")
	if err != nil || from != "old name" || to != "New Name" {
		t.Errorf("cleanMergeNames = %q, %q, %v; want the old name trimmed, the new one's spaces made single", from, to, err)
	}
	for _, c := range [][2]string{{" ", "Ann"}, {"ann", " "}, {"ann", strings.Repeat("x", 101)}} {
		if _, _, err := cleanMergeNames(c[0], c[1]); !errors.Is(err, ErrBadChallengeEntry) {
			t.Errorf("cleanMergeNames(%q, %d characters) = %v, want ErrBadChallengeEntry", c[0], len(c[1]), err)
		}
	}
}

func TestKnownEntries(t *testing.T) {
	entries := []challenges.ImportedEntry{{OldID: 1, Challenge: "1ai", Name: "ann"}, {OldID: 2, Challenge: "zz", Name: "bob"}, {OldID: 3, Challenge: "2ai", Name: "cy"}}
	cols, refused := knownEntries(entries, []string{"1ai", "2ai"})
	if !slices.Equal(cols.oldID, []int64{1, 3}) || !slices.Equal(cols.name, []string{"ann", "cy"}) {
		t.Errorf("kept = %v %q, want entries 1 and 3", cols.oldID, cols.name)
	}
	if len(refused) != 1 || refused[0].OldID != 2 || refused[0].Reason != `no challenge "zz"` {
		t.Errorf("refused = %+v, want entry 2 for its unknown challenge", refused)
	}
}

func TestKeptAndAdded(t *testing.T) {
	kept, added := keptAndAdded([]challenges.Challenge{{ID: "1ai"}, {ID: "2ai"}, {ID: "3ai"}}, []string{"2ai", "old"})
	if kept != 1 || added != 2 {
		t.Errorf("keptAndAdded = %d kept, %d added; want 1 and 2", kept, added)
	}
}

func TestGroupWeeks(t *testing.T) {
	winner, runner := "winner", "runner_up"
	weeks := groupWeeks([]weekRow{
		{week: challenges.Week{Number: 1, Challenge: "1ai"}, place: &winner, name: ptr("ann"), domination: new(90)},
		{week: challenges.Week{Number: 1, Challenge: "1ai"}, place: &runner, name: ptr("bob"), domination: new(70)},
		{week: challenges.Week{Number: 2, Challenge: "2ai"}},
	})
	if len(weeks) != 2 || len(weeks[0].Winners) != 1 || weeks[0].Winners[0].Name != "ann" || weeks[0].RunnersUp[0].Domination != 70 || len(weeks[1].Winners) != 0 {
		t.Errorf("groupWeeks = %+v, want week 1 with ann first and bob second, week 2 with no placings", weeks)
	}
}
