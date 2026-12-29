//go:build integration

package store

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// newRuleset adds a ruleset for a top group and returns its id.
func newRuleset(t *testing.T, pool *pgxpool.Pool, name string) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(context.Background(), "INSERT INTO rulesets (name, podium) VALUES ($1, 'top_group') RETURNING ruleset_id", name).Scan(&id); err != nil {
		t.Fatalf("adding ruleset %s: %v", name, err)
	}
	return id
}

func TestARulesetNamesWhatUsesItAndGoesOnlyWhenNothingDoes(t *testing.T) {
	pool, b := catalogue(t)
	ctx := context.Background()
	slug := b.n("wimbledon")
	addSampleGames(t, pool,
		game{b.n("Wimbledon 1 game"), slug, "1", "Stage 1", "group 1", 1, day("2024-07-01")},
		game{b.n("Wimbledon 2 game"), slug, "2", "Stage 1", "group 1", 1, day("2025-07-01")})
	a := NewAdminStore(asAdminLogin(t, pool))
	all, one := newRuleset(t, pool, b.n("Whole tournament")), newRuleset(t, pool, b.n("One season"))
	name := adminTournament(t, a, slug).Name
	usedBy := func(id int64) string {
		t.Helper()
		list, err := a.Rulesets(ctx)
		if err != nil {
			t.Fatalf("Rulesets: %v", err)
		}
		i := slices.IndexFunc(list, func(r Ruleset) bool { return r.ID == id })
		if i < 0 {
			return "gone"
		}
		return strings.Join(list[i].UsedBy, ", ")
	}

	if err := a.SetTournament(ctx, slug, TournamentSettings{Ruleset: &all}); err != nil {
		t.Fatalf("SetTournament: %v", err)
	}
	if err := a.SetSeasonRuleset(ctx, slug, "2", one); err != nil {
		t.Fatalf("SetSeasonRuleset: %v", err)
	}
	if got, want := usedBy(all)+"|"+usedBy(one), name+"|"+name+" 2"; got != want {
		t.Errorf("used by = %q, want %q", got, want)
	}
	got := adminTournament(t, a, slug)
	own := map[string]*int64{}
	for _, se := range got.Seasons {
		own[se.Label] = se.Ruleset
	}
	if got.Ruleset == nil || *got.Ruleset != all || own["1"] != nil || own["2"] == nil || *own["2"] != one {
		t.Errorf("tournament's ruleset = %v, seasons' = %v; want %d, and %d for season 2 alone", got.Ruleset, own, all, one)
	}
	if err := a.RemoveRuleset(ctx, one); !errors.Is(err, ErrRulesetUsed) {
		t.Errorf("removing a season's ruleset: err = %v, want ErrRulesetUsed", err)
	}

	if err := a.SetSeasonRuleset(ctx, slug, "2", 0); err != nil {
		t.Fatalf("giving season 2 the tournament's again: %v", err)
	}
	if err := a.RemoveRuleset(ctx, one); err != nil || usedBy(one) != "gone" {
		t.Errorf("removing an unused ruleset: err = %v, used by %q; want it gone", err, usedBy(one))
	}
	if err := a.SetTournament(ctx, slug, TournamentSettings{Ruleset: new(int64)}); err != nil || adminTournament(t, a, slug).Ruleset != nil {
		t.Errorf("clearing the tournament's ruleset: err = %v, want none left", err)
	}
}

func TestARulesetIsRefusedWhereItCannotBeGiven(t *testing.T) {
	pool, b := catalogue(t)
	ctx := context.Background()
	cup := b.n("wimbledon")
	addSampleGames(t, pool,
		game{b.n("Wimbledon 1 game"), cup, "1", "Stage 1", "group 1", 1, day("2024-07-01")})
	a := NewAdminStore(asAdminLogin(t, pool))
	id := newRuleset(t, pool, b.n("Ladder"))
	const missing = int64(1) << 40
	tests := []struct {
		name string
		do   func() error
		want error
	}{
		{"no such ruleset for a tournament", func() error {
			m := missing
			return a.SetTournament(ctx, cup, TournamentSettings{Ruleset: &m})
		}, ErrNoRuleset},
		{"no such ruleset for a season", func() error { return a.SetSeasonRuleset(ctx, cup, "1", missing) }, ErrNoRuleset},
		{"no such season", func() error { return a.SetSeasonRuleset(ctx, cup, "9", id) }, ErrNoTournament},
		{"removing no such ruleset", func() error { return a.RemoveRuleset(ctx, missing) }, ErrNoRuleset},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.do(); !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestASeasonOfALeagueWithResultsRulesKeepsTheLeaguesRuleset(t *testing.T) {
	pool := alone(t) // only one series of a database may have the International's results rules
	ctx := context.Background()
	if _, err := pool.Exec(ctx, "WITH s AS (INSERT INTO series (slug, name, results_rules) VALUES ('international', 'International', 'international') RETURNING series_id) "+
		"INSERT INTO tournaments (series_id, label) SELECT series_id, '1' FROM s"); err != nil {
		t.Fatalf("adding the league: %v", err)
	}
	a := NewAdminStore(asAdminLogin(t, pool))
	if err := a.SetSeasonRuleset(ctx, "international", "1", newRuleset(t, pool, "Ladder")); !errors.Is(err, ErrLeagueRuleset) {
		t.Errorf("giving its season a ruleset: err = %v, want ErrLeagueRuleset", err)
	}
	if err := a.SetSeasonRuleset(ctx, "international", "1", 0); err != nil {
		t.Errorf("leaving it the league's: %v", err)
	}
}

func TestWhatARulesetMaySay(t *testing.T) {
	pool := shared(t)
	n := names()
	ctx := context.Background()
	a := NewAdminStore(asAdminLogin(t, pool))
	taken := n("Taken")
	newRuleset(t, pool, taken)
	const byWins = "wins, winsAmongLevel, fewerTimeouts, cultureAmongLevel"
	tests := []struct {
		name string
		r    Ruleset
		want error
	}{
		{"by matches, with no tiebreakers", Ruleset{Podium: "top_group", RankBy: "matches", Tiebreak2p: ptr(""), Tiebreak3pPlus: ptr(""), LevelPlaces: "shared"}, nil},
		{"by points, with CGE's tiebreakers", Ruleset{Podium: "final_stage", RankBy: "points", LevelPlaces: "open"}, nil},
		{"its own tiebreakers", Ruleset{Podium: "final_stage", RankBy: "points", Tiebreak2p: ptr("duelPositionsComparison, winnerScore"), Tiebreak3pPlus: ptr("winnerScore"), LevelPlaces: "open"}, nil},
		{"level players split by their wins", Ruleset{Podium: "top_group", RankBy: "points", Tiebreak2p: ptr(byWins), Tiebreak3pPlus: ptr(byWins), LevelPlaces: "shared"}, nil},
		{"teams placed", Ruleset{Podium: "teams", RankBy: "points", LevelPlaces: "open"}, nil},
		{"teams by matches won", Ruleset{Podium: "teams", RankBy: "matches", LevelPlaces: "open"}, ErrBadRuleset},
		{"teams by their points", Ruleset{Podium: "team_points", RankBy: "points", TeamTiebreaks: ptr("weakerPlayer, lastBoard"), LevelPlaces: "shared"}, nil},
		{"teams by their points, without saying what splits them", Ruleset{Podium: "team_points", RankBy: "points", LevelPlaces: "shared"}, ErrBadRuleset},
		{"teams split where a final places players", Ruleset{Podium: "final_stage", RankBy: "points", TeamTiebreaks: ptr(""), LevelPlaces: "shared"}, ErrBadRuleset},
		{"a name taken", Ruleset{Name: taken, Podium: "none", RankBy: "points", LevelPlaces: "open"}, ErrRulesetExists},
		{"no name", Ruleset{Name: " ", Podium: "none", RankBy: "points", LevelPlaces: "open"}, ErrBadRuleset},
		{"a tiebreaker the engine cannot apply", Ruleset{Podium: "top_group", RankBy: "points", Tiebreak2p: ptr("coinFlip"), Tiebreak3pPlus: ptr(""), LevelPlaces: "open"}, ErrBadRuleset},
		{"tiebreakers for two players only", Ruleset{Podium: "top_group", RankBy: "points", Tiebreak2p: ptr("winnerScore"), LevelPlaces: "open"}, ErrBadRuleset},
		{"by matches over every stage", Ruleset{Podium: "all_stages", RankBy: "matches", LevelPlaces: "open"}, ErrBadRuleset},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.r.Name == "" {
				tt.r.Name = n(tt.name[:min(len(tt.name), 40)])
			}
			if _, err := a.AddRuleset(ctx, tt.r); !errors.Is(err, tt.want) {
				t.Errorf("AddRuleset(%+v): err = %v, want %v", tt.r, err, tt.want)
			}
		})
	}
}
