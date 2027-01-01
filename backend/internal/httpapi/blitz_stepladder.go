// Who meets whom in a stepladder: the player who chooses their opponent, and an organiser swapping a draft's.
package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"ttacommunity/backend/internal/blitz"
	"ttacommunity/backend/internal/blitzview"
	"ttacommunity/backend/internal/store"
)

// opponentChoice is the opponent choice open in an edition, with names; nil for none.
func opponentChoice(ed store.BlitzEdition) *BlitzOpponentChoice {
	c := blitzview.Choice(ed)
	if c == nil {
		return nil
	}
	names := map[int64]string{}
	for _, e := range ed.Entrants {
		names[e.ID] = e.Name
	}
	player := func(s blitz.Seeded) BlitzSeededPlayer {
		return BlitzSeededPlayer{Entrant: s.ID, Name: names[s.ID], Seed: s.Seed}
	}
	out := BlitzOpponentChoice{Match: c.Match, By: player(c.By), Options: make([]BlitzSeededPlayer, len(c.Options))}
	for i, o := range c.Options {
		out.Options[i] = player(o)
	}
	if c.Chosen != 0 {
		out.Chosen = &c.Chosen
	}
	return &out
}

func (s *server) PostMyBlitzOpponent(ctx context.Context, req PostMyBlitzOpponentRequestObject) (PostMyBlitzOpponentResponseObject, error) {
	if req.Body == nil || req.Body.Opponent < 1 {
		return PostMyBlitzOpponent400JSONResponse{badRequest400("the opponent: an entrant's id")}, nil
	}
	hash, _ := ctx.Value(sessionKey{}).([]byte)
	err := s.signIns.ChooseBlitzOpponent(ctx, hash, req.Tournament, req.Edition, req.Match, req.Body.Opponent, s.now())
	switch code, msg := blitzRefusal(err); code {
	case 0:
		if err != nil {
			return nil, err
		}
		return PostMyBlitzOpponent204Response{}, nil
	case http.StatusBadRequest:
		return PostMyBlitzOpponent400JSONResponse{badRequest400(msg)}, nil
	case http.StatusUnauthorized:
		return PostMyBlitzOpponent401JSONResponse{signedOut401(msg)}, nil
	case http.StatusForbidden:
		return PostMyBlitzOpponent403JSONResponse{NotYourMatchJSONResponse{Error: msg}}, nil
	case http.StatusNotFound:
		return PostMyBlitzOpponent404JSONResponse{notFound404(msg)}, nil
	default:
		return PostMyBlitzOpponent409JSONResponse{conflict409(msg)}, nil
	}
}

func (s *server) PostAdminBlitzRoundSwap(ctx context.Context, req PostAdminBlitzRoundSwapRequestObject) (PostAdminBlitzRoundSwapResponseObject, error) {
	me, _ := adminFrom(ctx)
	if !tournamentSlug.MatchString(req.Tournament) {
		return PostAdminBlitzRoundSwap404JSONResponse{notFound404("no such blitz edition")}, nil
	}
	err := s.admins.Change(ctx, func(tx Admins) error {
		if err := tx.SwapBlitzOpponents(ctx, req.Tournament, req.Edition, req.Round); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "blitz.round.swap", fmt.Sprint(req.Round), nil)
	})
	switch {
	case errors.Is(err, store.ErrBlitzNoSwap):
		return PostAdminBlitzRoundSwap409JSONResponse{conflict409(err.Error())}, nil
	case errors.Is(err, store.ErrNoBlitzEdition):
		return PostAdminBlitzRoundSwap404JSONResponse{notFound404("no such blitz edition")}, nil
	case errors.Is(err, store.ErrNoBlitzRound):
		return PostAdminBlitzRoundSwap404JSONResponse{notFound404("no such round")}, nil
	case err != nil:
		return nil, err
	}
	return PostAdminBlitzRoundSwap204Response{}, nil
}
