// The one way a push leaves the api: a notice, sent to each device, with the devices gone forgotten.
package main

import (
	"context"
	"encoding/json"
	"errors"

	"ttacommunity/backend/internal/store"
	"ttacommunity/backend/internal/webpush"
)

// pushNotice is what a push shows: its title and text, the tag that names it (a notice with a tag already shown
// replaces that one, and Safari then does not alert again, so each thing told has its own), the site path a click
// opens, and whether it stays on screen until seen.
type pushNotice struct {
	Title, Body, Tag, URL string
	Urgent                bool
}

// pushSender sends one push to a device; *webpush.Sender is one.
type pushSender interface {
	Send(ctx context.Context, sub webpush.Subscription, payload []byte, ttlSeconds int) error
}

// pushResult is what a sendPush did: devices pushed to, gone (and forgotten), and failed, with the last failure.
type pushResult struct {
	Sent, Gone, Failed int
	Err                error
}

// sendPush sends n to each device, to arrive within ttl seconds, and forgets through forget (when not nil) each
// device its push service says is gone. It returns what happened, for the caller to log.
func sendPush(ctx context.Context, push pushSender, forget func(context.Context, string) error, devices []store.PushDevice, n pushNotice, ttl int) pushResult {
	payload, _ := json.Marshal(map[string]any{"title": n.Title, "body": n.Body, "tag": n.Tag, "url": n.URL, "urgent": n.Urgent})
	var r pushResult
	for _, d := range devices {
		err := push.Send(ctx, webpush.Subscription{Endpoint: d.Endpoint, P256DH: d.P256DH, Auth: d.Auth}, payload, ttl)
		switch {
		case errors.Is(err, webpush.ErrGone):
			r.Gone++
			if forget != nil {
				_ = forget(ctx, d.Endpoint)
			}
		case err != nil:
			r.Failed++
			r.Err = err
		default:
			r.Sent++
		}
	}
	return r
}
