//go:build integration

package store

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// withPeople adds a row to every input table an export leaves out, sign-in secrets included, and returns pool.
func withPeople(t *testing.T, pool *pgxpool.Pool) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	addMembers(t, pool, member{Name: "Ann", DiscordName: "ann#1111", Email: "ann@example.test"}, member{Name: "Bea", DiscordName: "bea#2222"})
	for _, q := range []string{
		`INSERT INTO admins (discord_id, name, role) VALUES ('100000000000000001', 'An Admin', 'admin')`,
		`INSERT INTO admin_audit (discord_id, action, target) VALUES ('100000000000000001', 'run.start', 'community')`,
		`INSERT INTO refused_rows (batch_id, source_file, source_line, reason, fields)
		 SELECT batch_id, 'm.csv', 9, 'standings_row', '{"a refused line"}' FROM import_batches LIMIT 1`,
		`INSERT INTO accounts (created_at) VALUES (now())`,
		`INSERT INTO logins (provider, subject, username, created_at, signed_in_at, account_id)
		 SELECT 'discord', '100000000000000002', 'ann', now(), now(), account_id FROM accounts`,
		`INSERT INTO link_requests (tta_name, requested_at, account_id) SELECT 'Ann', now(), account_id FROM accounts`,
		`INSERT INTO player_sessions (token_hash, login_id, created_at, expires_at) SELECT sha256('session'), login_id, now(), now() FROM logins`,
		`INSERT INTO email_links (token_hash, address, return_path, created_at, expires_at)
		 VALUES (sha256('link'), 'ann@example.test', '/', now(), now())`,
		`INSERT INTO blitz_editions (tournament_id, swiss_rounds, knockout_size) SELECT tournament_id, 8, 8 FROM tournaments LIMIT 1`,
		`INSERT INTO blitz_entries (tournament_id, member_id) SELECT tournament_id, member_id FROM blitz_editions, members`,
		`INSERT INTO blitz_organisers (tournament_id, member_id) SELECT tournament_id, min(member_id) FROM blitz_entries GROUP BY 1`,
		`INSERT INTO blitz_thread_texts (tournament_id, message, no_discord) SELECT tournament_id, 'Welcome {players}.', 'none' FROM blitz_editions`,
		`INSERT INTO blitz_rounds (tournament_id, number, method, pairing_order, seed) SELECT tournament_id, 1, 'dutch', 'rating', 7 FROM blitz_editions`,
		`INSERT INTO blitz_matches (round_id, entry_a, entry_b)
		 SELECT round_id, min(entry_id), max(entry_id) FROM blitz_rounds, blitz_entries GROUP BY round_id`,
		`INSERT INTO blitz_skips (entry_id, number) SELECT min(entry_id), 2 FROM blitz_entries`,
		`INSERT INTO nostradamus_editions (slug, name, tournament_id) SELECT 'wc', 'Nostradamus', min(tournament_id) FROM tournaments`,
		`INSERT INTO nostradamus_rounds (edition_id, position, label, name, tokens_max, token_points, closes_at)
		 SELECT edition_id, 0, 'S1', 'Stage 1', 3, 10, now() FROM nostradamus_editions`,
		`INSERT INTO nostradamus_questions (round_id, position, label, kind, points, outcome) SELECT round_id, 0, 'Q', 'pick', 4, '{Ann}' FROM nostradamus_rounds`,
		`INSERT INTO nostradamus_choices (question_id, position, label, seed) SELECT question_id, 0, 'Ann', 1 FROM nostradamus_questions`,
		`INSERT INTO nostradamus_participants (edition_id, name, member_id) SELECT edition_id, 'ann', (SELECT min(member_id) FROM members) FROM nostradamus_editions`,
		`INSERT INTO nostradamus_answers (question_id, participant_id, answer, tokens)
		 SELECT question_id, participant_id, '{Ann}', 2 FROM nostradamus_questions, nostradamus_participants`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("filling %q: %v", q, err)
		}
	}
	addChallenges(t, pool, challengeRow{ID: "1ai", Name: "First", Rules: []string{"Win."}, Opponents: `[{"level": "easy"}]`})
	addChallengeEntries(t, pool, challengeEntryRow{Challenge: "1ai", Member: "Ann", Name: "ann", Domination: 50,
		ProofURL: "https://discord.com/channels/1/2/3", At: day("2025-03-01"), Source: "web", Hidden: true, HiddenReason: "a duplicate"})
	exec(t, pool, "linking the entry to the sign-in account", "UPDATE challenge_entries SET account_id = (SELECT min(account_id) FROM accounts)")
	return pool
}

func TestRestoreGivesBackExactlyWhatWasBackedUp(t *testing.T) {
	t.Parallel()
	t.Run("restore gives back exactly what was backed up", func(t *testing.T) {
		ctx := context.Background()
		first := filepath.Join(t.TempDir(), "first")
		if _, err := Backup(ctx, withPeople(t, filled(t)), first); err != nil {
			t.Fatalf("Backup: %v", err)
		}

		fresh := migrated(t) // restores every table
		if err := Restore(ctx, fresh, first); err != nil {
			t.Fatalf("Restore: %v", err)
		}
		second := filepath.Join(t.TempDir(), "second")
		if _, err := Backup(ctx, fresh, second); err != nil {
			t.Fatalf("Backup after restore: %v", err)
		}

		a, b := readDir(t, first), readDir(t, second)
		if len(a) != len(BackupTables)+1 {
			t.Errorf("backup wrote %d files, want one per table and a manifest (%d)", len(a), len(BackupTables)+1)
		}
		for name, want := range a {
			if !bytes.Equal(b[name], want) {
				t.Errorf("%s differs after a round trip", name)
			}
		}
		if err := insertMember(ctx, fresh, member{Name: "Cid"}); err != nil {
			t.Errorf("a new member after restore: %v (identity not moved past the restored ids)", err)
		}
		for _, q := range []string{
			`INSERT INTO accounts (created_at) VALUES (now())`,
			`INSERT INTO blitz_rounds (tournament_id, number, method, pairing_order, seed) SELECT tournament_id, 2, 'dutch', 'rating', 7 FROM blitz_editions`,
		} {
			if _, err := fresh.Exec(ctx, q); err != nil {
				t.Errorf("%s after restore: %v (identity not moved past the restored ids)", q, err)
			}
		}
	})

	t.Run("backup holds members whole", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "backup")
		if _, err := Backup(context.Background(), filled(t), dir); err != nil {
			t.Fatalf("Backup: %v", err)
		}
		body := string(readDir(t, dir)["members.csv"])
		if !strings.Contains(body, "swift@example.test") || !strings.HasPrefix(body, "member_id,tta_name,cge_user,player_id,discord_name,email,country_code,zone,") {
			t.Errorf("the backup's members.csv:\n%s\nwant every column, the email too", body)
		}
	})

	t.Run("backup zip holds the same backup", func(t *testing.T) {
		ctx := context.Background()
		pool := withPeople(t, filled(t))
		dir := filepath.Join(t.TempDir(), "dir")
		if _, err := Backup(ctx, pool, dir); err != nil {
			t.Fatalf("Backup: %v", err)
		}
		var buf bytes.Buffer
		if _, err := BackupZip(ctx, pool, &buf); err != nil {
			t.Fatalf("BackupZip: %v", err)
		}

		a, b := readDir(t, dir), readDir(t, unzip(t, buf.Bytes()))
		if len(b) != len(a) {
			t.Fatalf("the zip holds %d files, the backup %d", len(b), len(a))
		}
		for name, want := range a {
			if !bytes.Equal(b[name], want) {
				t.Errorf("%s differs between the zip and the backup", name)
			}
		}
	})
}

func TestBackupHoldsEveryInputTableButSignInSecretsAndTheOutbox(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "backup")
	m, err := Backup(context.Background(), withPeople(t, filled(t)), dir)
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}
	inputs := append(slices.Clone(ExportTables), NotExported...)
	for _, table := range inputs {
		kept := slices.Contains(tableNames(m), table)
		if left := table == "player_sessions" || table == "email_links" || table == "notification_outbox" || table == "twitch_messages"; kept == left {
			t.Errorf("backup holds %s = %v, want %v", table, kept, !left)
		}
	}
	for _, f := range []string{"player_sessions.csv", "email_links.csv", "notification_outbox.csv"} {
		if _, err := os.Stat(filepath.Join(dir, f)); !os.IsNotExist(err) {
			t.Errorf("backup wrote %s (stat: %v)", f, err)
		}
	}
}

func TestTheBackupLoginCanTakeABackup(t *testing.T) {
	ctx := context.Background()
	pool := withPeople(t, filled(t))
	dir := filepath.Join(t.TempDir(), "backup")
	if _, err := Backup(ctx, asBackupLogin(t, pool), dir); err != nil {
		t.Fatalf("Backup as the backup login: %v", err)
	}
	if err := Restore(ctx, migrated(t), dir); err != nil { // into a fresh database
		t.Errorf("restoring the backup login's backup: %v", err)
	}
}
