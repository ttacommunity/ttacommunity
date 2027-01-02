// Export and restore of the ratings database's inputs: one CSV per table and a
// manifest, so a lost database is rebuilt by a restore and an engine run.

package store

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrExportChanged means an exported file differs from what its manifest records.
var ErrExportChanged = errors.New("the export has changed since it was written")

// ErrSchemaMismatch means an export and the database are at different schema versions.
var ErrSchemaMismatch = errors.New("the export and the database are at different schema versions")

// ErrUnlistedTable means an input table is in neither ExportTables, NotExported nor SchemaTables, or a listed table is missing.
var ErrUnlistedTable = errors.New("the input tables differ from the export's list")

// ExportTables are the tables that hold inputs, in an order a restore can
// load them (a table after those it refers to): what a new database needs
// for the engine to recompute every view. An export may be shared, so it
// holds no personal data: of members, only the columns in exportColumns. Every other table holds a run's results,
// which the engine computes again, or is in NotExported.
var ExportTables = slices.Concat([]string{
	"import_batches", "data_loads", "players", "player_accounts", "player_names", "cge_ids", "members",
	"rulesets", "series", "tournaments", "stages", "stage_pools", "groups", "group_members", "teams", "team_players", "team_rulings", "settings",
	"games", "seats", "game_changes", "game_ruling_points",
	"rankings", "ranking_series", "cge_tournaments", "cge_tournament_moderators", "cge_standings",
	"community_editions", "community_points", "community_quarters", "community_ladders", "community_scores", "community_standings",
	"tournament_career_honours", "tournament_cup_podiums", "tournament_finish_dates",
	"tournament_group_divisions", "tournament_ladder_wins", "tournament_official_placements",
	"tournament_season_corrections", "tournament_season_notes",
	"tournament_podium_overrides", "tournament_regulations", "tournament_team_names", "player_title_overrides",
	"badges", "player_badges", "tournament_cards", "tournament_stories", "tournament_faq_sections",
	"nostradamus_editions", "nostradamus_rounds", "nostradamus_questions", "nostradamus_choices", "nostradamus_participants",
	"nostradamus_answers",
	"blitz_editions", "blitz_entries", "blitz_organisers", "blitz_rounds", "blitz_matches", "blitz_match_games", "blitz_skips",
}, challengeTables)

// challengeTables are the challenges, their entries and the weekly challenge's weeks. They come last in a backup,
// since an entry can name the account that submitted it, which only a backup holds.
var challengeTables = []string{"challenges", "challenge_entries", "challenge_weeks", "challenge_week_places"}

// exportColumns are the columns an export writes of a table it does not hold whole; a backup holds every column.
// Of a member: the name, its ids and the country, which the site shows beside the name; never the Discord name,
// email, zone or ban. Of a challenge entry: never the account that submitted it or an admin's hidden reason.
var exportColumns = map[string][]string{
	"members":           {"member_id", "tta_name", "cge_user", "player_id", "country_code"},
	"challenge_entries": {"entry_id", "challenge_id", "member_id", "name", "domination", "proof_url", "created_at", "source", "hidden", "bugged", "checked"},
}

// NotExported are the input tables an export leaves out: who the admins are
// and what they did (Discord ids; a new database adds its admins with
// load add-admin), the rows a load refused (load history, which no view
// needs), the syncs with CGE's API and the sign-ups read from it, when each month's rating list was published, blitz tournaments' Discord threads and their texts and the rounds posted to
// Discord, the news admins post, players' accounts and the news each dismissed, sign-ins, sessions, sign-ups waiting for a link, blitz waiting lists and emailed links, and admin's notification
// endpoints with the blitz reminders queued for them, feeds, the posts, streams and items seen and the notifications waiting to be sent, Movies and its live streams, the Discord bot and its
// commands, Pulse, the members who want news on their devices, where each blitz game made on CGE stands, players' feedback, who each feature is shown to, and the leaders and wonders logged per seat and the card pictures learned from screenshots (left out for now), and the times blitz players propose for their matches, with their messages. A backup restores them in this order, after ExportTables.
var NotExported = []string{"refused_rows", "cge_syncs", "cge_tournament_syncs", "cge_sign_up_tournaments", "cge_sign_up_stages", "cge_sign_ups", "rating_lists", "admins", "admin_audit", "blitz_thread_texts", "blitz_discord_threads",
	"blitz_round_posts", "news", "accounts", "news_dismissals", "logins", "tournament_sign_ups", "blitz_waiting_list", "player_sessions", "email_links", "notification_endpoints", "blitz_reminders", "feeds", "notification_feed_subscriptions", "twitch_subscriptions", "twitch_streams", "twitch_posts", "twitch_messages", "rss_items", "notification_outbox", "video_channels", "videos", "video_tagging", "video_tags", "youtube_streams", "youtube_posts", "discord_bot", "discord_commands",
	"pulse_seasons", "pulse_season_confirmations", "pulse_slots", "pulse_preferences", "push_subscriptions", "pulse_teams", "pulse_queue_entries", "pulse_sitout_priority", "pulse_cge_blocks", "pulse_slot_ready_pool", "pulse_matches", "pulse_match_players", "pulse_pact_reports", "news_push_members", "blitz_cge_games", "feedback", "feature_settings", "game_seat_cards", "card_sprites", "pulse_match_seat_cards", "blitz_match_times"}

// SchemaTables are the tables a migration fills, the same in every database at one schema version, so neither an
// export nor a backup holds them: the seat analysis' skill tiers.
var SchemaTables = []string{"seat_tiers"}

// NotBackedUp are the input tables a backup leaves out: short-lived sign-in secrets, notifications waiting
// seconds to be sent, and Twitch's push messages, kept a day to spot repeats. Players sign in again after a restore.
var NotBackedUp = []string{"player_sessions", "email_links", "notification_outbox", "twitch_messages"}

// BackupTables are every input table but NotBackedUp, in an order a restore can load them. A backup holds personal data.
var BackupTables = slices.DeleteFunc(slices.Concat(ExportTables[:len(ExportTables)-len(challengeTables)], NotExported, challengeTables), func(t string) bool {
	return slices.Contains(NotBackedUp, t)
})

// Manifest describes an export: the schema it was taken at and each table's file.
type Manifest struct {
	SchemaVersion int64           `json:"schema_version"`
	Tables        []ExportedTable `json:"tables"`
}

// ExportedTable is one table's file in an export, with its row count and SHA-256, and its columns when the file
// holds only some of them.
type ExportedTable struct {
	Table   string   `json:"table"`
	File    string   `json:"file"`
	Columns []string `json:"columns,omitempty"`
	Rows    int64    `json:"rows"`
	SHA256  string   `json:"sha256"`
}

const manifestFile = "manifest.json"

// Export writes every input table to dir (created, or empty) as <table>.csv
// with a header, rows in a fixed order, from one snapshot, and the manifest.
// It refuses a database with an input table ExportTables does not name.
func Export(ctx context.Context, pool *pgxpool.Pool, dir string) (Manifest, error) {
	return exportToDir(ctx, pool, ExportTables, exportColumns, dir)
}

// Backup writes every table in BackupTables, whole, to dir (created, or empty) as Export does, with the same
// manifest. It refuses a database with an input table it does not list.
func Backup(ctx context.Context, pool *pgxpool.Pool, dir string) (Manifest, error) {
	return exportToDir(ctx, pool, BackupTables, nil, dir)
}

func exportToDir(ctx context.Context, pool *pgxpool.Pool, tables []string, columns map[string][]string, dir string) (Manifest, error) {
	if err := checkEmptyDir(dir); err != nil {
		return Manifest{}, err
	}
	return export(ctx, pool, tables, columns, func(name string) (io.WriteCloser, error) {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
		return os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	})
}

// ExportZip writes the same export as Export, as one zip of its files, to w: for a download.
func ExportZip(ctx context.Context, pool *pgxpool.Pool, w io.Writer) (Manifest, error) {
	return exportZip(ctx, pool, ExportTables, exportColumns, w)
}

// BackupZip writes the same backup as Backup, as one zip of its files, to w: for the backup job.
func BackupZip(ctx context.Context, pool *pgxpool.Pool, w io.Writer) (Manifest, error) {
	return exportZip(ctx, pool, BackupTables, nil, w)
}

func exportZip(ctx context.Context, pool *pgxpool.Pool, tables []string, columns map[string][]string, w io.Writer) (Manifest, error) {
	zw := zip.NewWriter(w)
	m, err := export(ctx, pool, tables, columns, func(name string) (io.WriteCloser, error) {
		f, err := zw.Create(name)
		return nopCloser{f}, err
	})
	if err != nil {
		return Manifest{}, err
	}
	if err := zw.Close(); err != nil {
		return Manifest{}, fmt.Errorf("exporting: %w", err)
	}
	return m, nil
}

type nopCloser struct{ io.Writer }

func (nopCloser) Close() error { return nil }

// export writes each of tables (only the columns named for it, if any), then the manifest, through create, from one
// read-only snapshot.
func export(ctx context.Context, pool *pgxpool.Pool, tables []string, columns map[string][]string, create func(name string) (io.WriteCloser, error)) (Manifest, error) {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return Manifest{}, fmt.Errorf("exporting: %w", err)
	}
	defer tx.Rollback(ctx)
	if err := checkInputTables(ctx, tx); err != nil {
		return Manifest{}, err
	}
	m := Manifest{}
	if m.SchemaVersion, err = schemaVersion(ctx, tx); err != nil {
		return Manifest{}, err
	}
	for _, table := range tables {
		t, err := exportTable(ctx, tx, create, table, columns[table])
		if err != nil {
			return Manifest{}, err
		}
		m.Tables = append(m.Tables, t)
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return Manifest{}, fmt.Errorf("exporting: %w", err)
	}
	f, err := create(manifestFile)
	if err != nil {
		return Manifest{}, fmt.Errorf("exporting: %w", err)
	}
	if _, err := f.Write(append(b, '\n')); err != nil {
		f.Close()
		return Manifest{}, fmt.Errorf("exporting: %w", err)
	}
	if err := f.Close(); err != nil {
		return Manifest{}, fmt.Errorf("exporting: %w", err)
	}
	return m, nil
}

// exportTable writes one table through create: every column, or only columns when given.
func exportTable(ctx context.Context, tx pgx.Tx, create func(name string) (io.WriteCloser, error), table string, columns []string) (ExportedTable, error) {
	t := ExportedTable{Table: table, File: table + ".csv", Columns: columns}
	f, err := create(t.File)
	if err != nil {
		return t, fmt.Errorf("exporting %s: %w", table, err)
	}
	defer f.Close()
	h := sha256.New()
	name := pgx.Identifier{table}.Sanitize()
	tag, err := tx.Conn().PgConn().CopyTo(ctx, io.MultiWriter(f, h),
		fmt.Sprintf(`COPY (SELECT %s FROM %s t ORDER BY t::text COLLATE "C") TO STDOUT WITH (FORMAT csv, HEADER)`, columnList(columns), name))
	if err != nil {
		return t, fmt.Errorf("exporting %s: %w", table, err)
	}
	if err := f.Close(); err != nil {
		return t, fmt.Errorf("exporting %s: %w", table, err)
	}
	t.Rows, t.SHA256 = tag.RowsAffected(), hex.EncodeToString(h.Sum(nil))
	return t, nil
}

// Restore loads an export or a backup into a migrated database that holds no
// inputs and no runs, in one transaction. It refuses another schema version, a
// file whose checksum or row count differs from the manifest, or a database with data.
func Restore(ctx context.Context, pool *pgxpool.Pool, dir string) error {
	b, err := os.ReadFile(filepath.Join(dir, manifestFile))
	if err != nil {
		return fmt.Errorf("restoring: %w", err)
	}
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return fmt.Errorf("restoring: reading the manifest: %w", err)
	}
	if err := checkManifestTables(m); err != nil {
		return err
	}
	tables := tableNames(m)
	for _, t := range m.Tables {
		if err := checkFile(dir, t); err != nil {
			return err
		}
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("restoring: %w", err)
	}
	defer tx.Rollback(ctx)
	if v, err := schemaVersion(ctx, tx); err != nil {
		return err
	} else if v != m.SchemaVersion {
		return fmt.Errorf("restoring: the export is at schema version %d, the database at %d: %w", m.SchemaVersion, v, ErrSchemaMismatch)
	}
	if err := checkInputTables(ctx, tx); err != nil {
		return err
	}
	if err := checkEmpty(ctx, tx, tables); err != nil {
		return err
	}
	// The migrations seed these; the export holds them too.
	for _, t := range seededTables {
		if _, err := tx.Exec(ctx, "DELETE FROM "+pgx.Identifier{t}.Sanitize()); err != nil {
			return fmt.Errorf("restoring: %w", err)
		}
	}
	for _, t := range m.Tables {
		if err := restoreTable(ctx, tx, dir, t); err != nil {
			return err
		}
	}
	if err := resetIdentities(ctx, tx, tables); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("restoring: %w", err)
	}
	return nil
}

// columnList quotes columns for SQL, comma-separated; * for none.
func columnList(columns []string) string {
	if len(columns) == 0 {
		return "*"
	}
	quoted := make([]string, len(columns))
	for i, c := range columns {
		quoted[i] = pgx.Identifier{c}.Sanitize()
	}
	return strings.Join(quoted, ", ")
}

func tableNames(m Manifest) []string {
	names := make([]string, len(m.Tables))
	for i, t := range m.Tables {
		names[i] = t.Table
	}
	return names
}

// checkFile refuses a file whose name is not the table's or whose SHA-256 is not the manifest's.
func checkFile(dir string, t ExportedTable) error {
	if t.File != t.Table+".csv" {
		return fmt.Errorf("restoring: %s names file %q, want %s.csv", t.Table, t.File, t.Table)
	}
	f, err := os.Open(filepath.Join(dir, t.File))
	if err != nil {
		return fmt.Errorf("restoring: %w", err)
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return fmt.Errorf("restoring %s: %w", t.File, err)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != t.SHA256 {
		return fmt.Errorf("restoring %s (SHA-256 %s, manifest %s): %w", t.File, got, t.SHA256, ErrExportChanged)
	}
	return nil
}

func restoreTable(ctx context.Context, tx pgx.Tx, dir string, t ExportedTable) error {
	f, err := os.Open(filepath.Join(dir, t.File))
	if err != nil {
		return fmt.Errorf("restoring: %w", err)
	}
	defer f.Close()
	target := pgx.Identifier{t.Table}.Sanitize()
	if len(t.Columns) > 0 {
		target += " (" + columnList(t.Columns) + ")"
	}
	tag, err := tx.Conn().PgConn().CopyFrom(ctx, f, fmt.Sprintf("COPY %s FROM STDIN WITH (FORMAT csv, HEADER MATCH)", target))
	if err != nil {
		return fmt.Errorf("restoring %s: %w", t.File, err)
	}
	if tag.RowsAffected() != t.Rows {
		return fmt.Errorf("restoring %s: %d rows, manifest %d", t.File, tag.RowsAffected(), t.Rows)
	}
	return nil
}

// checkInputTables refuses a database whose input tables (those without a
// run_id, other than goose's and rating_runs) are not exactly ExportTables,
// NotExported and SchemaTables. It reads the catalog, which lists tables the login cannot read too.
func checkInputTables(ctx context.Context, tx pgx.Tx) error {
	rows, err := tx.Query(ctx, `
		SELECT c.relname::text FROM pg_class c
		WHERE c.relnamespace = 'public'::regnamespace AND c.relkind IN ('r', 'p')
		  AND c.relname NOT IN ('goose_db_version', 'rating_runs')
		  AND NOT EXISTS (SELECT 1 FROM pg_attribute a WHERE a.attrelid = c.oid AND a.attname = 'run_id' AND NOT a.attisdropped)
		ORDER BY 1`)
	if err != nil {
		return fmt.Errorf("listing input tables: %w", err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return fmt.Errorf("listing input tables: %w", err)
	}
	return unlistedTables(found)
}

// checkEmpty refuses a database holding any run or a row in tables, other than the rankings the migrations seed.
// seededTables are the input tables the migrations fill: the community ranking, and the first tournament cards,
// regulations and stories, default community editions and the first rulesets.
var seededTables = []string{"rankings", "tournament_cards", "tournament_regulations", "tournament_stories", "community_editions", "rulesets"}

func checkEmpty(ctx context.Context, tx pgx.Tx, tables []string) error {
	for _, t := range append([]string{"rating_runs"}, tables...) {
		if slices.Contains(seededTables, t) {
			continue
		}
		var any bool
		if err := tx.QueryRow(ctx, fmt.Sprintf("SELECT EXISTS (SELECT 1 FROM %s)", pgx.Identifier{t}.Sanitize())).Scan(&any); err != nil {
			return fmt.Errorf("restoring: checking %s: %w", t, err)
		}
		if any {
			return fmt.Errorf("restoring: %s already holds rows; restore only into a new, migrated database", t)
		}
	}
	return nil
}

// resetIdentities moves the identity of each of tables past the restored ids.
func resetIdentities(ctx context.Context, tx pgx.Tx, tables []string) error {
	rows, err := tx.Query(ctx, `
		SELECT table_name, column_name FROM information_schema.columns
		WHERE table_schema = 'public' AND is_identity = 'YES' AND table_name = ANY($1)`, tables)
	if err != nil {
		return fmt.Errorf("restoring: listing identities: %w", err)
	}
	type identity struct{ Table, Column string }
	ids, err := pgx.CollectRows(rows, pgx.RowToStructByPos[identity])
	if err != nil {
		return fmt.Errorf("restoring: listing identities: %w", err)
	}
	for _, id := range ids {
		q := fmt.Sprintf("SELECT setval(pg_get_serial_sequence($1, $2), coalesce(max(%s), 0) + 1, false) FROM %s",
			pgx.Identifier{id.Column}.Sanitize(), pgx.Identifier{id.Table}.Sanitize())
		if _, err := tx.Exec(ctx, q, id.Table, id.Column); err != nil {
			return fmt.Errorf("restoring: moving %s.%s past its ids: %w", id.Table, id.Column, err)
		}
	}
	return nil
}

// schemaVersion returns the latest migration goose has applied.
func schemaVersion(ctx context.Context, tx pgx.Tx) (int64, error) {
	var v int64
	if err := tx.QueryRow(ctx, "SELECT coalesce(max(version_id), 0) FROM goose_db_version WHERE is_applied").Scan(&v); err != nil {
		return 0, fmt.Errorf("reading the schema version: %w", err)
	}
	return v, nil
}

// checkEmptyDir refuses exporting into a folder that holds anything; one not made yet is empty.
func checkEmptyDir(dir string) error {
	if entries, err := os.ReadDir(dir); err == nil && len(entries) > 0 {
		return fmt.Errorf("exporting: %s is not empty", dir)
	}
	return nil
}

// checkManifestTables refuses a manifest whose tables are not an export's or a backup's, in order.
func checkManifestTables(m Manifest) error {
	tables := tableNames(m)
	if !slices.Equal(tables, ExportTables) && !slices.Equal(tables, BackupTables) {
		return fmt.Errorf("restoring: the manifest names tables %v, want an export's %v or a backup's %v", tables, ExportTables, BackupTables)
	}
	return nil
}

// unlistedTables refuses, naming each, an input table found that neither ExportTables, NotExported nor
// SchemaTables lists, and a listed table not found.
func unlistedTables(found []string) error {
	listed := slices.Concat(ExportTables, NotExported, SchemaTables)
	var problems []error
	for _, t := range found {
		if !slices.Contains(listed, t) {
			problems = append(problems, fmt.Errorf("input table %s is in neither ExportTables, NotExported nor SchemaTables: %w", t, ErrUnlistedTable))
		}
	}
	for _, t := range listed {
		if !slices.Contains(found, t) {
			problems = append(problems, fmt.Errorf("table %s in ExportTables, NotExported or SchemaTables is not in the database: %w", t, ErrUnlistedTable))
		}
	}
	return errors.Join(problems...)
}
