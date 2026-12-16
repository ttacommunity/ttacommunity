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

type pulseDMBot interface {
	SendDM(ctx context.Context, userID, content string) error
}

// openPulseWebPush builds Pulse's push sender from getenv's VAPID_PUBLIC_KEY and VAPID_PRIVATE_KEY, both or
// neither: neither leaves push off (nil). A push service is told to write to VAPID_SUBJECT, else to support,
// the address players write to. One key alone, keys that are no pair, or nobody to write to is an error.
func openPulseWebPush(getenv func(string) string, support string) (*webpush.Sender, error) {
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

// openPulseCGE returns what starts Pulse's games: CGE's API with getenv's CGE_CLIENT_ID and _SECRET when
// PULSE_CGE_GAMES is 1, a stand-in for this machine alone when PULSE_DEV_MOCK is 1, else nil: players start
// their games by hand. CGE's games without both keys, or the stand-in anywhere else, is an error.
func openPulseCGE(getenv func(string) string) (cge.GamesClient, error) {
	real, mock := getenv("PULSE_CGE_GAMES") == "1", getenv("PULSE_DEV_MOCK") == "1"
	id, secret := strings.TrimSpace(getenv("CGE_CLIENT_ID")), strings.TrimSpace(getenv("CGE_CLIENT_SECRET"))
	switch {
	case mock:
		if real || !strings.HasPrefix(getenv("API_ADDR"), "127.0.0.1:") || getenv("KUBERNETES_SERVICE_HOST") != "" {
			return nil, errors.New("PULSE_DEV_MOCK is for this machine alone: API_ADDR on 127.0.0.1, outside Kubernetes, and no PULSE_CGE_GAMES")
		}
		return cge.NewMockClient(time.Now), nil
	case real:
		if id == "" || secret == "" {
			return nil, errors.New("PULSE_CGE_GAMES needs CGE_CLIENT_ID and CGE_CLIENT_SECRET")
		}
		return cge.NewHTTPClient(cge.GamesConfig{Credentials: cge.Credentials{ClientID: id, ClientSecret: secret}}), nil
	}
	return nil, nil
}

func runPulseLoop(ctx context.Context, admins *store.AdminStore, games cge.GamesClient, dm pulseDMBot, push *webpush.Sender, siteOrigin string, log *slog.Logger) {
	if admins == nil {
		return
	}
	launchTick := time.NewTicker(10 * time.Second)
	pollTick := time.NewTicker(time.Minute)
	defer launchTick.Stop()
	defer pollTick.Stop()

	rng := rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), uint64(time.Now().UnixNano()>>1)))
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-launchTick.C:
			sendPulseReadyAlerts(ctx, admins, dm, push, siteOrigin, now.UTC(), log)
			if n, err := admins.LaunchDuePulseSlots(ctx, games, now.UTC(), rng); err != nil {
				log.Error("pulse slot launch failed", "err", err)
			} else if n > 0 {
				log.Info("pulse slots launched", "matches", n)
			}
		case now := <-pollTick.C:
			if n, err := admins.PollPulseMatches(ctx, games, now.UTC()); err != nil {
				log.Error("pulse match poll failed", "err", err)
			} else if n > 0 {
				log.Info("pulse matches updated", "updated", n)
			}
		}
	}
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
			payload, _ := json.Marshal(map[string]string{
				"title": "⚡ TTA Pulse Ready-Check Open",
				"body":  fmt.Sprintf("Confirm you're ready for the %s slot!", slotUTC),
				"url":   "/pulse/",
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
