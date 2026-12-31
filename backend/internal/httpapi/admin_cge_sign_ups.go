package httpapi

import (
	"context"
	"errors"
	"slices"

	"ttacommunity/backend/internal/enginejob"
	"ttacommunity/backend/internal/store"
)

// syncRunning says whether a sync is running now; false when the cluster cannot be asked, which it logs.
func (s *server) syncRunning(ctx context.Context) bool {
	going, err := s.admins.SyncGoing(ctx)
	if err != nil && !errors.Is(err, enginejob.ErrNotSetUp) {
		s.log.Error("asking the cluster whether a sync is going failed; it is shown as not running", "err", err)
	}
	return going && err == nil
}

// signUpStage is a stage of CGE's with its players by status, as the API gives it.
func signUpStage(st store.CGESignUpCounts) AdminCgeSignUpStage {
	n := st.Players
	return AdminCgeSignUpStage{
		Stage: st.Stage, State: CgeStageState(st.State), StartedAt: st.StartedAt, FinishedAt: st.FinishedAt, PlayersReadAt: st.PlayersReadAt,
		Players: CgeSignUpCounts{Invited: n["invited"], Requested: n["requested"], Joined: n["joined"], Waiting: n["waiting"],
			Declined: n["declined"], Blocked: n["blocked"], NotParticipating: n["not_participating"]},
	}
}

// signUpTournament is a tournament of CGE's with its latest stage, as the API gives it.
func signUpTournament(t store.CGESignUpTournament) AdminCgeSignUpTournament {
	out := AdminCgeSignUpTournament{CgeTournament: t.Tournament, Name: t.Name, State: CgeTournamentState(t.State), ReadAt: t.ReadAt,
		AskedAt: t.AskedAt, LastFinishedAt: t.LastFinishedAt, Stages: t.Stages}
	if t.Latest != nil {
		latest := signUpStage(*t.Latest)
		out.Latest = &latest
	}
	return out
}

// GetAdminCgeSignUps lists CGE's tournaments whose stages were listed, each with its latest stage's players by
// status, and says whether a sync is running.
func (s *server) GetAdminCgeSignUps(ctx context.Context, _ GetAdminCgeSignUpsRequestObject) (GetAdminCgeSignUpsResponseObject, error) {
	list, err := s.admins.CGESignUpTournaments(ctx)
	if err != nil {
		return nil, err
	}
	body := AdminCgeSignUps{Running: s.syncRunning(ctx), Tournaments: make([]AdminCgeSignUpTournament, len(list))}
	for i, t := range list {
		body.Tournaments[i] = signUpTournament(t)
	}
	return GetAdminCgeSignUps200JSONResponse{Body: body, Headers: GetAdminCgeSignUps200ResponseHeaders{CacheControl: cacheNone}}, nil
}

// GetAdminCgeSignUpStages gives one of CGE's tournaments with its stages, the latest first; 404 for one whose
// stages were never listed.
func (s *server) GetAdminCgeSignUpStages(ctx context.Context, req GetAdminCgeSignUpStagesRequestObject) (GetAdminCgeSignUpStagesResponseObject, error) {
	t, stages, found, err := s.admins.CGESignUpStages(ctx, req.Tournament)
	if err != nil {
		return nil, err
	}
	if !found {
		return GetAdminCgeSignUpStages404JSONResponse{notFound404("no such tournament of CGE's has been read")}, nil
	}
	body := AdminCgeSignUpStages{Running: s.syncRunning(ctx), Tournament: signUpTournament(t), Stages: make([]AdminCgeSignUpStage, len(stages))}
	for i, st := range stages {
		body.Stages[i] = signUpStage(st)
	}
	return GetAdminCgeSignUpStages200JSONResponse{Body: body, Headers: GetAdminCgeSignUpStages200ResponseHeaders{CacheControl: cacheNone}}, nil
}

// GetAdminCgeSignUpPlayers gives one of CGE's stages with its players and their timeouts, in CGE's order; 404 for a
// stage whose players were never read.
func (s *server) GetAdminCgeSignUpPlayers(ctx context.Context, req GetAdminCgeSignUpPlayersRequestObject) (GetAdminCgeSignUpPlayersResponseObject, error) {
	t, stages, found, err := s.admins.CGESignUpStages(ctx, req.Tournament)
	if err != nil {
		return nil, err
	}
	at := slices.IndexFunc(stages, func(st store.CGESignUpCounts) bool { return st.Stage == req.Stage })
	var list store.CGESignUpPlayers
	if found = found && at >= 0; found {
		if list, found, err = s.admins.CGESignUpPlayers(ctx, req.Tournament, req.Stage, s.now()); err != nil {
			return nil, err
		}
	}
	if !found {
		return GetAdminCgeSignUpPlayers404JSONResponse{notFound404("that stage's players have not been read")}, nil
	}
	body := AdminCgeSignUpPlayers{Running: s.syncRunning(ctx), Tournament: signUpTournament(t), Stage: signUpStage(stages[at]),
		Players: make([]AdminCgeSignUpPlayer, len(list.Players))}
	if list.Series != "" {
		body.Series = &list.Series
	}
	for i, p := range list.Players {
		body.Players[i] = AdminCgeSignUpPlayer{Login: p.Login, Status: CgeSignUpStatus(p.Status), ChangedAt: p.ChangedAt,
			TimedOut: p.TimedOut, Games: p.Games, TournamentTimedOut: p.TournamentTimedOut, TournamentGames: p.TournamentGames,
			Timeouts: seededTimeouts(p.Timeouts)}
		if p.Player != "" {
			body.Players[i].Player = &list.Players[i].Player
		}
	}
	return GetAdminCgeSignUpPlayers200JSONResponse{Body: body, Headers: GetAdminCgeSignUpPlayers200ResponseHeaders{CacheControl: cacheNone}}, nil
}

// PostAdminCgeSignUpsFetch starts a Job that reads sign-ups from CGE's API, and audits it: of every tournament,
// of the one named, or of the players of its stage named. It names only a tournament we hold and a stage of it
// past planning.
func (s *server) PostAdminCgeSignUpsFetch(ctx context.Context, req PostAdminCgeSignUpsFetchRequestObject) (PostAdminCgeSignUpsFetchResponseObject, error) {
	me, ok := adminFrom(ctx)
	if !ok {
		return nil, errors.New("admin route reached without the gate")
	}
	var tournament, stage int
	if req.Body.CgeTournament != nil {
		tournament = *req.Body.CgeTournament
	}
	if req.Body.Stage != nil {
		stage = *req.Body.Stage
	}
	if tournament < 0 || stage < 0 || (stage != 0 && tournament == 0) {
		return PostAdminCgeSignUpsFetch400JSONResponse{badRequest400("cge_tournament and stage: numbers from 1, a stage only with its tournament")}, nil
	}
	if tournament != 0 {
		_, stages, found, err := s.admins.CGESignUpStages(ctx, tournament)
		if err != nil {
			return nil, err
		}
		held := func(st store.CGESignUpCounts) bool { return st.Stage == stage && st.State != "planned" }
		if !found || (stage != 0 && !slices.ContainsFunc(stages, held)) {
			return PostAdminCgeSignUpsFetch404JSONResponse{notFound404("no such tournament or stage of CGE's has been read")}, nil
		}
	}
	// The Job starts before the commit, so it runs unaudited only if the audit row or the commit fails.
	var job string
	err := s.admins.Change(ctx, func(tx Admins) error {
		var err error
		if job, err = tx.StartSignUpsFetch(ctx, tournament, stage); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "sign-ups.fetch", job, map[string]any{"cge_tournament": tournament, "stage": stage})
	})
	switch {
	case errors.Is(err, enginejob.ErrRunning):
		return PostAdminCgeSignUpsFetch409JSONResponse{conflict409("a sync is already going")}, nil
	case errors.Is(err, enginejob.ErrNotSetUp):
		return PostAdminCgeSignUpsFetch503JSONResponse{NotSetUpJSONResponse{Body: Error{Error: "reading the sign-ups is not set up here"}, Headers: NotSetUpResponseHeaders{CacheControl: cacheNone}}}, nil
	case err != nil:
		return nil, err
	}
	return PostAdminCgeSignUpsFetch202JSONResponse{Job: job}, nil
}
