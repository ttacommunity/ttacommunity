// Where a sync is, recorded as it goes for admin to show: its step, how far through it, and what it has written.
package main

import (
	"context"
	"io"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"ttacommunity/backend/internal/store"
)

// A sync's steps, in order.
const (
	stepFetch = iota + 1
	stepLoad
	stepAnonymise
	stepRate
	stepCleanUp
	stepSignUps
)

var stepNames = map[int]string{
	stepFetch:     "Fetching from CGE",
	stepLoad:      "Loading games",
	stepAnonymise: "Anonymising deleted accounts",
	stepRate:      "Rating and publishing",
	stepCleanUp:   "Deleting old runs",
	stepSignUps:   "Reading sign-ups",
}

// progress writes a sync's summary to out and, for a sync that is recorded (id not 0), keeps its step, how far
// through it and its log on the sync's record. Recording is best effort: a sync never fails for it.
type progress struct {
	out  io.Writer
	pool *pgxpool.Pool
	id   int64
	step store.CGESyncStep
}

// Write writes b to out and adds it to the sync's log.
func (p *progress) Write(b []byte) (int, error) {
	if p.id != 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = store.AppendCGESyncLog(ctx, p.pool, p.id, string(b))
	}
	return p.out.Write(b)
}

// start records that the sync is on step number, nothing of it done yet.
func (p *progress) start(ctx context.Context, number int) {
	p.step = store.CGESyncStep{Number: number, Of: len(stepNames), Name: stepNames[number]}
	p.record(ctx)
}

// at records how far through its step the sync is: done of total.
func (p *progress) at(ctx context.Context, done, total int) {
	p.step.Done, p.step.Total = done, total
	p.record(ctx)
}

func (p *progress) record(ctx context.Context) {
	if p.id != 0 {
		_ = store.SetCGESyncStep(ctx, p.pool, p.id, p.step)
	}
}

// watchRun records how far ranking's running run is, as the engine reports it, every interval until the
// returned function is called.
func (p *progress) watchRun(ctx context.Context, ranking string, every time.Duration) (stop func()) {
	if p.id == 0 {
		return func() {}
	}
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(every)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if at, of, ok, err := store.RunStep(ctx, p.pool, ranking); err == nil && ok {
					p.at(ctx, at, of)
				}
			}
		}
	}()
	return func() { cancel(); <-done }
}
