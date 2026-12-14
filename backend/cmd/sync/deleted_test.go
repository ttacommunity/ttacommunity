package main

import (
	"bytes"
	"strings"
	"testing"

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
			writeCGEDeleted(&out, *at(5), 3, store.CGEAnonymised{Known: 2, Players: 2}, tt.apply)
			if !strings.Contains(out.String(), tt.want) || !strings.Contains(out.String(), "CGE lists 3 players") {
				t.Errorf("the summary lacks %q or how many CGE listed:\n%s", tt.want, out.String())
			}
		})
	}
}
