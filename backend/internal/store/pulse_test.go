//go:build integration

package store

import (
	"context"
	"errors"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/pressly/goose/v3"

	"ttacommunity/backend/internal/cge"
)

func TestPulseEndToEndQueueReadyLaunchAndPoll(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()

	// Verify migrations 121..126 cleanly migrate down and back up.
	if err := withRatingsMigrations(pool, func(p *goose.Provider) error {
		_, err := p.DownTo(ctx, 120)
		return err
	}); err != nil {
		t.Fatalf("DownTo(120): %v", err)
	}
	if err := withRatingsMigrations(pool, func(p *goose.Provider) error {
		_, err := p.Up(ctx)
		return err
	}); err != nil {
		t.Fatalf("Up: %v", err)
	}

	// Create an active Pulse season.
	if _, err := pool.Exec(ctx, `
		INSERT INTO pulse_seasons (slug, name, starts_at, ends_at)
		VALUES ('s1-2026', 'Season 1', '2026-12-01T00:00:00Z', '2027-03-01T00:00:00Z')`,
	); err != nil {
		t.Fatalf("insert season: %v", err)
	}

	reader := NewRatingsReader(asReader(t, pool))
	players := NewPlayerStore(asPlayerLogin(t, pool))
	admins := NewAdminStore(asAdminLogin(t, pool))

	atOpen := time.Date(2026, 12, 10, 12, 10, 0, 0, time.UTC)
	atReady := time.Date(2026, 12, 10, 12, 28, 0, 0, time.UTC)
	atLaunch := time.Date(2026, 12, 10, 12, 29, 35, 0, time.UTC)

	// Sign in and link two players with invented Discord IDs.
	tokA := tokenHash("pulse-tok-a")
	tokB := tokenHash("pulse-tok-b")
	if _, err := players.SignIn(ctx, discordID("100000000000000101", "pulse_a", "PulseA"), tokA, atOpen); err != nil {
		t.Fatalf("SignIn A: %v", err)
	}
	if _, err := players.SignIn(ctx, discordID("100000000000000102", "pulse_b", "PulseB"), tokB, atOpen); err != nil {
		t.Fatalf("SignIn B: %v", err)
	}
	for _, pair := range []struct {
		discordID string
		name      string
	}{
		{"100000000000000101", "PulseAlpha"},
		{"100000000000000102", "PulseBeta"},
	} {
		if _, err := pool.Exec(ctx, `
			WITH m AS (
				INSERT INTO members (tta_name) VALUES ($2) RETURNING member_id
			)
			UPDATE accounts a SET member_id = m.member_id, linked_at = now(), linked_how = 'approved'
			FROM logins l, m
			WHERE l.account_id = a.account_id AND l.subject = $1`, pair.discordID, pair.name,
		); err != nil {
			t.Fatalf("link %s: %v", pair.name, err)
		}
	}

	// Both players join the 12:30 slot.
	if err := players.JoinPulseQueue(ctx, tokA, []string{"1v1"}, []string{"3p"}, nil, false, atOpen); err != nil {
		t.Fatalf("JoinPulseQueue A: %v", err)
	}
	if err := players.JoinPulseQueue(ctx, tokB, []string{"1v1"}, nil, nil, false, atOpen); err != nil {
		t.Fatalf("JoinPulseQueue B: %v", err)
	}

	// Public state reflects 2 queued, 0 ready.
	pub, ok, err := reader.PulseState(ctx, atOpen)
	if err != nil || !ok {
		t.Fatalf("PulseState = (%+v, %v, %v), want ok", pub, ok, err)
	}
	if pub.QueuedTotal != 2 || pub.ReadyTotal != 0 || pub.Count1v1 != 2 || pub.Phase != "open" {
		t.Errorf("PulseState = %+v, want queued=2 ready=0 count1v1=2 phase=open", pub)
	}

	// Ready-check fails before the 2-minute window opens.
	if err := players.MarkPulseReady(ctx, tokA, atOpen); !errors.Is(err, ErrPulseNotReadyWindow) {
		t.Errorf("MarkPulseReady early err = %v, want ErrPulseNotReadyWindow", err)
	}

	// Both ready up during the ready-check window.
	if err := players.MarkPulseReady(ctx, tokA, atReady); err != nil {
		t.Fatalf("MarkPulseReady A: %v", err)
	}
	if err := players.MarkPulseReady(ctx, tokB, atReady); err != nil {
		t.Fatalf("MarkPulseReady B: %v", err)
	}

	myA, err := players.MyPulseQueue(ctx, tokA, atReady)
	if err != nil || !myA.Queued || myA.ReadyAt == nil {
		t.Fatalf("MyPulseQueue A = (%+v, %v), want queued and ready", myA, err)
	}

	// Launch due slots with mock CGE client.
	mockCGE := cge.NewMockClient(func() time.Time { return atLaunch })
	launched, err := admins.LaunchDuePulseSlots(ctx, mockCGE, atLaunch, rand.New(rand.NewPCG(1, 2)))
	if err != nil {
		t.Fatalf("LaunchDuePulseSlots: %v", err)
	}
	if launched != 1 {
		t.Fatalf("launched = %d, want 1", launched)
	}

	var code string
	if err := pool.QueryRow(ctx, `SELECT cge_game_code FROM pulse_matches`).Scan(&code); err != nil {
		t.Fatalf("read pulse_matches code: %v", err)
	}
	if code == "" {
		t.Fatalf("cge_game_code is empty")
	}

	// Simulate CGE game finishing and poll results.
	s1, s2 := 195, 162
	st1, st2 := 1, 2
	r1, r2 := "finished", "finished"
	if err := mockCGE.FinishGame(code, []cge.ManagedGamePlayer{
		{Seat: 1, Player: cge.Player{Login: "PulseAlpha"}, Result: &r1, Standing: &st1, Score: &s1},
		{Seat: 2, Player: cge.Player{Login: "PulseBeta"}, Result: &r2, Standing: &st2, Score: &s2},
	}); err != nil {
		t.Fatalf("FinishGame: %v", err)
	}

	updated, err := admins.PollPulseMatches(ctx, mockCGE, atLaunch.Add(25*time.Minute))
	if err != nil {
		t.Fatalf("PollPulseMatches: %v", err)
	}
	if updated != 1 {
		t.Errorf("updated = %d, want 1", updated)
	}

	var state string
	if err := pool.QueryRow(ctx, `SELECT state FROM pulse_matches WHERE cge_game_code = $1`, code).Scan(&state); err != nil {
		t.Fatalf("read finished state: %v", err)
	}
	if state != "finished" {
		t.Errorf("match state = %q, want finished", state)
	}

	// Public PulseMatches returns the finished match with both seated players.
	matches, err := reader.PulseMatches(ctx, "s1-2026", "1v1", 20)
	if err != nil {
		t.Fatalf("PulseMatches: %v", err)
	}
	if len(matches) != 1 || len(matches[0].Players) != 2 {
		t.Fatalf("PulseMatches = %+v, want 1 match with 2 players", matches)
	}
	matchID := matches[0].MatchID

	// Participant A reports a pact violation by B; duplicate open report is refused.
	reportID, err := players.ReportPulsePact(ctx, tokA, matchID, "PulseBeta", "Accepted pact in Age II", atLaunch.Add(30*time.Minute))
	if err != nil {
		t.Fatalf("ReportPulsePact: %v", err)
	}
	if _, err := players.ReportPulsePact(ctx, tokA, matchID, "PulseBeta", "dup", atLaunch.Add(31*time.Minute)); !errors.Is(err, ErrPulseAlreadyReported) {
		t.Errorf("duplicate ReportPulsePact err = %v, want ErrPulseAlreadyReported", err)
	}

	// Admin lists open reports and upholds the forfeit ruling without erasing raw scores.
	reports, err := admins.PulsePactReports(ctx, "open")
	if err != nil {
		t.Fatalf("PulsePactReports: %v", err)
	}
	if len(reports) != 1 || reports[0].ReportID != reportID {
		t.Fatalf("PulsePactReports = %+v, want report %d", reports, reportID)
	}
	if err := admins.ResolvePulsePactReport(ctx, reportID, "upheld", "PulseBeta", nil, "Confirmed in replay", atLaunch.Add(40*time.Minute)); err != nil {
		t.Fatalf("ResolvePulsePactReport: %v", err)
	}

	after, err := reader.PulseMatches(ctx, "s1-2026", "", 20)
	if err != nil {
		t.Fatalf("PulseMatches after ruling: %v", err)
	}
	if after[0].RulingForfeitPlayer == nil || *after[0].RulingForfeitPlayer != "PulseBeta" || after[0].RuledAt == nil {
		t.Errorf("ruling not reflected on match: %+v", after[0])
	}

	// Seasons list and seasonal leaderboard reflect the finished match + pact ruling.
	seasons, err := reader.PulseSeasons(ctx)
	if err != nil || len(seasons) != 1 || seasons[0].Slug != "s1-2026" {
		t.Fatalf("PulseSeasons = (%+v, %v), want [s1-2026]", seasons, err)
	}
	board, err := reader.PulseLeaderboard(ctx, "s1-2026", "1v1", atLaunch.Add(time.Hour))
	if err != nil {
		t.Fatalf("PulseLeaderboard: %v", err)
	}
	if len(board.Individual) != 2 || board.Individual[0].Name != "PulseAlpha" || board.Individual[0].Wins != 1 {
		t.Errorf("PulseLeaderboard = %+v, want PulseAlpha #1 with 1 win", board.Individual)
	}

	// Player A saves, reads and clears default Pulse preferences (Preferred + Fallback + auto_requeue + notify_discord).
	if err := players.SavePulsePreferences(ctx, tokA, []string{"2v2_fixed", "1v1"}, []string{"4p"}, []string{"PulseBeta"}, true, true, atOpen); err != nil {
		t.Fatalf("SavePulsePreferences: %v", err)
	}
	prefs, err := players.MyPulsePreferences(ctx, tokA, atOpen)
	if err != nil || len(prefs.Modes) != 2 || len(prefs.FallbackModes) != 1 || !prefs.AutoRequeue || !prefs.NotifyDiscord || prefs.PartnerName == nil || *prefs.PartnerName != "PulseBeta" || len(prefs.PartnerNames) != 1 {
		t.Fatalf("MyPulsePreferences = (%+v, %v), want [2v2_fixed 1v1] fallback [4p] autoRequeue=true notifyDiscord=true with partner PulseBeta", prefs, err)
	}
	if err := players.ClearPulsePreferences(ctx, tokA, atOpen); err != nil {
		t.Fatalf("ClearPulsePreferences: %v", err)
	}
	prefs, err = players.MyPulsePreferences(ctx, tokA, atOpen)
	if err != nil || len(prefs.Modes) != 0 {
		t.Errorf("MyPulsePreferences after clear = (%+v, %v), want empty", prefs, err)
	}

	// Manual mode: launch next slot with games=nil -> Seat 1 assigned as creator, participant reports result.
	atNextOpen := time.Date(2026, 12, 10, 12, 40, 0, 0, time.UTC)
	atNextReady := time.Date(2026, 12, 10, 12, 58, 0, 0, time.UTC)
	atNextLaunch := time.Date(2026, 12, 10, 12, 59, 35, 0, time.UTC)
	if err := players.JoinPulseQueue(ctx, tokA, []string{"1v1"}, nil, nil, false, atNextOpen); err != nil {
		t.Fatalf("JoinPulseQueue next A: %v", err)
	}
	if err := players.JoinPulseQueue(ctx, tokB, []string{"1v1"}, nil, nil, false, atNextOpen); err != nil {
		t.Fatalf("JoinPulseQueue next B: %v", err)
	}
	if err := players.MarkPulseReady(ctx, tokA, atNextReady); err != nil {
		t.Fatalf("MarkPulseReady next A: %v", err)
	}
	if err := players.MarkPulseReady(ctx, tokB, atNextReady); err != nil {
		t.Fatalf("MarkPulseReady next B: %v", err)
	}
	launchedManual, err := admins.LaunchDuePulseSlots(ctx, nil, atNextLaunch, rand.New(rand.NewPCG(9, 10)))
	if err != nil || launchedManual != 1 {
		t.Fatalf("LaunchDuePulseSlots manual = (%d, %v), want (1, nil)", launchedManual, err)
	}
	allMatches, err := reader.PulseMatches(ctx, "s1-2026", "1v1", 10)
	if err != nil || len(allMatches) != 2 {
		t.Fatalf("PulseMatches = (%d, %v), want 2", len(allMatches), err)
	}
	manualMatch := allMatches[0]
	if !manualMatch.Manual || manualMatch.CreatorName == nil || *manualMatch.CreatorName != manualMatch.Players[0].PlayerName {
		t.Fatalf("manualMatch = %+v, want manual=true with Seat 1 as creator", manualMatch)
	}
	sc1, sc2 := 210, 175
	if err := players.ReportPulseManualResult(ctx, tokA, manualMatch.MatchID, "MANU99", []ManualSeatResult{
		{Seat: 1, Result: "finished", Score: &sc1},
		{Seat: 2, Result: "finished", Score: &sc2},
	}, atNextLaunch.Add(20*time.Minute)); err != nil {
		t.Fatalf("ReportPulseManualResult: %v", err)
	}
	if err := players.ReportPulseManualResult(ctx, tokB, manualMatch.MatchID, "MANU99", []ManualSeatResult{
		{Seat: 1, Result: "finished", Score: &sc1},
		{Seat: 2, Result: "finished", Score: &sc2},
	}, atNextLaunch.Add(21*time.Minute)); !errors.Is(err, ErrPulseAlreadyFinished) {
		t.Errorf("second ReportPulseManualResult err = %v, want ErrPulseAlreadyFinished", err)
	}

	// Final 2-week entry cutoff: Season 1 ends 2027-03-01, so on 2027-02-20 a newcomer
	// with 0 finished games is refused (ErrPulseSeasonClosing), while PulseAlpha (who already
	// finished a game in Season 1) may still join.
	atClosing := time.Date(2027, 2, 20, 12, 10, 0, 0, time.UTC)
	if _, err := pool.Exec(ctx, `INSERT INTO players (name) VALUES ('PulseGamma')`); err != nil {
		t.Fatalf("insert PulseGamma: %v", err)
	}
	tokC := tokenHash("pulse-tok-c")
	if _, err := players.SignIn(ctx, discordID("100000000000000103", "pulse_c", "PulseC"), tokC, atClosing); err != nil {
		t.Fatalf("SignIn C: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		WITH m AS (INSERT INTO members (tta_name) VALUES ('PulseGamma') RETURNING member_id)
		UPDATE accounts a SET member_id = m.member_id, linked_at = now(), linked_how = 'approved'
		FROM logins l, m WHERE l.account_id = a.account_id AND l.subject = '100000000000000103'`); err != nil {
		t.Fatalf("link PulseGamma: %v", err)
	}
	if err := players.JoinPulseQueue(ctx, tokC, []string{"1v1"}, nil, nil, false, atClosing); !errors.Is(err, ErrPulseSeasonClosing) {
		t.Errorf("newcomer JoinPulseQueue during final 2 weeks err = %v, want ErrPulseSeasonClosing", err)
	}
	tokA2 := tokenHash("pulse-tok-a-closing")
	if _, err := players.SignIn(ctx, discordID("100000000000000101", "pulse_a", "PulseA"), tokA2, atClosing); err != nil {
		t.Fatalf("SignIn A at closing: %v", err)
	}
	if err := players.JoinPulseQueue(ctx, tokA2, []string{"1v1"}, nil, nil, false, atClosing); err != nil {
		t.Errorf("established player JoinPulseQueue during final 2 weeks err = %v, want nil", err)
	}

	// Persistent 2v2 team: mutual rename proposal, self-approval blocked, partner accept, and admin reset + lock.
	tokB2 := tokenHash("pulse-tok-b-closing")
	if _, err := players.SignIn(ctx, discordID("100000000000000102", "pulse_b", "PulseB"), tokB2, atClosing); err != nil {
		t.Fatalf("SignIn B at closing: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO pulse_teams (player_a_id, player_b_id, name, created_at, updated_at)
		SELECT least(pa.player_id, pb.player_id), greatest(pa.player_id, pb.player_id), 'Golden Bronze Knights', $1, $1
		FROM players pa, players pb
		WHERE pa.name = 'PulseAlpha' AND pb.name = 'PulseBeta'`, atClosing); err != nil {
		t.Fatalf("seed pulse_teams: %v", err)
	}
	if err := players.ProposePulseTeamName(ctx, tokA2, "PulseBeta", "The Shitshow", atClosing); !errors.Is(err, ErrPulseBadTeamName) {
		t.Errorf("profane team rename err = %v, want ErrPulseBadTeamName", err)
	}
	if err := players.ProposePulseTeamName(ctx, tokA2, "PulseBeta", "Iron Tundra Legions", atClosing); err != nil {
		t.Fatalf("ProposePulseTeamName: %v", err)
	}
	if err := players.RespondPulseTeamName(ctx, tokA2, "PulseBeta", true, atClosing); !errors.Is(err, ErrPulseCannotSelfApprove) {
		t.Errorf("self-approve err = %v, want ErrPulseCannotSelfApprove", err)
	}
	if err := players.RespondPulseTeamName(ctx, tokB2, "PulseAlpha", true, atClosing); err != nil {
		t.Fatalf("partner accept RespondPulseTeamName: %v", err)
	}
	teamsA, err := players.MyPulseTeams(ctx, tokA2, atClosing)
	if err != nil || len(teamsA) != 1 || teamsA[0].TeamName != "Iron Tundra Legions" || teamsA[0].ProposedName != nil {
		t.Fatalf("MyPulseTeams after accept = (%+v, %v), want Iron Tundra Legions", teamsA, err)
	}
	resetTeam, err := admins.ResetAdminPulseTeamName(ctx, "PulseAlpha", "PulseBeta", true, atClosing.Add(time.Hour), rand.New(rand.NewPCG(7, 8)))
	if err != nil || !resetTeam.RenameLocked || resetTeam.TeamName == "Iron Tundra Legions" {
		t.Fatalf("ResetAdminPulseTeamName = (%+v, %v), want fresh locked name", resetTeam, err)
	}
	if err := players.ProposePulseTeamName(ctx, tokA2, "PulseBeta", "Another Name", atClosing.Add(2*time.Hour)); !errors.Is(err, ErrPulseTeamLocked) {
		t.Errorf("propose on locked team err = %v, want ErrPulseTeamLocked", err)
	}
}

func TestPulseSeasonSlotInterval(t *testing.T) {
	ctx := context.Background()
	pool := alone(t) // touches pulse_seasons globally via pulse_public_state
	admins := NewAdminStore(pool)
	reader := NewRatingsReader(pool)

	start := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
	end := time.Date(2027, 3, 10, 10, 0, 0, 0, time.UTC)

	bad := 7
	if _, err := admins.CreatePulseSeason(ctx, PulseSeasonInput{
		Slug: "bad-iv", Name: "Bad", StartsAt: start, EndsAt: end, SlotIntervalMinutes: bad,
	}); !errors.Is(err, ErrPulseBadSeason) {
		t.Fatalf("CreatePulseSeason(7) err = %v, want ErrPulseBadSeason", err)
	}

	created, err := admins.CreatePulseSeason(ctx, PulseSeasonInput{
		Slug: "iv-test", Name: "Interval Test", StartsAt: start, EndsAt: end, SlotIntervalMinutes: 15,
	})
	if err != nil {
		t.Fatalf("CreatePulseSeason(15): %v", err)
	}
	if created.SlotIntervalMinutes != 15 {
		t.Fatalf("created.SlotIntervalMinutes = %d, want 15", created.SlotIntervalMinutes)
	}

	at := time.Date(2026, 12, 10, 12, 2, 0, 0, time.UTC)
	st, ok, err := reader.PulseState(ctx, at)
	if err != nil || !ok {
		t.Fatalf("PulseState(15) = (%+v, %v, %v), want active", st, ok, err)
	}
	want15 := time.Date(2026, 12, 10, 12, 15, 0, 0, time.UTC)
	if !st.SlotStartsAt.Equal(want15) || st.SlotIntervalMinutes != 15 {
		t.Fatalf("PulseState(15) slot=%v interval=%d, want %v / 15", st.SlotStartsAt, st.SlotIntervalMinutes, want15)
	}

	// Update ongoing season to 5-minute slots and verify next slot immediately shifts to 12:05.
	five := 5
	updated, err := admins.UpdatePulseSeason(ctx, "iv-test", PulseSeasonPatch{SlotIntervalMinutes: &five})
	if err != nil {
		t.Fatalf("UpdatePulseSeason(5): %v", err)
	}
	if updated.SlotIntervalMinutes != 5 {
		t.Fatalf("updated.SlotIntervalMinutes = %d, want 5", updated.SlotIntervalMinutes)
	}
	st, ok, err = reader.PulseState(ctx, at)
	if err != nil || !ok {
		t.Fatalf("PulseState(5) = (%+v, %v, %v), want active", st, ok, err)
	}
	want5 := time.Date(2026, 12, 10, 12, 5, 0, 0, time.UTC)
	if !st.SlotStartsAt.Equal(want5) || st.SlotIntervalMinutes != 5 {
		t.Fatalf("PulseState(5) slot=%v interval=%d, want %v / 5", st.SlotStartsAt, st.SlotIntervalMinutes, want5)
	}
}
