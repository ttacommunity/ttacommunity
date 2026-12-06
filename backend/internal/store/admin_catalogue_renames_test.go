//go:build integration

package store

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func TestMoveSeasonTakesWhatIsKeptByItsLabel(t *testing.T) {
	tests := []struct {
		name, to, label string
		wantTo, wantAs  string
	}{
		{"renamed in place", "slow_burn", "4 (2026)", "slow_burn", "4 (2026)"},
		{"moved to another tournament, its label kept", "survivors_cup", "", "survivors_cup", "4"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool, b := catalogue(t)
			ctx := context.Background()
			addSampleGames(t, pool,
				game{b.n("Slow Burn S4 - The Top game 1"), b.n("slow_burn"), "4", "The Top", "", 1, day("2026-03-01")},
				game{b.n("Survivors Cup 1 game 1"), b.n("survivors_cup"), "1", "", "", 1, day("2026-03-01")},
			)
			from := b.n("slow_burn")
			exec(t, pool, "noting the season and its stage", `INSERT INTO tournament_season_notes (tournament, season, stage, note, source)
				VALUES ($1, '4', '', 'Season note.', 'admin'), ($1, '4', 'The Top', 'Stage note.', 'admin')`, from)
			exec(t, pool, "recording a quarter", `INSERT INTO community_quarters (tournament, season, year, quarter, source)
				VALUES ($1, '4', 2026, 2, 'tab')`, from)
			addPodiums(t, pool, podium{Cup: from, Season: "4", Place: 1, Player: b.n("ann"), Source: "CGE", Finished: day("2026-04-01")})
			exec(t, pool, "setting a podium", `INSERT INTO tournament_podium_overrides (tournament, season, place, player_id, note)
				SELECT $1, '4', 1, player_id, '' FROM players WHERE name = $2`, from, b.n("ann"))

			if err := NewAdminStore(asAdminLogin(t, pool)).MoveSeason(ctx, from, "4", b.n(tt.to), tt.label); err != nil {
				t.Fatalf("MoveSeason: %v", err)
			}

			to := b.n(tt.wantTo)
			for _, k := range []struct{ what, table, tournament string }{
				{"its note and its stage's", "tournament_season_notes", "tournament"},
				{"its quarter", "community_quarters", "tournament"},
				{"its cup podium", "tournament_cup_podiums", "cup"},
				{"its podium set in admin", "tournament_podium_overrides", "tournament"},
			} {
				var moved, left int
				if err := pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE `+k.tournament+` = $1 AND season = $2),
					count(*) FILTER (WHERE `+k.tournament+` = $3 AND season = '4' AND ($3 <> $1 OR $2 <> '4'))
					FROM `+k.table, to, tt.wantAs, from).Scan(&moved, &left); err != nil {
					t.Fatalf("counting %s: %v", k.what, err)
				}
				if moved == 0 || left != 0 {
					t.Errorf("%s: %d rows under %s %s and %d left under %s 4; want them all moved", k.what, moved, to, tt.wantAs, left, from)
				}
			}
		})
	}
}

func TestRenameStage(t *testing.T) {
	tests := []struct {
		name, stage, to       string
		want                  error
		wantLabels, wantNotes []string
	}{
		{"renamed, its note with it", "Stage 1", " Qualification ", nil, []string{"", "Qualification", "Stage 2"}, []string{"", "Qualification"}},
		{"the main stage named, the season's note kept", "", "Round 1", nil, []string{"Round 1", "Stage 1", "Stage 2"}, []string{"", "Stage 1"}},
		{"a name the season already uses", "Stage 1", "Stage 2", ErrStageExists, []string{"", "Stage 1", "Stage 2"}, []string{"", "Stage 1"}},
		{"no name", "Stage 1", " ", ErrBadStageLabel, []string{"", "Stage 1", "Stage 2"}, []string{"", "Stage 1"}},
		{"a name over 64 characters", "Stage 1", "Round 1 of the qualification stage, where every player plays one game", ErrBadStageLabel,
			[]string{"", "Stage 1", "Stage 2"}, []string{"", "Stage 1"}},
		{"no such stage", "Stage 9", "Round 9", ErrNoTournament, []string{"", "Stage 1", "Stage 2"}, []string{"", "Stage 1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool, b := catalogue(t)
			ctx := context.Background()
			slug := b.n("wimbledon")
			addSampleGames(t, pool,
				game{b.n("Wimbledon 2026 - group 1 game 1"), slug, "2026", "", "group 1", 1, day("2026-07-01")},
				game{b.n("Wimbledon 2026 Stage 1 - group 1 game 1"), slug, "2026", "Stage 1", "group 1", 1, day("2026-07-02")},
				game{b.n("Wimbledon 2026 Stage 2 - group 1 game 1"), slug, "2026", "Stage 2", "group 1", 1, day("2026-07-09")},
			)
			exec(t, pool, "noting the season and a stage", `INSERT INTO tournament_season_notes (tournament, season, stage, note, source)
				VALUES ($1, '2026', '', 'Season note.', 'admin'), ($1, '2026', 'Stage 1', 'Stage note.', 'admin')`, slug)

			err := NewAdminStore(asAdminLogin(t, pool)).RenameStage(ctx, slug, "2026", tt.stage, tt.to)
			if !errors.Is(err, tt.want) {
				t.Fatalf("RenameStage(%q, %q) = %v, want %v", tt.stage, tt.to, err, tt.want)
			}

			var labels, noted []string
			if err := pool.QueryRow(ctx, `SELECT array_agg(st.label ORDER BY st.label),
				(SELECT array_agg(stage ORDER BY stage) FROM tournament_season_notes WHERE tournament = $1 AND season = '2026')
				FROM stages st JOIN tournaments se USING (tournament_id) JOIN series s USING (series_id)
				WHERE s.slug = $1 AND se.label = '2026'`, slug).Scan(&labels, &noted); err != nil {
				t.Fatalf("reading the stages: %v", err)
			}
			if !slices.Equal(labels, tt.wantLabels) {
				t.Errorf("stages = %q, want %q", labels, tt.wantLabels)
			}
			if !slices.Equal(noted, tt.wantNotes) {
				t.Errorf("notes are on stages %q, want %q (\"\" is the season's own)", noted, tt.wantNotes)
			}
		})
	}
}

func TestChangeSeasonRenamesAfterEveryChangeNamingTheOldLabels(t *testing.T) {
	pool, b := catalogue(t)
	ctx := context.Background()
	slug := b.n("slow_burn")
	addSampleGames(t, pool, game{b.n("Slow Burn S1 game 1"), slug, "1", "Stage 1", "", 1, day("2024-03-01")})
	note, stageNote, rated := "Season note.", "Stage note.", false

	err := NewAdminStore(asAdminLogin(t, pool)).ChangeSeason(ctx, slug, "1", SeasonChange{
		Note: &note, Rated: &rated, StageNotes: map[string]string{"Stage 1": stageNote},
		StageLabels: map[string]string{"Stage 1": "Season 1"}, NewSeason: ptr("1 (2024)"),
	})
	if err != nil {
		t.Fatalf("ChangeSeason: %v", err)
	}

	var got []string
	if err := pool.QueryRow(ctx, `SELECT array_agg(x) FROM (
		SELECT 'season ' || se.label || ' rated ' || se.rated || ' stage ' || st.label AS x
		FROM series s JOIN tournaments se USING (series_id) JOIN stages st USING (tournament_id) WHERE s.slug = $1
		UNION ALL SELECT 'note ' || season || '|' || stage || '|' || note FROM tournament_season_notes WHERE tournament = $1) n`,
		slug).Scan(&got); err != nil {
		t.Fatalf("reading the season: %v", err)
	}
	slices.Sort(got)
	want := []string{"note 1 (2024)|Season 1|Stage note.", "note 1 (2024)||Season note.", "season 1 (2024) rated false stage Season 1"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
