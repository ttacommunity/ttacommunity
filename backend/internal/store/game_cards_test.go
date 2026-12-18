//go:build integration

package store

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"
)

func TestGameCardsSaveReadAndPermissions(t *testing.T) {
	ctx := context.Background()
	pool := shared(t)
	r := NewRatingsReader(pool)
	p := NewPlayerStore(pool)

	ensurePlayers(t, pool, "gc_ann", "gc_bob", "gc_outsider")
	var annID, outsiderID int64
	if err := pool.QueryRow(ctx, "SELECT player_id FROM players WHERE name = 'gc_ann'").Scan(&annID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "SELECT player_id FROM players WHERE name = 'gc_outsider'").Scan(&outsiderID); err != nil {
		t.Fatal(err)
	}

	var batchID, gameID int64
	if err := pool.QueryRow(ctx, `INSERT INTO import_batches (source) VALUES ('load') RETURNING batch_id`).Scan(&batchID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO games (batch_id, source_file, source_line, name, date, state, glicko_eligible)
		VALUES ($1, 'test', 1, 'gc test game', '2026-10-01', 'played', true)
		RETURNING game_id`, batchID).Scan(&gameID); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, "adding seats", `
		INSERT INTO seats (game_id, seat, player_id, culture, place, outcome)
		SELECT $1, s.seat, pl.player_id, s.culture, s.place, 'finished'
		FROM (VALUES (1, 'gc_ann', 200.0, 1), (2, 'gc_bob', 150.0, 2)) AS s(seat, name, culture, place)
		JOIN players pl ON pl.name = s.name`, gameID)

	// Non-participant non-admin is refused.
	err := p.SaveGameCards(ctx, 0, outsiderID, false, gameID, []SeatCardsInput{
		{Seat: 1, Leaders: []string{"moses"}, Wonders: []string{"pyramids"}},
	})
	if !errors.Is(err, ErrNotParticipant) {
		t.Fatalf("outsider SaveGameCards err = %v, want ErrNotParticipant", err)
	}

	// Participant can save cards for all seats (share-enforced).
	err = p.SaveGameCards(ctx, 0, annID, false, gameID, []SeatCardsInput{
		{Seat: 1, Leaders: []string{"nelson_mandela", "moses"}, Wonders: []string{"eiffel_tower", "pyramids"}},
		{Seat: 2, Leaders: []string{"julius_caesar"}, Wonders: []string{"colossus"}},
	})
	if err != nil {
		t.Fatalf("participant SaveGameCards: %v", err)
	}

	got, err := r.GameCards(ctx, gameID)
	if err != nil {
		t.Fatalf("GameCards: %v", err)
	}
	if len(got.Seats) != 2 {
		t.Fatalf("got %d seats, want 2", len(got.Seats))
	}
	if got.Seats[0].Leaders[0] != "moses" || got.Seats[0].Leaders[1] != "nelson_mandela" {
		t.Fatalf("seat 1 leaders = %v, want sorted [moses nelson_mandela]", got.Seats[0].Leaders)
	}
	if got.Seats[1].Wonders[0] != "colossus" {
		t.Fatalf("seat 2 wonders = %v, want [colossus]", got.Seats[1].Wonders)
	}

	// Admin can update even if not a participant.
	err = p.SaveGameCards(ctx, 0, outsiderID, true, gameID, []SeatCardsInput{
		{Seat: 2, Leaders: nil, Wonders: nil},
	})
	if err != nil {
		t.Fatalf("admin SaveGameCards clear: %v", err)
	}
	got, err = r.GameCards(ctx, gameID)
	if err != nil {
		t.Fatalf("GameCards after clear: %v", err)
	}
	if len(got.Seats[1].Leaders) != 0 || len(got.Seats[1].Wonders) != 0 {
		t.Fatalf("seat 2 after clear = %+v, want empty", got.Seats[1])
	}

	// Verify ratings_player has the table grants SaveGameCards relies on in production.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SET LOCAL ROLE ratings_player`); err != nil {
		t.Fatalf("SET LOCAL ROLE ratings_player: %v", err)
	}
	var pc int
	if err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM seats ms WHERE ms.game_id = g.game_id) FROM games g WHERE g.game_id = $1 AND g.state = 'played'`, gameID).Scan(&pc); err != nil {
		t.Fatalf("ratings_player reading games/seats: %v", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO game_seat_cards (game_id, seat, leaders, wonders)
		VALUES ($1, 2, ARRAY['homer'], ARRAY['colossus'])
		ON CONFLICT (game_id, seat) DO UPDATE SET leaders = EXCLUDED.leaders`, gameID); err != nil {
		t.Fatalf("ratings_player writing game_seat_cards: %v", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM game_seat_cards WHERE game_id = $1 AND seat = 2`, gameID); err != nil {
		t.Fatalf("ratings_player deleting game_seat_cards: %v", err)
	}
}

func TestCardStatsNormalizedScoringAndFilters(t *testing.T) {
	ctx := context.Background()
	pool := shared(t)
	r := NewRatingsReader(pool)
	p := NewPlayerStore(pool)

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
	if err := p.SaveGameCards(ctx, 0, p1ID, false, g2ID, []SeatCardsInput{
		{Seat: 1, Leaders: []string{"moses"}, Wonders: []string{"pyramids"}},
		{Seat: 2, Leaders: []string{"homer"}},
	}); err != nil {
		t.Fatal(err)
	}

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
	if err := p.SaveGameCards(ctx, 0, p1ID, false, g4ID, []SeatCardsInput{
		{Seat: 2, Leaders: []string{"moses"}, Wonders: []string{"pyramids"}},
	}); err != nil {
		t.Fatal(err)
	}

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

func TestCardSpritesSaveReadAndRoleGrants(t *testing.T) {
	ctx := context.Background()
	pool := shared(t)
	r := NewRatingsReader(pool)
	p := NewPlayerStore(pool)

	sig := make([]float32, 32)
	for i := range sig {
		sig[i] = float32(i) / 32.0
	}
	thumb := "data:image/png;base64,iVBORw0KGgo="
	n, err := p.SaveCardSprites(ctx, 0, []CardSpriteInput{
		{CardID: "boudica", Kind: "leader", Signature: sig, Thumbnail: thumb},
	})
	if err != nil || n != 1 {
		t.Fatalf("SaveCardSprites = (%d, %v), want (1, nil)", n, err)
	}
	got, err := r.CardSprites(ctx)
	if err != nil {
		t.Fatalf("CardSprites: %v", err)
	}
	var savedID int64
	for _, sp := range got {
		if sp.CardID == "boudica" && len(sp.Signature) == 32 && sp.Thumbnail == thumb {
			savedID = sp.SpriteID
			break
		}
	}
	if savedID == 0 {
		t.Fatalf("saved boudica sprite with thumbnail not returned by CardSprites")
	}
	updated, err := p.UpdateCardSprite(ctx, savedID, "homer")
	if err != nil || updated.CardID != "homer" || updated.Thumbnail != thumb {
		t.Fatalf("UpdateCardSprite = (%+v, %v), want card_id=homer", updated, err)
	}
	if err := p.DeleteCardSprite(ctx, savedID); err != nil {
		t.Fatalf("DeleteCardSprite: %v", err)
	}

	// Verify ratings_player can insert and read card_sprites in production.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SET LOCAL ROLE ratings_player`); err != nil {
		t.Fatalf("SET LOCAL ROLE ratings_player: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO card_sprites (card_id, kind, signature) VALUES ('pyramids', 'wonder', $1)`, sig); err != nil {
		t.Fatalf("ratings_player inserting card_sprites: %v", err)
	}
}
