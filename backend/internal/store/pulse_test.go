//go:build integration

package store

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	"ttacommunity/backend/internal/cge"
)

func TestPulseEndToEndQueueReadyLaunchAndPoll(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()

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

	// Sign in and link two players with invented Discord IDs; each member has their player, as a CGE link makes them.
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
			WITH p AS (INSERT INTO players (name) VALUES ($2) RETURNING player_id),
			m AS (
				INSERT INTO members (tta_name, player_id) SELECT $2, player_id FROM p RETURNING member_id
			)
			UPDATE accounts a SET member_id = m.member_id, linked_at = now(), linked_how = 'approved'
			FROM logins l, m
			WHERE l.account_id = a.account_id AND l.subject = $1`, pair.discordID, pair.name,
		); err != nil {
			t.Fatalf("link %s: %v", pair.name, err)
		}
		exec(t, pool, "a CGE account that owns the expansion", `
			INSERT INTO logins (provider, subject, username, created_at, signed_in_at, account_id, owns_expansion)
			SELECT 'cge', md5($1), $1, now(), now(), account_id, true FROM accounts JOIN members USING (member_id) WHERE tta_name = $1`, pair.name)
	}

	// Both players join the 12:30 slot.
	if err := players.JoinPulseQueue(ctx, tokA, []string{"1v1"}, []string{"3p"}, nil, false, true, false, atOpen); err != nil {
		t.Fatalf("JoinPulseQueue A: %v", err)
	}
	if err := players.JoinPulseQueue(ctx, tokB, []string{"1v1"}, nil, nil, false, true, false, atOpen); err != nil {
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
	launched, err := admins.LaunchDuePulseSlots(ctx, atLaunch, rand.New(rand.NewPCG(1, 2)))
	if err != nil {
		t.Fatalf("LaunchDuePulseSlots: %v", err)
	}
	if launched != 1 {
		t.Fatalf("launched = %d, want 1", launched)
	}
	if run, err := admins.RunPulseGames(ctx, mockCGE, atLaunch); err != nil || run.Started != 1 {
		t.Fatalf("RunPulseGames = %+v, %v; want the match's game started", run, err)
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

	run, err := admins.RunPulseGames(ctx, mockCGE, atLaunch.Add(25*time.Minute))
	if err != nil {
		t.Fatalf("RunPulseGames: %v", err)
	}
	if run.Updated != 1 {
		t.Errorf("updated = %d, want 1", run.Updated)
	}

	var state string
	if err := pool.QueryRow(ctx, `SELECT state FROM pulse_matches WHERE cge_game_code = $1`, code).Scan(&state); err != nil {
		t.Fatalf("read finished state: %v", err)
	}
	if state != "finished" {
		t.Errorf("match state = %q, want finished", state)
	}

	// Public PulseMatches returns the finished match with both seated players.
	matches, err := reader.PulseMatches(ctx, "s1-2026", "1v1", 20, atLaunch.Add(time.Hour))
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

	after, err := reader.PulseMatches(ctx, "s1-2026", "", 20, atLaunch.Add(time.Hour))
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
	if err := players.SavePulsePreferences(ctx, tokA, []string{"2v2_fixed", "1v1"}, []string{"4p"}, []string{"PulseBeta"}, PulseChoices{AutoRequeue: true, NotifyDiscord: true}, atOpen); err != nil {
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

	// Open sealed window: Season 1 ends 2027-03-01, so on 2027-02-20 both a newcomer
	// with 0 finished games and PulseAlpha may join the queue.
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
	exec(t, pool, "a CGE account that owns the expansion", `
		INSERT INTO logins (provider, subject, username, created_at, signed_in_at, account_id, owns_expansion)
		SELECT 'cge', md5(tta_name), tta_name, now(), now(), l.account_id, true
		FROM logins l JOIN accounts USING (account_id) JOIN members USING (member_id) WHERE l.subject = '100000000000000103'`)
	if err := players.JoinPulseQueue(ctx, tokC, []string{"1v1"}, nil, nil, false, true, false, atClosing); err != nil {
		t.Errorf("newcomer JoinPulseQueue during sealed window err = %v, want nil", err)
	}
	tokA2 := tokenHash("pulse-tok-a-closing")
	if _, err := players.SignIn(ctx, discordID("100000000000000101", "pulse_a", "PulseA"), tokA2, atClosing); err != nil {
		t.Fatalf("SignIn A at closing: %v", err)
	}
	if err := players.JoinPulseQueue(ctx, tokA2, []string{"1v1"}, nil, nil, false, true, false, atClosing); err != nil {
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

func TestPulseSeasonSealLeadDays(t *testing.T) {
	ctx := context.Background()
	pool := alone(t) // touches pulse_seasons globally via pulse_public_state
	admins := NewAdminStore(asAdminLogin(t, pool))
	reader := NewRatingsReader(asReader(t, pool))
	players := NewPlayerStore(asPlayerLogin(t, pool))

	start := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	end := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC) // 8-day season

	neg := -1
	over := 91
	for _, bad := range []*int{&neg, &over} {
		if _, err := admins.CreatePulseSeason(ctx, PulseSeasonInput{
			Slug: "bad-seal", Name: "Bad Seal", StartsAt: start, EndsAt: end, SealLeadDays: bad,
		}); !errors.Is(err, ErrPulseBadSeason) {
			t.Fatalf("CreatePulseSeason(seal=%d) err = %v, want ErrPulseBadSeason", *bad, err)
		}
	}

	two := 2
	created, err := admins.CreatePulseSeason(ctx, PulseSeasonInput{
		Slug: "seal-test", Name: "Seal Test", StartsAt: start, EndsAt: end, SealLeadDays: &two,
	})
	if err != nil {
		t.Fatalf("CreatePulseSeason(seal=2): %v", err)
	}
	if created.SealLeadDays != 2 {
		t.Fatalf("created.SealLeadDays = %d, want 2", created.SealLeadDays)
	}

	atOpen := time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC) // 3 days before end
	st, ok, err := reader.PulseState(ctx, atOpen)
	if err != nil || !ok || st.SealLeadDays != 2 {
		t.Fatalf("PulseState = (%+v, %v, %v), want active with SealLeadDays=2", st, ok, err)
	}

	// Seed an established player (with 1 finished game) and a newcomer.
	var seasonID int64
	if err := pool.QueryRow(ctx, `SELECT season_id FROM pulse_seasons WHERE slug = 'seal-test'`).Scan(&seasonID); err != nil {
		t.Fatalf("read season_id: %v", err)
	}
	tokEst := tokenHash("seal-est")
	tokNew := tokenHash("seal-new")
	if _, err := players.SignIn(ctx, discordID("100000000000000201", "seal_est", "SealEst"), tokEst, atOpen); err != nil {
		t.Fatalf("SignIn est: %v", err)
	}
	if _, err := players.SignIn(ctx, discordID("100000000000000202", "seal_new", "SealNew"), tokNew, atOpen); err != nil {
		t.Fatalf("SignIn new: %v", err)
	}
	for _, pair := range []struct{ id, name string }{
		{"100000000000000201", "SealAlpha"},
		{"100000000000000202", "SealBeta"},
	} {
		if _, err := pool.Exec(ctx, `
			WITH p AS (INSERT INTO players (name) VALUES ($2) RETURNING player_id),
			m AS (INSERT INTO members (tta_name, player_id) SELECT $2, player_id FROM p RETURNING member_id)
			UPDATE accounts a SET member_id = m.member_id, linked_at = now(), linked_how = 'approved'
			FROM logins l, m WHERE l.account_id = a.account_id AND l.subject = $1`, pair.id, pair.name); err != nil {
			t.Fatalf("link %s: %v", pair.name, err)
		}
		exec(t, pool, "a CGE account that owns the expansion", `
			INSERT INTO logins (provider, subject, username, created_at, signed_in_at, account_id, owns_expansion)
			SELECT 'cge', md5($1), $1, now(), now(), account_id, true FROM accounts JOIN members USING (member_id) WHERE tta_name = $1`, pair.name)
	}
	if _, err := pool.Exec(ctx, `
		WITH opp AS (INSERT INTO players (name) VALUES ('SealOpp') RETURNING player_id),
		sl AS (
			INSERT INTO pulse_slots (season_id, starts_at, state, launched_at)
			VALUES ($1, '2026-12-25T10:00:00Z', 'launched', '2026-12-25T10:00:00Z')
			RETURNING slot_id
		),
		mt AS (
			INSERT INTO pulse_matches (season_id, slot_id, mode, reference, game_name, state, created_at, finished_at)
			SELECT $1, sl.slot_id, '1v1', 'seal-ref-1', 'Seal Game', 'finished', '2026-12-25T10:00:00Z', '2026-12-25T10:30:00Z'
			FROM sl
			RETURNING match_id
		)
		INSERT INTO pulse_match_players (match_id, seat, player_id, result, standing, score)
		SELECT mt.match_id, 1, p.player_id, 'finished', 1, 180 FROM mt, players p WHERE p.name = 'SealAlpha'
		UNION ALL
		SELECT mt.match_id, 2, opp.player_id, 'finished', 2, 140 FROM mt, opp`, seasonID); err != nil {
		t.Fatalf("seed finished match: %v", err)
	}

	// Newcomer can join 3 days before end.
	if err := players.JoinPulseQueue(ctx, tokNew, []string{"1v1"}, nil, nil, false, true, false, atOpen); err != nil {
		t.Fatalf("newcomer join 3 days before end err = %v, want nil", err)
	}

	// Both newcomer and established player may still join 1 day before end while calibration is sealed.
	atClosing := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	if err := players.JoinPulseQueue(ctx, tokNew, []string{"1v1"}, nil, nil, false, true, false, atClosing); err != nil {
		t.Fatalf("newcomer join 1 day before end err = %v, want nil", err)
	}
	if err := players.JoinPulseQueue(ctx, tokEst, []string{"1v1"}, nil, nil, false, true, false, atClosing); err != nil {
		t.Fatalf("established join 1 day before end err = %v, want nil", err)
	}

	// Leaderboard is sealed with seal_lead_days=2 at 1 day before end: match deltas are finalized and no rating band is open.
	sealedBoard, err := reader.PulseLeaderboard(ctx, "seal-test", "1v1", atClosing)
	if err != nil {
		t.Fatalf("PulseLeaderboard(seal=2): %v", err)
	}
	if len(sealedBoard.Individual) == 0 || sealedBoard.Individual[0].RangeLow != nil {
		t.Fatalf("expected sealed leaderboard with no open rating band for seal=2, got %+v", sealedBoard.Individual)
	}
	for k, d := range sealedBoard.MatchDeltas {
		if d.Provisional {
			t.Fatalf("expected finalized match delta for %+v with seal=2, got provisional", k)
		}
	}

	// Crossing a non-:00 seal boundary within the same hour invalidates the cached board immediately.
	nonHourEnd := time.Date(2027, 1, 1, 0, 30, 0, 0, time.UTC)
	if _, err := admins.UpdatePulseSeason(ctx, "seal-test", PulseSeasonPatch{EndsAt: &nonHourEnd}); err != nil {
		t.Fatalf("UpdatePulseSeason(non-hour end): %v", err)
	}
	beforeSeal := time.Date(2026, 12, 30, 0, 15, 0, 0, time.UTC)
	afterSeal := time.Date(2026, 12, 30, 0, 45, 0, 0, time.UTC)
	unsealedSameHour, err := reader.PulseLeaderboard(ctx, "seal-test", "1v1", beforeSeal)
	if err != nil || len(unsealedSameHour.Individual) == 0 || unsealedSameHour.Individual[0].RangeLow == nil {
		t.Fatalf("expected unsealed board before 00:30 boundary, got (%+v, %v)", unsealedSameHour.Individual, err)
	}
	sealedSameHour, err := reader.PulseLeaderboard(ctx, "seal-test", "1v1", afterSeal)
	if err != nil || len(sealedSameHour.Individual) == 0 || sealedSameHour.Individual[0].RangeLow != nil {
		t.Fatalf("expected sealed board immediately after 00:30 boundary in same hour, got (%+v, %v)", sealedSameHour.Individual, err)
	}

	// Update seal_lead_days to 0: PulseState updates, newcomer can join, and cached leaderboard invalidates immediately.
	zero := 0
	updated, err := admins.UpdatePulseSeason(ctx, "seal-test", PulseSeasonPatch{SealLeadDays: &zero})
	if err != nil || updated.SealLeadDays != 0 {
		t.Fatalf("UpdatePulseSeason(0) = (%+v, %v), want SealLeadDays=0", updated, err)
	}
	st, ok, err = reader.PulseState(ctx, atClosing)
	if err != nil || !ok || st.SealLeadDays != 0 {
		t.Fatalf("PulseState(0) = (%+v, %v, %v), want SealLeadDays=0", st, ok, err)
	}
	if err := players.JoinPulseQueue(ctx, tokNew, []string{"1v1"}, nil, nil, false, true, false, atClosing); err != nil {
		t.Fatalf("newcomer join with seal=0 err = %v, want nil", err)
	}
	openBoard, err := reader.PulseLeaderboard(ctx, "seal-test", "1v1", atClosing)
	if err != nil {
		t.Fatalf("PulseLeaderboard(seal=0): %v", err)
	}
	if len(openBoard.Individual) == 0 || openBoard.Individual[0].RangeLow == nil {
		t.Fatalf("expected unsealed leaderboard with open rating band after changing seal to 0, got %+v", openBoard.Individual)
	}
	if len(openBoard.MatchDeltas) == 0 {
		t.Fatalf("expected match deltas in unsealed leaderboard")
	}
	for k, d := range openBoard.MatchDeltas {
		if !d.Provisional {
			t.Fatalf("expected provisional match delta for %+v after changing seal to 0", k)
		}
	}
}

func TestPulseOneAccountConfirmation(t *testing.T) {
	alone(t) // inserts seasons covering signInAt
	pool, a, p, b := playersFixture(t)
	ctx := context.Background()
	hour := signInAt.Truncate(time.Hour).Add(time.Hour)
	atS1 := hour.Add(10 * time.Minute)
	nextS1 := hour.Add(40 * time.Minute)
	s2Start := hour.Add(48 * time.Hour)
	atS2 := s2Start.Add(10 * time.Minute)

	var s1ID int64
	if err := pool.QueryRow(ctx, `INSERT INTO pulse_seasons (slug, name, starts_at, ends_at) VALUES ($1, 'Season 1', $2, $3) RETURNING season_id`,
		b.n("one-acct-s1"), hour.Add(-time.Hour), s2Start).Scan(&s1ID); err != nil {
		t.Fatalf("insert season 1: %v", err)
	}
	exec(t, pool, "season 2", "INSERT INTO pulse_seasons (slug, name, starts_at, ends_at) VALUES ($1, 'Season 2', $2, $3)",
		b.n("one-acct-s2"), s2Start, s2Start.Add(48*time.Hour))

	member, tok := pulseMember(t, a, p, b, "veteran")
	var playerID, slotID, matchID int64
	if err := pool.QueryRow(ctx, `SELECT player_id FROM members WHERE member_id = $1`, member).Scan(&playerID); err != nil {
		t.Fatalf("the member's player: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO pulse_slots (season_id, starts_at, state) VALUES ($1, $2, 'launched') RETURNING slot_id`,
		s1ID, hour.Add(-30*time.Minute)).Scan(&slotID); err != nil {
		t.Fatalf("insert slot: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO pulse_matches (season_id, slot_id, mode, reference, game_name, state, created_at, finished_at) VALUES ($1, $2, '1v1', $3, 'Test Match', 'finished', $4, $4) RETURNING match_id`,
		s1ID, slotID, b.n("pulse-ref"), hour.Add(-20*time.Minute)).Scan(&matchID); err != nil {
		t.Fatalf("insert match: %v", err)
	}
	exec(t, pool, "match player", "INSERT INTO pulse_match_players (match_id, player_id, seat, result, standing) VALUES ($1, $2, 1, 'finished', 1)", matchID, playerID)

	// Even a player with an existing finished match in Season 1 must confirm once for Season 1.
	q, err := p.MyPulseQueue(ctx, tok, atS1)
	if err != nil {
		t.Fatalf("MyPulseQueue before confirm: %v", err)
	}
	if q.OneAccountConfirmed {
		t.Errorf("existing player before Season 1 confirm: OneAccountConfirmed = true, want false")
	}

	if err := p.JoinPulseQueue(ctx, tok, []string{"1v1"}, nil, nil, false, false, false, atS1); !errors.Is(err, ErrPulseOneAccountRequired) {
		t.Fatalf("Season 1 join without confirmation err = %v, want ErrPulseOneAccountRequired", err)
	}
	q, err = p.MyPulseQueue(ctx, tok, atS1)
	if err != nil || q.Queued || q.OneAccountConfirmed {
		t.Fatalf("after refused Season 1 join: q=(queued=%v confirmed=%v) err=%v, want (false, false, nil)", q.Queued, q.OneAccountConfirmed, err)
	}

	if err := p.JoinPulseQueue(ctx, tok, []string{"1v1"}, nil, nil, false, true, false, atS1); err != nil {
		t.Fatalf("Season 1 join with confirmation err = %v, want nil", err)
	}
	q, err = p.MyPulseQueue(ctx, tok, atS1)
	if err != nil || !q.Queued || !q.OneAccountConfirmed {
		t.Fatalf("after confirmed Season 1 join: q=(queued=%v confirmed=%v) err=%v, want (true, true, nil)", q.Queued, q.OneAccountConfirmed, err)
	}

	if err := p.JoinPulseQueue(ctx, tok, []string{"1v1"}, nil, nil, false, false, false, nextS1); err != nil {
		t.Errorf("subsequent Season 1 join without re-confirming err = %v, want nil", err)
	}

	// Entering Season 2 resets confirmation: the player must confirm again.
	q, err = p.MyPulseQueue(ctx, tok, atS2)
	if err != nil {
		t.Fatalf("MyPulseQueue in Season 2 before confirm: %v", err)
	}
	if q.OneAccountConfirmed {
		t.Errorf("Season 2 before confirm: OneAccountConfirmed = true, want false")
	}
	if err := p.JoinPulseQueue(ctx, tok, []string{"1v1"}, nil, nil, false, false, false, atS2); !errors.Is(err, ErrPulseOneAccountRequired) {
		t.Fatalf("Season 2 join without confirmation err = %v, want ErrPulseOneAccountRequired", err)
	}
	if err := p.JoinPulseQueue(ctx, tok, []string{"1v1"}, nil, nil, false, true, false, atS2); err != nil {
		t.Fatalf("Season 2 join with confirmation err = %v, want nil", err)
	}
	q, err = p.MyPulseQueue(ctx, tok, atS2)
	if err != nil || !q.Queued || !q.OneAccountConfirmed {
		t.Fatalf("after confirmed Season 2 join: q=(queued=%v confirmed=%v) err=%v, want (true, true, nil)", q.Queued, q.OneAccountConfirmed, err)
	}
}

func TestPulseTimeoutWarningConfirmation(t *testing.T) {
	alone(t) // inserts seasons covering signInAt
	pool, a, p, b := playersFixture(t)
	ctx := context.Background()
	hour := signInAt.Truncate(time.Hour).Add(time.Hour)
	at1 := hour.Add(10 * time.Minute)
	at2 := hour.Add(40 * time.Minute)

	var seasonID, pastSlotID int64
	if err := pool.QueryRow(ctx, `INSERT INTO pulse_seasons (slug, name, starts_at, ends_at) VALUES ($1, 'Season T', $2, $3) RETURNING season_id`,
		b.n("timeout-s1"), hour.Add(-48*time.Hour), hour.Add(48*time.Hour)).Scan(&seasonID); err != nil {
		t.Fatalf("insert season: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO pulse_slots (season_id, starts_at, state) VALUES ($1, $2, 'launched') RETURNING slot_id`,
		seasonID, hour.Add(-24*time.Hour)).Scan(&pastSlotID); err != nil {
		t.Fatalf("insert past slot: %v", err)
	}

	member, tok := pulseMember(t, a, p, b, "flaky")
	var playerID int64
	if err := pool.QueryRow(ctx, `SELECT player_id FROM members WHERE member_id = $1`, member).Scan(&playerID); err != nil {
		t.Fatalf("player_id: %v", err)
	}
	seq := 0
	addMatch := func(result string, finishedAt time.Time) {
		t.Helper()
		seq++
		var matchID int64
		if err := pool.QueryRow(ctx, `
			INSERT INTO pulse_matches (season_id, slot_id, mode, reference, game_name, state, created_at, finished_at)
			VALUES ($1, $2, '1v1', $3, 'Timeout Test', 'finished', $4, $4) RETURNING match_id`,
			seasonID, pastSlotID, b.n(fmt.Sprintf("to-%d", seq)), finishedAt).Scan(&matchID); err != nil {
			t.Fatalf("insert match %d: %v", seq, err)
		}
		exec(t, pool, "match player", `INSERT INTO pulse_match_players (match_id, player_id, seat, result) VALUES ($1, $2, 1, $3)`, matchID, playerID, result)
	}

	// Single timeout (1/1) does not trigger the warning or penalty.
	addMatch("timed_out", hour.Add(-20*time.Hour))
	q, err := p.MyPulseQueue(ctx, tok, at1)
	if err != nil {
		t.Fatalf("MyPulseQueue(1/1): %v", err)
	}
	if q.TimeoutLowPriority || q.RecentTimeouts != 1 || q.RecentGames != 1 {
		t.Fatalf("1/1 timeout status = (low=%v, %d/%d), want (false, 1/1)", q.TimeoutLowPriority, q.RecentTimeouts, q.RecentGames)
	}
	if err := p.JoinPulseQueue(ctx, tok, []string{"1v1"}, nil, nil, false, true, false, at1); err != nil {
		t.Fatalf("1/1 join without ack err = %v, want nil", err)
	}
	if err := p.LeavePulseQueue(ctx, tok, at1); err != nil {
		t.Fatalf("leave after 1/1: %v", err)
	}

	// Second timeout (2/2 = 100%) flags the player and requires ack on every new slot join.
	addMatch("timed_out", hour.Add(-19*time.Hour))
	exec(t, pool, "bank sitout priority", `
		INSERT INTO pulse_sitout_priority (member_id, missed_count, last_missed_at)
		VALUES ($1, 2, $2)`, member, hour.Add(-time.Hour))
	q, err = p.MyPulseQueue(ctx, tok, at1)
	if err != nil {
		t.Fatalf("MyPulseQueue(2/2): %v", err)
	}
	if !q.TimeoutLowPriority || q.RecentTimeouts != 2 || q.RecentGames != 2 {
		t.Fatalf("2/2 timeout status = (low=%v, %d/%d), want (true, 2/2)", q.TimeoutLowPriority, q.RecentTimeouts, q.RecentGames)
	}
	if q.SitoutPriority != 0 || q.LastSitoutAt != nil {
		t.Errorf("flagged player SitoutPriority = (%d, %v), want (0, nil)", q.SitoutPriority, q.LastSitoutAt)
	}
	if err := p.JoinPulseQueue(ctx, tok, []string{"1v1"}, nil, nil, false, false, false, at1); !errors.Is(err, ErrPulseTimeoutWarningRequired) {
		t.Fatalf("2/2 join without ack err = %v, want ErrPulseTimeoutWarningRequired", err)
	}
	if err := p.JoinPulseQueue(ctx, tok, []string{"1v1"}, nil, nil, false, false, true, at1); err != nil {
		t.Fatalf("2/2 join with ack err = %v, want nil", err)
	}
	// Updating preferences while already queued in the same slot succeeds without re-acknowledging.
	if err := p.JoinPulseQueue(ctx, tok, []string{"1v1", "3p"}, nil, nil, false, false, false, at1); err != nil {
		t.Errorf("same-slot update without ack err = %v, want nil", err)
	}
	// Leaving and re-joining requires acknowledging again.
	if err := p.LeavePulseQueue(ctx, tok, at1); err != nil {
		t.Fatalf("leave: %v", err)
	}
	if err := p.JoinPulseQueue(ctx, tok, []string{"1v1"}, nil, nil, false, false, false, at1); !errors.Is(err, ErrPulseTimeoutWarningRequired) {
		t.Errorf("re-join after leave without ack err = %v, want ErrPulseTimeoutWarningRequired", err)
	}
	// Next slot also requires acknowledging again (never permanently dismissed).
	if err := p.JoinPulseQueue(ctx, tok, []string{"1v1"}, nil, nil, false, false, false, at2); !errors.Is(err, ErrPulseTimeoutWarningRequired) {
		t.Errorf("next slot join without ack err = %v, want ErrPulseTimeoutWarningRequired", err)
	}

	// Playing 19 clean games pushes the first timeout out of the last-20 window (1/20 = 5%).
	for i := 0; i < 19; i++ {
		addMatch("finished", hour.Add(-18*time.Hour+time.Duration(i)*time.Minute))
	}
	q, err = p.MyPulseQueue(ctx, tok, at2)
	if err != nil {
		t.Fatalf("MyPulseQueue(1/20): %v", err)
	}
	if q.TimeoutLowPriority || q.RecentTimeouts != 1 || q.RecentGames != 20 {
		t.Fatalf("1/20 timeout status = (low=%v, %d/%d), want (false, 1/20)", q.TimeoutLowPriority, q.RecentTimeouts, q.RecentGames)
	}
	if err := p.JoinPulseQueue(ctx, tok, []string{"1v1"}, nil, nil, false, false, false, at2); err != nil {
		t.Errorf("1/20 join without ack err = %v, want nil", err)
	}
}

func TestPulseLeaderboardDefaultPrefersStartedSeason(t *testing.T) {
	pool := alone(t) // inserts seasons for default lookup
	ctx := context.Background()
	reader := NewRatingsReader(pool)

	s1Start := time.Date(2026, 12, 23, 8, 6, 0, 0, time.UTC)
	s1End := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	s2End := time.Date(2027, 4, 1, 12, 0, 0, 0, time.UTC)
	exec(t, pool, "season 1", `INSERT INTO pulse_seasons (slug, name, starts_at, ends_at) VALUES ('active-s1', 'Season 1', $1, $2)`, s1Start, s1End)
	exec(t, pool, "season 2", `INSERT INTO pulse_seasons (slug, name, starts_at, ends_at) VALUES ('next-s2', 'Season 2', $1, $2)`, s1End, s2End)

	before := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	board, err := reader.PulseLeaderboard(ctx, "", "1v1", before)
	if err != nil || board.SeasonSlug != "active-s1" {
		t.Fatalf("default board before rollover = (%q, %v), want active-s1", board.SeasonSlug, err)
	}

	atRollover, err := reader.PulseLeaderboard(ctx, "", "1v1", s1End)
	if err != nil || atRollover.SeasonSlug != "next-s2" {
		t.Fatalf("default board at rollover = (%q, %v), want next-s2", atRollover.SeasonSlug, err)
	}

	explicit, err := reader.PulseLeaderboard(ctx, "next-s2", "1v1", before)
	if err != nil || explicit.SeasonSlug != "next-s2" {
		t.Fatalf("explicit next-s2 board before rollover = (%q, %v), want next-s2", explicit.SeasonSlug, err)
	}
}
