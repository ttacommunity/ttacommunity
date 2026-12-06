// Admin's groups and tournaments: making a group of related tournaments or a tournament, and removing an empty one.
package httpapi

import (
	"context"
	"errors"

	"ttacommunity/backend/internal/store"
)

func (s *server) PostAdminGroup(ctx context.Context, req PostAdminGroupRequestObject) (PostAdminGroupResponseObject, error) {
	a, ok := adminFrom(ctx)
	if !ok {
		return nil, errors.New("admin route reached without the gate")
	}
	b := req.Body
	g := store.Group{Name: b.Name, Kind: string(b.Kind)}
	if b.Description != nil {
		g.Description = *b.Description
	}
	if b.Members != nil {
		g.Members = *b.Members
	}
	tournament := b.Tournament != nil && *b.Tournament
	if tournament && len(g.Members) > 0 {
		return PostAdminGroup400JSONResponse{badRequest400("a tournament holds seasons, not members")}, nil
	}
	var slug string
	err := s.admins.Change(ctx, func(tx Admins) error {
		var err error
		if tournament {
			if slug, err = tx.CreateTournament(ctx, g.Name, g.Kind, g.Description); err != nil {
				return err
			}
			return tx.Audit(ctx, a.DiscordID, "tournament.new", slug, b)
		}
		if slug, err = tx.CreateGroup(ctx, g); err != nil {
			return err
		}
		return tx.Audit(ctx, a.DiscordID, "tournament.group", slug, b)
	})
	switch {
	case errors.Is(err, store.ErrBadGroup), errors.Is(err, store.ErrGroupCycle):
		return PostAdminGroup400JSONResponse{badRequest400(err.Error())}, nil
	case errors.Is(err, store.ErrBadKind):
		return PostAdminGroup400JSONResponse{badRequest400(store.ErrBadKind.Error())}, nil
	case errors.Is(err, store.ErrNoTournament):
		return PostAdminGroup404JSONResponse{NotFoundJSONResponse{Body: Error{Error: "no such tournament"}, Headers: NotFoundResponseHeaders{CacheControl: cacheNone}}}, nil
	case err != nil:
		return nil, err
	}
	return PostAdminGroup201JSONResponse{Body: CreatedGroup{Slug: slug}, Headers: PostAdminGroup201ResponseHeaders{CacheControl: cacheNone}}, nil
}

func (s *server) DeleteAdminTournament(ctx context.Context, req DeleteAdminTournamentRequestObject) (DeleteAdminTournamentResponseObject, error) {
	me, ok, err := adminOnly(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return DeleteAdminTournament403JSONResponse{forbidden("only admins remove a tournament")}, nil
	}
	err = s.admins.Change(ctx, func(tx Admins) error {
		if err := tx.RemoveTournament(ctx, req.Tournament); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "tournament.remove", req.Tournament, map[string]any{})
	})
	switch {
	case errors.Is(err, store.ErrNoTournament):
		return DeleteAdminTournament404JSONResponse{notFound404("no such tournament")}, nil
	case errors.Is(err, store.ErrTournamentNotEmpty), errors.Is(err, store.ErrCGELinked):
		return DeleteAdminTournament400JSONResponse{badRequest400(err.Error())}, nil
	case err != nil:
		return nil, err
	}
	return DeleteAdminTournament204Response{}, nil
}
