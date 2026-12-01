//go:build integration

package store

import (
	"context"
	"slices"
	"testing"

	"github.com/pressly/goose/v3"
)

func TestMigrationThreeNamesSlowBurnsLevelsAndRenamesItsStages(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	down := func(to int64) {
		t.Helper()
		if err := withRatingsMigrations(pool, func(p *goose.Provider) error { _, err := p.DownTo(ctx, to); return err }); err != nil {
			t.Fatalf("migrating down to %d: %v", to, err)
		}
	}
	down(2)
	for _, q := range []string{
		`INSERT INTO tournaments (slug, name, original_name, kind) VALUES ('slow_burn', 'Slow Burn', 'Slow Burn', 'cup'), ('wimbledon', 'Wimbledon', 'Wimbledon', 'cup')`,
		`INSERT INTO tournament_seasons (tournament_id, label) SELECT tournament_id, l FROM tournaments, (VALUES ('1 (2024)'), ('2 (2026)')) v(l) WHERE slug = 'slow_burn'`,
		`INSERT INTO tournament_seasons (tournament_id, label) SELECT tournament_id, '2024' FROM tournaments WHERE slug = 'wimbledon'`,
		`INSERT INTO tournament_stages (season_id, label, original_name) SELECT season_id, st, st FROM tournament_seasons,
		   (VALUES ('Stage 1'), ('Stage 15'), ('Final')) v(st)`,
		`INSERT INTO tournament_season_notes (tournament, season, stage, note, source) VALUES ('slow_burn', '1 (2024)', 'Stage 15', 'the final', 'test')`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("building the old shape: %v\n%s", err, q)
		}
	}
	stages := `SELECT concat_ws('|', t.slug, se.label, st.label, st.original_name) FROM tournament_stages st
		JOIN tournament_seasons se USING (season_id) JOIN tournaments t USING (tournament_id) ORDER BY 1`

	if err := migrateRatingsTo(ctx, pool, 3); err != nil {
		t.Fatalf("migrateRatingsTo(3): %v", err)
	}
	want := []string{
		"slow_burn|1 (2024)|Final|Final", "slow_burn|1 (2024)|Season 1|Season 1", "slow_burn|1 (2024)|Season 15|Season 15",
		"slow_burn|2 (2026)|Final|Final", "slow_burn|2 (2026)|Season 1|Season 1", "slow_burn|2 (2026)|Season 15|Season 15",
		"wimbledon|2024|Final|Final", "wimbledon|2024|Stage 1|Stage 1", "wimbledon|2024|Stage 15|Stage 15",
	}
	if got := slices.Sorted(slices.Values(rowsOf(t, pool, stages))); !slices.Equal(got, slices.Sorted(slices.Values(want))) {
		t.Errorf("stages = %q, want %q", got, want)
	}
	if got := rowsOf(t, pool, `SELECT concat_ws('|', slug, season_name, stage_name) FROM tournaments ORDER BY slug`); !slices.Equal(got, []string{"slow_burn|Edition|Season", "wimbledon||"}) {
		t.Errorf("names = %q, want Slow Burn's set and Wimbledon's default", got)
	}
	if got := rowsOf(t, pool, `SELECT stage FROM tournament_season_notes`); !slices.Equal(got, []string{"Season 15"}) {
		t.Errorf("note's stage = %q, want Season 15", got)
	}

	down(2)
	if got := rowsOf(t, pool, `SELECT stage FROM tournament_season_notes`); !slices.Equal(got, []string{"Stage 15"}) {
		t.Errorf("after down, note's stage = %q, want Stage 15", got)
	}
	if got := rowsOf(t, pool, stages+" LIMIT 1"); len(got) != 1 || got[0] != "slow_burn|1 (2024)|Final|Final" {
		t.Errorf("after down, first stage = %q", got)
	}
}

func TestMigration64GroupsTheCircuitsAndItsDownUngroupsThem(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	down := func(to int64) {
		t.Helper()
		if err := withRatingsMigrations(pool, func(p *goose.Provider) error { _, err := p.DownTo(ctx, to); return err }); err != nil {
			t.Fatalf("migrating down to %d: %v", to, err)
		}
	}
	down(63)
	for _, q := range []string{
		`INSERT INTO series (slug, name, original_name, kind, is_group) VALUES ('grand_slams', 'Grand Slams', 'Grand Slams', 'group', true), ('other', 'Other', 'Other', 'group', true)`,
		`INSERT INTO series (slug, name) VALUES ('wimbledon', 'Wimbledon'), ('survivors_cup', 'Survivors Cup'), ('slow_burn', 'Slow Burn'),
		   ('eiffel_tower', 'Eiffel Tower'), ('mercurial_ladder', 'Mercurial Ladder'), ('sodium_ladder', 'Sodium Ladder'),
		   ('transcontinental_ladder', 'Transcontinental Ladder')`,
		`UPDATE series SET parent_id = (SELECT series_id FROM series WHERE slug = 'grand_slams') WHERE slug = 'wimbledon'`,
		`UPDATE series SET parent_id = (SELECT series_id FROM series WHERE slug = 'other') WHERE slug = 'slow_burn'`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("building the old shape: %v\n%s", err, q)
		}
	}
	tree := `SELECT concat_ws('|', s.slug, s.name, p.slug, s.description <> '') FROM series s LEFT JOIN series p ON p.series_id = s.parent_id ORDER BY s.slug`
	before := rowsOf(t, pool, tree)
	imported := `SELECT original_name FROM series WHERE slug = 'grand_slams'`

	if err := migrateRatingsTo(ctx, pool, 64); err != nil {
		t.Fatalf("migrateRatingsTo(64): %v", err)
	}
	want := []string{
		"eiffel_tower|Eiffel Tower|grand_slams|f", "grand_slams|Grand Slams & Championship Cups|f",
		"ladders|Competitive Ladders (Mercurial, Sodium & Transcontinental)|f", "mercurial_ladder|Mercurial Ladder|ladders|f",
		"other|Other|f", "slow_burn|Slow Burn|other|f", "sodium_ladder|Sodium Ladder|ladders|f",
		"survivors_cup|Survivors Cup|grand_slams|f", "transcontinental_ladder|Transcontinental Ladder|ladders|f",
		"wimbledon|Wimbledon|grand_slams|f",
	}
	if got := rowsOf(t, pool, tree); !slices.Equal(got, want) {
		t.Errorf("after the migration, series (slug|name|group|described) = %q\nwant %q (a cup already in another group stays there)", got, want)
	}
	if got := rowsOf(t, pool, imported); !slices.Equal(got, []string{"Grand Slams & Championship Cups"}) {
		t.Errorf("grand_slams imported as %q, want its new name, so admin shows no old one", got)
	}
	briefs := `SELECT slug FROM series WHERE format_summary <> '' ORDER BY 1`
	wantBriefs := []string{"eiffel_tower", "mercurial_ladder", "slow_burn", "sodium_ladder", "survivors_cup", "transcontinental_ladder", "wimbledon"}
	if got := rowsOf(t, pool, briefs); !slices.Equal(got, wantBriefs) {
		t.Errorf("tournaments with a format in brief = %q, want %q", got, wantBriefs)
	}
	pages := `SELECT tournament FROM tournament_cards WHERE tournament IN ('grand_slams', 'ladders') AND summary <> '' ORDER BY 1`
	if got := rowsOf(t, pool, pages); !slices.Equal(got, []string{"grand_slams", "ladders"}) {
		t.Errorf("circuits with a card = %q, want both", got)
	}

	down(63)
	if got := rowsOf(t, pool, tree); !slices.Equal(got, before) {
		t.Errorf("after the Down, series = %q\nwant as before %q", got, before)
	}
	if got := rowsOf(t, pool, pages); len(got) != 0 {
		t.Errorf("after the Down, circuits with a card = %q, want none", got)
	}
	if got := rowsOf(t, pool, imported); !slices.Equal(got, []string{"Grand Slams"}) {
		t.Errorf("after the Down, grand_slams imported as %q, want Grand Slams again", got)
	}
}
