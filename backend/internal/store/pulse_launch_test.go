//go:build integration

package store

import (
	"context"
	"errors"
	"math/rand/v2"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"ttacommunity/backend/internal/cge"
	"ttacommunity/backend/internal/pulse"
)

// pulseSlot is a season with one slot whose members have queued for 1v1, in a database of the test's own.
type pulseSlot struct {
	pool     *pgxpool.Pool
	a        *AdminStore
	p        *PlayerStore
	b        built
	sessions map[string][]byte
	// atOpen is when they queued, atReady inside the ready check, atLaunch inside the last thirty seconds.
	atOpen, atReady, atLaunch time.Time
}

// queuedSlot makes a season and queues a member of each name for its next slot; those in ready confirm.
func queuedSlot(t *testing.T, queued []string, ready ...string) pulseSlot {
	t.Helper()
	alone(t) // launching takes every slot that is due, and the games step every prepared match
	pool, a, p, b := playersFixture(t)
	hour := signInAt.Truncate(time.Hour).Add(time.Hour)
	s := pulseSlot{pool: pool, a: a, p: p, b: b, sessions: map[string][]byte{},
		atOpen: hour.Add(10 * time.Minute), atReady: hour.Add(28 * time.Minute), atLaunch: hour.Add(29*time.Minute + 35*time.Second)}
	exec(t, pool, "a season", "INSERT INTO pulse_seasons (slug, name, starts_at, ends_at) VALUES ('s1', 'Season 1', $1, $2)", hour.Add(-24*time.Hour), hour.Add(90*24*time.Hour))
	for _, name := range queued {
		_, s.sessions[name] = pulseMember(t, a, p, b, name)
		if err := p.JoinPulseQueue(context.Background(), s.sessions[name], []string{"1v1"}, nil, nil, name == "stayer", true, false, s.atOpen); err != nil {
			t.Fatalf("JoinPulseQueue(%s): %v", name, err)
		}
	}
	for _, name := range ready {
		if err := p.MarkPulseReady(context.Background(), s.sessions[name], s.atReady); err != nil {
			t.Fatalf("MarkPulseReady(%s): %v", name, err)
		}
	}
	return s
}

// launch launches the slot's due matches at at and returns how many were made.
func (s pulseSlot) launch(t *testing.T, at time.Time) int {
	t.Helper()
	made, err := s.a.LaunchDuePulseSlots(context.Background(), at, rand.New(rand.NewPCG(1, 2)))
	if err != nil {
		t.Fatalf("LaunchDuePulseSlots: %v", err)
	}
	return made
}

// matches lists each match as "state code-or-none age-or-none".
func (s pulseSlot) matches(t *testing.T) []string {
	t.Helper()
	return rowsOf(t, s.pool, "SELECT state || ' ' || coalesce(cge_game_code, 'none') || ' ' || coalesce(age, 'none') FROM pulse_matches ORDER BY match_id")
}

func TestLaunchingASlotSeatsEachMembersPlayerAndMakesNone(t *testing.T) {
	s := queuedSlot(t, []string{"ann", "benny"}, "ann", "benny")
	noPlayer, err := s.a.AddMember(context.Background(), Member{Name: s.b.n("Newcomer"), Zone: "Pacific/Auckland"})
	if err != nil {
		t.Fatalf("AddMember: %v", err)
	}
	exec(t, s.pool, "a ready entry, first in the queue, of a member with no player", `
		INSERT INTO pulse_queue_entries (slot_id, member_id, modes, fallback_modes, partner_player_ids, joined_at, ready_at)
		SELECT slot_id, $1, ARRAY['1v1'], ARRAY[]::text[], ARRAY[]::bigint[], $2, $3 FROM pulse_queue_entries LIMIT 1`, noPlayer, s.atOpen.Add(-time.Minute), s.atReady)
	count := "SELECT count(*) FROM players"
	before := rowsOf(t, s.pool, count)

	if made := s.launch(t, s.atLaunch); made != 1 {
		t.Fatalf("matches made = %d, want 1", made)
	}

	if after := rowsOf(t, s.pool, count); !slices.Equal(after, before) {
		t.Errorf("players after the launch = %v, before %v: a launch makes no player", after, before)
	}
	seats := rowsOf(t, s.pool, `SELECT p.name || ' ' || (mem.player_id = p.player_id)
		FROM pulse_match_players mp JOIN players p USING (player_id) JOIN members mem ON mem.tta_name = p.name ORDER BY 1`)
	if want := []string{s.b.n("ann") + " true", s.b.n("benny") + " true"}; !slices.Equal(seats, want) {
		t.Errorf("seats (player, is the member's player) = %v, want %v", seats, want)
	}
	if got := s.matches(t); !slices.Equal(got, []string{"prepared none none"}) {
		t.Errorf("matches = %v, want one prepared, waiting for its game", got)
	}
	left := rowsOf(t, s.pool, "SELECT sl.state || ' ' || (SELECT count(*) FROM pulse_queue_entries q WHERE q.slot_id = sl.slot_id) FROM pulse_slots sl")
	if !slices.Equal(left, []string{"launched 0"}) {
		t.Errorf("slot and its queue entries = %v, want launched with none left", left)
	}
}

func TestAMemberWithNoPlayerCannotJoinPulse(t *testing.T) {
	pool, a, p, b := playersFixture(t)
	hour := signInAt.Truncate(time.Hour).Add(time.Hour)
	exec(t, pool, "a season", "INSERT INTO pulse_seasons (slug, name, starts_at, ends_at) VALUES ($1, 'Season', $2, $3)", "s"+b.id("1"), hour.Add(-24*time.Hour), hour.Add(90*24*time.Hour))
	addMembers(t, pool, member{Name: b.n("ann"), DiscordName: b.n("ann_discord"), Zone: "Pacific/Auckland"})
	approved(t, a, p, addSignedIn(t, pool, discordID(b.id("100000000000000001"), b.n("ann_discord"), ""), b.n("token")), b.n("ann"))
	err := p.JoinPulseQueue(context.Background(), tokenHash(b.n("token")), []string{"1v1"}, nil, nil, false, false, false, hour.Add(10*time.Minute))
	if !errors.Is(err, ErrPulseNoPlayer) {
		t.Errorf("JoinPulseQueue for a member with no player = %v, want ErrPulseNoPlayer", err)
	}
}

func TestASlotOverTenMinutesLateIsSkipped(t *testing.T) {
	s := queuedSlot(t, []string{"ann", "benny"}, "ann", "benny")
	if made := s.launch(t, s.atLaunch.Add(11*time.Minute)); made != 0 {
		t.Errorf("matches made = %d, want none", made)
	}
	left := rowsOf(t, s.pool, "SELECT sl.state || ' ' || (SELECT count(*) FROM pulse_queue_entries q WHERE q.slot_id = sl.slot_id) FROM pulse_slots sl")
	if !slices.Equal(left, []string{"skipped 0"}) {
		t.Errorf("slot and its queue entries = %v, want skipped with none left", left)
	}
}

func TestAJoinStampedBeforeALaunchDoesNotReopenTheSlot(t *testing.T) {
	s := queuedSlot(t, []string{"ann", "benny", "cat"}, "ann", "benny")
	s.launch(t, s.atLaunch)
	if err := s.p.JoinPulseQueue(context.Background(), s.sessions["cat"], []string{"1v1"}, nil, nil, false, true, false, s.atOpen); !errors.Is(err, ErrPulseSlotLocked) {
		t.Errorf("joining the launched slot = %v, want ErrPulseSlotLocked", err)
	}
	if again := s.launch(t, s.atLaunch.Add(10*time.Second)); again != 0 {
		t.Errorf("matches made by a second launch = %d, want none", again)
	}
}

func TestOnlyAReadyMemberWhoAskedToStayIsCarriedToTheNextSlot(t *testing.T) {
	s := queuedSlot(t, []string{"stayer", "benny"}, "stayer")
	if err := s.p.JoinPulseQueue(context.Background(), s.sessions["benny"], []string{"1v1"}, nil, nil, true, true, false, s.atOpen); err != nil {
		t.Fatalf("benny asking to stay: %v", err)
	}
	if made := s.launch(t, s.atLaunch); made != 0 {
		t.Fatalf("matches made = %d, want none: one member was ready", made)
	}
	carried := rowsOf(t, s.pool, `SELECT m.tta_name || ' ' || (q.ready_at IS NULL) FROM pulse_queue_entries q JOIN members m USING (member_id)`)
	if want := []string{s.b.n("stayer") + " true"}; !slices.Equal(carried, want) {
		t.Errorf("entries after the launch (member, not ready) = %v, want %v: benny was never ready", carried, want)
	}
}

func TestRunPulseGamesStartsAPreparedMatchesGame(t *testing.T) {
	tooMany := &cge.APIError{Status: http.StatusTooManyRequests, Code: "rate_limited", RetryAfter: 40 * time.Second}
	tests := []struct {
		name string
		// spoil makes CGE misbehave before the first run; later is how long after the launch the second run is.
		spoil       func(*cge.MockClient, pulseSlot)
		first       PulseGamesRun
		afterFirst  string
		later       time.Duration
		second      PulseGamesRun
		afterSecond string
		games       int
	}{
		{name: "created and started at once", spoil: func(*cge.MockClient, pulseSlot) {},
			first: PulseGamesRun{Started: 1, Updated: 1}, afterFirst: "running MOCK0001 A", games: 1},
		{name: "a create that fails is tried again", spoil: func(m *cge.MockClient, _ pulseSlot) { m.FailNext("create", errors.New("timeout")) },
			afterFirst: "prepared none none", later: 20 * time.Second, second: PulseGamesRun{Started: 1, Updated: 1}, afterSecond: "running MOCK0001 A", games: 1},
		{name: "a start that fails keeps the game and is tried again", spoil: func(m *cge.MockClient, _ pulseSlot) { m.FailNext("start", errors.New("timeout")) },
			afterFirst: "prepared MOCK0001 none", later: 20 * time.Second, second: PulseGamesRun{Started: 1, Updated: 1}, afterSecond: "running MOCK0001 A", games: 1},
		{name: "too many requests waits as CGE asks", spoil: func(m *cge.MockClient, _ pulseSlot) { m.FailNext("create", tooMany) },
			first: PulseGamesRun{Wait: 40 * time.Second}, afterFirst: "prepared none none", later: 40 * time.Second, second: PulseGamesRun{Started: 1, Updated: 1}, afterSecond: "running MOCK0001 A", games: 1},
		{name: "a player CGE will not seat fails the match", spoil: func(m *cge.MockClient, s pulseSlot) { m.BlockPlayer(s.b.n("ann"), "player_not_linked") },
			first: PulseGamesRun{Failed: 1}, afterFirst: "failed none none"},
		{name: "a game unstarted after five minutes is cancelled and the match failed", spoil: func(m *cge.MockClient, _ pulseSlot) { m.FailNext("start", errors.New("timeout")) },
			afterFirst: "prepared MOCK0001 none", later: 6 * time.Minute, second: PulseGamesRun{Failed: 1}, afterSecond: "failed MOCK0001 none", games: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := queuedSlot(t, []string{"ann", "benny"}, "ann", "benny")
			s.launch(t, s.atLaunch)
			mock := cge.NewMockClient(func() time.Time { return s.atLaunch })
			tt.spoil(mock, s)
			run, err := s.a.RunPulseGames(context.Background(), mock, s.atLaunch)
			if err != nil || run != tt.first || !slices.Equal(s.matches(t), []string{tt.afterFirst}) {
				t.Fatalf("first run = %+v, %v, matches %v; want %+v and %q", run, err, s.matches(t), tt.first, tt.afterFirst)
			}
			if tt.later > 0 {
				run, err = s.a.RunPulseGames(context.Background(), mock, s.atLaunch.Add(tt.later))
				if err != nil || run != tt.second || !slices.Equal(s.matches(t), []string{tt.afterSecond}) {
					t.Errorf("second run = %+v, %v, matches %v; want %+v and %q", run, err, s.matches(t), tt.second, tt.afterSecond)
				}
			}
			if got := len(mock.Codes()); got != tt.games {
				t.Errorf("games at CGE = %d, want %d", got, tt.games)
			}
		})
	}
}

func TestRunPulseGamesRecordsFailureCodeAndBarsRefusedPlayer(t *testing.T) {
	t.Run("expansion_missing blocks refused player for mix and expansion seasons only", func(t *testing.T) {
		s := queuedSlot(t, []string{"ann", "benny"}, "ann", "benny")
		s.launch(t, s.atLaunch)
		// Re-queue benny for the next slot before CGE refuses their launch so we verify removal.
		nextOpen := s.atLaunch.Add(5 * time.Minute)
		if err := s.p.JoinPulseQueue(context.Background(), s.sessions["benny"], []string{"1v1"}, nil, nil, false, true, false, nextOpen); err != nil {
			t.Fatalf("JoinPulseQueue next slot: %v", err)
		}
		mock := cge.NewMockClient(func() time.Time { return s.atLaunch })
		mock.BlockPlayer(s.b.n("benny"), "expansion_missing")

		if run, err := s.a.RunPulseGames(context.Background(), mock, s.atLaunch); err != nil || run.Failed != 1 {
			t.Fatalf("RunPulseGames = %+v, %v; want Failed=1", run, err)
		}
		gotCodes := rowsOf(t, s.pool, "SELECT coalesce(failure_code, 'none') FROM pulse_matches ORDER BY match_id")
		if !slices.Equal(gotCodes, []string{"expansion_missing"}) {
			t.Errorf("failure_code = %v, want [expansion_missing]", gotCodes)
		}
		blocks := rowsOf(t, s.pool, "SELECT m.tta_name || ' ' || b.reason || ' ' || b.card_set FROM pulse_cge_blocks b JOIN members m USING (member_id)")
		if want := []string{s.b.n("benny") + " expansion_missing mix"}; !slices.Equal(blocks, want) {
			t.Errorf("pulse_cge_blocks = %v, want %v", blocks, want)
		}
		remaining := rowsOf(t, s.pool, "SELECT m.tta_name FROM pulse_queue_entries q JOIN pulse_slots sl USING (slot_id) JOIN members m USING (member_id) WHERE sl.state IN ('open', 'ready_check')")
		if len(remaining) != 0 {
			t.Errorf("remaining queue entries = %v, want none", remaining)
		}
		q, err := s.p.MyPulseQueue(context.Background(), s.sessions["benny"], nextOpen)
		if err != nil {
			t.Fatalf("MyPulseQueue(benny): %v", err)
		}
		if q.CGEBlockReason == nil || *q.CGEBlockReason != "expansion_missing" {
			t.Errorf("benny CGEBlockReason = %v, want expansion_missing", q.CGEBlockReason)
		}
		annQ, err := s.p.MyPulseQueue(context.Background(), s.sessions["ann"], nextOpen)
		if err != nil {
			t.Fatalf("MyPulseQueue(ann): %v", err)
		}
		if annQ.CGEBlockReason != nil {
			t.Errorf("ann CGEBlockReason = %v, want nil", annQ.CGEBlockReason)
		}
		if err := s.p.JoinPulseQueue(context.Background(), s.sessions["benny"], []string{"1v1"}, nil, nil, false, true, false, nextOpen); !errors.Is(err, ErrPulseCGEBlocked) {
			t.Errorf("JoinPulseQueue(benny) in mix season = %v, want ErrPulseCGEBlocked", err)
		}
		// Switching the active season to original should allow the player again.
		exec(t, s.pool, "original card set", "UPDATE pulse_seasons SET card_set = 'original'")
		if qOrig, err := s.p.MyPulseQueue(context.Background(), s.sessions["benny"], nextOpen); err != nil || qOrig.CGEBlockReason != nil {
			t.Errorf("MyPulseQueue(benny) in original season = %v, %v; want nil block", qOrig.CGEBlockReason, err)
		}
		if err := s.p.JoinPulseQueue(context.Background(), s.sessions["benny"], []string{"1v1"}, nil, nil, false, true, false, nextOpen); err != nil {
			t.Errorf("JoinPulseQueue(benny) in original season = %v, want nil", err)
		}
		// Public match reader must surface FailureCode.
		reader := NewRatingsReader(s.pool)
		matches, err := reader.PulseMatches(context.Background(), "s1", "", 10, nextOpen)
		if err != nil || len(matches) != 1 || matches[0].FailureCode == nil || *matches[0].FailureCode != "expansion_missing" {
			t.Errorf("PulseMatches FailureCode = %+v, %v; want expansion_missing", matches, err)
		}
	})

	t.Run("timeout records failure_code timeout and blocks nobody", func(t *testing.T) {
		s := queuedSlot(t, []string{"ann", "benny"}, "ann", "benny")
		s.launch(t, s.atLaunch)
		mock := cge.NewMockClient(func() time.Time { return s.atLaunch })
		mock.FailNext("start", errors.New("timeout"))
		if _, err := s.a.RunPulseGames(context.Background(), mock, s.atLaunch); err != nil {
			t.Fatalf("first RunPulseGames: %v", err)
		}
		if run, err := s.a.RunPulseGames(context.Background(), mock, s.atLaunch.Add(6*time.Minute)); err != nil || run.Failed != 1 {
			t.Fatalf("second RunPulseGames = %+v, %v; want Failed=1", run, err)
		}
		gotCodes := rowsOf(t, s.pool, "SELECT coalesce(failure_code, 'none') FROM pulse_matches ORDER BY match_id")
		if !slices.Equal(gotCodes, []string{"timeout"}) {
			t.Errorf("failure_code = %v, want [timeout]", gotCodes)
		}
		if blocks := rowsOf(t, s.pool, "SELECT member_id::text FROM pulse_cge_blocks"); len(blocks) != 0 {
			t.Errorf("pulse_cge_blocks = %v, want empty", blocks)
		}
	})

	t.Run("opaque expansion_missing message uses prior started mix match history", func(t *testing.T) {
		s := queuedSlot(t, []string{"ann", "benny"}, "ann", "benny")
		// Give ann a prior running mix game accepted by CGE so only benny lacks expansion history.
		exec(t, s.pool, "ann prior running mix match", `
			WITH m AS (
				INSERT INTO pulse_matches (season_id, slot_id, mode, reference, cge_game_code, game_name, state, created_at, started_at)
				SELECT se.season_id, sl.slot_id, '1v1', 'prior-running-1', 'PRIOR01', 'Prior', 'running', $1, $1
				FROM pulse_seasons se, pulse_slots sl LIMIT 1
				RETURNING match_id
			)
			INSERT INTO pulse_match_players (match_id, seat, player_id)
			SELECT m.match_id, 1, mem.player_id FROM m, members mem WHERE mem.tta_name = $2`, s.atOpen.Add(-time.Hour), s.b.n("ann"))
		s.launch(t, s.atLaunch)
		mock := cge.NewMockClient(func() time.Time { return s.atLaunch })
		mock.FailNext("create", &cge.APIError{Status: http.StatusUnprocessableEntity, Code: "expansion_missing", Message: "a player lacks the expansion"})
		if run, err := s.a.RunPulseGames(context.Background(), mock, s.atLaunch); err != nil || run.Failed != 1 {
			t.Fatalf("RunPulseGames = %+v, %v; want Failed=1", run, err)
		}
		blocks := rowsOf(t, s.pool, "SELECT m.tta_name || ' ' || b.reason FROM pulse_cge_blocks b JOIN members m USING (member_id)")
		if want := []string{s.b.n("benny") + " expansion_missing"}; !slices.Equal(blocks, want) {
			t.Errorf("pulse_cge_blocks = %v, want %v", blocks, want)
		}
	})

	t.Run("member banned or CGE-blocked after clicking ready is skipped at launch", func(t *testing.T) {
		s := queuedSlot(t, []string{"ann", "benny", "cat"}, "ann", "benny", "cat")
		exec(t, s.pool, "ban benny after ready", "UPDATE members SET banned = true, ban_reason = 'paused', banned_at = $2 WHERE tta_name = $1", s.b.n("benny"), s.atReady)
		exec(t, s.pool, "block cat after ready", "INSERT INTO pulse_cge_blocks (member_id, reason, card_set) SELECT member_id, 'expansion_missing', 'mix' FROM members WHERE tta_name = $1", s.b.n("cat"))
		if made := s.launch(t, s.atLaunch); made != 0 {
			t.Fatalf("matches made = %d, want 0: benny is banned and cat is CGE-blocked", made)
		}
		if got := s.matches(t); len(got) != 0 {
			t.Errorf("matches = %v, want none", got)
		}
	})
}

func TestRunPulseGamesRematchesDisplacedPlayerWithOddOneOut(t *testing.T) {
	s := queuedSlot(t, []string{"ann", "benny", "cat"}, "ann", "benny", "cat")
	// Give cat auto_requeue so we verify the carry-over entry is removed once rematched.
	exec(t, s.pool, "cat auto_requeue", "UPDATE pulse_queue_entries SET auto_requeue = true WHERE member_id = (SELECT member_id FROM members WHERE tta_name = $1)", s.b.n("cat"))
	if made := s.launch(t, s.atLaunch); made != 1 {
		t.Fatalf("matches made = %d, want 1", made)
	}
	seated := rowsOf(t, s.pool, "SELECT p.name FROM pulse_match_players mp JOIN players p USING (player_id) ORDER BY mp.seat")
	if len(seated) != 2 {
		t.Fatalf("seated = %v, want 2 players", seated)
	}
	blockedName := seated[0]
	innocentName := seated[1]
	var oddName string
	for _, n := range []string{s.b.n("ann"), s.b.n("benny"), s.b.n("cat")} {
		if n != blockedName && n != innocentName {
			oddName = n
			break
		}
	}
	if oddName == "" {
		t.Fatalf("could not identify odd-one-out from seated %v", seated)
	}

	mock := cge.NewMockClient(func() time.Time { return s.atLaunch })
	mock.BlockPlayer(blockedName, "expansion_missing")

	run, err := s.a.RunPulseGames(context.Background(), mock, s.atLaunch)
	if err != nil {
		t.Fatalf("RunPulseGames: %v", err)
	}
	if run.Failed != 1 || run.Started != 1 {
		t.Fatalf("RunPulseGames = %+v, want Failed=1 and Started=1 in the same run", run)
	}
	states := rowsOf(t, s.pool, "SELECT state || ' ' || coalesce(failure_code, 'none') FROM pulse_matches ORDER BY match_id")
	if want := []string{"failed expansion_missing", "running none"}; !slices.Equal(states, want) {
		t.Errorf("match states = %v, want %v", states, want)
	}
	rematched := rowsOf(t, s.pool, `
		SELECT p.name FROM pulse_matches m
		JOIN pulse_match_players mp USING (match_id)
		JOIN players p USING (player_id)
		WHERE m.state = 'running'
		ORDER BY p.name`)
	wantRematched := []string{innocentName, oddName}
	slices.Sort(wantRematched)
	if !slices.Equal(rematched, wantRematched) {
		t.Errorf("rematched players = %v, want %v", rematched, wantRematched)
	}
	if prios := rowsOf(t, s.pool, "SELECT member_id::text FROM pulse_sitout_priority"); len(prios) != 0 {
		t.Errorf("pulse_sitout_priority = %v, want empty after rematch", prios)
	}
	if carried := rowsOf(t, s.pool, "SELECT m.tta_name FROM pulse_queue_entries q JOIN pulse_slots sl USING (slot_id) JOIN members m USING (member_id) WHERE sl.state IN ('open', 'ready_check')"); len(carried) != 0 {
		t.Errorf("carried-over entries = %v, want empty after rematch", carried)
	}

	blocks, err := s.a.ListAdminPulseBlocks(context.Background())
	if err != nil || len(blocks) != 1 || blocks[0].Player != blockedName || blocks[0].Reason != "expansion_missing" {
		t.Fatalf("ListAdminPulseBlocks = %+v, %v; want one block for %s", blocks, err, blockedName)
	}
	unblocked, err := s.a.DeleteAdminPulseBlock(context.Background(), blocks[0].MemberID)
	if err != nil || unblocked != blockedName {
		t.Fatalf("DeleteAdminPulseBlock = %q, %v; want %q", unblocked, err, blockedName)
	}
	if _, err := s.a.DeleteAdminPulseBlock(context.Background(), blocks[0].MemberID); !errors.Is(err, ErrPulseBlockNotFound) {
		t.Errorf("second DeleteAdminPulseBlock = %v, want ErrPulseBlockNotFound", err)
	}
	var blockedSession []byte
	for raw, sess := range s.sessions {
		if s.b.n(raw) == blockedName {
			blockedSession = sess
			break
		}
	}
	if err := s.p.JoinPulseQueue(context.Background(), blockedSession, []string{"1v1"}, nil, nil, false, true, false, s.atLaunch.Add(5*time.Minute)); err != nil {
		t.Errorf("JoinPulseQueue after unblock = %v, want nil", err)
	}
}

func TestRunPulseGamesDisplacesInnocentPlayerWhenNoOddOneOut(t *testing.T) {
	s := queuedSlot(t, []string{"ann", "benny"}, "ann", "benny")
	exec(t, s.pool, "ann auto_requeue", "UPDATE pulse_queue_entries SET auto_requeue = true WHERE member_id = (SELECT member_id FROM members WHERE tta_name = $1)", s.b.n("ann"))
	if made := s.launch(t, s.atLaunch); made != 1 {
		t.Fatalf("matches made = %d, want 1", made)
	}
	mock := cge.NewMockClient(func() time.Time { return s.atLaunch })
	mock.BlockPlayer(s.b.n("benny"), "expansion_missing")

	run, err := s.a.RunPulseGames(context.Background(), mock, s.atLaunch)
	if err != nil {
		t.Fatalf("RunPulseGames: %v", err)
	}
	if run.Failed != 1 || run.Started != 0 {
		t.Fatalf("RunPulseGames = %+v, want Failed=1 and Started=0", run)
	}
	if got := s.matches(t); !slices.Equal(got, []string{"failed none none"}) {
		t.Errorf("matches = %v, want one failed match only", got)
	}
	prios := rowsOf(t, s.pool, "SELECT m.tta_name || ' ' || sp.missed_count FROM pulse_sitout_priority sp JOIN members m USING (member_id)")
	if want := []string{s.b.n("ann") + " 1"}; !slices.Equal(prios, want) {
		t.Errorf("pulse_sitout_priority = %v, want %v", prios, want)
	}
	carried := rowsOf(t, s.pool, "SELECT m.tta_name FROM pulse_queue_entries q JOIN pulse_slots sl USING (slot_id) JOIN members m USING (member_id) WHERE sl.state IN ('open', 'ready_check')")
	if want := []string{s.b.n("ann")}; !slices.Equal(carried, want) {
		t.Errorf("carried-over entries = %v, want %v", carried, want)
	}
}

func TestRunPulseGamesRecordsWhatCGESaysOfAGame(t *testing.T) {
	s := queuedSlot(t, []string{"ann", "benny"}, "ann", "benny")
	s.launch(t, s.atLaunch)
	mock := cge.NewMockClient(func() time.Time { return s.atLaunch })
	ctx := context.Background()
	if run, err := s.a.RunPulseGames(ctx, mock, s.atLaunch); err != nil || run.Started != 1 {
		t.Fatalf("starting = %+v, %v", run, err)
	}

	if got := s.matches(t); !slices.Equal(got, []string{"running MOCK0001 A"}) {
		t.Errorf("a running game = %v, want its age recorded", got)
	}
	if run, err := s.a.RunPulseGames(ctx, mock, s.atLaunch.Add(2*time.Minute)); err != nil || run.Updated != 0 {
		t.Errorf("a game that has not changed = %+v, %v; want nothing written", run, err)
	}

	finished, won, lost, first, second := "finished", 195, 162, 1, 2
	if err := mock.FinishGame("MOCK0001", []cge.ManagedGamePlayer{
		{Seat: 1, Result: &finished, Standing: &first, Score: &won}, {Seat: 2, Result: &finished, Standing: &second, Score: &lost}}); err != nil {
		t.Fatalf("FinishGame: %v", err)
	}
	if run, err := s.a.RunPulseGames(ctx, mock, s.atLaunch.Add(30*time.Minute)); err != nil || run.Updated != 1 || !slices.Equal(s.matches(t), []string{"finished MOCK0001 IV"}) {
		t.Errorf("a finished game = %+v, %v, matches %v; want finished in age IV", run, err, s.matches(t))
	}
	seats := rowsOf(t, s.pool, "SELECT seat || ' ' || result || ' ' || standing || ' ' || score FROM pulse_match_players ORDER BY seat")
	if want := []string{"1 finished 1 195", "2 finished 2 162"}; !slices.Equal(seats, want) {
		t.Errorf("seats = %v, want %v", seats, want)
	}
	if run, err := s.a.RunPulseGames(ctx, mock, s.atLaunch.Add(31*time.Minute)); err != nil || run != (PulseGamesRun{}) {
		t.Errorf("with no match open = %+v, %v; want nothing done", run, err)
	}
}

func TestRunPulseGamesCancelsAGameRunningOverTwelveHours(t *testing.T) {
	s := queuedSlot(t, []string{"ann", "benny"}, "ann", "benny")
	s.launch(t, s.atLaunch)
	mock := cge.NewMockClient(func() time.Time { return s.atLaunch })
	ctx := context.Background()
	if run, err := s.a.RunPulseGames(ctx, mock, s.atLaunch); err != nil || run.Started != 1 {
		t.Fatalf("starting = %+v, %v", run, err)
	}
	if _, err := s.a.RunPulseGames(ctx, mock, s.atLaunch.Add(13*time.Hour)); err != nil || !slices.Equal(s.matches(t), []string{"cancelled MOCK0001 A"}) {
		t.Errorf("after thirteen hours: %v, matches %v; want the match cancelled", err, s.matches(t))
	}
	if g, _ := mock.GetGame(ctx, "MOCK0001"); g.State != "cancelled" {
		t.Errorf("the game at CGE is %s, want cancelled", g.State)
	}
}

func TestLaunchingASlotPairsCalibratedPlayersByPulseRating(t *testing.T) {
	// Distinct name lengths because pulseMember keys its Discord snowflake on len(name).
	s := queuedSlot(t, []string{"ann", "benny", "cora", "darius"}, "ann", "benny", "cora", "darius")
	ctx := context.Background()

	// Give everyone misleading community 2p ratings where ann/benny tie and cora/darius are inverted.
	run := publishedRun(t, s.pool)
	makeCurrent(t, s.pool, run)
	addRating(t, s.pool, run, "glicko2_daneo_continuous", 2, s.b.n("ann"), nil, 1400)
	addRating(t, s.pool, run, "glicko2_daneo_continuous", 2, s.b.n("benny"), nil, 1400)
	addRating(t, s.pool, run, "glicko2_daneo_continuous", 2, s.b.n("cora"), nil, 1150)
	addRating(t, s.pool, run, "glicko2_daneo_continuous", 2, s.b.n("darius"), nil, 1850)

	// Calibrate ann and cora high (5-0) and benny and darius low (0-5) across 3 distinct opponents each
	// so all four meet the x/5* opponent-variety threshold.
	var seasonID int64
	if err := s.pool.QueryRow(ctx, `SELECT season_id FROM pulse_seasons WHERE slug = 's1'`).Scan(&seasonID); err != nil {
		t.Fatalf("read season_id: %v", err)
	}
	annID := playerID(t, s.pool, s.b.n("ann"))
	bennyID := playerID(t, s.pool, s.b.n("benny"))
	coraID := playerID(t, s.pool, s.b.n("cora"))
	dariusID := playerID(t, s.pool, s.b.n("darius"))
	pulseMember(t, s.a, s.p, s.b, "sparone")
	pulseMember(t, s.a, s.p, s.b, "spartwos")
	pulseMember(t, s.a, s.p, s.b, "sparthre")
	spar1ID := playerID(t, s.pool, s.b.n("sparone"))
	spar2ID := playerID(t, s.pool, s.b.n("spartwos"))
	spar3ID := playerID(t, s.pool, s.b.n("sparthre"))
	var pastSlotID int64
	if err := s.pool.QueryRow(ctx, `
		INSERT INTO pulse_slots (season_id, starts_at, state)
		VALUES ($1, $2, 'launched') RETURNING slot_id`, seasonID, s.atOpen.Add(-12*time.Hour)).Scan(&pastSlotID); err != nil {
		t.Fatalf("insert past slot: %v", err)
	}
	calGames := [][2]int64{
		{annID, bennyID},
		{annID, bennyID},
		{annID, spar1ID},
		{annID, spar1ID},
		{annID, spar2ID},
		{coraID, dariusID},
		{coraID, dariusID},
		{coraID, spar1ID},
		{coraID, spar1ID},
		{coraID, spar3ID},
		{spar1ID, bennyID},
		{spar1ID, bennyID},
		{spar2ID, bennyID},
		{spar1ID, dariusID},
		{spar1ID, dariusID},
		{spar3ID, dariusID},
	}
	for i, g := range calGames {
		finishedAt := s.atOpen.Add(-time.Duration(18-i) * time.Hour)
		var matchID int64
		if err := s.pool.QueryRow(ctx, `
			INSERT INTO pulse_matches (season_id, slot_id, reference, game_name, mode, state, created_at, finished_at)
			VALUES ($1, $2, 'pulse-cal-' || $4::int::text, 'Pulse 1v1', '1v1', 'finished', $3, $3) RETURNING match_id`, seasonID, pastSlotID, finishedAt, i).Scan(&matchID); err != nil {
			t.Fatalf("insert finished match %d: %v", i, err)
		}
		exec(t, s.pool, "match seats", `
			INSERT INTO pulse_match_players (match_id, player_id, seat, result, standing, score)
			VALUES ($1, $2, 1, 'finished', 1, 200), ($1, $3, 2, 'finished', 2, 150)`, matchID, g[0], g[1])
	}

	if made := s.launch(t, s.atLaunch); made != 2 {
		t.Fatalf("matches made = %d, want 2", made)
	}

	// Because ann and cora are calibrated high and benny and darius low in Pulse,
	// ann must pair with cora and benny with darius regardless of community ratings.
	pairs := rowsOf(t, s.pool, `
		SELECT string_agg(p.name, ' vs ' ORDER BY p.name)
		FROM pulse_matches m
		JOIN pulse_match_players mp USING (match_id)
		JOIN players p USING (player_id)
		WHERE m.state = 'prepared'
		GROUP BY m.match_id
		ORDER BY 1`)
	want := []string{
		s.b.n("ann") + " vs " + s.b.n("cora"),
		s.b.n("benny") + " vs " + s.b.n("darius"),
	}
	if !slices.Equal(pairs, want) {
		t.Errorf("prepared pairs = %v, want %v (calibrated Pulse ratings govern pairing)", pairs, want)
	}
}

func TestLaunchingASlotIgnoresCommunityRatingsAndPrioritisesWaitTimeWhenUncalibrated(t *testing.T) {
	// Distinct name lengths because pulseMember keys its Discord snowflake on len(name).
	s := queuedSlot(t, []string{"ann", "benny", "cora"}, "ann", "benny", "cora")
	run := publishedRun(t, s.pool)
	makeCurrent(t, s.pool, run)
	addRating(t, s.pool, run, "glicko2_daneo_continuous", 2, s.b.n("ann"), nil, 1200)
	addRating(t, s.pool, run, "glicko2_daneo_continuous", 2, s.b.n("benny"), nil, 1900)
	addRating(t, s.pool, run, "glicko2_daneo_continuous", 2, s.b.n("cora"), nil, 1905)

	// Stagger join times so ann and benny waited longest; cora joined last and asks to stay queued.
	annJoin := s.atOpen
	bennyJoin := s.atOpen.Add(15 * time.Minute)
	coraJoin := s.atOpen.Add(16 * time.Minute)
	exec(t, s.pool, "ann joined_at", "UPDATE pulse_queue_entries SET joined_at = $2 WHERE member_id = (SELECT member_id FROM members WHERE tta_name = $1)", s.b.n("ann"), annJoin)
	exec(t, s.pool, "benny joined_at", "UPDATE pulse_queue_entries SET joined_at = $2 WHERE member_id = (SELECT member_id FROM members WHERE tta_name = $1)", s.b.n("benny"), bennyJoin)
	exec(t, s.pool, "cora joined_at and auto_requeue", "UPDATE pulse_queue_entries SET joined_at = $2, auto_requeue = true WHERE member_id = (SELECT member_id FROM members WHERE tta_name = $1)", s.b.n("cora"), coraJoin)

	if made := s.launch(t, s.atLaunch); made != 1 {
		t.Fatalf("matches made = %d, want 1", made)
	}

	pairs := rowsOf(t, s.pool, `
		SELECT string_agg(p.name, ' vs ' ORDER BY p.name)
		FROM pulse_matches m
		JOIN pulse_match_players mp USING (match_id)
		JOIN players p USING (player_id)
		WHERE m.state = 'prepared'
		GROUP BY m.match_id`)
	wantPairs := []string{s.b.n("ann") + " vs " + s.b.n("benny")}
	if !slices.Equal(pairs, wantPairs) {
		t.Errorf("prepared pairs = %v, want %v (community ratings ignored, earliest joiners paired)", pairs, wantPairs)
	}

	// Verify cora's carried-over queue entry preserves her original joined_at timestamp.
	var carriedJoinedAt time.Time
	if err := s.pool.QueryRow(context.Background(), `
		SELECT q.joined_at
		FROM pulse_queue_entries q
		JOIN members m USING (member_id)
		WHERE m.tta_name = $1`, s.b.n("cora")).Scan(&carriedJoinedAt); err != nil {
		t.Fatalf("read carried-over joined_at: %v", err)
	}
	if !carriedJoinedAt.Equal(coraJoin) {
		t.Errorf("carried-over joined_at = %v, want %v (preserved original wait time)", carriedJoinedAt, coraJoin)
	}
}

func TestLaunchingAnOddSlotGivesTheLeftOutPlayerPriorityNextTime(t *testing.T) {
	// Distinct name lengths because pulseMember keys its Discord snowflake on len(name).
	s := queuedSlot(t, []string{"ann", "benny", "cora"}, "ann", "benny", "cora")
	exec(t, s.pool, "ann joined first", "UPDATE pulse_queue_entries SET joined_at = $2 WHERE member_id = (SELECT member_id FROM members WHERE tta_name = $1)", s.b.n("ann"), s.atOpen)
	exec(t, s.pool, "benny joined second", "UPDATE pulse_queue_entries SET joined_at = $2 WHERE member_id = (SELECT member_id FROM members WHERE tta_name = $1)", s.b.n("benny"), s.atOpen.Add(5*time.Minute))
	exec(t, s.pool, "cora joined last", "UPDATE pulse_queue_entries SET joined_at = $2 WHERE member_id = (SELECT member_id FROM members WHERE tta_name = $1)", s.b.n("cora"), s.atOpen.Add(15*time.Minute))

	if made := s.launch(t, s.atLaunch); made != 1 {
		t.Fatalf("first slot matches made = %d, want 1", made)
	}
	waiting := rowsOf(t, s.pool, `SELECT m.tta_name || ' ' || sp.missed_count FROM pulse_sitout_priority sp JOIN members m USING (member_id)`)
	if want := []string{s.b.n("cora") + " 1"}; !slices.Equal(waiting, want) {
		t.Fatalf("sitout priority after first slot = %v, want %v", waiting, want)
	}
	coraQueue, err := s.p.MyPulseQueue(context.Background(), s.sessions["cora"], s.atLaunch.Add(time.Minute))
	if err != nil {
		t.Fatalf("MyPulseQueue(cora): %v", err)
	}
	if coraQueue.SitoutPriority != 1 || coraQueue.LastSitoutAt == nil {
		t.Errorf("cora MyPulseQueue sitout = (%d, %v), want (1, non-nil)", coraQueue.SitoutPriority, coraQueue.LastSitoutAt)
	}

	// All three re-queue for the next slot 30 minutes later, ann earliest, benny middle, cora latest:
	// cora's sit-out priority beats join order, and ann beats benny by wait time, so benny sits out.
	ctx := context.Background()
	nextOpen := s.atOpen.Add(30 * time.Minute)
	nextReady := s.atReady.Add(30 * time.Minute)
	nextLaunch := s.atLaunch.Add(30 * time.Minute)
	for i, name := range []string{"ann", "benny", "cora"} {
		if err := s.p.JoinPulseQueue(ctx, s.sessions[name], []string{"1v1"}, nil, nil, false, true, false, nextOpen.Add(time.Duration(i*5)*time.Minute)); err != nil {
			t.Fatalf("JoinPulseQueue(%s): %v", name, err)
		}
		if err := s.p.MarkPulseReady(ctx, s.sessions[name], nextReady); err != nil {
			t.Fatalf("MarkPulseReady(%s): %v", name, err)
		}
	}
	if made := s.launch(t, nextLaunch); made != 1 {
		t.Fatalf("second slot matches made = %d, want 1", made)
	}
	waitingAfter := rowsOf(t, s.pool, `SELECT m.tta_name || ' ' || sp.missed_count FROM pulse_sitout_priority sp JOIN members m USING (member_id)`)
	if want := []string{s.b.n("benny") + " 1"}; !slices.Equal(waitingAfter, want) {
		t.Errorf("sitout priority after second slot = %v, want %v (cora cleared, ann beats benny by wait time)", waitingAfter, want)
	}
}

func TestLaunchingEmptySlotsBuildsGradualPriorityAndExpires(t *testing.T) {
	// Distinct name lengths because pulseMember keys its Discord snowflake on len(name).
	s := queuedSlot(t, []string{"ann"}, "ann")
	ctx := context.Background()

	// Slot 1: ann is alone and ready -> empty_count = 1, missed_count = 0, no odd-one-out modal notice.
	if made := s.launch(t, s.atLaunch); made != 0 {
		t.Fatalf("slot 1 matches made = %d, want 0", made)
	}
	got1 := rowsOf(t, s.pool, `SELECT m.tta_name || ' ' || sp.missed_count || ' ' || sp.empty_count FROM pulse_sitout_priority sp JOIN members m USING (member_id)`)
	if want := []string{s.b.n("ann") + " 0 1"}; !slices.Equal(got1, want) {
		t.Fatalf("after slot 1 = %v, want %v", got1, want)
	}
	q1, err := s.p.MyPulseQueue(ctx, s.sessions["ann"], s.atLaunch.Add(time.Minute))
	if err != nil {
		t.Fatalf("MyPulseQueue(ann): %v", err)
	}
	if q1.SitoutPriority != 0 {
		t.Errorf("MyPulseQueue(ann) SitoutPriority = %d, want 0 for empty slot", q1.SitoutPriority)
	}

	// Slot 2 (30 min later): ann is still alone -> empty_count increments to 2.
	s2Open := s.atOpen.Add(30 * time.Minute)
	s2Ready := s.atReady.Add(30 * time.Minute)
	s2Launch := s.atLaunch.Add(30 * time.Minute)
	if err := s.p.JoinPulseQueue(ctx, s.sessions["ann"], []string{"1v1"}, nil, nil, false, true, false, s2Open); err != nil {
		t.Fatalf("slot 2 JoinPulseQueue(ann): %v", err)
	}
	if err := s.p.MarkPulseReady(ctx, s.sessions["ann"], s2Ready); err != nil {
		t.Fatalf("slot 2 MarkPulseReady(ann): %v", err)
	}
	if made := s.launch(t, s2Launch); made != 0 {
		t.Fatalf("slot 2 matches made = %d, want 0", made)
	}
	got2 := rowsOf(t, s.pool, `SELECT m.tta_name || ' ' || sp.missed_count || ' ' || sp.empty_count FROM pulse_sitout_priority sp JOIN members m USING (member_id)`)
	if want := []string{s.b.n("ann") + " 0 2"}; !slices.Equal(got2, want) {
		t.Fatalf("after slot 2 = %v, want %v", got2, want)
	}

	// Slot 3 (30 min later): benny and cora are calibrated high (~1700+), while uncalibrated ann is at 1500.
	// With empty_count = 2 (~334 pts), ann must play instead of sitting out behind the tighter pair.
	var seasonID int64
	if err := s.pool.QueryRow(ctx, `SELECT season_id FROM pulse_seasons WHERE slug = 's1'`).Scan(&seasonID); err != nil {
		t.Fatalf("read season_id: %v", err)
	}
	_, bennySess := pulseMember(t, s.a, s.p, s.b, "benny")
	_, coraSess := pulseMember(t, s.a, s.p, s.b, "cora")
	pulseMember(t, s.a, s.p, s.b, "sparone")
	pulseMember(t, s.a, s.p, s.b, "spartwos")
	pulseMember(t, s.a, s.p, s.b, "sparthree")
	pulseMember(t, s.a, s.p, s.b, "sparfourss")
	bennyID := playerID(t, s.pool, s.b.n("benny"))
	coraID := playerID(t, s.pool, s.b.n("cora"))
	spar1ID := playerID(t, s.pool, s.b.n("sparone"))
	spar2ID := playerID(t, s.pool, s.b.n("spartwos"))
	spar3ID := playerID(t, s.pool, s.b.n("sparthree"))
	spar4ID := playerID(t, s.pool, s.b.n("sparfourss"))
	var pastSlotID int64
	if err := s.pool.QueryRow(ctx, `
		INSERT INTO pulse_slots (season_id, starts_at, state)
		VALUES ($1, $2, 'launched') RETURNING slot_id`, seasonID, s.atOpen.Add(-12*time.Hour)).Scan(&pastSlotID); err != nil {
		t.Fatalf("insert past slot: %v", err)
	}
	calGames := [][2]int64{
		{bennyID, spar1ID}, {bennyID, spar1ID},
		{bennyID, spar2ID}, {bennyID, spar2ID},
		{bennyID, spar3ID},
		{coraID, spar1ID}, {coraID, spar1ID},
		{coraID, spar2ID}, {coraID, spar2ID},
		{coraID, spar4ID},
	}
	for i, g := range calGames {
		finishedAt := s.atOpen.Add(-time.Duration(18-i) * time.Hour)
		var matchID int64
		if err := s.pool.QueryRow(ctx, `
			INSERT INTO pulse_matches (season_id, slot_id, reference, game_name, mode, state, created_at, finished_at)
			VALUES ($1, $2, 'pulse-empty-cal-' || $4::int::text, 'Pulse 1v1', '1v1', 'finished', $3, $3) RETURNING match_id`, seasonID, pastSlotID, finishedAt, i).Scan(&matchID); err != nil {
			t.Fatalf("insert finished match %d: %v", i, err)
		}
		exec(t, s.pool, "match seats", `
			INSERT INTO pulse_match_players (match_id, player_id, seat, result, standing, score)
			VALUES ($1, $2, 1, 'finished', 1, 200), ($1, $3, 2, 'finished', 2, 150)`, matchID, g[0], g[1])
	}
	s3Open := s.atOpen.Add(60 * time.Minute)
	s3Ready := s.atReady.Add(60 * time.Minute)
	s3Launch := s.atLaunch.Add(60 * time.Minute)
	for _, sess := range [][]byte{s.sessions["ann"], bennySess, coraSess} {
		if err := s.p.JoinPulseQueue(ctx, sess, []string{"1v1"}, nil, nil, false, true, false, s3Open); err != nil {
			t.Fatalf("slot 3 JoinPulseQueue: %v", err)
		}
		if err := s.p.MarkPulseReady(ctx, sess, s3Ready); err != nil {
			t.Fatalf("slot 3 MarkPulseReady: %v", err)
		}
	}
	if made := s.launch(t, s3Launch); made != 1 {
		t.Fatalf("slot 3 matches made = %d, want 1", made)
	}
	seated := rowsOf(t, s.pool, `SELECT p.name FROM pulse_match_players mp JOIN players p USING (player_id) JOIN pulse_matches m USING (match_id) WHERE m.state = 'prepared' ORDER BY p.name`)
	if !slices.Contains(seated, s.b.n("ann")) {
		t.Errorf("slot 3 seated = %v, want %s included via empty_count=2 priority", seated, s.b.n("ann"))
	}
	if left := rowsOf(t, s.pool, `SELECT m.tta_name FROM pulse_sitout_priority sp JOIN members m USING (member_id) WHERE m.tta_name = '`+s.b.n("ann")+`'`); len(left) != 0 {
		t.Errorf("after slot 3 ann still has sitout_priority row: %v, want deleted", left)
	}

	// Expiry check: stale empty_count = 2 from 3 hours ago resets back to 1 on the next empty slot.
	exec(t, s.pool, "stale empty_count for ann", `
		INSERT INTO pulse_sitout_priority (member_id, missed_count, last_missed_at, empty_count, last_empty_at)
		SELECT member_id, 0, NULL, 2, $2 FROM members WHERE tta_name = $1
		ON CONFLICT (member_id) DO UPDATE SET empty_count = 2, last_empty_at = $2, missed_count = 0, last_missed_at = NULL`,
		s.b.n("ann"), s3Launch.Add(-3*time.Hour))
	s4Open := s.atOpen.Add(90 * time.Minute)
	s4Ready := s.atReady.Add(90 * time.Minute)
	s4Launch := s.atLaunch.Add(90 * time.Minute)
	if err := s.p.JoinPulseQueue(ctx, s.sessions["ann"], []string{"1v1"}, nil, nil, false, true, false, s4Open); err != nil {
		t.Fatalf("slot 4 JoinPulseQueue(ann): %v", err)
	}
	if err := s.p.MarkPulseReady(ctx, s.sessions["ann"], s4Ready); err != nil {
		t.Fatalf("slot 4 MarkPulseReady(ann): %v", err)
	}
	if made := s.launch(t, s4Launch); made != 0 {
		t.Fatalf("slot 4 matches made = %d, want 0", made)
	}
	got4 := rowsOf(t, s.pool, `SELECT m.tta_name || ' ' || sp.empty_count FROM pulse_sitout_priority sp JOIN members m USING (member_id) WHERE m.tta_name = '`+s.b.n("ann")+`'`)
	if want := []string{s.b.n("ann") + " 1"}; !slices.Equal(got4, want) {
		t.Errorf("after stale empty slot = %v, want %v (expired count reset to 1)", got4, want)
	}
}

func TestLoadPulseRematchHistoryCountsOpponentGamesAfter(t *testing.T) {
	s := queuedSlot(t, []string{"ann", "benny", "cora"}, "ann", "benny", "cora")
	ctx := context.Background()
	var seasonID int64
	if err := s.pool.QueryRow(ctx, `SELECT season_id FROM pulse_seasons WHERE slug = 's1'`).Scan(&seasonID); err != nil {
		t.Fatalf("read season_id: %v", err)
	}
	var pastSlotID int64
	if err := s.pool.QueryRow(ctx, `
		INSERT INTO pulse_slots (season_id, starts_at, state)
		VALUES ($1, $2, 'launched') RETURNING slot_id`, seasonID, s.atOpen.Add(-4*time.Hour)).Scan(&pastSlotID); err != nil {
		t.Fatalf("insert past slot: %v", err)
	}
	annPID := playerID(t, s.pool, s.b.n("ann"))
	bennyPID := playerID(t, s.pool, s.b.n("benny"))
	coraPID := playerID(t, s.pool, s.b.n("cora"))
	var annMID, bennyMID, coraMID int64
	if err := s.pool.QueryRow(ctx, `SELECT member_id FROM members WHERE player_id = $1`, annPID).Scan(&annMID); err != nil {
		t.Fatalf("ann member_id: %v", err)
	}
	if err := s.pool.QueryRow(ctx, `SELECT member_id FROM members WHERE player_id = $1`, bennyPID).Scan(&bennyMID); err != nil {
		t.Fatalf("benny member_id: %v", err)
	}
	if err := s.pool.QueryRow(ctx, `SELECT member_id FROM members WHERE player_id = $1`, coraPID).Scan(&coraMID); err != nil {
		t.Fatalf("cora member_id: %v", err)
	}

	// Match 1 (3h ago): ann vs benny (1v1). Match 2 (2h ago): ann vs cora (1v1). Match 3 (1h ago): cancelled ann vs benny.
	// Match 4 (2.5h ago): benny vs cora (1v1), so ann and benny have each played one game since they met.
	add1v1 := func(ref, state string, at time.Time, p1, p2 int64) {
		var mid int64
		if err := s.pool.QueryRow(ctx, `
			INSERT INTO pulse_matches (season_id, slot_id, reference, game_name, mode, state, created_at)
			VALUES ($1, $2, $3, 'Pulse 1v1', '1v1', $4, $5) RETURNING match_id`, seasonID, pastSlotID, ref, state, at).Scan(&mid); err != nil {
			t.Fatalf("insert match %s: %v", ref, err)
		}
		exec(t, s.pool, "seats", `INSERT INTO pulse_match_players (match_id, seat, player_id) VALUES ($1, 1, $2), ($1, 2, $3)`, mid, p1, p2)
	}
	add1v1("hist-1", "finished", s.atLaunch.Add(-3*time.Hour), annPID, bennyPID)
	add1v1("hist-2", "finished", s.atLaunch.Add(-2*time.Hour), annPID, coraPID)
	add1v1("hist-3", "cancelled", s.atLaunch.Add(-1*time.Hour), annPID, bennyPID)
	add1v1("hist-4", "finished", s.atLaunch.Add(-150*time.Minute), bennyPID, coraPID)

	entries := []pulse.Entry{{MemberID: annMID}, {MemberID: bennyMID}, {MemberID: coraMID}}
	history, err := s.a.loadPulseRematchHistory(ctx, entries, []int64{annPID, bennyPID, coraPID}, s.atLaunch)
	if err != nil {
		t.Fatalf("loadPulseRematchHistory: %v", err)
	}
	if got, ok := history[pulse.NewPairKey(annMID, bennyMID)]; !ok || got.GamesAfter != 1 || got.Age != 3*time.Hour {
		t.Errorf("ann vs benny = %+v (ok=%v), want GamesAfter=1 Age=3h (cancelled ignored)", got, ok)
	}
	if got, ok := history[pulse.NewPairKey(annMID, coraMID)]; !ok || got.GamesAfter != 0 || got.Age != 2*time.Hour {
		t.Errorf("ann vs cora = %+v (ok=%v), want GamesAfter=0 Age=2h", got, ok)
	}
}

func TestLaunchingASlotNamesGamesWithSeasonModeAndNumber(t *testing.T) {
	s := queuedSlot(t, []string{"ann", "benny"}, "ann", "benny")
	// Seed 2 existing 1v1 matches in season s1 so the next one is #3.
	var seasonID, slotID int64
	if err := s.pool.QueryRow(context.Background(), `SELECT season_id FROM pulse_seasons WHERE slug = 's1'`).Scan(&seasonID); err != nil {
		t.Fatalf("read season_id: %v", err)
	}
	if err := s.pool.QueryRow(context.Background(), `
		INSERT INTO pulse_slots (season_id, starts_at, state)
		VALUES ($1, $2, 'launched') RETURNING slot_id`, seasonID, s.atOpen.Add(-2*time.Hour)).Scan(&slotID); err != nil {
		t.Fatalf("insert past slot: %v", err)
	}
	for _, ref := range []string{"prior-1", "prior-2"} {
		exec(t, s.pool, "prior match", `
			INSERT INTO pulse_matches (season_id, slot_id, mode, reference, game_name, state, created_at)
			VALUES ($1, $2, '1v1', $3, 'Pulse 1v1', 'finished', $4)`, seasonID, slotID, ref, s.atOpen.Add(-2*time.Hour))
	}

	if made := s.launch(t, s.atLaunch); made != 1 {
		t.Fatalf("matches made = %d, want 1", made)
	}

	got := rowsOf(t, s.pool, `SELECT game_name FROM pulse_matches WHERE reference NOT LIKE 'prior-%'`)
	want := pulse.FormatGameName("Season 1", pulse.Match1v1, 3, []pulse.SeatedPlayer{
		{Name: s.b.n("ann")},
		{Name: s.b.n("benny")},
	})
	// Seating order may swap players randomly, so accept either order.
	wantAlt := pulse.FormatGameName("Season 1", pulse.Match1v1, 3, []pulse.SeatedPlayer{
		{Name: s.b.n("benny")},
		{Name: s.b.n("ann")},
	})
	if len(got) != 1 || (got[0] != want && got[0] != wantAlt) {
		t.Errorf("launched game_name = %v, want %q or %q", got, want, wantAlt)
	}
}

func TestLaunchingASlotPutsFrequentTimeoutPlayerLast(t *testing.T) {
	// Distinct name lengths because pulseMember keys its Discord snowflake on len(name).
	s := queuedSlot(t, []string{"ann", "benny", "cora"}, "ann", "benny", "cora")
	ctx := context.Background()

	var seasonID, pastSlotID int64
	if err := s.pool.QueryRow(ctx, `SELECT season_id FROM pulse_seasons WHERE slug = 's1'`).Scan(&seasonID); err != nil {
		t.Fatalf("read season_id: %v", err)
	}
	if err := s.pool.QueryRow(ctx, `INSERT INTO pulse_slots (season_id, starts_at, state) VALUES ($1, $2, 'launched') RETURNING slot_id`,
		seasonID, s.atOpen.Add(-4*time.Hour)).Scan(&pastSlotID); err != nil {
		t.Fatalf("insert past slot: %v", err)
	}
	annPID := playerID(t, s.pool, s.b.n("ann"))
	for i, ref := range []string{"to-launch-1", "to-launch-2"} {
		var matchID int64
		if err := s.pool.QueryRow(ctx, `
			INSERT INTO pulse_matches (season_id, slot_id, mode, reference, game_name, state, created_at, finished_at)
			VALUES ($1, $2, '1v1', $3, 'Past Timeout', 'finished', $4, $4) RETURNING match_id`,
			seasonID, pastSlotID, ref, s.atOpen.Add(-time.Duration(3-i)*time.Hour)).Scan(&matchID); err != nil {
			t.Fatalf("insert match %s: %v", ref, err)
		}
		exec(t, s.pool, "timed_out seat", `INSERT INTO pulse_match_players (match_id, player_id, seat, result) VALUES ($1, $2, 1, 'timed_out')`, matchID, annPID)
	}

	// Give ann earliest joined_at and banked sit-out priority; ann must still sit out and gain no new priority.
	exec(t, s.pool, "ann earliest", "UPDATE pulse_queue_entries SET joined_at = $2 WHERE member_id = (SELECT member_id FROM members WHERE tta_name = $1)", s.b.n("ann"), s.atOpen.Add(-20*time.Minute))
	exec(t, s.pool, "ann banked sitout", `
		INSERT INTO pulse_sitout_priority (member_id, missed_count, last_missed_at)
		SELECT member_id, 3, $2 FROM members WHERE tta_name = $1`, s.b.n("ann"), s.atOpen.Add(-time.Hour))

	if made := s.launch(t, s.atLaunch); made != 1 {
		t.Fatalf("matches made = %d, want 1", made)
	}
	seated := rowsOf(t, s.pool, `
		SELECT p.name FROM pulse_matches m
		JOIN pulse_match_players mp USING (match_id)
		JOIN players p USING (player_id)
		WHERE m.state = 'prepared'
		ORDER BY p.name`)
	wantSeated := []string{s.b.n("benny"), s.b.n("cora")}
	slices.Sort(wantSeated)
	if !slices.Equal(seated, wantSeated) {
		t.Errorf("seated = %v, want %v (frequent-timeout player ann must sit out)", seated, wantSeated)
	}
	// ann's banked missed_count must NOT increment from 3 to 4.
	gotCount := rowsOf(t, s.pool, `SELECT sp.missed_count::text FROM pulse_sitout_priority sp JOIN members m USING (member_id) WHERE m.tta_name = '`+s.b.n("ann")+`'`)
	if !slices.Equal(gotCount, []string{"3"}) {
		t.Errorf("ann missed_count after sitting out = %v, want [3] (flagged player accrues no priority)", gotCount)
	}
}
