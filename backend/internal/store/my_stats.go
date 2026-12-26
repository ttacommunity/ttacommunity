// A signed-in player's own figures from their played games, in every format: some are on no public page.
package store

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// PlayedSeat is a player's seat in a played game: the game and its day, its tournament (series and season, else the
// game's own name), how many played, the place and whether another shares it, how the game ended for them ("" when
// not recorded), the culture scored, the best culture of the others and the winner's, whether everyone finished, and
// whether an opponent resigned or timed out, and whether the run asked about rated the game.
type PlayedSeat struct {
	GameID                             int64
	Rated                              bool
	Date                               time.Time
	Tournament                         string
	Players                            int
	Place                              int
	Tied                               bool
	Outcome                            string
	Culture, OtherBest, WinnerCulture  float64
	AllFinished                        bool
	OpponentResigned, OpponentTimedOut bool
	// CultureCounts says the seat's culture is from a full game, as the database's culture_counts decides.
	CultureCounts bool
}

// GameFigures are a player's figures in one format (0 is every format together): games and their first and last
// day; sole wins, shared first places and the other places; resignations and time-outs with the latest of each, and
// opponents'; the highest and lowest culture and the average, over full games only (nil with none); the biggest
// and closest wins and the closest and heaviest defeats, in games everyone finished; and the longest runs of wins and
// of games without one, and the current run.
type GameFigures struct {
	Format                                            int
	Games                                             int
	First, Last                                       *time.Time
	Won, Tied, Second, Third, Fourth                  int
	Resigned, TimedOut                                int
	LastResigned, LastTimedOut                        *time.Time
	OpponentResigned, OpponentTimedOut                int
	Highest, LowestFinished                           *CultureGame
	AverageFinished                                   *float64
	BiggestWin, ClosestWin, ClosestLoss, HeaviestLoss *MarginGame
	LongestWins, LongestWinless, CurrentRun           int
	CurrentRunWon                                     bool

	finished        int
	finishedCulture float64
}

// MarginGame is a culture gap between a player and the next (a win) or the winner (a defeat), with the game as in
// CultureGame.
type MarginGame struct {
	By         float64
	Tournament string
	Date       time.Time
	GameID     int64
	Place      *GamePlace
}

// CultureGame is a culture scored, with the game's tournament, day and id, and where it sits (nil when in no
// tournament, or before PlaceMyFigures).
type CultureGame struct {
	Culture    float64
	Tournament string
	Date       time.Time
	GameID     int64
	Place      *GamePlace
}

// PlayedSeats returns every seat of the player in a played game, each marked rated or not in run. A game with no
// outcome recorded (before outcomes were) counts as played to the end.
func (r *RatingsReader) PlayedSeats(ctx context.Context, run, player int64) ([]PlayedSeat, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT g.game_id, g.date, coalesce(se.name || ' ' || t.label, g.name), o.players,
		       s.place, o.tied, coalesce(s.outcome, ''), s.culture, coalesce(o.other_best, 0), coalesce(o.winner, 0),
		       o.all_finished, o.resigned, o.timed_out, culture_counts(s.outcome, o.finished + CASE WHEN s.outcome = 'finished' THEN 1 ELSE 0 END),
		       EXISTS (SELECT 1 FROM pairwise_matches p WHERE p.run_id = $2 AND p.match_id = g.game_id)
		FROM seats s JOIN games g ON g.game_id = s.game_id AND g.state = 'played'
		CROSS JOIN LATERAL (
			SELECT count(*) + 1 AS players,
			       bool_or(x.place = s.place) AS tied,
			       max(x.culture) AS other_best,
			       greatest(max(x.culture) FILTER (WHERE x.place = 1), CASE WHEN s.place = 1 THEN s.culture END) AS winner,
			       coalesce(s.outcome, 'finished') = 'finished' AND bool_and(coalesce(x.outcome, 'finished') = 'finished') AS all_finished,
			       bool_or(x.outcome = 'resigned') AS resigned,
			       bool_or(x.outcome = 'timed_out') AS timed_out,
			       count(*) FILTER (WHERE x.outcome = 'finished') AS finished
			FROM seats x WHERE x.game_id = s.game_id AND x.seat <> s.seat) o
		LEFT JOIN groups gr ON gr.group_id = g.group_id
		LEFT JOIN stages st ON st.stage_id = gr.stage_id
		LEFT JOIN tournaments t ON t.tournament_id = st.tournament_id
		LEFT JOIN series se ON se.series_id = t.series_id
		WHERE s.player_id = $1`, player, run)
	if err != nil {
		return nil, fmt.Errorf("reading a player's played seats: %w", err)
	}
	seats, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (PlayedSeat, error) {
		var p PlayedSeat
		var tied, allFinished, resigned, timedOut *bool
		err := row.Scan(&p.GameID, &p.Date, &p.Tournament, &p.Players, &p.Place, &tied, &p.Outcome, &p.Culture, &p.OtherBest,
			&p.WinnerCulture, &allFinished, &resigned, &timedOut, &p.CultureCounts, &p.Rated)
		p.Tied, p.AllFinished, p.OpponentResigned, p.OpponentTimedOut = isTrue(tied), isTrue(allFinished), isTrue(resigned), isTrue(timedOut)
		return p, err
	})
	if err != nil {
		return nil, fmt.Errorf("reading a player's played seats: %w", err)
	}
	return seats, nil
}

// SeatsInYear returns the seats of games played in year, by their UTC day.
func SeatsInYear(seats []PlayedSeat, year int) []PlayedSeat {
	var out []PlayedSeat
	for _, s := range seats {
		if s.Date.UTC().Year() == year {
			out = append(out, s)
		}
	}
	return out
}

// RatedGamesAfter returns how many of the seats' games the run rated were played after day, by players in the game (0 is
// every format together).
func RatedGamesAfter(seats []PlayedSeat, day time.Time) map[int]int {
	games := map[int]int{}
	for _, s := range seats {
		if s.Rated && s.Date.After(day) {
			games[0]++
			games[s.Players]++
		}
	}
	return games
}

// PlayedYears returns each year with a game among seats, newest first.
func PlayedYears(seats []PlayedSeat) []int {
	var years []int
	for _, s := range seats {
		if y := s.Date.UTC().Year(); !slices.Contains(years, y) {
			years = append(years, y)
		}
	}
	slices.Sort(years)
	slices.Reverse(years)
	return years
}

// MyGameFigures works out the figures for every format together, then 2, 3 and 4 players, from a player's seats, in
// the order the games were played; of equal cultures or margins the earliest game is named.
func MyGameFigures(seats []PlayedSeat) []GameFigures {
	seats = slices.SortedFunc(slices.Values(seats), func(a, b PlayedSeat) int {
		return cmp.Or(a.Date.Compare(b.Date), cmp.Compare(a.GameID, b.GameID))
	})
	out := make([]GameFigures, 0, 4)
	for _, format := range []int{0, 2, 3, 4} {
		f := GameFigures{Format: format}
		for _, s := range seats {
			if format == 0 || s.Players == format {
				f.add(s)
			}
		}
		if f.finished > 0 {
			f.AverageFinished = ptrTo(f.finishedCulture / float64(f.finished))
		}
		out = append(out, f)
	}
	return out
}

// add counts one seat into the figures.
func (f *GameFigures) add(s PlayedSeat) {
	f.Games++
	f.First, f.Last = earlier(f.First, s.Date), later(f.Last, s.Date)
	sole := s.Place == 1 && !s.Tied
	switch {
	case sole:
		f.Won++
	case s.Place == 1:
		f.Tied++
	case s.Place == 2:
		f.Second++
	case s.Place == 3:
		f.Third++
	case s.Place == 4:
		f.Fourth++
	}
	f.run(sole)
	if s.OpponentResigned {
		f.OpponentResigned++
	}
	if s.OpponentTimedOut {
		f.OpponentTimedOut++
	}
	if s.AllFinished && sole {
		m := MarginGame{By: s.Culture - s.OtherBest, Tournament: s.Tournament, Date: s.Date, GameID: s.GameID}
		f.BiggestWin, f.ClosestWin = wider(f.BiggestWin, m), narrower(f.ClosestWin, m)
	}
	if s.AllFinished && s.Place != 1 {
		m := MarginGame{By: s.WinnerCulture - s.Culture, Tournament: s.Tournament, Date: s.Date, GameID: s.GameID}
		f.HeaviestLoss, f.ClosestLoss = wider(f.HeaviestLoss, m), narrower(f.ClosestLoss, m)
	}
	switch s.Outcome {
	case "resigned":
		f.Resigned++
		f.LastResigned = later(f.LastResigned, s.Date)
	case "timed_out":
		f.TimedOut++
		f.LastTimedOut = later(f.LastTimedOut, s.Date)
	}
	game := CultureGame{Culture: s.Culture, Tournament: s.Tournament, Date: s.Date, GameID: s.GameID}
	if h := f.Highest; s.CultureCounts && (h == nil || s.Culture > h.Culture || s.Culture == h.Culture && s.Date.Before(h.Date)) {
		f.Highest = &game
	}
	if l := f.LowestFinished; s.CultureCounts && (l == nil || s.Culture < l.Culture || s.Culture == l.Culture && s.Date.Before(l.Date)) {
		f.LowestFinished = &game
	}
	if s.CultureCounts {
		f.finished++
		f.finishedCulture += s.Culture
	}
}

// PlaceMyFigures sets where each game the figures name sits, leaving none on a game in no tournament.
func (r *RatingsReader) PlaceMyFigures(ctx context.Context, figures ...[]GameFigures) error {
	var cultures []*CultureGame
	var margins []*MarginGame
	for _, fs := range figures {
		for i := range fs {
			f := &fs[i]
			cultures = append(cultures, f.Highest, f.LowestFinished)
			margins = append(margins, f.BiggestWin, f.ClosestWin, f.ClosestLoss, f.HeaviestLoss)
		}
	}
	var ids []int64
	for _, c := range cultures {
		if c != nil {
			ids = append(ids, c.GameID)
		}
	}
	for _, m := range margins {
		if m != nil {
			ids = append(ids, m.GameID)
		}
	}
	places, err := r.gamePlaces(ctx, ids)
	if err != nil {
		return err
	}
	at := func(id int64) *GamePlace {
		if p, ok := places[id]; ok {
			return &p
		}
		return nil
	}
	for _, c := range cultures {
		if c != nil {
			c.Place = at(c.GameID)
		}
	}
	for _, m := range margins {
		if m != nil {
			m.Place = at(m.GameID)
		}
	}
	return nil
}

// run adds a game to the current run, a win or not, keeping the longest of each.
func (f *GameFigures) run(won bool) {
	if f.CurrentRun == 0 || f.CurrentRunWon != won {
		f.CurrentRun, f.CurrentRunWon = 0, won
	}
	f.CurrentRun++
	if won {
		f.LongestWins = max(f.LongestWins, f.CurrentRun)
	} else {
		f.LongestWinless = max(f.LongestWinless, f.CurrentRun)
	}
}

// wider returns m when it is wider than kept, which stays on a tie as games come in order.
func wider(kept *MarginGame, m MarginGame) *MarginGame {
	if kept == nil || m.By > kept.By {
		return &m
	}
	return kept
}

// narrower returns m when it is narrower than kept, which stays on a tie as games come in order.
func narrower(kept *MarginGame, m MarginGame) *MarginGame {
	if kept == nil || m.By < kept.By {
		return &m
	}
	return kept
}

// isTrue reads a nullable boolean, null (a game with no other seat) as false.
func isTrue(b *bool) bool { return b != nil && *b }

func earlier(d *time.Time, t time.Time) *time.Time {
	if d == nil || t.Before(*d) {
		return &t
	}
	return d
}

func later(d *time.Time, t time.Time) *time.Time {
	if d == nil || t.After(*d) {
		return &t
	}
	return d
}
