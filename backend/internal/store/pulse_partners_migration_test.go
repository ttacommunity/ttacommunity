//go:build integration

package store

import (
	"context"
	"slices"
	"strconv"
	"testing"

	"github.com/pressly/goose/v3"
)

func TestMigration129KeepsPartnersDownAndUp(t *testing.T) {
	pool := migrated(t) // moves its own database to 128 and back
	ctx := context.Background()
	step := func(to int64) {
		t.Helper()
		if err := withRatingsMigrations(pool, func(p *goose.Provider) error {
			cur, err := p.GetDBVersion(ctx)
			if err != nil {
				return err
			}
			if cur > to {
				_, err = p.DownTo(ctx, to)
			} else {
				_, err = p.UpTo(ctx, to)
			}
			return err
		}); err != nil {
			t.Fatalf("migrating to %d: %v", to, err)
		}
	}
	step(128)
	var ann, ben, cy, linked int64
	q := func(dst *int64, sql string, args ...any) {
		t.Helper()
		if err := pool.QueryRow(ctx, sql, args...).Scan(dst); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	q(&linked, "INSERT INTO players (name) VALUES ('BenLinked') RETURNING player_id")
	q(&ann, "INSERT INTO members (tta_name, zone) VALUES ('AnnM', 'UTC') RETURNING member_id")
	q(&ben, "INSERT INTO members (tta_name, zone, player_id) VALUES ('BenM', 'UTC', $1) RETURNING member_id", linked)
	q(&cy, "INSERT INTO members (tta_name, zone) VALUES ('CyNoPlayer', 'UTC') RETURNING member_id")
	exec(t, pool, "ann's partners: ben (linked), cy (no player)",
		"INSERT INTO pulse_preferences (member_id, modes, fallback_modes, partner_member_ids) VALUES ($1, ARRAY['2v2_fixed'], ARRAY['1v1'], ARRAY[$2::bigint, $3::bigint])", ann, ben, cy)
	exec(t, pool, "cy's only partner: ann (no player)",
		"INSERT INTO pulse_preferences (member_id, modes, partner_member_ids) VALUES ($1, ARRAY['2v2_fixed'], ARRAY[$2::bigint])", cy, ann)

	step(129)
	var partners []int64
	var modes []string
	if err := pool.QueryRow(ctx, "SELECT partner_player_ids, modes || fallback_modes FROM pulse_preferences WHERE member_id = $1", ann).Scan(&partners, &modes); err != nil {
		t.Fatalf("ann after 129: %v", err)
	}
	if !slices.Equal(partners, []int64{linked}) || !slices.Equal(modes, []string{"2v2_fixed", "1v1"}) {
		t.Errorf("ann's partners and modes after 129 = %v %v, want [%d] (cy has no player) and both modes", partners, modes, linked)
	}
	if rows := rowsOf(t, pool, "SELECT 1 FROM pulse_preferences WHERE member_id = "+strconv.FormatInt(cy, 10)); len(rows) != 0 {
		t.Errorf("cy's preferences after 129 = %d rows, want none: no partner resolved and no mode left", len(rows))
	}

	step(128)
	if err := pool.QueryRow(ctx, "SELECT partner_member_ids FROM pulse_preferences WHERE member_id = $1", ann).Scan(&partners); err != nil {
		t.Fatalf("ann after going down: %v", err)
	}
	if !slices.Equal(partners, []int64{ben}) {
		t.Errorf("ann's partners after going down = %v, want [%d]", partners, ben)
	}
	step(129)
}
