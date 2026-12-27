// Admin's order of the tournament cards: the lists the site shows, and one list put in order.
package httpapi

import (
	"context"
	"errors"

	"ttacommunity/backend/internal/store"
)

func (s *server) GetAdminCardOrder(ctx context.Context, _ GetAdminCardOrderRequestObject) (GetAdminCardOrderResponseObject, error) {
	lists, err := s.admins.CardLists(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]CardList, len(lists))
	for i, l := range lists {
		cards := make([]OrderedCard, len(l.Cards))
		for j, c := range l.Cards {
			cards[j] = OrderedCard{Slug: c.Slug, Name: c.Name, IsGroup: c.IsGroup}
		}
		out[i] = CardList{Group: l.Group, Name: l.Name, Cards: cards}
	}
	return GetAdminCardOrder200JSONResponse{Body: out, Headers: GetAdminCardOrder200ResponseHeaders{CacheControl: cacheNone}}, nil
}

func (s *server) PutAdminCardOrder(ctx context.Context, req PutAdminCardOrderRequestObject) (PutAdminCardOrderResponseObject, error) {
	a, ok := adminFrom(ctx)
	if !ok {
		return nil, errors.New("admin route reached without the gate")
	}
	b := req.Body
	err := s.admins.Change(ctx, func(tx Admins) error {
		if err := tx.SetCardOrder(ctx, b.Group, b.Cards); err != nil {
			return err
		}
		return tx.Audit(ctx, a.DiscordID, "tournament.card_order", b.Group, b)
	})
	switch {
	case errors.Is(err, store.ErrNoTournament):
		return PutAdminCardOrder404JSONResponse{notFound404("no such group")}, nil
	case errors.Is(err, store.ErrNotInList):
		return PutAdminCardOrder400JSONResponse{badRequest400(store.ErrNotInList.Error())}, nil
	case err != nil:
		return nil, err
	}
	return PutAdminCardOrder204Response{}, nil
}
