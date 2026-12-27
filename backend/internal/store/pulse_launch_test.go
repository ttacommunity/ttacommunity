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
		if err := p.JoinPulseQueue(context.Background(), s.sessions[name], []string{"1v1"}, nil, nil, name == "stayer", s.atOpen); err != nil {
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
	if _, err := a.AddMember(context.Background(), Member{Name: b.n("ann"), DiscordName: b.n("ann_discord"), Zone: "Pacific/Auckland"}); err != nil {
		t.Fatalf("AddMember: %v", err)
	}
	signedIn(t, p, discordID(b.id("100000000000000001"), b.n("ann_discord"), ""), b.n("token"))
	err := p.JoinPulseQueue(context.Background(), tokenHash(b.n("token")), []string{"1v1"}, nil, nil, false, hour.Add(10*time.Minute))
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
	if err := s.p.JoinPulseQueue(context.Background(), s.sessions["cat"], []string{"1v1"}, nil, nil, false, s.atOpen); !errors.Is(err, ErrPulseSlotLocked) {
		t.Errorf("joining the launched slot = %v, want ErrPulseSlotLocked", err)
	}
	if again := s.launch(t, s.atLaunch.Add(10*time.Second)); again != 0 {
		t.Errorf("matches made by a second launch = %d, want none", again)
	}
}

func TestOnlyAReadyMemberWhoAskedToStayIsCarriedToTheNextSlot(t *testing.T) {
	s := queuedSlot(t, []string{"stayer", "benny"}, "stayer")
	if err := s.p.JoinPulseQueue(context.Background(), s.sessions["benny"], []string{"1v1"}, nil, nil, true, s.atOpen); err != nil {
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

	// Give everyone community 2p ratings where ann and benny are tied at 1500, cora is high (1850), darius is low (1150).
	run := publishedRun(t, s.pool)
	makeCurrent(t, s.pool, run)
	addRating(t, s.pool, run, "glicko2_daneo_continuous", 2, s.b.n("ann"), nil, 1400)
	addRating(t, s.pool, run, "glicko2_daneo_continuous", 2, s.b.n("benny"), nil, 1400)
	addRating(t, s.pool, run, "glicko2_daneo_continuous", 2, s.b.n("cora"), nil, 1750)
	addRating(t, s.pool, run, "glicko2_daneo_continuous", 2, s.b.n("darius"), nil, 1050)

	// Calibrate ann (5-0, high Pulse rating) and benny (0-5, low Pulse rating) across 3 distinct opponents each
	// (2 vs each other, 2 vs spar1, 1 vs spar2) so both meet the x/5* opponent-variety threshold.
	var seasonID int64
	if err := s.pool.QueryRow(ctx, `SELECT season_id FROM pulse_seasons WHERE slug = 's1'`).Scan(&seasonID); err != nil {
		t.Fatalf("read season_id: %v", err)
	}
	annID := playerID(t, s.pool, s.b.n("ann"))
	bennyID := playerID(t, s.pool, s.b.n("benny"))
	pulseMember(t, s.a, s.p, s.b, "sparone")
	pulseMember(t, s.a, s.p, s.b, "spartwos")
	spar1ID := playerID(t, s.pool, s.b.n("sparone"))
	spar2ID := playerID(t, s.pool, s.b.n("spartwos"))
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
		{spar1ID, bennyID},
		{spar1ID, bennyID},
		{spar2ID, bennyID},
	}
	for i, g := range calGames {
		finishedAt := s.atOpen.Add(-time.Duration(10-i) * time.Hour)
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

	// Because ann is calibrated high (~1750+) and benny low (~1250-) in Pulse,
	// ann must pair with cora (1850 community) and benny with darius (1150 community).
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
		t.Errorf("prepared pairs = %v, want %v (calibrated Pulse ratings override community ratings)", pairs, want)
	}
}

func TestLaunchingAnOddSlotGivesTheLeftOutPlayerPriorityNextTime(t *testing.T) {
	// Distinct name lengths because pulseMember keys its Discord snowflake on len(name).
	s := queuedSlot(t, []string{"ann", "benny", "cora"}, "ann", "benny", "cora")
	run := publishedRun(t, s.pool)
	makeCurrent(t, s.pool, run)
	addRating(t, s.pool, run, "glicko2_daneo_continuous", 2, s.b.n("ann"), nil, 1500)
	addRating(t, s.pool, run, "glicko2_daneo_continuous", 2, s.b.n("benny"), nil, 1505)
	addRating(t, s.pool, run, "glicko2_daneo_continuous", 2, s.b.n("cora"), nil, 1560)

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

	// All three re-queue for the next slot 30 minutes later: cora must play, ann sits out.
	ctx := context.Background()
	nextOpen := s.atOpen.Add(30 * time.Minute)
	nextReady := s.atReady.Add(30 * time.Minute)
	nextLaunch := s.atLaunch.Add(30 * time.Minute)
	for _, name := range []string{"ann", "benny", "cora"} {
		if err := s.p.JoinPulseQueue(ctx, s.sessions[name], []string{"1v1"}, nil, nil, false, nextOpen); err != nil {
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
	if want := []string{s.b.n("ann") + " 1"}; !slices.Equal(waitingAfter, want) {
		t.Errorf("sitout priority after second slot = %v, want %v (cora cleared, ann now prioritized)", waitingAfter, want)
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

	entries := []pulse.Entry{{MemberID: annMID}, {MemberID: bennyMID}, {MemberID: coraMID}}
	history, err := s.a.loadPulseRematchHistory(ctx, entries, []int64{annPID, bennyPID, coraPID}, s.atLaunch)
	if err != nil {
		t.Fatalf("loadPulseRematchHistory: %v", err)
	}
	if got, ok := history[pulse.NewPairKey(annMID, bennyMID)]; !ok || got.GamesAfter != 0 || got.Age != 3*time.Hour {
		t.Errorf("ann vs benny = %+v (ok=%v), want GamesAfter=0 Age=3h (cancelled ignored)", got, ok)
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
