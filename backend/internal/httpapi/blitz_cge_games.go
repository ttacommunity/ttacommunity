// Blitz games made on CGE: a player saying they are ready for their match's next game, and admin setting how an
// edition's games are made.
package httpapi

import (
	"context"
	"errors"
	"net/http"

	"ttacommunity/backend/internal/store"
)

func (s *server) PostMyBlitzReady(ctx context.Context, req PostMyBlitzReadyRequestObject) (PostMyBlitzReadyResponseObject, error) {
	hash, _ := ctx.Value(sessionKey{}).([]byte)
	starting, err := s.signIns.ReadyForBlitzGame(ctx, hash, req.Tournament, req.Edition, req.Match, s.now())
	switch code, msg := reportRefusal(err); code {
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

func (s *server) PutAdminBlitzGames(ctx context.Context, req PutAdminBlitzGamesRequestObject) (PutAdminBlitzGamesResponseObject, error) {
	me, _ := adminFrom(ctx)
	if !tournamentSlug.MatchString(req.Tournament) {
		return PutAdminBlitzGames404JSONResponse{notFound404("no such blitz edition")}, nil
	}
	if req.Body == nil {
		return PutAdminBlitzGames400JSONResponse{badRequest400("the games: speed, card_set, rules, reserve_seconds and ready_minutes")}, nil
	}
	g := store.BlitzGameSettings{CardSet: string(req.Body.CardSet), Rules: string(req.Body.Rules), ReserveSeconds: req.Body.ReserveSeconds,
		ReadyMinutes: req.Body.ReadyMinutes}
	if req.Body.Speed != nil {
		g.Speed = string(*req.Body.Speed)
	}
	err := s.admins.Change(ctx, func(tx Admins) error {
		if err := tx.SetBlitzGames(ctx, req.Tournament, req.Edition, g); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "blitz.games", blitzEditionKey(req.Tournament, req.Edition), req.Body)
	})
	switch {
	case errors.Is(err, store.ErrBadBlitzGameSettings):
		return PutAdminBlitzGames400JSONResponse{badRequest400(err.Error())}, nil
	case errors.Is(err, store.ErrNoBlitzEdition):
		return PutAdminBlitzGames404JSONResponse{notFound404("no such blitz edition")}, nil
	case err != nil:
		return nil, err
	}
	return PutAdminBlitzGames204Response{}, nil
}

// blitzGames is an edition's game settings as the API sends them.
func blitzGames(g store.BlitzGameSettings) BlitzGameSettings {
	out := BlitzGameSettings{CardSet: BlitzGameSettingsCardSet(g.CardSet), Rules: BlitzGameSettingsRules(g.Rules), ReserveSeconds: g.ReserveSeconds,
		ReadyMinutes: g.ReadyMinutes}
	if g.Speed != "" {
		speed := BlitzGameSettingsSpeed(g.Speed)
		out.Speed = &speed
	}
	return out
}

// myBlitzCGE is how a match's games are made on CGE, with its latest game g (nil for none) from side me's view.
func myBlitzCGE(settings store.BlitzGameSettings, g *store.BlitzCGEGame, me string) *MyBlitzCGE {
	out := &MyBlitzCGE{Speed: MyBlitzCGESpeed(settings.Speed), ReadyMinutes: settings.ReadyMinutes}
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
