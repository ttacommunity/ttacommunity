// TTA Pulse HTTP handlers: public lobby state and signed-in player queue/ready-check actions.
package httpapi

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"ttacommunity/backend/internal/store"
	"ttacommunity/backend/internal/webpush"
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
		return GetMyPulseQueue200JSONResponse{
			Body:    toMyPulseQueue(q),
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
	hash, _ := ctx.Value(sessionKey{}).([]byte)
	now := s.now()
	err := s.signIns.JoinPulseQueue(ctx, hash, modes, fallback, partners, autoRequeue, now)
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
	case errors.Is(err, store.ErrNotLinked), errors.Is(err, store.ErrMemberBanned):
		return PutMyPulseQueue403JSONResponse{NotLinkedJSONResponse{Error: err.Error()}}, nil
	case errors.Is(err, store.ErrPulseNoSeason), errors.Is(err, store.ErrPulseSlotLocked), errors.Is(err, store.ErrPulseSeasonClosing):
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
	maxPulseModes, maxPulsePartners, maxPulseSeats = 5, 6, 4
	maxPulseName, maxPulseTeamName, maxPulseNote   = 100, 32, 1000
	maxPulseGameCode, maxPulseSlug                 = 16, 64
	pulseTooLong                                   = "longer than is allowed"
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
	partners := q.PartnerNames
	if partners == nil {
		partners = []string{}
	}
	return MyPulseQueue{
		CgeLogin:      q.CGELogin,
		SlotStartsAt:  q.SlotStartsAt,
		Queued:        q.Queued,
		Modes:         toPrefModes(q.Modes),
		FallbackModes: toPrefModes(q.FallbackModes),
		Partner:       q.PartnerName,
		Partners:      &partners,
		PartnerMutual: q.PartnerMutual,
		ReadyAt:       q.ReadyAt,
		AutoRequeue:   &ar,
	}
}

func toMyPulsePreferences(p store.PulsePreferences) MyPulsePreferences {
	ar := p.AutoRequeue
	nd := p.NotifyDiscord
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

func (s *server) GetPulsePushKey(_ context.Context, _ GetPulsePushKeyRequestObject) (GetPulsePushKeyResponseObject, error) {
	key := ""
	if s.signIns != nil {
		key = s.signIns.PushPublicKey()
	}
	return GetPulsePushKey200JSONResponse{
		Body:    PulsePushKey{Enabled: key != "", PublicKey: key},
		Headers: GetPulsePushKey200ResponseHeaders{CacheControl: cacheNone},
	}, nil
}

func (s *server) PutMyPulsePush(ctx context.Context, req PutMyPulsePushRequestObject) (PutMyPulsePushResponseObject, error) {
	if req.Body == nil || req.Body.Endpoint == "" || req.Body.P256dh == "" || req.Body.Auth == "" {
		return PutMyPulsePush400JSONResponse{badRequest400("endpoint, p256dh and auth are required")}, nil
	}
	if !webpush.KnownService(req.Body.Endpoint) {
		return PutMyPulsePush400JSONResponse{badRequest400("this browser's push service is not one we send to")}, nil
	}
	hash, _ := ctx.Value(sessionKey{}).([]byte)
	err := s.signIns.SavePulsePushSubscription(ctx, hash, req.Body.Endpoint, req.Body.P256dh, req.Body.Auth, s.now())
	switch {
	case err == nil:
		return PutMyPulsePush204Response{}, nil
	case errors.Is(err, store.ErrPulseBadPush):
		return PutMyPulsePush400JSONResponse{badRequest400(err.Error())}, nil
	case errors.Is(err, store.ErrNoSession):
		return PutMyPulsePush401JSONResponse{signedOut401("not signed in")}, nil
	case errors.Is(err, store.ErrNotLinked), errors.Is(err, store.ErrMemberBanned):
		return PutMyPulsePush403JSONResponse{NotLinkedJSONResponse{Error: err.Error()}}, nil
	}
	return nil, err
}

func (s *server) DeleteMyPulsePush(ctx context.Context, req DeleteMyPulsePushRequestObject) (DeleteMyPulsePushResponseObject, error) {
	if strings.TrimSpace(req.Params.Endpoint) == "" || len(req.Params.Endpoint) > 2048 {
		return DeleteMyPulsePush400JSONResponse{badRequest400("name the endpoint to remove")}, nil
	}
	hash, _ := ctx.Value(sessionKey{}).([]byte)
	err := s.signIns.DeletePulsePushSubscription(ctx, hash, req.Params.Endpoint, s.now())
	switch {
	case err == nil:
		return DeleteMyPulsePush204Response{}, nil
	case errors.Is(err, store.ErrPulseBadPush):
		return DeleteMyPulsePush400JSONResponse{badRequest400(err.Error())}, nil
	case errors.Is(err, store.ErrNoSession):
		return DeleteMyPulsePush401JSONResponse{signedOut401("not signed in")}, nil
	case errors.Is(err, store.ErrNotLinked), errors.Is(err, store.ErrMemberBanned):
		return DeleteMyPulsePush403JSONResponse{NotLinkedJSONResponse{Error: err.Error()}}, nil
	}
	return nil, err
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
	autoRequeue := req.Body.AutoRequeue != nil && *req.Body.AutoRequeue
	notifyDiscord := req.Body.NotifyDiscord != nil && *req.Body.NotifyDiscord
	hash, _ := ctx.Value(sessionKey{}).([]byte)
	now := s.now()
	err := s.signIns.SavePulsePreferences(ctx, hash, modes, fallback, partners, autoRequeue, notifyDiscord, now)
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
	season, mode, limit := "", "", 50
	if req.Params.Season != nil {
		season = *req.Params.Season
	}
	if req.Params.Mode != nil {
		mode = string(*req.Params.Mode)
	}
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}
	rows, err := s.ratings.PulseMatches(ctx, season, mode, limit)
	if err != nil {
		return nil, err
	}
	out := make([]PulseMatch, len(rows))
	for i, m := range rows {
		players := make([]PulseMatchPlayer, len(m.Players))
		for j, p := range m.Players {
			players[j] = PulseMatchPlayer{
				Seat:             p.Seat,
				Player:           p.PlayerName,
				Team:             p.Team,
				IsFixedPair:      p.IsFixedPair,
				Result:           p.Result,
				Standing:         p.Standing,
				Score:            p.Score,
				RatingDelta:      floatPtr32(p.RatingDelta),
				DeltaProvisional: boolPtr(p.DeltaProvisional),
			}
		}
		var teamOutcome *PulseMatchTeamOutcome
		if m.TeamOutcome != nil {
			v := PulseMatchTeamOutcome(*m.TeamOutcome)
			teamOutcome = &v
		}
		out[i] = PulseMatch{
			MatchId:             m.MatchID,
			SeasonSlug:          m.SeasonSlug,
			Mode:                PulseMatchMode(m.Mode),
			GameCode:            m.GameCode,
			GameName:            m.GameName,
			State:               PulseMatchState(m.State),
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
			Manual:              m.Manual,
			Creator:             m.CreatorName,
			ReportedBy:          m.ReportedByName,
			Players:             players,
		}
	}
	return GetPulseMatches200JSONResponse{
		Body:    PulseMatchList{Matches: out},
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

func (s *server) PostMyPulseMatchResult(ctx context.Context, req PostMyPulseMatchResultRequestObject) (PostMyPulseMatchResultResponseObject, error) {
	if req.Body == nil || len(req.Body.Results) == 0 {
		return PostMyPulseMatchResult400JSONResponse{badRequest400("results are required")}, nil
	}
	gameCode := ""
	if req.Body.GameCode != nil {
		gameCode = *req.Body.GameCode
	}
	if longer(maxPulseGameCode, gameCode) || len(req.Body.Results) > maxPulseSeats {
		return PostMyPulseMatchResult400JSONResponse{badRequest400(pulseTooLong)}, nil
	}
	results := make([]store.ManualSeatResult, len(req.Body.Results))
	for i, r := range req.Body.Results {
		results[i] = store.ManualSeatResult{
			Seat:   r.Seat,
			Result: string(r.Result),
			Score:  r.Score,
		}
	}
	hash, _ := ctx.Value(sessionKey{}).([]byte)
	err := s.signIns.ReportPulseManualResult(ctx, hash, req.MatchId, gameCode, results, s.now())
	switch {
	case err == nil:
		return PostMyPulseMatchResult204Response{}, nil
	case errors.Is(err, store.ErrPulseBadCode), errors.Is(err, store.ErrPulseBadResults):
		return PostMyPulseMatchResult400JSONResponse{badRequest400(err.Error())}, nil
	case errors.Is(err, store.ErrNoSession):
		return PostMyPulseMatchResult401JSONResponse{signedOut401("not signed in")}, nil
	case errors.Is(err, store.ErrNotLinked), errors.Is(err, store.ErrMemberBanned), errors.Is(err, store.ErrPulseNotParticipant):
		return PostMyPulseMatchResult403JSONResponse{NotLinkedJSONResponse{Error: err.Error()}}, nil
	case errors.Is(err, store.ErrPulseMatchNotFound):
		return PostMyPulseMatchResult404JSONResponse{notFound404(err.Error())}, nil
	case errors.Is(err, store.ErrPulseNotManual), errors.Is(err, store.ErrPulseAlreadyFinished), errors.Is(err, store.ErrPulseDuplicateCode):
		return PostMyPulseMatchResult409JSONResponse{conflict409(err.Error())}, nil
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
		out[i] = PulseSeasonInfo{
			Slug:                 r.Slug,
			Name:                 r.Name,
			StartsAt:             r.StartsAt,
			EndsAt:               r.EndsAt,
			Speed:                r.Speed,
			CardSet:              r.CardSet,
			Rules:                r.Rules,
			CustomReserveSeconds: r.CustomReserveSeconds,
			Seating2v2:           PulseSeasonInfoSeating2v2(r.Seating2v2),
			RatingModel:          PulseSeasonInfoRatingModel(r.RatingModel),
			SlotIntervalMinutes:  r.SlotIntervalMinutes,
		}
	}
	return GetPulseSeasons200JSONResponse{
		Body:    PulseSeasonList{Seasons: out},
		Headers: GetPulseSeasons200ResponseHeaders{CacheControl: cacheCurrent},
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
		entries[i] = PulseStandingRow{
			Rank:               r.Rank,
			Player:             r.Name,
			Rating:             float32(r.Rating),
			Rd:                 floatPtr32(r.RD),
			ConservativeRating: float32(r.ConservativeRating),
			InactivityTier:     r.InactivityTier,
			InactivityPenalty:  float32(r.InactivityPenalty),
			Provisional:        r.Provisional,
			CalibrationGames:   r.CalibrationGames,
			CalibrationTarget:  r.CalibrationTarget,
			RangeLow:           floatPtr32(r.RangeLow),
			RangeHigh:          floatPtr32(r.RangeHigh),
			RawRangeLow:        floatPtr32(r.RawRangeLow),
			RawRangeHigh:       floatPtr32(r.RawRangeHigh),
			Games:              r.Games,
			Wins:               r.Wins,
			Draws:              r.Draws,
			Losses:             r.Losses,
		}
	}
	pairs := make([]PulsePairStandingRow, len(board.Pairs))
	for i, p := range board.Pairs {
		pairs[i] = PulsePairStandingRow{
			Rank:               p.Rank,
			PlayerA:            p.PlayerA,
			PlayerB:            p.PlayerB,
			TeamName:           p.TeamName,
			Rating:             float32(p.Rating),
			Rd:                 floatPtr32(p.RD),
			ConservativeRating: float32(p.ConservativeRating),
			InactivityTier:     p.InactivityTier,
			InactivityPenalty:  float32(p.InactivityPenalty),
			Provisional:        p.Provisional,
			CalibrationGames:   p.CalibrationGames,
			CalibrationTarget:  p.CalibrationTarget,
			Games:              p.Games,
			Wins:               p.Wins,
			Draws:              p.Draws,
			Losses:             p.Losses,
		}
	}
	return GetPulseLeaderboard200JSONResponse{
		Body: PulseLeaderboard{
			SeasonSlug:         board.SeasonSlug,
			SeasonName:         board.SeasonName,
			Mode:               PulseLeaderboardMode(board.Mode),
			RatingModel:        board.RatingModel,
			CalibratedCount:    board.CalibratedCount,
			CalibrationTarget:  board.CalibrationTarget,
			ConservativeFactor: float32(board.ConservativeFactor),
			MaxInactivityTier:  board.MaxInactivityTier,
			Entries:            entries,
			Pairs:              pairs,
		},
		Headers: GetPulseLeaderboard200ResponseHeaders{CacheControl: cacheNone},
	}, nil
}
