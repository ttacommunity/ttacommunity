package main

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"ttacommunity/backend/internal/store"
)

func TestDeletedSince(t *testing.T) {
	now := time.Date(2031, 3, 31, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name        string
		since, want time.Time
	}{
		{"no time: as far back as CGE lists deletions", time.Time{}, time.Date(2030, 12, 31, 0, 0, 0, 0, time.UTC)},
		{"a time: that time", *at(5), *at(5)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := deletedSince(tt.since, now); !got.Equal(tt.want) {
				t.Errorf("deletedSince(%v) on %v = %v, want %v", tt.since, now, got, tt.want)
			}
		})
	}
}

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
