//go:build integration

package store

import (
	"context"
	"strconv"
	"testing"
)

func TestPlayerResultsCountThePlayedGamesOfAnEdition(t *testing.T) {
	pool := shared(t)
	b := build(pool, "player results")
	run := publishedRun(t, pool)
	cup, ann, bob := b.n("wimbledon"), b.n("ann"), b.n("bob2")
	sample := func(season, name string, number int, on string) game {
		return game{b.n(season + " " + name), cup, season, "Round 1", "group 1", number, day(on)}
	}
	addSampleGames(t, pool,
		sample("2024", "won", 1, "2024-01-05"), sample("2024", "shared", 2, "2024-01-06"), sample("2024", "lost", 3, "2024-01-07"),
		sample("2024", "unplayed", 4, "2024-01-08"), sample("2024", "tiebreak", 5, "2024-01-06"), sample("2025", "lost", 1, "2025-01-05"))
	setSeats(t, pool, b.n("2024 won"), Seat{ann, 9}, Seat{bob, 5})
	setSeats(t, pool, b.n("2024 shared"), Seat{ann, 9}, Seat{bob, 9})
	setGameState(t, pool, b.n("2024 unplayed"), "never_played")
	exec(t, pool, "marking a tiebreak", `
		INSERT INTO tournament_games (run_id, match_id, series, season, name_season, tiebreak)
		SELECT $1, game_id, $2, 2024, 2024, true FROM games WHERE name = $3`, run, cup, b.n("2024 tiebreak"))
	exec(t, pool, "running 2025", `
		UPDATE stages st SET cge_state = 'running' FROM tournaments t JOIN series s USING (series_id)
		WHERE st.tournament_id = t.tournament_id AND s.slug = $1 AND t.label = '2025'`, cup)
	exec(t, pool, "ranking ann", `
		INSERT INTO player_period_ranks (run_id, player_id, period_date, rank)
		SELECT $1, player_id, '2023-12-31', 4 FROM players WHERE name = $2`, run, ann)
	withSpans(t, pool, run)

	name, got, err := NewRatingsReader(asReader(t, pool)).PlayerResults(context.Background(), run, ann)
	if err != nil || name != ann || len(got) != 2 {
		t.Fatalf("PlayerResults = %q, %+v, %v; want %s's 2 editions", name, got, err, ann)
	}
	if r := got[0]; r.Edition != "2025" || r.Finished != nil {
		t.Errorf("first result = %s finished %v, want 2025 still running", r.Edition, r.Finished)
	}
	r := got[1]
	if r.Games != 3 {
		t.Errorf("2024 = %d games, want 3 without the unplayed game and the tiebreak", r.Games)
	}
	if r.Finished == nil || !r.Finished.Equal(day("2024-01-07")) || !samePtr(r.Rank, ptr(4)) {
		t.Errorf("2024 finished %v at rank %v, want 2024-01-07 at rank 4", r.Finished, orNone(r.Rank))
	}
}

func TestADivisionsLevelCountsFromTheTopOfItsSeason(t *testing.T) {
	pool := shared(t)
	b := build(pool, "division levels")
	run := publishedRun(t, pool)
	league, ann, bob := b.n("duel_curve"), b.n("ann"), b.n("bob")
	addSampleGames(t, pool,
		game{b.n("early"), league, "1", "", "Division 2 1", 1, day("2024-01-05")},
		game{b.n("late"), league, "2", "", "Gold 1", 1, day("2025-01-05")})
	setSeats(t, pool, b.n("early"), Seat{ann, 9}, Seat{bob, 5})
	setSeats(t, pool, b.n("late"), Seat{ann, 9}, Seat{bob, 5})
	exec(t, pool, "ordering the divisions", `UPDATE series SET kind = 'league', divisions = '{Grandmaster,Master,Gold,Division 1,Division 2}', division_tiers = '{1,2,3,1,2}' WHERE slug = $1`, league)
	exec(t, pool, "adding standings", `
		INSERT INTO tournament_standings (run_id, series, season, division, group_label, place, points, games, placings, finished, player_id)
		SELECT $1, $2, v.season, v.division, v.division || ' 1', 1, 3, 1, '{1}', true, p.player_id
		FROM (VALUES (1, 'Division 1', $4), (1, 'Division 2', $3), (2, 'Grandmaster', $4), (2, 'Gold', $3)) v(season, division, name)
		JOIN players p ON p.name = v.name`, run, league, ann, bob)
	withSpans(t, pool, run)

	_, got, err := NewRatingsReader(asReader(t, pool)).PlayerResults(context.Background(), run, ann)
	if err != nil || len(got) != 2 {
		t.Fatalf("PlayerResults = %+v, %v; want 2 seasons", got, err)
	}
	for _, r := range got {
		if !samePtr(r.Level, ptr(2)) {
			t.Errorf("season %s's %s is level %v, want 2, the second division played that season", r.Edition, r.Division, orNone(r.Level))
		}
	}
}

func TestPlacingsCountLastAtTheTableAndTheOpponentsBeaten(t *testing.T) {
	pool := shared(t)
	b := build(pool, "placings")
	run := publishedRun(t, pool)
	cup, ann, bob, cat, dan := b.n("wimbledon"), b.n("ann"), b.n("bob"), b.n("cat"), b.n("dan")
	tables := []struct {
		name     string
		seats    []Seat
		placings [4]int
		size     int
		beaten   float64
	}{
		{"first of four", []Seat{{ann, 9}, {bob, 7}, {cat, 5}, {dan, 3}}, [4]int{1, 0, 0, 0}, 4, 3},
		{"second of four", []Seat{{bob, 9}, {ann, 7}, {cat, 5}, {dan, 3}}, [4]int{0, 1, 0, 0}, 4, 2},
		{"third of four", []Seat{{bob, 9}, {cat, 7}, {ann, 5}, {dan, 3}}, [4]int{0, 0, 1, 0}, 4, 1},
		{"last of four", []Seat{{bob, 9}, {cat, 7}, {dan, 5}, {ann, 3}}, [4]int{0, 0, 0, 1}, 4, 0},
		{"last of three", []Seat{{bob, 9}, {cat, 7}, {ann, 5}}, [4]int{0, 0, 0, 1}, 3, 0},
		{"last of two", []Seat{{bob, 9}, {ann, 7}}, [4]int{0, 0, 0, 1}, 2, 0},
		{"a shared first", []Seat{{ann, 9}, {bob, 9}}, [4]int{1, 0, 0, 0}, 2, 0.5},
		{"a shared last", []Seat{{bob, 9}, {ann, 5}, {cat, 5}}, [4]int{0, 0, 0, 1}, 3, 0.5},
	}
	for i, tt := range tables {
		season := strconv.Itoa(2001 + i)
		addSampleGames(t, pool, game{b.n(tt.name), cup, season, "Round 1", "group 1", 1, day(season + "-01-05")})
		setSeats(t, pool, b.n(tt.name), tt.seats...)
	}
	withSpans(t, pool, run)

	_, got, err := NewRatingsReader(asReader(t, pool)).PlayerResults(context.Background(), run, ann)
	if err != nil || len(got) != len(tables) {
		t.Fatalf("PlayerResults = %+v, %v; want %d editions", got, err, len(tables))
	}
	for i, tt := range tables {
		r := got[len(got)-1-i]
		if r.Placings != tt.placings || r.TableSize != tt.size || r.Opponents != tt.size-1 || r.Beaten != tt.beaten {
			t.Errorf("%s = placed %v of %d, beat %g of %d; want %v, %d, %g and %d", tt.name, r.Placings, r.TableSize, r.Beaten, r.Opponents, tt.placings, tt.size, tt.beaten, tt.size-1)
		}
	}
}

func TestStagesCGEDidNotNumberCountInTheOrderTheyFinished(t *testing.T) {
	pool := shared(t)
	b := build(pool, "stage order")
	run := publishedRun(t, pool)
	cup, ann, bob := b.n("wimbledon"), b.n("ann"), b.n("bob")
	addSampleGames(t, pool,
		game{b.n("finals"), cup, "2022", "Finals", "group 1", 1, day("2022-03-05")},
		game{b.n("replayed"), cup, "2022", "Round 1", "group 1", 1, day("2022-01-20")},
		game{b.n("second"), cup, "2022", "Round 2", "group 1", 1, day("2022-02-05")})
	for _, name := range []string{"finals", "second"} {
		setSeats(t, pool, b.n(name), Seat{bob, 9}, Seat{b.n("cat"), 5})
	}
	setSeats(t, pool, b.n("replayed"), Seat{bob, 9}, Seat{ann, 5})
	exec(t, pool, "taking CGE's numbers away", `
		UPDATE stages st SET cge_tournament = NULL, cge_stage_number = NULL FROM tournaments t JOIN series s USING (series_id)
		WHERE st.tournament_id = t.tournament_id AND s.slug = $1`, cup)
	withSpans(t, pool, run)

	for name, want := range map[string]int{ann: 1, bob: 3} {
		_, got, err := NewRatingsReader(asReader(t, pool)).PlayerResults(context.Background(), run, name)
		if err != nil || len(got) != 1 || got[0].StageNumber != want {
			t.Errorf("%s's results = %+v, %v; want one that reached stage number %d", name, got, err, want)
		}
	}
}
