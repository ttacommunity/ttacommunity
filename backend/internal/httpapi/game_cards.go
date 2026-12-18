// Shared leader and wonder logs per game and aggregated card statistics.
package httpapi

import (
	"context"
	"errors"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"ttacommunity/backend/internal/store"
)

func (s *server) GetGameCards(ctx context.Context, req GetGameCardsRequestObject) (GetGameCardsResponseObject, error) {
	if req.GameId < 1 {
		return GetGameCards400JSONResponse{badRequestBody("bad parameter: game_id")}, nil
	}
	gc, err := s.ratings.GameCards(ctx, req.GameId)
	if errors.Is(err, store.ErrGameNotFound) {
		return GetGameCards404JSONResponse{notFound404("no such played game")}, nil
	}
	if err != nil {
		return nil, err
	}
	seats := make([]GameSeatCards, len(gc.Seats))
	for i, seat := range gc.Seats {
		leaders := seat.Leaders
		if leaders == nil {
			leaders = []string{}
		}
		wonders := seat.Wonders
		if wonders == nil {
			wonders = []string{}
		}
		seats[i] = GameSeatCards{
			Seat:      seat.Seat,
			Player:    seat.Player,
			Placement: seat.Placement,
			Culture:   float32(seat.Culture),
			Leaders:   leaders,
			Wonders:   wonders,
		}
	}
	return GetGameCards200JSONResponse{
		Body: GameCards{
			GameId:      gc.GameID,
			Name:        gc.Name,
			Date:        openapi_types.Date{Time: gc.Date},
			PlayerCount: gc.PlayerCount,
			Rated:       gc.Rated,
			Seats:       seats,
		},
		Headers: GetGameCards200ResponseHeaders{CacheControl: cacheNone},
	}, nil
}

func (s *server) GetCardStats(ctx context.Context, req GetCardStatsRequestObject) (GetCardStatsResponseObject, error) {
	var f store.CardStatsFilter
	if req.Params.Player != nil {
		if len(*req.Params.Player) > 200 {
			return GetCardStats400JSONResponse{badRequestBody("bad parameter: player")}, nil
		}
		f.Player = *req.Params.Player
	}
	if req.Params.Players != nil {
		f.Players = int(*req.Params.Players)
	}
	if req.Params.Seat != nil {
		f.Seat = *req.Params.Seat
	}
	if req.Params.Rated != nil {
		f.Rated = string(*req.Params.Rated)
	}
	if req.Params.Kind != nil {
		f.Kind = string(*req.Params.Kind)
	}
	if req.Params.Age != nil {
		f.Age = string(*req.Params.Age)
	}
	res, err := s.ratings.CardStats(ctx, f)
	if err != nil {
		return nil, err
	}
	cards := make([]CardStat, len(res.Cards))
	for i, c := range res.Cards {
		cards[i] = CardStat{
			Id:          c.ID,
			Name:        c.Name,
			Age:         CardStatAge(c.Age),
			Kind:        CardStatKind(c.Kind),
			Appearances: c.Appearances,
			Wins:        c.Wins,
			AvgScore:    float32(c.AvgScore),
		}
	}
	return GetCardStats200JSONResponse{
		Body:    CardStats{LoggedGames: res.LoggedGames, Cards: cards},
		Headers: GetCardStats200ResponseHeaders{CacheControl: cacheNone},
	}, nil
}

func (s *server) PutMyGameCards(ctx context.Context, req PutMyGameCardsRequestObject) (PutMyGameCardsResponseObject, error) {
	l, err := accountFrom(ctx)
	if err != nil {
		return nil, err
	}
	if req.GameId < 1 {
		return PutMyGameCards400JSONResponse{badRequestBody("bad parameter: game_id")}, nil
	}
	if req.Body == nil {
		return PutMyGameCards400JSONResponse{badRequestBody("missing request body")}, nil
	}
	var playerID int64
	if l.Member != nil {
		playerID = l.Member.PlayerID
	}
	isAdmin := l.AdminRole == store.RoleAdmin
	seats := make([]store.SeatCardsInput, len(req.Body.Seats))
	for i, sc := range req.Body.Seats {
		seats[i] = store.SeatCardsInput{Seat: sc.Seat, Leaders: sc.Leaders, Wonders: sc.Wonders}
	}
	err = s.signIns.SaveGameCards(ctx, l.ID, playerID, isAdmin, req.GameId, seats)
	switch {
	case errors.Is(err, store.ErrGameNotFound):
		return PutMyGameCards404JSONResponse{notFound404("no such played game")}, nil
	case errors.Is(err, store.ErrNotParticipant):
		return PutMyGameCards403JSONResponse{forbidden("only game participants or admins can log cards for this game")}, nil
	case errors.Is(err, store.ErrBadGameCards):
		return PutMyGameCards400JSONResponse{badRequestBody(err.Error())}, nil
	case err != nil:
		return nil, err
	}
	return PutMyGameCards204Response{}, nil
}
