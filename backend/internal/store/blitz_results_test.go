//go:build integration

package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

// blitzRoundOne is blitzWithEntrants with round 1 published: Ann v Bob, Cy v Dee. It returns the admin store,
// the reader, the entrants' ids and the two matches' ids.
func blitzRoundOne(t *testing.T) (*AdminStore, *RatingsReader, []int64, []int64, built) {
	t.Helper()
	a, reader, ids, b := blitzWithEntrants(t)
	ctx := context.Background()
	r, err := a.AddBlitzRound(ctx, b.slug, "2026", BlitzRound{Method: "dutch", Order: "rating", Seed: 7, Matches: []BlitzMatch{{A: ids[0], B: &ids[1]}, {A: ids[2], B: &ids[3]}}})
	if err != nil {
		t.Fatalf("AddBlitzRound: %v", err)
	}
	if err := a.PublishBlitzRound(ctx, b.slug, "2026", r.ID); err != nil {
		t.Fatalf("PublishBlitzRound: %v", err)
	}
	return a, reader, ids, []int64{r.Matches[0].ID, r.Matches[1].ID}, b
}

// finished is a side that finished on culture, playing turn (1 for first).
func finished(culture float64, turn int) BlitzSide {
	return BlitzSide{Culture: culture, Outcome: "finished", Turn: turn}
}

// finishedAt is late on 14 October in New York: 15 October in UTC.
var finishedAt = time.Date(2026, 10, 14, 23, 30, 0, 0, time.FixedZone("EDT", -4*3600))

// matchOf finds a match in an edition's rounds.
func matchOf(t *testing.T, ed BlitzEdition, id int64) BlitzMatch {
	t.Helper()
	for _, r := range ed.Rounds {
		for _, m := range r.Matches {
			if m.ID == id {
				return m
			}
		}
	}
	t.Fatalf("match %d is in no round", id)
	return BlitzMatch{}
}

// resultLine writes a match's result as "result game=<code> <a culture>/<a outcome> <b culture>/<b outcome> ruling=<reason>".
// seriesGames counts the games placed in the tournaments of the series slug, and those of them without a share code.
func seriesGames(t *testing.T, a *AdminStore, slug string) (games, uncoded int) {
	t.Helper()
	if err := a.pool.QueryRow(context.Background(), `
		SELECT count(*), count(*) FILTER (WHERE g.share_code IS NULL)
		FROM games g JOIN groups gr USING (group_id) JOIN stages st USING (stage_id)
		JOIN tournaments tu USING (tournament_id) JOIN series s USING (series_id) WHERE s.slug = $1`, slug).Scan(&games, &uncoded); err != nil {
		t.Fatalf("counting %s's games: %v", slug, err)
	}
	return games, uncoded
}

func resultLine(m BlitzMatch) string {
	line := m.Result
	if m.Game != nil {
		line += fmt.Sprintf(" game=%s %g/%s %g/%s on %s", m.Game.ShareCode, m.Game.A.Culture, m.Game.A.Outcome, m.Game.B.Culture, m.Game.B.Outcome, m.Game.Finished.UTC().Format(time.RFC3339))
	}
	if m.Ruling != "" {
		line += " ruling=" + m.Ruling
	}
	return line
}

func TestBlitzGamesAreRecordedCorrectedAndRead(t *testing.T) {
	a, reader, _, matches, b := blitzRoundOne(t)
	ctx := context.Background()
	annBob, cyDee := matches[0], matches[1]
	if err := a.RecordBlitzGame(ctx, b.slug, "2026", annBob, 1, BlitzGame{ShareCode: b.code("ABCD1234"), A: finished(250, 1), B: finished(200, 2), Finished: finishedAt}); err != nil {
		t.Fatalf("RecordBlitzGame: %v", err)
	}
	ed, err := a.BlitzEdition(ctx, b.slug, "2026")
	if err != nil {
		t.Fatalf("BlitzEdition: %v", err)
	}
	m := matchOf(t, ed, annBob)
	if want := "a game=" + b.code("ABCD1234") + " 250/finished 200/finished on 2026-10-15T03:30:00Z"; resultLine(m) != want || m.GameID == nil || m.DecidedAt == nil {
		t.Fatalf("Ann v Bob = %q (game %v, decided %v), want %q with a game id and a time", resultLine(m), m.GameID, m.DecidedAt, want)
	}
	gameID := *m.GameID

	var name, stage, group, state, code, date, finishedUTC string
	var seats []string
	if err := a.pool.QueryRow(ctx, `
		SELECT g.name, st.label, gr.name, g.state, g.share_code, g.date::text, to_char(g.finished_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI'),
		       array_agg(p.name || ' ' || s.culture || ' ' || s.place || ' ' || s.outcome ORDER BY s.seat)
		FROM games g JOIN groups gr USING (group_id) JOIN stages st USING (stage_id) JOIN seats s USING (game_id) JOIN players p USING (player_id)
		WHERE g.game_id = $1 GROUP BY 1, 2, 3, 4, 5, 6, 7`, gameID).Scan(&name, &stage, &group, &state, &code, &date, &finishedUTC, &seats); err != nil {
		t.Fatalf("reading the game: %v", err)
	}
	if got := fmt.Sprint(name, "|", stage, "|", group, "|", state, "|", code, "|", date, "|", finishedUTC, "|", seats); got != b.n("US Open")+" 2026 Round 1|Round 1||played|"+b.code("ABCD1234")+"|2026-10-15|2026-10-15T03:30|["+b.n("Ann")+" 250 1 finished "+b.n("Bob")+" 200 2 finished]" {
		t.Errorf("the game = %s, want it under stage Round 1, played, on its finish's UTC day, with Ann first and Bob second", got)
	}
	var players int
	if err := a.pool.QueryRow(ctx, "SELECT count(*) FROM players WHERE name IN ($1, $2)", b.n("Ann"), b.n("Bob")).Scan(&players); err != nil || players != 2 {
		t.Errorf("players Ann and Bob = %d, %v; want both (Ann added, Bob kept)", players, err)
	}

	// A correction changes the one game: Bob wins now, then equal cultures draw, with no second game row.
	if err := a.RecordBlitzGame(ctx, b.slug, "2026", annBob, 1, BlitzGame{ShareCode: b.code("ABCD1234"), A: finished(250, 1), B: finished(260, 2), Finished: finishedAt}); err != nil {
		t.Fatalf("RecordBlitzGame(correction): %v", err)
	}
	if ed, _ = a.BlitzEdition(ctx, b.slug, "2026"); resultLine(matchOf(t, ed, annBob)) != "b game="+b.code("ABCD1234")+" 250/finished 260/finished on 2026-10-15T03:30:00Z" {
		t.Errorf("after the correction: %q, want Bob's win", resultLine(matchOf(t, ed, annBob)))
	}
	if err := a.RecordBlitzGame(ctx, b.slug, "2026", annBob, 1, BlitzGame{ShareCode: b.code("ABCD1234"), A: finished(250, 1), B: finished(250, 2), Finished: finishedAt}); err != nil {
		t.Fatalf("RecordBlitzGame(draw): %v", err)
	}
	ed, _ = a.BlitzEdition(ctx, b.slug, "2026")
	if m := matchOf(t, ed, annBob); m.Result != "draw" || *m.GameID != gameID {
		t.Errorf("after the draw: %q game %v, want draw on game %d", m.Result, m.GameID, gameID)
	}
	if games, _ := seriesGames(t, a, b.slug); games != 1 {
		t.Errorf("games after three recordings = %d, want 1", games)
	}
	if err := a.pool.QueryRow(ctx, "SELECT array_agg(place ORDER BY seat) FROM seats WHERE game_id = $1", gameID).Scan(&seats); err != nil || fmt.Sprint(seats) != "[1 1]" {
		t.Errorf("a draw's places = %v, %v; want both first", seats, err)
	}

	// A resigned player loses with culture 0 and the second place, whatever was typed.
	if err := a.RecordBlitzGame(ctx, b.slug, "2026", cyDee, 1, BlitzGame{ShareCode: b.code("EFGH5678"), A: finished(180, 1), B: BlitzSide{Culture: 190, Outcome: "resigned", Turn: 2}, Finished: finishedAt}); err != nil {
		t.Fatalf("RecordBlitzGame(resigned): %v", err)
	}
	public, err := reader.BlitzEdition(ctx, b.slug, "2026")
	if err != nil {
		t.Fatalf("the site's BlitzEdition: %v", err)
	}
	if got := resultLine(matchOf(t, public, cyDee)); got != "a game="+b.code("EFGH5678")+" 180/finished 0/resigned on 2026-10-15T03:30:00Z" {
		t.Errorf("the site's Cy v Dee = %q, want Cy's win with Dee at 0, resigned", got)
	}
}

func TestBlitzGamesThatCannotBeRecorded(t *testing.T) {
	t.Parallel()
	t.Run("blitz games that cannot be recorded", func(t *testing.T) {
		a, _, ids, b := blitzWithEntrants(t)
		ctx := context.Background()
		eve, err := a.AddBlitzEntrants(ctx, b.slug, "2026", []BlitzEntrant{{Name: b.n("Eve"), Zone: "UTC"}})
		if err != nil {
			t.Fatalf("AddBlitzEntrants(Eve): %v", err)
		}
		r1, err := a.AddBlitzRound(ctx, b.slug, "2026", BlitzRound{Method: "dutch", Order: "rating", Seed: 8, Matches: []BlitzMatch{{A: ids[0], B: &ids[1]}, {A: ids[2], B: &ids[3]}, {A: eve[0]}}})
		if err != nil {
			t.Fatalf("AddBlitzRound: %v", err)
		}
		matches, bye := []int64{r1.Matches[0].ID, r1.Matches[1].ID}, r1.Matches[2]
		if err := a.RecordBlitzGame(ctx, b.slug, "2026", matches[0], 1, BlitzGame{ShareCode: b.code("ABCD1234"), A: finished(250, 1), B: finished(200, 2), Finished: finishedAt}); err != nil {
			t.Fatalf("RecordBlitzGame: %v", err)
		}
		game := BlitzGame{ShareCode: b.code("EFGH5678"), A: finished(180, 1), B: finished(170, 2), Finished: finishedAt}
		tests := []struct {
			name  string
			match int64
			game  BlitzGame
			want  error
		}{
			{"an unknown match", 999, game, ErrNoBlitzMatch},
			{"a bye", bye.ID, game, ErrBlitzBye},
			{"a code already on another game", matches[1], BlitzGame{ShareCode: b.code("ABCD1234"), A: finished(180, 1), B: finished(170, 2), Finished: finishedAt}, &BlitzShareCodeError{}},
			{"a code already on another game, typed in lower case", matches[1], BlitzGame{ShareCode: b.code("abcd1234"), A: finished(180, 1), B: finished(170, 2), Finished: finishedAt}, &BlitzShareCodeError{}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				err := a.RecordBlitzGame(ctx, b.slug, "2026", tt.match, 1, tt.game)
				var taken *BlitzShareCodeError
				if _, ok := tt.want.(*BlitzShareCodeError); ok {
					if !errors.As(err, &taken) || taken.GameID == 0 {
						t.Errorf("RecordBlitzGame = %v, want a BlitzShareCodeError naming the game", err)
					}
					return
				}
				if !errors.Is(err, tt.want) {
					t.Errorf("RecordBlitzGame = %v, want %v", err, tt.want)
				}
			})
		}
		if games, _ := seriesGames(t, a, b.slug); games != 1 {
			t.Errorf("games after the refusals = %d, want the one recorded", games)
		}
	})

	t.Run("a game needs no share code", func(t *testing.T) {
		a, _, _, matches, b := blitzRoundOne(t)
		ctx := context.Background()
		for _, m := range matches {
			if err := a.RecordBlitzGame(ctx, b.slug, "2026", m, 1, BlitzGame{ShareCode: " ", A: finished(250, 1), B: finished(200, 2), Finished: finishedAt}); err != nil {
				t.Fatalf("RecordBlitzGame(match %d) with no code: %v", m, err)
			}
		}
		ed, err := a.BlitzEdition(ctx, b.slug, "2026")
		if err != nil {
			t.Fatalf("BlitzEdition: %v", err)
		}
		for _, id := range matches {
			if m := matchOf(t, ed, id); m.Game == nil || m.Game.ShareCode != "" || m.Result != "a" {
				t.Errorf("match %d = %q, want won by A with a game and no code", id, resultLine(m))
			}
		}
		if _, none := seriesGames(t, a, b.slug); none != 2 {
			t.Errorf("games stored without a code = %d, want 2", none)
		}
	})
}

func TestBlitzRulingsDecideAMatch(t *testing.T) {
	t.Parallel()
	t.Run("blitz rulings decide a match", func(t *testing.T) {
		a, reader, _, matches, b := blitzRoundOne(t)
		ctx := context.Background()
		annBob, cyDee := matches[0], matches[1]
		if err := a.RecordBlitzRuling(ctx, b.slug, "2026", cyDee, "double_loss", "Neither player answered the scheduling messages"); err != nil {
			t.Fatalf("RecordBlitzRuling: %v", err)
		}
		public, err := reader.BlitzEdition(ctx, b.slug, "2026")
		if err != nil {
			t.Fatalf("the site's BlitzEdition: %v", err)
		}
		if got := resultLine(matchOf(t, public, cyDee)); got != "double_loss ruling=Neither player answered the scheduling messages" {
			t.Errorf("the ruling read back = %q", got)
		}

		// A ruling may overrule a played game, which stays; recording the game again puts its result back.
		if err := a.RecordBlitzGame(ctx, b.slug, "2026", annBob, 1, BlitzGame{ShareCode: b.code("ABCD1234"), A: finished(250, 1), B: finished(200, 2), Finished: finishedAt}); err != nil {
			t.Fatalf("RecordBlitzGame: %v", err)
		}
		if err := a.RecordBlitzRuling(ctx, b.slug, "2026", annBob, "b", "Ann used a banned account"); err != nil {
			t.Fatalf("RecordBlitzRuling(overrule): %v", err)
		}
		ed, _ := a.BlitzEdition(ctx, b.slug, "2026")
		if got := resultLine(matchOf(t, ed, annBob)); got != "b game="+b.code("ABCD1234")+" 250/finished 200/finished on 2026-10-15T03:30:00Z ruling=Ann used a banned account" {
			t.Errorf("the overruled game = %q, want Bob's win by ruling with the game kept", got)
		}
		if err := a.RecordBlitzGame(ctx, b.slug, "2026", annBob, 1, BlitzGame{ShareCode: b.code("ABCD1234"), A: finished(250, 1), B: finished(200, 2), Finished: finishedAt}); err != nil {
			t.Fatalf("RecordBlitzGame(again): %v", err)
		}
		if ed, _ = a.BlitzEdition(ctx, b.slug, "2026"); resultLine(matchOf(t, ed, annBob)) != "a game="+b.code("ABCD1234")+" 250/finished 200/finished on 2026-10-15T03:30:00Z" {
			t.Errorf("the game recorded again = %q, want Ann's win and no ruling", resultLine(matchOf(t, ed, annBob)))
		}

		for _, tt := range []struct {
			name, result, reason string
			match                int64
			want                 error
		}{
			{"an unknown match", "a", "x", 999, ErrNoBlitzMatch},
		} {
			t.Run(tt.name, func(t *testing.T) {
				if err := a.RecordBlitzRuling(ctx, b.slug, "2026", tt.match, tt.result, tt.reason); !errors.Is(err, tt.want) {
					t.Errorf("RecordBlitzRuling = %v, want %v", err, tt.want)
				}
			})
		}
	})

	t.Run("blitz rulings refuse a bye", func(t *testing.T) {
		a, _, ids, b := blitzWithEntrants(t)
		ctx := context.Background()
		eve, err := a.AddBlitzEntrants(ctx, b.slug, "2026", []BlitzEntrant{{Name: b.n("Eve"), Zone: "UTC"}})
		if err != nil {
			t.Fatalf("AddBlitzEntrants(Eve): %v", err)
		}
		r1, err := a.AddBlitzRound(ctx, b.slug, "2026", BlitzRound{Method: "dutch", Order: "rating", Seed: 8, Matches: []BlitzMatch{{A: ids[0], B: &ids[1]}, {A: ids[2], B: &ids[3]}, {A: eve[0]}}})
		if err != nil {
			t.Fatalf("AddBlitzRound: %v", err)
		}
		if err := a.RecordBlitzRuling(ctx, b.slug, "2026", r1.Matches[2].ID, "a", "Eve played alone"); !errors.Is(err, ErrBlitzBye) {
			t.Errorf("RecordBlitzRuling on a bye = %v, want ErrBlitzBye", err)
		}
	})
}

func TestBlitzRoundsWaitForResultsAndKeepDecidedMatches(t *testing.T) {
	a, _, ids, matches, b := blitzRoundOne(t)
	ctx := context.Background()
	ann, bob, cy, dee := ids[0], ids[1], ids[2], ids[3]
	next := BlitzRound{Method: "dutch", Order: "rating", Seed: 9, Matches: []BlitzMatch{{A: ann, B: &cy}, {A: bob, B: &dee}}}
	if _, err := a.AddBlitzRound(ctx, b.slug, "2026", next); !errors.Is(err, ErrBlitzRoundUndecided) || !containsAll(err.Error(), b.n("Ann"), b.n("Bob"), b.n("Cy"), b.n("Dee")) {
		t.Errorf("round 2 before any result = %v, want ErrBlitzRoundUndecided naming both matches", err)
	}
	if err := a.RecordBlitzGame(ctx, b.slug, "2026", matches[0], 1, BlitzGame{ShareCode: b.code("ABCD1234"), A: finished(250, 1), B: finished(200, 2), Finished: finishedAt}); err != nil {
		t.Fatalf("RecordBlitzGame: %v", err)
	}
	if _, err := a.AddBlitzRound(ctx, b.slug, "2026", next); !errors.Is(err, ErrBlitzRoundUndecided) || containsAll(err.Error(), b.n("Ann")) {
		t.Errorf("round 2 with Cy v Dee open = %v, want ErrBlitzRoundUndecided naming only Cy and Dee", err)
	}

	// A decided match stays when the round's matches are replaced; the undecided one may change.
	if err := a.SetBlitzRoundMatches(ctx, b.slug, "2026", roundID(t, b, a, 1), []BlitzMatch{{A: ann, B: &bob}, {A: cy}, {A: dee}}); err != nil {
		t.Errorf("replacing round 1 keeping Ann v Bob = %v, want nil", err)
	}
	if err := a.SetBlitzRoundMatches(ctx, b.slug, "2026", roundID(t, b, a, 1), []BlitzMatch{{A: ann, B: &cy}, {A: bob, B: &dee}}); !errors.Is(err, ErrBlitzMatchDecided) {
		t.Errorf("replacing round 1 without Ann v Bob = %v, want ErrBlitzMatchDecided", err)
	}
	ed, err := a.BlitzEdition(ctx, b.slug, "2026")
	if err != nil {
		t.Fatalf("BlitzEdition: %v", err)
	}
	if m := matchOf(t, ed, matches[0]); m.Result != "a" || m.Game == nil {
		t.Errorf("Ann v Bob after the replacements = %q, want the recorded win kept", resultLine(m))
	}
	if err := a.DeleteBlitzRound(ctx, b.slug, "2026", roundID(t, b, a, 1)); !errors.Is(err, ErrBlitzRoundPlayed) {
		t.Errorf("deleting a round with a result = %v, want ErrBlitzRoundPlayed", err)
	}

	// Byes count as decided: round 2 opens once Cy and Dee each sit out.
	if _, err := a.AddBlitzRound(ctx, b.slug, "2026", next); err != nil {
		t.Errorf("round 2 with only byes open = %v, want nil", err)
	}
}

func containsAll(s string, parts ...string) bool {
	for _, p := range parts {
		if !strings.Contains(s, p) {
			return false
		}
	}
	return true
}

func roundID(t *testing.T, b built, a *AdminStore, number int) int64 {
	t.Helper()
	ed, err := a.BlitzEdition(context.Background(), b.slug, "2026")
	if err != nil {
		t.Fatalf("BlitzEdition: %v", err)
	}
	for _, r := range ed.Rounds {
		if r.Number == number {
			return r.ID
		}
	}
	t.Fatalf("no round %d", number)
	return 0
}
