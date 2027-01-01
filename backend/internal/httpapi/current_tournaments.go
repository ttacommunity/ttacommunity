// The tournaments on CGE's website that are not over, and who plays in each: a feature admin can hide.
package httpapi

import (
	"cmp"
	"context"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"ttacommunity/backend/internal/store"
)

// CurrentTournamentReads are the reads of the current tournaments' routes.
type CurrentTournamentReads interface {
	CurrentTournaments(ctx context.Context) ([]store.CurrentTournament, error)
	CurrentTournament(ctx context.Context, cgeTournament int) (store.CurrentPlayers, bool, error)
	CurrentTournamentsOf(ctx context.Context, player int64, cgeID string) ([]store.OwnCurrentTournament, error)
}

// currentTournament is t as the API gives it.
func currentTournament(t store.CurrentTournament) CurrentTournament {
	var season *CurrentSeason
	if s := t.Season; s != nil {
		season = &CurrentSeason{Label: s.Label, SeasonName: cmp.Or(s.SeasonName, "Season"), Stage: s.Stage, Only: s.Only, StagesAreSeasons: s.StagesAreSeasons, Chips: s.Chips}
	}
	return CurrentTournament{CgeTournament: t.CGETournament, Name: t.Name, State: CgeTournamentState(t.State), Slug: t.Slug,
		Stage: t.Stage, Season: season, Joined: t.Joined, Waiting: t.Waiting, Places: t.Places,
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
		body.Players[i] = CurrentTournamentPlayer{Name: p.Name, Known: p.Known, Waiting: p.Waiting, EliminatedIn: eliminatedIn(p.EliminatedIn)}
		if p.List != nil {
			body.Players[i].List = &ListFigures{Rating: p.List.Rating, Rd: p.List.RD, CRating: p.List.CRating, Rank: p.List.Rank}
		}
	}
	return GetCurrentTournament200JSONResponse{Body: body, Headers: GetCurrentTournament200ResponseHeaders{CacheControl: cacheCurrent}}, nil
}

// eliminatedIn is the stage a player went out in, nil for none.
func eliminatedIn(stage string) *string {
	if stage == "" {
		return nil
	}
	return &stage
}

// GetMyCurrentTournaments returns which of them the signed-in player joined or waits for.
func (s *server) GetMyCurrentTournaments(ctx context.Context, _ GetMyCurrentTournamentsRequestObject) (GetMyCurrentTournamentsResponseObject, error) {
	a, err := accountFrom(ctx)
	if err != nil {
		return nil, err
	}
	cgeID, err := s.signIns.OwnCGEID(ctx, a.ID)
	if err != nil {
		return nil, err
	}
	var player int64
	if a.Member != nil {
		player = a.Member.PlayerID
	}
	body := MyCurrentTournaments{Linked: cgeID != "" || player != 0, Tournaments: []MyCurrentTournament{}}
	if body.Linked {
		own, err := s.ratings.CurrentTournamentsOf(ctx, player, cgeID)
		if err != nil {
			return nil, err
		}
		for _, t := range own {
			body.Tournaments = append(body.Tournaments, MyCurrentTournament{CgeTournament: t.CGETournament, Waiting: t.Waiting, EliminatedIn: eliminatedIn(t.EliminatedIn)})
		}
	}
	return GetMyCurrentTournaments200JSONResponse{Body: body, Headers: GetMyCurrentTournaments200ResponseHeaders{CacheControl: cacheNone}}, nil
}
