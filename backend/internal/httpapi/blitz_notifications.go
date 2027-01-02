// How a player hears of their blitz games: their switches, and an email's link turning its emails off.
package httpapi

import (
	"context"

	"ttacommunity/backend/internal/store"
)

func (s *server) GetMyBlitzNotifications(ctx context.Context, _ GetMyBlitzNotificationsRequestObject) (GetMyBlitzNotificationsResponseObject, error) {
	a, err := accountFrom(ctx)
	if err != nil {
		return nil, err
	}
	n, err := s.signIns.BlitzNotifications(ctx, a.ID)
	if err != nil {
		return nil, err
	}
	return GetMyBlitzNotifications200JSONResponse{Body: blitzNotificationsJSON(n), Headers: GetMyBlitzNotifications200ResponseHeaders{CacheControl: cacheNone}}, nil
}

func (s *server) PatchMyBlitzNotifications(ctx context.Context, req PatchMyBlitzNotificationsRequestObject) (PatchMyBlitzNotificationsResponseObject, error) {
	a, err := accountFrom(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil || (req.Body.Email == nil && req.Body.Discord == nil && req.Body.Push == nil) {
		return PatchMyBlitzNotifications400JSONResponse{badRequest400("email, discord, push, or several")}, nil
	}
	n, err := s.signIns.SetBlitzNotifications(ctx, a.ID, store.BlitzNotificationsChange{Email: req.Body.Email, Discord: req.Body.Discord, Push: req.Body.Push})
	if err != nil {
		return nil, err
	}
	return PatchMyBlitzNotifications200JSONResponse{Body: blitzNotificationsJSON(n), Headers: PatchMyBlitzNotifications200ResponseHeaders{CacheControl: cacheNone}}, nil
}

func (s *server) UnsubscribeBlitzEmails(ctx context.Context, req UnsubscribeBlitzEmailsRequestObject) (UnsubscribeBlitzEmailsResponseObject, error) {
	if req.Body == nil || req.Body.Token == "" {
		return UnsubscribeBlitzEmails400JSONResponse{badRequest400("the link's token: token")}, nil
	}
	ok, err := s.signIns.UnsubscribeBlitzEmails(ctx, req.Body.Token)
	if err != nil {
		return nil, err
	}
	if !ok {
		return UnsubscribeBlitzEmails404JSONResponse{notFound404("that link is not one of ours: turn blitz emails off on your account page")}, nil
	}
	return UnsubscribeBlitzEmails204Response{}, nil
}

// blitzNotificationsJSON is n as the API sends it.
func blitzNotificationsJSON(n store.BlitzNotifications) BlitzNotifications {
	return BlitzNotifications{Email: n.Email, Discord: n.Discord, Push: n.Push}
}

// UnsubscribeBlitzEmailsInOneClick turns off the blitz emails of the account whose token a mail app posts, from the
// email's List-Unsubscribe header.
func (s *server) UnsubscribeBlitzEmailsInOneClick(ctx context.Context, req UnsubscribeBlitzEmailsInOneClickRequestObject) (UnsubscribeBlitzEmailsInOneClickResponseObject, error) {
	ok, err := s.signIns.UnsubscribeBlitzEmails(ctx, req.Token)
	if err != nil {
		return nil, err
	}
	if !ok {
		return UnsubscribeBlitzEmailsInOneClick404JSONResponse{notFound404("that link is not one of ours")}, nil
	}
	return UnsubscribeBlitzEmailsInOneClick200Response{}, nil
}
