// A signed-in blitz player's own match in a shown edition's latest round, and their answer to best of 3.
package httpapi

import (
	"context"
	"errors"
	"net/http"

	"ttacommunity/backend/internal/blitz"
	"ttacommunity/backend/internal/store"
)

// sideOf is which side of match m an entrant is, "" for neither or none.
func sideOf(m store.BlitzMatch, entry *int64) string {
	switch {
	case entry == nil:
		return ""
	case *entry == m.A:
		return "a"
	case m.B != nil && *entry == *m.B:
		return "b"
	}
	return ""
}

// myBlitzMatch finds the match of member in the edition's latest published round, as that player sees it; nil when
// they have none there.
func myBlitzMatch(ed store.BlitzEdition, member int64) *MyBlitzMatch {
	if len(ed.Rounds) == 0 {
		return nil
	}
	names, entry := map[int64]string{}, int64(0)
	for _, e := range ed.Entrants {
		names[e.ID] = e.Name
		if e.MemberID == member {
			entry = e.ID
		}
	}
	r := ed.Rounds[len(ed.Rounds)-1]
	for _, m := range r.Matches {
		me := ""
		switch {
		case entry != 0 && m.A == entry:
			me = "a"
		case entry != 0 && m.B != nil && *m.B == entry:
			me = "b"
		default:
			continue
		}
		out := &MyBlitzMatch{Id: m.ID, Round: r.Number, A: names[m.A], Me: MatchSide(me), Result: blitzResult(m), Ruled: m.Ruling != "",
			BestOf: m.BestOf, BestOfOffered: r.BestOf == 3, BestOfActions: []BlitzBestOfAction{}, Games: make([]MyBlitzGame, len(m.Games))}
		if m.B != nil {
			out.B = new(names[*m.B])
		}
		closed := ed.PairedRound != nil && *ed.PairedRound > r.Number
		for i, g := range m.Games {
			out.Games[i] = MyBlitzGame{Number: g.Number, Result: BlitzGameResult(g.Result), Game: apiGame(g.Game)}
		}
		state := blitz.BestOfMatch{Me: me, ProposedBy: sideOf(m, m.ProposedBy), Offered: r.BestOf == 3, BestOf: m.BestOf, Played: len(m.Games),
			Decided: m.Result != "", Bye: m.B == nil, Closed: closed}
		if p := state.ProposedBy; p != "" {
			out.ProposedBy = new(MatchSide(p))
		}
		for _, a := range blitz.BestOfActions(state) {
			out.BestOfActions = append(out.BestOfActions, BlitzBestOfAction(a))
		}
		if n := blitz.NextGame(state); n > 0 {
			out.NextGame = &n
		}
		return out
	}
	return nil
}

func (s *server) GetMyBlitzMatch(ctx context.Context, req GetMyBlitzMatchRequestObject) (GetMyBlitzMatchResponseObject, error) {
	l, err := accountFrom(ctx)
	if err != nil {
		return nil, err
	}
	if !tournamentSlug.MatchString(req.Tournament) {
		return GetMyBlitzMatch400JSONResponse{badRequest400("bad parameter: tournament")}, nil
	}
	ed, err := s.ratings.BlitzEdition(ctx, req.Tournament, req.Edition)
	if errors.Is(err, store.ErrNoBlitzEdition) {
		return GetMyBlitzMatch404JSONResponse{notFound404("no such blitz edition")}, nil
	}
	if err != nil {
		return nil, err
	}
	var body MyBlitz
	if l.Member != nil {
		body.Match = myBlitzMatch(ed, l.Member.ID)
		if c := opponentChoice(ed); c != nil && body.Match != nil && c.Match == body.Match.Id {
			body.Choice = c
		}
	}
	if body.Match != nil && body.Match.B != nil {
		g, err := s.ratings.BlitzCGEGame(ctx, body.Match.Id, s.now())
		if err != nil {
			return nil, err
		}
		body.Match.Cge = myBlitzCGE(g, string(body.Match.Me))
	}
	return GetMyBlitzMatch200JSONResponse{Body: body, Headers: GetMyBlitzMatch200ResponseHeaders{CacheControl: cacheNone}}, nil
}

// blitzRefusal is the status and message for a player's refused answer to best of 3, ready or choice of opponent; 0 for an error that
// is not a refusal.
func blitzRefusal(err error) (int, string) {
	switch {
	case errors.Is(err, store.ErrBlitzBye):
		return http.StatusBadRequest, err.Error()
	case errors.Is(err, store.ErrNoSession):
		return http.StatusUnauthorized, "not signed in"
	case errors.Is(err, store.ErrNotLinked), errors.Is(err, store.ErrMemberBanned), errors.Is(err, store.ErrNotYourMatch),
		errors.Is(err, store.ErrBlitzNoChoice):
		return http.StatusForbidden, err.Error()
	case errors.Is(err, store.ErrNoBlitzEdition):
		return http.StatusNotFound, "no such blitz edition"
	case errors.Is(err, store.ErrNoBlitzMatch):
		return http.StatusNotFound, "no such match"
	case errors.Is(err, store.ErrBadBlitzBestOf), errors.Is(err, store.ErrBadBlitzChoice):
		return http.StatusBadRequest, err.Error()
	case errors.Is(err, store.ErrBlitzRoundClosed), errors.Is(err, store.ErrBlitzGameNotNeeded),
		errors.Is(err, store.ErrBlitzBestOfNotOffered), errors.Is(err, store.ErrBlitzBestOfClosed),
		errors.Is(err, store.ErrBlitzGameStarted), errors.Is(err, store.ErrBlitzChoiceEarly):
		return http.StatusConflict, err.Error()
	}
	return 0, ""
}

func signedOut401(msg string) SignedOutJSONResponse {
	return SignedOutJSONResponse{Body: Error{Error: msg}, Headers: SignedOutResponseHeaders{CacheControl: cacheNone}}
}

func (s *server) PostMyBlitzBestOf(ctx context.Context, req PostMyBlitzBestOfRequestObject) (PostMyBlitzBestOfResponseObject, error) {
	if req.Body == nil || !req.Body.Answer.Valid() {
		return PostMyBlitzBestOf400JSONResponse{badRequest400("the answer: propose, accept, decline or withdraw")}, nil
	}
	hash, _ := ctx.Value(sessionKey{}).([]byte)
	err := s.signIns.AnswerBlitzBestOf(ctx, hash, req.Tournament, req.Edition, req.Match, string(req.Body.Answer), s.now())
	switch code, msg := blitzRefusal(err); code {
	case 0:
		if err != nil {
			return nil, err
		}
		return PostMyBlitzBestOf204Response{}, nil
	case http.StatusBadRequest:
		return PostMyBlitzBestOf400JSONResponse{badRequest400(msg)}, nil
	case http.StatusUnauthorized:
		return PostMyBlitzBestOf401JSONResponse{signedOut401(msg)}, nil
	case http.StatusForbidden:
		return PostMyBlitzBestOf403JSONResponse{NotYourMatchJSONResponse{Error: msg}}, nil
	case http.StatusNotFound:
		return PostMyBlitzBestOf404JSONResponse{notFound404(msg)}, nil
	default:
		return PostMyBlitzBestOf409JSONResponse{conflict409(msg)}, nil
	}
}
