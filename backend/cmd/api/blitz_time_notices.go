// Telling a blitz player of their opponent's answer about their match's time, a proposal or an acceptance: by
// email, Discord and push, in the player's language and zone, with a link to the game.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"strings"
	"time"

	"ttacommunity/backend/internal/discordbot"
	"ttacommunity/backend/internal/messages"
	"ttacommunity/backend/internal/resend"
	"ttacommunity/backend/internal/store"
	"ttacommunity/backend/internal/webpush"
)

// blitzTimeEvery is how often the time notices are claimed and sent.
const blitzTimeEvery = 15 * time.Second

// maxPushMessage is how much of a proposal's message a push notice shows, in characters.
const maxPushMessage = 120

// blitzTimeText is a time notice written out: the email, the Discord message, and the push notice's title, body
// and path on the site.
type blitzTimeText struct {
	mail              resend.Message
	dm                string
	title, body, path string
}

// blitzTimeTexts writes n for its player, linking to the site at site, and giving mail apps an unsubscribe button
// that posts to the api at api. Names and the message are plain text: as typed in the email and the push notice,
// escaped on Discord.
func blitzTimeTexts(n store.BlitzTimeNotice, site, api string) blitzTimeText {
	lang := messages.Of(n.Language)
	args := map[string]string{
		"player": n.From,
		"when":   messages.When(lang, n.StartsAt, n.Zone),
		"where": messages.Text(lang, "{tournament} {edition}, round {round}",
			map[string]string{"tournament": n.Name, "edition": n.Edition, "round": strconv.Itoa(n.Round)}),
	}
	lead, subject, title, next := "{player} proposes {when} for your blitz game in {where}.", "{player} proposes a time for your blitz game",
		"{player} proposes a time", "Accept it or propose another time on the site:"
	if n.Agreed {
		lead, subject, title, next = "{player} accepted {when} for your blitz game in {where}.", "{player} accepted the time of your blitz game",
			"{player} accepted your time", "See your game on the site:"
	}
	game := "/blitz/?t=" + url.QueryEscape(n.Slug) + "&e=" + url.QueryEscape(n.Edition) + "#your-game"
	path, link := messages.Page(lang, "", game), messages.Page(lang, site, game)
	said := messages.Text(lang, lead, args)
	text, dm, body := said+"\n\n", "⚡ "+discordbot.EscapeMarkdown(said), said
	if n.Message != "" {
		text += messages.Text(lang, "{player} wrote:", args) + "\n\n" + n.Message + "\n\n"
		dm += "\n" + discordbot.EscapeMarkdown(messages.Text(lang, "{player} wrote: {message}", map[string]string{"player": n.From, "message": n.Message}))
		body += " " + messages.Text(lang, "{player} wrote: {message}", map[string]string{"player": n.From, "message": cutRunes(n.Message, maxPushMessage)})
	}
	next = messages.Text(lang, next, nil)
	foot := "\n-- \n" + messages.Text(lang, "You get this email because you play in {where}.", args) + "\n" +
		messages.Text(lang, "To stop blitz emails, open this link:", nil) + "\n" + messages.Page(lang, site, "/account/unsubscribe/#"+n.Unsubscribe) + "\n" +
		messages.Text(lang, "Choose how you hear of your blitz games on your account page:", nil) + "\n" + messages.Page(lang, site, "/account/#notifications") + "\n"
	return blitzTimeText{
		mail: resend.Message{To: n.Email, Subject: messages.Text(lang, subject, args), Text: text + next + "\n" + link + "\n" + foot,
			Headers: map[string]string{
				"List-Unsubscribe":      "<" + strings.TrimRight(api, "/") + "/v1/auth/unsubscribe/" + url.PathEscape(n.Unsubscribe) + ">",
				"List-Unsubscribe-Post": "List-Unsubscribe=One-Click",
			}},
		dm:    dm + "\n" + next + " " + link,
		title: messages.Text(lang, title, args), body: body, path: path,
	}
}

// cutRunes is s cut to at most n characters, marked with an ellipsis when cut.
func cutRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// runBlitzTimeNotices claims and sends the time notices every blitzTimeEvery until ctx ends, by mail, dm and push
// (each nil for none), linking to the site at site and to the api at api to unsubscribe.
func runBlitzTimeNotices(ctx context.Context, admins *store.AdminStore, mail func(context.Context, resend.Message) error, dm pulseDMBot, push *webpush.Sender, site, api string, log *slog.Logger) {
	if admins == nil {
		return
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(blitzTimeEvery):
		}
		round, cancel := context.WithTimeout(ctx, time.Minute)
		sendBlitzTimeNotices(round, admins, mail, dm, push, site, api, time.Now().UTC(), log)
		cancel()
	}
}

// sendBlitzTimeNotices claims at now the time notices and sends each by mail, dm and push. A failed send is logged
// and not tried again: the player sees the time on the site.
func sendBlitzTimeNotices(ctx context.Context, admins *store.AdminStore, mail func(context.Context, resend.Message) error, dm pulseDMBot, push *webpush.Sender, site, api string, now time.Time, log *slog.Logger) {
	notices, err := admins.ClaimBlitzTimeNotices(ctx, now)
	if err != nil {
		log.Error("blitz time notices claim failed", "err", err)
		return
	}
	for _, n := range notices {
		t := blitzTimeTexts(n, site, api)
		if mail != nil && n.Email != "" {
			t.mail.IdempotencyKey = fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("blitz-time %d %d %s", n.MatchID, n.MemberID, now.Format(time.RFC3339Nano)))))
			if err := mail(ctx, t.mail); err != nil {
				log.Warn("blitz time notice email failed", "err", err)
			}
		}
		if dm != nil && n.DiscordUserID != "" {
			if err := dm.SendDM(ctx, n.DiscordUserID, t.dm); err != nil {
				log.Warn("blitz time notice discord dm failed", "err", err)
			}
		}
		if push == nil || len(n.PushTargets) == 0 {
			continue
		}
		payload, _ := json.Marshal(map[string]any{"title": t.title, "body": t.body, "tag": "blitz-time", "url": t.path})
		for _, tgt := range n.PushTargets {
			err := push.Send(ctx, webpush.Subscription{Endpoint: tgt.Endpoint, P256DH: tgt.P256DH, Auth: tgt.Auth}, payload, 3600)
			if errors.Is(err, webpush.ErrGone) {
				_ = admins.DeletePulsePushEndpoint(ctx, tgt.Endpoint)
			} else if err != nil {
				log.Warn("blitz time notice webpush failed", "err", err)
			}
		}
	}
}
