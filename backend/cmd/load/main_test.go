package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ttacommunity/backend/internal/store"
)

func TestWriteInputTablesListsTheStoresInputTables(t *testing.T) {
	var b strings.Builder
	writeInputTables(&b)
	got := strings.Fields(b.String())
	want := slices.Concat(store.ExportTables, store.NotExported, store.SchemaTables)
	if !slices.Equal(got, want) {
		t.Errorf("got = %q, want %q", got, want)
	}
}

func TestRunRefusesAMissingOrWrongCommandLine(t *testing.T) {
	for _, tt := range []struct {
		name string
		args []string
		want int
	}{
		{"no command", nil, 64},
		{"unknown command", []string{"frobnicate"}, 64},
		{"old flag form", []string{"-migrate"}, 64},
		{"argument where none is taken", []string{"migrate", "extra"}, 64},
		{"matches, removed", []string{"matches", "dir"}, 64},
		{"classify, removed", []string{"classify"}, 64},
		{"countries, removed", []string{"countries", "a.csv"}, 64},
		{"facts, removed", []string{"facts", "divisions", "a.csv"}, 64},
		{"export-upstream, removed", []string{"export-upstream", "a.csv"}, 64},
		{"check-standings, removed", []string{"check-standings", "a.csv"}, 64},
		{"add-admin without a name and role", []string{"add-admin", "100000000000000001"}, 64},
		{"cge-extract without a directory", []string{"cge-extract"}, 64},
		{"input-tables with an argument", []string{"input-tables", "x"}, 64},
		{"unknown flag", []string{"migrate", "-nope"}, 2},
		{"help", []string{"migrate", "-h"}, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var stderr strings.Builder
			if got := run(tt.args, &stderr); got != tt.want {
				t.Errorf("run(%q) = %d, want %d", tt.args, got, tt.want)
			}
			if !strings.Contains(stderr.String(), "usage: load") {
				t.Errorf("run(%q) printed no usage:\n%s", tt.args, stderr.String())
			}
		})
	}
}

func TestRunListsEveryCommand(t *testing.T) {
	var stderr strings.Builder
	run(nil, &stderr)
	for _, name := range []string{"migrate", "export", "backup", "backup-to", "backup-config-to", "restore", "add-admin", "cge-extract", "input-tables"} {
		if !strings.Contains(stderr.String(), "load "+name+" ") && !strings.Contains(stderr.String(), "load "+name+"\n") {
			t.Errorf("usage does not list %q:\n%s", name, stderr.String())
		}
	}
}

func TestRunReachesEachCommand(t *testing.T) {
	t.Setenv("RATINGS_DATABASE_URL", "")
	t.Setenv("BACKUP_AGE_RECIPIENT", "")
	missing := filepath.Join(t.TempDir(), "missing")
	for _, tt := range []struct {
		name string
		args []string
		want string
	}{
		{"migrate", []string{"migrate"}, "RATINGS_DATABASE_URL is not set"},
		{"export", []string{"export", missing}, "RATINGS_DATABASE_URL is not set"},
		{"backup", []string{"backup", missing}, "RATINGS_DATABASE_URL is not set"},
		{"backup-to", []string{"backup-to", missing}, "BACKUP_AGE_RECIPIENT is not set"},
		{"backup-config-to", []string{"backup-config-to", missing}, "BACKUP_AGE_RECIPIENT is not set"},
		{"restore", []string{"restore", missing}, "RATINGS_DATABASE_URL is not set"},
		{"add-admin", []string{"add-admin", "-name", "Local admin", "-role", "admin", "100000000000000001"}, "RATINGS_DATABASE_URL is not set"},
		{"cge-extract", []string{"cge-extract", missing}, "missing"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var stderr strings.Builder
			if got := run(tt.args, &stderr); got != 1 {
				t.Errorf("run(%q) = %d, want 1", tt.args, got)
			}
			if got := stderr.String(); !strings.HasPrefix(got, "load: ") || !strings.Contains(got, tt.want) {
				t.Errorf("run(%q) printed %q, want a load error containing %q", tt.args, got, tt.want)
			}
		})
	}
}
