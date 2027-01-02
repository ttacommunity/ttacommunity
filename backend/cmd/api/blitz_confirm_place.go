// Confirm place: before a player confirms their place in a blitz edition linked to a CGE tournament, the api reads
// the players of that tournament's first stage from CGE and saves them, as the daily sync does.
package main

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"ttacommunity/backend/internal/cge"
	"ttacommunity/backend/internal/store"
)

// blitzStageFresh is how long a read of an edition's CGE stage serves every player who confirms.
const blitzStageFresh = 30 * time.Second

// blitzStageStore is what reading an edition's CGE stage afresh asks of the store: store.AdminStore's.
type blitzStageStore interface {
	BlitzCGEStage(ctx context.Context, slug, edition string) (store.BlitzCGEStage, bool, error)
	SaveCGEStagePlayers(ctx context.Context, tournament, number int, players []cge.StagePlayer, now time.Time) (bool, error)
}

// stagePlayers reads a CGE stage's players: cge.App's.
type stagePlayers interface {
	StagePlayers(ctx context.Context, id, number int) ([]cge.StagePlayer, error)
}

// blitzStages reads editions' CGE stages from cge into store.
type blitzStages struct {
	store blitzStageStore
	cge   stagePlayers
}

// RefreshBlitzStage reads the players of the first stage of the CGE tournament the edition is linked to, and saves
// them at now. It asks CGE nothing for an edition linked to none, for a stage no read of CGE listed (CGE is asked
// only for what it lists), or for one read within blitzStageFresh.
func (b *blitzStages) RefreshBlitzStage(ctx context.Context, slug, edition string, now time.Time) error {
	st, ok, err := b.store.BlitzCGEStage(ctx, slug, edition)
	if err != nil || !ok || !st.Listed || (st.ReadAt != nil && now.Sub(*st.ReadAt) < blitzStageFresh) {
		return err
	}
	players, err := b.cge.StagePlayers(ctx, st.Tournament, 1)
	if err != nil {
		return fmt.Errorf("reading CGE tournament %d's first stage: %w", st.Tournament, err)
	}
	_, err = b.store.SaveCGEStagePlayers(ctx, st.Tournament, 1, players, now)
	return err
}

// openBlitzStages reads editions' CGE stages into admins through CGE's API, as the application of getenv's
// CGE_CLIENT_ID and CGE_CLIENT_SECRET; nil without both or without admins, and confirming goes by the daily read. It
// is an error for keys CGE's client refuses.
func openBlitzStages(getenv func(string) string, admins *store.AdminStore) (*blitzStages, error) {
	id, secret := strings.TrimSpace(getenv("CGE_CLIENT_ID")), strings.TrimSpace(getenv("CGE_CLIENT_SECRET"))
	if admins == nil || id == "" || secret == "" {
		return nil, nil
	}
	app, err := cge.NewApp(cge.Config{ClientID: id, ClientSecret: secret}, &http.Client{Timeout: 10 * time.Second}, pauseFor)
	if err != nil {
		return nil, fmt.Errorf("CGE_CLIENT_ID and _SECRET: %w", err)
	}
	return &blitzStages{store: admins, cge: app}, nil
}

// pauseFor waits d, or until ctx ends.
func pauseFor(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
