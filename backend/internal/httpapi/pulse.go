// TTA Pulse HTTP handlers: public lobby state and signed-in player queue/ready-check actions.
package httpapi

import (
	"context"
	"errors"
	"time"
	"unicode/utf8"

	"ttacommunity/backend/internal/pulse"
	"ttacommunity/backend/internal/store"
)

func (s *server) GetPulseState(ctx context.Context, _ GetPulseStateRequestObject) (GetPulseStateResponseObject, error) {
	now := s.now().UTC()
	st, ok, err := s.ratings.PulseState(ctx, now)
	if err != nil {
		return nil, err
	}
	body := PulseState{Active: ok, ServerTime: now}
	if ok {
		body.Season = &PulseSeasonSummary{
			Slug:                 st.SeasonSlug,
			Name:                 st.SeasonName,
			StartsAt:             st.SeasonStartsAt,
			EndsAt:               st.SeasonEndsAt,
			Speed:                st.Speed,
			CardSet:              st.CardSet,
			Rules:                st.Rules,
			CustomReserveSeconds: st.CustomReserveSeconds,
			Seating2v2:           PulseSeasonSummarySeating2v2(st.Seating2v2),
			SlotIntervalMinutes:  st.SlotIntervalMinutes,
			SealLeadDays:         st.SealLeadDays,
		}
		body.Slot = &PulseSlotSummary{
			StartsAt:     st.SlotStartsAt,
			ReadyCheckAt: st.ReadyCheckAt,
			LockAt:       st.LockAt,
			Phase:        PulseSlotPhase(st.Phase),
			QueuedTotal:  st.QueuedTotal,
			ReadyTotal:   st.ReadyTotal,
			ModeCounts: PulseModeCounts{
				N1v1:       st.Count1v1,
				N3p:        st.Count3p,
				N4p:        st.Count4p,
				N2v2Fixed:  st.Count2v2Fixed,
				N2v2Random: st.Count2v2Random,
			},
		}
	}
	return GetPulseState200JSONResponse{
		Body:    body,
		Headers: GetPulseState200ResponseHeaders{CacheControl: cacheNone},
	}, nil
}

func (s *server) GetMyPulseQueue(ctx context.Context, _ GetMyPulseQueueRequestObject) (GetMyPulseQueueResponseObject, error) {
	hash, _ := ctx.Value(sessionKey{}).([]byte)
	q, err := s.signIns.MyPulseQueue(ctx, hash, s.now())
	switch {
	case err == nil:
		body := toMyPulseQueue(q)
		if err := s.addLatestPulseMatch(ctx, hash, &body); err != nil {
			return nil, err
		}
		return GetMyPulseQueue200JSONResponse{
			Body:    body,
			Headers: GetMyPulseQueue200ResponseHeaders{CacheControl: cacheNone},
		}, nil
	case errors.Is(err, store.ErrNoSession):
		return GetMyPulseQueue401JSONResponse{signedOut401("not signed in")}, nil
	case errors.Is(err, store.ErrNotLinked), errors.Is(err, store.ErrMemberBanned):
		return GetMyPulseQueue403JSONResponse{NotLinkedJSONResponse{Error: err.Error()}}, nil
	}
	return nil, err
}

func (s *server) PutMyPulseQueue(ctx context.Context, req PutMyPulseQueueRequestObject) (PutMyPulseQueueResponseObject, error) {
	if !s.signIns.PulseGames() {
		return PutMyPulseQueue503JSONResponse{unavailable503("TTA Pulse is not set up here")}, nil
	}
	if s.signIns.CGEReady() {
		if acc, err := accountFrom(ctx); err == nil && !hasCGELogin(acc) {
			return PutMyPulseQueue403JSONResponse{NotLinkedJSONResponse{Error: "connect your CGE account to join TTA Pulse"}}, nil
		}
	}
	if req.Body == nil || (len(req.Body.Modes) == 0 && (req.Body.FallbackModes == nil || len(*req.Body.FallbackModes) == 0)) {
		return PutMyPulseQueue400JSONResponse{badRequest400("at least one mode is required")}, nil
	}
	modes := toModeStrings(req.Body.Modes)
	var fallback []string
	if req.Body.FallbackModes != nil {
		fallback = toModeStrings(*req.Body.FallbackModes)
	}
	partners := extractPartners(req.Body.Partners, req.Body.Partner)
	if len(modes) > maxPulseModes || len(fallback) > maxPulseModes || len(partners) > maxPulsePartners || longer(maxPulseName, partners...) {
		return PutMyPulseQueue400JSONResponse{badRequest400(pulseTooLong)}, nil
	}
	autoRequeue := req.Body.AutoRequeue != nil && *req.Body.AutoRequeue
	confirmOneAccount := req.Body.ConfirmOneAccount != nil && *req.Body.ConfirmOneAccount
	ackTimeoutWarning := req.Body.AcknowledgeTimeoutWarning != nil && *req.Body.AcknowledgeTimeoutWarning
	hash, _ := ctx.Value(sessionKey{}).([]byte)
	now := s.now()
	err := s.signIns.JoinPulseQueue(ctx, hash, modes, fallback, partners, autoRequeue, confirmOneAccount, ackTimeoutWarning, now)
	switch {
	case err == nil:
		q, err := s.signIns.MyPulseQueue(ctx, hash, now)
		if err != nil {
			return nil, err
		}
		return PutMyPulseQueue200JSONResponse{
			Body:    toMyPulseQueue(q),
			Headers: PutMyPulseQueue200ResponseHeaders{CacheControl: cacheNone},
		}, nil
	case errors.Is(err, store.ErrPulseBadModes), errors.Is(err, store.ErrPulseBadPartner):
		return PutMyPulseQueue400JSONResponse{badRequest400(err.Error())}, nil
	case errors.Is(err, store.ErrNoSession):
		return PutMyPulseQueue401JSONResponse{signedOut401("not signed in")}, nil
	case errors.Is(err, store.ErrNotLinked), errors.Is(err, store.ErrMemberBanned), errors.Is(err, store.ErrPulseNoPlayer), errors.Is(err, store.ErrPulseCGEBlocked):
		return PutMyPulseQueue403JSONResponse{NotLinkedJSONResponse{Error: err.Error()}}, nil
	case errors.Is(err, store.ErrPulseNoSeason), errors.Is(err, store.ErrPulseSlotLocked), errors.Is(err, store.ErrPulseOneAccountRequired), errors.Is(err, store.ErrPulseTimeoutWarningRequired):
		return PutMyPulseQueue409JSONResponse{conflict409(err.Error())}, nil
	}
	return nil, err
}

func (s *server) DeleteMyPulseQueue(ctx context.Context, _ DeleteMyPulseQueueRequestObject) (DeleteMyPulseQueueResponseObject, error) {
	hash, _ := ctx.Value(sessionKey{}).([]byte)
	err := s.signIns.LeavePulseQueue(ctx, hash, s.now())
	switch {
	case err == nil:
		return DeleteMyPulseQueue204Response{}, nil
	case errors.Is(err, store.ErrNoSession):
		return DeleteMyPulseQueue401JSONResponse{signedOut401("not signed in")}, nil
	case errors.Is(err, store.ErrNotLinked), errors.Is(err, store.ErrMemberBanned):
		return DeleteMyPulseQueue403JSONResponse{NotLinkedJSONResponse{Error: err.Error()}}, nil
	case errors.Is(err, store.ErrPulseSlotLocked):
		return DeleteMyPulseQueue409JSONResponse{conflict409(err.Error())}, nil
	}
	return nil, err
}

func (s *server) PostMyPulseReady(ctx context.Context, _ PostMyPulseReadyRequestObject) (PostMyPulseReadyResponseObject, error) {
	hash, _ := ctx.Value(sessionKey{}).([]byte)
	now := s.now()
	err := s.signIns.MarkPulseReady(ctx, hash, now)
	switch {
	case err == nil:
		q, err := s.signIns.MyPulseQueue(ctx, hash, now)
		if err != nil {
			return nil, err
		}
		return PostMyPulseReady200JSONResponse{
			Body:    toMyPulseQueue(q),
			Headers: PostMyPulseReady200ResponseHeaders{CacheControl: cacheNone},
		}, nil
	case errors.Is(err, store.ErrNoSession):
		return PostMyPulseReady401JSONResponse{signedOut401("not signed in")}, nil
	case errors.Is(err, store.ErrNotLinked), errors.Is(err, store.ErrMemberBanned):
		return PostMyPulseReady403JSONResponse{NotLinkedJSONResponse{Error: err.Error()}}, nil
	case errors.Is(err, store.ErrPulseNotReadyWindow), errors.Is(err, store.ErrPulseNotQueued):
		return PostMyPulseReady409JSONResponse{conflict409(err.Error())}, nil
	}
	return nil, err
}

func hasCGELogin(acc store.Account) bool {
	if acc.Provider == "cge" {
		return true
	}
	for _, w := range acc.Logins {
		if w.Provider == "cge" {
			return true
		}
	}
	return false
}

func toModeStrings(in []PulsePreferenceMode) []string {
	out := make([]string, len(in))
	for i, m := range in {
		out[i] = string(m)
	}
	return out
}

func toPrefModes(in []string) []PulsePreferenceMode {
	out := make([]PulsePreferenceMode, len(in))
	for i, m := range in {
		out[i] = PulsePreferenceMode(m)
	}
	return out
}

// The spec's limits on what Pulse's routes take.
const (
	maxPulseModes, maxPulsePartners              = 5, 6
	maxPulseName, maxPulseTeamName, maxPulseNote = 100, 32, 1000
	maxPulseSlug                                 = 64
	pulseTooLong                                 = "longer than is allowed"
)

// longer reports whether any of values has more characters than limit.
func longer(limit int, values ...string) bool {
	for _, v := range values {
		if utf8.RuneCountInString(v) > limit {
			return true
		}
	}
	return false
}

func extractPartners(list *[]string, single *string) []string {
	if list != nil && len(*list) > 0 {
		return *list
	}
	if single != nil && *single != "" {
		return []string{*single}
	}
	return nil
}

func toMyPulseQueue(q store.PulseMyQueue) MyPulseQueue {
	ar := q.AutoRequeue
	oac := q.OneAccountConfirmed
	tlp := q.TimeoutLowPriority
	rt := q.RecentTimeouts
	rg := q.RecentGames
	partners := q.PartnerNames
	if partners == nil {
		partners = []string{}
	}
	body := MyPulseQueue{
		CgeLogin:            q.CGELogin,
		SlotStartsAt:        q.SlotStartsAt,
		Queued:              q.Queued,
		Modes:               toPrefModes(q.Modes),
		FallbackModes:       toPrefModes(q.FallbackModes),
		Partner:             q.PartnerName,
		Partners:            &partners,
		PartnerMutual:       q.PartnerMutual,
		ReadyAt:             q.ReadyAt,
		AutoRequeue:         &ar,
		LastSitoutAt:        q.LastSitoutAt,
		CgeBlockReason:      q.CGEBlockReason,
		OneAccountConfirmed: &oac,
		TimeoutLowPriority:  &tlp,
		RecentTimeouts:      &rt,
		RecentGames:         &rg,
	}
	if q.SitoutPriority > 0 {
		p := q.SitoutPriority
		body.SitoutPriority = &p
	}
	return body
}

func toMyPulsePreferences(p store.PulsePreferences) MyPulsePreferences {
	ar := p.AutoRequeue
	nd, np := p.NotifyDiscord, p.NotifyPush
	partners := p.PartnerNames
	if partners == nil {
		partners = []string{}
	}
	return MyPulsePreferences{
		Modes:         toPrefModes(p.Modes),
		FallbackModes: toPrefModes(p.FallbackModes),
		Partner:       p.PartnerName,
		Partners:      &partners,
		UpdatedAt:     p.UpdatedAt,
		AutoRequeue:   &ar,
		NotifyDiscord: &nd,
		NotifyPush:    &np,
	}
}

func toMyPulseTeamList(rows []store.MyPulseTeam) MyPulseTeamList {
	out := make([]MyPulseTeam, len(rows))
	for i, r := range rows {
		out[i] = MyPulseTeam{
			Partner:      r.Partner,
			TeamName:     r.TeamName,
			ProposedName: r.ProposedName,
			ProposedByMe: r.ProposedByMe,
			RenameLocked: r.RenameLocked,
		}
	}
	return MyPulseTeamList{Teams: out}
}

func (s *server) GetMyPulseTeams(ctx context.Context, _ GetMyPulseTeamsRequestObject) (GetMyPulseTeamsResponseObject, error) {
	hash, _ := ctx.Value(sessionKey{}).([]byte)
	rows, err := s.signIns.MyPulseTeams(ctx, hash, s.now())
	switch {
	case err == nil:
		return GetMyPulseTeams200JSONResponse{
			Body:    toMyPulseTeamList(rows),
			Headers: GetMyPulseTeams200ResponseHeaders{CacheControl: cacheNone},
		}, nil
	case errors.Is(err, store.ErrNoSession):
		return GetMyPulseTeams401JSONResponse{signedOut401("not signed in")}, nil
	case errors.Is(err, store.ErrNotLinked), errors.Is(err, store.ErrMemberBanned):
		return GetMyPulseTeams403JSONResponse{NotLinkedJSONResponse{Error: err.Error()}}, nil
	}
	return nil, err
}

func (s *server) PostMyPulseTeamProposeName(ctx context.Context, req PostMyPulseTeamProposeNameRequestObject) (PostMyPulseTeamProposeNameResponseObject, error) {
	if req.Body == nil || req.Body.Partner == "" || req.Body.Name == "" {
		return PostMyPulseTeamProposeName400JSONResponse{badRequest400("partner and name are required")}, nil
	}
	if longer(maxPulseName, req.Body.Partner) || longer(maxPulseTeamName, req.Body.Name) {
		return PostMyPulseTeamProposeName400JSONResponse{badRequest400(pulseTooLong)}, nil
	}
	hash, _ := ctx.Value(sessionKey{}).([]byte)
	now := s.now()
	err := s.signIns.ProposePulseTeamName(ctx, hash, req.Body.Partner, req.Body.Name, now)
	switch {
	case err == nil:
		rows, err := s.signIns.MyPulseTeams(ctx, hash, now)
		if err != nil {
			return nil, err
		}
		return PostMyPulseTeamProposeName200JSONResponse{
			Body:    toMyPulseTeamList(rows),
			Headers: PostMyPulseTeamProposeName200ResponseHeaders{CacheControl: cacheNone},
		}, nil
	case errors.Is(err, store.ErrPulseBadTeamName):
		return PostMyPulseTeamProposeName400JSONResponse{badRequest400(err.Error())}, nil
	case errors.Is(err, store.ErrNoSession):
		return PostMyPulseTeamProposeName401JSONResponse{signedOut401("not signed in")}, nil
	case errors.Is(err, store.ErrNotLinked), errors.Is(err, store.ErrMemberBanned):
		return PostMyPulseTeamProposeName403JSONResponse{NotLinkedJSONResponse{Error: err.Error()}}, nil
	case errors.Is(err, store.ErrPulseTeamNotFound):
		return PostMyPulseTeamProposeName404JSONResponse{notFound404(err.Error())}, nil
	case errors.Is(err, store.ErrPulseTeamLocked), errors.Is(err, store.ErrPulseTeamNameTaken):
		return PostMyPulseTeamProposeName409JSONResponse{conflict409(err.Error())}, nil
	}
	return nil, err
}

func (s *server) PostMyPulseTeamRespondName(ctx context.Context, req PostMyPulseTeamRespondNameRequestObject) (PostMyPulseTeamRespondNameResponseObject, error) {
	if req.Body == nil || req.Body.Partner == "" {
		return PostMyPulseTeamRespondName400JSONResponse{badRequest400("partner is required")}, nil
	}
	if longer(maxPulseName, req.Body.Partner) {
		return PostMyPulseTeamRespondName400JSONResponse{badRequest400(pulseTooLong)}, nil
	}
	hash, _ := ctx.Value(sessionKey{}).([]byte)
	now := s.now()
	err := s.signIns.RespondPulseTeamName(ctx, hash, req.Body.Partner, req.Body.Accept, now)
	switch {
	case err == nil:
		rows, err := s.signIns.MyPulseTeams(ctx, hash, now)
		if err != nil {
			return nil, err
		}
		return PostMyPulseTeamRespondName200JSONResponse{
			Body:    toMyPulseTeamList(rows),
			Headers: PostMyPulseTeamRespondName200ResponseHeaders{CacheControl: cacheNone},
		}, nil
	case errors.Is(err, store.ErrNoSession):
		return PostMyPulseTeamRespondName401JSONResponse{signedOut401("not signed in")}, nil
	case errors.Is(err, store.ErrNotLinked), errors.Is(err, store.ErrMemberBanned):
		return PostMyPulseTeamRespondName403JSONResponse{NotLinkedJSONResponse{Error: err.Error()}}, nil
	case errors.Is(err, store.ErrPulseTeamNotFound):
		return PostMyPulseTeamRespondName404JSONResponse{notFound404(err.Error())}, nil
	case errors.Is(err, store.ErrPulseTeamLocked), errors.Is(err, store.ErrPulseTeamNameTaken),
		errors.Is(err, store.ErrPulseNoProposal), errors.Is(err, store.ErrPulseCannotSelfApprove):
		return PostMyPulseTeamRespondName409JSONResponse{conflict409(err.Error())}, nil
	}
	return nil, err
}

// GetMyPulseDiscord says whether ready checks can reach the signed-in member on Discord.
func (s *server) GetMyPulseDiscord(ctx context.Context, _ GetMyPulseDiscordRequestObject) (GetMyPulseDiscordResponseObject, error) {
	hash, _ := ctx.Value(sessionKey{}).([]byte)
	st, err := s.signIns.PulseDiscordStatus(ctx, hash, s.now())
	if errors.Is(err, store.ErrNoSession) {
		return GetMyPulseDiscord401JSONResponse{signedOut401("not signed in")}, nil
	}
	if err != nil {
		return nil, err
	}
	body := PulseDiscordStatus{State: PulseDiscordStatusState(st.State)}
	if st.Server != "" {
		body.Server = &st.Server
	}
	return GetMyPulseDiscord200JSONResponse{Body: body, Headers: GetMyPulseDiscord200ResponseHeaders{CacheControl: cacheNone}}, nil
}

func (s *server) PostMyPulseTestDiscord(ctx context.Context, _ PostMyPulseTestDiscordRequestObject) (PostMyPulseTestDiscordResponseObject, error) {
	hash, _ := ctx.Value(sessionKey{}).([]byte)
	err := s.signIns.SendPulseTestDiscordDM(ctx, hash, s.now())
	switch {
	case err == nil:
		return PostMyPulseTestDiscord204Response{}, nil
	case errors.Is(err, store.ErrPulseNoDiscord), errors.Is(err, store.ErrPulseBotUnavailable):
		return PostMyPulseTestDiscord400JSONResponse{badRequest400(err.Error())}, nil
	case errors.Is(err, store.ErrNoSession):
		return PostMyPulseTestDiscord401JSONResponse{signedOut401("not signed in")}, nil
	case errors.Is(err, store.ErrNotLinked), errors.Is(err, store.ErrMemberBanned):
		return PostMyPulseTestDiscord403JSONResponse{NotLinkedJSONResponse{Error: err.Error()}}, nil
	case errors.Is(err, store.ErrPulseTestCooldown):
		return PostMyPulseTestDiscord429JSONResponse{Error: err.Error()}, nil
	}
	return nil, err
}

func (s *server) GetMyPulsePreferences(ctx context.Context, _ GetMyPulsePreferencesRequestObject) (GetMyPulsePreferencesResponseObject, error) {
	hash, _ := ctx.Value(sessionKey{}).([]byte)
	p, err := s.signIns.MyPulsePreferences(ctx, hash, s.now())
	switch {
	case err == nil:
		return GetMyPulsePreferences200JSONResponse{
			Body:    toMyPulsePreferences(p),
			Headers: GetMyPulsePreferences200ResponseHeaders{CacheControl: cacheNone},
		}, nil
	case errors.Is(err, store.ErrNoSession):
		return GetMyPulsePreferences401JSONResponse{signedOut401("not signed in")}, nil
	case errors.Is(err, store.ErrNotLinked), errors.Is(err, store.ErrMemberBanned):
		return GetMyPulsePreferences403JSONResponse{NotLinkedJSONResponse{Error: err.Error()}}, nil
	}
	return nil, err
}

func (s *server) PutMyPulsePreferences(ctx context.Context, req PutMyPulsePreferencesRequestObject) (PutMyPulsePreferencesResponseObject, error) {
	if req.Body == nil || (len(req.Body.Modes) == 0 && (req.Body.FallbackModes == nil || len(*req.Body.FallbackModes) == 0)) {
		return PutMyPulsePreferences400JSONResponse{badRequest400("at least one mode is required")}, nil
	}
	modes := toModeStrings(req.Body.Modes)
	var fallback []string
	if req.Body.FallbackModes != nil {
		fallback = toModeStrings(*req.Body.FallbackModes)
	}
	partners := extractPartners(req.Body.Partners, req.Body.Partner)
	if len(modes) > maxPulseModes || len(fallback) > maxPulseModes || len(partners) > maxPulsePartners || longer(maxPulseName, partners...) {
		return PutMyPulsePreferences400JSONResponse{badRequest400(pulseTooLong)}, nil
	}
	choices := store.PulseChoices{
		AutoRequeue:   req.Body.AutoRequeue != nil && *req.Body.AutoRequeue,
		NotifyDiscord: req.Body.NotifyDiscord != nil && *req.Body.NotifyDiscord,
		NotifyPush:    req.Body.NotifyPush != nil && *req.Body.NotifyPush,
	}
	hash, _ := ctx.Value(sessionKey{}).([]byte)
	now := s.now()
	err := s.signIns.SavePulsePreferences(ctx, hash, modes, fallback, partners, choices, now)
	switch {
	case err == nil:
		p, err := s.signIns.MyPulsePreferences(ctx, hash, now)
		if err != nil {
			return nil, err
		}
		return PutMyPulsePreferences200JSONResponse{
			Body:    toMyPulsePreferences(p),
			Headers: PutMyPulsePreferences200ResponseHeaders{CacheControl: cacheNone},
		}, nil
	case errors.Is(err, store.ErrPulseBadModes), errors.Is(err, store.ErrPulseBadPartner):
		return PutMyPulsePreferences400JSONResponse{badRequest400(err.Error())}, nil
	case errors.Is(err, store.ErrNoSession):
		return PutMyPulsePreferences401JSONResponse{signedOut401("not signed in")}, nil
	case errors.Is(err, store.ErrNotLinked), errors.Is(err, store.ErrMemberBanned):
		return PutMyPulsePreferences403JSONResponse{NotLinkedJSONResponse{Error: err.Error()}}, nil
	}
	return nil, err
}

func (s *server) DeleteMyPulsePreferences(ctx context.Context, _ DeleteMyPulsePreferencesRequestObject) (DeleteMyPulsePreferencesResponseObject, error) {
	hash, _ := ctx.Value(sessionKey{}).([]byte)
	err := s.signIns.ClearPulsePreferences(ctx, hash, s.now())
	switch {
	case err == nil:
		return DeleteMyPulsePreferences204Response{}, nil
	case errors.Is(err, store.ErrNoSession):
		return DeleteMyPulsePreferences401JSONResponse{signedOut401("not signed in")}, nil
	case errors.Is(err, store.ErrNotLinked), errors.Is(err, store.ErrMemberBanned):
		return DeleteMyPulsePreferences403JSONResponse{NotLinkedJSONResponse{Error: err.Error()}}, nil
	}
	return nil, err
}

func (s *server) GetPulseMatches(ctx context.Context, req GetPulseMatchesRequestObject) (GetPulseMatchesResponseObject, error) {
	filter := store.PulseMatchFilter{Page: 1, Limit: 50}
	if req.Params.Season != nil {
		filter.SeasonSlug = *req.Params.Season
	}
	if req.Params.Mode != nil {
		filter.Mode = string(*req.Params.Mode)
	}
	if req.Params.State != nil {
		if !req.Params.State.Valid() {
			return GetPulseMatches400JSONResponse{badRequest400("no such match state")}, nil
		}
		filter.State = string(*req.Params.State)
	}
	if req.Params.WithVideo != nil {
		filter.WithVideo = *req.Params.WithVideo
	}
	if req.Params.Game != nil {
		if *req.Params.Game < 1 {
			return GetPulseMatches400JSONResponse{badRequest400("bad parameter: game")}, nil
		}
		filter.Game = *req.Params.Game
	}
	if req.Params.Player != nil {
		filter.Players = *req.Params.Player
	}
	if req.Params.MatchAll != nil {
		filter.MatchAll = *req.Params.MatchAll
	}
	if req.Params.Page != nil {
		filter.Page = *req.Params.Page
	}
	if req.Params.Limit != nil {
		filter.Limit = *req.Params.Limit
	}
	res, err := s.ratings.PulseMatchesPage(ctx, filter, s.now().UTC())
	if err != nil {
		return nil, err
	}
	out := make([]PulseMatch, len(res.Matches))
	for i, m := range res.Matches {
		out[i] = toPulseMatch(m)
	}
	return GetPulseMatches200JSONResponse{
		Body:    PulseMatchList{Matches: out, Total: res.Total, Page: res.Page, Pages: res.Pages},
		Headers: GetPulseMatches200ResponseHeaders{CacheControl: cacheNone},
	}, nil
}

func (s *server) PostMyPulsePactReport(ctx context.Context, req PostMyPulsePactReportRequestObject) (PostMyPulsePactReportResponseObject, error) {
	accused, note := "", ""
	if req.Body != nil {
		if req.Body.Accused != nil {
			accused = *req.Body.Accused
		}
		if req.Body.Note != nil {
			note = *req.Body.Note
		}
	}
	if longer(maxPulseName, accused) || longer(maxPulseNote, note) {
		return PostMyPulsePactReport400JSONResponse{badRequest400(pulseTooLong)}, nil
	}
	hash, _ := ctx.Value(sessionKey{}).([]byte)
	reportID, err := s.signIns.ReportPulsePact(ctx, hash, req.MatchId, accused, note, s.now())
	switch {
	case err == nil:
		return PostMyPulsePactReport201JSONResponse{
			Body:    PulsePactReportCreated{ReportId: reportID},
			Headers: PostMyPulsePactReport201ResponseHeaders{CacheControl: cacheNone},
		}, nil
	case errors.Is(err, store.ErrPulseBadAccused):
		return PostMyPulsePactReport400JSONResponse{badRequest400(err.Error())}, nil
	case errors.Is(err, store.ErrNoSession):
		return PostMyPulsePactReport401JSONResponse{signedOut401("not signed in")}, nil
	case errors.Is(err, store.ErrNotLinked), errors.Is(err, store.ErrMemberBanned), errors.Is(err, store.ErrPulseNotParticipant):
		return PostMyPulsePactReport403JSONResponse{NotLinkedJSONResponse{Error: err.Error()}}, nil
	case errors.Is(err, store.ErrPulseMatchNotFound):
		return PostMyPulsePactReport404JSONResponse{notFound404(err.Error())}, nil
	case errors.Is(err, store.ErrPulseAlreadyReported):
		return PostMyPulsePactReport409JSONResponse{conflict409(err.Error())}, nil
	}
	return nil, err
}

func (s *server) GetPulseSeasons(ctx context.Context, _ GetPulseSeasonsRequestObject) (GetPulseSeasonsResponseObject, error) {
	rows, err := s.ratings.PulseSeasons(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]PulseSeasonInfo, len(rows))
	for i, r := range rows {
		out[i] = toPulseSeasonInfo(r)
	}
	players, err := s.ratings.PulsePlayers(ctx)
	if err != nil {
		return nil, err
	}
	return GetPulseSeasons200JSONResponse{
		Body:    PulseSeasonList{Seasons: out, Players: &players},
		Headers: GetPulseSeasons200ResponseHeaders{CacheControl: cacheCurrent},
	}, nil
}

// GetPulseSeasonAchievements returns all seasonal badges awarded for a finished Pulse season.
func (s *server) GetPulseSeasonAchievements(ctx context.Context, req GetPulseSeasonAchievementsRequestObject) (GetPulseSeasonAchievementsResponseObject, error) {
	res, err := s.ratings.PulseSeasonAchievements(ctx, req.Slug, s.now().UTC())
	if errors.Is(err, store.ErrPulseSeasonNotFound) {
		return GetPulseSeasonAchievements404JSONResponse{notFound404("no pulse season has that slug")}, nil
	}
	if err != nil {
		return nil, err
	}
	out := make([]PulseSeasonAward, len(res.Awards))
	for i, item := range res.Awards {
		out[i] = toPulseSeasonAward(item)
	}
	return GetPulseSeasonAchievements200JSONResponse{
		Body: PulseSeasonAchievements{
			SeasonSlug:     res.SeasonSlug,
			SeasonName:     res.SeasonName,
			PendingMatches: res.PendingMatches,
			Awards:         out,
		},
		Headers: GetPulseSeasonAchievements200ResponseHeaders{CacheControl: cacheCurrent},
	}, nil
}

func toPulseSeasonAward(item store.PulseSeasonAward) PulseSeasonAward {
	a := toPulseAchievement(item.Achievement)
	return PulseSeasonAward{
		Player:     item.Player,
		Code:       a.Code,
		Category:   a.Category,
		SeasonSlug: a.SeasonSlug,
		SeasonName: a.SeasonName,
		Mode:       a.Mode,
		Rank:       a.Rank,
		Tier:       a.Tier,
		Value:      a.Value,
		Threshold:  a.Threshold,
		FieldSize:  a.FieldSize,
		Partner:    a.Partner,
		TeamName:   a.TeamName,
		EarnedAt:   a.EarnedAt,
	}
}

// GetPulsePlayerAchievements returns a player's earned Pulse awards and live milestones.
func (s *server) GetPulsePlayerAchievements(ctx context.Context, req GetPulsePlayerAchievementsRequestObject) (GetPulsePlayerAchievementsResponseObject, error) {
	list, err := s.ratings.PulsePlayerAchievements(ctx, req.Name, s.now().UTC())
	if err != nil {
		return nil, err
	}
	out := make([]PulseAchievement, len(list))
	for i, a := range list {
		out[i] = toPulseAchievement(a)
	}
	return GetPulsePlayerAchievements200JSONResponse{
		Body:    PulsePlayerAchievements{Player: req.Name, Achievements: out},
		Headers: GetPulsePlayerAchievements200ResponseHeaders{CacheControl: cacheCurrent},
	}, nil
}

// PostMyPulseAchievementsSeen records the current time as the player's last visit to their Pulse achievements.
func (s *server) PostMyPulseAchievementsSeen(ctx context.Context, _ PostMyPulseAchievementsSeenRequestObject) (PostMyPulseAchievementsSeenResponseObject, error) {
	l, err := accountFrom(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.signIns.MarkPulseAchievementsSeen(ctx, l.ID, s.now().UTC().Truncate(time.Second)); err != nil {
		return nil, err
	}
	return PostMyPulseAchievementsSeen204Response{}, nil
}

func toPulseAchievement(a pulse.Achievement) PulseAchievement {
	out := PulseAchievement{
		Code:     PulseAchievementCode(a.Code),
		Category: PulseAchievementCategory(a.Category),
		EarnedAt: a.EarnedAt,
	}
	if a.SeasonSlug != "" {
		v := a.SeasonSlug
		out.SeasonSlug = &v
	}
	if a.SeasonName != "" {
		v := a.SeasonName
		out.SeasonName = &v
	}
	if a.Mode != "" {
		v := a.Mode
		out.Mode = &v
	}
	if a.Rank > 0 {
		v := a.Rank
		out.Rank = &v
	}
	if a.Tier > 0 {
		v := a.Tier
		out.Tier = &v
	}
	if a.Value != 0 {
		v := float32(a.Value)
		out.Value = &v
	}
	if a.Threshold > 0 {
		v := a.Threshold
		out.Threshold = &v
	}
	if a.FieldSize > 0 {
		v := a.FieldSize
		out.FieldSize = &v
	}
	if a.Partner != "" {
		v := a.Partner
		out.Partner = &v
	}
	if a.TeamName != "" {
		v := a.TeamName
		out.TeamName = &v
	}
	return out
}

// GetPulseStats returns Pulse's figures, players per season and each recent slot's players.
func (s *server) GetPulseStats(ctx context.Context, _ GetPulseStatsRequestObject) (GetPulseStatsResponseObject, error) {
	st, err := s.ratings.PulseStats(ctx, s.now())
	if err != nil {
		return nil, err
	}
	seasons := make([]PulseSeasonCount, len(st.Seasons))
	for i, c := range st.Seasons {
		seasons[i] = PulseSeasonCount{Slug: c.Slug, Name: c.Name, StartsAt: c.StartsAt, EndsAt: c.EndsAt, Players: c.Players, Games: c.Games}
	}
	slots := make([]PulseSlotCount, len(st.Slots))
	for i, c := range st.Slots {
		slots[i] = PulseSlotCount{StartsAt: c.StartsAt, Games: c.Games, Players: c.Players}
	}
	return GetPulseStats200JSONResponse{
		Body: PulseStats{
			Games:       st.Games,
			GamesPerDay: float32(st.GamesPerDay),
			PeakGames:   PulsePeak{Count: st.PeakGames.Count, At: st.PeakGames.At},
			PeakPlayers: PulsePeak{Count: st.PeakPlayers.Count, At: st.PeakPlayers.At},
			Seasons:     seasons,
			SlotsFrom:   st.SlotsFrom,
			Slots:       slots,
		},
		Headers: GetPulseStats200ResponseHeaders{CacheControl: cacheCurrent},
	}, nil
}

func floatPtr32(v *float64) *float32 {
	if v == nil {
		return nil
	}
	f := float32(*v)
	return &f
}

func boolPtr(v bool) *bool {
	return &v
}

func countryPtr(countries map[string]string, name string) *string {
	if code, ok := countries[name]; ok && code != "" {
		return &code
	}
	return nil
}

func (s *server) GetPulseLeaderboard(ctx context.Context, req GetPulseLeaderboardRequestObject) (GetPulseLeaderboardResponseObject, error) {
	season := ""
	if req.Params.Season != nil {
		season = *req.Params.Season
	}
	board, err := s.ratings.PulseLeaderboard(ctx, season, string(req.Params.Mode), s.now().UTC())
	if errors.Is(err, store.ErrPulseSeasonNotFound) {
		return GetPulseLeaderboard404JSONResponse{notFound404(err.Error())}, nil
	}
	if err != nil {
		return nil, err
	}
	entries := make([]PulseStandingRow, len(board.Individual))
	for i, r := range board.Individual {
		var placements *[]int
		if len(r.Placements) > 0 {
			p := r.Placements
			placements = &p
		}
		var modePrimary *PulseStandingRowModePrimary
		if r.ModePrimary != nil {
			v := PulseStandingRowModePrimary(*r.ModePrimary)
			modePrimary = &v
		}
		var rangeDependsOn *[]PulseBandDependency
		if len(r.RangeDependsOn) > 0 {
			deps := make([]PulseBandDependency, len(r.RangeDependsOn))
			for j, d := range r.RangeDependsOn {
				capped := d.Capped
				deps[j] = PulseBandDependency{
					Player:            d.Player,
					CalibrationGames:  d.CalibrationGames,
					CalibrationTarget: d.CalibrationTarget,
					Capped:            &capped,
				}
			}
			rangeDependsOn = &deps
		}
		entries[i] = PulseStandingRow{
			Rank:                 r.Rank,
			Player:               r.Name,
			Country:              countryPtr(board.Countries, r.Name),
			Rating:               float32(r.Rating),
			Rd:                   floatPtr32(r.RD),
			ConservativeRating:   float32(r.ConservativeRating),
			InactivityTier:       r.InactivityTier,
			InactivityPenalty:    float32(r.InactivityPenalty),
			UpsetShield:          r.UpsetShield,
			ModeBonus:            float32(r.ModeBonus),
			ModePrimary:          modePrimary,
			Mode1v1Score:         floatPtr32(r.Mode1v1Score),
			Mode3pScore:          floatPtr32(r.Mode3pScore),
			Mode4pScore:          floatPtr32(r.Mode4pScore),
			Mode1v1Uplift:        floatPtr32(r.Mode1v1Uplift),
			Mode3pUplift:         floatPtr32(r.Mode3pUplift),
			Mode4pUplift:         floatPtr32(r.Mode4pUplift),
			Placements:           placements,
			Provisional:          r.Provisional,
			CalibrationGames:     r.CalibrationGames,
			CalibrationTarget:    r.CalibrationTarget,
			CalibrationOpponents: r.CalibrationOpponents,
			RangeLow:             floatPtr32(r.RangeLow),
			RangeHigh:            floatPtr32(r.RangeHigh),
			RawRangeLow:          floatPtr32(r.RawRangeLow),
			RawRangeHigh:         floatPtr32(r.RawRangeHigh),
			RangeSealedNow:       floatPtr32(r.RangeSealedNow),
			RawRangeSealedNow:    floatPtr32(r.RawRangeSealedNow),
			RangeDependsOn:       rangeDependsOn,
			Games:                r.Games,
			Wins:                 r.Wins,
			Draws:                r.Draws,
			Losses:               r.Losses,
		}
	}
	pairs := make([]PulsePairStandingRow, len(board.Pairs))
	for i, p := range board.Pairs {
		pairs[i] = PulsePairStandingRow{
			Rank:                 p.Rank,
			PlayerA:              p.PlayerA,
			PlayerACountry:       countryPtr(board.Countries, p.PlayerA),
			PlayerB:              p.PlayerB,
			PlayerBCountry:       countryPtr(board.Countries, p.PlayerB),
			TeamName:             p.TeamName,
			Rating:               float32(p.Rating),
			Rd:                   floatPtr32(p.RD),
			ConservativeRating:   float32(p.ConservativeRating),
			InactivityTier:       p.InactivityTier,
			InactivityPenalty:    float32(p.InactivityPenalty),
			UpsetShield:          p.UpsetShield,
			Provisional:          p.Provisional,
			CalibrationGames:     p.CalibrationGames,
			CalibrationTarget:    p.CalibrationTarget,
			CalibrationOpponents: p.CalibrationOpponents,
			Games:                p.Games,
			Wins:                 p.Wins,
			Draws:                p.Draws,
			Losses:               p.Losses,
		}
	}
	return GetPulseLeaderboard200JSONResponse{
		Body: PulseLeaderboard{
			SeasonSlug:                board.SeasonSlug,
			SeasonName:                board.SeasonName,
			Mode:                      PulseLeaderboardMode(board.Mode),
			CalibratedCount:           board.CalibratedCount,
			CalibrationTarget:         board.CalibrationTarget,
			CalibrationMaxPerOpponent: board.CalibrationMaxPerOpponent,
			ConservativeFactor:        float32(board.ConservativeFactor),
			MaxInactivityTier:         board.MaxInactivityTier,
			MaxUpsetShield:            board.MaxUpsetShield,
			Entries:                   entries,
			Pairs:                     pairs,
		},
		Headers: GetPulseLeaderboard200ResponseHeaders{CacheControl: cacheNone},
	}, nil
}

// toPulseMatch is a match as the API shows it.
func toPulseMatch(m store.PulseMatchRow) PulseMatch {
	players := make([]PulseMatchPlayer, len(m.Players))
	for j, p := range m.Players {
		players[j] = PulseMatchPlayer{
			Seat:              p.Seat,
			Player:            p.PlayerName,
			Team:              p.Team,
			IsFixedPair:       p.IsFixedPair,
			Result:            p.Result,
			Standing:          p.Standing,
			Score:             p.Score,
			Place:             p.Place,
			RatingDelta:       floatPtr32(p.RatingDelta),
			ConservativeDelta: floatPtr32(p.ConservativeDelta),
			DeltaProvisional:  boolPtr(p.DeltaProvisional),
			ShieldDelta:       p.ShieldDelta,
			ShieldAfter:       p.ShieldAfter,
		}
	}
	var teamOutcome *PulseMatchTeamOutcome
	if m.TeamOutcome != nil {
		v := PulseMatchTeamOutcome(*m.TeamOutcome)
		teamOutcome = &v
	}
	return PulseMatch{
		MatchId:             m.MatchID,
		SeasonSlug:          m.SeasonSlug,
		Mode:                PulseMatchMode(m.Mode),
		GameCode:            m.GameCode,
		GameName:            m.GameName,
		State:               PulseMatchState(m.State),
		FailureCode:         m.FailureCode,
		CreatedAt:           m.CreatedAt,
		StartedAt:           m.StartedAt,
		FinishedAt:          m.FinishedAt,
		Team1Score:          m.Team1Score,
		Team2Score:          m.Team2Score,
		TeamOutcome:         teamOutcome,
		RulingForfeitTeam:   m.RulingForfeitTeam,
		RulingForfeitPlayer: m.RulingForfeitPlayer,
		RulingNote:          m.RulingNote,
		RuledAt:             m.RuledAt,
		Videos:              m.Videos,
		Age:                 (*PulseMatchAge)(m.Age),
		Players:             players,
	}
}

// addLatestPulseMatch puts the signed-in member's seats, and their newest match, on q; a member with none gets neither.
func (s *server) addLatestPulseMatch(ctx context.Context, hash []byte, q *MyPulseQueue) error {
	seats, err := s.signIns.MyPulseSeats(ctx, hash, s.now())
	if err != nil || len(seats) == 0 {
		return err
	}
	out := make([]PulseSeat, len(seats))
	for i, seat := range seats {
		out[i] = PulseSeat{MatchId: seat.MatchID, Seat: seat.Seat}
	}
	q.MySeats = &out
	m, ok, err := s.ratings.PulseMatchByID(ctx, seats[0].MatchID, s.now().UTC())
	if err != nil || !ok {
		return err
	}
	match := toPulseMatch(m)
	q.LatestMatch = &match
	return nil
}
