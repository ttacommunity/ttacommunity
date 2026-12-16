//go:build integration

package store

import (
	"context"
	"testing"
	"time"
)

func TestPlayedSeatsAreThePlayersSeatsInPlayedGamesOnly(t *testing.T) {
	pool, b := catalogue(t)
	ctx := context.Background()
	cup := b.n("survivors_cup")
	addSampleGames(t, pool,
		game{b.n("Survivors Cup 1 game 1"), cup, "1", "", "", 1, day("2026-03-01")},
		game{b.n("Survivors Cup 1 game 2"), cup, "1", "", "", 2, day("2026-03-02")},
		game{b.n("Survivors Cup 1 game 3"), cup, "1", "", "", 3, day("2026-03-03")},
		game{b.n("A friendly"), "", "", "", "", 0, day("2026-03-04")},
	)
	setGameState(t, pool, b.n("Survivors Cup 1 game 3"), "never_played")
	setOutcome(t, pool, b.n("Survivors Cup 1 game 2"), b.n("ann"), "timed_out")
	var ann int64
	if err := pool.QueryRow(ctx, "SELECT player_id FROM players WHERE name = $1", b.n("ann")).Scan(&ann); err != nil {
		t.Fatalf("finding ann: %v", err)
	}

	seats, err := NewRatingsReader(asReader(t, pool)).PlayedSeats(ctx, 0, ann)
	if err != nil {
		t.Fatalf("PlayedSeats: %v", err)
	}
	got := map[string]PlayedSeat{}
	for _, s := range seats {
		got[s.Date.Format("2006-01-02")] = s
	}
	if len(got) != 3 {
		t.Fatalf("PlayedSeats = %d games %+v, want the three played", len(got), seats)
	}
	for _, tt := range []struct {
		name, day, tournament, outcome string
	}{
		{"a game in a tournament is named by its series and season", "2026-03-01", "Survivors Cup 1", ""},
		{"how the game ended", "2026-03-02", "Survivors Cup 1", "timed_out"},
		{"a game in no tournament is named by its own name", "2026-03-04", "A friendly", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, ok := got[tt.day]
			if !ok {
				t.Fatalf("no seat on %s", tt.day)
			}
			if b.plain(s.Tournament) != tt.tournament || s.Players != 2 || s.Place != 2 || s.Outcome != tt.outcome {
				t.Errorf("seat on %s = %+v, want %q, 2 players, place 2, outcome %q", tt.day, s, tt.tournament, tt.outcome)
			}
		})
	}
}

func TestPlayedSeatsCarryWhatTheOtherSeatsDid(t *testing.T) {
	pool, b := catalogue(t)
	ctx := context.Background()
	run := publishedRun(t, pool)
	ann, bob, cid := b.n("ann"), b.n("bob"), b.n("cid")
	addGame(t, pool, run, "2026-03-01", b.n("rated, won"), Seat{ann, 10}, Seat{bob, 5}, Seat{cid, 8})
	addGame(t, pool, 0, "2026-03-02", b.n("tied"), Seat{ann, 7}, Seat{bob, 7})
	addGame(t, pool, 0, "2026-03-03", b.n("bob resigned"), Seat{ann, 4}, Seat{bob, 0})
	addGame(t, pool, 0, "2026-03-04", b.n("ann timed out"), Seat{ann, 0}, Seat{bob, 9})
	placings := addGame(t, pool, 0, "2026-03-05", b.n("placings only"), Seat{ann, 0}, Seat{bob, 0})
	exec(t, pool, "recording only the placings", "UPDATE seats SET outcome = 'placing_only', place = seat WHERE game_id = $1", placings)
	exec(t, pool, "recording how the games ended", `UPDATE seats s SET outcome = x.outcome FROM games g, players p, (VALUES ($1, $2, 'resigned'), ($3, $4, 'timed_out')) x(game, player, outcome)
		WHERE g.game_id = s.game_id AND p.player_id = s.player_id AND g.name = x.game AND p.name = x.player`,
		b.n("bob resigned"), bob, b.n("ann timed out"), ann)
	var id int64
	if err := pool.QueryRow(ctx, "SELECT player_id FROM players WHERE name = $1", ann).Scan(&id); err != nil {
		t.Fatalf("finding ann: %v", err)
	}
	exec(t, pool, "recording the other seats as finished", `UPDATE seats SET outcome = 'finished'
		WHERE outcome IS NULL AND game_id IN (SELECT game_id FROM seats WHERE player_id = $1)`, id)

	seats, err := NewRatingsReader(asReader(t, pool)).PlayedSeats(ctx, run, id)
	if err != nil {
		t.Fatalf("PlayedSeats: %v", err)
	}
	got := map[string]PlayedSeat{}
	for _, s := range seats {
		got[b.plain(s.Tournament)] = s
	}
	for _, tt := range []struct {
		game string
		want PlayedSeat
	}{
		{"rated, won", PlayedSeat{Rated: true, Players: 3, Place: 1, Outcome: "finished", Culture: 10, OtherBest: 8, WinnerCulture: 10, AllFinished: true, CultureCounts: true}},
		{"tied", PlayedSeat{Players: 2, Place: 1, Tied: true, Outcome: "finished", Culture: 7, OtherBest: 7, WinnerCulture: 7, AllFinished: true, CultureCounts: true}},
		{"bob resigned", PlayedSeat{Players: 2, Place: 1, Outcome: "finished", Culture: 4, OtherBest: 0, WinnerCulture: 4, OpponentResigned: true}},
		{"ann timed out", PlayedSeat{Players: 2, Place: 2, Outcome: "timed_out", OtherBest: 9, WinnerCulture: 9}},
		{"placings only", PlayedSeat{Players: 2, Place: 1, Outcome: "placing_only"}},
	} {
		t.Run(tt.game, func(t *testing.T) {
			s, ok := got[tt.game]
			if !ok {
				t.Fatalf("no seat in %q among %+v", tt.game, seats)
			}
			s.GameID, s.Date, s.Tournament = 0, time.Time{}, ""
			if s != tt.want {
				t.Errorf("seat in %q = %+v, want %+v", tt.game, s, tt.want)
			}
		})
	}
}

func TestTheGamesFiguresNameAreGivenTheirPlace(t *testing.T) {
	pool, b := catalogue(t)
	ctx := context.Background()
	cup := b.n("survivors_cup")
	addSampleGames(t, pool,
		game{b.n("Survivors Cup 1 game 1"), cup, "1", "Final", "A", 3, day("2026-03-01")},
		game{b.n("A friendly"), "", "", "", "", 0, day("2026-03-02")},
	)
	ids := map[string]int64{}
	for _, name := range []string{"Survivors Cup 1 game 1", "A friendly"} {
		var id int64
		if err := pool.QueryRow(ctx, "SELECT game_id FROM games WHERE name = $1", b.n(name)).Scan(&id); err != nil {
			t.Fatalf("finding %s: %v", name, err)
		}
		ids[name] = id
	}
	figures := []GameFigures{{
		Highest:    &CultureGame{GameID: ids["Survivors Cup 1 game 1"]},
		BiggestWin: &MarginGame{GameID: ids["A friendly"]},
	}}

	if err := NewRatingsReader(asReader(t, pool)).PlaceMyFigures(ctx, figures); err != nil {
		t.Fatalf("PlaceMyFigures: %v", err)
	}
	if p := figures[0].Highest.Place; p == nil || p.Tournament != cup || p.Season != "1" || p.Stage != "Final" || p.Group != "A" || p.Number != 3 {
		t.Errorf("place of the cup game = %+v, want %s season 1, Final, group A, game 3", p, cup)
	}
	if p := figures[0].BiggestWin.Place; p != nil {
		t.Errorf("place of a game in no tournament = %+v, want none", p)
	}
}

func TestASeatOfPlacingsOnlyHoldsNoCulture(t *testing.T) {
	pool, b := catalogue(t)
	game := addGame(t, pool, 0, "2026-03-01", b.n("placings only"), Seat{b.n("ann"), 0}, Seat{b.n("bob"), 0})
	for _, tt := range []struct {
		name    string
		culture float64
		held    bool
	}{
		{"culture 0", 0, true},
		{"some culture", 2, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := pool.Exec(context.Background(), "UPDATE seats SET outcome = 'placing_only', culture = $2 WHERE game_id = $1", game, tt.culture)
			if held := err == nil; held != tt.held {
				t.Errorf("a placing_only seat with culture %v: err = %v, want held %v", tt.culture, err, tt.held)
			}
		})
	}
}
