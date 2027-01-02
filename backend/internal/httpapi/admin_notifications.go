// Admin's notification endpoints: the Discord webhooks notifications are posted to and the bot's channels, and a
// test post to one.
// Admins only.
package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"ttacommunity/backend/internal/notify"
	"ttacommunity/backend/internal/store"
)

const onlyAdminsNotifications = "only admins manage notifications"

// endpointOut is an endpoint as the API sends it.
func endpointOut(e store.NotificationEndpoint) NotificationEndpoint {
	events := make([]NotificationEvent, len(e.Events))
	for i, ev := range e.Events {
		events[i] = NotificationEvent(ev)
	}
	feeds := e.Feeds
	if feeds == nil {
		feeds = []int64{}
	}
	opts := make([]FeedOption, len(e.FeedOptions))
	for i, o := range e.FeedOptions {
		match := FeedOptionMatch(o.Match)
		opts[i] = FeedOption{Feed: o.Feed, Categories: orEmpty(o.Categories), Keywords: orEmpty(o.Keywords), Match: &match, WasLive: o.WasLive}
	}
	out := NotificationEndpoint{Id: e.ID, Name: e.Name, Kind: NotificationEndpointKind(e.Kind), WebhookId: e.WebhookID(), ChannelId: e.ChannelID, Format: NotificationFormat(e.Format), Events: events, Feeds: feeds, FeedOptions: opts, Prefix: e.Prefix,
		Paused: e.Paused, Forum: e.Forum, Username: e.Username, AvatarUrl: e.AvatarURL, RoleId: e.RoleID, ThreadId: e.ThreadID, BlitzReminderHours: e.BlitzReminderHours,
		Colour: e.Look.Colour, Text: FeedItemText(e.Look.Text), Image: e.Look.Image,
		LastSentAt: e.LastSentAt, LastErrorAt: e.LastErrorAt}
	if e.LastError != "" {
		out.LastError = &e.LastError
	}
	return out
}

// orEmpty is words, or none rather than nil, so the API sends a list.
func orEmpty(words []string) []string {
	if words == nil {
		return []string{}
	}
	return words
}

// endpointIn is the endpoint a setting asks for, a discord webhook when no format or kind is given, or the refusal of
// an unknown kind, format or event. The database checks the rest.
func endpointIn(b *NotificationEndpointSetting) (store.NotificationEndpoint, string) {
	if b == nil {
		return store.NotificationEndpoint{}, "an endpoint: name, url and events"
	}
	e := store.NotificationEndpoint{Name: b.Name, Kind: string(Webhook), Format: string(NotificationFormatDiscord), Events: []string{}, Feeds: []int64{}}
	if b.Kind != nil {
		if !b.Kind.Valid() {
			return store.NotificationEndpoint{}, "the kind is webhook or bot_channel"
		}
		e.Kind = string(*b.Kind)
	}
	if b.Url != nil {
		e.URL = *b.Url
	}
	if b.ChannelId != nil {
		e.ChannelID = *b.ChannelId
	}
	if b.Feeds != nil {
		e.Feeds = *b.Feeds
	}
	if b.FeedOptions != nil {
		for _, o := range *b.FeedOptions {
			match := FeedOptionMatchAll
			if o.Match != nil {
				if !o.Match.Valid() {
					return store.NotificationEndpoint{}, "a feed's match is all or any"
				}
				match = *o.Match
			}
			e.FeedOptions = append(e.FeedOptions, store.FeedOptions{Feed: o.Feed, Categories: o.Categories, Keywords: o.Keywords,
				Match: string(match), WasLive: o.WasLive})
		}
	}
	if b.Format != nil {
		if !b.Format.Valid() {
			return store.NotificationEndpoint{}, "the format is discord"
		}
		e.Format = string(*b.Format)
	}
	for _, ev := range b.Events {
		if !ev.Valid() {
			return store.NotificationEndpoint{}, "events are sign_up, blitz_report, feed_failing, ratings_run, ratings_top10, ratings_list, blitz_round, blitz_finished, blitz_reminder, blitz_sign_ups, blitz_threads, feedback, pulse_pact_report, blitz_game_failed and blitz_withdrawal"
		}
		e.Events = append(e.Events, string(ev))
	}
	if b.Prefix != nil {
		e.Prefix = *b.Prefix
	}
	e.Paused, e.Forum = b.Paused != nil && *b.Paused, b.Forum != nil && *b.Forum
	if b.Username != nil {
		e.Username = *b.Username
	}
	if b.AvatarUrl != nil {
		e.AvatarURL = *b.AvatarUrl
	}
	if b.RoleId != nil {
		e.RoleID = *b.RoleId
	}
	if b.ThreadId != nil {
		e.ThreadID = *b.ThreadId
	}
	if b.BlitzReminderHours != nil {
		e.BlitzReminderHours = *b.BlitzReminderHours
	}
	e.Look = store.DefaultLook
	if b.Colour != nil {
		e.Look.Colour = *b.Colour
	}
	if b.Text != nil {
		if !b.Text.Valid() {
			return store.NotificationEndpoint{}, "text is full, short or none"
		}
		e.Look.Text = string(*b.Text)
	}
	if b.Image != nil {
		e.Look.Image = *b.Image
	}
	return e, ""
}

// audited is the setting b as the audit log keeps it: its URL, the webhook's secret, written as the webhook's id.
func audited(b *NotificationEndpointSetting) NotificationEndpointSetting {
	a := *b
	if a.Url != nil && *a.Url != "" {
		id := "webhook " + store.NotificationEndpoint{URL: *a.Url}.WebhookID()
		a.Url = &id
	}
	return a
}

func (s *server) GetAdminNotificationEndpoints(ctx context.Context, _ GetAdminNotificationEndpointsRequestObject) (GetAdminNotificationEndpointsResponseObject, error) {
	_, ok, err := adminOnly(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return GetAdminNotificationEndpoints403JSONResponse{forbidden(onlyAdminsNotifications)}, nil
	}
	list, err := s.admins.NotificationEndpoints(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]NotificationEndpoint, len(list))
	for i, e := range list {
		out[i] = endpointOut(e)
	}
	return GetAdminNotificationEndpoints200JSONResponse{Body: out, Headers: GetAdminNotificationEndpoints200ResponseHeaders{CacheControl: cacheNone}}, nil
}

func (s *server) PostAdminNotificationEndpoint(ctx context.Context, req PostAdminNotificationEndpointRequestObject) (PostAdminNotificationEndpointResponseObject, error) {
	me, ok, err := adminOnly(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return PostAdminNotificationEndpoint403JSONResponse{forbidden(onlyAdminsNotifications)}, nil
	}
	e, msg := endpointIn(req.Body)
	if msg != "" {
		return PostAdminNotificationEndpoint400JSONResponse{badRequest400(msg)}, nil
	}
	err = s.admins.Change(ctx, func(tx Admins) error {
		var err error
		if e.ID, err = tx.AddNotificationEndpoint(ctx, e, s.now()); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "notification.endpoint.add", e.Name, audited(req.Body))
	})
	switch {
	case errors.Is(err, store.ErrBadNotificationEndpoint):
		return PostAdminNotificationEndpoint400JSONResponse{badRequest400(store.ErrBadNotificationEndpoint.Error())}, nil
	case err != nil:
		return nil, err
	}
	return PostAdminNotificationEndpoint201JSONResponse{Body: endpointOut(e), Headers: PostAdminNotificationEndpoint201ResponseHeaders{CacheControl: cacheNone}}, nil
}

func (s *server) PutAdminNotificationEndpoint(ctx context.Context, req PutAdminNotificationEndpointRequestObject) (PutAdminNotificationEndpointResponseObject, error) {
	me, ok, err := adminOnly(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return PutAdminNotificationEndpoint403JSONResponse{forbidden(onlyAdminsNotifications)}, nil
	}
	e, msg := endpointIn(req.Body)
	if msg != "" {
		return PutAdminNotificationEndpoint400JSONResponse{badRequest400(msg)}, nil
	}
	e.ID = req.Endpoint
	err = s.admins.Change(ctx, func(tx Admins) error {
		if err := tx.SetNotificationEndpoint(ctx, e); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "notification.endpoint.set", fmt.Sprint(e.ID), audited(req.Body))
	})
	switch {
	case errors.Is(err, store.ErrNoNotificationEndpoint):
		return PutAdminNotificationEndpoint404JSONResponse{notFound404("no such endpoint")}, nil
	case errors.Is(err, store.ErrBadNotificationEndpoint):
		return PutAdminNotificationEndpoint400JSONResponse{badRequest400(store.ErrBadNotificationEndpoint.Error())}, nil
	case err != nil:
		return nil, err
	}
	return PutAdminNotificationEndpoint204Response{}, nil
}

func (s *server) DeleteAdminNotificationEndpoint(ctx context.Context, req DeleteAdminNotificationEndpointRequestObject) (DeleteAdminNotificationEndpointResponseObject, error) {
	me, ok, err := adminOnly(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return DeleteAdminNotificationEndpoint403JSONResponse{forbidden(onlyAdminsNotifications)}, nil
	}
	err = s.admins.Change(ctx, func(tx Admins) error {
		if err := tx.RemoveNotificationEndpoint(ctx, req.Endpoint); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "notification.endpoint.remove", fmt.Sprint(req.Endpoint), map[string]any{})
	})
	switch {
	case errors.Is(err, store.ErrNoNotificationEndpoint):
		return DeleteAdminNotificationEndpoint404JSONResponse{notFound404("no such endpoint")}, nil
	case err != nil:
		return nil, err
	}
	return DeleteAdminNotificationEndpoint204Response{}, nil
}

// testOutcome says what a test post to e answered, its error worded for e's kind.
func testOutcome(e store.NotificationEndpoint, err error) NotificationTest {
	var refused *notify.RefusedError
	var lacking *notify.LackingError
	bot := e.Kind == "bot_channel"
	switch {
	case err == nil:
		return NotificationTest{Delivered: true, Message: "Posted: look for the test message in the channel"}
	case errors.As(err, &lacking) && len(lacking.Needed) > 0:
		return NotificationTest{Message: "Not posted: " + lacking.Error()}
	case errors.As(err, &lacking):
		return NotificationTest{Delivered: true, Message: "Posted: look for the test message in the channel. But " + lacking.Error()}
	case errors.Is(err, notify.ErrNoBot):
		return NotificationTest{Message: "The api has no bot token (DISCORD_BOT_TOKEN): a bot channel needs one"}
	case bot && errors.As(err, &refused) && refused.Status == http.StatusNotFound:
		return NotificationTest{Message: "Discord answered 404: the channel was deleted, or the bot cannot see it"}
	case bot && errors.As(err, &refused) && refused.Status == http.StatusForbidden:
		return NotificationTest{Message: "Discord answered 403: the bot lacks a permission in the channel"}
	case errors.As(err, &refused) && refused.Status == http.StatusNotFound:
		return NotificationTest{Message: "Discord answered 404: the webhook was deleted, or the URL is wrong"}
	case errors.As(err, &refused):
		return NotificationTest{Message: fmt.Sprintf("Discord answered %d", refused.Status)}
	}
	return NotificationTest{Message: "Discord could not be reached"}
}

func (s *server) PostAdminNotificationEndpointTest(ctx context.Context, req PostAdminNotificationEndpointTestRequestObject) (PostAdminNotificationEndpointTestResponseObject, error) {
	_, ok, err := adminOnly(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return PostAdminNotificationEndpointTest403JSONResponse{forbidden(onlyAdminsNotifications)}, nil
	}
	e, err := s.admins.NotificationEndpoint(ctx, req.Endpoint)
	if errors.Is(err, store.ErrNoNotificationEndpoint) {
		return PostAdminNotificationEndpointTest404JSONResponse{notFound404("no such endpoint")}, nil
	}
	if err != nil {
		return nil, err
	}
	return PostAdminNotificationEndpointTest200JSONResponse{Body: testOutcome(e, s.admins.PostTestNotification(ctx, e)),
		Headers: PostAdminNotificationEndpointTest200ResponseHeaders{CacheControl: cacheNone}}, nil
}
