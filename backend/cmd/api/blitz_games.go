// The blitz games step: blitz games whose players are both ready are made and started on CGE, and followed to
// their results.
package main

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"time"

	"ttacommunity/backend/internal/cge"
	"ttacommunity/backend/internal/store"
)

// blitzGamesEvery is how often the blitz games step runs: a game starts at most this long after its countdown.
const blitzGamesEvery = 15 * time.Second

// runBlitzGames runs the blitz games step until ctx ends: every fifteen seconds, or after as long as CGE asked us
// to wait, each run with a minute at most. Without admin's store or a games client there is nothing to run.
func runBlitzGames(ctx context.Context, admins *store.AdminStore, games cge.GamesClient, log *slog.Logger) {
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
	}
}
