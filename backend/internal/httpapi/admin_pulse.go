// Admin endpoints for managing TTA Pulse seasons and pact violation reports.
package httpapi

import (
	"context"
	"errors"
	"strconv"

	"ttacommunity/backend/internal/store"
)

func toPulseSeasonInfo(r store.PulseSeasonRow) PulseSeasonInfo {
	return PulseSeasonInfo{
		Slug:                 r.Slug,
		Name:                 r.Name,
		StartsAt:             r.StartsAt,
		EndsAt:               r.EndsAt,
		Speed:                r.Speed,
		CardSet:              r.CardSet,
		Rules:                r.Rules,
		CustomReserveSeconds: r.CustomReserveSeconds,
		Seating2v2:           PulseSeasonInfoSeating2v2(r.Seating2v2),
		SlotIntervalMinutes:  r.SlotIntervalMinutes,
		SealLeadDays:         r.SealLeadDays,
	}
}

func (s *server) GetAdminPulseSeasons(ctx context.Context, _ GetAdminPulseSeasonsRequestObject) (GetAdminPulseSeasonsResponseObject, error) {
	rows, err := s.admins.PulseSeasons(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]PulseSeasonInfo, len(rows))
	for i, r := range rows {
		out[i] = toPulseSeasonInfo(r)
	}
	return GetAdminPulseSeasons200JSONResponse{
		Body:    PulseSeasonList{Seasons: out},
		Headers: GetAdminPulseSeasons200ResponseHeaders{CacheControl: cacheNone},
	}, nil
}

func (s *server) PostAdminPulseSeason(ctx context.Context, req PostAdminPulseSeasonRequestObject) (PostAdminPulseSeasonResponseObject, error) {
	if req.Body == nil {
		return PostAdminPulseSeason400JSONResponse{badRequest400("season body is required")}, nil
	}
	if longer(maxPulseSlug, req.Body.Slug) || longer(maxPulseName, req.Body.Name) {
		return PostAdminPulseSeason400JSONResponse{badRequest400(pulseTooLong)}, nil
	}
	in := store.PulseSeasonInput{
		Slug:                 req.Body.Slug,
		Name:                 req.Body.Name,
		StartsAt:             req.Body.StartsAt,
		EndsAt:               req.Body.EndsAt,
		CustomReserveSeconds: req.Body.CustomReserveSeconds,
		SealLeadDays:         req.Body.SealLeadDays,
	}
	if req.Body.Speed != nil {
		in.Speed = string(*req.Body.Speed)
	}
	if req.Body.CardSet != nil {
		in.CardSet = string(*req.Body.CardSet)
	}
	if req.Body.Rules != nil {
		in.Rules = string(*req.Body.Rules)
	}
	if req.Body.Seating2v2 != nil {
		in.Seating2v2 = string(*req.Body.Seating2v2)
	}
	if req.Body.SlotIntervalMinutes != nil {
		in.SlotIntervalMinutes = *req.Body.SlotIntervalMinutes
	}
	me, _ := adminFrom(ctx)
	var row store.PulseSeasonRow
	err := s.admins.Change(ctx, func(tx Admins) error {
		var err error
		if row, err = tx.CreatePulseSeason(ctx, in); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "pulse.season.add", row.Slug, map[string]any{"name": row.Name})
	})
	switch {
	case err == nil:
		return PostAdminPulseSeason201JSONResponse{
			Body:    toPulseSeasonInfo(row),
			Headers: PostAdminPulseSeason201ResponseHeaders{CacheControl: cacheNone},
		}, nil
	case errors.Is(err, store.ErrPulseBadSeason):
		return PostAdminPulseSeason400JSONResponse{badRequest400(err.Error())}, nil
	case errors.Is(err, store.ErrPulseSeasonExists):
		return PostAdminPulseSeason409JSONResponse{conflict409(err.Error())}, nil
	}
	return nil, err
}

func (s *server) PatchAdminPulseSeason(ctx context.Context, req PatchAdminPulseSeasonRequestObject) (PatchAdminPulseSeasonResponseObject, error) {
	if req.Body == nil {
		return PatchAdminPulseSeason400JSONResponse{badRequest400("season patch body is required")}, nil
	}
	if req.Body.Name != nil && longer(maxPulseName, *req.Body.Name) {
		return PatchAdminPulseSeason400JSONResponse{badRequest400(pulseTooLong)}, nil
	}
	patch := store.PulseSeasonPatch{
		Name:                 req.Body.Name,
		StartsAt:             req.Body.StartsAt,
		EndsAt:               req.Body.EndsAt,
		CustomReserveSeconds: req.Body.CustomReserveSeconds,
		SealLeadDays:         req.Body.SealLeadDays,
	}
	if req.Body.ClearCustomReserve != nil {
		patch.ClearCustomReserve = *req.Body.ClearCustomReserve
	}
	if req.Body.Seating2v2 != nil {
		v := string(*req.Body.Seating2v2)
		patch.Seating2v2 = &v
	}
	patch.SlotIntervalMinutes = req.Body.SlotIntervalMinutes
	me, _ := adminFrom(ctx)
	var row store.PulseSeasonRow
	err := s.admins.Change(ctx, func(tx Admins) error {
		var err error
		if row, err = tx.UpdatePulseSeason(ctx, req.Slug, patch); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "pulse.season.change", req.Slug, req.Body)
	})
	switch {
	case err == nil:
		return PatchAdminPulseSeason200JSONResponse{
			Body:    toPulseSeasonInfo(row),
			Headers: PatchAdminPulseSeason200ResponseHeaders{CacheControl: cacheNone},
		}, nil
	case errors.Is(err, store.ErrPulseBadSeason):
		return PatchAdminPulseSeason400JSONResponse{badRequest400(err.Error())}, nil
	case errors.Is(err, store.ErrPulseSeasonNotFound):
		return PatchAdminPulseSeason404JSONResponse{notFound404(err.Error())}, nil
	}
	return nil, err
}

func (s *server) GetAdminPulseReports(ctx context.Context, req GetAdminPulseReportsRequestObject) (GetAdminPulseReportsResponseObject, error) {
	state := ""
	if req.Params.State != nil {
		state = string(*req.Params.State)
	}
	rows, err := s.admins.PulsePactReports(ctx, state)
	if err != nil {
		return nil, err
	}
	out := make([]AdminPulseReport, len(rows))
	for i, r := range rows {
		out[i] = AdminPulseReport{
			ReportId:     r.ReportID,
			MatchId:      r.MatchID,
			Mode:         PulseMatchMode(r.Mode),
			GameCode:     r.GameCode,
			Reporter:     r.ReporterName,
			Accused:      r.AccusedName,
			Note:         r.Note,
			State:        AdminPulseReportState(r.State),
			CreatedAt:    r.CreatedAt,
			ResolvedAt:   r.ResolvedAt,
			ResolvedNote: r.ResolvedNote,
		}
	}
	return GetAdminPulseReports200JSONResponse{
		Body:    AdminPulseReportList{Reports: out},
		Headers: GetAdminPulseReports200ResponseHeaders{CacheControl: cacheNone},
	}, nil
}

func (s *server) PostAdminPulseReportResolve(ctx context.Context, req PostAdminPulseReportResolveRequestObject) (PostAdminPulseReportResolveResponseObject, error) {
	if req.Body == nil {
		return PostAdminPulseReportResolve400JSONResponse{badRequest400("decision is required")}, nil
	}
	forfeitPlayer, note := "", ""
	if req.Body.ForfeitPlayer != nil {
		forfeitPlayer = *req.Body.ForfeitPlayer
	}
	if req.Body.Note != nil {
		note = *req.Body.Note
	}
	if longer(maxPulseName, forfeitPlayer) || longer(maxPulseNote, note) {
		return PostAdminPulseReportResolve400JSONResponse{badRequest400(pulseTooLong)}, nil
	}
	var forfeitTeam *int
	if req.Body.ForfeitTeam != nil {
		v := int(*req.Body.ForfeitTeam)
		forfeitTeam = &v
	}
	me, _ := adminFrom(ctx)
	err := s.admins.Change(ctx, func(tx Admins) error {
		if err := tx.ResolvePulsePactReport(ctx, req.ReportId, string(req.Body.Decision), forfeitPlayer, forfeitTeam, note, s.now()); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "pulse.report.rule", strconv.FormatInt(req.ReportId, 10), req.Body)
	})
	switch {
	case err == nil:
		return PostAdminPulseReportResolve204Response{}, nil
	case errors.Is(err, store.ErrPulseBadRuling):
		return PostAdminPulseReportResolve400JSONResponse{badRequest400(err.Error())}, nil
	case errors.Is(err, store.ErrPulseReportNotFound):
		return PostAdminPulseReportResolve404JSONResponse{notFound404(err.Error())}, nil
	case errors.Is(err, store.ErrPulseReportClosed):
		return PostAdminPulseReportResolve409JSONResponse{conflict409(err.Error())}, nil
	}
	return nil, err
}

func toAdminPulseTeam(t store.AdminPulseTeam) AdminPulseTeam {
	return AdminPulseTeam{
		PlayerA:      t.PlayerA,
		PlayerB:      t.PlayerB,
		TeamName:     t.TeamName,
		ProposedName: t.ProposedName,
		RenameLocked: t.RenameLocked,
		UpdatedAt:    t.UpdatedAt,
	}
}

func (s *server) GetAdminPulseTeams(ctx context.Context, _ GetAdminPulseTeamsRequestObject) (GetAdminPulseTeamsResponseObject, error) {
	rows, err := s.admins.ListAdminPulseTeams(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]AdminPulseTeam, len(rows))
	for i, r := range rows {
		out[i] = toAdminPulseTeam(r)
	}
	return GetAdminPulseTeams200JSONResponse{
		Body:    AdminPulseTeamList{Teams: out},
		Headers: GetAdminPulseTeams200ResponseHeaders{CacheControl: cacheNone},
	}, nil
}

func (s *server) PostAdminPulseTeamResetName(ctx context.Context, req PostAdminPulseTeamResetNameRequestObject) (PostAdminPulseTeamResetNameResponseObject, error) {
	if req.Body == nil || req.Body.PlayerA == "" || req.Body.PlayerB == "" {
		return PostAdminPulseTeamResetName400JSONResponse{badRequest400("player_a and player_b are required")}, nil
	}
	if longer(maxPulseName, req.Body.PlayerA, req.Body.PlayerB) {
		return PostAdminPulseTeamResetName400JSONResponse{badRequest400(pulseTooLong)}, nil
	}
	lockRenames := req.Body.LockRenames != nil && *req.Body.LockRenames
	me, _ := adminFrom(ctx)
	var row store.AdminPulseTeam
	err := s.admins.Change(ctx, func(tx Admins) error {
		var err error
		if row, err = tx.ResetAdminPulseTeamName(ctx, req.Body.PlayerA, req.Body.PlayerB, lockRenames, s.now(), nil); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "pulse.team.reset-name", row.PlayerA+" + "+row.PlayerB, map[string]any{"name": row.TeamName, "locked": row.RenameLocked})
	})
	switch {
	case err == nil:
		return PostAdminPulseTeamResetName200JSONResponse{
			Body:    toAdminPulseTeam(row),
			Headers: PostAdminPulseTeamResetName200ResponseHeaders{CacheControl: cacheNone},
		}, nil
	case errors.Is(err, store.ErrPulseTeamNotFound):
		return PostAdminPulseTeamResetName404JSONResponse{notFound404(err.Error())}, nil
	}
	return nil, err
}

func (s *server) GetAdminPulseBlocks(ctx context.Context, _ GetAdminPulseBlocksRequestObject) (GetAdminPulseBlocksResponseObject, error) {
	rows, err := s.admins.ListAdminPulseBlocks(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]AdminPulseBlock, len(rows))
	for i, r := range rows {
		out[i] = AdminPulseBlock{
			MemberId:  r.MemberID,
			Player:    r.Player,
			Reason:    r.Reason,
			CardSet:   r.CardSet,
			MatchId:   r.MatchID,
			BlockedAt: r.BlockedAt,
		}
	}
	return GetAdminPulseBlocks200JSONResponse{
		Body:    AdminPulseBlockList{Blocks: out},
		Headers: GetAdminPulseBlocks200ResponseHeaders{CacheControl: cacheNone},
	}, nil
}

func (s *server) DeleteAdminPulseBlock(ctx context.Context, req DeleteAdminPulseBlockRequestObject) (DeleteAdminPulseBlockResponseObject, error) {
	me, _ := adminFrom(ctx)
	err := s.admins.Change(ctx, func(tx Admins) error {
		player, err := tx.DeleteAdminPulseBlock(ctx, req.MemberId)
		if err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "pulse.block.clear", player, map[string]any{"member_id": req.MemberId})
	})
	switch {
	case err == nil:
		return DeleteAdminPulseBlock204Response{}, nil
	case errors.Is(err, store.ErrPulseBlockNotFound):
		return DeleteAdminPulseBlock404JSONResponse{notFound404(err.Error())}, nil
	}
	return nil, err
}
