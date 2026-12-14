package main

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestSinces(t *testing.T) {
	tests := []struct {
		name                  string
		last, asked           time.Time
		all                   bool
		wantSince, wantPlayed time.Time
	}{
		{"no sync yet: every tournament and every stage", time.Time{}, time.Time{}, false, time.Time{}, time.Time{}},
		{"after a sync: what changed since it started", *at(5), time.Time{}, false, *at(5), *at(5)},
		{"the daily sync: every tournament, the stages not finished before the last sync", *at(5), time.Time{}, true, time.Time{}, *at(5)},
		{"a time asked for stands in for the last sync", *at(5), *at(2), false, *at(2), *at(2)},
		{"a time asked for, every tournament", *at(5), *at(2), true, time.Time{}, *at(2)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			since, played := sinces(tt.last, tt.asked, tt.all)
			if !since.Equal(tt.wantSince) || !played.Equal(tt.wantPlayed) {
				t.Errorf("sinces(%v, %v, %v) = %v, %v; want %v, %v", tt.last, tt.asked, tt.all, since, played, tt.wantSince, tt.wantPlayed)
			}
		})
	}
}

func TestRunRefusesABadCommandLineOrMissingSettings(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		want     int
		wantSays string
	}{
		{"an unknown flag", []string{"-publish"}, 2, "flag provided but not defined"},
		{"a since that is no time", []string{"-since", "yesterday"}, 2, "neither a day"},
		{"an argument", []string{"now"}, 2, `unexpected argument "now"`},
		{"keeping fewer than no runs", []string{"-keep", "-1"}, 2, "-keep is below 0"},
		{"no database or CGE application set", nil, 1, "are not all set"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, k := range []string{"RATINGS_DATABASE_URL", "CGE_CLIENT_ID", "CGE_CLIENT_SECRET"} {
				t.Setenv(k, "")
			}
			var out, errs bytes.Buffer
			if got := run(tt.args, &out, &errs); got != tt.want || !strings.Contains(errs.String(), tt.wantSays) {
				t.Errorf("run(%v) = %d saying %q, want %d saying %q", tt.args, got, errs.String(), tt.want, tt.wantSays)
			}
		})
	}
}
