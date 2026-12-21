// Shared per-seat leader and wonder logs for played games, and their aggregated statistics.
package store

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"ttacommunity/backend/internal/ratingdelta"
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
	Tier    string // "", "top_15", "top_45", "top_100", "top_250", "top_500", "top_1000", "below_1000"
	Matchup string // "", "favorite", "even", "underdog"
	Seat    int    // 0 = all, else 1..4
	Rated   string // "", "all", "rated", "unrated"
	Kind    string // "", "leader", "wonder"
	Age     string // "", "A", "I", "II", "III"
}

// CardStatsTierOption describes one escalating skill tier derived from the current published Glicko-D rankings.
type CardStatsTierOption struct {
	ID        string
	Label     string
	MinRating *float64
	MaxRating *float64
}

// CardStatsBaseline summarizes overall performance across all target seats matching the active filters.
type CardStatsBaseline struct {
	LoggedSeats int
	WinRate     float64
	AvgScore    float64
	GlickoDelta *float64
	GlickoSeats int
}

// CardStatsSeriesOption is one competition/series with logged games for the stats dropdown.
type CardStatsSeriesOption struct {
	Slug  string
	Name  string
	Games int
}

// CardStat is one leader or wonder's aggregated appearances, normalized score, and performance deltas.
type CardStat struct {
	ID                string
	Name              string
	Age               ttacards.Age
	Kind              ttacards.Kind
	Appearances       int
	Wins              int
	AvgScore          float64
	WinRateDelta      *float64
	AvgScoreDelta     *float64
	GlickoDelta       *float64
	GlickoAppearances int
}

// CardStatsResult holds the matching card statistics, baseline summary, logged game count, and available filter options.
type CardStatsResult struct {
	LoggedGames     int
	Baseline        CardStatsBaseline
	Cards           []CardStat
	AvailableSeries []CardStatsSeriesOption
	AvailableYears  []int
	AvailableTiers  []CardStatsTierOption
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

type cardStatsSeatRow struct {
	gameID   int64
	date     time.Time
	seat     int
	playerID int64
	player   string
	place    int
	hasCards bool
	leaders  []string
	wonders  []string
}

type histRatingKey struct {
	playerID    int64
	playerCount int
	monthStart  string
}

// tierDefs lists escalating rank cutoffs for the published continuous Glicko-D overall leaderboard.
var tierDefs = []struct {
	id   string
	rank int
}{
	{id: "top_15", rank: 15},
	{id: "top_45", rank: 45},
	{id: "top_100", rank: 100},
	{id: "top_250", rank: 250},
	{id: "top_500", rank: 500},
	{id: "top_1000", rank: 1000},
}

func buildTierOptions(cutoffs map[int]float64) []CardStatsTierOption {
	var opts []CardStatsTierOption
	for _, d := range tierDefs {
		if r, ok := cutoffs[d.rank]; ok {
			minR := r
			opts = append(opts, CardStatsTierOption{
				ID:        d.id,
				Label:     fmt.Sprintf("Top %d (%.0f+)", d.rank, math.Round(r)),
				MinRating: &minR,
			})
		}
	}
	if r, ok := cutoffs[1000]; ok {
		maxR := r
		opts = append(opts, CardStatsTierOption{
			ID:        "below_1000",
			Label:     fmt.Sprintf("Below Top 1000 (<%.0f)", math.Round(r)),
			MaxRating: &maxR,
		})
	}
	return opts
}

func tierMatches(tierID string, tableAvg float64, hasRating bool, opts []CardStatsTierOption) bool {
	if tierID == "" {
		return true
	}
	if !hasRating {
		return false
	}
	for _, o := range opts {
		if o.ID != tierID {
			continue
		}
		if o.MinRating != nil && tableAvg < *o.MinRating {
			return false
		}
		if o.MaxRating != nil && tableAvg >= *o.MaxRating {
			return false
		}
		return true
	}
	return false
}

func matchupMatches(matchup string, expected float64, hasExpected bool) bool {
	switch matchup {
	case "":
		return true
	case "favorite":
		return hasExpected && expected >= 0.55
	case "even":
		return hasExpected && expected >= 0.45 && expected < 0.55
	case "underdog":
		return hasExpected && expected < 0.45
	default:
		return false
	}
}

// computeCardStats aggregates Option B format-adjusted deltas and continuous Glicko-D expected score deltas.
func computeCardStats(f CardStatsFilter, seats []cardStatsSeatRow, ratings map[histRatingKey]Rated, tiers []CardStatsTierOption) (int, CardStatsBaseline, []CardStat) {
	byGame := map[int64][]cardStatsSeatRow{}
	var gameOrder []int64
	for _, s := range seats {
		if _, ok := byGame[s.gameID]; !ok {
			gameOrder = append(gameOrder, s.gameID)
		}
		byGame[s.gameID] = append(byGame[s.gameID], s)
	}

	type targetSeat struct {
		gameID      int64
		playerCount int
		isWin       float64
		normScore   float64
		hasGlicko   bool
		glickoDelta float64
		leaders     []string
		wonders     []string
	}

	playerFilter := strings.ToLower(strings.TrimSpace(f.Player))
	var targets []targetSeat
	seenGames := map[int64]bool{}

	for _, gid := range gameOrder {
		gs := byGame[gid]
		n := len(gs)
		if n < 2 {
			continue
		}
		placeCount := map[int]int{}
		for _, s := range gs {
			placeCount[s.place]++
		}
		month := gs[0].date.UTC().Format("2006-01") + "-01"
		seatRatings := make([]ratingdelta.Rating, n)
		hasTableRating := len(ratings) > 0
		ratingSum := 0.0
		if hasTableRating {
			for i, s := range gs {
				r, ok := ratings[histRatingKey{playerID: s.playerID, playerCount: n, monthStart: month}]
				if !ok {
					hasTableRating = false
					break
				}
				seatRatings[i] = ratingdelta.Rating{Rating: r.Rating, RD: r.RD}
				ratingSum += r.Rating
			}
		}
		tableAvg := 0.0
		if hasTableRating {
			tableAvg = ratingSum / float64(n)
		}
		if !tierMatches(f.Tier, tableAvg, hasTableRating, tiers) {
			continue
		}

		for i, s := range gs {
			if !s.hasCards {
				continue
			}
			if playerFilter != "" && strings.ToLower(s.player) != playerFilter {
				continue
			}
			if f.Seat >= 1 && f.Seat <= 4 && s.seat != f.Seat {
				continue
			}
			tied := placeCount[s.place]
			normScore := (float64(n) - (float64(s.place) + float64(tied-1)/2.0)) / float64(n-1)
			isWin := 0.0
			if s.place == 1 {
				isWin = 1.0
			}
			expScore := 0.0
			if hasTableRating {
				for j := 0; j < n; j++ {
					if i == j {
						continue
					}
					expScore += ratingdelta.Expected(seatRatings[i], seatRatings[j])
				}
				expScore /= float64(n - 1)
			}
			if !matchupMatches(f.Matchup, expScore, hasTableRating) {
				continue
			}
			seenGames[gid] = true
			targets = append(targets, targetSeat{
				gameID:      gid,
				playerCount: n,
				isWin:       isWin,
				normScore:   normScore,
				hasGlicko:   hasTableRating,
				glickoDelta: normScore - expScore,
				leaders:     s.leaders,
				wonders:     s.wonders,
			})
		}
	}

	var baseline CardStatsBaseline
	baseline.LoggedSeats = len(targets)
	var winSum, scoreSum, gSum float64
	fmtWinSum := map[int]float64{}
	fmtScoreSum := map[int]float64{}
	fmtCount := map[int]int{}
	for _, ts := range targets {
		winSum += ts.isWin
		scoreSum += ts.normScore
		fmtWinSum[ts.playerCount] += ts.isWin
		fmtScoreSum[ts.playerCount] += ts.normScore
		fmtCount[ts.playerCount]++
		if ts.hasGlicko {
			gSum += ts.glickoDelta
			baseline.GlickoSeats++
		}
	}
	if len(targets) > 0 {
		baseline.WinRate = winSum / float64(len(targets))
		baseline.AvgScore = scoreSum / float64(len(targets))
	}
	if baseline.GlickoSeats > 0 {
		avgG := gSum / float64(baseline.GlickoSeats)
		baseline.GlickoDelta = &avgG
	}

	baseWin := map[int]float64{}
	baseScore := map[int]float64{}
	for n, cnt := range fmtCount {
		baseWin[n] = fmtWinSum[n] / float64(cnt)
		baseScore[n] = fmtScoreSum[n] / float64(cnt)
	}

	type agg struct {
		appearances   int
		wins          int
		scoreSum      float64
		winDeltaSum   float64
		scoreDeltaSum float64
		glickoApps    int
		glickoSum     float64
	}
	aggByID := map[string]*agg{}
	addCard := func(id string, ts targetSeat) {
		a := aggByID[id]
		if a == nil {
			a = &agg{}
			aggByID[id] = a
		}
		a.appearances++
		if ts.isWin > 0 {
			a.wins++
		}
		a.scoreSum += ts.normScore
		a.winDeltaSum += ts.isWin - baseWin[ts.playerCount]
		a.scoreDeltaSum += ts.normScore - baseScore[ts.playerCount]
		if ts.hasGlicko {
			a.glickoApps++
			a.glickoSum += ts.glickoDelta
		}
	}
	for _, ts := range targets {
		for _, id := range ts.leaders {
			addCard(id, ts)
		}
		for _, id := range ts.wonders {
			addCard(id, ts)
		}
	}

	out := make([]CardStat, 0)
	for _, c := range ttacards.All() {
		if f.Kind != "" && string(c.Kind) != f.Kind {
			continue
		}
		if f.Age != "" && string(c.Age) != f.Age {
			continue
		}
		stat := CardStat{ID: c.ID, Name: c.Name, Age: c.Age, Kind: c.Kind}
		if a := aggByID[c.ID]; a != nil && a.appearances > 0 {
			stat.Appearances = a.appearances
			stat.Wins = a.wins
			stat.AvgScore = a.scoreSum / float64(a.appearances)
			wDelta := a.winDeltaSum / float64(a.appearances)
			sDelta := a.scoreDeltaSum / float64(a.appearances)
			stat.WinRateDelta = &wDelta
			stat.AvgScoreDelta = &sDelta
			if a.glickoApps > 0 {
				gDelta := a.glickoSum / float64(a.glickoApps)
				stat.GlickoDelta = &gDelta
				stat.GlickoAppearances = a.glickoApps
			}
		}
		out = append(out, stat)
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
	return len(seenGames), baseline, out
}

const (
	cardTeamExpr    = `(EXISTS (SELECT 1 FROM pulse_matches pm WHERE pm.mode = '2v2' AND upper(pm.cge_game_code) = upper(g.share_code)) OR lower(coalesce(se.name, '')) LIKE '%team%' OR lower(coalesce(pse.name, '')) LIKE '%team%' OR lower(coalesce(se.name, '')) LIKE '%2v2%' OR lower(coalesce(se.name, '')) LIKE '%2on2%')`
	cardSeriesJoins = `
		LEFT JOIN groups gr ON gr.group_id = g.group_id
		LEFT JOIN stages st ON st.stage_id = gr.stage_id
		LEFT JOIN tournaments t ON t.tournament_id = st.tournament_id
		LEFT JOIN series se ON se.series_id = t.series_id
		LEFT JOIN series pse ON pse.series_id = se.parent_id`
	cardPlayerCountExpr = `(SELECT count(*) FROM seats pc WHERE pc.game_id = g.game_id)`
)

// mainRunTiers returns the current published main run id and its Glicko-D escalating skill tiers.
func (r *RatingsReader) mainRunTiers(ctx context.Context) (int64, []CardStatsTierOption, error) {
	var mainRunID int64
	err := r.pool.QueryRow(ctx, `
		SELECT coalesce(c.run_id, 0)
		FROM rankings k
		LEFT JOIN current_run c USING (ranking_id)
		WHERE k.slug = 'community'`).Scan(&mainRunID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return 0, nil, fmt.Errorf("reading current main run for card stats: %w", err)
	}
	if mainRunID == 0 {
		return 0, nil, nil
	}
	var c15, c45, c100, c250, c500, c1000 *float64
	var totalRanked int
	err = r.pool.QueryRow(ctx, `
		SELECT min(rating) FILTER (WHERE rank <= 15),
		       min(rating) FILTER (WHERE rank <= 45),
		       min(rating) FILTER (WHERE rank <= 100),
		       min(rating) FILTER (WHERE rank <= 250),
		       min(rating) FILTER (WHERE rank <= 500),
		       min(rating) FILTER (WHERE rank <= 1000),
		       count(*)::int
		FROM player_ratings
		WHERE run_id = $1 AND model_type = 'glicko2_daneo' AND player_count = 0 AND rank IS NOT NULL`,
		mainRunID).Scan(&c15, &c45, &c100, &c250, &c500, &c1000, &totalRanked)
	if err != nil {
		return 0, nil, fmt.Errorf("reading Glicko-D tier cutoffs: %w", err)
	}
	cutoffs := map[int]float64{}
	if totalRanked >= 15 && c15 != nil {
		cutoffs[15] = *c15
	}
	if totalRanked >= 45 && c45 != nil {
		cutoffs[45] = *c45
	}
	if totalRanked >= 100 && c100 != nil {
		cutoffs[100] = *c100
	}
	if totalRanked >= 250 && c250 != nil {
		cutoffs[250] = *c250
	}
	if totalRanked >= 500 && c500 != nil {
		cutoffs[500] = *c500
	}
	if totalRanked >= 1000 && c1000 != nil {
		cutoffs[1000] = *c1000
	}
	return mainRunID, buildTierOptions(cutoffs), nil
}

// CardStats aggregates appearances, normalized score, Option B format-adjusted deltas,
// and continuous Glicko-D expected score deltas across all logged game seats matching f.
func (r *RatingsReader) CardStats(ctx context.Context, f CardStatsFilter) (CardStatsResult, error) {
	mainRunID, availTiers, err := r.mainRunTiers(ctx)
	if err != nil {
		return CardStatsResult{}, err
	}

	where := []string{"g.state = 'played'", "EXISTS (SELECT 1 FROM game_seat_cards gsc0 WHERE gsc0.game_id = g.game_id)"}
	args := []any{}
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if p := strings.TrimSpace(f.Player); p != "" {
		where = append(where, "EXISTS (SELECT 1 FROM game_seat_cards gsc2 JOIN seats ms2 ON ms2.game_id = gsc2.game_id AND ms2.seat = gsc2.seat JOIN players p2 ON p2.player_id = ms2.player_id WHERE gsc2.game_id = g.game_id AND lower(p2.name) = lower("+arg(p)+"))")
	}
	switch f.Format {
	case "2p":
		where = append(where, cardPlayerCountExpr+" = 2")
	case "3p":
		where = append(where, cardPlayerCountExpr+" = 3")
	case "4p":
		where = append(where, cardPlayerCountExpr+" = 4")
	case "4p_ffa":
		where = append(where, cardPlayerCountExpr+" = 4 AND NOT "+cardTeamExpr)
	case "2v2":
		where = append(where, cardTeamExpr)
	default:
		if f.Players >= 2 && f.Players <= 4 {
			where = append(where, cardPlayerCountExpr+" = "+arg(f.Players))
		}
	}
	if s := strings.TrimSpace(f.Series); s != "" {
		ph := arg(s)
		where = append(where, "(se.slug = "+ph+" OR pse.slug = "+ph+")")
	}
	if f.Year > 0 {
		where = append(where, "EXTRACT(YEAR FROM g.date)::int = "+arg(f.Year))
	}
	switch f.Rated {
	case "rated":
		where = append(where, "g.glicko_eligible = true")
	case "unrated":
		where = append(where, "g.glicko_eligible = false")
	}

	seatRows, err := r.pool.Query(ctx, `
		WITH matched_games AS (
			SELECT g.game_id, g.date
			FROM games g`+cardSeriesJoins+`
			WHERE `+strings.Join(where, " AND ")+`
		)
		SELECT mg.game_id, mg.date, ms.seat, ms.player_id, p.name, ms.place,
		       gsc.seat IS NOT NULL,
		       coalesce(gsc.leaders, '{}'),
		       coalesce(gsc.wonders, '{}')
		FROM matched_games mg
		JOIN seats ms ON ms.game_id = mg.game_id
		JOIN players p ON p.player_id = ms.player_id
		LEFT JOIN game_seat_cards gsc ON gsc.game_id = mg.game_id AND gsc.seat = ms.seat
		ORDER BY mg.game_id, ms.seat`, args...)
	if err != nil {
		return CardStatsResult{}, fmt.Errorf("loading seats for card stats: %w", err)
	}
	seats, err := pgx.CollectRows(seatRows, func(row pgx.CollectableRow) (cardStatsSeatRow, error) {
		var s cardStatsSeatRow
		return s, row.Scan(&s.gameID, &s.date, &s.seat, &s.playerID, &s.player, &s.place, &s.hasCards, &s.leaders, &s.wonders)
	})
	if err != nil {
		return CardStatsResult{}, fmt.Errorf("scanning seats for card stats: %w", err)
	}

	histRatings := map[histRatingKey]Rated{}
	if mainRunID > 0 && len(seats) > 0 {
		counts := map[int64]int{}
		for _, s := range seats {
			counts[s.gameID]++
		}
		seenKeys := map[histRatingKey]bool{}
		var qPlayerIDs []int64
		var qCounts []int32
		var qMonths []string
		for _, s := range seats {
			month := s.date.UTC().Format("2006-01") + "-01"
			k := histRatingKey{playerID: s.playerID, playerCount: counts[s.gameID], monthStart: month}
			if seenKeys[k] {
				continue
			}
			seenKeys[k] = true
			qPlayerIDs = append(qPlayerIDs, k.playerID)
			qCounts = append(qCounts, int32(k.playerCount))
			qMonths = append(qMonths, k.monthStart)
		}
		rRows, err := r.pool.Query(ctx, `
			SELECT u.player_id, u.player_count, to_char(u.month_start, 'YYYY-MM-DD'), h.rating, h.rd
			FROM (
				SELECT DISTINCT unnest($2::bigint[]) AS player_id,
				                unnest($3::int[]) AS player_count,
				                unnest($4::text[])::date AS month_start
			) u
			JOIN LATERAL (
				SELECT rating, rd
				FROM rating_history
				WHERE run_id = $1
				  AND model_type = 'glicko2_daneo'
				  AND player_id = u.player_id
				  AND period_date < u.month_start
				  AND player_count IN (u.player_count, 0)
				ORDER BY (player_count = u.player_count) DESC, period_date DESC
				LIMIT 1
			) h ON true`, mainRunID, qPlayerIDs, qCounts, qMonths)
		if err != nil {
			return CardStatsResult{}, fmt.Errorf("loading historical Glicko-D ratings for card stats: %w", err)
		}
		for rRows.Next() {
			var k histRatingKey
			var rt Rated
			if err := rRows.Scan(&k.playerID, &k.playerCount, &k.monthStart, &rt.Rating, &rt.RD); err != nil {
				rRows.Close()
				return CardStatsResult{}, fmt.Errorf("scanning historical Glicko-D rating: %w", err)
			}
			histRatings[k] = rt
		}
		if err := rRows.Err(); err != nil {
			return CardStatsResult{}, fmt.Errorf("iterating historical Glicko-D ratings: %w", err)
		}
	}

	loggedGames, baseline, cards := computeCardStats(f, seats, histRatings, availTiers)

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
		JOIN players p ON p.player_id = ms.player_id` + cardSeriesJoins + `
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

	return CardStatsResult{
		LoggedGames:     loggedGames,
		Baseline:        baseline,
		Cards:           cards,
		AvailableSeries: availSeries,
		AvailableYears:  availYears,
		AvailableTiers:  availTiers,
	}, nil
}
