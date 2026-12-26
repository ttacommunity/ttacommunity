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

// GetMyPushDevices lists the signed-in member's devices, marking the one at the endpoint given as this one.
func (s *server) GetMyPushDevices(ctx context.Context, req GetMyPushDevicesRequestObject) (GetMyPushDevicesResponseObject, error) {
	here := ""
	if req.Params.Endpoint != nil {
		here = *req.Params.Endpoint
	}
	if len(here) > 2048 {
		return GetMyPushDevices400JSONResponse{badRequest400("the endpoint is too long")}, nil
	}
	hash, _ := ctx.Value(sessionKey{}).([]byte)
	ds, err := s.signIns.MyPushDevices(ctx, hash, s.now())
	switch {
	case err == nil:
		return GetMyPushDevices200JSONResponse{
			Body:    myPushDevices(ds, here),
			Headers: GetMyPushDevices200ResponseHeaders{CacheControl: cacheNone},
		}, nil
	case errors.Is(err, store.ErrNoSession):
		return GetMyPushDevices401JSONResponse{signedOut401("not signed in")}, nil
	case errors.Is(err, store.ErrNotLinked), errors.Is(err, store.ErrMemberBanned):
		return GetMyPushDevices403JSONResponse{NotLinkedJSONResponse{Error: err.Error()}}, nil
	}
	return nil, err
}

// myPushDevices is a member's devices as their list shows them: each one's push service, never its address, and
// whether it is the device at here.
func myPushDevices(ds []store.MyPushDevice, here string) MyPushDevices {
	out := MyPushDevices{Devices: []MyPushDevice{}}
	for _, d := range ds {
		service := MyPushDeviceService(webpush.Service(d.Endpoint))
		if !service.Valid() {
			continue
		}
		out.Devices = append(out.Devices, MyPushDevice{Id: d.ID, Service: service, AddedAt: d.AddedAt, Here: d.Endpoint == here})
	}
	return out
}

// DeleteMyPushDevice removes one of the signed-in member's devices.
func (s *server) DeleteMyPushDevice(ctx context.Context, req DeleteMyPushDeviceRequestObject) (DeleteMyPushDeviceResponseObject, error) {
	hash, _ := ctx.Value(sessionKey{}).([]byte)
	err := s.signIns.RemoveMyPushDevice(ctx, hash, req.Device, s.now())
	switch {
	case err == nil:
		return DeleteMyPushDevice204Response{}, nil
	case errors.Is(err, store.ErrNoPushDevice):
		return DeleteMyPushDevice404JSONResponse{Error: err.Error()}, nil
	case errors.Is(err, store.ErrNoSession):
		return DeleteMyPushDevice401JSONResponse{signedOut401("not signed in")}, nil
	case errors.Is(err, store.ErrNotLinked), errors.Is(err, store.ErrMemberBanned):
		return DeleteMyPushDevice403JSONResponse{NotLinkedJSONResponse{Error: err.Error()}}, nil
	}
	return nil, err
}

// GetMyNewsPush answers whether the signed-in member gets site news on their devices.
func (s *server) GetMyNewsPush(ctx context.Context, _ GetMyNewsPushRequestObject) (GetMyNewsPushResponseObject, error) {
	hash, _ := ctx.Value(sessionKey{}).([]byte)
	on, err := s.signIns.MyNewsPush(ctx, hash, s.now())
	switch {
	case err == nil:
		return GetMyNewsPush200JSONResponse{Body: NewsPush{On: on}, Headers: GetMyNewsPush200ResponseHeaders{CacheControl: cacheNone}}, nil
	case errors.Is(err, store.ErrNoSession):
		return GetMyNewsPush401JSONResponse{signedOut401("not signed in")}, nil
	case errors.Is(err, store.ErrNotLinked), errors.Is(err, store.ErrMemberBanned):
		return GetMyNewsPush403JSONResponse{NotLinkedJSONResponse{Error: err.Error()}}, nil
	}
	return nil, err
}

// PutMyNewsPush turns site news on the signed-in member's devices on or off.
func (s *server) PutMyNewsPush(ctx context.Context, req PutMyNewsPushRequestObject) (PutMyNewsPushResponseObject, error) {
	if req.Body == nil {
		return PutMyNewsPush400JSONResponse{badRequest400("say whether news is on")}, nil
	}
	hash, _ := ctx.Value(sessionKey{}).([]byte)
	err := s.signIns.SetMyNewsPush(ctx, hash, req.Body.On, s.now())
	switch {
	case err == nil:
		return PutMyNewsPush204Response{}, nil
	case errors.Is(err, store.ErrNoSession):
		return PutMyNewsPush401JSONResponse{signedOut401("not signed in")}, nil
	case errors.Is(err, store.ErrNotLinked), errors.Is(err, store.ErrMemberBanned):
		return PutMyNewsPush403JSONResponse{NotLinkedJSONResponse{Error: err.Error()}}, nil
	}
	return nil, err
}
