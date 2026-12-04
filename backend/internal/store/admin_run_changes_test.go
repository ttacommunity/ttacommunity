//go:build integration

package store

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// twoRuns adds two complete runs that are never published: the one compared against, then the one compared.
func twoRuns(t *testing.T, pool *pgxpool.Pool) (before, after int64) {
	t.Helper()
	return addRun(t, pool, "complete", time.Time{}), addRun(t, pool, "complete", time.Time{})
}

// setRunGames records how many games a run rated, in all formats and in the formats given (player count to games).
func setRunGames(t *testing.T, pool *pgxpool.Pool, run int64, games int, formats map[int]int) {
	t.Helper()
	exec(t, pool, "setting a run's games", "UPDATE rating_runs SET games = $2 WHERE run_id = $1", run, games)
	for format, n := range formats {
		exec(t, pool, "adding a format's games", "INSERT INTO run_format_counts (run_id, player_count, games, pairs) VALUES ($1, $2, $3, $3)", run, format, n)
	}
}

// addStanding places a player in a season's group of a series, in the group's division (its first word).
func addStanding(t *testing.T, pool *pgxpool.Pool, run int64, name, series string, season int, group string, place int, points float64) {
	t.Helper()
	exec(t, pool, "adding a standing", `INSERT INTO tournament_standings (run_id, series, season, division, group_label, place, points, games, placings, player_id)
		VALUES ($1, $2, $3, split_part($4, ' ', 1), $4, $5, $6, 6, '{}', $7)`, run, series, season, group, place, points, playerID(t, pool, name))
}

// addBoard puts a player on a series' medal board with gold medals and points.
func addBoard(t *testing.T, pool *pgxpool.Pool, run int64, name, series string, gold int, points float64) {
	t.Helper()
	exec(t, pool, "adding a board's row", `INSERT INTO tournament_boards (run_id, series, gold, silver, bronze, points, position, player_id)
		VALUES ($1, $2, $3, 0, 1, $4, 7, $5)`, run, series, gold, points, playerID(t, pool, name))
}

// addAchievements gives a player gold medals and accolades, and no titles.
func addAchievements(t *testing.T, pool *pgxpool.Pool, run int64, name string, gold int, accolades ...string) {
	t.Helper()
	exec(t, pool, "adding achievements", `INSERT INTO tournament_achievements (run_id, world_titles, international_titles, intermezzo_titles,
		royal_league_titles, gold, silver, bronze, accolades, player_id) VALUES ($1, 0, 0, 0, 0, $2, 0, 0, $3, $4)`,
		run, gold, accolades, playerID(t, pool, name))
}

// addTitle gives a player a current title and the reason for its badge.
func addTitle(t *testing.T, pool *pgxpool.Pool, run int64, name, title, reason string) {
	t.Helper()
	exec(t, pool, "adding a title", `INSERT INTO player_titles (run_id, title, title_count, badge_reason, player_id) VALUES ($1, $2, 1, $3, $4)`,
		run, title, reason, playerID(t, pool, name))
}

// addCommunityRank ranks a player in a community leaderboard edition, with points from 2 events.
func addCommunityRank(t *testing.T, pool *pgxpool.Pool, run int64, name, edition string, rank int, points float64) {
	t.Helper()
	exec(t, pool, "adding a community rank", `INSERT INTO community_rankings (run_id, edition, rank, points, events, player_id) VALUES ($1, $2, $3, $4, 2, $5)`,
		run, edition, rank, points, playerID(t, pool, name))
}

// addEditionPoints gives a player an event's points in a community edition, counted or not, as the engine computed them.
func addEditionPoints(t *testing.T, pool *pgxpool.Pool, run int64, name, edition, event string, points float64, counted bool) {
	t.Helper()
	exec(t, pool, "adding an event's community points", `INSERT INTO community_edition_points (run_id, edition, event, points, source, counted, player_id)
		VALUES ($1, $2, $3, $4, 'computed', $5, $6)`, run, edition, event, points, counted, playerID(t, pool, name))
}

// addTournamentRecord lists a player's record of a season's group, International's season 21 Silver 15, at position.
func addTournamentRecord(t *testing.T, pool *pgxpool.Pool, run int64, name string, position int, details string) {
	t.Helper()
	exec(t, pool, "adding a tournament record", `INSERT INTO tournament_records (run_id, position, tournament, season, division, placement,
		points, details, finish_date, career, series, series_division, player_id)
		VALUES ($1, $2, 'International Championship', 'Season 21', 'Silver 15', '2 / 7', '22 pts', $3, '2023-02-05', false,
		'international', 'Silver', $4)`, run, position, details, playerID(t, pool, name))
}

// addSeasonRecord records a player's season of a series in its top division, with points.
func addSeasonRecord(t *testing.T, pool *pgxpool.Pool, run int64, name, series string, season int, points float64) {
	t.Helper()
	exec(t, pool, "adding a season record", `INSERT INTO tournament_season_records (run_id, series, season, division, points, games,
		placings, last_date, first_match_id, player_id) VALUES ($1, $2, $3, 'Top', $4, 7, '{1,0,6}', '2025-11-13', 1, $5)`,
		run, series, season, points, playerID(t, pool, name))
}

// addYearRecord records a player's year in a format, with wins.
func addYearRecord(t *testing.T, pool *pgxpool.Pool, run int64, name string, format, year, wins int) {
	t.Helper()
	exec(t, pool, "adding a year record", `INSERT INTO player_year_records (run_id, player_count, year, opponents, wins, losses, draws,
		last_played, player_id) VALUES ($1, $2, $3, 9, $4, 2, 0, '2021-12-30', $5)`, run, format, year, wins, playerID(t, pool, name))
}

// addLegend places a player among the legends at position, with gold medals and nothing else.
func addLegend(t *testing.T, pool *pgxpool.Pool, run int64, name string, position, gold int) {
	t.Helper()
	exec(t, pool, "adding a legend", `INSERT INTO tournament_legends (run_id, position, world_titles, international_titles,
		intermezzo_titles, royal_league_titles, gold, silver, bronze, player_id) VALUES ($1, $2, 0, 0, 0, 0, $3, 0, 0, $4)`,
		run, position, gold, playerID(t, pool, name))
}

func TestRunChangesFindEachSectionsDifferenceAndNoOther(t *testing.T) {
	pool := shared(t)
	tests := []struct {
		name    string
		differ  func(t *testing.T, before, after int64, name func(string) string)
		section string
		want    func(name func(string) string) []RunChange
	}{
		{
			name: "a format's games",
			differ: func(t *testing.T, before, after int64, _ func(string) string) {
				setRunGames(t, pool, before, 30, map[int]int{2: 10, 3: 20})
				setRunGames(t, pool, after, 30, map[int]int{2: 10, 3: 21})
			},
			section: "counts",
			want: func(func(string) string) []RunChange {
				return []RunChange{{Where: "3-Player", What: "games", Before: ptr("20"), After: ptr("21")}}
			},
		},
		{
			name: "the games of all formats",
			differ: func(t *testing.T, before, after int64, _ func(string) string) {
				setRunGames(t, pool, before, 30, nil)
				setRunGames(t, pool, after, 31, nil)
			},
			section: "counts",
			want: func(func(string) string) []RunChange {
				return []RunChange{{Where: "All Formats", What: "games", Before: ptr("30"), After: ptr("31")}}
			},
		},
		{
			name: "a format's players, and one rated in a format only one run has",
			differ: func(t *testing.T, before, after int64, name func(string) string) {
				ensurePlayers(t, pool, name("Ann"), name("Bea"))
				addRating(t, pool, before, changesModel, 2, name("Ann"), nil, 1500)
				addRating(t, pool, after, changesModel, 2, name("Ann"), nil, 1500)
				addRating(t, pool, after, changesModel, 2, name("Bea"), nil, 1500)
				addRating(t, pool, after, changesModel, 4, name("Bea"), nil, 1500)
			},
			section: "counts",
			want: func(func(string) string) []RunChange {
				return []RunChange{
					{Where: "2-Player (Duel)", What: "players", Before: ptr("1"), After: ptr("2")},
					{Where: "4-Player", What: "players", After: ptr("1")},
				}
			},
		},
		{
			name: "a player's place and points in a season's group",
			differ: func(t *testing.T, before, after int64, name func(string) string) {
				addStanding(t, pool, before, name("Ann"), "international", 10, "Gold 1", 2, 10)
				addStanding(t, pool, after, name("Ann"), "international", 10, "Gold 1", 1, 12)
			},
			section: "results",
			want: func(name func(string) string) []RunChange {
				return []RunChange{
					{Player: name("Ann"), Where: "International season 10, Gold 1", What: "place", Before: ptr("2"), After: ptr("1")},
					{Player: name("Ann"), Where: "International season 10, Gold 1", What: "points", Before: ptr("10"), After: ptr("12")},
				}
			},
		},
		{
			name: "a standing only one run has",
			differ: func(t *testing.T, before, after int64, name func(string) string) {
				addStanding(t, pool, after, name("Bea"), "royal_league", 2, "Prince 2", 3, 9.5)
			},
			section: "results",
			want: func(name func(string) string) []RunChange {
				return []RunChange{
					{Player: name("Bea"), Where: "Royal League season 2, Prince 2", What: "place", After: ptr("3")},
					{Player: name("Bea"), Where: "Royal League season 2, Prince 2", What: "points", After: ptr("9.5")},
				}
			},
		},
		{
			name: "a series board's medals",
			differ: func(t *testing.T, before, after int64, name func(string) string) {
				addBoard(t, pool, before, name("Ann"), "intermezzo", 1, 33)
				addBoard(t, pool, after, name("Ann"), "intermezzo", 2, 33)
			},
			section: "results",
			want: func(name func(string) string) []RunChange {
				return []RunChange{{Player: name("Ann"), Where: "Intermezzo board", What: "gold", Before: ptr("1"), After: ptr("2")}}
			},
		},
		{
			name: "a player's achievements",
			differ: func(t *testing.T, before, after int64, name func(string) string) {
				addAchievements(t, pool, before, name("Ann"), 1, "1x International Champion")
				addAchievements(t, pool, after, name("Ann"), 1, "2025 World Champion", "1x International Champion")
			},
			section: "results",
			want: func(name func(string) string) []RunChange {
				return []RunChange{{
					Player: name("Ann"), Where: "Achievements", What: "accolades",
					Before: ptr("1x International Champion"), After: ptr("2025 World Champion; 1x International Champion"),
				}}
			},
		},
		{
			name: "a player's current title",
			differ: func(t *testing.T, before, after int64, name func(string) string) {
				addTitle(t, pool, before, name("Ann"), "S", "Played in Gold Season 3")
				addTitle(t, pool, after, name("Ann"), "G", "Played in Gold Season 3")
			},
			section: "titles",
			want: func(name func(string) string) []RunChange {
				return []RunChange{{Player: name("Ann"), Where: "Current title", What: "title", Before: ptr("S"), After: ptr("G")}}
			},
		},
		{
			name: "a player's title in a year, and a year only one run has",
			differ: func(t *testing.T, before, after int64, name func(string) string) {
				addYearlyTitle(t, pool, before, name("Ann"), 2024, "B")
				addYearlyTitle(t, pool, after, name("Ann"), 2024, "S")
				addYearlyTitle(t, pool, after, name("Ann"), 2025, "P")
			},
			section: "titles",
			want: func(name func(string) string) []RunChange {
				return []RunChange{
					{Player: name("Ann"), Where: "Title in 2024", What: "title", Before: ptr("B"), After: ptr("S")},
					{Player: name("Ann"), Where: "Title in 2025", What: "title", After: ptr("P")},
				}
			},
		},
		{
			name: "a player's peak title and its year",
			differ: func(t *testing.T, before, after int64, name func(string) string) {
				addPeakTitle(t, pool, before, name("Ann"), "S", 2024)
				addPeakTitle(t, pool, after, name("Ann"), "G", 2025)
			},
			section: "titles",
			want: func(name func(string) string) []RunChange {
				return []RunChange{
					{Player: name("Ann"), Where: "Peak title", What: "title", Before: ptr("S"), After: ptr("G")},
					{Player: name("Ann"), Where: "Peak title", What: "year", Before: ptr("2024"), After: ptr("2025")},
				}
			},
		},
		{
			name: "a player's rank and points in an edition",
			differ: func(t *testing.T, before, after int64, name func(string) string) {
				addCommunityRank(t, pool, before, name("Ann"), "2024", 3, 100)
				addCommunityRank(t, pool, after, name("Ann"), "2024", 2, 120)
			},
			section: "community_leaderboard",
			want: func(name func(string) string) []RunChange {
				return []RunChange{
					{Player: name("Ann"), Where: "Community 2024", What: "rank", Before: ptr("3"), After: ptr("2")},
					{Player: name("Ann"), Where: "Community 2024", What: "points", Before: ptr("100"), After: ptr("120")},
				}
			},
		},
		{
			name: "an event's points behind a player's edition, and whether it counted",
			differ: func(t *testing.T, before, after int64, name func(string) string) {
				addEditionPoints(t, pool, before, name("Ann"), "rolling 2025 Q3", "ic_33", 40, true)
				addEditionPoints(t, pool, after, name("Ann"), "rolling 2025 Q3", "ic_33", 60, true)
				addEditionPoints(t, pool, before, name("Ann"), "rolling 2025 Q3", "im_29", 42, false)
				addEditionPoints(t, pool, after, name("Ann"), "rolling 2025 Q3", "im_29", 42, true)
			},
			section: "community_leaderboard",
			want: func(name func(string) string) []RunChange {
				return []RunChange{
					{Player: name("Ann"), Where: "Community rolling 2025 Q3, International Season 33", What: "points", Before: ptr("40"), After: ptr("60")},
					{Player: name("Ann"), Where: "Community rolling 2025 Q3, Intermezzo Season 29", What: "counted", Before: ptr("no"), After: ptr("yes")},
				}
			},
		},
		{
			name: "a tournament record's details, though its position moved",
			differ: func(t *testing.T, before, after int64, name func(string) string) {
				addTournamentRecord(t, pool, before, name("Ann"), 1, "1 victories")
				addTournamentRecord(t, pool, after, name("Ann"), 2, "1 victory")
			},
			section: "records",
			want: func(name func(string) string) []RunChange {
				return []RunChange{{
					Player: name("Ann"), Where: "International Championship Season 21, Silver 15", What: "details",
					Before: ptr("1 victories"), After: ptr("1 victory"),
				}}
			},
		},
		{
			name: "a season record's points",
			differ: func(t *testing.T, before, after int64, name func(string) string) {
				addSeasonRecord(t, pool, before, name("Ann"), "royal_league", 6, 20)
				addSeasonRecord(t, pool, after, name("Ann"), "royal_league", 6, 23)
			},
			section: "records",
			want: func(name func(string) string) []RunChange {
				return []RunChange{{Player: name("Ann"), Where: "Royal League season 6 record", What: "points", Before: ptr("20"), After: ptr("23")}}
			},
		},
		{
			name: "a player's wins in a year",
			differ: func(t *testing.T, before, after int64, name func(string) string) {
				addYearRecord(t, pool, before, name("Ann"), 3, 2021, 3)
				addYearRecord(t, pool, after, name("Ann"), 3, 2021, 4)
			},
			section: "records",
			want: func(name func(string) string) []RunChange {
				return []RunChange{{Player: name("Ann"), Where: "3-Player, 2021", What: "wins", Before: ptr("3"), After: ptr("4")}}
			},
		},
		{
			name: "a legend's place and medals",
			differ: func(t *testing.T, before, after int64, name func(string) string) {
				addLegend(t, pool, before, name("Ann"), 2, 3)
				addLegend(t, pool, after, name("Ann"), 1, 4)
			},
			section: "records",
			want: func(name func(string) string) []RunChange {
				return []RunChange{
					{Player: name("Ann"), Where: "Legends", What: "position", Before: ptr("2"), After: ptr("1")},
					{Player: name("Ann"), Where: "Legends", What: "gold", Before: ptr("3"), After: ptr("4")},
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before, after := twoRuns(t, pool)
			name := names()
			tt.differ(t, before, after, name)
			want := tt.want(name)
			c, err := NewAdminStore(asAdminLogin(t, pool)).RunChanges(context.Background(), after, before)
			if err != nil {
				t.Fatalf("RunChanges(%d, %d): %v", after, before, err)
			}
			found := false
			for _, s := range c.Sections {
				if s.Section != tt.section {
					if s.Total != 0 || len(s.Rows) != 0 {
						t.Errorf("section %s = %d changes %+v, want none", s.Section, s.Total, s.Rows)
					}
					continue
				}
				found = true
				if s.Total != len(want) || !sameChanges(s.Rows, want) {
					t.Errorf("section %s = %d changes %s, want %s", s.Section, s.Total, showChanges(s.Rows), showChanges(want))
				}
			}
			if !found {
				t.Errorf("sections %+v have no %s", c.Sections, tt.section)
			}
		})
	}
}

func TestARunComparedWithItselfChangesNothing(t *testing.T) {
	pool := shared(t)
	name := names()
	run := addRun(t, pool, "complete", time.Time{})
	setRunGames(t, pool, run, 30, map[int]int{2: 10, 3: 20})
	ensurePlayers(t, pool, name("Ann"))
	addRating(t, pool, run, changesModel, 0, name("Ann"), nil, 1500)
	addRating(t, pool, run, changesModel, 2, name("Ann"), nil, 1500)
	addStanding(t, pool, run, name("Ann"), "international", 10, "Gold 1", 1, 12)
	addBoard(t, pool, run, name("Ann"), "international", 1, 33)
	addAchievements(t, pool, run, name("Ann"), 1, "1x International Champion")
	addTitle(t, pool, run, name("Ann"), "G", "Played in Gold Season 3")
	addYearlyTitle(t, pool, run, name("Ann"), 2024, "G")
	addPeakTitle(t, pool, run, name("Ann"), "G", 2024)
	addCommunityRank(t, pool, run, name("Ann"), "2024", 3, 100)
	addEditionPoints(t, pool, run, name("Ann"), "2024", "ic_33", 40, true)
	addTournamentRecord(t, pool, run, name("Ann"), 1, "1 victory")
	addSeasonRecord(t, pool, run, name("Ann"), "royal_league", 6, 20)
	addYearRecord(t, pool, run, name("Ann"), 3, 2021, 3)
	addLegend(t, pool, run, name("Ann"), 1, 4)

	c, err := NewAdminStore(asAdminLogin(t, pool)).RunChanges(context.Background(), run, run)
	if err != nil {
		t.Fatalf("RunChanges(%d, %d): %v", run, run, err)
	}
	if c.New != 0 || c.Gone != 0 || c.Moved1 != 0 || len(c.Biggest) != 0 {
		t.Errorf("ratings: %d new, %d gone, %d moved, biggest %+v, want no change", c.New, c.Gone, c.Moved1, c.Biggest)
	}
	var order []string
	for _, s := range c.Sections {
		order = append(order, s.Section)
	}
	if want := []string{"counts", "results", "titles", "community_leaderboard", "records"}; !slices.Equal(order, want) {
		t.Errorf("sections = %v, want %v in that order", order, want)
	}
	for _, s := range c.Sections {
		if s.Total != 0 || len(s.Rows) != 0 {
			t.Errorf("section %s = %d changes %s, want none", s.Section, s.Total, showChanges(s.Rows))
		}
	}
}

func sameChanges(got, want []RunChange) bool {
	return showChanges(got) == showChanges(want)
}

// showChanges writes changes out to compare and report, a missing value as "none".
func showChanges(cs []RunChange) string {
	value := func(v *string) string {
		if v == nil {
			return "none"
		}
		return *v
	}
	s := ""
	for _, c := range cs {
		s += "[" + c.Player + " | " + c.Where + " | " + c.What + " | " + value(c.Before) + " -> " + value(c.After) + "] "
	}
	return s
}
