// Background loop that launches due :00/:30 TTA Pulse slots and polls running CGE matches.
package main

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"os"
	"strings"
	"time"

	"ttacommunity/backend/internal/cge"
	"ttacommunity/backend/internal/store"
)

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

func runPulseLoop(ctx context.Context, admins *store.AdminStore, games cge.GamesClient, log *slog.Logger) {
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
