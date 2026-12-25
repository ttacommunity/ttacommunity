//go:build integration

package store

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// filled returns a migrated database holding a little of every kind of input.
func filled(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := migrated(t) // exports every table
	ctx := context.Background()
	addSampleGames(t, pool,
		game{"Intermezzo S24 - Bronze 1 game 1", "intermezzo", "24", "", "Bronze 1", 1, day("2024-01-02")},
		game{"Wimbledon 2024 Stage 7 - Final game 1", "wimbledon", "2024", "Stage 7", "Final", 1, day("2025-02-24")},
	)
	firstSeat := rowsOf(t, pool, "SELECT p.name FROM seats s JOIN players p USING (player_id) ORDER BY s.game_id, s.seat LIMIT 1")[0]
	ensurePlayers(t, pool, "Dahlia", "swift")
	addAccounts(t, pool, cgeAccount{CGEUser: 42, Player: firstSeat}, cgeAccount{CGEUser: 65877, Player: "swift"})
	addMembers(t, pool, member{Name: "swift", CGEUser: 42, DiscordName: "swift#2222", Email: "swift@example.test", Country: "NZ", Zone: "Pacific/Auckland"})
	addChallenges(t, pool, challengeRow{ID: "2ai", Name: "Second", Description: []string{"A line"}, Rules: []string{"No wonders"}})
	addChallengeEntries(t, pool,
		challengeEntryRow{Challenge: "2ai", Member: "swift", Name: "swift", Domination: 120, ProofURL: "https://discord.com/channels/1/2/3",
			At: time.Date(2025, 3, 1, 10, 0, 0, 0, time.UTC), Source: "sheet", Checked: true},
		challengeEntryRow{Challenge: "2ai", Name: `Old, "quoted"`, Domination: 80, At: time.Date(2025, 3, 2, 10, 0, 0, 0, time.UTC),
			Source: "web", Hidden: true, HiddenReason: "Duplicate of an earlier entry"},
	)
	for _, q := range []string{
		`UPDATE seats SET cge_user = 42, outcome = 'finished' WHERE (game_id, seat) = (SELECT game_id, seat FROM seats ORDER BY game_id, seat LIMIT 1)`,
		`INSERT INTO tournament_official_placements (series, season, division, player_id, place, points, reason, source)
		 SELECT 'nations_league', 10, 'Apple', player_id, 1, 36, 'r', 's, with a comma and "quotes"' FROM players WHERE name = 'Dahlia'`,
		`INSERT INTO cge_standings (cge_tournament, cge_season, group_name, row_number, place, cge_user,
		                           banned, games, points, places_2p, places_3p, places_4p, source)
		 VALUES (4760, 2, '2024 group 1', 4, NULL, 65877, true, 3, -1.5, '{1,0}', NULL, '{0,0,0,2}', 'CGE page')`,
		`INSERT INTO community_points (tournament, from_edition, group_name, place, points, source)
		 VALUES ('worlds', 2025, 'Stage 3', 0, 130, 'sheet')`,
		`INSERT INTO community_quarters (tournament, season, year, quarter, source) VALUES ('wimbledon', '2025', 2026, 1, 'tab')`,
		`INSERT INTO community_ladders (tournament, from_edition, ratio, half_steps_from, shares, rounds, source)
		 VALUES ('sodium_ladder', 2025, 0.8, 4, '{1,0.5,0.166,0}', 8, 'tab')`,
		`INSERT INTO tournament_season_notes (tournament, season, stage, note, source)
		 VALUES ('worlds', '2023 Play Off', '', 'A line
		 and another', 's')`,
		`INSERT INTO challenge_weeks (week, week_of, challenge_id) VALUES (1, '2024-09-22', '2ai')`,
		`INSERT INTO blitz_editions (tournament_id, swiss_rounds, knockout_size) SELECT min(tournament_id), 8, 8 FROM tournaments`,
		`INSERT INTO blitz_entries (tournament_id, member_id) SELECT tournament_id, member_id FROM blitz_editions, members`,
		`INSERT INTO blitz_organisers (tournament_id, member_id) SELECT tournament_id, member_id FROM blitz_entries`,
		`INSERT INTO blitz_rounds (tournament_id, number, method, pairing_order, seed) SELECT tournament_id, 1, 'dutch', 'rating', 7 FROM blitz_editions`,
		`INSERT INTO blitz_matches (round_id, entry_a) SELECT round_id, entry_id FROM blitz_rounds, blitz_entries`,
		`INSERT INTO blitz_match_games (match_id, number, game_id, result) SELECT match_id, 1, (SELECT min(game_id) FROM games), 'a' FROM blitz_matches`,
		`INSERT INTO blitz_skips (entry_id, number) SELECT entry_id, 2 FROM blitz_entries`,
		`INSERT INTO blitz_thread_texts (tournament_id, message, no_discord) SELECT tournament_id, 'Welcome {players}.', 'none' FROM blitz_editions`,
		`INSERT INTO challenge_week_places (week, place, position, name, domination) VALUES (1, 'winner', 0, 'swift', 90), (1, 'runner_up', 0, 'Old', 70)`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("filling: %v", err)
		}
	}
	return pool
}

// memberPublicColumns are the columns of members an export holds: what the site shows beside a name.
const memberPublicColumns = "member_id,tta_name,cge_user,player_id,country_code"

// entryPublicColumns are the columns of challenge_entries an export holds: what the site and admin's marks show.
const entryPublicColumns = "entry_id,challenge_id,member_id,name,domination,proof_url,created_at,source,hidden,bugged,checked"

func readDir(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("reading %s: %v", dir, err)
	}
	got := map[string][]byte{}
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatalf("reading %s: %v", e.Name(), err)
		}
		got[e.Name()] = b
	}
	return got
}

func TestRestoreGivesBackExactlyWhatWasExported(t *testing.T) {
	t.Parallel()
	t.Run("restore gives back exactly what was exported", func(t *testing.T) {
		ctx := context.Background()
		first := filepath.Join(t.TempDir(), "first")
		if _, err := Export(ctx, filled(t), first); err != nil {
			t.Fatalf("Export: %v", err)
		}

		fresh := migrated(t) // exports every table
		if err := Restore(ctx, fresh, first); err != nil {
			t.Fatalf("Restore: %v", err)
		}
		second := filepath.Join(t.TempDir(), "second")
		if _, err := Export(ctx, fresh, second); err != nil {
			t.Fatalf("Export after restore: %v", err)
		}

		a, b := readDir(t, first), readDir(t, second)
		if len(a) != len(ExportTables)+1 {
			t.Errorf("export wrote %d files, want one per table and a manifest (%d)", len(a), len(ExportTables)+1)
		}
		for name, want := range a {
			if !bytes.Equal(b[name], want) {
				t.Errorf("%s differs after a round trip", name)
			}
		}
		if _, err := fresh.Exec(ctx, `INSERT INTO import_batches (source) VALUES ('load')`); err != nil {
			t.Errorf("a new row after restore: %v (identity not moved past the restored ids)", err)
		}
		members := rowsOf(t, fresh, "SELECT concat_ws('|', cge_user, country_code, discord_name, email, zone) FROM members")
		if want := []string{"42|NZ|||Unknown"}; !slices.Equal(members, want) {
			t.Errorf("members after the restore = %q, want %q: the flag back, nothing personal", members, want)
		}
		if err := insertMember(ctx, fresh, member{Name: "newcomer"}); err != nil {
			t.Errorf("a new member after restore: %v (identity not moved past the restored ids)", err)
		}
	})

	t.Run("export zip holds the same export and the admin login can take it", func(t *testing.T) {
		ctx := context.Background()
		pool := filled(t)
		dir := filepath.Join(t.TempDir(), "dir")
		if _, err := Export(ctx, pool, dir); err != nil {
			t.Fatalf("Export: %v", err)
		}
		var buf bytes.Buffer
		if _, err := ExportZip(ctx, asAdminLogin(t, pool), &buf); err != nil {
			t.Fatalf("ExportZip as the admin login: %v", err)
		}

		unzipped := unzip(t, buf.Bytes())
		a, b := readDir(t, dir), readDir(t, unzipped)
		if len(b) != len(a) {
			t.Fatalf("the zip holds %d files, the export %d", len(b), len(a))
		}
		for name, want := range a {
			if !bytes.Equal(b[name], want) {
				t.Errorf("%s differs between the zip and the export", name)
			}
		}
		if err := Restore(ctx, migrated(t), unzipped); err != nil { // into a fresh database
			t.Errorf("restoring the unzipped export: %v", err)
		}
	})
}

func TestRestoreRefusesADatabaseThatHoldsData(t *testing.T) {
	t.Parallel()
	t.Run("restore refuses a database that holds data", func(t *testing.T) {
		ctx := context.Background()
		dir := filepath.Join(t.TempDir(), "x")
		if _, err := Export(ctx, filled(t), dir); err != nil {
			t.Fatalf("Export: %v", err)
		}
		busy := filled(t)
		var before int
		if err := busy.QueryRow(ctx, "SELECT count(*) FROM games").Scan(&before); err != nil {
			t.Fatal(err)
		}

		if err := Restore(ctx, busy, dir); err == nil {
			t.Fatal("Restore into a database with games: no error, want a refusal")
		}
		var after int
		if err := busy.QueryRow(ctx, "SELECT count(*) FROM games").Scan(&after); err != nil {
			t.Fatal(err)
		}
		if after != before {
			t.Errorf("games = %d after a refused restore, want %d", after, before)
		}
	})

	t.Run("restore of a backup refuses a database with members", func(t *testing.T) {
		ctx := context.Background()
		dir := filepath.Join(t.TempDir(), "backup")
		if _, err := Backup(ctx, withPeople(t, filled(t)), dir); err != nil {
			t.Fatalf("Backup: %v", err)
		}
		busy := migrated(t) // restores every table
		addMembers(t, busy, member{Name: "Dee"})

		if err := Restore(ctx, busy, dir); err == nil || !strings.Contains(err.Error(), "members already holds rows") {
			t.Errorf("Restore of a backup into a database with a member = %v, want a refusal naming members", err)
		}
		var n int
		if err := busy.QueryRow(ctx, "SELECT count(*) FROM members").Scan(&n); err != nil || n != 1 {
			t.Errorf("members = %d (%v) after a refused restore, want 1", n, err)
		}
	})

	t.Run("restore refuses another schema version", func(t *testing.T) {
		for _, w := range writers {
			t.Run(w.name, func(t *testing.T) {
				ctx := context.Background()
				dir := filepath.Join(t.TempDir(), "x")
				if _, err := w.write(ctx, filled(t), dir); err != nil {
					t.Fatalf("%s: %v", w.name, err)
				}
				f := filepath.Join(dir, "manifest.json")
				var m Manifest
				b, err := os.ReadFile(f)
				if err != nil {
					t.Fatal(err)
				}
				if err := json.Unmarshal(b, &m); err != nil {
					t.Fatal(err)
				}
				m.SchemaVersion--
				b, _ = json.Marshal(m)
				if err := os.WriteFile(f, b, 0o600); err != nil {
					t.Fatal(err)
				}

				if err := Restore(ctx, migrated(t), dir); !errors.Is(err, ErrSchemaMismatch) { // into a fresh database
					t.Errorf("Restore of an older schema's %s = %v, want ErrSchemaMismatch", w.name, err)
				}
			})
		}
	})

	t.Run("export and backup refuse an input table they do not know", func(t *testing.T) {
		for _, w := range writers {
			t.Run(w.name, func(t *testing.T) {
				pool := filled(t)
				if _, err := pool.Exec(context.Background(), "CREATE TABLE player_aliases (name text)"); err != nil {
					t.Fatal(err)
				}

				dir := filepath.Join(t.TempDir(), "x")
				_, err := w.write(context.Background(), pool, dir)
				if !errors.Is(err, ErrUnlistedTable) {
					t.Errorf("%s with an unlisted table = %v, want ErrUnlistedTable", w.name, err)
				}
				if err != nil && !strings.Contains(err.Error(), "player_aliases") {
					t.Errorf("%s with an unlisted table = %v, want it to name player_aliases", w.name, err)
				}
				if _, err := os.Stat(dir); !os.IsNotExist(err) {
					t.Errorf("a refused %s left %s behind (stat: %v)", w.name, dir, err)
				}
			})
		}
	})
}

// writers are the two ways to write a database's inputs to a folder, for tests that hold for both.
var writers = []struct {
	name  string
	write func(context.Context, *pgxpool.Pool, string) (Manifest, error)
}{
	{"export", Export},
	{"backup", Backup},
}

// unzip writes each file in the zip z to a new folder and returns the folder.
func unzip(t *testing.T, z []byte) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(z), int64(len(z)))
	if err != nil {
		t.Fatalf("reading the zip: %v", err)
	}
	dir := filepath.Join(t.TempDir(), "unzipped")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f.Name), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// personalColumns are the columns that hold personal data, which the export never holds.
var personalColumns = []string{"discord_id", "discord_name", "email", "ip", "ip_address", "session_id"}

func TestExportHoldsNoPersonalDataOrLoadHistory(t *testing.T) {
	ctx := context.Background()
	pool := filled(t)
	addMembers(t, pool, member{Name: "Ann", DiscordName: "ann#1111", Email: "ann@example.test"})
	for _, q := range []string{
		`INSERT INTO admins (discord_id, name, role) VALUES ('111111111111111111', 'An Admin', 'admin')`,
		`INSERT INTO admin_audit (discord_id, action, target) VALUES ('111111111111111111', 'run.start', 'community')`,
		`INSERT INTO refused_rows (batch_id, source_file, source_line, reason, fields)
		 SELECT batch_id, 'm.csv', 9, 'standings_row', '{"a refused line"}' FROM import_batches LIMIT 1`,
		`INSERT INTO blitz_entries (tournament_id, member_id) SELECT tournament_id, (SELECT member_id FROM members WHERE tta_name = 'Ann') FROM blitz_editions`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("filling: %v", err)
		}
	}
	dir := filepath.Join(t.TempDir(), "export")
	if _, err := Export(ctx, pool, dir); err != nil {
		t.Fatalf("Export: %v", err)
	}
	files := readDir(t, dir)
	if header := strings.SplitN(string(files["members.csv"]), "\n", 2)[0]; header != memberPublicColumns {
		t.Errorf("the export's members.csv has the columns %q, want %q: a name, its ids and a flag, as the site shows", header, memberPublicColumns)
	}
	if header := strings.SplitN(string(files["challenge_entries.csv"]), "\n", 2)[0]; header != entryPublicColumns {
		t.Errorf("the export's challenge_entries.csv has the columns %q, want %q: not the account that submitted it or an admin's reason", header, entryPublicColumns)
	}
	for _, held := range []string{"blitz_editions.csv", "blitz_entries.csv", "blitz_organisers.csv", "blitz_rounds.csv", "blitz_matches.csv", "blitz_match_games.csv", "blitz_skips.csv"} {
		if strings.Count(string(files[held]), "\n") < 2 {
			t.Errorf("the export's %s = %q, want the blitz tournament's rows", held, files[held])
		}
	}
	for name, body := range files {
		for _, left := range []string{"admins.csv", "admin_audit.csv", "refused_rows.csv", "blitz_thread_texts.csv", "blitz_discord_threads.csv", "blitz_round_posts.csv", "blitz_reminders.csv"} {
			if name == left {
				t.Errorf("the export holds %s", name)
			}
		}
		header := strings.SplitN(string(body), "\n", 2)[0]
		for _, col := range strings.Split(header, ",") {
			if slices.Contains(personalColumns, strings.Trim(col, `"`)) {
				t.Errorf("%s has the personal column %s", name, col)
			}
		}
		if strings.Contains(string(body), "111111111111111111") {
			t.Errorf("%s holds an admin's Discord id", name)
		}
		if strings.Contains(string(body), "ann#1111") {
			t.Errorf("%s holds an entrant's Discord name", name)
		}
	}
}
