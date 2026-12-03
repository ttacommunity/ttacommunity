// Unit tests of the export's and restore's checks on lists, folders and files: no database.
package store

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestColumnList(t *testing.T) {
	if got := columnList(nil); got != "*" {
		t.Errorf("no columns = %q, want every column", got)
	}
	if got := columnList([]string{"member_id", "tta_name"}); got != `"member_id", "tta_name"` {
		t.Errorf("columns = %q, want them quoted in order", got)
	}
}

func TestBackupTables(t *testing.T) {
	for _, skipped := range NotBackedUp {
		if slices.Contains(BackupTables, skipped) {
			t.Errorf("BackupTables holds %s, which is not backed up", skipped)
		}
	}
	for _, kept := range []string{"players", "accounts", "challenge_entries", "admin_audit"} {
		if !slices.Contains(BackupTables, kept) {
			t.Errorf("BackupTables lacks %s", kept)
		}
	}
	if last := BackupTables[len(BackupTables)-len(challengeTables):]; !slices.Equal(last, challengeTables) {
		t.Errorf("BackupTables ends %q, want the challenge tables last, as the export does", last)
	}
}

func TestCheckManifestTables(t *testing.T) {
	manifest := func(tables []string) Manifest {
		var m Manifest
		for _, tb := range tables {
			m.Tables = append(m.Tables, ExportedTable{Table: tb})
		}
		return m
	}
	if err := checkManifestTables(manifest(ExportTables)); err != nil {
		t.Errorf("an export's tables = %v, want nil", err)
	}
	if err := checkManifestTables(manifest(BackupTables)); err != nil {
		t.Errorf("a backup's tables = %v, want nil", err)
	}
	if err := checkManifestTables(manifest(ExportTables[1:])); err == nil || !strings.Contains(err.Error(), "the manifest names tables") {
		t.Errorf("a table missing = %v, want a refusal naming the tables", err)
	}
}

func TestUnlistedTables(t *testing.T) {
	every := slices.Concat(ExportTables, NotExported, SchemaTables)
	if err := unlistedTables(every); err != nil {
		t.Errorf("exactly the listed tables = %v, want nil", err)
	}
	if err := unlistedTables(every[:len(every)-1]); !errors.Is(err, ErrUnlistedTable) || !strings.Contains(err.Error(), every[len(every)-1]) {
		t.Errorf("a table a migration fills missing = %v, want ErrUnlistedTable naming it", err)
	}
	if err := unlistedTables(append(slices.Clone(every), "new_table")); !errors.Is(err, ErrUnlistedTable) || !strings.Contains(err.Error(), "new_table") {
		t.Errorf("a table no list holds = %v, want ErrUnlistedTable naming it", err)
	}
	if err := unlistedTables(every[1:]); !errors.Is(err, ErrUnlistedTable) || !strings.Contains(err.Error(), every[0]) {
		t.Errorf("a listed table missing = %v, want ErrUnlistedTable naming it", err)
	}
}

func TestCheckEmptyDir(t *testing.T) {
	dir := t.TempDir()
	if err := checkEmptyDir(dir); err != nil {
		t.Errorf("an empty folder = %v, want nil", err)
	}
	if err := checkEmptyDir(filepath.Join(dir, "new")); err != nil {
		t.Errorf("a folder not made yet = %v, want nil", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "x.csv"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := checkEmptyDir(dir); err == nil || !strings.Contains(err.Error(), "is not empty") {
		t.Errorf("a folder with a file = %v, want a refusal", err)
	}
}

func TestCheckFile(t *testing.T) {
	dir := t.TempDir()
	body := []byte("player_id,name\n1,ann\n")
	if err := os.WriteFile(filepath.Join(dir, "players.csv"), body, 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(body)
	good := ExportedTable{Table: "players", File: "players.csv", SHA256: hex.EncodeToString(sum[:])}
	if err := checkFile(dir, good); err != nil {
		t.Errorf("the file as written = %v, want nil", err)
	}
	changed := good
	changed.SHA256 = strings.Repeat("0", 64)
	if err := checkFile(dir, changed); !errors.Is(err, ErrExportChanged) {
		t.Errorf("a file changed since = %v, want ErrExportChanged", err)
	}
	renamed := good
	renamed.File = "people.csv"
	if err := checkFile(dir, renamed); err == nil || !strings.Contains(err.Error(), "want players.csv") {
		t.Errorf("a file not named after its table = %v, want a refusal", err)
	}
}
