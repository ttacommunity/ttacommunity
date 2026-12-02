//go:build integration

package store

import (
	"context"
	"errors"
	"testing"
)

func TestAdminFindsAnAddedAdminAndNoOneElse(t *testing.T) {
	pool := shared(t)
	ctx := context.Background()
	owner := Admin{DiscordID: snowflake(), Name: "Owner", Role: RoleAdmin}
	if err := AddAdmin(ctx, pool, owner); err != nil {
		t.Fatalf("AddAdmin: %v", err)
	}
	a := NewAdminStore(asAdminLogin(t, pool))

	got, err := a.Admin(ctx, owner.DiscordID)
	if err != nil || got != owner {
		t.Errorf("Admin(owner) = %+v, %v; want the owner as admin", got, err)
	}
	if _, err := a.Admin(ctx, snowflake()); !errors.Is(err, ErrNotAdmin) {
		t.Errorf("Admin(stranger) error = %v, want ErrNotAdmin", err)
	}
}

func TestAddAdminRefusesABadRowOrRole(t *testing.T) {
	pool := shared(t)
	for _, a := range []Admin{
		{DiscordID: "not-an-id", Name: "X", Role: RoleAdmin},
		{DiscordID: snowflake(), Name: "", Role: RoleAdmin},
		{DiscordID: snowflake(), Name: "X", Role: "superuser"},
	} {
		if err := AddAdmin(context.Background(), pool, a); err == nil {
			t.Errorf("AddAdmin(%+v): nil error, want a refusal", a)
		}
	}
}

func TestAChangeStandsOnlyWithItsAudit(t *testing.T) {
	t.Parallel()
	t.Run("a change stands only with its audit", func(t *testing.T) {
		pool := shared(t)
		n := names()
		a := NewAdminStore(asAdminLogin(t, pool))
		tests := []struct {
			name      string
			label     string
			detail    any
			cancel    bool // the request is given up between the change and its audit
			wantStand bool
		}{
			{name: "the audit is written", label: n("Kept"), detail: map[string]any{}, wantStand: true},
			{name: "the database refuses the audit row", label: n("Refused"), detail: map[string]string{"note": "a\x00b"}},
			{name: "the request is given up before the audit", label: n("Given up"), detail: map[string]any{}, cancel: true},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				err := a.InTx(ctx, func(tx *AdminStore) error {
					if _, err := tx.AddBadge(ctx, Badge{Label: tt.label}); err != nil {
						return err
					}
					if tt.cancel {
						cancel()
					}
					return tx.Audit(ctx, snowflake(), "badge.add", tt.label, tt.detail)
				})
				if (err == nil) != tt.wantStand {
					t.Errorf("InTx err = %v, want the change to stand %v", err, tt.wantStand)
				}
				var badges, audits int
				if err := pool.QueryRow(context.Background(), `
					SELECT (SELECT count(*) FROM badges WHERE label = $1), (SELECT count(*) FROM admin_audit WHERE target = $1)`,
					tt.label).Scan(&badges, &audits); err != nil {
					t.Fatal(err)
				}
				if want := map[bool]int{true: 1, false: 0}[tt.wantStand]; badges != want || audits != want {
					t.Errorf("badges = %d, audit rows = %d; want %d of each", badges, audits, want)
				}
			})
		}
	})

	t.Run("audit records who did what", func(t *testing.T) {
		pool := shared(t)
		ctx := context.Background()
		a := NewAdminStore(asAdminLogin(t, pool))
		id, slug := snowflake(), unique("worlds")

		if err := a.Audit(ctx, id, "tournament.visible", slug, map[string]any{"visible": true}); err != nil {
			t.Fatalf("Audit: %v", err)
		}
		var who, action, target, detail string
		if err := pool.QueryRow(ctx, "SELECT discord_id, action, target, detail::text FROM admin_audit WHERE target = $1", slug).Scan(&who, &action, &target, &detail); err != nil {
			t.Fatal(err)
		}
		if who != id || action != "tournament.visible" || target != slug || detail != `{"visible": true}` {
			t.Errorf("audit row = %s %s %s %s", who, action, target, detail)
		}
	})
}
