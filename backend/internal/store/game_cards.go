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
	Players int    // 0 = all, else 2, 3, or 4 (legacy; Format takes precedence if set)
	Format  string // "", "2p", "3p", "4p", "4p_ffa", "2v2"
	Series  string // "", series slug or parent group slug
	Year    int    // 0 = all
	Seat    int    // 0 = all, else 1..4
	Rated   string // "", "all", "rated", "unrated"
	Kind    string // "", "leader", "wonder"
	Age     string // "", "A", "I", "II", "III"
}

// CardStatsSeriesOption is one competition/series with logged games for the stats dropdown.
type CardStatsSeriesOption struct {
	Slug  string
	Name  string
	Games int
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

// CardStatsResult holds the matching card statistics, logged game count, and available filter options.
type CardStatsResult struct {
	LoggedGames     int
	Cards           []CardStat
	AvailableSeries []CardStatsSeriesOption
	AvailableYears  []int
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
	const teamExpr = `(EXISTS (SELECT 1 FROM pulse_matches pm WHERE pm.mode = '2v2' AND upper(pm.cge_game_code) = upper(g.share_code)) OR lower(coalesce(se.name, '')) LIKE '%team%' OR lower(coalesce(pse.name, '')) LIKE '%team%' OR lower(coalesce(se.name, '')) LIKE '%2v2%' OR lower(coalesce(se.name, '')) LIKE '%2on2%')`
	const seriesJoins = `
		LEFT JOIN groups gr ON gr.group_id = g.group_id
		LEFT JOIN stages st ON st.stage_id = gr.stage_id
		LEFT JOIN tournaments t ON t.tournament_id = st.tournament_id
		LEFT JOIN series se ON se.series_id = t.series_id
		LEFT JOIN series pse ON pse.series_id = se.parent_id`
	const playerCountExpr = `(SELECT count(*) FROM seats pc WHERE pc.game_id = g.game_id)`

	where := []string{"g.state = 'played'"}
	args := []any{}
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if p := strings.TrimSpace(f.Player); p != "" {
		where = append(where, "lower(p.name) = lower("+arg(p)+")")
	}
	switch f.Format {
	case "2p":
		where = append(where, playerCountExpr+" = 2")
	case "3p":
		where = append(where, playerCountExpr+" = 3")
	case "4p":
		where = append(where, playerCountExpr+" = 4")
	case "4p_ffa":
		where = append(where, playerCountExpr+" = 4 AND NOT "+teamExpr)
	case "2v2":
		where = append(where, teamExpr)
	default:
		if f.Players >= 2 && f.Players <= 4 {
			where = append(where, playerCountExpr+" = "+arg(f.Players))
		}
	}
	if s := strings.TrimSpace(f.Series); s != "" {
		ph := arg(s)
		where = append(where, "(se.slug = "+ph+" OR pse.slug = "+ph+")")
	}
	if f.Year > 0 {
		where = append(where, "EXTRACT(YEAR FROM g.date)::int = "+arg(f.Year))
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
			       (SELECT count(*) FROM seats t2 WHERE t2.game_id = g.game_id AND t2.place = ms.place) AS tied,
			       ` + playerCountExpr + ` AS player_count,
			       gsc.leaders,
			       gsc.wonders
			FROM game_seat_cards gsc
			JOIN games g ON g.game_id = gsc.game_id
			JOIN seats ms ON ms.game_id = gsc.game_id AND ms.seat = gsc.seat
			JOIN players p ON p.player_id = ms.player_id` + seriesJoins + `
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

	optWhere := []string{"g.state = 'played'"}
	optArgs := []any{}
	if p := strings.TrimSpace(f.Player); p != "" {
		optArgs = append(optArgs, p)
		optWhere = append(optWhere, "lower(p.name) = lower($1)")
	}
	optJoin := `
		FROM game_seat_cards gsc
		JOIN games g ON g.game_id = gsc.game_id
		JOIN seats ms ON ms.game_id = gsc.game_id AND ms.seat = gsc.seat
		JOIN players p ON p.player_id = ms.player_id` + seriesJoins + `
		WHERE ` + strings.Join(optWhere, " AND ")

	seriesRows, err := r.pool.Query(ctx, `
		SELECT se.slug, se.name, count(DISTINCT g.game_id)::int AS games `+optJoin+` AND se.slug IS NOT NULL
		GROUP BY se.slug, se.name
		ORDER BY games DESC, se.name ASC`, optArgs...)
	if err != nil {
		return CardStatsResult{}, fmt.Errorf("loading card stats series options: %w", err)
	}
	availSeries, err := pgx.CollectRows(seriesRows, func(row pgx.CollectableRow) (CardStatsSeriesOption, error) {
		var o CardStatsSeriesOption
		return o, row.Scan(&o.Slug, &o.Name, &o.Games)
	})
	if err != nil {
		return CardStatsResult{}, fmt.Errorf("scanning card stats series options: %w", err)
	}

	yearRows, err := r.pool.Query(ctx, `
		SELECT DISTINCT EXTRACT(YEAR FROM g.date)::int AS y `+optJoin+`
		ORDER BY y DESC`, optArgs...)
	if err != nil {
		return CardStatsResult{}, fmt.Errorf("loading card stats year options: %w", err)
	}
	availYears, err := pgx.CollectRows(yearRows, pgx.RowTo[int])
	if err != nil {
		return CardStatsResult{}, fmt.Errorf("scanning card stats year options: %w", err)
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
	return CardStatsResult{
		LoggedGames:     loggedGames,
		Cards:           out,
		AvailableSeries: availSeries,
		AvailableYears:  availYears,
	}, nil
}
