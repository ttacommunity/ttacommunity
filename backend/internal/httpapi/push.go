// The site's push notifications: the key browsers subscribe with, and a member's devices.
package httpapi

import (
	"context"
	"errors"
	"strings"

	"ttacommunity/backend/internal/store"
	"ttacommunity/backend/internal/webpush"
)

// GetPushKey answers whether push is set up here and the key browsers subscribe with.
func (s *server) GetPushKey(_ context.Context, _ GetPushKeyRequestObject) (GetPushKeyResponseObject, error) {
	key := ""
	if s.signIns != nil {
		key = s.signIns.PushPublicKey()
	}
	return GetPushKey200JSONResponse{
		Body:    PushKey{Enabled: key != "", PublicKey: key},
		Headers: GetPushKey200ResponseHeaders{CacheControl: cacheNone},
	}, nil
}

// PutMyPush registers the signed-in member's device for push notifications.
func (s *server) PutMyPush(ctx context.Context, req PutMyPushRequestObject) (PutMyPushResponseObject, error) {
	if req.Body == nil || req.Body.Endpoint == "" || req.Body.P256dh == "" || req.Body.Auth == "" {
		return PutMyPush400JSONResponse{badRequest400("endpoint, p256dh and auth are required")}, nil
	}
	if !webpush.KnownService(req.Body.Endpoint) {
		return PutMyPush400JSONResponse{badRequest400("this browser's push service is not one we send to")}, nil
	}
	hash, _ := ctx.Value(sessionKey{}).([]byte)
	err := s.signIns.SavePushSubscription(ctx, hash, req.Body.Endpoint, req.Body.P256dh, req.Body.Auth, s.now())
	switch {
	case err == nil:
		return PutMyPush204Response{}, nil
	case errors.Is(err, store.ErrPulseBadPush):
		return PutMyPush400JSONResponse{badRequest400(err.Error())}, nil
	case errors.Is(err, store.ErrNoSession):
		return PutMyPush401JSONResponse{signedOut401("not signed in")}, nil
	case errors.Is(err, store.ErrNotLinked), errors.Is(err, store.ErrMemberBanned):
		return PutMyPush403JSONResponse{NotLinkedJSONResponse{Error: err.Error()}}, nil
	}
	return nil, err
}

// DeleteMyPush removes the signed-in member's device registered at an endpoint.
func (s *server) DeleteMyPush(ctx context.Context, req DeleteMyPushRequestObject) (DeleteMyPushResponseObject, error) {
	if strings.TrimSpace(req.Params.Endpoint) == "" || len(req.Params.Endpoint) > 2048 {
		return DeleteMyPush400JSONResponse{badRequest400("name the endpoint to remove")}, nil
	}
	hash, _ := ctx.Value(sessionKey{}).([]byte)
	err := s.signIns.DeletePushSubscription(ctx, hash, req.Params.Endpoint, s.now())
	switch {
	case err == nil:
		return DeleteMyPush204Response{}, nil
	case errors.Is(err, store.ErrPulseBadPush):
		return DeleteMyPush400JSONResponse{badRequest400(err.Error())}, nil
	case errors.Is(err, store.ErrNoSession):
		return DeleteMyPush401JSONResponse{signedOut401("not signed in")}, nil
	case errors.Is(err, store.ErrNotLinked), errors.Is(err, store.ErrMemberBanned):
		return DeleteMyPush403JSONResponse{NotLinkedJSONResponse{Error: err.Error()}}, nil
	}
	return nil, err
}

// PostMyPushTest pushes a test notification to the signed-in member's own device at the endpoint given.
func (s *server) PostMyPushTest(ctx context.Context, req PostMyPushTestRequestObject) (PostMyPushTestResponseObject, error) {
	if req.Body == nil || strings.TrimSpace(req.Body.Endpoint) == "" {
		return PostMyPushTest400JSONResponse{badRequest400("name the device's endpoint")}, nil
	}
	hash, _ := ctx.Value(sessionKey{}).([]byte)
	err := s.signIns.SendTestPush(ctx, hash, req.Body.Endpoint, s.now())
	switch {
	case err == nil:
		return PostMyPushTest204Response{}, nil
	case errors.Is(err, store.ErrPushNotYours):
		return PostMyPushTest404JSONResponse{Error: err.Error()}, nil
	case errors.Is(err, store.ErrPushTestCooldown):
		return PostMyPushTest429JSONResponse{Error: err.Error()}, nil
	case errors.Is(err, store.ErrPushOff):
		return PostMyPushTest503JSONResponse{Error: err.Error()}, nil
	case errors.Is(err, store.ErrNoSession):
		return PostMyPushTest401JSONResponse{signedOut401("not signed in")}, nil
	case errors.Is(err, store.ErrNotLinked), errors.Is(err, store.ErrMemberBanned):
		return PostMyPushTest403JSONResponse{NotLinkedJSONResponse{Error: err.Error()}}, nil
	}
	return nil, err
}
