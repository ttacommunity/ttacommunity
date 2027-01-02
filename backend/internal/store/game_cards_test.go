//go:build integration

package store

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// cardCaller signs in a new Discord account, in admin's list with role unless role is empty, and returns its session.
func cardCaller(t *testing.T, pool *pgxpool.Pool, role string) []byte {
	t.Helper()
	token := "card-session-" + snowflake()
	id := Identity{Provider: "discord", Subject: snowflake(), Username: unique("card_caller")}
	addSignedIn(t, pool, id, token)
	if role != "" {
		exec(t, pool, "listing a card admin", `INSERT INTO admins (discord_id, name, role) VALUES ($1, $2, $3)`, id.Subject, id.Username, role)
	}
	return tokenHash(token)
}

// playedGame adds a played game with seats for new players and returns its id.
func playedGame(t *testing.T, pool *pgxpool.Pool, seats int) int64 {
	t.Helper()
	ctx := context.Background()
	var gameID int64
	if err := pool.QueryRow(ctx, `
		WITH b AS (INSERT INTO import_batches (source) VALUES ('load') RETURNING batch_id)
		INSERT INTO games (batch_id, source_file, source_line, name, date, state, glicko_eligible)
		SELECT batch_id, 'test', 1, $1, '2026-10-01', 'played', true FROM b RETURNING game_id`, unique("card game")).Scan(&gameID); err != nil {
		t.Fatalf("adding a played game: %v", err)
	}
	for seat := 1; seat <= seats; seat++ {
		name := unique("card_seat")
		ensurePlayers(t, pool, name)
		exec(t, pool, "adding a seat", `
			INSERT INTO seats (game_id, seat, player_id, culture, place, outcome)
			SELECT $1, $2, player_id, 100, $2, 'finished' FROM players WHERE name = $3`, gameID, seat, name)
	}
	return gameID
}

// logCards writes one seat's logged leaders and wonders straight into the table.
func logCards(t *testing.T, pool *pgxpool.Pool, gameID int64, seat int, leaders, wonders []string) {
	t.Helper()
	exec(t, pool, "logging cards", `INSERT INTO game_seat_cards (game_id, seat, leaders, wonders) VALUES ($1, $2, $3, $4)`,
		gameID, seat, leaders, wonders)
}

// seatedIn links the account of session to a new member for the player in seat 1 of game, banned or not.
func seatedIn(t *testing.T, pool *pgxpool.Pool, session []byte, game int64, banned bool) {
	t.Helper()
	exec(t, pool, "linking a player of the game", `
		WITH m AS (
			INSERT INTO members (tta_name, player_id, banned, banned_at)
			SELECT $3, player_id, $4, CASE WHEN $4 THEN now() END FROM seats WHERE game_id = $2 AND seat = 1 RETURNING member_id)
		UPDATE accounts SET member_id = (SELECT member_id FROM m), linked_how = 'cge', linked_at = now()
		WHERE account_id = (SELECT l.account_id FROM player_sessions s JOIN logins l USING (login_id) WHERE s.token_hash = $1)`,
		session, game, unique("card_member"), banned)
}

func TestWhoseSessionWritesCards(t *testing.T) {
	ctx := context.Background()
	pool := shared(t)
	p := NewPlayerStore(asPlayerLogin(t, pool))
	sig := make([]float32, 32)
	expired := signInAt.Add(SessionLife + time.Hour)
	for _, tc := range []struct {
		name       string
		role       string
		seated     bool
		elsewhere  bool
		banned     bool
		at         time.Time
		noToken    bool
		wantSave   error
		wantSprite error
	}{
		{name: "admin", role: RoleAdmin, at: signInAt},
		{name: "owner", role: RoleOwner, at: signInAt},
		{name: "tester", role: RoleTester, at: signInAt, wantSave: ErrNotYourGame, wantSprite: ErrNotAdmin},
		{name: "organiser", role: RoleOrganiser, at: signInAt, wantSave: ErrNotYourGame, wantSprite: ErrNotAdmin},
		{name: "player of the game", seated: true, at: signInAt, wantSprite: ErrNotAdmin},
		{name: "banned player of the game", seated: true, banned: true, at: signInAt, wantSave: ErrNotYourGame, wantSprite: ErrNotAdmin},
		{name: "player not in the game", elsewhere: true, at: signInAt, wantSave: ErrNotYourGame, wantSprite: ErrNotAdmin},
		{name: "player of the game, session expired", seated: true, at: expired, wantSave: ErrNotYourGame, wantSprite: ErrNotAdmin},
		{name: "admin, session expired", role: RoleAdmin, at: expired, wantSave: ErrNotYourGame, wantSprite: ErrNotAdmin},
		{name: "no session", at: signInAt, noToken: true, wantSave: ErrNotYourGame, wantSprite: ErrNotAdmin},
	} {
		t.Run(tc.name, func(t *testing.T) {
			session := cardCaller(t, pool, tc.role)
			game := playedGame(t, pool, 2)
			if tc.seated {
				seatedIn(t, pool, session, game, tc.banned)
			}
			if tc.elsewhere {
				seatedIn(t, pool, session, playedGame(t, pool, 1), false)
			}
			if tc.noToken {
				session = nil
			}
			err := p.SaveGameCards(ctx, session, tc.at, game, []SeatCardsInput{{Seat: 2, Leaders: []string{"moses"}}})
			if !errors.Is(err, tc.wantSave) {
				t.Errorf("SaveGameCards err = %v, want %v", err, tc.wantSave)
			}
			if _, err := p.SaveCardSprites(ctx, session, tc.at, []CardSpriteInput{{CardID: "boudica", Kind: "leader", Signature: sig}}); !errors.Is(err, tc.wantSprite) {
				t.Errorf("SaveCardSprites err = %v, want %v", err, tc.wantSprite)
			}
		})
	}
}

func TestThePlayerLoginCannotWriteTheCardTablesItself(t *testing.T) {
	ctx := context.Background()
	pool := shared(t)
	player := asPlayerLogin(t, pool)
	game := playedGame(t, pool, 1)
	for _, tc := range []struct {
		table, write string
		args         []any
	}{
		{"game_seat_cards", `INSERT INTO game_seat_cards (game_id, seat, leaders) VALUES ($1, 1, '{moses}')`, []any{game}},
		{"game_seat_cards", `DELETE FROM game_seat_cards WHERE game_id = $1`, []any{game}},
		{"card_sprites", `INSERT INTO card_sprites (card_id, kind, signature) VALUES ('homer', 'leader', $1)`, []any{make([]float32, 32)}},
		{"card_sprites", `DELETE FROM card_sprites WHERE sprite_id = $1`, []any{int64(1)}},
		{"pulse_match_seat_cards", `DELETE FROM pulse_match_seat_cards WHERE match_id = $1`, []any{int64(1)}},
	} {
		t.Run(tc.table+" "+strings.Fields(tc.write)[0], func(t *testing.T) {
			_, err := player.Exec(ctx, tc.write, tc.args...)
			var pg *pgconn.PgError
			if !errors.As(err, &pg) || pg.Code != "42501" {
				t.Errorf("%s as ratings_player: err = %v, want permission denied (42501)", tc.write, err)
			}
		})
	}
}

func TestAnAdminSavesAndClearsAGamesCards(t *testing.T) {
	ctx := context.Background()
	pool := shared(t)
	r := NewRatingsReader(pool)
	p := NewPlayerStore(asPlayerLogin(t, pool))
	admin := cardCaller(t, pool, RoleAdmin)
	game := playedGame(t, pool, 2)

	if err := p.SaveGameCards(ctx, admin, signInAt, game, []SeatCardsInput{
		{Seat: 1, Leaders: []string{"nelson_mandela", "moses"}, Wonders: []string{"eiffel_tower", "pyramids"}},
		{Seat: 2, Leaders: []string{"julius_caesar"}, Wonders: []string{"colossus"}},
	}); err != nil {
		t.Fatalf("SaveGameCards: %v", err)
	}
	got, err := r.GameCards(ctx, game)
	if err != nil {
		t.Fatalf("GameCards: %v", err)
	}
	if len(got.Seats) != 2 || !slices.Equal(got.Seats[0].Leaders, []string{"moses", "nelson_mandela"}) {
		t.Fatalf("seats = %+v, want 2, seat 1 leading [moses nelson_mandela]", got.Seats)
	}
	if err := p.SaveGameCards(ctx, admin, signInAt, game, []SeatCardsInput{{Seat: 2}}); err != nil {
		t.Fatalf("SaveGameCards clearing seat 2: %v", err)
	}
	if got, _ := r.GameCards(ctx, game); len(got.Seats[1].Leaders) != 0 || len(got.Seats[1].Wonders) != 0 {
		t.Fatalf("seat 2 after clearing = %+v, want empty", got.Seats[1])
	}

	for _, tc := range []struct {
		name  string
		game  int64
		seats []SeatCardsInput
		want  error
	}{
		{name: "a game not played", game: -1, seats: []SeatCardsInput{{Seat: 1, Leaders: []string{"moses"}}}, want: ErrGameNotFound},
		{name: "a seat not in the game", game: game, seats: []SeatCardsInput{{Seat: 3, Leaders: []string{"moses"}}}, want: ErrBadGameCards},
		{name: "an unknown card", game: game, seats: []SeatCardsInput{{Seat: 1, Leaders: []string{"nobody"}}}, want: ErrBadGameCards},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := p.SaveGameCards(ctx, admin, signInAt, tc.game, tc.seats); !errors.Is(err, tc.want) {
				t.Errorf("SaveGameCards err = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestCardStatsNormalizedScoringAndFilters(t *testing.T) {
	ctx := context.Background()
	pool := shared(t)
	r := NewRatingsReader(pool)

	ensurePlayers(t, pool, "cs_p1", "cs_p2", "cs_p3", "cs_p4")
	var p1ID int64
	if err := pool.QueryRow(ctx, "SELECT player_id FROM players WHERE name = 'cs_p1'").Scan(&p1ID); err != nil {
		t.Fatal(err)
	}

	var batchID, g2ID, g4ID int64
	if err := pool.QueryRow(ctx, `INSERT INTO import_batches (source) VALUES ('load') RETURNING batch_id`).Scan(&batchID); err != nil {
		t.Fatal(err)
	}
	// 2P game: cs_p1 wins (score 1.0) with moses; cs_p2 loses (score 0.0) with pyramids.
	if err := pool.QueryRow(ctx, `
		INSERT INTO games (batch_id, source_file, source_line, name, date, state, glicko_eligible)
		VALUES ($1, 'test_cs', 1, 'cs 2p', $2, 'played', true)
		RETURNING game_id`, batchID, time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC)).Scan(&g2ID); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, "2p seats", `
		INSERT INTO seats (game_id, seat, player_id, culture, place, outcome)
		SELECT $1, s.seat, pl.player_id, s.culture, s.place, 'finished'
		FROM (VALUES (1, 'cs_p1', 200.0, 1), (2, 'cs_p2', 150.0, 2)) AS s(seat, name, culture, place)
		JOIN players pl ON pl.name = s.name`, g2ID)
	logCards(t, pool, g2ID, 1, []string{"moses"}, []string{"pyramids"})
	logCards(t, pool, g2ID, 2, []string{"homer"}, []string{})

	// 4P unrated game: cs_p1 finishes 2nd (score 2/3) with moses + pyramids.
	if err := pool.QueryRow(ctx, `
		INSERT INTO games (batch_id, source_file, source_line, name, date, state, glicko_eligible)
		VALUES ($1, 'test_cs', 2, 'cs 4p', $2, 'played', false)
		RETURNING game_id`, batchID, time.Date(2026, 10, 3, 0, 0, 0, 0, time.UTC)).Scan(&g4ID); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, "4p seats", `
		INSERT INTO seats (game_id, seat, player_id, culture, place, outcome)
		SELECT $1, s.seat, pl.player_id, s.culture, s.place, 'finished'
		FROM (VALUES (1, 'cs_p2', 250.0, 1), (2, 'cs_p1', 200.0, 2), (3, 'cs_p3', 150.0, 3), (4, 'cs_p4', 100.0, 4)) AS s(seat, name, culture, place)
		JOIN players pl ON pl.name = s.name`, g4ID)
	logCards(t, pool, g4ID, 2, []string{"moses"}, []string{"pyramids"})

	// Filter to cs_p1 across all player counts: moses & pyramids appeared twice (1.0 and 2/3 => avg 5/6).
	res, err := r.CardStats(ctx, CardStatsFilter{Player: "cs_p1"})
	if err != nil {
		t.Fatalf("CardStats(cs_p1): %v", err)
	}
	if res.LoggedGames != 2 {
		t.Fatalf("LoggedGames = %d, want 2", res.LoggedGames)
	}
	var moses *CardStat
	for i := range res.Cards {
		if res.Cards[i].ID == "moses" {
			moses = &res.Cards[i]
			break
		}
	}
	if moses == nil || moses.Appearances != 2 || moses.Wins != 1 || math.Abs(moses.AvgScore-(5.0/6.0)) > 1e-6 {
		t.Fatalf("moses stat = %+v, want appearances=2 wins=1 avg=0.833333", moses)
	}
	// Opponent cs_p2's leader (homer) must not be counted in cs_p1's personal stats.
	for _, c := range res.Cards {
		if c.ID == "homer" && c.Appearances != 0 {
			t.Fatalf("homer appeared %d times in cs_p1 personal stats, want 0", c.Appearances)
		}
	}

	// Filter to 4P unrated: moses avg = 2/3.
	res4, err := r.CardStats(ctx, CardStatsFilter{Player: "cs_p1", Players: 4, Rated: "unrated"})
	if err != nil {
		t.Fatalf("CardStats(4p unrated): %v", err)
	}
	if res4.LoggedGames != 1 {
		t.Fatalf("4p LoggedGames = %d, want 1", res4.LoggedGames)
	}
	for _, c := range res4.Cards {
		if c.ID == "moses" && (c.Appearances != 1 || math.Abs(c.AvgScore-(2.0/3.0)) > 1e-6) {
			t.Fatalf("4p moses = %+v, want appearances=1 avg=0.666667", c)
		}
	}
}

func TestAnAdminAddsASpriteFromTheSite(t *testing.T) {
	ctx := context.Background()
	pool := shared(t)
	r := NewRatingsReader(pool)
	p := NewPlayerStore(asPlayerLogin(t, pool))
	admin := cardCaller(t, pool, RoleAdmin)

	sig := make([]float32, 32)
	sig[0] = float32(len(t.Name()))
	thumb := "data:image/png;base64,iVBORw0KGgo="
	if n, err := p.SaveCardSprites(ctx, admin, signInAt, []CardSpriteInput{{CardID: "boudica", Kind: "leader", Signature: sig, Thumbnail: thumb}}); err != nil || n != 1 {
		t.Fatalf("SaveCardSprites = (%d, %v), want (1, nil)", n, err)
	}
	got, err := r.CardSprites(ctx)
	if err != nil {
		t.Fatalf("CardSprites: %v", err)
	}
	if !slices.ContainsFunc(got, func(sp CardSprite) bool {
		return sp.CardID == "boudica" && sp.Thumbnail == thumb && sp.Signature[0] == sig[0]
	}) {
		t.Fatalf("the saved boudica sprite is not among CardSprites")
	}
}

func TestAdminsLoginMovesAndRemovesASprite(t *testing.T) {
	ctx := context.Background()
	pool := shared(t)
	a := NewAdminStore(asAdminLogin(t, pool))
	var sprite int64
	if err := pool.QueryRow(ctx, `INSERT INTO card_sprites (card_id, kind, signature) VALUES ('homer', 'leader', $1) RETURNING sprite_id`, make([]float32, 32)).Scan(&sprite); err != nil {
		t.Fatal(err)
	}
	if moved, err := a.UpdateCardSprite(ctx, sprite, "pyramids"); err != nil || moved.CardID != "pyramids" || moved.Kind != "wonder" {
		t.Fatalf("UpdateCardSprite = (%+v, %v), want the wonder pyramids", moved, err)
	}
	if err := a.DeleteCardSprite(ctx, sprite); err != nil {
		t.Fatalf("DeleteCardSprite: %v", err)
	}
	if err := a.DeleteCardSprite(ctx, sprite); !errors.Is(err, ErrSpriteNotFound) {
		t.Fatalf("DeleteCardSprite again err = %v, want ErrSpriteNotFound", err)
	}
}

func TestImportGameCardsAndFilters(t *testing.T) {
	ctx := context.Background()
	pool := alone(t) // publishes a run of the community ranking, which locks out other tests' writes to games
	r := NewRatingsReader(pool)
	a := NewAdminStore(pool)

	ensurePlayers(t, pool, "igc_p1", "igc_p2", "igc_p3", "igc_p4")
	var p1ID, p2ID, p3ID, p4ID int64
	if err := pool.QueryRow(ctx, "SELECT player_id FROM players WHERE name = 'igc_p1'").Scan(&p1ID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "SELECT player_id FROM players WHERE name = 'igc_p2'").Scan(&p2ID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "SELECT player_id FROM players WHERE name = 'igc_p3'").Scan(&p3ID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "SELECT player_id FROM players WHERE name = 'igc_p4'").Scan(&p4ID); err != nil {
		t.Fatal(err)
	}
	// Add a CGE alias for p2 so Tier 2 alias matching is exercised.
	exec(t, pool, "adding alias", `INSERT INTO player_accounts (cge_user, player_id, name) VALUES (9901001, $1, 'igc_p2_alias') ON CONFLICT (cge_user) DO UPDATE SET player_id = EXCLUDED.player_id, name = EXCLUDED.name`, p2ID)

	// Build two series: a regular league and a team tournament.
	var batchID, ffaSeriesID, teamSeriesID, ffaTournID, teamTournID, ffaStageID, teamStageID, ffaGroupID, teamGroupID int64
	if err := pool.QueryRow(ctx, `INSERT INTO import_batches (source) VALUES ('load') RETURNING batch_id`).Scan(&batchID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO series (slug, name, kind) VALUES ('igc_league', 'IGC Test League', 'league') RETURNING series_id`).Scan(&ffaSeriesID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO series (slug, name, kind) VALUES ('igc_team', 'IGC Team Cup', 'cup') RETURNING series_id`).Scan(&teamSeriesID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO tournaments (series_id, label) VALUES ($1, '2026') RETURNING tournament_id`, ffaSeriesID).Scan(&ffaTournID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO tournaments (series_id, label) VALUES ($1, '2025') RETURNING tournament_id`, teamSeriesID).Scan(&teamTournID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO stages (tournament_id, label) VALUES ($1, '') RETURNING stage_id`, ffaTournID).Scan(&ffaStageID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO stages (tournament_id, label) VALUES ($1, '') RETURNING stage_id`, teamTournID).Scan(&teamStageID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO groups (stage_id, name) VALUES ($1, '') RETURNING group_id`, ffaStageID).Scan(&ffaGroupID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO groups (stage_id, name) VALUES ($1, '') RETURNING group_id`, teamStageID).Scan(&teamGroupID); err != nil {
		t.Fatal(err)
	}

	var g2ID, g4ffaID, g4teamID, gExistingID int64
	if err := pool.QueryRow(ctx, `INSERT INTO games (batch_id, source_file, source_line, name, share_code, date, state, glicko_eligible, group_id) VALUES ($1, 'test', 1, 'igc 2p', 'IGCCODE2P', '2026-06-01', 'played', true, $2) RETURNING game_id`, batchID, ffaGroupID).Scan(&g2ID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO games (batch_id, source_file, source_line, name, share_code, date, state, glicko_eligible, group_id) VALUES ($1, 'test', 2, 'igc 4p ffa', 'IGCCODE4F', '2026-07-01', 'played', true, $2) RETURNING game_id`, batchID, ffaGroupID).Scan(&g4ffaID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO games (batch_id, source_file, source_line, name, share_code, date, state, glicko_eligible, group_id) VALUES ($1, 'test', 3, 'igc 4p team', 'IGCCODE4T', '2025-08-01', 'played', false, $2) RETURNING game_id`, batchID, teamGroupID).Scan(&g4teamID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO games (batch_id, source_file, source_line, name, share_code, date, state, glicko_eligible, group_id) VALUES ($1, 'test', 4, 'igc existing', 'IGCCODEX', '2026-09-01', 'played', true, $2) RETURNING game_id`, batchID, ffaGroupID).Scan(&gExistingID); err != nil {
		t.Fatal(err)
	}

	exec(t, pool, "g2 seats", `INSERT INTO seats (game_id, seat, player_id, culture, place, outcome) VALUES ($1, 1, $2, 200, 1, 'finished'), ($1, 2, $3, 180, 2, 'finished')`, g2ID, p1ID, p2ID)
	exec(t, pool, "g4ffa seats", `INSERT INTO seats (game_id, seat, player_id, culture, place, outcome) VALUES ($1, 1, $2, 250, 1, 'finished'), ($1, 2, $3, 220, 2, 'finished'), ($1, 3, $4, 190, 3, 'finished'), ($1, 4, $5, 160, 4, 'finished')`, g4ffaID, p1ID, p2ID, p3ID, p4ID)
	exec(t, pool, "g4team seats", `INSERT INTO seats (game_id, seat, player_id, culture, place, outcome) VALUES ($1, 1, $2, 250, 1, 'finished'), ($1, 2, $3, 220, 2, 'finished'), ($1, 3, $4, 190, 3, 'finished'), ($1, 4, $5, 160, 4, 'finished')`, g4teamID, p1ID, p2ID, p3ID, p4ID)
	exec(t, pool, "gExisting seats", `INSERT INTO seats (game_id, seat, player_id, culture, place, outcome) VALUES ($1, 1, $2, 200, 1, 'finished'), ($1, 2, $3, 180, 2, 'finished')`, gExistingID, p1ID, p2ID)

	// Pre-log gExisting with homer on seat 1.
	logCards(t, pool, gExistingID, 1, []string{"homer"}, []string{})

	seat1 := 1
	input := []ImportGameCardsInput{
		{
			// Tier 1 explicit seat + Tier 2 alias name match (with nil seat).
			ShareCode: "igccode2p", SeatCount: 2,
			Placements: []ImportPlacementInput{
				{Placement: 1, Seat: &seat1, PlayerName: "igc_p1", Leaders: []string{"moses"}, Wonders: []string{"pyramids"}},
				{Placement: 2, Seat: nil, OcrName: "igc_p2_alias", Leaders: []string{"boudica"}, Wonders: []string{"colossus"}},
			},
		},
		{
			// Tier 2 exact name + Tier 3 rank fallback (no seat, no name).
			ShareCode: "IGCCODE4F", SeatCount: 4,
			Placements: []ImportPlacementInput{
				{Placement: 1, PlayerName: "igc_p1", Leaders: []string{"cleopatra"}},
				{Placement: 2, Leaders: []string{"aristotle"}},
				{Placement: 3, Leaders: []string{"confucius"}},
				{Placement: 4, Leaders: []string{"sun_tzu"}},
			},
		},
		{
			// Team game (unrated, 2025).
			ShareCode: "IGCCODE4T", SeatCount: 4,
			Placements: []ImportPlacementInput{
				{Placement: 1, Seat: &seat1, PlayerName: "igc_p1", Leaders: []string{"hammurabi"}},
			},
		},
		{
			// Already logged game.
			ShareCode: "IGCCODEX", SeatCount: 2,
			Placements: []ImportPlacementInput{
				{Placement: 1, Seat: &seat1, PlayerName: "igc_p1", Leaders: []string{"julius_caesar"}},
			},
		},
		{ShareCode: "NO_SUCH_GAME", SeatCount: 2, Placements: nil},
	}

	// 1. Dry-run writes nothing and skips existing.
	dryRes, err := a.ImportGameCards(ctx, input, true, false)
	if err != nil {
		t.Fatalf("dry-run ImportGameCards: %v", err)
	}
	if !dryRes.DryRun || dryRes.MatchedGames != 4 || dryRes.ImportedGames != 3 || dryRes.SkippedExisting != 1 || dryRes.UnmatchedGames != 1 {
		t.Fatalf("unexpected dryRes: %+v", dryRes)
	}
	if dryRes.BySeat != 2 || dryRes.ByName != 2 || dryRes.ByRank != 3 {
		t.Fatalf("unexpected resolution counts: seat=%d name=%d rank=%d", dryRes.BySeat, dryRes.ByName, dryRes.ByRank)
	}
	if gc, err := r.GameCards(ctx, g2ID); err != nil || len(gc.Seats[0].Leaders) != 0 {
		t.Fatalf("dry-run modified DB: %+v, err=%v", gc, err)
	}

	// 2. Commit with overwrite=false.
	res, err := a.ImportGameCards(ctx, input, false, false)
	if err != nil {
		t.Fatalf("commit ImportGameCards: %v", err)
	}
	if res.ImportedGames != 3 || res.SkippedExisting != 1 {
		t.Fatalf("commit counts = %+v", res)
	}
	if gc, err := r.GameCards(ctx, g2ID); err != nil || len(gc.Seats[1].Leaders) != 1 || gc.Seats[1].Leaders[0] != "boudica" {
		t.Fatalf("g2 seat 2 alias match failed: %+v, err=%v", gc, err)
	}
	if gc, err := r.GameCards(ctx, gExistingID); err != nil || gc.Seats[0].Leaders[0] != "homer" {
		t.Fatalf("overwrite=false modified existing game: %+v, err=%v", gc, err)
	}

	// 3. Overwrite=true updates existing game; seat_count mismatch is reported.
	owRes, err := a.ImportGameCards(ctx, []ImportGameCardsInput{
		input[3],
		{ShareCode: "IGCCODE2P", SeatCount: 4, Placements: nil},
	}, false, true)
	if err != nil {
		t.Fatalf("overwrite ImportGameCards: %v", err)
	}
	if owRes.ImportedGames != 1 || owRes.MismatchedSeatCount != 1 {
		t.Fatalf("overwrite/mismatch counts = %+v", owRes)
	}
	if gc, err := r.GameCards(ctx, gExistingID); err != nil || gc.Seats[0].Leaders[0] != "julius_caesar" {
		t.Fatalf("overwrite=true did not update existing game: %+v, err=%v", gc, err)
	}

	// 4. Verify CardStats filters: series, year, 2v2, 4p_ffa, and available options.
	teamStats, err := r.CardStats(ctx, CardStatsFilter{Player: "igc_p1", Format: "2v2"})
	if err != nil {
		t.Fatalf("CardStats 2v2: %v", err)
	}
	if teamStats.LoggedGames != 1 {
		t.Fatalf("2v2 LoggedGames = %d, want 1", teamStats.LoggedGames)
	}
	ffaStats, err := r.CardStats(ctx, CardStatsFilter{Player: "igc_p1", Format: "4p_ffa"})
	if err != nil {
		t.Fatalf("CardStats 4p_ffa: %v", err)
	}
	if ffaStats.LoggedGames != 1 {
		t.Fatalf("4p_ffa LoggedGames = %d, want 1", ffaStats.LoggedGames)
	}
	yrStats, err := r.CardStats(ctx, CardStatsFilter{Player: "igc_p1", Year: 2025})
	if err != nil {
		t.Fatalf("CardStats 2025: %v", err)
	}
	if yrStats.LoggedGames != 1 {
		t.Fatalf("year=2025 LoggedGames = %d, want 1", yrStats.LoggedGames)
	}
	serStats, err := r.CardStats(ctx, CardStatsFilter{Player: "igc_p1", Series: "igc_team"})
	if err != nil {
		t.Fatalf("CardStats series: %v", err)
	}
	if serStats.LoggedGames != 1 || len(serStats.AvailableSeries) != 2 || len(serStats.AvailableYears) != 2 {
		t.Fatalf("series stats = games:%d availSeries:%+v availYears:%+v", serStats.LoggedGames, serStats.AvailableSeries, serStats.AvailableYears)
	}

	// 5. Verify Time filter (superblitz vs rest) and CardDetail combo filter.
	exec(t, pool, "mark igc_team as superblitz", `INSERT INTO ranking_series (ranking_id, series_id) SELECT r.ranking_id, $1 FROM rankings r WHERE r.slug = 'superblitz' ON CONFLICT DO NOTHING`, teamSeriesID)
	sbStats, err := r.CardStats(ctx, CardStatsFilter{Player: "igc_p1", Time: "superblitz"})
	if err != nil {
		t.Fatalf("CardStats superblitz: %v", err)
	}
	if sbStats.LoggedGames != 1 {
		t.Fatalf("superblitz LoggedGames = %d, want 1", sbStats.LoggedGames)
	}
	restStats, err := r.CardStats(ctx, CardStatsFilter{Player: "igc_p1", Time: "rest"})
	if err != nil {
		t.Fatalf("CardStats rest: %v", err)
	}
	if restStats.LoggedGames != 3 {
		t.Fatalf("rest LoggedGames = %d, want 3", restStats.LoggedGames)
	}
	detail, err := r.CardDetail(ctx, "moses", []string{"pyramids"}, CardStatsFilter{Player: "igc_p1"}, 1)
	if err != nil {
		t.Fatalf("CardDetail moses+pyramids: %v", err)
	}
	if detail.Stats.Appearances != 1 || detail.Games.Total != 1 || detail.Games.Items[0].Holder.Player != "igc_p1" {
		t.Fatalf("unexpected CardDetail: %+v", detail)
	}

	// 6. Verify PlayerMatches card filter returns only games where that player held the card.
	var runID int64
	if err := pool.QueryRow(ctx, `INSERT INTO rating_runs (ranking_id, status, published_at, engine_version, input_fingerprint) SELECT ranking_id, 'complete', now(), 'test', repeat('0', 64) FROM rankings WHERE slug = 'community' RETURNING run_id`).Scan(&runID); err != nil {
		t.Fatal(err)
	}
	_, mp, err := r.PlayerMatches(ctx, runID, "igc_p1", 0, 1, false, true, "hammurabi")
	if err != nil {
		t.Fatalf("PlayerMatches card filter: %v", err)
	}
	if mp.Total != 1 || mp.Matches[0].ID != g4teamID {
		t.Fatalf("PlayerMatches(hammurabi) = total:%d matches:%+v, want game %d", mp.Total, mp.Matches, g4teamID)
	}
}
