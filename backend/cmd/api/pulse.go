// Background loop that launches due TTA Pulse slots, polls CGE matches, and sends ready-check alerts.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"os"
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

func openPulseWebPush(log *slog.Logger) *webpush.Sender {
	pub := strings.TrimSpace(os.Getenv("VAPID_PUBLIC_KEY"))
	priv := strings.TrimSpace(os.Getenv("VAPID_PRIVATE_KEY"))
	if pub == "" || priv == "" {
		return nil
	}
	s, err := webpush.NewSender(webpush.Config{
		PublicKey:  pub,
		PrivateKey: priv,
		Subject:    strings.TrimSpace(os.Getenv("VAPID_SUBJECT")),
	})
	if err != nil {
		log.Warn("TTA Pulse Web Push disabled: invalid VAPID keys", "err", err)
		return nil
	}
	log.Info("TTA Pulse Web Push enabled")
	return s
}

func openPulseCGE(addr string, log *slog.Logger) cge.GamesClient {
	if os.Getenv("PULSE_CGE_GAMES") == "1" {
		id := strings.TrimSpace(os.Getenv("CGE_CLIENT_ID"))
		secret := strings.TrimSpace(os.Getenv("CGE_CLIENT_SECRET"))
		if id != "" && secret != "" {
			return cge.NewHTTPClient(cge.GamesConfig{
				BaseURL:     strings.TrimSpace(os.Getenv("CGE_API_BASE_URL")),
				Credentials: cge.Credentials{ClientID: id, ClientSecret: secret},
			})
		}
	}
	if os.Getenv("PULSE_DEV_MOCK") == "1" && strings.HasPrefix(addr, "127.0.0.1:") && os.Getenv("KUBERNETES_SERVICE_HOST") == "" {
		log.Warn("TTA Pulse is using the in-memory mock CGE client for local development (PULSE_DEV_MOCK=1)")
		return cge.NewMockClient(time.Now)
	}
	log.Info("TTA Pulse running in manual game-creation mode (set PULSE_CGE_GAMES=1 to launch games via CGE API)")
	return nil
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
