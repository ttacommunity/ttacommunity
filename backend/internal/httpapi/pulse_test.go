// Tests for the TTA Pulse HTTP endpoints: public lobby state and player queue/ready-check routes.
package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"ttacommunity/backend/internal/pulse"
	"ttacommunity/backend/internal/store"
)

func (s *winChanceRatingsStub) PulseState(_ context.Context, _ time.Time) (store.PulsePublicState, bool, error) {
	return store.PulsePublicState{}, false, nil
}

func (s *winChanceRatingsStub) PulseMatchByID(_ context.Context, _ int64, _ time.Time) (store.PulseMatchRow, bool, error) {
	return store.PulseMatchRow{}, false, nil
}

func (s *winChanceRatingsStub) PulseMatches(_ context.Context, _, _ string, _ int, _ time.Time) ([]store.PulseMatchRow, error) {
	return nil, nil
}

func (s *winChanceRatingsStub) PulseMatchesPage(_ context.Context, f store.PulseMatchFilter, _ time.Time) (store.PulseMatchPage, error) {
	return store.PulseMatchPage{Page: max(1, f.Page), Pages: 1}, nil
}

func (s *winChanceRatingsStub) PulseSeasons(_ context.Context) ([]store.PulseSeasonRow, error) {
	return nil, nil
}

func (s *winChanceRatingsStub) PulsePlayers(_ context.Context) ([]string, error) {
	return nil, nil
}

func (s *winChanceRatingsStub) PulseLeaderboard(_ context.Context, _, _ string, _ time.Time) (store.PulseLeaderboard, error) {
	return store.PulseLeaderboard{}, store.ErrPulseSeasonNotFound
}

func (s *winChanceRatingsStub) PulseStats(_ context.Context, _ time.Time) (store.PulseStats, error) {
	return store.PulseStats{}, nil
}

func (s *winChanceRatingsStub) PulsePlayerAchievements(_ context.Context, _ string, _ time.Time) ([]pulse.Achievement, error) {
	return []pulse.Achievement{}, nil
}

func (s *winChanceRatingsStub) PulseSeasonAchievements(_ context.Context, _ string, _ time.Time) (store.PulseSeasonAwards, error) {
	return store.PulseSeasonAwards{}, store.ErrPulseSeasonNotFound
}

func (f *fakeRatings) PulseSeasonAchievements(_ context.Context, slug string, _ time.Time) (store.PulseSeasonAwards, error) {
	if f.pulseErr != nil {
		return store.PulseSeasonAwards{}, f.pulseErr
	}
	res, ok := f.pulseSeasonAwards[slug]
	if !ok {
		return store.PulseSeasonAwards{}, store.ErrPulseSeasonNotFound
	}
	return res, nil
}

func (s *winChanceRatingsStub) UnseenPulseAchievements(_ context.Context, _ string, _ *time.Time, _ time.Time) (int, error) {
	return 0, nil
}

func (f *fakeRatings) PulsePlayerAchievements(_ context.Context, _ string, _ time.Time) ([]pulse.Achievement, error) {
	return f.pulseAchievements, f.pulseErr
}

func (f *fakeRatings) UnseenPulseAchievements(_ context.Context, name string, seenAt *time.Time, _ time.Time) (int, error) {
	if f.pulseErr != nil || name == "" {
		return 0, f.pulseErr
	}
	if seenAt == nil {
		return len(f.pulseAchievements), nil
	}
	n := 0
	for _, a := range f.pulseAchievements {
		if a.EarnedAt.After(*seenAt) {
			n++
		}
	}
	return n, nil
}

func (f *fakeRatings) PulseStats(_ context.Context, _ time.Time) (store.PulseStats, error) {
	return store.PulseStats{}, f.pulseErr
}

func (f *fakeRatings) PulseSeasons(_ context.Context) ([]store.PulseSeasonRow, error) {
	if f.pulseErr != nil {
		return nil, f.pulseErr
	}
	return f.pulseSeasons, nil
}

func (f *fakeRatings) PulsePlayers(_ context.Context) ([]string, error) {
	return f.pulsePlayers, f.pulseErr
}

func (f *fakeRatings) PulseLeaderboard(_ context.Context, _, _ string, _ time.Time) (store.PulseLeaderboard, error) {
	if f.pulseErr != nil {
		return store.PulseLeaderboard{}, f.pulseErr
	}
	if f.pulseLeaderboard.SeasonSlug == "" {
		return store.PulseLeaderboard{}, store.ErrPulseSeasonNotFound
	}
	return f.pulseLeaderboard, nil
}

func (f *fakeRatings) PulseState(_ context.Context, _ time.Time) (store.PulsePublicState, bool, error) {
	if f.pulseErr != nil {
		return store.PulsePublicState{}, false, f.pulseErr
	}
	return f.pulseState, f.pulseActive, nil
}

func (f *fakeRatings) PulseMatchByID(_ context.Context, id int64, _ time.Time) (store.PulseMatchRow, bool, error) {
	for _, m := range f.pulseMatches {
		if m.MatchID == id {
			return m, true, nil
		}
	}
	return store.PulseMatchRow{}, false, nil
}

func (f *fakeRatings) PulseMatches(_ context.Context, _, _ string, _ int, _ time.Time) ([]store.PulseMatchRow, error) {
	if f.pulseErr != nil {
		return nil, f.pulseErr
	}
	return f.pulseMatches, nil
}

func (f *fakeRatings) PulseMatchesPage(_ context.Context, filter store.PulseMatchFilter, _ time.Time) (store.PulseMatchPage, error) {
	if f.pulseErr != nil {
		return store.PulseMatchPage{}, f.pulseErr
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	page := max(1, filter.Page)
	total := len(f.pulseMatches)
	pages := max(1, (total+limit-1)/limit)
	return store.PulseMatchPage{Matches: f.pulseMatches, Total: total, Page: page, Pages: pages}, nil
}

func (f *fakeSignIns) ReportPulsePact(_ context.Context, _ []byte, _ int64, _, _ string, _ time.Time) (int64, error) {
	if f.pulseErr != nil {
		return 0, f.pulseErr
	}
	return 42, nil
}

func (f *fakeSignIns) MyPulsePreferences(_ context.Context, _ []byte, _ time.Time) (store.PulsePreferences, error) {
	if f.pulseErr != nil {
		return store.PulsePreferences{}, f.pulseErr
	}
	return f.pulsePrefs, nil
}

func (f *fakeSignIns) SavePulsePreferences(_ context.Context, _ []byte, modes, fallback, partners []string, choices store.PulseChoices, now time.Time) error {
	if f.pulseErr != nil {
		return f.pulseErr
	}
	t := now.UTC()
	f.pulsePrefs.Modes = append([]string(nil), modes...)
	f.pulsePrefs.FallbackModes = append([]string(nil), fallback...)
	f.pulsePrefs.PartnerNames = append([]string(nil), partners...)
	f.pulsePrefs.AutoRequeue = choices.AutoRequeue
	f.pulsePrefs.NotifyDiscord = choices.NotifyDiscord
	f.pulsePrefs.NotifyPush = choices.NotifyPush
	if len(partners) > 0 {
		p := partners[0]
		f.pulsePrefs.PartnerName = &p
	} else {
		f.pulsePrefs.PartnerName = nil
	}
	f.pulsePrefs.UpdatedAt = &t
	return nil
}

func (f *fakeSignIns) MyPulseTeams(_ context.Context, _ []byte, _ time.Time) ([]store.MyPulseTeam, error) {
	return nil, f.pulseErr
}

func (f *fakeSignIns) ProposePulseTeamName(_ context.Context, _ []byte, _, _ string, _ time.Time) error {
	return f.pulseErr
}

func (f *fakeSignIns) RespondPulseTeamName(_ context.Context, _ []byte, _ string, _ bool, _ time.Time) error {
	return f.pulseErr
}

func (f *fakeSignIns) ClearPulsePreferences(_ context.Context, _ []byte, _ time.Time) error {
	if f.pulseErr != nil {
		return f.pulseErr
	}
	f.pulsePrefs = store.PulsePreferences{}
	return nil
}

func (f *fakeSignIns) SavePushSubscription(_ context.Context, _ []byte, _, _, _ string, _ time.Time) error {
	f.pulsePushCalls++
	return f.pulseErr
}

func (f *fakeSignIns) DeletePushSubscription(_ context.Context, _ []byte, _ string, _ time.Time) error {
	f.pulsePushCalls++
	return f.pulseErr
}

func (f *fakeSignIns) PushPublicKey() string { return "" }

func (f *fakeSignIns) MyPushDevices(_ context.Context, _ []byte, _ time.Time) ([]store.MyPushDevice, error) {
	f.pulsePushCalls++
	return f.pushDevices, f.pulseErr
}

func (f *fakeSignIns) RemoveMyPushDevice(_ context.Context, _ []byte, _ int64, _ time.Time) error {
	f.pulsePushCalls++
	return f.pulseErr
}

func (f *fakeSignIns) MyNewsPush(_ context.Context, _ []byte, _ time.Time) (bool, error) {
	f.pulsePushCalls++
	return f.newsPush, f.pulseErr
}

func (f *fakeSignIns) SetMyNewsPush(_ context.Context, _ []byte, on bool, _ time.Time) error {
	f.pulsePushCalls++
	f.newsPush = on
	return f.pulseErr
}

func (f *fakeSignIns) SendPulseTestDiscordDM(_ context.Context, _ []byte, _ time.Time) error {
	return f.pulseErr
}

func (f *fakeAdmins) PulseSeasons(_ context.Context) ([]store.PulseSeasonRow, error) {
	return nil, nil
}

func (f *fakeAdmins) CreatePulseSeason(_ context.Context, in store.PulseSeasonInput) (store.PulseSeasonRow, error) {
	seal := 14
	if in.SealLeadDays != nil {
		seal = *in.SealLeadDays
	}
	return store.PulseSeasonRow{
		Slug: in.Slug, Name: in.Name, StartsAt: in.StartsAt, EndsAt: in.EndsAt,
		Speed: "superBlitz", CardSet: "mix", Rules: "digital", Seating2v2: "random",
		SealLeadDays: seal,
	}, nil
}

func (f *fakeAdmins) UpdatePulseSeason(_ context.Context, slug string, p store.PulseSeasonPatch) (store.PulseSeasonRow, error) {
	row := store.PulseSeasonRow{Slug: slug, Name: "Updated", Speed: "superBlitz", CardSet: "mix", Rules: "digital", Seating2v2: "random", SealLeadDays: 14}
	if p.Name != nil {
		row.Name = *p.Name
	}
	if p.EndsAt != nil {
		row.EndsAt = *p.EndsAt
	}
	if p.SealLeadDays != nil {
		row.SealLeadDays = *p.SealLeadDays
	}
	return row, nil
}

func (f *fakeAdmins) PulsePactReports(_ context.Context, _ string) ([]store.PulsePactReportRow, error) {
	return f.pulseReports, nil
}

func (f *fakeAdmins) ResolvePulsePactReport(_ context.Context, _ int64, _, _ string, _ *int, _ string, _ time.Time) error {
	return f.pulseResolveErr
}

func (f *fakeAdmins) ListAdminPulseTeams(_ context.Context) ([]store.AdminPulseTeam, error) {
	return nil, nil
}

func (f *fakeAdmins) ResetAdminPulseTeamName(_ context.Context, a, b string, lock bool, now time.Time, _ *rand.Rand) (store.AdminPulseTeam, error) {
	return store.AdminPulseTeam{PlayerA: a, PlayerB: b, TeamName: "Golden Bronze Knights", RenameLocked: lock, UpdatedAt: now}, nil
}

func (f *fakeAdmins) ListAdminPulseBlocks(_ context.Context) ([]store.AdminPulseBlock, error) {
	return f.pulseBlocks, nil
}

func (f *fakeAdmins) DeleteAdminPulseBlock(_ context.Context, _ int64) (string, error) {
	if f.pulseDeleteBlockErr != nil {
		return "", f.pulseDeleteBlockErr
	}
	return "PulseAlpha", nil
}

func (f *fakeSignIns) MyPulseQueue(_ context.Context, _ []byte, _ time.Time) (store.PulseMyQueue, error) {
	if f.pulseErr != nil {
		return store.PulseMyQueue{}, f.pulseErr
	}
	return f.pulseQueue, nil
}

func (f *fakeSignIns) MyPulseSeats(_ context.Context, _ []byte, _ time.Time) ([]store.PulseSeat, error) {
	return f.pulseSeats, nil
}

func (f *fakeSignIns) JoinPulseQueue(_ context.Context, _ []byte, modes, fallback, partners []string, autoRequeue, confirmOneAccount, ackTimeoutWarning bool, _ time.Time) error {
	if f.pulseErr != nil {
		return f.pulseErr
	}
	if confirmOneAccount {
		f.pulseQueue.OneAccountConfirmed = true
	}
	if f.pulseQueue.TimeoutLowPriority && !f.pulseQueue.Queued && !ackTimeoutWarning {
		return store.ErrPulseTimeoutWarningRequired
	}
	f.pulseQueue.Queued = true
	f.pulseQueue.Modes = append([]string(nil), modes...)
	f.pulseQueue.FallbackModes = append([]string(nil), fallback...)
	f.pulseQueue.PartnerNames = append([]string(nil), partners...)
	f.pulseQueue.AutoRequeue = autoRequeue
	if len(partners) > 0 {
		p := partners[0]
		f.pulseQueue.PartnerName = &p
	} else {
		f.pulseQueue.PartnerName = nil
	}
	return nil
}

func (f *fakeSignIns) LeavePulseQueue(_ context.Context, _ []byte, _ time.Time) error {
	if f.pulseErr != nil {
		return f.pulseErr
	}
	f.pulseQueue.Queued = false
	f.pulseQueue.Modes = nil
	f.pulseQueue.PartnerName = nil
	f.pulseQueue.ReadyAt = nil
	return nil
}

func (f *fakeSignIns) MarkPulseReady(_ context.Context, _ []byte, now time.Time) error {
	if f.pulseErr != nil {
		return f.pulseErr
	}
	t := now.UTC()
	f.pulseQueue.ReadyAt = &t
	return nil
}

func TestGetPulseState(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 15, 0, 0, time.UTC)

	t.Run("inactive when no season covers next slot", func(t *testing.T) {
		mux := NewMux(&fakeRatings{}, nil, nil, nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler), &recordedRequests{}, func() time.Time { return now })
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/pulse", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		var got PulseState
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if got.Active || got.Season != nil || got.Slot != nil {
			t.Errorf("got = %+v, want active=false without season/slot", got)
		}
	})

	t.Run("active returns season and slot counts", func(t *testing.T) {
		r := &fakeRatings{
			pulseActive: true,
			pulseState: store.PulsePublicState{
				SeasonSlug:     "s1-2026",
				SeasonName:     "Season 1",
				SeasonStartsAt: now.Add(-24 * time.Hour),
				SeasonEndsAt:   now.Add(60 * 24 * time.Hour),
				Speed:          "superBlitz",
				CardSet:        "mix",
				Rules:          "digital",
				Seating2v2:     "random",
				SealLeadDays:   2,
				SlotStartsAt:   time.Date(2026, 12, 10, 12, 30, 0, 0, time.UTC),
				ReadyCheckAt:   time.Date(2026, 12, 10, 12, 27, 30, 0, time.UTC),
				LockAt:         time.Date(2026, 12, 10, 12, 29, 30, 0, time.UTC),
				Phase:          "open",
				QueuedTotal:    6,
				ReadyTotal:     0,
				Count1v1:       4,
				Count2v2Fixed:  2,
			},
		}
		mux := NewMux(r, nil, nil, nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler), &recordedRequests{}, func() time.Time { return now })
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/pulse", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		var got PulseState
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if !got.Active || got.Season == nil || got.Season.SealLeadDays != 2 || got.Slot == nil || got.Slot.QueuedTotal != 6 || got.Slot.ModeCounts.N2v2Fixed != 2 {
			t.Errorf("got = %+v, want active with seal_lead_days=2, queued=6 and 2v2_fixed=2", got)
		}
	})
}

func TestMyPulseQueueLifecycleAndErrors(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 28, 0, 0, time.UTC)
	signIns := newFakeSignIns()
	signIns.sessions[string(hashToken("live-session"))] = store.Account{
		ID:       1,
		Provider: "discord",
		Username: "pulse_player",
		Member:   &store.LinkedMember{Name: "PulseAlpha"},
	}
	signIns.pulseQueue = store.PulseMyQueue{
		CGELogin:     "PulseAlpha",
		SlotStartsAt: time.Date(2026, 12, 10, 12, 30, 0, 0, time.UTC),
	}
	mux := NewMux(&fakeRatings{}, nil, signIns, nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler), &recordedRequests{}, func() time.Time { return now })
	origin := signIns.SiteOrigin()

	reqWithSession := func(method, path string, body []byte, reqOrigin string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "live-session"})
		if reqOrigin != "" {
			req.Header.Set("Origin", reqOrigin)
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	// Cross-origin state change is rejected by signInGate.
	if rec := reqWithSession(http.MethodPut, "/v1/me/pulse/queue", []byte(`{"modes":["1v1"]}`), "https://evil.example"); rec.Code != http.StatusForbidden {
		t.Fatalf("bad origin PUT status = %d, want 403", rec.Code)
	}

	// Joining without a connected CGE account is refused when CGE OAuth is enabled.
	if rec := reqWithSession(http.MethodPut, "/v1/me/pulse/queue", []byte(`{"modes":["1v1"]}`), origin); rec.Code != http.StatusForbidden {
		t.Fatalf("no CGE login PUT status = %d, want 403", rec.Code)
	}

	// Connect CGE login, then join queue with 2v2_fixed + 1v1.
	acc := signIns.sessions[string(hashToken("live-session"))]
	acc.Logins = []store.LoginName{{Provider: "cge", Username: "PulseAlpha"}}
	signIns.sessions[string(hashToken("live-session"))] = acc

	rec := reqWithSession(http.MethodPut, "/v1/me/pulse/queue", []byte(`{"modes":["2v2_fixed","1v1"],"partner":"PulseBeta","confirm_one_account":true}`), origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT queue status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var q MyPulseQueue
	if err := json.Unmarshal(rec.Body.Bytes(), &q); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !q.Queued || len(q.Modes) != 2 || q.Partner == nil || *q.Partner != "PulseBeta" {
		t.Errorf("PUT queue response = %+v, want queued with partner PulseBeta", q)
	}
	if q.OneAccountConfirmed == nil || !*q.OneAccountConfirmed {
		t.Errorf("PUT queue OneAccountConfirmed = %v, want true", q.OneAccountConfirmed)
	}

	// Ready up.
	rec = reqWithSession(http.MethodPost, "/v1/me/pulse/ready", nil, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST ready status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &q); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if q.ReadyAt == nil {
		t.Errorf("POST ready response had nil ReadyAt")
	}

	// Leave queue.
	rec = reqWithSession(http.MethodDelete, "/v1/me/pulse/queue", nil, origin)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE queue status = %d, want 204", rec.Code)
	}

	// Ready outside window maps to 409 Conflict.
	signIns.pulseErr = store.ErrPulseNotReadyWindow
	rec = reqWithSession(http.MethodPost, "/v1/me/pulse/ready", nil, origin)
	if rec.Code != http.StatusConflict {
		t.Errorf("POST ready outside window status = %d, want 409", rec.Code)
	}

	// First-time entrant who has not confirmed the one-account rule maps to 409 Conflict.
	signIns.pulseErr = store.ErrPulseOneAccountRequired
	rec = reqWithSession(http.MethodPut, "/v1/me/pulse/queue", []byte(`{"modes":["1v1"]}`), origin)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "one-account") {
		t.Errorf("PUT queue without one-account confirmation = %d %s, want 409 mentioning one-account", rec.Code, rec.Body.String())
	}

	// Player flagged for frequent timeouts must acknowledge the warning each time they join.
	signIns.pulseErr = nil
	signIns.pulseQueue.Queued = false
	signIns.pulseQueue.TimeoutLowPriority = true
	signIns.pulseQueue.RecentTimeouts = 3
	signIns.pulseQueue.RecentGames = 15
	rec = reqWithSession(http.MethodPut, "/v1/me/pulse/queue", []byte(`{"modes":["1v1"]}`), origin)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "timeout warning") {
		t.Errorf("PUT queue without timeout warning ack = %d %s, want 409 mentioning timeout warning", rec.Code, rec.Body.String())
	}
	rec = reqWithSession(http.MethodPut, "/v1/me/pulse/queue", []byte(`{"modes":["1v1"],"acknowledge_timeout_warning":true}`), origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT queue with timeout warning ack status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &q); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if q.TimeoutLowPriority == nil || !*q.TimeoutLowPriority || q.RecentTimeouts == nil || *q.RecentTimeouts != 3 || q.RecentGames == nil || *q.RecentGames != 15 {
		t.Errorf("PUT queue timeout fields = (%v, %v, %v), want (true, 3, 15)", q.TimeoutLowPriority, q.RecentTimeouts, q.RecentGames)
	}
	signIns.pulseQueue.TimeoutLowPriority = false
	signIns.pulseQueue.RecentTimeouts = 0
	signIns.pulseQueue.RecentGames = 0

	// A member with no player (no CGE account linked) is refused with 403.
	signIns.pulseErr = store.ErrPulseNoPlayer
	rec = reqWithSession(http.MethodPut, "/v1/me/pulse/queue", []byte(`{"modes":["1v1"]}`), origin)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "connect your CGE account") {
		t.Errorf("PUT queue with no player status = %d, body = %s; want 403 saying to connect CGE", rec.Code, rec.Body.String())
	}

	// Pact report happy path returns 201 with report_id; duplicate returns 409.
	signIns.pulseErr = nil
	rec = reqWithSession(http.MethodPost, "/v1/me/pulse/matches/7/pact-report", []byte(`{"accused":"PulseBeta","note":"Age II pact"}`), origin)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST pact-report status = %d, body = %s", rec.Code, rec.Body.String())
	}
	signIns.pulseErr = store.ErrPulseAlreadyReported
	rec = reqWithSession(http.MethodPost, "/v1/me/pulse/matches/7/pact-report", []byte(`{"accused":"PulseBeta"}`), origin)
	if rec.Code != http.StatusConflict {
		t.Errorf("duplicate POST pact-report status = %d, want 409", rec.Code)
	}

	// Default Pulse preferences save, read and clear.
	signIns.pulseErr = nil
	rec = reqWithSession(http.MethodPut, "/v1/me/pulse/preferences", []byte(`{"modes":["2v2_fixed","1v1"],"partner":"PulseBeta","notify_push":true}`), origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT preferences status = %d, body = %s", rec.Code, rec.Body.String())
	}
	rec = reqWithSession(http.MethodGet, "/v1/me/pulse/preferences", nil, origin)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET preferences status = %d", rec.Code)
	}
	var prefs MyPulsePreferences
	if err := json.Unmarshal(rec.Body.Bytes(), &prefs); err != nil {
		t.Fatalf("decode preferences: %v", err)
	}
	if len(prefs.Modes) != 2 || prefs.Partner == nil || *prefs.Partner != "PulseBeta" {
		t.Errorf("GET preferences = %+v, want [2v2_fixed 1v1] with partner PulseBeta", prefs)
	}
	wantJSON(t, rec.Body.Bytes(), "notify_push", "true")
	rec = reqWithSession(http.MethodDelete, "/v1/me/pulse/preferences", nil, origin)
	if rec.Code != http.StatusNoContent {
		t.Errorf("DELETE preferences status = %d, want 204", rec.Code)
	}
}

func TestGetPulseMatches(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 30, 0, 0, time.UTC)
	code, age := "KALOBE", "III"
	score1, score2 := 180, 160
	r := &fakeRatings{
		pulseMatches: []store.PulseMatchRow{
			{
				MatchID:    11,
				SeasonSlug: "s1-2026",
				Mode:       "1v1",
				GameCode:   &code,
				GameName:   "Pulse 1v1 - NO PACTS",
				State:      "running",
				Age:        &age,
				CreatedAt:  now,
				Players: []store.PulseMatchPlayerRow{
					{Seat: 1, PlayerName: "PulseAlpha", Score: &score1},
					{Seat: 2, PlayerName: "PulseBeta", Score: &score2},
				},
			},
		},
	}
	mux := NewMux(r, nil, nil, nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler), &recordedRequests{}, func() time.Time { return now })
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/pulse/matches?mode=1v1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var got PulseMatchList
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got.Matches) != 1 || got.Matches[0].MatchId != 11 || len(got.Matches[0].Players) != 2 {
		t.Errorf("got = %+v, want 1 match with 2 players", got)
	}
	if got.Total != 1 || got.Page != 1 || got.Pages != 1 {
		t.Errorf("paging = total:%d page:%d pages:%d, want 1/1/1", got.Total, got.Page, got.Pages)
	}
	wantJSON(t, rec.Body.Bytes(), "matches.0.age", `"III"`)
}

func TestGetPulseMatchesForwardsPlayerFilterAndPaging(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 30, 0, 0, time.UTC)
	r := &recordingPulseRatings{}
	mux := NewMux(r, nil, nil, nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler), &recordedRequests{}, func() time.Time { return now })
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/pulse/matches?player=Alice&player=Bob&match_all=true&page=2&limit=20&season=s1-2026&mode=1v1&state=finished&with_video=true&game=7", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if r.got.SeasonSlug != "s1-2026" || r.got.Mode != "1v1" || !r.got.MatchAll || r.got.Page != 2 || r.got.Limit != 20 {
		t.Errorf("got filter = %+v, want season=s1-2026 mode=1v1 matchAll=true page=2 limit=20", r.got)
	}
	if r.got.State != "finished" {
		t.Errorf("got state = %q, want finished", r.got.State)
	}
	if !r.got.WithVideo || r.got.Game != 7 {
		t.Errorf("got with video = %t, game = %d; want true and 7", r.got.WithVideo, r.got.Game)
	}
	if len(r.got.Players) != 2 || r.got.Players[0] != "Alice" || r.got.Players[1] != "Bob" {
		t.Errorf("got players = %v, want [Alice Bob]", r.got.Players)
	}
}

func TestGetPulseMatchesRefusesABadFilter(t *testing.T) {
	for _, query := range []string{"state=lost", "game=0"} {
		t.Run(query, func(t *testing.T) {
			r := &recordingPulseRatings{}
			mux := NewMux(r, nil, nil, nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler), &recordedRequests{}, time.Now)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/pulse/matches?"+query, nil))
			if rec.Code != http.StatusBadRequest || r.got.Limit != 0 {
				t.Errorf("status = %d, filter read = %+v; want 400 and no read", rec.Code, r.got)
			}
		})
	}
}

func TestGetPulseMatchesSaysHowManyVideosShowAMatch(t *testing.T) {
	if got := toPulseMatch(store.PulseMatchRow{Videos: 2}).Videos; got != 2 {
		t.Errorf("videos = %d, want 2", got)
	}
}

type recordingPulseRatings struct {
	fakeRatings
	got store.PulseMatchFilter
}

func (r *recordingPulseRatings) PulseMatchesPage(_ context.Context, filter store.PulseMatchFilter, _ time.Time) (store.PulseMatchPage, error) {
	r.got = filter
	return store.PulseMatchPage{Matches: nil, Total: 41, Page: filter.Page, Pages: 3}, nil
}

func TestGetPulseSeasonsAndLeaderboard(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 30, 0, 0, time.UTC)
	sealedNow, rawSealedNow := 1434.5, 1732.0
	r := &fakeRatings{
		pulsePlayers: []string{"PulseAlpha", "PulseBeta"},
		pulseSeasons: []store.PulseSeasonRow{
			{Slug: "s1-2026", Name: "Season 1", StartsAt: now, EndsAt: now.Add(90 * 24 * time.Hour), Speed: "superBlitz", CardSet: "mix", Rules: "digital", Seating2v2: "random", SealLeadDays: 2},
		},
		pulseLeaderboard: store.PulseLeaderboard{
			SeasonSlug: "s1-2026",
			SeasonName: "Season 1",
			Mode:       "2v2",
			Individual: []pulse.StandingRow{
				{Rank: 1, Name: "PulseAlpha", RangeSealedNow: &sealedNow, RawRangeSealedNow: &rawSealedNow},
				{Rank: 2, Name: "PulseGamma"},
			},
			Pairs: []pulse.PairStandingRow{
				{Rank: 1, PlayerA: "PulseAlpha", PlayerB: "PulseBeta"},
			},
			Countries: map[string]string{
				"PulseAlpha": "DE",
				"PulseBeta":  "PL",
			},
		},
	}
	mux := NewMux(r, nil, nil, nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler), &recordedRequests{}, func() time.Time { return now })

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/pulse/seasons", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/pulse/seasons status = %d, want 200", rec.Code)
	}
	var seasonList PulseSeasonList
	if err := json.Unmarshal(rec.Body.Bytes(), &seasonList); err != nil {
		t.Fatalf("unmarshal seasons: %v", err)
	}
	wantJSON(t, rec.Body.Bytes(), "players", `["PulseAlpha","PulseBeta"]`)
	if len(seasonList.Seasons) != 1 || seasonList.Seasons[0].SealLeadDays != 2 {
		t.Errorf("seasons = %+v, want one season with seal_lead_days=2", seasonList.Seasons)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/pulse/leaderboard?season=s1-2026&mode=2v2", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/pulse/leaderboard status = %d, want 200", rec.Code)
	}
	var got struct {
		Entries []struct {
			Player            string   `json:"player"`
			Country           *string  `json:"country"`
			RangeSealedNow    *float64 `json:"range_sealed_now"`
			RawRangeSealedNow *float64 `json:"raw_range_sealed_now"`
		} `json:"entries"`
		Pairs []struct {
			PlayerACountry *string `json:"player_a_country"`
			PlayerBCountry *string `json:"player_b_country"`
		} `json:"pairs"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal leaderboard: %v", err)
	}
	if len(got.Entries) != 2 || got.Entries[0].Country == nil || *got.Entries[0].Country != "DE" || got.Entries[1].Country != nil {
		t.Errorf("entries countries = %+v, want [DE, nil]", got.Entries)
	}
	if got.Entries[0].RangeSealedNow == nil || *got.Entries[0].RangeSealedNow != 1434.5 ||
		got.Entries[0].RawRangeSealedNow == nil || *got.Entries[0].RawRangeSealedNow != 1732.0 {
		t.Errorf("entry[0] sealed now = (%v, %v), want (1434.5, 1732.0)", got.Entries[0].RangeSealedNow, got.Entries[0].RawRangeSealedNow)
	}
	if got.Entries[1].RangeSealedNow != nil || got.Entries[1].RawRangeSealedNow != nil {
		t.Errorf("entry[1] sealed now = (%v, %v), want (nil, nil)", got.Entries[1].RangeSealedNow, got.Entries[1].RawRangeSealedNow)
	}
	if len(got.Pairs) != 1 || got.Pairs[0].PlayerACountry == nil || *got.Pairs[0].PlayerACountry != "DE" || got.Pairs[0].PlayerBCountry == nil || *got.Pairs[0].PlayerBCountry != "PL" {
		t.Errorf("pairs countries = %+v, want [DE, PL]", got.Pairs)
	}
}

func TestPulsePushRoutesRefuseWhatIsNoSubscription(t *testing.T) {
	tests := []struct {
		name, method, path, body string
		want                     int
	}{
		{"a subscription at a browser's push service", http.MethodPut, "/v1/me/push", `{"endpoint":"https://fcm.googleapis.com/fcm/send/abc","p256dh":"key","auth":"auth"}`, http.StatusNoContent},
		{"an endpoint that is no push service", http.MethodPut, "/v1/me/push", `{"endpoint":"https://internal.example/hook","p256dh":"key","auth":"auth"}`, http.StatusBadRequest},
		{"an endpoint that is not https", http.MethodPut, "/v1/me/push", `{"endpoint":"http://fcm.googleapis.com/fcm/send/abc","p256dh":"key","auth":"auth"}`, http.StatusBadRequest},
		{"removing a named endpoint", http.MethodDelete, "/v1/me/push?endpoint=https%3A%2F%2Ffcm.googleapis.com%2Ffcm%2Fsend%2Fabc", "", http.StatusNoContent},
		{"removing with no endpoint named", http.MethodDelete, "/v1/me/push", "", http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeSignIns()
			rec := playerDo(t, f, tt.method, tt.path, siteOrigin, tt.body, sessionFor(f, "token", store.Account{ID: 7}))
			if rec.Code != tt.want {
				t.Errorf("%s %s = %d %s, want %d", tt.method, tt.path, rec.Code, rec.Body, tt.want)
			}
			if tt.want == http.StatusBadRequest && f.pulsePushCalls != 0 {
				t.Errorf("the store was asked %d times, want a refused request never to reach it", f.pulsePushCalls)
			}
		})
	}
}

func TestPulseWritesRefuseWhatIsLongerThanTheSpecAllows(t *testing.T) {
	long := func(n int) string { return strings.Repeat("x", n) }
	names := func(n int) string {
		return `["` + strings.Join(slices.Repeat([]string{"Ann Example"}, n), `","`) + `"]`
	}
	player := []struct{ name, method, path, body string }{
		{"queue: a partner's name", http.MethodPut, "/v1/me/pulse/queue", `{"modes":["2v2_fixed"],"partners":["` + long(101) + `"]}`},
		{"queue: more partners than six", http.MethodPut, "/v1/me/pulse/queue", `{"modes":["2v2_fixed"],"partners":` + names(7) + `}`},
		{"queue: more modes than there are", http.MethodPut, "/v1/me/pulse/queue", `{"modes":["1v1","3p","4p","2v2_fixed","2v2_random","1v1"]}`},
		{"preferences: a partner's name", http.MethodPut, "/v1/me/pulse/preferences", `{"modes":["2v2_fixed"],"partners":["` + long(101) + `"]}`},
		{"preferences: more partners than six", http.MethodPut, "/v1/me/pulse/preferences", `{"modes":["2v2_fixed"],"partners":` + names(7) + `}`},
		{"a team name", http.MethodPost, "/v1/me/pulse/teams/propose-name", `{"partner":"Ben Example","name":"` + long(33) + `"}`},
		{"a team name's partner", http.MethodPost, "/v1/me/pulse/teams/propose-name", `{"partner":"` + long(101) + `","name":"Golden Knights"}`},
		{"an answer's partner", http.MethodPost, "/v1/me/pulse/teams/respond-name", `{"partner":"` + long(101) + `","accept":true}`},
		{"a pact report's note", http.MethodPost, "/v1/me/pulse/matches/7/pact-report", `{"note":"` + long(1001) + `"}`},
		{"a pact report's accused", http.MethodPost, "/v1/me/pulse/matches/7/pact-report", `{"accused":"` + long(101) + `"}`},
	}
	for _, tt := range player {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeSignIns()
			if rec := playerDo(t, f, tt.method, tt.path, siteOrigin, tt.body, sessionFor(f, "token", store.Account{ID: 7, Provider: "cge"})); rec.Code != http.StatusBadRequest {
				t.Errorf("%s %s = %d %s, want 400", tt.method, tt.path, rec.Code, rec.Body)
			}
		})
	}
	admin := []struct{ name, method, path, body string }{
		{"a season's slug", http.MethodPost, "/v1/admin/pulse/seasons", `{"slug":"` + long(65) + `","name":"Season 1","starts_at":"2027-01-01T00:00:00Z","ends_at":"2027-04-01T00:00:00Z"}`},
		{"a season's name", http.MethodPost, "/v1/admin/pulse/seasons", `{"slug":"s1","name":"` + long(101) + `","starts_at":"2027-01-01T00:00:00Z","ends_at":"2027-04-01T00:00:00Z"}`},
		{"a season's new name", http.MethodPatch, "/v1/admin/pulse/seasons/s1", `{"name":"` + long(101) + `"}`},
		{"a ruling's note", http.MethodPost, "/v1/admin/pulse/reports/7/resolve", `{"decision":"dismissed","note":"` + long(1001) + `"}`},
		{"a ruling's forfeit player", http.MethodPost, "/v1/admin/pulse/reports/7/resolve", `{"decision":"upheld","forfeit_player":"` + long(101) + `"}`},
		{"a team reset's player", http.MethodPost, "/v1/admin/pulse/teams/reset-name", `{"player_a":"` + long(101) + `","player_b":"Ben Example"}`},
	}
	for _, tt := range admin {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeAdmins{}
			if rec := adminDo(t, f, tt.method, tt.path, adminOrigin, tt.body); rec.Code != http.StatusBadRequest || len(f.audits) != 0 {
				t.Errorf("%s %s = %d %s, audits %q; want 400 and nothing done", tt.method, tt.path, rec.Code, rec.Body, f.audits)
			}
		})
	}
}

func TestJoiningTheQueueIsRefusedWherePulseMakesNoGames(t *testing.T) {
	f := newFakeSignIns()
	f.pulseOff = true
	rec := playerDo(t, f, http.MethodPut, "/v1/me/pulse/queue", siteOrigin, `{"modes":["1v1"]}`, sessionFor(f, "token", store.Account{ID: 7, Provider: "cge"}))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("PUT /v1/me/pulse/queue = %d %s, want 503", rec.Code, rec.Body)
	}
}

func TestMyPulseQueueCarriesMySeatsAndNewestMatch(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 28, 0, 0, time.UTC)
	age := "II"
	blockReason := "expansion_missing"
	tests := []struct {
		name      string
		seats     []store.PulseSeat
		wantMatch string
		wantSeat  string
	}{
		{"a member seated in a running game", []store.PulseSeat{{MatchID: 41, Seat: 3}, {MatchID: 40, Seat: 1}}, "41", `[{"match_id":41,"seat":3},{"match_id":40,"seat":1}]`},
		{"a member who has played no game", nil, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			signIns := newFakeSignIns()
			signIns.sessions[string(hashToken("live-session"))] = store.Account{ID: 1, Provider: "cge", Username: "pulse_player", Member: &store.LinkedMember{Name: "PulseAlpha"}}
			signIns.pulseQueue = store.PulseMyQueue{CGELogin: "PulseAlpha", SlotStartsAt: now.Add(2 * time.Minute), CGEBlockReason: &blockReason}
			signIns.pulseSeats = tt.seats
			ratings := &fakeRatings{pulseMatches: []store.PulseMatchRow{{MatchID: 41, Mode: "2v2", State: "running", Age: &age, CreatedAt: now}}}
			mux := NewMux(ratings, nil, signIns, nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler), &recordedRequests{}, func() time.Time { return now })
			req := httptest.NewRequest(http.MethodGet, "/v1/me/pulse", nil)
			req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "live-session"})
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body)
			}
			wantJSON(t, rec.Body.Bytes(), "cge_block_reason", `"expansion_missing"`)
			if tt.wantMatch == "" {
				if strings.Contains(rec.Body.String(), "latest_match") || strings.Contains(rec.Body.String(), "my_seats") {
					t.Errorf("body = %s, want no latest_match or my_seats", rec.Body)
				}
				return
			}
			wantJSON(t, rec.Body.Bytes(), "latest_match.match_id", tt.wantMatch)
			wantJSON(t, rec.Body.Bytes(), "latest_match.age", `"II"`)
			wantJSON(t, rec.Body.Bytes(), "my_seats", tt.wantSeat)
		})
	}
}

func TestPulseLaunchFailureSerializationAndQueueBlock(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 28, 0, 0, time.UTC)
	code := "expansion_missing"
	t.Run("GET /v1/pulse/matches includes failure_code", func(t *testing.T) {
		ratings := &fakeRatings{pulseMatches: []store.PulseMatchRow{{MatchID: 7, SeasonSlug: "s1", Mode: "1v1", State: "failed", FailureCode: &code, CreatedAt: now}}}
		mux := NewMux(ratings, nil, newFakeSignIns(), nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler), &recordedRequests{}, func() time.Time { return now })
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/pulse/matches", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body)
		}
		wantJSON(t, rec.Body.Bytes(), "matches.0.failure_code", `"expansion_missing"`)
	})
	t.Run("PUT /v1/me/pulse/queue returns 403 when CGE blocked", func(t *testing.T) {
		signIns := newFakeSignIns()
		signIns.sessions[string(hashToken("live-session"))] = store.Account{ID: 1, Provider: "cge", Username: "pulse_player", Member: &store.LinkedMember{Name: "PulseAlpha"}}
		signIns.pulseErr = store.PulseCGEBlockedError{Reason: "expansion_missing"}
		mux := NewMux(&fakeRatings{}, nil, signIns, nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler), &recordedRequests{}, func() time.Time { return now })
		req := httptest.NewRequest(http.MethodPut, "/v1/me/pulse/queue", strings.NewReader(`{"modes":["1v1"]}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", signIns.SiteOrigin())
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "live-session"})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403: %s", rec.Code, rec.Body)
		}
		var got struct {
			Error string `json:"error"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode body %s: %v", rec.Body, err)
		}
		if !strings.Contains(got.Error, "New Leaders & Wonders") {
			t.Errorf("error = %q, want expansion reason", got.Error)
		}
	})
}

func TestPostMyPushTest(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 28, 0, 0, time.UTC)
	device := `{"endpoint":"https://fcm.googleapis.com/fcm/send/abc"}`
	tests := []struct {
		name string
		body string
		err  error
		want int
	}{
		{"a test to the member's own device", device, nil, http.StatusNoContent},
		{"no device named", `{"endpoint":""}`, nil, http.StatusBadRequest},
		{"a device that is not the member's", device, store.ErrPushNotYours, http.StatusNotFound},
		{"a second test within the cooldown", device, store.ErrPushTestCooldown, http.StatusTooManyRequests},
		{"push not set up here", device, store.ErrPushOff, http.StatusServiceUnavailable},
		{"signed out", device, store.ErrNoSession, http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			signIns := newFakeSignIns()
			signIns.sessions[string(hashToken("live-session"))] = store.Account{ID: 1, Provider: "cge", Username: "pulse_player", Member: &store.LinkedMember{Name: "PulseAlpha"}}
			signIns.pushTestErr = tt.err
			mux := NewMux(&fakeRatings{}, nil, signIns, nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler), &recordedRequests{}, func() time.Time { return now })
			req := httptest.NewRequest(http.MethodPost, "/v1/me/push/test", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Origin", signIns.SiteOrigin())
			req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "live-session"})
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d: %s", rec.Code, tt.want, rec.Body)
			}
		})
	}
}

func (f *fakeSignIns) SendTestPush(_ context.Context, _ []byte, _ string, _ time.Time) error {
	return f.pushTestErr
}

func TestGetMyPulseDiscord(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 28, 0, 0, time.UTC)
	tests := []struct {
		name       string
		status     store.DiscordStatus
		err        error
		wantStatus int
		wantState  string
		wantServer string
	}{
		{"a member", store.DiscordStatus{State: "member", Server: "Invented Server"}, nil, http.StatusOK, `"member"`, `"Invented Server"`},
		{"Discord not answering", store.DiscordStatus{State: "unavailable"}, nil, http.StatusOK, `"unavailable"`, ""},
		{"signed out", store.DiscordStatus{}, store.ErrNoSession, http.StatusUnauthorized, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			signIns := newFakeSignIns()
			signIns.sessions[string(hashToken("live-session"))] = store.Account{ID: 1, Provider: "discord", Username: "pulse_player"}
			signIns.discordStatus, signIns.discordStatusErr = tt.status, tt.err
			mux := NewMux(&fakeRatings{}, nil, signIns, nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler), &recordedRequests{}, func() time.Time { return now })
			req := httptest.NewRequest(http.MethodGet, "/v1/me/pulse/discord", nil)
			req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "live-session"})
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tt.wantStatus, rec.Body)
			}
			if tt.wantState != "" {
				wantJSON(t, rec.Body.Bytes(), "state", tt.wantState)
			}
			if tt.wantServer != "" {
				wantJSON(t, rec.Body.Bytes(), "server", tt.wantServer)
			}
		})
	}
}

func (f *fakeSignIns) PulseDiscordStatus(_ context.Context, _ []byte, _ time.Time) (store.DiscordStatus, error) {
	return f.discordStatus, f.discordStatusErr
}

func TestPulsePlayerAchievementsAndSeen(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	earned := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	seen := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	ratings := &fakeRatings{
		pulseAchievements: []pulse.Achievement{{
			Code:       pulse.AchSeasonGold,
			Category:   pulse.CatSeasonResult,
			SeasonSlug: "christmas-2026",
			SeasonName: "Christmas Season",
			Mode:       "1v1",
			Rank:       1,
			FieldSize:  8,
			EarnedAt:   earned,
		}},
	}
	signIns := newFakeSignIns()
	signIns.sessions[string(hashToken("live-session"))] = store.Account{
		ID:                      3,
		Provider:                "discord",
		Username:                "ach_player",
		Member:                  &store.LinkedMember{Name: "AchPlayer", Player: "AchPlayer"},
		PulseAchievementsSeenAt: &seen,
	}
	mux := NewMux(ratings, nil, signIns, nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler), &recordedRequests{}, func() time.Time { return now })

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/pulse/players/AchPlayer/achievements", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET achievements = %d %s, want 200", rec.Code, rec.Body)
	}
	var body PulsePlayerAchievements
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode achievements: %v", err)
	}
	if len(body.Achievements) != 1 || body.Achievements[0].Code != SeasonGold {
		t.Fatalf("achievements = %+v, want 1 season_gold", body.Achievements)
	}

	meRec := httptest.NewRecorder()
	meReq := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
	meReq.AddCookie(&http.Cookie{Name: sessionCookie, Value: "live-session"})
	mux.ServeHTTP(meRec, meReq)
	if meRec.Code != http.StatusOK {
		t.Fatalf("GET /v1/me = %d %s, want 200", meRec.Code, meRec.Body)
	}
	wantJSON(t, meRec.Body.Bytes(), "unseen_pulse_achievements", "1")

	unauth := httptest.NewRecorder()
	badReq := httptest.NewRequest(http.MethodPost, "/v1/me/pulse/achievements-seen", nil)
	badReq.Header.Set("Origin", siteOrigin)
	mux.ServeHTTP(unauth, badReq)
	if unauth.Code != http.StatusUnauthorized {
		t.Fatalf("POST achievements-seen signed out = %d, want 401", unauth.Code)
	}

	badOrigin := httptest.NewRecorder()
	oReq := httptest.NewRequest(http.MethodPost, "/v1/me/pulse/achievements-seen", nil)
	oReq.Header.Set("Origin", "https://evil.example")
	oReq.AddCookie(&http.Cookie{Name: sessionCookie, Value: "live-session"})
	mux.ServeHTTP(badOrigin, oReq)
	if badOrigin.Code != http.StatusForbidden {
		t.Fatalf("POST achievements-seen wrong origin = %d, want 403", badOrigin.Code)
	}

	okRec := httptest.NewRecorder()
	okReq := httptest.NewRequest(http.MethodPost, "/v1/me/pulse/achievements-seen", nil)
	okReq.Header.Set("Origin", siteOrigin)
	okReq.AddCookie(&http.Cookie{Name: sessionCookie, Value: "live-session"})
	mux.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusNoContent {
		t.Fatalf("POST achievements-seen = %d %s, want 204", okRec.Code, okRec.Body)
	}
	if !slices.Contains(signIns.notes, "pulse_ach_seen:3") {
		t.Fatalf("notes = %v, want pulse_ach_seen:3", signIns.notes)
	}
}

func TestPulseSeasonAchievements(t *testing.T) {
	now := time.Date(2027, 1, 1, 13, 0, 0, 0, time.UTC)
	ratings := &fakeRatings{
		pulseSeasonAwards: map[string]store.PulseSeasonAwards{
			"christmas-season": {
				SeasonSlug:     "christmas-season",
				SeasonName:     "Christmas Season",
				PendingMatches: false,
				Awards: []store.PulseSeasonAward{{
					Player: "AchPlayer",
					Achievement: pulse.Achievement{
						Code:       pulse.AchSeasonGold,
						Category:   pulse.CatSeasonResult,
						SeasonSlug: "christmas-season",
						SeasonName: "Christmas Season",
						Mode:       "1v1",
						Rank:       1,
						FieldSize:  8,
						EarnedAt:   now,
					},
				}},
			},
		},
	}
	mux := NewMux(ratings, nil, newFakeSignIns(), nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler), &recordedRequests{}, func() time.Time { return now })

	missing := httptest.NewRecorder()
	mux.ServeHTTP(missing, httptest.NewRequest(http.MethodGet, "/v1/pulse/seasons/unknown/achievements", nil))
	if missing.Code != http.StatusNotFound {
		t.Fatalf("GET unknown season achievements = %d, want 404", missing.Code)
	}

	ok := httptest.NewRecorder()
	mux.ServeHTTP(ok, httptest.NewRequest(http.MethodGet, "/v1/pulse/seasons/christmas-season/achievements", nil))
	if ok.Code != http.StatusOK {
		t.Fatalf("GET season achievements = %d %s, want 200", ok.Code, ok.Body)
	}
	var body PulseSeasonAchievements
	if err := json.Unmarshal(ok.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode season achievements: %v", err)
	}
	if len(body.Awards) != 1 || body.Awards[0].Player != "AchPlayer" || body.Awards[0].Code != SeasonGold {
		t.Fatalf("season awards = %+v, want 1 season_gold for AchPlayer", body.Awards)
	}
}
