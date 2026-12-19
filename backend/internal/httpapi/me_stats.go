// A signed-in player's own figures from their games, for the account page's stats.
package httpapi

import (
	"context"
	"errors"
	"slices"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"ttacommunity/backend/internal/store"
)

// MyStatsReads are me_stats.go's reads: a player's seats in played games, marked rated in a run (the current run
// comes from RunReads).
type MyStatsReads interface {
	PlayedSeats(ctx context.Context, run, player int64) ([]store.PlayedSeat, error)
	PlaceMyFigures(ctx context.Context, figures ...[]store.GameFigures) error
}

func (s *server) GetMyStats(ctx context.Context, req GetMyStatsRequestObject) (GetMyStatsResponseObject, error) {
	l, err := accountFrom(ctx)
	if err != nil {
		return nil, err
	}
	if l.Member == nil || l.Member.PlayerID == 0 {
		return GetMyStats404JSONResponse{notFound404("not linked to a player with games")}, nil
	}
	run, err := s.ratings.CurrentRun(ctx)
	if err != nil && !errors.Is(err, store.ErrNoPublishedRun) {
		return nil, err
	}
	seats, err := s.ratings.PlayedSeats(ctx, run.ID, l.Member.PlayerID)
	if err != nil {
		return nil, err
	}
	years := append([]int{}, store.PlayedYears(seats)...)
	if y := req.Params.Year; y != nil {
		if !slices.Contains(years, *y) {
			return GetMyStats400JSONResponse{badRequest400("year: one with your games")}, nil
		}
		seats = store.SeatsInYear(seats, *y)
	}
	rated := slices.DeleteFunc(slices.Clone(seats), func(p store.PlayedSeat) bool { return !p.Rated })
	every, ratedOnly := store.MyGameFigures(seats), store.MyGameFigures(rated)
	if err := s.ratings.PlaceMyFigures(ctx, every, ratedOnly); err != nil {
		return nil, err
	}
	out := MyStats{Player: l.Member.Player, Years: years, Formats: formatStats(every), Rated: formatStats(ratedOnly)}
	return GetMyStats200JSONResponse{Body: out, Headers: GetMyStats200ResponseHeaders{CacheControl: cacheNone}}, nil
}

// formatStats returns the store's figures as the API's.
func formatStats(figures []store.GameFigures) []MyFormatStats {
	out := make([]MyFormatStats, len(figures))
	for i, f := range figures {
		out[i] = MyFormatStats{Format: Format(f.Format), Games: f.Games, FirstPlayed: optionalDate(f.First), LastPlayed: optionalDate(f.Last),
			Won: f.Won, Tied: f.Tied, Second: f.Second, Third: f.Third, Fourth: f.Fourth,
			Resigned: f.Resigned, LastResigned: optionalDate(f.LastResigned), TimedOut: f.TimedOut, LastTimedOut: optionalDate(f.LastTimedOut),
			OpponentResigned: f.OpponentResigned, OpponentTimedOut: f.OpponentTimedOut,
			Highest: cultureGame(f.Highest), LowestFinished: cultureGame(f.LowestFinished), AverageFinished: f.AverageFinished,
			BiggestWin: marginGame(f.BiggestWin), ClosestWin: marginGame(f.ClosestWin), ClosestLoss: marginGame(f.ClosestLoss),
			HeaviestLoss: marginGame(f.HeaviestLoss), LongestWins: f.LongestWins, LongestWinless: f.LongestWinless,
			CurrentRun: f.CurrentRun, CurrentRunWon: f.CurrentRunWon}
	}
	return out
}

// marginGame returns a margin and its game as the API's, or nil for none.
func marginGame(g *store.MarginGame) *MyMarginGame {
	if g == nil {
		return nil
	}
	return &MyMarginGame{By: g.By, Tournament: g.Tournament, Date: openapi_types.Date{Time: g.Date}, MatchId: g.GameID, Place: placeOf(g.Place)}
}

// cultureGame returns a culture and its game as the API's, or nil for none.
func cultureGame(g *store.CultureGame) *MyCultureGame {
	if g == nil {
		return nil
	}
	return &MyCultureGame{Culture: g.Culture, Tournament: g.Tournament, Date: openapi_types.Date{Time: g.Date}, MatchId: g.GameID, Place: placeOf(g.Place)}
}

// placeOf returns where a game sits as the API's, or nil for a game in no tournament.
func placeOf(p *store.GamePlace) *GamePlace {
	if p == nil {
		return nil
	}
	place := gamePlace(*p)
	return &place
}
