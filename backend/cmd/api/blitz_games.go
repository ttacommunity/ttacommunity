// The blitz games step: blitz games whose players are both ready are made and started on CGE, and followed to
// their results; their players who chose Pulse's alerts are told each is starting.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/url"
	"strings"
	"time"

	"ttacommunity/backend/internal/cge"
	"ttacommunity/backend/internal/store"
	"ttacommunity/backend/internal/webpush"
)

// blitzGamesEvery is how often the blitz games step runs: a game starts at most this long after its countdown.
const blitzGamesEvery = 15 * time.Second

// runBlitzGames runs the blitz games step until ctx ends: every fifteen seconds, or after as long as CGE asked us
// to wait, each run with a minute at most, then tells the players of games starting who chose Pulse's alerts, by
// dm and push (either nil for none). Without admin's store or a games client there is nothing to run.
func runBlitzGames(ctx context.Context, admins *store.AdminStore, games cge.GamesClient, dm pulseDMBot, push *webpush.Sender, siteOrigin string, log *slog.Logger) {
	if admins == nil || games == nil {
		return
	}
	rng := rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), uint64(time.Now().UnixNano()>>1)))
	wait := blitzGamesEvery
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		round, cancel := context.WithTimeout(ctx, time.Minute)
		run, err := admins.RunBlitzGames(round, games, time.Now().UTC(), rng)
		cancel()
		wait = max(blitzGamesEvery, run.Wait)
		switch {
		case err != nil:
			log.Error("blitz games step failed", "err", err)
		case run.Started+run.Failed+run.Updated > 0 || run.Wait > 0:
			log.Info("blitz games step", "started", run.Started, "failed", run.Failed, "updated", run.Updated, "recorded", run.Recorded,
				"wait_s", int(run.Wait.Seconds()))
		}
		alerts, cancel := context.WithTimeout(ctx, time.Minute)
		sendBlitzAlerts(alerts, admins, dm, push, siteOrigin, time.Now().UTC(), log)
		cancel()
	}
}

// blitzWhere names al's game: the edition, round and game (a game past the first only).
func blitzWhere(al store.BlitzAlert) string {
	where := fmt.Sprintf("%s %s, round %d", al.Name, al.Edition, al.Round)
	if al.Game > 1 {
		where += fmt.Sprintf(", game %d", al.Game)
	}
	return where
}

// blitzPage is the path of al's edition on the site.
func blitzPage(al store.BlitzAlert) string {
	return "/blitz/?t=" + url.QueryEscape(al.Slug) + "&e=" + url.QueryEscape(al.Edition)
}

// blitzStarting is what al tells its player of a game starting: the Discord message, the push notice's body, and the
// edition's page path on the site at siteOrigin.
func blitzStarting(al store.BlitzAlert, siteOrigin string) (dm, body, path string) {
	where, path := blitzWhere(al), blitzPage(al)
	dm = fmt.Sprintf("⚡ Your blitz game is starting: %s. It opens in the TTA app in a minute. %s%s", where, strings.TrimRight(siteOrigin, "/"), path)
	return dm, where + ": it opens in the TTA app in a minute.", path
}

// blitzOpponentReady is what al tells its player of their opponent ready, as blitzStarting.
func blitzOpponentReady(al store.BlitzAlert, siteOrigin string) (dm, body, path string) {
	where, path := blitzWhere(al), blitzPage(al)
	ask := fmt.Sprintf("Say you're ready within %d minutes to start it.", al.Minutes)
	dm = fmt.Sprintf("⚡ %s is ready for your blitz game: %s. %s %s%s", al.Opponent, where, ask, strings.TrimRight(siteOrigin, "/"), path)
	return dm, fmt.Sprintf("%s is ready: %s. %s", al.Opponent, where, ask), path
}

// blitzAlertKind is one kind of blitz alert: how its alerts are claimed, worded and titled, and its name, in logs
// and in its notices' tags.
type blitzAlertKind struct {
	claim func(*store.AdminStore, context.Context, time.Time) ([]store.BlitzAlert, error)
	text  func(store.BlitzAlert, string) (string, string, string)
	title string
	name  string
}

var blitzAlertKinds = []blitzAlertKind{
	{(*store.AdminStore).ClaimBlitzReadyAlerts, blitzOpponentReady, "⚡ Your blitz opponent is ready", "ready"},
	{(*store.AdminStore).ClaimBlitzStartingAlerts, blitzStarting, "⚡ Your blitz game is starting", "starting"},
}

// blitzAlertTag names a kind of alert about al's game, so each game's alerts alert anew where a browser ignores
// renotify (Safari).
func blitzAlertTag(kind string, al store.BlitzAlert) string {
	return fmt.Sprintf("blitz-%s-%s-%s-%d-%d", kind, al.Slug, al.Edition, al.Round, al.Game)
}

// sendBlitzAlerts claims at now each kind's alerts and sends each by dm and push.
func sendBlitzAlerts(ctx context.Context, admins *store.AdminStore, dm pulseDMBot, push *webpush.Sender, siteOrigin string, now time.Time, log *slog.Logger) {
	if dm == nil && push == nil {
		return
	}
	for _, kind := range blitzAlertKinds {
		alerts, err := kind.claim(admins, ctx, now)
		if err != nil {
			log.Error("blitz alerts claim failed", "kind", kind.name, "err", err)
			continue
		}
		for _, al := range alerts {
			text, body, path := kind.text(al, siteOrigin)
			if dm != nil && al.DiscordUserID != "" {
				if err := dm.SendDM(ctx, al.DiscordUserID, text); err != nil {
					log.Warn("blitz alert discord dm failed", "kind", kind.name, "err", err)
				}
			}
			if push == nil || len(al.PushTargets) == 0 {
				continue
			}
			notice := pushNotice{Title: kind.title, Body: body, Tag: blitzAlertTag(kind.name, al), URL: path, Urgent: true}
			if r := sendPush(ctx, push, admins.DeletePulsePushEndpoint, al.PushTargets, notice, 120); r.Failed > 0 {
				log.Warn("blitz alert webpush failed", "kind", kind.name, "failed", r.Failed, "err", r.Err)
			}
		}
	}
}
