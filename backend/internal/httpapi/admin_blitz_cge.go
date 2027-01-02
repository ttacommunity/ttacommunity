// Admin's choice of the CGE tournament a blitz edition takes its players from.
package httpapi

import (
	"context"
	"errors"

	"ttacommunity/backend/internal/store"
)

func (s *server) GetAdminBlitzCge(ctx context.Context, req GetAdminBlitzCgeRequestObject) (GetAdminBlitzCgeResponseObject, error) {
	if !tournamentSlug.MatchString(req.Tournament) {
		return GetAdminBlitzCge404JSONResponse{notFound404("no such blitz edition")}, nil
	}
	linked, choices, err := s.admins.BlitzCGEChoices(ctx, req.Tournament, req.Edition)
	switch {
	case errors.Is(err, store.ErrNoBlitzEdition):
		return GetAdminBlitzCge404JSONResponse{notFound404("no such blitz edition")}, nil
	case err != nil:
		return nil, err
	}
	out := AdminBlitzCge{CgeTournament: linked, Choices: make([]BlitzCgeChoice, len(choices)), Running: s.syncRunning(ctx)}
	for i, c := range choices {
		out.Choices[i] = BlitzCgeChoice{CgeTournament: c.Tournament, Name: c.Name}
	}
	return GetAdminBlitzCge200JSONResponse(out), nil
}

func (s *server) PutAdminBlitzCge(ctx context.Context, req PutAdminBlitzCgeRequestObject) (PutAdminBlitzCgeResponseObject, error) {
	me, _ := adminFrom(ctx)
	if !tournamentSlug.MatchString(req.Tournament) {
		return PutAdminBlitzCge404JSONResponse{notFound404("no such blitz edition")}, nil
	}
	if req.Body == nil || req.Body.CgeTournament < 1 {
		return PutAdminBlitzCge400JSONResponse{badRequest400("cge_tournament: CGE's id for one of the edition's choices")}, nil
	}
	cge := req.Body.CgeTournament
	err := s.admins.Change(ctx, func(tx Admins) error {
		if err := tx.LinkBlitzCGE(ctx, req.Tournament, req.Edition, &cge); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "blitz.cge", blitzEditionKey(req.Tournament, req.Edition), req.Body)
	})
	switch {
	case errors.Is(err, store.ErrNoBlitzEdition):
		return PutAdminBlitzCge404JSONResponse{notFound404("no such blitz edition")}, nil
	case errors.Is(err, store.ErrNotACGEChoice), errors.Is(err, store.ErrBlitzCGELinkLocked):
		return PutAdminBlitzCge409JSONResponse{conflict409(err.Error())}, nil
	case err != nil:
		return nil, err
	}
	return PutAdminBlitzCge204Response{}, nil
}

func (s *server) DeleteAdminBlitzCge(ctx context.Context, req DeleteAdminBlitzCgeRequestObject) (DeleteAdminBlitzCgeResponseObject, error) {
	me, _ := adminFrom(ctx)
	if !tournamentSlug.MatchString(req.Tournament) {
		return DeleteAdminBlitzCge404JSONResponse{notFound404("no such blitz edition")}, nil
	}
	err := s.admins.Change(ctx, func(tx Admins) error {
		if err := tx.LinkBlitzCGE(ctx, req.Tournament, req.Edition, nil); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "blitz.cge.unlink", blitzEditionKey(req.Tournament, req.Edition), nil)
	})
	switch {
	case errors.Is(err, store.ErrNoBlitzEdition):
		return DeleteAdminBlitzCge404JSONResponse{notFound404("no such blitz edition")}, nil
	case errors.Is(err, store.ErrBlitzCGELinkLocked):
		return DeleteAdminBlitzCge409JSONResponse{conflict409(err.Error())}, nil
	case err != nil:
		return nil, err
	}
	return DeleteAdminBlitzCge204Response{}, nil
}
