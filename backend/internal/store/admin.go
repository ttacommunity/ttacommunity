// Admins and organisers, and the audit of what they change, through the API's admin login.

package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The levels a person can hold, highest first: each can do all that the levels below it can. A tester never
// enters admin.
const (
	RoleOwner     = "owner"
	RoleAdmin     = "admin"
	RoleOrganiser = "organiser"
	RoleTester    = "tester"
)

// levels are the levels, lowest first.
var levels = []string{RoleTester, RoleOrganiser, RoleAdmin, RoleOwner}

// AtLeast reports whether role is level or above it. No role, or one that is not a level, is below them all.
func AtLeast(role, level string) bool {
	held, wanted := slices.Index(levels, role), slices.Index(levels, level)
	return held >= 0 && wanted >= 0 && held >= wanted
}

// ErrNotAdmin means the Discord id is in no admin role.
var ErrNotAdmin = errors.New("not an admin or organiser")

// Admin is one person allowed into admin, by Discord id, with their role. A person is listed when added in
// admin or by the load job, and otherwise known only by the Discord server role that lets them in.
type Admin struct {
	DiscordID string
	Name      string
	Role      string
}

// AdminStore reads admins and writes the audit, as the ratings_admin login.
type AdminStore struct {
	pool     conn          // the admin login's pool, or a transaction begun on it by InTx
	snapshot *pgxpool.Pool // exports begin their own read-only snapshot, so they need the pool itself
}

// conn is what the store's statements run on: a *pgxpool.Pool or a pgx.Tx.
type conn interface {
	Begin(ctx context.Context) (pgx.Tx, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// NewAdminStore returns a store on the admin login's pool.
func NewAdminStore(pool *pgxpool.Pool) *AdminStore {
	return &AdminStore{pool: pool, snapshot: pool}
}

// InTx runs fn with a store whose statements are all in one transaction, committed only when fn returns nil.
// The store's own transactions inside it become savepoints, so a change and its Audit commit together.
func (a *AdminStore) InTx(ctx context.Context, fn func(tx *AdminStore) error) error {
	return pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		return fn(&AdminStore{pool: tx, snapshot: a.snapshot})
	})
}

// Admin returns the listed admin with this Discord id, or ErrNotAdmin: a person known only by their Discord
// role is not let in by their row.
func (a *AdminStore) Admin(ctx context.Context, discordID string) (Admin, error) {
	got := Admin{DiscordID: discordID}
	err := a.pool.QueryRow(ctx, "SELECT name, role FROM admins WHERE discord_id = $1 AND source = 'list'", discordID).Scan(&got.Name, &got.Role)
	if errors.Is(err, pgx.ErrNoRows) {
		return Admin{}, ErrNotAdmin
	}
	if err != nil {
		return Admin{}, fmt.Errorf("reading an admin: %w", err)
	}
	return got, nil
}

// SeenByRole records the person a Discord role lets in as x.Role, under x.Name, so the audit log can name them.
// A listed person's row is left as it is.
func (a *AdminStore) SeenByRole(ctx context.Context, x Admin) error {
	if _, err := a.pool.Exec(ctx, `
		INSERT INTO admins (discord_id, name, role, source) VALUES ($1, $2, $3, 'role')
		ON CONFLICT (discord_id) DO UPDATE SET name = excluded.name, role = excluded.role
		WHERE admins.source = 'role' AND (admins.name, admins.role) IS DISTINCT FROM (excluded.name, excluded.role)`,
		x.DiscordID, x.Name, x.Role); err != nil {
		return fmt.Errorf("recording an admin by role: %w", err)
	}
	return nil
}

// ForgetRole removes the record of a person whose Discord role no longer lets them in; a listed person stays.
func (a *AdminStore) ForgetRole(ctx context.Context, discordID string) error {
	if _, err := a.pool.Exec(ctx, "DELETE FROM admins WHERE discord_id = $1 AND source = 'role'", discordID); err != nil {
		return fmt.Errorf("forgetting an admin by role: %w", err)
	}
	return nil
}

// FollowRoles makes the admins table hold exactly people, the levels a Discord server's roles give: each is
// recorded by role, over a listed row of theirs, and every other row goes, listed ones too, so the site and the
// database's own checks follow Discord. It is one transaction, skipped while another api makes it.
func (a *AdminStore) FollowRoles(ctx context.Context, people []Admin) error {
	ids, names, roles := make([]string, len(people)), make([]string, len(people)), make([]string, len(people))
	for i, p := range people {
		ids[i], names[i], roles[i] = p.DiscordID, p.Name, p.Role
	}
	return pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		var mine bool
		if err := tx.QueryRow(ctx, "SELECT pg_try_advisory_xact_lock(hashtext('admins_roles'))").Scan(&mine); err != nil || !mine {
			if err != nil {
				return fmt.Errorf("following the Discord roles: %w", err)
			}
			return nil
		}
		if _, err := tx.Exec(ctx, "DELETE FROM admins WHERE discord_id <> ALL($1)", ids); err != nil {
			return fmt.Errorf("following the Discord roles: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO admins (discord_id, name, role, source)
			SELECT id, name, role, 'role' FROM unnest($1::text[], $2::text[], $3::text[]) AS p(id, name, role)
			ON CONFLICT (discord_id) DO UPDATE SET name = excluded.name, role = excluded.role, source = 'role'
			WHERE (admins.name, admins.role, admins.source) IS DISTINCT FROM (excluded.name, excluded.role, excluded.source)`,
			ids, names, roles); err != nil {
			return fmt.Errorf("following the Discord roles: %w", err)
		}
		return nil
	})
}

// Audit records that discordID did action to target, with detail as JSON.
func (a *AdminStore) Audit(ctx context.Context, discordID, action, target string, detail any) error {
	b, err := json.Marshal(detail)
	if err != nil {
		return fmt.Errorf("auditing %s: %w", action, err)
	}
	if _, err := a.pool.Exec(ctx, "INSERT INTO admin_audit (discord_id, action, target, detail) VALUES ($1, $2, $3, $4)",
		discordID, action, target, b); err != nil {
		return fmt.Errorf("auditing %s: %w", action, err)
	}
	return nil
}

// AddAdmin lists a person with an admin role, or updates theirs, as the database owner (the load job). The
// table's checks refuse a bad row.
func AddAdmin(ctx context.Context, pool *pgxpool.Pool, a Admin) error {
	if _, err := pool.Exec(ctx, `
		INSERT INTO admins (discord_id, name, role) VALUES ($1, $2, $3)
		ON CONFLICT (discord_id) DO UPDATE SET name = excluded.name, role = excluded.role, source = 'list'`,
		a.DiscordID, a.Name, a.Role); err != nil {
		return fmt.Errorf("adding an admin: %w", err)
	}
	return nil
}

// ErrAdminTooStrong means the admin login could change games, players or runs, or create tables.
var ErrAdminTooStrong = errors.New("the admin login can change more than admin edits")

// CheckLimits returns ErrAdminTooStrong if the pool's role is a superuser, can create tables, or can delete
// games, players or runs. The API calls it at start, so a misconfigured login refuses to serve. Admin writes
// games (blitz results) and may later void a game or ban a player: states and flags, never a delete.
func (a *AdminStore) CheckLimits(ctx context.Context) error {
	var tooStrong bool
	err := a.pool.QueryRow(ctx, `
		SELECT (SELECT rolsuper FROM pg_roles WHERE rolname = current_user)
			OR has_schema_privilege('public', 'CREATE')
			OR has_table_privilege('games', 'DELETE, TRUNCATE')
			OR has_table_privilege('players', 'DELETE, TRUNCATE')
			OR has_table_privilege('rating_runs', 'DELETE, TRUNCATE')`).Scan(&tooStrong)
	if err != nil {
		return fmt.Errorf("checking the admin login's privileges: %w", err)
	}
	if tooStrong {
		return ErrAdminTooStrong
	}
	return nil
}

// Admins returns everyone listed in admin, by name.
func (a *AdminStore) Admins(ctx context.Context) ([]Admin, error) {
	rows, err := a.pool.Query(ctx, "SELECT discord_id, name, role FROM admins WHERE source = 'list' ORDER BY name, discord_id")
	if err != nil {
		return nil, fmt.Errorf("listing admins: %w", err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Admin])
	if err != nil {
		return nil, fmt.Errorf("listing admins: %w", err)
	}
	return got, nil
}

// ErrLastAdmin means the change would leave admin without anyone in the admin role.
var ErrLastAdmin = errors.New("admin must keep at least one admin")

// keepingAnAdmin runs change in a transaction that holds the listed admins' rows, and undoes it with
// ErrLastAdmin if it would take the list from at least one admin to none.
func (a *AdminStore) keepingAnAdmin(ctx context.Context, change func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT discord_id FROM admins WHERE role IN ('owner', 'admin') AND source = 'list' FOR UPDATE")
		if err != nil {
			return fmt.Errorf("holding the admins: %w", err)
		}
		held, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return fmt.Errorf("holding the admins: %w", err)
		}
		if err := change(tx); err != nil {
			return err
		}
		var left int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM admins WHERE role IN ('owner', 'admin') AND source = 'list'").Scan(&left); err != nil {
			return fmt.Errorf("counting admins: %w", err)
		}
		return lastAdminRefusal(len(held), left)
	})
}

// SetAdmin lists a person in admin or changes their name and role, as the admin login. The table's checks refuse
// a bad row; demoting the last admin is ErrLastAdmin.
func (a *AdminStore) SetAdmin(ctx context.Context, x Admin) error {
	return a.keepingAnAdmin(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO admins (discord_id, name, role) VALUES ($1, $2, $3)
			ON CONFLICT (discord_id) DO UPDATE SET name = excluded.name, role = excluded.role, source = 'list'`,
			x.DiscordID, x.Name, x.Role); err != nil {
			return fmt.Errorf("setting an admin: %w", err)
		}
		return nil
	})
}

// RemoveAdmin takes a person off admin's list. It returns ErrNotAdmin if they were not on it, and
// ErrLastAdmin for the last admin.
func (a *AdminStore) RemoveAdmin(ctx context.Context, discordID string) error {
	return a.keepingAnAdmin(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "DELETE FROM admins WHERE discord_id = $1 AND source = 'list'", discordID)
		if err != nil {
			return fmt.Errorf("removing an admin: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotAdmin
		}
		return nil
	})
}

// lastAdminRefusal refuses a change that leaves no admin where there were held before it.
func lastAdminRefusal(held, left int) error {
	if held > 0 && left == 0 {
		return ErrLastAdmin
	}
	return nil
}
