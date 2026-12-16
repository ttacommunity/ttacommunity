package main

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"ttacommunity/backend/internal/cge"
	"ttacommunity/backend/internal/store"
)

func TestTheCGEDeletedSummarySaysWhetherItWrote(t *testing.T) {
	tests := []struct {
		name  string
		apply bool
		want  string
	}{
		{"a dry run", false, "nothing is written without -apply"},
		{"with -apply", true, "anonymised\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			writeCGEDeleted(&out, *at(5), 3, 4, store.CGEAnonymised{Known: 2, Players: 2}, tt.apply)
			if !strings.Contains(out.String(), tt.want) || !strings.Contains(out.String(), "CGE lists 3 players") || !strings.Contains(out.String(), "hold 4 more deleted accounts") {
				t.Errorf("the summary lacks %q, how many CGE listed or how many more the tournaments held:\n%s", tt.want, out.String())
			}
		})
	}
}

func TestDeletedIDsAreThoseCGEListedAndThoseSeenEachOnce(t *testing.T) {
	listed := []cge.Deleted{{ID: "id-listed"}, {ID: "id-both"}}
	got := deletedIDs(listed, []string{"id-both", "id-seen"})
	if want := []string{"id-listed", "id-both", "id-seen"}; !slices.Equal(got, want) {
		t.Errorf("deletedIDs = %v, want %v", got, want)
	}
}
