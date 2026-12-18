// Shared per-seat leader and wonder logs for played games, and their aggregated statistics.
package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"ttacommunity/backend/internal/ttacards"
)

var (
	// ErrGameNotFound is returned when a game does not exist or is not played.
	ErrGameNotFound = errors.New("no such played game")
	// ErrNotParticipant is returned when a non-admin tries to log cards for a game they did not play in.
	ErrNotParticipant = errors.New("you were not a participant in this game")
	// ErrBadGameCards is returned when a seat or card selection is invalid.
	ErrBadGameCards = errors.New("invalid game cards")
)

// GameSeatCards is one seat in a played game with its logged leaders and wonders.
type GameSeatCards struct {
	Seat      int
	Player    string
	Placement int
	Culture   float64
	Leaders   []string
	Wonders   []string
}

// GameCards is a played game with its seats' logged leaders and wonders.
type GameCards struct {
	GameID      int64
	Name        string
	Date        time.Time
	PlayerCount int
	Rated       bool
	Seats       []GameSeatCards
}

// SeatCardsInput is one seat's submitted leaders and wonders.
type SeatCardsInput struct {
	Seat    int
	Leaders []string
	Wonders []string
}

// CardStatsFilter narrows which logged seats contribute to CardStats.
type CardStatsFilter struct {
	Player  string
	Players int    // 0 = all, else 2, 3, or 4
	Seat    int    // 0 = all, else 1..4
	Rated   string // "", "all", "rated", "unrated"
	Kind    string // "", "leader", "wonder"
	Age     string // "", "A", "I", "II", "III"
}

// CardStat is one leader or wonder's aggregated appearances and normalized score.
type CardStat struct {
	ID          string
	Name        string
	Age         ttacards.Age
	Kind        ttacards.Kind
	Appearances int
	Wins        int
	AvgScore    float64
}

// CardStatsResult holds the matching card statistics and the number of distinct logged games counted.
type CardStatsResult struct {
	LoggedGames int
	Cards       []CardStat
}

// GameCards reads a played game's seats and any logged leaders and wonders.
func (r *RatingsReader) GameCards(ctx context.Context, gameID int64) (GameCards, error) {
	var out GameCards
	err := r.pool.QueryRow(ctx, `
		SELECT g.game_id, g.name, g.date,
		       (SELECT count(*) FROM seats ms WHERE ms.game_id = g.game_id),
		       g.glicko_eligible
		FROM games g
		WHERE g.game_id = $1 AND g.state = 'played'`, gameID).
		Scan(&out.GameID, &out.Name, &out.Date, &out.PlayerCount, &out.Rated)
	if errors.Is(err, pgx.ErrNoRows) {
		return GameCards{}, ErrGameNotFound
	}
	if err != nil {
		return GameCards{}, fmt.Errorf("reading game %d: %w", gameID, err)
	}
	rows, err := r.pool.Query(ctx, `
		SELECT ms.seat, p.name, ms.place, ms.culture,
		       coalesce(gsc.leaders, '{}'), coalesce(gsc.wonders, '{}')
		FROM seats ms
		JOIN players p ON p.player_id = ms.player_id
		LEFT JOIN game_seat_cards gsc ON gsc.game_id = ms.game_id AND gsc.seat = ms.seat
		WHERE ms.game_id = $1
		ORDER BY ms.seat`, gameID)
	if err != nil {
		return GameCards{}, fmt.Errorf("reading game %d seats: %w", gameID, err)
	}
	out.Seats, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (GameSeatCards, error) {
		var s GameSeatCards
		return s, row.Scan(&s.Seat, &s.Player, &s.Placement, &s.Culture, &s.Leaders, &s.Wonders)
	})
	if err != nil {
		return GameCards{}, fmt.Errorf("scanning game %d seats: %w", gameID, err)
	}
	return out, nil
}

// SaveGameCards validates and saves leaders and wonders for one or more seats of a played game.
// A non-admin must be a participant in the game; all logged seats are shared on the game.
func (s *PlayerStore) SaveGameCards(ctx context.Context, accountID, playerID int64, isAdmin bool, gameID int64, seats []SeatCardsInput) error {
	var playerCount int
	err := s.pool.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM seats ms WHERE ms.game_id = g.game_id)
		FROM games g WHERE g.game_id = $1 AND g.state = 'played'`, gameID).
		Scan(&playerCount)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrGameNotFound
	}
	if err != nil {
		return fmt.Errorf("checking game %d: %w", gameID, err)
	}
	if !isAdmin {
		if playerID == 0 {
			return ErrNotParticipant
		}
		var inGame bool
		err := s.pool.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM seats WHERE game_id = $1 AND player_id = $2)`, gameID, playerID).
			Scan(&inGame)
		if err != nil {
			return fmt.Errorf("checking game %d participation: %w", gameID, err)
		}
		if !inGame {
			return ErrNotParticipant
		}
	}

	type validated struct {
		seat    int
		leaders []string
		wonders []string
	}
	seenSeats := map[int]bool{}
	clean := make([]validated, 0, len(seats))
	for _, in := range seats {
		if in.Seat < 1 || in.Seat > playerCount {
			return fmt.Errorf("%w: seat %d is outside 1..%d", ErrBadGameCards, in.Seat, playerCount)
		}
		if seenSeats[in.Seat] {
			return fmt.Errorf("%w: duplicate seat %d", ErrBadGameCards, in.Seat)
		}
		seenSeats[in.Seat] = true
		leaders, err := ttacards.ValidateLeaders(in.Leaders)
		if err != nil {
			return fmt.Errorf("%w: seat %d: %w", ErrBadGameCards, in.Seat, err)
		}
		wonders, err := ttacards.ValidateWonders(in.Wonders)
		if err != nil {
			return fmt.Errorf("%w: seat %d: %w", ErrBadGameCards, in.Seat, err)
		}
		clean = append(clean, validated{seat: in.Seat, leaders: leaders, wonders: wonders})
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("starting game %d cards tx: %w", gameID, err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // rollback after commit is a no-op
	var actor *int64
	if accountID > 0 {
		actor = &accountID
	}
	for _, item := range clean {
		if len(item.leaders) == 0 && len(item.wonders) == 0 {
			if _, err := tx.Exec(ctx, `DELETE FROM game_seat_cards WHERE game_id = $1 AND seat = $2`, gameID, item.seat); err != nil {
				return fmt.Errorf("clearing game %d seat %d cards: %w", gameID, item.seat, err)
			}
			continue
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO game_seat_cards (game_id, seat, leaders, wonders, updated_by, updated_at)
			VALUES ($1, $2, $3, $4, $5, now())
			ON CONFLICT (game_id, seat) DO UPDATE
			SET leaders = EXCLUDED.leaders,
			    wonders = EXCLUDED.wonders,
			    updated_by = EXCLUDED.updated_by,
			    updated_at = now()`,
			gameID, item.seat, item.leaders, item.wonders, actor); err != nil {
			return fmt.Errorf("saving game %d seat %d cards: %w", gameID, item.seat, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("committing game %d cards: %w", gameID, err)
	}
	return nil
}

// CardStats aggregates appearances, wins, and tie-averaged normalized score (N - place) / (N - 1)
// across all logged game seats matching f.
func (r *RatingsReader) CardStats(ctx context.Context, f CardStatsFilter) (CardStatsResult, error) {
	where := []string{"g.state = 'played'"}
	args := []any{}
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if p := strings.TrimSpace(f.Player); p != "" {
		where = append(where, "lower(p.name) = lower("+arg(p)+")")
	}
	if f.Players >= 2 && f.Players <= 4 {
		where = append(where, "(SELECT count(*) FROM seats pc WHERE pc.game_id = g.game_id) = "+arg(f.Players))
	}
	if f.Seat >= 1 && f.Seat <= 4 {
		where = append(where, "gsc.seat = "+arg(f.Seat))
	}
	switch f.Rated {
	case "rated":
		where = append(where, "g.glicko_eligible = true")
	case "unrated":
		where = append(where, "g.glicko_eligible = false")
	}

	baseCTE := `
		WITH filtered AS (
			SELECT g.game_id,
			       ms.place,
			       (SELECT count(*) FROM seats t WHERE t.game_id = g.game_id AND t.place = ms.place) AS tied,
			       (SELECT count(*) FROM seats pc WHERE pc.game_id = g.game_id) AS player_count,
			       gsc.leaders,
			       gsc.wonders
			FROM game_seat_cards gsc
			JOIN games g ON g.game_id = gsc.game_id
			JOIN seats ms ON ms.game_id = gsc.game_id AND ms.seat = gsc.seat
			JOIN players p ON p.player_id = ms.player_id
			WHERE ` + strings.Join(where, " AND ") + `
		),
		scored AS (
			SELECT game_id,
			       place,
			       (player_count - (place + (tied - 1) / 2.0)) / (player_count - 1.0) AS norm_score,
			       leaders,
			       wonders
			FROM filtered
			WHERE player_count >= 2
		),
		cards AS (
			SELECT game_id, place, norm_score, unnest(leaders) AS card_id FROM scored
			UNION ALL
			SELECT game_id, place, norm_score, unnest(wonders) AS card_id FROM scored
		)`

	var loggedGames int
	if err := r.pool.QueryRow(ctx, baseCTE+` SELECT count(DISTINCT game_id) FROM filtered`, args...).Scan(&loggedGames); err != nil {
		return CardStatsResult{}, fmt.Errorf("counting logged games: %w", err)
	}

	rows, err := r.pool.Query(ctx, baseCTE+`
		SELECT card_id,
		       count(*) AS appearances,
		       count(*) FILTER (WHERE place = 1) AS wins,
		       avg(norm_score) AS avg_score
		FROM cards
		GROUP BY card_id`, args...)
	if err != nil {
		return CardStatsResult{}, fmt.Errorf("aggregating card stats: %w", err)
	}
	type rowAgg struct {
		appearances int
		wins        int
		avgScore    float64
	}
	aggByID := map[string]rowAgg{}
	for rows.Next() {
		var id string
		var a rowAgg
		if err := rows.Scan(&id, &a.appearances, &a.wins, &a.avgScore); err != nil {
			rows.Close()
			return CardStatsResult{}, fmt.Errorf("scanning card stat: %w", err)
		}
		aggByID[id] = a
	}
	if err := rows.Err(); err != nil {
		return CardStatsResult{}, fmt.Errorf("iterating card stats: %w", err)
	}

	out := make([]CardStat, 0)
	for _, c := range ttacards.All() {
		if f.Kind != "" && string(c.Kind) != f.Kind {
			continue
		}
		if f.Age != "" && string(c.Age) != f.Age {
			continue
		}
		a := aggByID[c.ID]
		out = append(out, CardStat{
			ID:          c.ID,
			Name:        c.Name,
			Age:         c.Age,
			Kind:        c.Kind,
			Appearances: a.appearances,
			Wins:        a.wins,
			AvgScore:    a.avgScore,
		})
	}
	slices.SortFunc(out, func(a, b CardStat) int {
		if a.Appearances != b.Appearances {
			return b.Appearances - a.Appearances
		}
		if a.AvgScore != b.AvgScore {
			if a.AvgScore > b.AvgScore {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	return CardStatsResult{LoggedGames: loggedGames, Cards: out}, nil
}
