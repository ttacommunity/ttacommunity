// Admin endpoints for reviewing and ruling on TTA Pulse pact violation reports.
package httpapi

import (
	"context"
	"errors"

	"ttacommunity/backend/internal/store"
)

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
	var forfeitTeam *int
	if req.Body.ForfeitTeam != nil {
		v := int(*req.Body.ForfeitTeam)
		forfeitTeam = &v
	}
	err := s.admins.ResolvePulsePactReport(ctx, req.ReportId, string(req.Body.Decision), forfeitPlayer, forfeitTeam, note, s.now())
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
