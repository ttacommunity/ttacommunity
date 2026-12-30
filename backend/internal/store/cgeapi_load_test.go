//go:build integration

package store

import (
	"context"
	"fmt"
	"hash/crc32"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"ttacommunity/backend/internal/cge"
)

// apiPlayer is CGE's player whose login is name, with an id made from it.
func apiPlayer(name string) *cge.Player {
	return &cge.Player{ID: cgeIDFrom(name, name).Subject, Login: name}
}

// apiDone is a seat that finished at standing with score; apiSeat, one with no result yet.
func apiDone(seat int, p *cge.Player, standing, score int) cge.Seat {
	return cge.Seat{Seat: seat, Player: p, Result: "finished", Standing: &standing, Score: &score}
}

func apiSeat(seat int, p *cge.Player) cge.Seat { return cge.Seat{Seat: seat, Player: p} }

// apiGame is a finished game of CGE's, on 2031-03-05.
func apiGame(name, code string, seats ...cge.Seat) cge.Game {
	at := time.Date(2031, 3, 5, 21, 0, 0, 0, time.UTC)
	return cge.Game{Name: name, State: "finished", FinishedAt: &at, ShareCode: code, Players: seats}
}

// apiGroupID is CGE's id for the first group named name of a tournament, among the 10,000 numbers built.num keeps
// for the test.
func apiGroupID(tournament int, name string) int {
	return tournament + 100 + int(crc32.ChecksumIEEE([]byte(name))%9000)
}

// apiAnswer is CGE tournament id, "Snail Cup", with games in one group of one stage.
func apiAnswer(id, stage int, group string, games ...cge.Game) []CGEAPITournament {
	return []CGEAPITournament{{
		Tournament: cge.Tournament{TournamentRef: cge.TournamentRef{ID: id, Name: "Snail Cup"}},
		Stages:     []CGEAPIStage{{StageRef: cge.StageRef{Number: stage}, Groups: []cge.GameGroup{{ID: apiGroupID(id, group), Name: group, Games: games}}}},
	}}
}

// heldGame adds a game of ours named name, in state, to group "Bronze 1" of the test's own Intermezzo season 24,
// which it links to stage 19 of CGE tournament cgeT; its seats are in starting order.
func heldGame(t *testing.T, pool *pgxpool.Pool, b built, cgeT int, name, state string, seats ...Seat) {
	t.Helper()
	addSampleGames(t, pool, game{name, b.n("intermezzo"), "24", "", "Bronze 1", 0, day("2031-03-01")})
	setSeats(t, pool, name, seats...)
	exec(t, pool, "linking the game's group to CGE's and setting its state", `
		WITH g AS (UPDATE games SET state = $2 WHERE name = $1 RETURNING game_id, group_id),
		     s AS (UPDATE seats SET starting_position = seat - 1 WHERE game_id = (SELECT game_id FROM g))
		UPDATE groups SET cge_tournament = $3, cge_stage_number = 19, cge_name = name WHERE group_id = (SELECT group_id FROM g)`, name, state, cgeT)
}

// loadAPI plans and applies answer.
func loadAPI(t *testing.T, pool *pgxpool.Pool, answer []CGEAPITournament) (CGEAPIPlan, CGEAPIApplied) {
	t.Helper()
	ctx := context.Background()
	plan, err := PlanCGEAPI(ctx, pool, answer)
	if err != nil {
		t.Fatalf("PlanCGEAPI: %v", err)
	}
	got, err := ApplyCGEAPI(ctx, pool, answer, plan, time.Date(2031, 3, 6, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("ApplyCGEAPI: %v", err)
	}
	return plan, got
}

// apiGames lists the games of CGE tournament cgeT's groups: name, number, state, CGE's name, code and seats.
func apiGames(t *testing.T, pool *pgxpool.Pool, b built, cgeT int) []string {
	t.Helper()
	rows := rowsOf(t, pool, fmt.Sprintf(`
		SELECT concat_ws(' | ', g.name, g.game_number, g.state, coalesce(g.cge_name, '-'), coalesce(g.share_code, '-'), g.date,
		       (SELECT string_agg(concat_ws(' ', p.name, 'place', s.place, 'culture', s.culture, s.outcome, 'starts', s.starting_position), ', ' ORDER BY s.seat)
		        FROM seats s JOIN players p USING (player_id) WHERE s.game_id = g.game_id))
		FROM games g JOIN groups gr USING (group_id) WHERE gr.cge_tournament = %d ORDER BY g.game_id`, cgeT))
	for i := range rows {
		rows[i] = b.plain(rows[i])
	}
	return rows
}

func TestApplyCGEAPILearnsCGEsIDFromTheSeatOfAMatchedGame(t *testing.T) {
	pool, b := catalogue(t)
	cgeT, name := b.num(19), b.n("Intermezzo S24 - Bronze 1")+" game 1"
	heldGame(t, pool, b, cgeT, name, "played", Seat{b.n("ann"), 200}, Seat{b.n("bob"), 150})
	exec(t, pool, "giving our game its share code", "UPDATE games SET share_code = $2 WHERE name = $1", name, b.code("KALOBE"))
	gone := &cge.Player{ID: apiPlayer(b.n("bob")).ID}

	_, got := loadAPI(t, pool, apiAnswer(cgeT, 19, "Bronze 1", apiGame("Bronze 1 - Game 1", b.code("KALOBE"), apiDone(1, apiPlayer(b.n("ann")), 1, 200), apiDone(2, gone, 2, 150))))

	ids := rowsOf(t, pool, fmt.Sprintf(`SELECT p.name FROM cge_ids c JOIN players p USING (player_id) WHERE c.cge_id IN ('%s', '%s') ORDER BY 1`,
		apiPlayer(b.n("ann")).ID, gone.ID))
	if want := []string{b.n("ann"), b.n("bob")}; !slices.Equal(ids, want) || got.IDsLearned != 2 {
		t.Errorf("players CGE's ids are held for = %v (%d learned), want %v: one by its login, the deleted account by its seat", ids, got.IDsLearned, want)
	}
	want := "Intermezzo S24 - Bronze 1 game 1 | played | Bronze 1 - Game 1 | KALOBE | 2031-03-01 | ann place 1 culture 200 starts 0, bob place 2 culture 150 starts 1"
	if games := apiGames(t, pool, b, cgeT); len(games) != 1 || games[0] != want || got.Matched != 1 || got.Added != 0 {
		t.Errorf("our game after the load = %q (%d matched, %d added), want only %q: a played game keeps all but CGE's name", games, got.Matched, got.Added, want)
	}
}

func TestApplyCGEAPIGivesAGameNotYetPlayedCGEsResult(t *testing.T) {
	resigned, minus := 2, -9
	tests := []struct {
		name  string
		admin bool
		game  func(code string, ann, bob *cge.Player) cge.Game
		want  string
	}{
		{"a finished game", false, func(code string, ann, bob *cge.Player) cge.Game {
			return apiGame("Bronze 1 - Game 1", code, apiDone(1, ann, 1, 187), cge.Seat{Seat: 2, Player: bob, Result: "resigned", Standing: &resigned, Score: &minus})
		}, "played | Bronze 1 - Game 1 | KALOBE | 2031-03-05 | ann place 1 culture 187 finished starts 0, bob place 2 culture 0 resigned starts 1"},
		{"a game still running", false, func(code string, ann, bob *cge.Player) cge.Game {
			return cge.Game{Name: "Bronze 1 - Game 1", State: "running", ShareCode: code, Players: []cge.Seat{apiSeat(1, ann), apiSeat(2, bob)}}
		}, "running | Bronze 1 - Game 1 | KALOBE | 2031-03-01 | ann place 1 culture 0 starts 0, bob place 1 culture 0 starts 1"},
		{"a finished game, of ours changed in admin: its state is kept", true, func(code string, ann, bob *cge.Player) cge.Game {
			return apiGame("Bronze 1 - Game 1", code, apiDone(1, ann, 1, 187), apiDone(2, bob, 2, 150))
		}, "running | Bronze 1 - Game 1 | KALOBE | 2031-03-01 | ann place 1 culture 0 starts 0, bob place 1 culture 0 starts 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool, b := catalogue(t)
			cgeT, name := b.num(19), b.n("Intermezzo S24 - Bronze 1")+" game 1"
			heldGame(t, pool, b, cgeT, name, "running", Seat{b.n("ann"), 0}, Seat{b.n("bob"), 0})
			exec(t, pool, "giving our game its share code", "UPDATE games SET share_code = $2 WHERE name = $1", name, b.code("KALOBE"))
			if tt.admin {
				exec(t, pool, "recording a change in admin", `INSERT INTO game_changes (action, added_game_id, reason)
					SELECT 'add', game_id, 'added by hand' FROM games WHERE name = $1`, name)
			}

			loadAPI(t, pool, apiAnswer(cgeT, 19, "Bronze 1", tt.game(b.code("KALOBE"), apiPlayer(b.n("ann")), apiPlayer(b.n("bob")))))

			want := "Intermezzo S24 - Bronze 1 game 1 | " + tt.want
			if games := apiGames(t, pool, b, cgeT); len(games) != 1 || games[0] != want {
				t.Errorf("our running game after CGE's answer = %q, want only %q", games, want)
			}
		})
	}
}

func TestPlanCGEAPILeavesOutAGameWithNoShareCodeYet(t *testing.T) {
	for _, state := range []string{"prepared", "running", "cancelled"} {
		t.Run(state, func(t *testing.T) {
			pool, b := catalogue(t)
			cgeT := b.num(19)
			heldGame(t, pool, b, cgeT, b.n("Intermezzo S24 - Bronze 1")+" game 1", "played", Seat{b.n("ann"), 200}, Seat{b.n("bob"), 150})
			before := apiGames(t, pool, b, cgeT)

			plan, got := loadAPI(t, pool, apiAnswer(cgeT, 19, "Bronze 1",
				cge.Game{Name: "Bronze 1 - Game 2", State: state, Players: []cge.Seat{apiSeat(1, apiPlayer(b.n("ann"))), apiSeat(2, apiPlayer(b.n("bob")))}}))

			if len(plan.Games) != 0 || plan.Skipped[state] != 1 {
				t.Errorf("the plan holds %d games and counts %v left out, want none and one %s", len(plan.Games), plan.Skipped, state)
			}
			if after := apiGames(t, pool, b, cgeT); !slices.Equal(after, before) || got.Added+got.Matched != 0 {
				t.Errorf("after the load the games = %q (%d written), want them as before: %q", after, got.Added+got.Matched, before)
			}
		})
	}
}

func TestApplyCGEAPIAddsAGameOnlyCGEHas(t *testing.T) {
	tests := []struct {
		name       string
		stage      int
		group      string
		wantPlace  string
		wantGame   string
		wantGroups int
	}{
		{"in a group we hold: numbered as CGE names it, named as the group's games are", 19, "Bronze 1",
			"intermezzo false / 24 /  / Bronze 1", "Intermezzo S24 - Bronze 1 game 7 | 7", 0},
		{"in a new group of a stage we hold: the group is made", 19, "Bronze 2",
			"intermezzo false / 24 /  / Bronze 2", "Intermezzo S24 - Bronze 2 game 7 | 7", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool, b := catalogue(t)
			cgeT := b.num(19)
			heldGame(t, pool, b, cgeT, b.n("Intermezzo S24 - Bronze 1")+" game 1", "played", Seat{b.n("ann"), 200}, Seat{b.n("bob"), 150})
			ensurePlayers(t, pool, b.n("cat"), b.n("dan"))
			game := apiGame(tt.group+" - Game 7", b.code("KALOBE"), apiDone(1, apiPlayer(b.n("cat")), 2, 150), apiDone(2, apiPlayer(b.n("dan")), 1, 187), cge.Seat{Seat: 3})

			_, got := loadAPI(t, pool, apiAnswer(cgeT, tt.stage, tt.group, game))

			want := tt.wantGame + " | played | " + tt.group + " - Game 7 | KALOBE | 2031-03-05 | cat place 2 culture 150 finished starts 0, dan place 1 culture 187 finished starts 1"
			games := apiGames(t, pool, b, cgeT)
			if len(games) != 2 || games[1] != want || got.Added != 1 || got.GroupsAdded != tt.wantGroups {
				t.Errorf("games of the tournament = %q (%d added, %d groups made), want ours and %q with %d groups made", games, got.Added, got.GroupsAdded, want, tt.wantGroups)
			}
			place := rowsOf(t, pool, fmt.Sprintf(`SELECT concat_ws(' / ', se.slug || ' ' || se.visible, t.label, st.label, gr.name)
				FROM games g JOIN groups gr USING (group_id) JOIN stages st USING (stage_id) JOIN tournaments t USING (tournament_id)
				JOIN series se USING (series_id) WHERE gr.cge_tournament = %d AND g.cge_name IS NOT NULL`, cgeT))
			if len(place) != 1 || b.plain(place[0]) != tt.wantPlace {
				t.Errorf("the new game sits in %q, want %q (series and whether shown / season / stage / group)", place, tt.wantPlace)
			}
			members := rowsOf(t, pool, fmt.Sprintf(`SELECT p.name FROM group_members m JOIN players p USING (player_id) JOIN groups gr USING (group_id)
				WHERE gr.cge_tournament = %d AND gr.name = '%s' AND p.name IN ('%s', '%s') ORDER BY 1`, cgeT, tt.group, b.n("cat"), b.n("dan")))
			if len(members) != 2 {
				t.Errorf("the group's members among the new game's players = %v, want both", members)
			}
		})
	}
}

func TestApplyCGEAPIGivesANewGameItsNumberUnlessAGameStillInTheGroupHasIt(t *testing.T) {
	for state, want := range map[string]string{"played": "8", "removed": "7", "replaced": "7"} {
		t.Run("our game 7 is "+state, func(t *testing.T) {
			pool, b := catalogue(t)
			cgeT, name := b.num(19), b.n("Intermezzo S24 - Bronze 1")+" game 7"
			heldGame(t, pool, b, cgeT, name, state, Seat{b.n("ann"), 0}, Seat{b.n("bob"), 0})
			exec(t, pool, "numbering our game", "UPDATE games SET game_number = 7 WHERE name = $1", name)
			ensurePlayers(t, pool, b.n("cat"), b.n("dan"))

			loadAPI(t, pool, apiAnswer(cgeT, 19, "Bronze 1",
				apiGame("Bronze 1 - Game 7", b.code("KALOBE"), apiDone(1, apiPlayer(b.n("cat")), 1, 187), apiDone(2, apiPlayer(b.n("dan")), 2, 150))))

			got := rowsOf(t, pool, fmt.Sprintf("SELECT game_number::text FROM games WHERE share_code = '%s'", b.code("KALOBE")))
			if !slices.Equal(got, []string{want}) {
				t.Errorf("CGE's new game 7 has number %v, want %s", got, want)
			}
		})
	}
}

func TestApplyCGEAPIAddsAPlayerForALoginNoPlayerHasWhenItsGameIsWritten(t *testing.T) {
	tests := []struct {
		name        string
		seat        func(p *cge.Player) cge.Seat
		wantPlayers []string
		wantAdded   int
	}{
		{"a game that is added: the player is added, with CGE's id", func(p *cge.Player) cge.Seat { return apiDone(2, p, 2, 100) }, []string{"stranger"}, 1},
		{"a game held back: no player is added", func(p *cge.Player) cge.Seat { return cge.Seat{Seat: 2, Player: p, Result: "finished"} }, nil, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool, b := catalogue(t)
			cgeT := b.num(19)
			heldGame(t, pool, b, cgeT, b.n("Intermezzo S24 - Bronze 1")+" game 1", "played", Seat{b.n("ann"), 200}, Seat{b.n("bob"), 150})
			ensurePlayers(t, pool, b.n("cat"))
			stranger := apiPlayer(b.n("Stranger"))

			_, got := loadAPI(t, pool, apiAnswer(cgeT, 19, "Bronze 1", apiGame("Bronze 1 - Game 7", b.code("NEWGAMAB"), apiDone(1, apiPlayer(b.n("cat")), 1, 150), tt.seat(stranger))))

			players := rowsOf(t, pool, fmt.Sprintf(`SELECT lower(p.name) FROM players p JOIN cge_ids c USING (player_id) JOIN seats s USING (player_id)
				WHERE c.cge_id = '%s' AND lower(p.name) = lower('%s')`, stranger.ID, stranger.Login))
			for i := range players {
				players[i] = b.plain(players[i])
			}
			if !slices.Equal(players, tt.wantPlayers) || got.PlayersAdded != tt.wantAdded || got.Added != tt.wantAdded {
				t.Errorf("players of the new login holding CGE's id and a seat = %v (%d players and %d games added), want %v with %d of each",
					players, got.PlayersAdded, got.Added, tt.wantPlayers, tt.wantAdded)
			}
			if named := rowsOf(t, pool, fmt.Sprintf("SELECT name FROM players WHERE lower(name) = lower('%s')", stranger.Login)); len(named) != tt.wantAdded {
				t.Errorf("players of the new login = %v, want %d", named, tt.wantAdded)
			}
		})
	}
}

func TestApplyCGEAPIWritesAStagesSettingsAndTimes(t *testing.T) {
	pool, b := catalogue(t)
	cgeT := b.num(19)
	heldGame(t, pool, b, cgeT, b.n("Intermezzo S24 - Bronze 1")+" game 1", "played", Seat{b.n("ann"), 200}, Seat{b.n("bob"), 150})
	least := 40.0
	started, finished := time.Date(2031, 3, 1, 18, 0, 0, 0, time.UTC), time.Date(2031, 3, 9, 20, 0, 0, 0, time.UTC)
	answer := apiAnswer(cgeT, 19, "Bronze 1", apiGame("Bronze 1 - Game 1", b.code("NEWGAMAC"), apiDone(1, apiPlayer(b.n("ann")), 1, 200), apiDone(2, apiPlayer(b.n("bob")), 2, 150)))
	answer[0].Stages[0].StartedAt, answer[0].Stages[0].FinishedAt = &started, &finished
	answer[0].Stages[0].Settings = &cge.StageSettings{
		GamesPerPlayer: map[int]int{2: 0, 3: 0, 4: 3}, Scoring: map[int][]float64{4: {6, 3, 1, 0}}, TimeoutPenalty: -2, IgnoreAI: true,
		Tiebreakers:        cge.Tiebreakers{TwoPlayers: []string{"duelPositionsComparison", "winnerScore"}, ThreePlusPlayers: []string{"positions"}},
		WinnerScoreMinimum: &least}

	_, first := loadAPI(t, pool, answer)
	_, second := loadAPI(t, pool, answer)

	got := rowsOf(t, pool, fmt.Sprintf(`SELECT concat_ws(' | ', ss.timeout_penalty, ss.points_2p, ss.points_4p, ss.ignore_ai_players, ss.each_plays_3p, ss.each_plays_4p,
		       ss.tiebreak_2p, ss.tiebreak_3p_plus, ss.winner_score_minimum, s.source,
		       to_char(st.cge_started_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI'), to_char(st.cge_finished_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI'))
		FROM stages st JOIN stage_settings ss USING (stage_id) JOIN settings s USING (stage_id)
		WHERE st.stage_id IN (SELECT stage_id FROM groups WHERE cge_tournament = %d)`, cgeT))
	want := "-2 | {} | {6,3,1,0} | t | 0 | 3 | duelPositionsComparison, winnerScore | positions | 40 | cge | 2031-03-01 18:00 | 2031-03-09 20:00"
	if len(got) != 1 || got[0] != want || first.SettingsWritten != 1 || second.SettingsWritten != 0 {
		t.Errorf("the stage's settings and times = %q (%d stages written by the first load, %d by the second), want %q written once",
			got, first.SettingsWritten, second.SettingsWritten, want)
	}
}

func TestApplyCGEAPIPlacesATournamentNewToUsInAHiddenSeriesOfItsOwn(t *testing.T) {
	pool, b := catalogue(t)
	cgeT := b.num(77)
	ensurePlayers(t, pool, b.n("cat"), b.n("dan"))

	_, got := loadAPI(t, pool, apiAnswer(cgeT, 2, "Group A", apiGame("Group A - Game 1", b.code("NEWGAMAD"), apiDone(1, apiPlayer(b.n("cat")), 1, 150), apiDone(2, apiPlayer(b.n("dan")), 2, 100))))

	place := rowsOf(t, pool, fmt.Sprintf(`SELECT concat_ws(' / ', se.slug || ' ' || se.visible, se.name, t.label, st.label, gr.name, g.name, c.name || ' ' || c.status)
		FROM games g JOIN groups gr USING (group_id) JOIN stages st USING (stage_id) JOIN tournaments t USING (tournament_id)
		JOIN series se USING (series_id) JOIN cge_tournaments c ON c.cge_tournament = gr.cge_tournament WHERE gr.cge_tournament = %d`, cgeT))
	want := fmt.Sprintf("cge_%d false / Snail Cup / 1 / Stage 2 / Group A / Snail Cup Stage 2 - Group A game 1 / Snail Cup running", cgeT)
	if len(place) != 1 || place[0] != want || got.SeriesAdded != 1 || got.TournamentsAdded != 1 {
		t.Errorf("the game sits in %q (%d series and %d catalogue tournaments made), want %q with one of each", place, got.SeriesAdded, got.TournamentsAdded, want)
	}
}

func TestPlanCGEAPILinksAGameToOursOfItsShareCodeWhereverOursSits(t *testing.T) {
	tests := []struct {
		name      string
		setup     func(t *testing.T, pool *pgxpool.Pool, cgeT int)
		annScored int
		differs   bool
		group     string
	}{
		{"in the group of CGE's name", nil, 200, false, "Bronze 1, to CGE Bronze 1"},
		{"in a group CGE names otherwise", func(t *testing.T, pool *pgxpool.Pool, cgeT int) {
			exec(t, pool, "naming our group otherwise, by our name and by CGE's", "UPDATE groups SET name = 'Bronze One', cge_name = 'Bronze One' WHERE cge_tournament = $1", cgeT)
		}, 200, false, "Bronze One, to CGE Bronze 1"},
		{"in a group whose name two of our groups without an id have", func(t *testing.T, pool *pgxpool.Pool, cgeT int) {
			exec(t, pool, "adding a second group of the name", `INSERT INTO groups (stage_id, name, cge_name, cge_tournament, cge_stage_number)
				SELECT stage_id, 'Bronze B', cge_name, cge_tournament, cge_stage_number FROM groups WHERE cge_tournament = $1`, cgeT)
		}, 200, false, "Bronze 1, to CGE Bronze 1"},
		{"played with another result than CGE's", nil, 201, true, "Bronze 1, to CGE Bronze 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool, b := catalogue(t)
			cgeT := b.num(19)
			ours := b.n("Intermezzo S24 - Bronze 1") + " game 1"
			heldGame(t, pool, b, cgeT, ours, "played", Seat{b.n("ann"), 200}, Seat{b.n("bob"), 150})
			exec(t, pool, "giving our game its share code", "UPDATE games SET share_code = $2 WHERE name = $1", ours, b.code("KALOBE"))
			if tt.setup != nil {
				tt.setup(t, pool, cgeT)
			}

			plan, got := loadAPI(t, pool, apiAnswer(cgeT, 19, "Bronze 1",
				apiGame("Bronze 1 - Game 7", b.code("KALOBE"), apiDone(1, apiPlayer(b.n("ann")), 1, tt.annScored), apiDone(2, apiPlayer(b.n("bob")), 2, 150))))

			if len(plan.Games) != 1 || plan.Games[0].Held != "" || plan.Games[0].OurGame == 0 || !plan.Games[0].ByCode {
				t.Fatalf("the plan for the game = %+v, want it linked to ours by its share code and not held", plan.Games)
			}
			if g := plan.Games[0]; g.Elsewhere || g.Differs != tt.differs {
				t.Errorf("in another group = %v, another result = %v; want false, %v: its group is CGE's group", g.Elsewhere, g.Differs, tt.differs)
			}
			group := rowsOf(t, pool, fmt.Sprintf(`SELECT gr.name || ', to CGE ' || gr.cge_name FROM games g JOIN groups gr USING (group_id) WHERE g.share_code = '%s'`, b.code("KALOBE")))
			if !slices.Equal(group, []string{tt.group}) {
				t.Errorf("our game's group after the load = %q, want %q: our name kept, CGE's name taken from the linked game", group, tt.group)
			}
			want := "Intermezzo S24 - Bronze 1 game 1 | played | Bronze 1 - Game 7 | KALOBE | 2031-03-01 | ann place 1 culture 200 starts 0, bob place 2 culture 150 starts 1"
			if games := apiGames(t, pool, b, cgeT); len(games) != 1 || games[0] != want || got.Added != 0 || got.Matched != 1 {
				t.Errorf("after the load the tournament's games = %q (%d added, %d matched), want ours alone with CGE's name and its own result: %q",
					games, got.Added, got.Matched, want)
			}
		})
	}
}

func TestPlanCGEAPIHoldsBackAGameItCannotPlaceSafely(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T, pool *pgxpool.Pool, b built, cgeT int)
		game  func(b built) cge.Game
		want  string
	}{
		{"a deleted account whose id we do not hold", nil, func(b built) cge.Game {
			return apiGame("Bronze 1 - Game 7", b.code("NEWGAMAE"), apiDone(1, apiPlayer(b.n("cat")), 1, 150), apiDone(2, &cge.Player{ID: apiPlayer(b.n("dan")).ID}, 2, 100))
		}, HeldPlayer},
		{"a login a player has as their name and another's account has as its name", func(t *testing.T, pool *pgxpool.Pool, b built, _ int) {
			exec(t, pool, "naming ann's account as cat", `INSERT INTO player_accounts (cge_user, player_id, name)
				SELECT $1, player_id, $3 FROM players WHERE name = $2`, cgeUser(), b.n("ann"), b.n("cat"))
		}, func(b built) cge.Game {
			return apiGame("Bronze 1 - Game 7", b.code("NEWGAMAF"), apiDone(1, apiPlayer(b.n("cat")), 1, 150), apiDone(2, apiPlayer(b.n("dan")), 2, 100))
		}, HeldPlayer},
		{"a group name two of our groups without an id have", func(t *testing.T, pool *pgxpool.Pool, _ built, cgeT int) {
			exec(t, pool, "adding a second group of the name", `INSERT INTO groups (stage_id, name, cge_name, cge_tournament, cge_stage_number)
				SELECT stage_id, 'Bronze B', cge_name, cge_tournament, cge_stage_number FROM groups WHERE cge_tournament = $1`, cgeT)
		}, func(b built) cge.Game {
			return apiGame("Bronze 1 - Game 7", b.code("NEWGAMAG"), apiDone(1, apiPlayer(b.n("cat")), 1, 150), apiDone(2, apiPlayer(b.n("dan")), 2, 100))
		}, HeldGroup},
		{"a share code a removed game of ours has", func(t *testing.T, pool *pgxpool.Pool, b built, _ int) {
			addSampleGames(t, pool, game{b.n("International 2031 - Final game 1"), b.n("international"), "2031", "", "Final", 1, day("2031-03-01")})
			exec(t, pool, "giving the other game the code and removing it", "UPDATE games SET share_code = $2, state = 'removed' WHERE name = $1",
				b.n("International 2031 - Final game 1"), b.code("KALOBE"))
		}, func(b built) cge.Game {
			return apiGame("Bronze 1 - Game 7", b.code("KALOBE"), apiDone(1, apiPlayer(b.n("cat")), 1, 150), apiDone(2, apiPlayer(b.n("dan")), 2, 100))
		}, HeldCode},
		{"a finished seat with no standing", nil, func(b built) cge.Game {
			return apiGame("Bronze 1 - Game 7", b.code("NEWGAMAH"), apiDone(1, apiPlayer(b.n("cat")), 1, 150), cge.Seat{Seat: 2, Player: apiPlayer(b.n("dan")), Result: "finished"})
		}, HeldResult},
		{"the players of a played game of ours, with another result", nil, func(b built) cge.Game {
			return apiGame("Bronze 1 - Game 7", b.code("NEWGAMAI"), apiDone(1, apiPlayer(b.n("ann")), 1, 201), apiDone(2, apiPlayer(b.n("bob")), 2, 150))
		}, HeldCopy},
		{"the players of a game of ours in a group of the stage CGE names otherwise", func(t *testing.T, pool *pgxpool.Pool, _ built, cgeT int) {
			exec(t, pool, "naming our group otherwise, by our name and by CGE's", "UPDATE groups SET name = 'Bronze One', cge_name = 'Bronze One' WHERE cge_tournament = $1", cgeT)
		}, func(b built) cge.Game {
			return apiGame("Bronze 1 - Game 7", b.code("NEWGAMAJ"), apiDone(1, apiPlayer(b.n("ann")), 1, 200), apiDone(2, apiPlayer(b.n("bob")), 2, 150))
		}, HeldCopy},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool, b := catalogue(t)
			cgeT := b.num(19)
			heldGame(t, pool, b, cgeT, b.n("Intermezzo S24 - Bronze 1")+" game 1", "played", Seat{b.n("ann"), 200}, Seat{b.n("bob"), 150})
			ensurePlayers(t, pool, b.n("cat"), b.n("dan"))
			if tt.setup != nil {
				tt.setup(t, pool, b, cgeT)
			}

			plan, got := loadAPI(t, pool, apiAnswer(cgeT, 19, "Bronze 1", tt.game(b)))

			if len(plan.Games) != 1 || plan.Games[0].Held != tt.want {
				t.Fatalf("the plan for the game = %+v, want it held back as %q", plan.Games, tt.want)
			}
			if games := apiGames(t, pool, b, cgeT); len(games) != 1 || got.Added != 0 || got.Held[tt.want] != 1 || got.IDsLearned != 0 {
				t.Errorf("after the load the tournament has %d games (%d added, held %v, %d ids learned), want ours alone, the game counted as held and no id learned",
					len(games), got.Added, got.Held, got.IDsLearned)
			}
		})
	}
}

func TestPlanCGEAPILeavesOutATournamentRunOnThisSite(t *testing.T) {
	pool, b := catalogue(t)
	cgeT := b.num(19)
	heldGame(t, pool, b, cgeT, b.n("Intermezzo S24 - Bronze 1")+" game 1", "played", Seat{b.n("ann"), 200}, Seat{b.n("bob"), 150})
	exec(t, pool, "running the season here", `
		WITH t AS (UPDATE tournaments SET run_here = true WHERE tournament_id = (SELECT st.tournament_id FROM groups gr JOIN stages st USING (stage_id)
			WHERE gr.cge_tournament = $1) RETURNING tournament_id, series_id)
		INSERT INTO cge_tournaments (cge_tournament, name, status, series_id, tournament_id) SELECT $1, 'Snail Cup', 'running', series_id, tournament_id FROM t`, cgeT)

	plan, got := loadAPI(t, pool, apiAnswer(cgeT, 19, "Bronze 1", apiGame("Bronze 1 - Game 7", b.code("NEWGAMAK"), apiDone(1, apiPlayer(b.n("ann")), 1, 150), apiDone(2, apiPlayer(b.n("bob")), 2, 100))))

	if !slices.Equal(plan.RunHere, []int{cgeT}) || len(plan.Games) != 0 || got.Added+got.Matched != 0 {
		t.Errorf("the plan leaves out %v and holds %d games (%d written), want the tournament left out and none", plan.RunHere, len(plan.Games), got.Added+got.Matched)
	}
}

func TestApplyCGEAPIASecondTimeWritesNothingNew(t *testing.T) {
	pool, b := catalogue(t)
	cgeT := b.num(19)
	heldGame(t, pool, b, cgeT, b.n("Intermezzo S24 - Bronze 1")+" game 1", "played", Seat{b.n("ann"), 200}, Seat{b.n("bob"), 150})
	exec(t, pool, "giving our game its share code", "UPDATE games SET share_code = $2 WHERE name = $1", b.n("Intermezzo S24 - Bronze 1")+" game 1", b.code("KALOBE"))
	answer := apiAnswer(cgeT, 19, "Bronze 1",
		apiGame("Bronze 1 - Game 1", b.code("KALOBE"), apiDone(1, apiPlayer(b.n("ann")), 1, 200), apiDone(2, apiPlayer(b.n("bob")), 2, 150)),
		apiGame("Bronze 1 - Game 2", b.code("NEWGAMAL"), apiDone(1, apiPlayer(b.n("bob")), 1, 180), apiDone(2, apiPlayer(b.n("ann")), 2, 120)))
	loadAPI(t, pool, answer)
	before := apiGames(t, pool, b, cgeT)

	_, got := loadAPI(t, pool, answer)

	after := apiGames(t, pool, b, cgeT)
	loads := rowsOf(t, pool, fmt.Sprintf("SELECT batch_id::text FROM data_loads WHERE batch_id = %d", got.BatchID))
	if !slices.Equal(before, after) || len(after) != 2 || got.Matched != 2 || got.Added+got.Updated+got.IDsLearned != 0 || len(loads) != 0 {
		t.Errorf("the second load: games %q, before %q; %+v; %d data loads recorded; want the same two games, both matched, nothing written and no data load",
			after, before, got, len(loads))
	}
}

func TestDryRunCGEAPIWritesNothing(t *testing.T) {
	pool, b := catalogue(t)
	ctx := context.Background()
	cgeT := b.num(77)
	ensurePlayers(t, pool, b.n("cat"), b.n("dan"))
	answer := apiAnswer(cgeT, 2, "Group A", apiGame("Group A - Game 1", b.code("NEWGAMAM"), apiDone(1, apiPlayer(b.n("cat")), 1, 150), apiDone(2, apiPlayer(b.n("dan")), 2, 100)))
	plan, err := PlanCGEAPI(ctx, pool, answer)
	if err != nil {
		t.Fatalf("PlanCGEAPI: %v", err)
	}

	got, err := DryRunCGEAPI(ctx, pool, answer, plan, time.Date(2031, 3, 6, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("DryRunCGEAPI: %v", err)
	}

	left := rowsOf(t, pool, fmt.Sprintf(`SELECT 'tournament' FROM cge_tournaments WHERE cge_tournament = %d
		UNION ALL SELECT 'id' FROM cge_ids WHERE cge_id = '%s' UNION ALL SELECT 'batch' FROM import_batches WHERE batch_id = %d`,
		cgeT, apiPlayer(b.n("cat")).ID, got.BatchID))
	if got.Added != 1 || len(left) != 0 {
		t.Errorf("the dry run counted %d added and left %s, want 1 counted and nothing left", got.Added, strings.Join(left, ", "))
	}
}

// apiStates is apiAnswer's tournament as CGE gives its states: the tournament in state at stage current of total,
// its one stage in state, and its group listed in state.
func apiStates(answer []CGEAPITournament, state string, current, total int) []CGEAPITournament {
	t := &answer[0]
	t.State, t.CurrentStage, t.StagesTotal = state, &current, &total
	t.Stages[0].State = state
	t.Stages[0].Standings = []cge.Group{{ID: t.Stages[0].Groups[0].ID, Name: t.Stages[0].Groups[0].Name, Type: "regular", State: state}}
	return answer
}

// cgeStates lists what we hold of CGE's states for tournament cgeT: the tournament's, its stages' and its groups'
// with their games by state, each with the day it was read.
func cgeStates(t *testing.T, pool *pgxpool.Pool, cgeT int) []string {
	t.Helper()
	return rowsOf(t, pool, fmt.Sprintf(`
		SELECT concat_ws(' | ', 'tournament', cge_state, current_stage, stages_total, (cge_read_at AT TIME ZONE 'UTC')::date) FROM cge_tournaments WHERE cge_tournament = %[1]d
		UNION ALL SELECT concat_ws(' | ', 'stage', cge_state, (cge_read_at AT TIME ZONE 'UTC')::date) FROM stages
			WHERE stage_id IN (SELECT stage_id FROM groups WHERE cge_tournament = %[1]d)
		UNION ALL SELECT concat_ws(' | ', 'group ' || name, cge_state, games_prepared, games_running, games_cancelled, games_finished, (cge_read_at AT TIME ZONE 'UTC')::date)
			FROM groups WHERE cge_tournament = %[1]d
		ORDER BY 1`, cgeT))
}

func TestApplyCGEAPIRecordsCGEsStatesAndAGroupsGamesByState(t *testing.T) {
	pool, b := catalogue(t)
	cgeT := b.num(19)
	heldGame(t, pool, b, cgeT, b.n("Intermezzo S24 - Bronze 1")+" game 1", "played", Seat{b.n("ann"), 200}, Seat{b.n("bob"), 150})
	ann, bob := apiPlayer(b.n("ann")), apiPlayer(b.n("bob"))
	played := apiGame("Bronze 1 - Game 1", b.code("STATEAAA"), apiDone(1, ann, 1, 200), apiDone(2, bob, 2, 150))
	open := func(name, state string) cge.Game {
		return cge.Game{Name: name, State: state, Players: []cge.Seat{apiSeat(1, ann), apiSeat(2, bob)}}
	}

	loadAPI(t, pool, apiStates(apiAnswer(cgeT, 19, "Bronze 1", played, open("Bronze 1 - Game 2", "running"), open("Bronze 1 - Game 3", "running"),
		open("Bronze 1 - Game 4", "prepared"), open("Bronze 1 - Game 5", "cancelled")), "running", 19, 26))
	during := cgeStates(t, pool, cgeT)
	loadAPI(t, pool, apiStates(apiAnswer(cgeT, 19, "Bronze 1", played, open("Bronze 1 - Game 5", "cancelled")), "finished", 26, 26))
	after := cgeStates(t, pool, cgeT)

	wantDuring := []string{"group Bronze 1 | running | 1 | 2 | 1 | 1 | 2031-03-06", "stage | running | 2031-03-06", "tournament | running | 19 | 26 | 2031-03-06"}
	wantAfter := []string{"group Bronze 1 | finished | 0 | 0 | 1 | 1 | 2031-03-06", "stage | finished | 2031-03-06", "tournament | finished | 26 | 26 | 2031-03-06"}
	if !slices.Equal(during, wantDuring) || !slices.Equal(after, wantAfter) {
		t.Errorf("CGE's states held = %q, then %q; want %q, then %q (group: state, games prepared, running, cancelled, finished, read)",
			during, after, wantDuring, wantAfter)
	}
}

func TestApplyCGEAPIMakesAGroupCGEListsBeforeAnyOfItsGamesIsLoaded(t *testing.T) {
	pool, b := catalogue(t)
	cgeT := b.num(19)
	heldGame(t, pool, b, cgeT, b.n("Intermezzo S24 - Bronze 1")+" game 1", "played", Seat{b.n("ann"), 200}, Seat{b.n("bob"), 150})
	answer := apiStates(apiAnswer(cgeT, 19, "Bronze 1"), "running", 19, 26)
	answer[0].Stages[0].Standings = append(answer[0].Stages[0].Standings,
		cge.Group{ID: apiGroupID(cgeT, "Bronze 2"), Name: "Bronze 2", Type: "regular", State: "prepared"}, cge.Group{ID: apiGroupID(cgeT, "Dropped"), Name: "Dropped", Type: "dropped", State: "finished"})
	answer[0].Stages[0].Groups = append(answer[0].Stages[0].Groups, cge.GameGroup{ID: apiGroupID(cgeT, "Bronze 2"), Name: "Bronze 2", Games: []cge.Game{{Name: "Bronze 2 - Game 1", State: "prepared"}}})

	_, first := loadAPI(t, pool, answer)
	_, second := loadAPI(t, pool, answer)

	got := rowsOf(t, pool, fmt.Sprintf(`SELECT concat_ws(' | ', gr.name, gr.cge_name, gr.cge_state, gr.games_prepared, gr.stage_id = held.stage_id)
		FROM groups gr, (SELECT stage_id FROM groups WHERE cge_tournament = %[1]d AND name = 'Bronze 1') held
		WHERE gr.cge_tournament = %[1]d ORDER BY 1`, cgeT))
	want := []string{"Bronze 1 | Bronze 1 | running | 0 | t", "Bronze 2 | Bronze 2 | prepared | 1 | t"}
	if !slices.Equal(got, want) || first.GroupsAdded != 1 || second.GroupsAdded != 0 {
		t.Errorf("the tournament's groups = %q (%d made by the first load, %d by the second), want %q with Bronze 2 made once, in the stage we hold, and no group for the dropped players",
			got, first.GroupsAdded, second.GroupsAdded, want)
	}
}

func TestApplyCGEAPIMakesNoGroupForOneCGEListsThatMayBeOursUnderAnotherName(t *testing.T) {
	tests := []struct {
		name string
		ours string
	}{
		{"a group of ours in the stage has no CGE name", "UPDATE groups SET cge_name = NULL WHERE cge_tournament = %d"},
		{"two groups of ours hold the name", `INSERT INTO groups (stage_id, name, cge_name, cge_tournament, cge_stage_number)
			SELECT stage_id, 'Bronze B', 'Bronze 2', cge_tournament, cge_stage_number FROM groups WHERE cge_tournament = %[1]d
			UNION ALL SELECT stage_id, 'Bronze C', 'Bronze 2', cge_tournament, cge_stage_number FROM groups WHERE cge_tournament = %[1]d`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool, b := catalogue(t)
			cgeT := b.num(19)
			heldGame(t, pool, b, cgeT, b.n("Intermezzo S24 - Bronze 1")+" game 1", "played", Seat{b.n("ann"), 200}, Seat{b.n("bob"), 150})
			exec(t, pool, "changing our groups of the stage", fmt.Sprintf(tt.ours, cgeT))
			answer := apiStates(apiAnswer(cgeT, 19, "Bronze 2"), "running", 19, 26)

			_, got := loadAPI(t, pool, answer)

			read := rowsOf(t, pool, fmt.Sprintf("SELECT name FROM groups WHERE cge_tournament = %d AND (name = 'Bronze 2' OR cge_state IS NOT NULL)", cgeT))
			if len(read) != 0 || got.GroupsAdded != 0 || got.GroupsLeft != 1 {
				t.Errorf("groups made or given CGE's state = %q (%d made, %d of CGE's left), want none, with CGE's one left", read, got.GroupsAdded, got.GroupsLeft)
			}
		})
	}
}

func TestApplyCGEAPIGivesAGroupThePlayersCGEListsInIt(t *testing.T) {
	pool, b := catalogue(t)
	cgeT := b.num(19)
	heldGame(t, pool, b, cgeT, b.n("Intermezzo S24 - Bronze 1")+" game 1", "played", Seat{b.n("ann"), 200}, Seat{b.n("bob"), 150})
	ensurePlayers(t, pool, b.n("cat"))
	answer := apiStates(apiAnswer(cgeT, 19, "Bronze 2"), "prepared", 19, 26)
	answer[0].Stages[0].Standings = []cge.Group{
		{ID: apiGroupID(cgeT, "Bronze 2"), Name: "Bronze 2", Type: "regular", State: "prepared", Standings: []cge.Standing{{Position: 1, Player: *apiPlayer(b.n("cat"))}, {Position: 2, Player: *apiPlayer(b.n("eve"))}},
			Players: []cge.Player{{ID: b.n("gone-id")}}},
		{ID: apiGroupID(cgeT, "Dropped"), Name: "Dropped", Type: "dropped", Players: []cge.Player{*apiPlayer(b.n("fay"))}},
	}

	loadAPI(t, pool, answer)

	got := rowsOf(t, pool, fmt.Sprintf(`SELECT p.name FROM group_members m JOIN players p USING (player_id) JOIN groups gr USING (group_id)
		WHERE gr.cge_tournament = %d AND gr.name = 'Bronze 2' ORDER BY 1`, cgeT))
	for i := range got {
		got[i] = b.plain(got[i])
	}
	if want := []string{"cat", "eve"}; !slices.Equal(got, want) {
		t.Errorf("the members of a group whose games have not started = %q, want %q: the player we hold and the one new to us, not a deleted account or a dropped player", got, want)
	}
}

// apiGroups lists our groups of CGE tournament cgeT: our name, CGE's name, CGE's id less the first id of the
// tournament's group "Bronze 1", and the games in each by share code.
func apiGroups(t *testing.T, pool *pgxpool.Pool, b built, cgeT int) []string {
	t.Helper()
	rows := rowsOf(t, pool, fmt.Sprintf(`
		SELECT concat_ws(' | ', gr.name, gr.cge_name, coalesce((gr.cge_group - %d)::text, 'no id'),
		       (SELECT string_agg(g.share_code, ', ' ORDER BY g.game_id) FROM games g WHERE g.group_id = gr.group_id))
		FROM groups gr WHERE gr.cge_tournament = %d ORDER BY gr.cge_group, gr.group_id`, apiGroupID(cgeT, "Bronze 1"), cgeT))
	for i := range rows {
		rows[i] = b.plain(rows[i])
	}
	return rows
}

func TestApplyCGEAPITellsAGroupByCGEsID(t *testing.T) {
	first := func(b built) cge.Game {
		return apiGame("Bronze 1 - Game 1", b.code("FIRST"), apiDone(1, apiPlayer(b.n("ann")), 1, 200), apiDone(2, apiPlayer(b.n("bob")), 2, 150))
	}
	second := func(b built) cge.Game {
		return apiGame("Bronze 1 - Game 2", b.code("SECOND"), apiDone(1, apiPlayer(b.n("cat")), 1, 180), apiDone(2, apiPlayer(b.n("dan")), 2, 120))
	}
	bronze := func(cgeT, plus int, name string, games ...cge.Game) cge.GameGroup {
		return cge.GameGroup{ID: apiGroupID(cgeT, "Bronze 1") + plus, Name: name, Games: games}
	}
	tests := []struct {
		name       string
		ourID      bool
		groups     func(b built, cgeT int) []cge.GameGroup
		want       []string
		wantLinked int
	}{
		{"a group without an id takes it from its linked game", false, func(b built, cgeT int) []cge.GameGroup {
			return []cge.GameGroup{bronze(cgeT, 0, "Bronze 1", first(b))}
		}, []string{"Bronze 1 | Bronze 1 | 0 | FIRST"}, 1},
		{"a group without an id takes it by its name", false, func(b built, cgeT int) []cge.GameGroup {
			return []cge.GameGroup{bronze(cgeT, 0, "Bronze 1", second(b))}
		}, []string{"Bronze 1 | Bronze 1 | 0 | FIRST, SECOND"}, 1},
		{"a group CGE renamed keeps our name and takes a new game", true, func(b built, cgeT int) []cge.GameGroup {
			return []cge.GameGroup{bronze(cgeT, 0, "Copper 1", second(b))}
		}, []string{"Bronze 1 | Copper 1 | 0 | FIRST, SECOND"}, 0},
		{"two groups of one name are two groups", true, func(b built, cgeT int) []cge.GameGroup {
			return []cge.GameGroup{bronze(cgeT, 0, "Bronze 1", first(b)), bronze(cgeT, 1, "Bronze 1", second(b))}
		}, []string{"Bronze 1 | Bronze 1 | 0 | FIRST", "Bronze 1 | Bronze 1 | 1 | SECOND"}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool, b := catalogue(t)
			cgeT, ours := b.num(19), b.n("Intermezzo S24 - Bronze 1")+" game 1"
			heldGame(t, pool, b, cgeT, ours, "played", Seat{b.n("ann"), 200}, Seat{b.n("bob"), 150})
			exec(t, pool, "giving our game its share code", "UPDATE games SET share_code = $2 WHERE name = $1", ours, b.code("FIRST"))
			if tt.ourID {
				exec(t, pool, "giving our group CGE's id", "UPDATE groups SET cge_group = $2 WHERE cge_tournament = $1", cgeT, apiGroupID(cgeT, "Bronze 1"))
			}
			ensurePlayers(t, pool, b.n("cat"), b.n("dan"))
			answer := apiAnswer(cgeT, 19, "Bronze 1")
			answer[0].Stages[0].Groups = tt.groups(b, cgeT)

			_, got := loadAPI(t, pool, answer)

			if groups := apiGroups(t, pool, b, cgeT); !slices.Equal(groups, tt.want) || got.GroupsLinked != tt.wantLinked {
				t.Errorf("our groups (our name | CGE's | its id, from 0 | games) = %q with %d ids learned, want %q with %d", groups, got.GroupsLinked, tt.want, tt.wantLinked)
			}
		})
	}
}

func TestApplyCGEAPICountsTheGamesOfEachOfTwoGroupsOfOneName(t *testing.T) {
	pool, b := catalogue(t)
	cgeT := b.num(19)
	id := apiGroupID(cgeT, "Bronze 1")
	open := func(state string) cge.Game { return cge.Game{Name: "Bronze 1 - Game 1", State: state} }
	answer := apiAnswer(cgeT, 19, "Bronze 1")
	answer[0].Stages[0].Groups = []cge.GameGroup{{ID: id, Name: "Bronze 1", Games: []cge.Game{open("running")}}, {ID: id + 1, Name: "Bronze 1", Games: []cge.Game{open("prepared")}}}
	answer[0].Stages[0].Standings = []cge.Group{{ID: id, Name: "Bronze 1", Type: "regular", State: "running"}, {ID: id + 1, Name: "Bronze 1", Type: "regular", State: "prepared"}}

	loadAPI(t, pool, answer)

	got := rowsOf(t, pool, fmt.Sprintf(`SELECT concat_ws(' | ', cge_group - %d, cge_state, games_running, games_prepared) FROM groups
		WHERE cge_tournament = %d ORDER BY 1`, id, cgeT))
	if want := []string{"0 | running | 1 | 0", "1 | prepared | 0 | 1"}; !slices.Equal(got, want) {
		t.Errorf("the two groups' ids from 0, states, and games running and prepared = %q, want %q", got, want)
	}
}

func TestApplyCGEAPIDeletesAGroupCGERemovedOnlyWhenItHasNoGame(t *testing.T) {
	pool, b := catalogue(t)
	cgeT := b.num(19)
	heldGame(t, pool, b, cgeT, b.n("Intermezzo S24 - Bronze 1")+" game 1", "removed", Seat{b.n("ann"), 200}, Seat{b.n("bob"), 150})
	exec(t, pool, "giving our group CGE's id, and adding one with no game, one without an id and one of another stage", `
		WITH held AS (UPDATE groups SET cge_group = $2 WHERE cge_tournament = $1 RETURNING stage_id)
		INSERT INTO groups (stage_id, name, cge_name, cge_tournament, cge_stage_number, cge_group)
		SELECT stage_id, x.name, x.name, $1, x.stage, x.id FROM held,
		       (VALUES ('Bronze 2', 19, $2::int + 1), ('By hand', 19, NULL), ('Next stage', 20, $2::int + 2)) AS x(name, stage, id)`,
		cgeT, apiGroupID(cgeT, "Bronze 1"))
	answer := apiStates(apiAnswer(cgeT, 19, "Bronze 3"), "preparing", 19, 26)

	_, got := loadAPI(t, pool, answer)

	left := rowsOf(t, pool, fmt.Sprintf("SELECT name FROM groups WHERE cge_tournament = %d ORDER BY 1", cgeT))
	unlisted := []string{fmt.Sprintf("%d/19/Bronze 1", cgeT)}
	if want := []string{"Bronze 1", "Bronze 3", "By hand", "Next stage"}; !slices.Equal(left, want) || got.GroupsDropped != 1 || !slices.Equal(got.GroupsUnlisted, unlisted) {
		t.Errorf("groups left = %q (%d deleted, %q kept with games), want %q (1, %q)", left, got.GroupsDropped, got.GroupsUnlisted, want, unlisted)
	}
}
