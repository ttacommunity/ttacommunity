// Telling a blitz player of their opponent's answer about their match's time, a proposal or an acceptance: by
// email, Discord and push, in the player's language and zone, with a link to the game.
package main

import (
	"context"
	"crypto/sha256"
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

// blitzTimeEvery is how often the time and choice notices are claimed and sent.
const blitzTimeEvery = 15 * time.Second

// maxPushMessage is how much of a proposal's message a push notice shows, in characters.
const maxPushMessage = 120

// blitzNoticeText is a blitz notice written out: the email, the Discord message, and the push notice's title, body
// and path on the site.
type blitzNoticeText struct {
	mail              resend.Message
	dm                string
	title, body, path string
}

// blitzTimeTexts writes n for its player, linking to the site at site, and giving mail apps an unsubscribe button
// that posts to the api at api. Names and the message are plain text: as typed in the email and the push notice,
// escaped on Discord.
func blitzTimeTexts(n store.BlitzTimeNotice, site, api string) blitzNoticeText {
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
	game := blitzGamePage(n.Slug, n.Edition)
	path, link := messages.Page(lang, "", game), messages.Page(lang, site, game)
	said := messages.Text(lang, lead, args)
	text, dm, body := said+"\n\n", "⚡ "+discordbot.EscapeMarkdown(said), said
	if n.Message != "" {
		text += messages.Text(lang, "{player} wrote:", args) + "\n\n" + n.Message + "\n\n"
		dm += "\n" + discordbot.EscapeMarkdown(messages.Text(lang, "{player} wrote: {message}", map[string]string{"player": n.From, "message": n.Message}))
		body += " " + messages.Text(lang, "{player} wrote: {message}", map[string]string{"player": n.From, "message": cutRunes(n.Message, maxPushMessage)})
	}
	next = messages.Text(lang, next, nil)
	return blitzNoticeText{
		mail:  blitzMail(lang, n.Email, n.Unsubscribe, messages.Text(lang, subject, args), text+next+"\n"+link+"\n", args["where"], site, api),
		dm:    dm + "\n" + next + " " + link,
		title: messages.Text(lang, title, args), body: body, path: path,
	}
}

// blitzGamePage is the path of edition's page of series slug, at its player's game.
func blitzGamePage(slug, edition string) string {
	return "/blitz/?t=" + url.QueryEscape(slug) + "&e=" + url.QueryEscape(edition) + "#your-game"
}

// blitzMail is a blitz email in lang to address: text, then a footer saying it came because the player plays in
// where, with the link that stops blitz emails (carrying token) and the way to choose how they hear of their games,
// on the site at site; mail apps get a one-click unsubscribe that posts to the api at api.
func blitzMail(lang messages.Lang, address, token, subject, text, where, site, api string) resend.Message {
	foot := "\n-- \n" + messages.Text(lang, "You get this email because you play in {where}.", map[string]string{"where": where}) + "\n" +
		messages.Text(lang, "To stop blitz emails, open this link:", nil) + "\n" + messages.Page(lang, site, "/account/unsubscribe/#"+token) + "\n" +
		messages.Text(lang, "Choose how you hear of your blitz games on your account page:", nil) + "\n" + messages.Page(lang, site, "/account/#notifications") + "\n"
	return resend.Message{To: address, Subject: subject, Text: text + foot,
		Headers: map[string]string{
			"List-Unsubscribe":      "<" + strings.TrimRight(api, "/") + "/v1/auth/unsubscribe/" + url.PathEscape(token) + ">",
			"List-Unsubscribe-Post": "List-Unsubscribe=One-Click",
		}}
}

// cutRunes is s cut to at most n characters, marked with an ellipsis when cut.
func cutRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// runBlitzTimeNotices claims and sends the time and choice notices every blitzTimeEvery until ctx ends, by mail, dm and push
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

// sendBlitzTimeNotices claims at now the time notices and the stepladder choice notices, and sends each by mail, dm
// and push. A failed send is logged and not tried again: the player sees it on the site.
func sendBlitzTimeNotices(ctx context.Context, admins *store.AdminStore, mail func(context.Context, resend.Message) error, dm pulseDMBot, push *webpush.Sender, site, api string, now time.Time, log *slog.Logger) {
	notices, err := admins.ClaimBlitzTimeNotices(ctx, now)
	if err != nil {
		log.Error("blitz time notices claim failed", "err", err)
		return
	}
	for _, n := range notices {
		key := fmt.Sprintf("blitz-time %d %d %s", n.MatchID, n.MemberID, now.Format(time.RFC3339Nano))
		sendBlitzNotice(ctx, admins, mail, dm, push, blitzTimeTexts(n, site, api), n.Email, n.DiscordUserID, n.PushTargets, blitzTimeTag(n), key, log)
	}
	choices, err := admins.ClaimBlitzChoiceNotices(ctx, now)
	if err != nil {
		log.Error("blitz choice notices claim failed", "err", err)
		return
	}
	for _, n := range choices {
		key := fmt.Sprintf("blitz-choice %d %s", n.MatchID, now.Format(time.RFC3339Nano))
		sendBlitzNotice(ctx, admins, mail, dm, push, blitzChoiceTexts(n, site, api), n.Email, n.DiscordUserID, n.PushTargets, blitzChoiceTag(n), key, log)
	}
}

// sendBlitzNotice sends t by mail to email, by dm to discord and by push to targets (each skipped when nil or
// empty), the email once for key and the push notices under tag. A failed send is logged and not tried again.
func sendBlitzNotice(ctx context.Context, admins *store.AdminStore, mail func(context.Context, resend.Message) error, dm pulseDMBot, push *webpush.Sender, t blitzNoticeText, email, discord string, targets []store.PushDevice, tag, key string, log *slog.Logger) {
	if mail != nil && email != "" {
		t.mail.IdempotencyKey = fmt.Sprintf("%x", sha256.Sum256([]byte(key)))
		if err := mail(ctx, t.mail); err != nil {
			log.Warn("blitz notice email failed", "tag", tag, "err", err)
		}
	}
	if dm != nil && discord != "" {
		if err := dm.SendDM(ctx, discord, t.dm); err != nil {
			log.Warn("blitz notice discord dm failed", "tag", tag, "err", err)
		}
	}
	if push == nil || len(targets) == 0 {
		return
	}
	notice := pushNotice{Title: t.title, Body: t.body, Tag: tag, URL: t.path}
	if r := sendPush(ctx, push, admins.DeletePulsePushEndpoint, targets, notice, 3600); r.Failed > 0 {
		log.Warn("blitz notice webpush failed", "tag", tag, "failed", r.Failed, "err", r.Err)
	}
}

// blitzTimeTag names a time notice by its match, the time, and whether it was proposed or agreed, so an acceptance
// alerts after its proposal where a browser ignores renotify (Safari).
func blitzTimeTag(n store.BlitzTimeNotice) string {
	how := "proposed"
	if n.Agreed {
		how = "agreed"
	}
	return fmt.Sprintf("blitz-time-%d-%d-%s", n.MatchID, n.StartsAt.Unix(), how)
}

// blitzChoiceTag names a stepladder choice notice by its match.
func blitzChoiceTag(n store.BlitzChoiceNotice) string {
	return fmt.Sprintf("blitz-choice-%d", n.MatchID)
}
