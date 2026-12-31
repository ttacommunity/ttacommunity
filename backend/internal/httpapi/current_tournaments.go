// The tournaments on CGE's website that are not over, and who plays in each: a feature admin can hide.
package httpapi

import (
	"context"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"ttacommunity/backend/internal/store"
)

// CurrentTournamentReads are the reads of the current tournaments' routes.
type CurrentTournamentReads interface {
	CurrentTournaments(ctx context.Context) ([]store.CurrentTournament, error)
	CurrentTournament(ctx context.Context, cgeTournament int) (store.CurrentPlayers, bool, error)
}

// currentTournament is t as the API gives it.
func currentTournament(t store.CurrentTournament) CurrentTournament {
	return CurrentTournament{CgeTournament: t.CGETournament, Name: t.Name, State: CgeTournamentState(t.State), Slug: t.Slug,
		Stage: t.Stage, Joined: t.Joined, Waiting: t.Waiting, Places: t.Places,
		StartedAt: t.StartedAt, LastFinishedAt: t.LastFinishedAt, AskedAt: t.AskedAt}
}

// GetCurrentTournaments lists the tournaments CGE lists as not finished.
func (s *server) GetCurrentTournaments(ctx context.Context, _ GetCurrentTournamentsRequestObject) (GetCurrentTournamentsResponseObject, error) {
	list, err := s.ratings.CurrentTournaments(ctx)
	if err != nil {
		return nil, err
	}
	body := CurrentTournaments{Tournaments: make([]CurrentTournament, len(list))}
	for i, t := range list {
		body.Tournaments[i] = currentTournament(t)
	}
	return GetCurrentTournaments200JSONResponse{Body: body, Headers: GetCurrentTournaments200ResponseHeaders{CacheControl: cacheCurrent}}, nil
}

// GetCurrentTournament returns one of them with the players of its latest stage.
func (s *server) GetCurrentTournament(ctx context.Context, req GetCurrentTournamentRequestObject) (GetCurrentTournamentResponseObject, error) {
	got, found, err := s.ratings.CurrentTournament(ctx, req.CgeTournament)
	if err != nil {
		return nil, err
	}
	if !found {
		return GetCurrentTournament404JSONResponse{notFound404("no such tournament, or it is over")}, nil
	}
	body := CurrentTournamentPlayers{Tournament: currentTournament(got.Tournament), Players: make([]CurrentTournamentPlayer, len(got.Players))}
	if got.RatingsMonth != nil {
		body.RatingsMonth = &openapi_types.Date{Time: *got.RatingsMonth}
	}
	for i, p := range got.Players {
		body.Players[i] = CurrentTournamentPlayer{Name: p.Name, Known: p.Known, Waiting: p.Waiting}
		if p.List != nil {
			body.Players[i].List = &ListFigures{Rating: p.List.Rating, Rd: p.List.RD, CRating: p.List.CRating, Rank: p.List.Rank}
		}
	}
	return GetCurrentTournament200JSONResponse{Body: body, Headers: GetCurrentTournament200ResponseHeaders{CacheControl: cacheCurrent}}, nil
}
