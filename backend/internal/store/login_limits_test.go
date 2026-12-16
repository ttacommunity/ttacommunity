//go:build integration

package store

// What each database login may read, write and run, and the checks that refuse to start with a login given more.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestEachLoginReadsAndWritesOnlyWhatItMay(t *testing.T) {
	pool := shared(t)
	ctx := context.Background()
	logins := map[string]*pgxpool.Pool{
		"ratings_read": asReader(t, pool), "ratings_admin": asAdminLogin(t, pool),
		"ratings_player": asPlayerLogin(t, pool), "ratings_backup": asBackupLogin(t, pool),
	}

	t.Run("refuses what a login may not do", func(t *testing.T) {
		tests := []struct {
			login, sql string
			args       []any
		}{
			{"ratings_read", "SELECT * FROM admins", nil},
			{"ratings_read", "SELECT * FROM admin_audit", nil},
			{"ratings_read", "SELECT * FROM accounts", nil},
			{"ratings_read", "SELECT * FROM logins", nil},
			{"ratings_read", "SELECT * FROM link_requests", nil},
			{"ratings_read", "SELECT * FROM player_sessions", nil},
			{"ratings_read", "SELECT discord_name FROM members", nil},
			{"ratings_read", "SELECT member_id FROM blitz_organisers", nil},
			{"ratings_read", "SELECT message FROM blitz_thread_texts", nil},
			{"ratings_read", "SELECT * FROM nostradamus_answers", nil},
			{"ratings_read", "SELECT account_id FROM challenge_entries", nil},
			{"ratings_read", "SELECT hidden_reason FROM challenge_entries", nil},
			{"ratings_read", "SELECT checked FROM challenge_entries", nil},
			{"ratings_read", "SELECT source FROM challenge_entries", nil},
			{"ratings_read", "SELECT * FROM pulse_push_subscriptions", nil},
			{"ratings_read", "SELECT proposed_name FROM pulse_teams", nil},
			{"ratings_read", "SELECT cge_login FROM pulse_match_players", nil},
			{"ratings_read", "SELECT * FROM own_member('\\x00', now())", nil},
			{"ratings_read", "INSERT INTO rating_runs (engine_version, input_fingerprint) VALUES ('v1', 'f1')", nil},
			{"ratings_read", "UPDATE player_ratings SET rating = 0", nil},
			{"ratings_read", "DELETE FROM current_run", nil},
			{"ratings_read", "CREATE TABLE sneaky (id int)", nil},
			{"ratings_admin", "SELECT * FROM own_member('\\x00', now())", nil},
			{"ratings_admin", "DELETE FROM games", nil},
			{"ratings_admin", "TRUNCATE games", nil},
			{"ratings_admin", "DELETE FROM players", nil},
			{"ratings_admin", "DELETE FROM rating_runs", nil},
			{"ratings_admin", "CREATE TABLE x (y int)", nil},
			{"ratings_player", "DELETE FROM games", nil},
			{"ratings_player", "INSERT INTO players (name) VALUES ('x')", nil},
			{"ratings_player", "UPDATE members SET tta_name = 'x'", nil},
			{"ratings_player", "UPDATE members SET banned = false", nil},
			{"ratings_player", "DELETE FROM members", nil},
			{"ratings_player", "DELETE FROM logins", nil},
			{"ratings_player", "DELETE FROM accounts", nil},
			{"ratings_player", "SELECT email FROM members", nil},
			{"ratings_player", "UPDATE admins SET role = 'admin'", nil},
			{"ratings_player", "CREATE TABLE x (y int)", nil},
			{"ratings_player", "UPDATE blitz_match_games SET report = 'confirmed'", nil},
			{"ratings_player", "INSERT INTO import_batches (source) VALUES ('player')", nil},
			{"ratings_player", "SELECT link_by_email($1, now())", []any{int64(1)}},
			{"ratings_player", "SELECT fill_member_from_logins($1)", []any{int64(1)}},
			{"ratings_player", "SELECT save_movie_video('vid00000001', 'UC0000000000000000000001', 't', now(), 'x', true, 'r', NULL, now())", nil},
			{"ratings_backup", "SELECT * FROM player_sessions", nil},
			{"ratings_backup", "SELECT * FROM email_links", nil},
			{"ratings_backup", "SELECT * FROM rating_runs", nil},
			{"ratings_backup", "INSERT INTO members (tta_name) VALUES ('Eve')", nil},
			{"ratings_backup", "UPDATE accounts SET auto_link = false", nil},
			{"ratings_backup", "DELETE FROM games", nil},
			{"ratings_backup", "TRUNCATE admin_audit", nil},
		}
		for _, tt := range tests {
			t.Run(tt.login+" "+tt.sql, func(t *testing.T) {
				// Rolled back, so a statement allowed by mistake changes nothing other tests use.
				tx, err := logins[tt.login].Begin(ctx)
				if err != nil {
					t.Fatalf("beginning as %s: %v", tt.login, err)
				}
				defer func() { _ = tx.Rollback(ctx) }()
				_, err = tx.Exec(ctx, tt.sql, tt.args...)
				if pgErr := (*pgconn.PgError)(nil); !errors.As(err, &pgErr) || pgErr.Code != "42501" {
					t.Errorf("%s as %s = %v, want permission denied (42501)", tt.sql, tt.login, err)
				}
			})
		}
	})

	t.Run("allows the reads the site needs", func(t *testing.T) {
		for _, sql := range []string{
			"SELECT count(*) FROM player_ratings",
			"SELECT entry_id, tournament_id, member_id, status, joined_at FROM blitz_entries",
		} {
			if _, err := logins["ratings_read"].Exec(ctx, sql); err != nil {
				t.Errorf("%s as ratings_read: %v, want nil", sql, err)
			}
		}
	})

	t.Run("lets each login run only its functions", func(t *testing.T) {
		tests := []struct {
			role, function string
			want           bool
		}{
			{"ratings_player", "report_blitz_game(bytea, timestamptz, text, text, bigint, integer, text, timestamptz, text, jsonb)", true},
			{"ratings_player", "answer_blitz_report(bytea, timestamptz, text, text, bigint, integer, text, text)", true},
			{"ratings_player", "answer_blitz_best_of(bytea, timestamptz, text, text, bigint, text)", true},
			{"ratings_player", "blitz_game_open(bigint, integer)", false},
			{"ratings_player", "blitz_match_result(bigint, timestamptz)", false},
			{"ratings_player", "write_game(bigint, text, text, timestamptz, text, text, text, jsonb, bigint)", false},
			{"ratings_player", "blitz_report_target(bytea, timestamptz, text, text, bigint)", false},
			{"ratings_admin", "write_game(bigint, text, text, timestamptz, text, text, text, jsonb, bigint)", false},
			{"ratings_read", "report_blitz_game(bytea, timestamptz, text, text, bigint, integer, text, timestamptz, text, jsonb)", false},
			{"ratings_read", "answer_blitz_report(bytea, timestamptz, text, text, bigint, integer, text, text)", false},
			{"ratings_read", "answer_blitz_best_of(bytea, timestamptz, text, text, bigint, text)", false},
		}
		for _, tt := range tests {
			var got bool
			if err := pool.QueryRow(ctx, "SELECT has_function_privilege($1, $2, 'EXECUTE')", tt.role, tt.function).Scan(&got); err != nil {
				t.Fatalf("has_function_privilege(%s, %s): %v", tt.role, tt.function, err)
			}
			if got != tt.want {
				t.Errorf("%s may execute %s = %v, want %v", tt.role, tt.function, got, tt.want)
			}
		}
	})

	t.Run("the admin login deletes a run only through its guards", func(t *testing.T) {
		run := addRun(t, pool, "complete", time.Time{})
		try := func(why string) {
			t.Helper()
			tx, err := logins["ratings_admin"].Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			if _, err := tx.Exec(ctx, "SELECT delete_run($1)", run); err == nil {
				t.Errorf("delete_run of a run %s succeeded, want refused", why)
			}
		}
		try("not marked for deletion")
		if _, err := pool.Exec(ctx, "UPDATE rating_runs SET deleting = true, protected = true WHERE run_id = $1", run); err != nil {
			t.Fatal(err)
		}
		try("protected")
	})

	t.Run("the admin login deletes only blitz games no match holds", func(t *testing.T) {
		pool, a, b := blitzFixture(t)
		ids, err := a.AddBlitzEntrants(ctx, b.slug, "2026", []BlitzEntrant{{Name: b.n("Ann"), Zone: "UTC"}, {Name: b.n("Bob"), Zone: "UTC"}})
		if err != nil {
			t.Fatalf("AddBlitzEntrants: %v", err)
		}
		r, err := a.AddBlitzRound(ctx, b.slug, "2026", BlitzRound{Method: "dutch", Order: "rating", Seed: 1, Matches: []BlitzMatch{{A: ids[0], B: &ids[1]}}})
		if err != nil {
			t.Fatalf("AddBlitzRound: %v", err)
		}
		if err := a.RecordBlitzGame(ctx, b.slug, "2026", r.Matches[0].ID, 1, BlitzGame{A: finished(250, 1), B: finished(200, 2), Finished: finishedAt}); err != nil {
			t.Fatalf("RecordBlitzGame: %v", err)
		}
		var held int64
		if err := pool.QueryRow(ctx, "SELECT game_id FROM blitz_match_games WHERE match_id = $1", r.Matches[0].ID).Scan(&held); err != nil {
			t.Fatalf("finding the game: %v", err)
		}
		var loaded int64
		if err := pool.QueryRow(ctx, `
			WITH b AS (INSERT INTO import_batches (source) VALUES ('load') RETURNING batch_id)
			INSERT INTO games (batch_id, source_file, source_line, name, date, state, group_id)
			SELECT b.batch_id, 'matches.csv', 1, $2, '2026-10-15', 'played', g.group_id FROM b, games g WHERE g.game_id = $1
			RETURNING game_id`, held, b.n("US Open 2026 Round 1")).Scan(&loaded); err != nil {
			t.Fatalf("adding a loaded game: %v", err)
		}
		for name, id := range map[string]int64{"a game a match holds": held, "a game the load job loaded": loaded, "no game": 999999} {
			if _, err := a.pool.Exec(ctx, "SELECT delete_blitz_game($1)", id); err == nil {
				t.Errorf("delete_blitz_game(%s) as the admin login succeeded, want it refused", name)
			}
		}
		var kept int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM games WHERE game_id IN ($1, $2)", held, loaded).Scan(&kept); err != nil || kept != 2 {
			t.Errorf("games after the refusals = %d, %v; want both kept", kept, err)
		}
	})
}

func TestCheckLimitsRefusesAnyLoginGivenMore(t *testing.T) {
	pool := migrated(t) // a grant changes a login for every test in the database
	ctx := context.Background()
	admin := func(p *pgxpool.Pool) error { return NewAdminStore(p).CheckLimits(ctx) }
	player := func(p *pgxpool.Pool) error { return NewPlayerStore(p).CheckLimits(ctx) }
	reader := func(p *pgxpool.Pool) error { return NewRatingsReader(p).CheckReadOnly(ctx) }

	t.Run("each login passes its own check and the owner none", func(t *testing.T) {
		tests := []struct {
			name  string
			check func(*pgxpool.Pool) error
			login *pgxpool.Pool
			want  error
		}{
			{"the admin login, as admin", admin, asAdminLogin(t, pool), nil},
			{"the owner, as admin", admin, pool, ErrAdminTooStrong},
			{"the player login, as player", player, asPlayerLogin(t, pool), nil},
			{"the admin login, as player", player, asAdminLogin(t, pool), ErrPlayerLoginTooStrong},
			{"the owner, as player", player, pool, ErrPlayerLoginTooStrong},
			{"the reader, as reader", reader, asReader(t, pool), nil},
			{"the owner, as reader", reader, pool, ErrCanWrite},
			{"the owner of an unmigrated database, as reader", reader, newDB(t), ErrCanWrite},
		}
		for _, tt := range tests {
			if err := tt.check(tt.login); !errors.Is(err, tt.want) {
				t.Errorf("%s = %v, want %v", tt.name, err, tt.want)
			}
		}
	})

	t.Run("a login given more is refused", func(t *testing.T) {
		tests := []struct {
			grant string
			check func(*pgxpool.Pool) error
			login *pgxpool.Pool
			want  error
		}{
			{"GRANT DELETE ON games TO ratings_admin", admin, asAdminLogin(t, pool), ErrAdminTooStrong},
			{"GRANT TRUNCATE ON games TO ratings_admin", admin, asAdminLogin(t, pool), ErrAdminTooStrong},
			{"GRANT DELETE ON players TO ratings_admin", admin, asAdminLogin(t, pool), ErrAdminTooStrong},
			{"GRANT DELETE ON rating_runs TO ratings_admin", admin, asAdminLogin(t, pool), ErrAdminTooStrong},
			{"GRANT CREATE ON SCHEMA public TO ratings_admin", admin, asAdminLogin(t, pool), ErrAdminTooStrong},
			{"GRANT INSERT ON games TO ratings_player", player, asPlayerLogin(t, pool), ErrPlayerLoginTooStrong},
			{"GRANT UPDATE ON players TO ratings_player", player, asPlayerLogin(t, pool), ErrPlayerLoginTooStrong},
			{"GRANT INSERT ON members TO ratings_player", player, asPlayerLogin(t, pool), ErrPlayerLoginTooStrong},
			{"GRANT UPDATE (tta_name) ON members TO ratings_player", player, asPlayerLogin(t, pool), ErrPlayerLoginTooStrong},
			{"GRANT UPDATE (banned) ON members TO ratings_player", player, asPlayerLogin(t, pool), ErrPlayerLoginTooStrong},
			{"GRANT DELETE ON logins TO ratings_player", player, asPlayerLogin(t, pool), ErrPlayerLoginTooStrong},
			{"GRANT DELETE ON accounts TO ratings_player", player, asPlayerLogin(t, pool), ErrPlayerLoginTooStrong},
			{"GRANT INSERT ON admins TO ratings_player", player, asPlayerLogin(t, pool), ErrPlayerLoginTooStrong},
			{"GRANT SELECT (email) ON members TO ratings_player", player, asPlayerLogin(t, pool), ErrPlayerLoginTooStrong},
			{"GRANT CREATE ON SCHEMA public TO ratings_player", player, asPlayerLogin(t, pool), ErrPlayerLoginTooStrong},
			{"GRANT EXECUTE ON FUNCTION link_by_email(bigint, timestamptz) TO ratings_player", player, asPlayerLogin(t, pool), ErrPlayerLoginTooStrong},
			{"GRANT EXECUTE ON FUNCTION fill_member_from_logins(bigint) TO ratings_player", player, asPlayerLogin(t, pool), ErrPlayerLoginTooStrong},
			{"GRANT EXECUTE ON FUNCTION enter_pending_sign_ups(bigint, timestamptz) TO ratings_player", player, asPlayerLogin(t, pool), ErrPlayerLoginTooStrong},
			{"GRANT INSERT ON refused_rows TO ratings_read", reader, asReader(t, pool), ErrCanWrite},
		}
		for _, tt := range tests {
			t.Run(tt.grant, func(t *testing.T) {
				if _, err := pool.Exec(ctx, tt.grant); err != nil {
					t.Fatalf("%s: %v", tt.grant, err)
				}
				err := tt.check(tt.login)
				revoke := strings.Replace(strings.Replace(tt.grant, "GRANT ", "REVOKE ", 1), " TO ", " FROM ", 1)
				if _, rerr := pool.Exec(ctx, revoke); rerr != nil {
					t.Fatalf("%s: %v", revoke, rerr)
				}
				if !errors.Is(err, tt.want) {
					t.Errorf("check after %q = %v, want %v", tt.grant, err, tt.want)
				}
				if err := tt.check(tt.login); err != nil {
					t.Errorf("check after %q = %v, want nil: the revoke should leave the login as it was", revoke, err)
				}
			})
		}
	})
}
