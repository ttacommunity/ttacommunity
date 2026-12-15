// Admin's data: a summary of what is loaded, the export, and the standings check against CGE.
package httpapi

import (
	"context"
	"errors"
	"io"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"ttacommunity/backend/internal/enginejob"
	"ttacommunity/backend/internal/store"
)

const onlyAdminsSync = "only admins start a sync"

func (s *server) PostAdminSync(ctx context.Context, _ PostAdminSyncRequestObject) (PostAdminSyncResponseObject, error) {
	me, ok, err := adminOnly(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return PostAdminSync403JSONResponse{forbidden(onlyAdminsSync)}, nil
	}
	// The Job starts before the commit, so it runs unaudited only if the audit row or the commit fails.
	var job string
	err = s.admins.Change(ctx, func(tx Admins) error {
		var err error
		if job, err = tx.StartSync(ctx); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "sync.start", job, map[string]any{})
	})
	switch {
	case errors.Is(err, enginejob.ErrRunning):
		return PostAdminSync409JSONResponse{conflict409("a sync is already going")}, nil
	case errors.Is(err, enginejob.ErrNotSetUp):
		return PostAdminSync503JSONResponse{NotSetUpJSONResponse{Body: Error{Error: "starting a sync is not set up here"}, Headers: NotSetUpResponseHeaders{CacheControl: cacheNone}}}, nil
	case err != nil:
		return nil, err
	}
	return PostAdminSync202JSONResponse{Job: job}, nil
}

// GetAdminSync returns whether a sync is running and the newest one recorded, for admins.
func (s *server) GetAdminSync(ctx context.Context, _ GetAdminSyncRequestObject) (GetAdminSyncResponseObject, error) {
	if _, ok, err := adminOnly(ctx); err != nil {
		return nil, err
	} else if !ok {
		return GetAdminSync403JSONResponse{forbidden(onlyAdminsSync)}, nil
	}
	last, found, err := s.admins.NewestCGESync(ctx)
	if err != nil {
		return nil, err
	}
	going, err := s.admins.SyncGoing(ctx)
	if errors.Is(err, enginejob.ErrNotSetUp) {
		// Where no Job runs the sync, its own record says whether it is going.
		going, err = found && last.Status == "running", nil
	}
	if err != nil {
		s.log.Error("asking the cluster whether a sync is going failed; it is shown as not running", "err", err)
		going = false
	}
	body := SyncState{Running: going}
	if found {
		body.Last = &SyncRecord{StartedAt: last.StartedAt, FinishedAt: last.FinishedAt, Status: SyncStatus(last.Status), Log: last.Log}
		if st := last.Step; st.Number > 0 {
			body.Last.Step = &SyncStep{Number: st.Number, Of: st.Of, Name: st.Name, Done: st.Done, Total: st.Total}
		}
	}
	return GetAdminSync200JSONResponse{Body: body, Headers: GetAdminSync200ResponseHeaders{CacheControl: cacheNone}}, nil
}

func (s *server) GetAdminData(ctx context.Context, _ GetAdminDataRequestObject) (GetAdminDataResponseObject, error) {
	d, err := s.admins.DataSummary(ctx)
	if err != nil {
		return nil, err
	}
	body := DataSummary{
		Games: d.Games, NeverPlayed: d.NeverPlayed, Unplaced: d.Unplaced, Players: d.Players,
		LastLoad: d.LastLoad, LastLoadRefused: d.LastLoadRefused, DatabaseBytes: d.DatabaseBytes, RunsDiskBytes: d.RunsDiskBytes,
	}
	if d.LatestGame != nil {
		body.LatestGame = &openapi_types.Date{Time: *d.LatestGame}
	}
	going, err := s.admins.SyncGoing(ctx)
	if err != nil && !errors.Is(err, enginejob.ErrNotSetUp) {
		s.log.Error("asking the cluster whether a sync is going failed; it is shown as not running", "err", err)
	}
	body.SyncRunning = going && err == nil
	return GetAdminData200JSONResponse{Body: body, Headers: GetAdminData200ResponseHeaders{CacheControl: cacheNone}}, nil
}

func (s *server) GetAdminExport(ctx context.Context, _ GetAdminExportRequestObject) (GetAdminExportResponseObject, error) {
	me, ok := adminFrom(ctx)
	if !ok {
		return nil, errors.New("admin route reached without the gate")
	}
	err := s.admins.Change(ctx, func(tx Admins) error {
		return tx.Audit(ctx, me.DiscordID, "data.export", "all", map[string]any{})
	})
	if err != nil {
		return nil, err
	}
	r, w := io.Pipe()
	go func() {
		<-ctx.Done() // a download given up stops the export: its next write fails
		r.CloseWithError(ctx.Err())
	}()
	go func() {
		if err := s.admins.ExportZip(ctx, w); err != nil {
			s.log.Error("exporting the data failed", "err", err)
			w.CloseWithError(err)
			return
		}
		w.Close()
	}()
	return GetAdminExport200ApplicationzipResponse{
		Body: r,
		Headers: GetAdminExport200ResponseHeaders{
			CacheControl: cacheNone, ContentDisposition: `attachment; filename="ttacommunity-data.zip"`,
		},
	}, nil
}

func (s *server) GetAdminStandingsCheck(ctx context.Context, _ GetAdminStandingsCheckRequestObject) (GetAdminStandingsCheckResponseObject, error) {
	c, err := s.admins.CheckStandings(ctx)
	if err != nil {
		return nil, err
	}
	body := StandingsCheck{Stages: []StageCheck{}, StagesOnlyOnCge: c.StagesOnlyOnCGE}
	for _, st := range c.Stages {
		out := StageCheck{CgeTournament: st.CGETournament, CgeSeason: st.CGESeason, Name: st.Name,
			Players: st.Players, Agree: st.Agree, Differences: []StandingDifference{}}
		for _, d := range st.Differences {
			out.Differences = append(out.Differences, StandingDifference{
				CgeUser: d.CGEUser, Player: d.Player, Kind: StandingDifferenceKind(d.Kind),
				CgeGames: d.CGEGames, HeldGames: d.HeldGames, HeldNeverPlayed: d.HeldNeverPlayed, CgePoints: d.CGEPoints,
				CgePlaces: places(d.CGEPlaces), HeldPlaces: places(d.HeldPlaces),
			})
		}
		body.Stages = append(body.Stages, out)
	}
	return GetAdminStandingsCheck200JSONResponse{Body: body, Headers: GetAdminStandingsCheck200ResponseHeaders{CacheControl: cacheNone}}, nil
}

// places turns a player's places into the API's, null for a size not played.
func places(p store.Places) Places {
	size := func(counts []int) *[]int {
		if counts == nil {
			return nil
		}
		return &counts
	}
	return Places{P2: size(p.P2), P3: size(p.P3), P4: size(p.P4)}
}
