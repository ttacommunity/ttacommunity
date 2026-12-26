// Blitz games made on CGE: a player saying they are ready for their match's next game, and where the game stands.
package httpapi

import (
	"context"
	"net/http"

	"ttacommunity/backend/internal/store"
)

func (s *server) PostMyBlitzReady(ctx context.Context, req PostMyBlitzReadyRequestObject) (PostMyBlitzReadyResponseObject, error) {
	hash, _ := ctx.Value(sessionKey{}).([]byte)
	starting, err := s.signIns.ReadyForBlitzGame(ctx, hash, req.Tournament, req.Edition, req.Match, s.now())
	switch code, msg := blitzRefusal(err); code {
	case 0:
		if err != nil {
			return nil, err
		}
		return PostMyBlitzReady200JSONResponse{Starting: starting}, nil
	case http.StatusUnauthorized:
		return PostMyBlitzReady401JSONResponse{signedOut401(msg)}, nil
	case http.StatusForbidden:
		return PostMyBlitzReady403JSONResponse{NotYourMatchJSONResponse{Error: msg}}, nil
	case http.StatusNotFound:
		return PostMyBlitzReady404JSONResponse{notFound404(msg)}, nil
	default:
		return PostMyBlitzReady409JSONResponse{conflict409(msg)}, nil
	}
}

// myBlitzCGE is where a match stands on CGE: its latest game g (nil for none) from side me's view.
func myBlitzCGE(g *store.BlitzCGEGame, me string) *MyBlitzCGE {
	out := &MyBlitzCGE{}
	if g == nil {
		return out
	}
	game := &MyBlitzCGEGame{Number: g.Number, State: MyBlitzCGEGameState(g.State), StartsAt: g.StartsAt,
		MyReadyUntil: g.ReadyUntilA, TheirReadyUntil: g.ReadyUntilB}
	if me == "b" {
		game.MyReadyUntil, game.TheirReadyUntil = g.ReadyUntilB, g.ReadyUntilA
	}
	switch g.First {
	case me:
		game.First = new(MyBlitzCGEGameFirst(MyBlitzCGEGameFirstMe))
	case "a", "b":
		game.First = new(MyBlitzCGEGameFirst(MyBlitzCGEGameFirstOpponent))
	}
	if g.Age != "" {
		game.Age = &g.Age
	}
	out.Game = game
	return out
}
