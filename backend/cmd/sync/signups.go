// A sync reads the players of CGE's stages, with where each stands, from CGE's API.
package main

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"ttacommunity/backend/internal/cge"
	"ttacommunity/backend/internal/store"
)

// signUpsSource is what reading the sign-ups asks of CGE's API: cge.App's.
type signUpsSource interface {
	Tournaments(ctx context.Context, since time.Time) ([]cge.TournamentRef, error)
	Stages(ctx context.Context, id int) ([]cge.StageRef, error)
	Stage(ctx context.Context, id, number int) (cge.Stage, error)
	StagePlayers(ctx context.Context, id, number int) ([]cge.StagePlayer, error)
}

// signUpsAsk narrows a read of the sign-ups: to one tournament (CGE's id for it; 0 for every tournament), read
// whether or not it changed, and in it to the players of one stage (its number; 0 for the stages readsPlayers
// tells), read whatever its state.
type signUpsAsk struct {
	tournament, stage int
}

// readsSignUps says whether the sign-ups of ref, a tournament CGE lists, are read: one never read, changed since it
// was (held, by its id), or not over and held without the players of the last stage played.
func readsSignUps(ref cge.TournamentRef, held map[int]store.CGESignUpsRead) bool {
	read, before := held[ref.ID]
	if !before || !ref.ChangedAt.Before(read.ReadAt) {
		return true
	}
	states := map[int]string{}
	for n, st := range read.Stages {
		states[n] = st.State
	}
	last := lastPlayed(ref.State, states)
	return last != 0 && !read.Stages[last].PlayersRead
}

// lastPlayed is the last finished stage of a tournament CGE lists in state, by its stages' states: 0 when the
// tournament is over, another stage is running, or none has finished.
func lastPlayed(state string, stages map[int]string) int {
	last := 0
	for n, s := range stages {
		if s == "running" || state == "finished" {
			return 0
		}
		if s == "finished" {
			last = max(last, n)
		}
	}
	return last
}

// readsPlayers says whether the players of a stage CGE lists in state are read, held being what we hold of it:
// while it is preparing, once more after for one held as preparing, and once for one never read that is running or
// the last its tournament played (last). Any other finished stage never read is read only when asked for.
func readsPlayers(state string, last bool, held store.CGESignUpStageHeld) bool {
	return state == "preparing" || held.State == "preparing" || ((state == "running" || last) && !held.PlayersRead)
}

// fetchSignUps reads from src the tournaments it lists that ask and readsSignUps tell: each one's stages, and the
// players and places of those ask and readsPlayers tell. It also returns the ids of the tournaments it left alone because
// CGE lists them as not changed. It asks only for the tournaments and stages CGE lists, and it is an error when
// CGE does not list the tournament or the stage asked for.
func fetchSignUps(ctx context.Context, src signUpsSource, held map[int]store.CGESignUpsRead, ask signUpsAsk) ([]store.CGESignUps, []int, error) {
	list, err := src.Tournaments(ctx, time.Time{})
	if err != nil {
		return nil, nil, err
	}
	var read []store.CGESignUps
	var unchanged []int
	for _, ref := range list {
		if ask.tournament != 0 && ref.ID != ask.tournament {
			continue
		}
		if ask.tournament == 0 && !readsSignUps(ref, held) {
			unchanged = append(unchanged, ref.ID)
			continue
		}
		stages, err := src.Stages(ctx, ref.ID)
		if err != nil {
			return nil, nil, err
		}
		got := store.CGESignUps{Tournament: ref.ID, Name: ref.Name, State: ref.State}
		asked := false
		states := map[int]string{}
		for _, st := range stages {
			states[st.Number] = st.State
		}
		last := lastPlayed(ref.State, states)
		for _, st := range stages {
			stage := store.CGESignUpStage{Number: st.Number, State: st.State, StartedAt: st.StartedAt, FinishedAt: st.FinishedAt}
			if ask.stage == st.Number || ask.stage == 0 && readsPlayers(st.State, st.Number == last, held[ref.ID].Stages[st.Number]) {
				if stage.Players, err = src.StagePlayers(ctx, ref.ID, st.Number); err != nil {
					return nil, nil, err
				}
				detail, err := src.Stage(ctx, ref.ID, st.Number)
				if err != nil {
					return nil, nil, err
				}
				stage.Places = detail.Settings.Places()
				stage.Read, asked = true, asked || ask.stage == st.Number
			}
			got.Stages = append(got.Stages, stage)
		}
		if ask.stage != 0 && !asked {
			return nil, nil, fmt.Errorf("CGE lists no stage %d of tournament %d", ask.stage, ask.tournament)
		}
		read = append(read, got)
	}
	if ask.tournament != 0 && len(read) == 0 {
		return nil, nil, fmt.Errorf("CGE lists no tournament %d shared with us", ask.tournament)
	}
	return read, unchanged, nil
}

// signUps reads the sign-ups ask tells from src, writes them to pool's database as read when it began (only with apply)
// and says to w how many it read.
func signUps(ctx context.Context, w io.Writer, src signUpsSource, pool *pgxpool.Pool, ask signUpsAsk, apply bool, now func() time.Time) error {
	start := now()
	held, err := store.CGESignUpsHeld(ctx, pool)
	if err != nil {
		return err
	}
	read, unchanged, err := fetchSignUps(ctx, src, held, ask)
	if err != nil {
		return err
	}
	stages, players := 0, 0
	for _, t := range read {
		for _, st := range t.Stages {
			if st.Read {
				stages++
				players += len(st.Players)
			}
		}
	}
	if apply {
		if err := store.WriteCGESignUps(ctx, pool, read, unchanged, start); err != nil {
			return err
		}
	}
	wrote := "written"
	if !apply {
		wrote = "nothing is written without -apply"
	}
	fmt.Fprintf(w, "sign-ups: %d tournaments read, with %d stages' players: %d players (%s)\n", len(read), stages, players, wrote)
	return nil
}
