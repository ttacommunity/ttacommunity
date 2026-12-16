// A player's results by starting turn position, across formats.
package store

import (
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"ttacommunity/backend/internal/round"
)

// PlayerSeatStats is a player's performance broken down by starting turn position across formats.
type PlayerSeatStats struct {
	Name    string
	Rated   bool
	Unrated bool
	Groups  []PlayerSeatGroup
	Overall PlayerSeatOverview
}

// PlayerSeatOverview summarizes a player's overall performance across all seats.
type PlayerSeatOverview struct {
	TotalGames    int
	TotalWins     int
	TotalDraws    int
	WinRate       float64
	AvgCulture    *float64
	StrongestSeat *PlayerSeatDelta
	WeakestSeat   *PlayerSeatDelta
}

// PlayerSeatDelta represents the seat with the highest/lowest win rate relative to overall.
type PlayerSeatDelta struct {
	PlayerCount  int
	Seat         int
	WinRate      float64
	DeltaWinRate float64
}

// PlayerSeatGroup holds seat statistics for one player count (2, 3, or 4).
type PlayerSeatGroup struct {
	PlayerCount int
	TotalGames  int
	TotalWins   int
	TotalDraws  int
	WinRate     float64
	AvgCulture  *float64
	Seats       []PlayerSeatRow
}

// PlayerSeatRow holds performance in one turn position.
type PlayerSeatRow struct {
	Seat         int
	Games        int
	Wins         int
	Draws        int
	WinRate      float64
	DeltaWinRate float64
	AvgCulture   *float64
	Places       []SeatPlaceRate
}

// PlayerSeats calculates seat statistics for a player from the games rated and unrated choose: the run's
// rated games, the played games the run did not rate, both, or neither.
func (r *RatingsReader) PlayerSeats(ctx context.Context, run int64, asked string, rated, unrated bool) (PlayerSeatStats, error) {
	who, err := r.resolve(ctx, run, asked)
	if err != nil {
		return PlayerSeatStats{}, err
	}
	name := who.Name
	if !rated && !unrated {
		return seatStats(name, rated, unrated, nil), nil
	}

	// The games rated are counted by the run as it is made; every played game is counted here, from the player's seats.
	query := `
		SELECT player_count, seat, games, culture_games, wins, draws, avg_culture, p1, p2, p3, p4
		FROM player_seat_stats WHERE run_id = $1 AND player_id = $2
		ORDER BY player_count, seat`
	args := []any{run, who.ID}
	if unrated {
		query = `
		WITH mine AS (
			SELECT (SELECT count(*) FROM seats o WHERE o.game_id = s.game_id) AS player_count,
				s.game_id, s.starting_position, s.seat, s.place, s.culture, s.outcome
			FROM seats s JOIN games g ON g.game_id = s.game_id AND g.state = 'played'
			WHERE s.player_id = $1
				AND ($2 OR NOT EXISTS (SELECT 1 FROM pairwise_matches p WHERE p.run_id = $3 AND p.match_id = g.game_id))),
		player_seats AS (
			SELECT
				m.player_count,
				coalesce(m.starting_position + 1, m.seat) AS seat,
				m.place,
				m.culture,
				culture_counts(m.outcome, (SELECT count(*) FROM seats o WHERE o.game_id = m.game_id AND o.outcome = 'finished')) AS counts,
				(SELECT count(*) FROM seats o WHERE o.game_id = m.game_id AND o.place = 1) AS p1_count
			FROM mine m
		)
		SELECT 
			player_count,
			seat,
			count(*) AS games,
			count(*) FILTER (WHERE counts) AS culture_games,
			count(*) FILTER (WHERE place = 1 AND p1_count = 1) AS wins,
			count(*) FILTER (WHERE place = 1 AND p1_count > 1) AS draws,
			coalesce(round(avg(culture) FILTER (WHERE counts)::numeric, 1), 0) AS avg_culture,
			count(*) FILTER (WHERE place = 1) AS p1,
			count(*) FILTER (WHERE place = 2) AS p2,
			count(*) FILTER (WHERE place = 3) AS p3,
			count(*) FILTER (WHERE place = 4) AS p4
		FROM player_seats
		GROUP BY player_count, seat
		ORDER BY player_count, seat`
		args = []any{who.ID, rated, run}
	}

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return PlayerSeatStats{}, fmt.Errorf("reading player %s seat stats in run %d: %w", name, run, err)
	}

	rawList, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (seatCount, error) {
		var rr seatCount
		err := row.Scan(&rr.playerCount, &rr.seat, &rr.games, &rr.cultureGames, &rr.wins, &rr.draws, &rr.avgCulture, &rr.p1, &rr.p2, &rr.p3, &rr.p4)
		return rr, err
	})
	if err != nil {
		return PlayerSeatStats{}, fmt.Errorf("reading player %s seat stats in run %d: %w", name, run, err)
	}

	return seatStats(name, rated, unrated, rawList), nil
}

// seatCount is a player's games, wins, draws, average culture and places in one seat of games of playerCount players.
type seatCount struct {
	playerCount    int
	seat           int
	games          int
	cultureGames   int
	wins           int
	draws          int
	avgCulture     float64
	p1, p2, p3, p4 int
}

// seatStats works out name's seat statistics from their counts by seat: each group of 2, 3 and 4 players with every
// seat, rates weighted by games and culture by the games that recorded it (none where no game did), each seat's win rate against its group's, and the strongest and weakest.
func seatStats(name string, rated, unrated bool, rawList []seatCount) PlayerSeatStats {
	stats := PlayerSeatStats{
		Name:    name,
		Rated:   rated,
		Unrated: unrated,
		Groups:  make([]PlayerSeatGroup, 0, 3),
	}

	var totalOverallGames, totalOverallWins, totalOverallDraws int
	var weightedOverallCultureSum float64
	var overallCultureGames int

	var allSeatDeltas []PlayerSeatDelta

	for _, pc := range []int{2, 3, 4} {
		group := PlayerSeatGroup{
			PlayerCount: pc,
			Seats:       make([]PlayerSeatRow, 0, pc),
		}

		var groupCultureSum float64
		var groupCultureGames int
		for _, rr := range rawList {
			if rr.playerCount == pc {
				group.TotalGames += rr.games
				group.TotalWins += rr.wins
				group.TotalDraws += rr.draws
				groupCultureSum += rr.avgCulture * float64(rr.cultureGames)
				groupCultureGames += rr.cultureGames
			}
		}

		if group.TotalGames > 0 {
			group.WinRate = round.To(float64(group.TotalWins)/float64(group.TotalGames)*100, 2)
		}

		for s := 1; s <= pc; s++ {
			var match *seatCount
			for i := range rawList {
				if rawList[i].playerCount == pc && rawList[i].seat == s {
					match = &rawList[i]
					break
				}
			}

			row := PlayerSeatRow{
				Seat:   s,
				Places: make([]SeatPlaceRate, 0, pc),
			}

			if match != nil && match.games > 0 {
				row.Games = match.games
				row.Wins = match.wins
				row.Draws = match.draws
				row.WinRate = round.To(float64(match.wins)/float64(match.games)*100, 2)
				row.DeltaWinRate = round.To(row.WinRate-group.WinRate, 2)
				row.AvgCulture = averageCulture(match.avgCulture*float64(match.cultureGames), match.cultureGames)

				counts := []int{match.p1, match.p2, match.p3, match.p4}
				for p := 1; p <= pc; p++ {
					c := counts[p-1]
					rate := round.To(float64(c)/float64(match.games)*100, 2)
					row.Places = append(row.Places, SeatPlaceRate{Place: p, Count: c, Rate: rate})
				}

				allSeatDeltas = append(allSeatDeltas, PlayerSeatDelta{
					PlayerCount:  pc,
					Seat:         s,
					WinRate:      row.WinRate,
					DeltaWinRate: row.DeltaWinRate,
				})
			} else {
				row.DeltaWinRate = 0
				for p := 1; p <= pc; p++ {
					row.Places = append(row.Places, SeatPlaceRate{Place: p, Count: 0, Rate: 0})
				}
			}

			group.Seats = append(group.Seats, row)
		}

		totalOverallGames += group.TotalGames
		totalOverallWins += group.TotalWins
		totalOverallDraws += group.TotalDraws
		weightedOverallCultureSum += groupCultureSum
		overallCultureGames += groupCultureGames
		group.AvgCulture = averageCulture(groupCultureSum, groupCultureGames)

		stats.Groups = append(stats.Groups, group)
	}

	stats.Overall.TotalGames = totalOverallGames
	stats.Overall.AvgCulture = averageCulture(weightedOverallCultureSum, overallCultureGames)
	stats.Overall.TotalWins = totalOverallWins
	stats.Overall.TotalDraws = totalOverallDraws
	if totalOverallGames > 0 {
		stats.Overall.WinRate = round.To(float64(totalOverallWins)/float64(totalOverallGames)*100, 2)
	}

	if len(allSeatDeltas) > 0 {
		slices.SortFunc(allSeatDeltas, func(a, b PlayerSeatDelta) int {
			switch {
			case a.DeltaWinRate > b.DeltaWinRate:
				return -1
			case a.DeltaWinRate < b.DeltaWinRate:
				return 1
			}
			return 0
		})
		best := allSeatDeltas[0]
		worst := allSeatDeltas[len(allSeatDeltas)-1]
		stats.Overall.StrongestSeat = &best
		stats.Overall.WeakestSeat = &worst
	}

	return stats
}

// averageCulture is sum over games to a tenth, or nil when no game recorded culture.
func averageCulture(sum float64, games int) *float64 {
	if games == 0 {
		return nil
	}
	return new(round.Tenth(sum / float64(games)))
}
