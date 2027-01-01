// Background loop that launches due TTA Pulse slots, polls CGE matches, and sends ready-check alerts.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"ttacommunity/backend/internal/cge"
	"ttacommunity/backend/internal/store"
	"ttacommunity/backend/internal/webpush"
)

type pulseTestDMLimiter struct {
	mu       sync.Mutex
	cooldown time.Duration
	last     map[string]time.Time
}

func newPulseTestDMLimiter(cooldown time.Duration) *pulseTestDMLimiter {
	return &pulseTestDMLimiter{cooldown: cooldown, last: make(map[string]time.Time)}
}

func (l *pulseTestDMLimiter) Allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if prev, ok := l.last[key]; ok && now.Sub(prev) < l.cooldown {
		return false
	}
	l.last[key] = now
	return true
}

// officialDiscordInvite is the site's invite to the official TTA Discord (web/site/src/lib/links.ts), whose server
// the bot that sends ready checks is in; the server's id and name come from Discord's answer for it.
const officialDiscordInvite = "hNGVsJg"

// discordServer is what discordStatus asks Discord: which server an invite is for, and whether someone is in a server.
type discordServer interface {
	IsMember(ctx context.Context, guild, user string) (bool, error)
	InviteServer(ctx context.Context, code string) (string, string, error)
}

// keptServer is a discordServer that keeps Discord's answers a while: the invite's server an hour, and whether someone
// is in it ten minutes, so a settings page does not wait on Discord each time it opens.
type keptServer struct {
	discord  discordServer
	now      func() time.Time
	mu       sync.Mutex
	id, name string
	nameAt   time.Time
	members  map[string]keptAnswer
}

type keptAnswer struct {
	in bool
	at time.Time
}

func newKeptServer(discord discordServer, now func() time.Time) *keptServer {
	return &keptServer{discord: discord, now: now, members: map[string]keptAnswer{}}
}

// InviteServer returns the server code is for, asking Discord when the answer kept is an hour old; a failure is not kept.
func (k *keptServer) InviteServer(ctx context.Context, code string) (string, string, error) {
	k.mu.Lock()
	if k.id != "" && k.now().Sub(k.nameAt) < time.Hour {
		defer k.mu.Unlock()
		return k.id, k.name, nil
	}
	k.mu.Unlock()
	id, name, err := k.discord.InviteServer(ctx, code)
	if err != nil {
		return "", "", err
	}
	k.mu.Lock()
	k.id, k.name, k.nameAt = id, name, k.now()
	k.mu.Unlock()
	return id, name, nil
}

// IsMember says whether user is in the server, asking Discord when the answer kept is ten minutes old; a failure is not kept.
func (k *keptServer) IsMember(ctx context.Context, guild, user string) (bool, error) {
	k.mu.Lock()
	if a, ok := k.members[user]; ok && k.now().Sub(a.at) < 10*time.Minute {
		k.mu.Unlock()
		return a.in, nil
	}
	k.mu.Unlock()
	in, err := k.discord.IsMember(ctx, guild, user)
	if err != nil {
		return false, err
	}
	k.mu.Lock()
	k.members[user] = keptAnswer{in: in, at: k.now()}
	k.mu.Unlock()
	return in, nil
}

// discordStatus says where the Discord account discordID ("" for none) stands with the official server, asking bot
// (nil when the site has none, which is off); a Discord that does not answer is unavailable, never a guess.
func discordStatus(ctx context.Context, bot discordServer, discordID string) store.DiscordStatus {
	if bot == nil {
		return store.DiscordStatus{State: "off"}
	}
	server, name, err := bot.InviteServer(ctx, officialDiscordInvite)
	if err != nil {
		return store.DiscordStatus{State: "unavailable"}
	}
	if discordID == "" {
		return store.DiscordStatus{State: "no-login", Server: name}
	}
	in, err := bot.IsMember(ctx, server, discordID)
	switch {
	case err != nil:
		return store.DiscordStatus{State: "unavailable"}
	case in:
		return store.DiscordStatus{State: "member", Server: name}
	}
	return store.DiscordStatus{State: "not-member", Server: name}
}

type pulseDMBot interface {
	SendDM(ctx context.Context, userID, content string) error
}

// openWebPush builds the site's push sender from getenv's VAPID_PUBLIC_KEY and VAPID_PRIVATE_KEY, both or
// neither: neither leaves push off (nil). A push service is told to write to VAPID_SUBJECT, else to support,
// the address players write to. One key alone, keys that are no pair, or nobody to write to is an error.
func openWebPush(getenv func(string) string, support string) (*webpush.Sender, error) {
	pub, priv := strings.TrimSpace(getenv("VAPID_PUBLIC_KEY")), strings.TrimSpace(getenv("VAPID_PRIVATE_KEY"))
	if pub == "" && priv == "" {
		return nil, nil
	}
	if pub == "" || priv == "" {
		return nil, errors.New("VAPID_PUBLIC_KEY and VAPID_PRIVATE_KEY: set both, or neither to leave push off")
	}
	subject := strings.TrimSpace(getenv("VAPID_SUBJECT"))
	if subject == "" && support != "" {
		subject = "mailto:" + support
	}
	if subject == "" {
		return nil, errors.New("VAPID_SUBJECT, or EMAIL_SUPPORT, must say whom a push service writes to")
	}
	s, err := webpush.NewSender(webpush.Config{PublicKey: pub, PrivateKey: priv, Subject: subject})
	if err != nil {
		return nil, fmt.Errorf("VAPID_PUBLIC_KEY and VAPID_PRIVATE_KEY: %w", err)
	}
	return s, nil
}

// openPulseCGE returns what starts Pulse's games: CGE's API when getenv's CGE_CLIENT_ID and _SECRET are set, a
// stand-in for this machine alone when PULSE_DEV_MOCK is 1, else nil: Pulse then makes no game. One key without
// the other, or the stand-in anywhere else or beside the keys, is an error.
func openPulseCGE(getenv func(string) string) (cge.GamesClient, error) {
	id, secret := strings.TrimSpace(getenv("CGE_CLIENT_ID")), strings.TrimSpace(getenv("CGE_CLIENT_SECRET"))
	switch {
	case getenv("PULSE_DEV_MOCK") == "1":
		if id != "" || secret != "" || !strings.HasPrefix(getenv("API_ADDR"), "127.0.0.1:") || getenv("KUBERNETES_SERVICE_HOST") != "" {
			return nil, errors.New("PULSE_DEV_MOCK is for this machine alone: API_ADDR on 127.0.0.1, outside Kubernetes, and no CGE_CLIENT_ID")
		}
		return cge.NewMockClient(time.Now), nil
	case id != "" && secret != "":
		return cge.NewHTTPClient(cge.GamesConfig{Credentials: cge.Credentials{ClientID: id, ClientSecret: secret}}), nil
	case id != "" || secret != "":
		return nil, errors.New("CGE_CLIENT_ID and CGE_CLIENT_SECRET: set both, or neither")
	}
	return nil, nil
}

// pulseGamesEvery is how often the games step runs: with five matches a run, under CGE's 30 writes a minute.
const pulseGamesEvery = 20 * time.Second

// runPulseLoop runs Pulse's timed work until ctx ends. Every ten seconds it sends the ready alerts that are due,
// one round at a time in a goroutine of their own so a slow push service delays no launch, and launches the slots
// that are due. The games step runs beside it (runPulseGames).
func runPulseLoop(ctx context.Context, admins *store.AdminStore, games cge.GamesClient, dm pulseDMBot, push *webpush.Sender, siteOrigin string, log *slog.Logger) {
	if admins == nil {
		return
	}
	wake := make(chan struct{}, 1)
	go runPulseGames(ctx, admins, games, wake, log)
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	rng := rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), uint64(time.Now().UnixNano()>>1)))
	var alerting atomic.Bool
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			if alerting.CompareAndSwap(false, true) {
				go func() {
					defer alerting.Store(false)
					round, cancel := context.WithTimeout(ctx, time.Minute)
					defer cancel()
					sendPulseReadyAlerts(round, admins, dm, push, siteOrigin, now.UTC(), log)
				}()
			}
			launch, cancel := context.WithTimeout(ctx, 30*time.Second)
			n, err := admins.LaunchDuePulseSlots(launch, now.UTC(), rng)
			cancel()
			if err != nil {
				log.Error("pulse slot launch failed", "err", err)
			} else if n > 0 {
				log.Info("pulse matches made", "matches", n)
				select {
				case wake <- struct{}{}:
				default:
				}
			}
		}
	}
}

// runPulseGames runs the games step until ctx ends: every twenty seconds, immediately when wake signals a fresh
// slot launch (unless CGE asked us to wait longer), each run with a minute at most.
func runPulseGames(ctx context.Context, admins *store.AdminStore, games cge.GamesClient, wake <-chan struct{}, log *slog.Logger) {
	if games == nil {
		return
	}
	wait := pulseGamesEvery
	for {
		timer := time.NewTimer(wait)
		if wait == pulseGamesEvery {
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-wake:
				timer.Stop()
			case <-timer.C:
			}
		} else {
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		}
		round, cancel := context.WithTimeout(ctx, time.Minute)
		run, err := admins.RunPulseGames(round, games, time.Now().UTC())
		cancel()
		wait = max(pulseGamesEvery, run.Wait)
		switch {
		case err != nil:
			log.Error("pulse games step failed", "err", err)
		case run.Started+run.Failed+run.Updated > 0 || run.Wait > 0:
			log.Info("pulse games step", "started", run.Started, "failed", run.Failed, "updated", run.Updated, "wait_s", int(run.Wait.Seconds()))
		}
	}
}

// pulseReadyTag names a slot's ready-check notification by its start, as the site's readyCheckTag does, so each slot
// alerts anew where a browser ignores renotify (Safari).
func pulseReadyTag(startsAt time.Time) string {
	return fmt.Sprintf("pulse-ready-check-%d", startsAt.Unix())
}

func sendPulseReadyAlerts(ctx context.Context, admins *store.AdminStore, dm pulseDMBot, push *webpush.Sender, siteOrigin string, now time.Time, log *slog.Logger) {
	if dm == nil && push == nil {
		return
	}
	alerts, err := admins.ClaimPulseReadyAlerts(ctx, now)
	if err != nil {
		log.Error("pulse ready alerts claim failed", "err", err)
		return
	}
	pulseURL := strings.TrimRight(siteOrigin, "/") + "/pulse/"
	for _, al := range alerts {
		slotUTC := al.SlotStartsAt.UTC().Format("15:04 UTC")
		if dm != nil && al.DiscordUserID != "" {
			msg := fmt.Sprintf("⚡ **TTA Pulse Ready-Check Open** for the %s slot! Confirm ready here: %s", slotUTC, pulseURL)
			if err := dm.SendDM(ctx, al.DiscordUserID, msg); err != nil {
				log.Warn("pulse ready discord dm failed", "err", err)
			}
		}
		if push != nil && len(al.PushTargets) > 0 {
			payload, _ := json.Marshal(map[string]any{
				"title":  "⚡ TTA Pulse Ready-Check Open",
				"body":   fmt.Sprintf("Confirm you're ready for the %s slot!", slotUTC),
				"tag":    pulseReadyTag(al.SlotStartsAt),
				"url":    "/pulse/",
				"urgent": true,
			})
			for _, tgt := range al.PushTargets {
				err := push.Send(ctx, webpush.Subscription{
					Endpoint: tgt.Endpoint,
					P256DH:   tgt.P256DH,
					Auth:     tgt.Auth,
				}, payload, 120)
				if errors.Is(err, webpush.ErrGone) {
					_ = admins.DeletePulsePushEndpoint(ctx, tgt.Endpoint)
				} else if err != nil {
					log.Warn("pulse ready webpush failed", "err", err)
				}
			}
		}
	}
}
