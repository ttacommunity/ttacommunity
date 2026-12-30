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

	"ttacommunity/backend/internal/pulse"
	"ttacommunity/backend/internal/ratingdelta"
	"ttacommunity/backend/internal/ttacards"
)

const (
	// PulseSeriesSlug is the synthetic competition slug used for TTA Pulse matches in replay codes and card stats.
	PulseSeriesSlug = "pulse"
	// PulseSeriesName is the display name shown for TTA Pulse matches in competition filters.
	PulseSeriesName = "TTA Pulse"
)

type pulseCardSeat struct {
	playerID int64
	team     *int
	result   *string
	standing *int
	score    *int
}

// pulseDisplayGameName prefixes a Pulse match name with "TTA Pulse — " unless it already starts with it.
func pulseDisplayGameName(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return PulseSeriesName
	}
	if strings.HasPrefix(strings.ToLower(trimmed), "tta pulse") {
		return trimmed
	}
	return PulseSeriesName + " — " + trimmed
}

// pulseMatchSeatPlaces returns each seat's finishing place (1-based, ties share place) for a finished Pulse match.
func pulseMatchSeatPlaces(mode string, forfeitTeam *int, forfeitPlayerID *int64, seats []pulseCardSeat) []int {
	if mode != "2v2" {
		players := make([]pulse.FinishedPlayer, len(seats))
		for i, s := range seats {
			players[i] = pulse.FinishedPlayer{PlayerID: s.playerID, Standing: s.standing}
			if s.result != nil {
				players[i].Result = *s.result
			}
		}
		return pulse.Places(players, forfeitPlayerID)
	}
	var outcome pulse.TeamOutcome
	if forfeitTeam != nil {
		if *forfeitTeam == 1 {
			outcome = pulse.OutcomeTeam2Win
		} else {
			outcome = pulse.OutcomeTeam1Win
		}
	} else {
		results := make([]pulse.PlayerResult, 0, len(seats))
		for _, s := range seats {
			team := 0
			if s.team != nil {
				team = *s.team
			}
			res := ""
			if s.result != nil {
				res = *s.result
			}
			results = append(results, pulse.PlayerResult{Team: team, Result: res, Score: s.score})
		}
		outcome = pulse.Score2v2(results).Outcome
	}
	places := make([]int, len(seats))
	for i, s := range seats {
		team := 0
		if s.team != nil {
			team = *s.team
		}
		switch outcome {
		case pulse.OutcomeTeam1Win:
			if team == 1 {
				places[i] = 1
			} else {
				places[i] = 3
			}
		case pulse.OutcomeTeam2Win:
			if team == 2 {
				places[i] = 1
			} else {
				places[i] = 3
			}
		default:
			places[i] = 1
		}
	}
	return places
}

// isPulseSeriesSlug reports whether s selects the synthetic TTA Pulse competition.
func isPulseSeriesSlug(s string) bool {
	return strings.EqualFold(strings.TrimSpace(s), PulseSeriesSlug)
}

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
	Time    string // "", "all", "superblitz", "rest"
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
	CardElo           *float64
	CardEloSE         *float64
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

// CardFormatStat holds a card or combo's aggregated stats for one player count format ("2p", "3p", "4p").
type CardFormatStat struct {
	Format            string
	Appearances       int
	Wins              int
	AvgScore          float64
	WinRateDelta      *float64
	AvgScoreDelta     *float64
	GlickoDelta       *float64
	GlickoAppearances int
}

// CardGameSeat is one seat in a game where a card or combo appeared.
type CardGameSeat struct {
	Seat    int
	Player  string
	Place   int
	Culture float64
}

// CardGameHolder is the seat that held the card or combo in a game row.
type CardGameHolder struct {
	Seat        int
	Player      string
	Place       int
	Culture     float64
	NormScore   float64
	GlickoDelta *float64
}

// CardGameRow is one logged game appearance of a card or combination, newest first.
type CardGameRow struct {
	GameID      int64
	Date        time.Time
	Tournament  string
	PlayerCount int
	Rated       bool
	SuperBlitz  bool
	ReplayCode  *string
	Holder      CardGameHolder
	Seats       []CardGameSeat
}

// CardGamesPage is one page of CardGameRow results.
type CardGamesPage struct {
	Page  int
	Pages int
	Total int
	Items []CardGameRow
}

// CardDetailResult holds the detail stats, 2P/3P/4P breakdown, paginated games, and filter options for a card or combo.
type CardDetailResult struct {
	Card            ttacards.Card
	WithCards       []ttacards.Card
	LoggedGames     int
	Baseline        CardStatsBaseline
	Stats           CardStat
	ByFormat        []CardFormatStat
	Games           CardGamesPage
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
	gameID       int64
	gameName     string
	date         time.Time
	replayCode   *string
	rated        bool
	superBlitz   bool
	seat         int
	startingSeat int
	playerID     int64
	player       string
	place        int
	culture      float64
	hasCards     bool
	leaders      []string
	wonders      []string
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

type cardTargetSeat struct {
	gameID      int64
	gameName    string
	date        time.Time
	replayCode  *string
	rated       bool
	superBlitz  bool
	playerCount int
	seat        int
	player      string
	place       int
	culture     float64
	isWin       float64
	normScore   float64
	hasGlicko   bool
	glickoDelta float64
	leaders     []string
	wonders     []string
	gameMaxAge  int
	allSeats    []cardStatsSeatRow
}

func prepareCardTargets(f CardStatsFilter, seats []cardStatsSeatRow, ratings map[histRatingKey]Rated, tiers []CardStatsTierOption) (int, CardStatsBaseline, map[int]float64, map[int]float64, []cardTargetSeat) {
	byGame := map[int64][]cardStatsSeatRow{}
	var gameOrder []int64
	for _, s := range seats {
		if _, ok := byGame[s.gameID]; !ok {
			gameOrder = append(gameOrder, s.gameID)
		}
		byGame[s.gameID] = append(byGame[s.gameID], s)
	}

	playerFilter := strings.ToLower(strings.TrimSpace(f.Player))
	var targets []cardTargetSeat
	seenGames := map[int64]bool{}

	for _, gid := range gameOrder {
		gs := byGame[gid]
		n := len(gs)
		if n < 2 {
			continue
		}
		placeCount := map[int]int{}
		gameMaxAge := 0
		for _, s := range gs {
			placeCount[s.place]++
			for _, id := range s.leaders {
				if c, ok := ttacards.Lookup(id); ok {
					gameMaxAge = max(gameMaxAge, ttacards.AgeRank(c.Age))
				}
			}
			for _, id := range s.wonders {
				if c, ok := ttacards.Lookup(id); ok {
					gameMaxAge = max(gameMaxAge, ttacards.AgeRank(c.Age))
				}
			}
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
			if f.Seat >= 1 && f.Seat <= 4 && s.startingSeat != f.Seat {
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
			targets = append(targets, cardTargetSeat{
				gameID:      gid,
				gameName:    s.gameName,
				date:        s.date,
				replayCode:  s.replayCode,
				rated:       s.rated,
				superBlitz:  s.superBlitz,
				playerCount: n,
				seat:        s.seat,
				player:      s.player,
				place:       s.place,
				culture:     s.culture,
				isWin:       isWin,
				normScore:   normScore,
				hasGlicko:   hasTableRating,
				glickoDelta: normScore - expScore,
				leaders:     s.leaders,
				wonders:     s.wonders,
				gameMaxAge:  gameMaxAge,
				allSeats:    gs,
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
	return len(seenGames), baseline, baseWin, baseScore, targets
}

// computeCardStats aggregates Option B format-adjusted deltas and continuous Glicko-D expected score deltas.
func computeCardStats(f CardStatsFilter, seats []cardStatsSeatRow, ratings map[histRatingKey]Rated, tiers []CardStatsTierOption) (int, CardStatsBaseline, []CardStat) {
	loggedGames, baseline, baseWin, baseScore, targets := prepareCardTargets(f, seats, ratings, tiers)
	cardElo := computeCardElo(f, seats, ratings, tiers)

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
	addCard := func(id string, ts cardTargetSeat) {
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
	skipped := ttacards.SkippedCards()
	for _, ts := range targets {
		for _, id := range ts.leaders {
			addCard(id, ts)
		}
		for _, id := range ts.wonders {
			addCard(id, ts)
		}
		for _, sc := range skipped {
			if seatMatchesStatCard(ts, sc) {
				addCard(sc.ID, ts)
			}
		}
	}

	out := make([]CardStat, 0)
	statCards := slices.Concat(ttacards.All(), skipped)
	for _, c := range statCards {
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
				if est, ok := cardElo[c.ID]; ok {
					elo := est.Elo
					se := est.SE
					stat.CardElo = &elo
					stat.CardEloSE = &se
				}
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
	return loggedGames, baseline, out
}

func seatMatchesStatCard(ts cardTargetSeat, card ttacards.Card) bool {
	if !ttacards.IsSkipped(card.ID) {
		return slices.Contains(ts.leaders, card.ID) || slices.Contains(ts.wonders, card.ID)
	}
	// Only count Age I-III as skipped when at least one player in the game logged a card of that age or later.
	if ts.gameMaxAge < ttacards.AgeRank(card.Age) {
		return false
	}
	cards := ts.leaders
	if card.Kind == ttacards.KindWonder {
		cards = ts.wonders
	}
	for _, id := range cards {
		if c, ok := ttacards.Lookup(id); ok && c.Age == card.Age {
			return false
		}
	}
	return true
}

// computeCardDetail computes stats, 2P/3P/4P breakdown, and paginated newest-first games for one card or combo.
func computeCardDetail(card ttacards.Card, withCards []ttacards.Card, f CardStatsFilter, seats []cardStatsSeatRow, ratings map[histRatingKey]Rated, tiers []CardStatsTierOption, page int) CardDetailResult {
	loggedGames, baseline, baseWin, baseScore, targets := prepareCardTargets(f, seats, ratings, tiers)

	var matched []cardTargetSeat
	for _, ts := range targets {
		if !seatMatchesStatCard(ts, card) {
			continue
		}
		ok := true
		for _, wc := range withCards {
			if !seatMatchesStatCard(ts, wc) {
				ok = false
				break
			}
		}
		if ok {
			matched = append(matched, ts)
		}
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
	var total agg
	byFmt := map[int]*agg{2: {}, 3: {}, 4: {}}
	for _, ts := range matched {
		add := func(a *agg) {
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
		add(&total)
		if fa := byFmt[ts.playerCount]; fa != nil {
			add(fa)
		}
	}

	stat := CardStat{ID: card.ID, Name: card.Name, Age: card.Age, Kind: card.Kind}
	if total.appearances > 0 {
		stat.Appearances = total.appearances
		stat.Wins = total.wins
		stat.AvgScore = total.scoreSum / float64(total.appearances)
		wd := total.winDeltaSum / float64(total.appearances)
		sd := total.scoreDeltaSum / float64(total.appearances)
		stat.WinRateDelta = &wd
		stat.AvgScoreDelta = &sd
		if total.glickoApps > 0 {
			gd := total.glickoSum / float64(total.glickoApps)
			stat.GlickoDelta = &gd
			stat.GlickoAppearances = total.glickoApps
			if len(withCards) == 0 {
				if cardElo := computeCardElo(f, seats, ratings, tiers); cardElo != nil {
					if est, ok := cardElo[card.ID]; ok {
						elo := est.Elo
						se := est.SE
						stat.CardElo = &elo
						stat.CardEloSE = &se
					}
				}
			}
		}
	}

	formats := make([]CardFormatStat, 0, 3)
	for _, pc := range []int{2, 3, 4} {
		fa := byFmt[pc]
		fs := CardFormatStat{Format: fmt.Sprintf("%dp", pc)}
		if fa.appearances > 0 {
			fs.Appearances = fa.appearances
			fs.Wins = fa.wins
			fs.AvgScore = fa.scoreSum / float64(fa.appearances)
			wd := fa.winDeltaSum / float64(fa.appearances)
			sd := fa.scoreDeltaSum / float64(fa.appearances)
			fs.WinRateDelta = &wd
			fs.AvgScoreDelta = &sd
			if fa.glickoApps > 0 {
				gd := fa.glickoSum / float64(fa.glickoApps)
				fs.GlickoDelta = &gd
				fs.GlickoAppearances = fa.glickoApps
			}
		}
		formats = append(formats, fs)
	}

	slices.SortFunc(matched, func(a, b cardTargetSeat) int {
		if !a.date.Equal(b.date) {
			if a.date.After(b.date) {
				return -1
			}
			return 1
		}
		if a.gameID != b.gameID {
			if a.gameID > b.gameID {
				return -1
			}
			return 1
		}
		return a.seat - b.seat
	})

	curPage, totalPages := pageOfSize(len(matched), page, gamesPerPage)
	start := (curPage - 1) * gamesPerPage
	end := min(len(matched), start+gamesPerPage)
	items := make([]CardGameRow, 0, max(0, end-start))
	for _, ts := range matched[start:end] {
		var gd *float64
		if ts.hasGlicko {
			v := ts.glickoDelta
			gd = &v
		}
		rowSeats := make([]CardGameSeat, len(ts.allSeats))
		for i, rs := range ts.allSeats {
			rowSeats[i] = CardGameSeat{Seat: rs.seat, Player: rs.player, Place: rs.place, Culture: rs.culture}
		}
		items = append(items, CardGameRow{
			GameID:      ts.gameID,
			Date:        ts.date,
			Tournament:  ts.gameName,
			PlayerCount: ts.playerCount,
			Rated:       ts.rated,
			SuperBlitz:  ts.superBlitz,
			ReplayCode:  ts.replayCode,
			Holder: CardGameHolder{
				Seat:        ts.seat,
				Player:      ts.player,
				Place:       ts.place,
				Culture:     ts.culture,
				NormScore:   ts.normScore,
				GlickoDelta: gd,
			},
			Seats: rowSeats,
		})
	}

	wcOut := slices.Clone(withCards)
	if wcOut == nil {
		wcOut = []ttacards.Card{}
	}
	return CardDetailResult{
		Card:        card,
		WithCards:   wcOut,
		LoggedGames: loggedGames,
		Baseline:    baseline,
		Stats:       stat,
		ByFormat:    formats,
		Games: CardGamesPage{
			Page:  curPage,
			Pages: totalPages,
			Total: len(matched),
			Items: items,
		},
	}
}

const (
	cardTeamExpr       = `(EXISTS (SELECT 1 FROM pulse_matches pm WHERE pm.mode = '2v2' AND upper(pm.cge_game_code) = upper(g.share_code)) OR lower(coalesce(se.name, '')) LIKE '%team%' OR lower(coalesce(pse.name, '')) LIKE '%team%' OR lower(coalesce(se.name, '')) LIKE '%2v2%' OR lower(coalesce(se.name, '')) LIKE '%2on2%')`
	cardSuperBlitzExpr = `(EXISTS (SELECT 1 FROM ranking_series rs JOIN rankings rk USING (ranking_id) WHERE rs.series_id = t.series_id AND rk.slug = 'superblitz') OR EXISTS (SELECT 1 FROM pulse_matches pm JOIN pulse_seasons ps USING (season_id) WHERE upper(pm.cge_game_code) = upper(g.share_code) AND ps.speed = 'superBlitz'))`
	cardSeriesJoins    = `
		LEFT JOIN groups gr ON gr.group_id = g.group_id
		LEFT JOIN stages st ON st.stage_id = gr.stage_id
		LEFT JOIN tournaments t ON t.tournament_id = st.tournament_id
		LEFT JOIN series se ON se.series_id = t.series_id
		LEFT JOIN series pse ON pse.series_id = se.parent_id`
	cardPlayerCountExpr = `(SELECT count(*) FROM seats pc WHERE pc.game_id = g.game_id)`
)

// rankingSlugCandidates picks the ranking run fallback order matching the active time setting.
func rankingSlugCandidates(timeFilter string) []string {
	switch timeFilter {
	case "superblitz":
		return []string{"superblitz", "community_superblitz", "community"}
	case "rest":
		return []string{"community"}
	default:
		return []string{"community_superblitz", "community"}
	}
}

// rankingRunTiers returns the published run id and Glicko-D escalating skill tiers for timeFilter.
func (r *RatingsReader) rankingRunTiers(ctx context.Context, timeFilter string) (int64, []CardStatsTierOption, error) {
	candidates := rankingSlugCandidates(timeFilter)
	rows, err := r.pool.Query(ctx, `
		SELECT k.slug, c.run_id
		FROM rankings k
		JOIN current_run c USING (ranking_id)
		WHERE k.slug = ANY($1)`, candidates)
	if err != nil {
		return 0, nil, fmt.Errorf("reading current run for card stats: %w", err)
	}
	found := map[string]int64{}
	for rows.Next() {
		var slug string
		var id int64
		if err := rows.Scan(&slug, &id); err != nil {
			rows.Close()
			return 0, nil, fmt.Errorf("scanning current run for card stats: %w", err)
		}
		found[slug] = id
	}
	if err := rows.Err(); err != nil {
		return 0, nil, fmt.Errorf("iterating current runs for card stats: %w", err)
	}
	var runID int64
	for _, slug := range candidates {
		if id := found[slug]; id > 0 {
			runID = id
			break
		}
	}
	if runID == 0 {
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
		runID).Scan(&c15, &c45, &c100, &c250, &c500, &c1000, &totalRanked)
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
	return runID, buildTierOptions(cutoffs), nil
}

type loadedCardStatsData struct {
	seats           []cardStatsSeatRow
	histRatings     map[histRatingKey]Rated
	availableTiers  []CardStatsTierOption
	availableSeries []CardStatsSeriesOption
	availableYears  []int
}

func (r *RatingsReader) loadCardStatsData(ctx context.Context, f CardStatsFilter) (loadedCardStatsData, error) {
	runID, availTiers, err := r.rankingRunTiers(ctx, f.Time)
	if err != nil {
		return loadedCardStatsData{}, err
	}

	var seats []cardStatsSeatRow
	seriesTrim := strings.TrimSpace(f.Series)
	if !isPulseSeriesSlug(seriesTrim) {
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
		switch f.Time {
		case "superblitz":
			where = append(where, cardSuperBlitzExpr)
		case "rest":
			where = append(where, "NOT "+cardSuperBlitzExpr)
		}
		if seriesTrim != "" {
			ph := arg(seriesTrim)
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
				SELECT g.game_id, g.name, g.date, g.share_code, g.glicko_eligible,
				       `+cardSuperBlitzExpr+` AS is_sb
				FROM games g`+cardSeriesJoins+`
				WHERE `+strings.Join(where, " AND ")+`
			)
			SELECT mg.game_id, mg.name, mg.date, mg.share_code, mg.glicko_eligible, mg.is_sb,
			       coalesce(ms.starting_position + 1, ms.seat), coalesce(ms.starting_position + 1, 0),
			       ms.player_id, p.name, ms.place, ms.culture,
			       gsc.seat IS NOT NULL,
			       coalesce(gsc.leaders, '{}'),
			       coalesce(gsc.wonders, '{}')
			FROM matched_games mg
			JOIN seats ms ON ms.game_id = mg.game_id
			JOIN players p ON p.player_id = ms.player_id
			LEFT JOIN game_seat_cards gsc ON gsc.game_id = mg.game_id AND gsc.seat = ms.seat
			ORDER BY mg.game_id, coalesce(ms.starting_position, ms.seat - 1), ms.seat`, args...)
		if err != nil {
			return loadedCardStatsData{}, fmt.Errorf("loading seats for card stats: %w", err)
		}
		seats, err = pgx.CollectRows(seatRows, func(row pgx.CollectableRow) (cardStatsSeatRow, error) {
			var s cardStatsSeatRow
			return s, row.Scan(&s.gameID, &s.gameName, &s.date, &s.replayCode, &s.rated, &s.superBlitz,
				&s.seat, &s.startingSeat, &s.playerID, &s.player, &s.place, &s.culture, &s.hasCards, &s.leaders, &s.wonders)
		})
		if err != nil {
			return loadedCardStatsData{}, fmt.Errorf("scanning seats for card stats: %w", err)
		}
	}

	if (seriesTrim == "" || isPulseSeriesSlug(seriesTrim)) && f.Rated != "unrated" {
		pulseSeats, err := r.loadPulseCardStatsSeats(ctx, f)
		if err != nil {
			return loadedCardStatsData{}, err
		}
		seats = append(seats, pulseSeats...)
	}

	histRatings := map[histRatingKey]Rated{}
	if runID > 0 && len(seats) > 0 {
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
			) h ON true`, runID, qPlayerIDs, qCounts, qMonths)
		if err != nil {
			return loadedCardStatsData{}, fmt.Errorf("loading historical Glicko-D ratings for card stats: %w", err)
		}
		for rRows.Next() {
			var k histRatingKey
			var rt Rated
			if err := rRows.Scan(&k.playerID, &k.playerCount, &k.monthStart, &rt.Rating, &rt.RD); err != nil {
				rRows.Close()
				return loadedCardStatsData{}, fmt.Errorf("scanning historical Glicko-D rating: %w", err)
			}
			histRatings[k] = rt
		}
		if err := rRows.Err(); err != nil {
			return loadedCardStatsData{}, fmt.Errorf("iterating historical Glicko-D ratings: %w", err)
		}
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
		JOIN players p ON p.player_id = ms.player_id` + cardSeriesJoins + `
		WHERE ` + strings.Join(optWhere, " AND ")

	seriesRows, err := r.pool.Query(ctx, `
		SELECT se.slug, se.name, count(DISTINCT g.game_id)::int AS games `+optJoin+` AND se.slug IS NOT NULL
		GROUP BY se.slug, se.name
		ORDER BY games DESC, se.name ASC`, optArgs...)
	if err != nil {
		return loadedCardStatsData{}, fmt.Errorf("loading card stats series options: %w", err)
	}
	availSeries, err := pgx.CollectRows(seriesRows, func(row pgx.CollectableRow) (CardStatsSeriesOption, error) {
		var o CardStatsSeriesOption
		return o, row.Scan(&o.Slug, &o.Name, &o.Games)
	})
	if err != nil {
		return loadedCardStatsData{}, fmt.Errorf("scanning card stats series options: %w", err)
	}

	yearRows, err := r.pool.Query(ctx, `
		SELECT DISTINCT EXTRACT(YEAR FROM g.date)::int AS y `+optJoin+`
		ORDER BY y DESC`, optArgs...)
	if err != nil {
		return loadedCardStatsData{}, fmt.Errorf("loading card stats year options: %w", err)
	}
	availYears, err := pgx.CollectRows(yearRows, pgx.RowTo[int])
	if err != nil {
		return loadedCardStatsData{}, fmt.Errorf("scanning card stats year options: %w", err)
	}

	pulseWhere := []string{
		"pm.state = 'finished'",
		"NOT EXISTS (SELECT 1 FROM games gx WHERE gx.state = 'played' AND pm.cge_game_code IS NOT NULL AND upper(gx.share_code) = upper(pm.cge_game_code))",
	}
	pulseOptArgs := []any{}
	if p := strings.TrimSpace(f.Player); p != "" {
		pulseOptArgs = append(pulseOptArgs, p)
		pulseWhere = append(pulseWhere, "lower(p.name) = lower($1)")
	}
	pulseOptJoin := `
		FROM pulse_match_seat_cards psc
		JOIN pulse_matches pm ON pm.match_id = psc.match_id
		JOIN pulse_match_players pmp ON pmp.match_id = psc.match_id AND pmp.seat = psc.seat
		JOIN players p ON p.player_id = pmp.player_id
		WHERE ` + strings.Join(pulseWhere, " AND ")

	var pulseCount int
	if err := r.pool.QueryRow(ctx, `SELECT count(DISTINCT pm.match_id)::int `+pulseOptJoin, pulseOptArgs...).Scan(&pulseCount); err != nil {
		return loadedCardStatsData{}, fmt.Errorf("loading pulse card stats series option: %w", err)
	}
	if pulseCount > 0 {
		availSeries = append(availSeries, CardStatsSeriesOption{Slug: PulseSeriesSlug, Name: PulseSeriesName, Games: pulseCount})
		slices.SortFunc(availSeries, func(a, b CardStatsSeriesOption) int {
			if a.Games != b.Games {
				return b.Games - a.Games
			}
			return strings.Compare(a.Name, b.Name)
		})
	}

	pulseYearRows, err := r.pool.Query(ctx, `
		SELECT DISTINCT EXTRACT(YEAR FROM coalesce(pm.finished_at, pm.started_at, pm.created_at)::date)::int AS y `+pulseOptJoin, pulseOptArgs...)
	if err != nil {
		return loadedCardStatsData{}, fmt.Errorf("loading pulse card stats year options: %w", err)
	}
	pulseYears, err := pgx.CollectRows(pulseYearRows, pgx.RowTo[int])
	if err != nil {
		return loadedCardStatsData{}, fmt.Errorf("scanning pulse card stats year options: %w", err)
	}
	if len(pulseYears) > 0 {
		availYears = mergeYearsDesc(availYears, pulseYears)
	}

	return loadedCardStatsData{
		seats:           seats,
		histRatings:     histRatings,
		availableTiers:  availTiers,
		availableSeries: availSeries,
		availableYears:  availYears,
	}, nil
}

func mergeYearsDesc(a, b []int) []int {
	seen := make(map[int]bool, len(a)+len(b))
	out := make([]int, 0, len(a)+len(b))
	for _, y := range a {
		if !seen[y] {
			seen[y] = true
			out = append(out, y)
		}
	}
	for _, y := range b {
		if !seen[y] {
			seen[y] = true
			out = append(out, y)
		}
	}
	slices.SortFunc(out, func(x, y int) int { return y - x })
	return out
}

func (r *RatingsReader) loadPulseCardStatsSeats(ctx context.Context, f CardStatsFilter) ([]cardStatsSeatRow, error) {
	const countExpr = `(SELECT count(*) FROM pulse_match_players pc WHERE pc.match_id = pm.match_id)`
	where := []string{
		"pm.state = 'finished'",
		"EXISTS (SELECT 1 FROM pulse_match_seat_cards psc0 WHERE psc0.match_id = pm.match_id)",
		"NOT EXISTS (SELECT 1 FROM games gx WHERE gx.state = 'played' AND pm.cge_game_code IS NOT NULL AND upper(gx.share_code) = upper(pm.cge_game_code))",
	}
	args := []any{}
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if p := strings.TrimSpace(f.Player); p != "" {
		where = append(where, "EXISTS (SELECT 1 FROM pulse_match_seat_cards psc2 JOIN pulse_match_players pmp2 ON pmp2.match_id = psc2.match_id AND pmp2.seat = psc2.seat JOIN players p2 ON p2.player_id = pmp2.player_id WHERE psc2.match_id = pm.match_id AND lower(p2.name) = lower("+arg(p)+"))")
	}
	switch f.Format {
	case "2p":
		where = append(where, countExpr+" = 2")
	case "3p":
		where = append(where, countExpr+" = 3")
	case "4p":
		where = append(where, countExpr+" = 4")
	case "4p_ffa":
		where = append(where, countExpr+" = 4 AND pm.mode <> '2v2'")
	case "2v2":
		where = append(where, "pm.mode = '2v2'")
	default:
		if f.Players >= 2 && f.Players <= 4 {
			where = append(where, countExpr+" = "+arg(f.Players))
		}
	}
	switch f.Time {
	case "superblitz":
		where = append(where, "ps.speed = 'superBlitz'")
	case "rest":
		where = append(where, "ps.speed <> 'superBlitz'")
	}
	if f.Year > 0 {
		where = append(where, "EXTRACT(YEAR FROM coalesce(pm.finished_at, pm.started_at, pm.created_at)::date)::int = "+arg(f.Year))
	}

	rows, err := r.pool.Query(ctx, `
		WITH matched_pulse AS (
			SELECT pm.match_id, pm.game_name,
			       coalesce(pm.finished_at, pm.started_at, pm.created_at)::date AS match_date,
			       pm.cge_game_code,
			       (ps.speed = 'superBlitz') AS is_sb,
			       pm.mode,
			       pm.ruling_forfeit_team,
			       pm.ruling_forfeit_player_id
			FROM pulse_matches pm
			JOIN pulse_seasons ps USING (season_id)
			WHERE `+strings.Join(where, " AND ")+`
		)
		SELECT mp.match_id, mp.game_name, mp.match_date, mp.cge_game_code, mp.is_sb,
		       mp.mode, mp.ruling_forfeit_team, mp.ruling_forfeit_player_id,
		       pmp.seat, pmp.player_id, p.name, pmp.team, pmp.result, pmp.standing, pmp.score,
		       psc.seat IS NOT NULL,
		       coalesce(psc.leaders, '{}'),
		       coalesce(psc.wonders, '{}')
		FROM matched_pulse mp
		JOIN pulse_match_players pmp ON pmp.match_id = mp.match_id
		JOIN players p ON p.player_id = pmp.player_id
		LEFT JOIN pulse_match_seat_cards psc ON psc.match_id = mp.match_id AND psc.seat = pmp.seat
		ORDER BY mp.match_id, pmp.seat`, args...)
	if err != nil {
		return nil, fmt.Errorf("loading Pulse seats for card stats: %w", err)
	}
	defer rows.Close()

	type pulseGroup struct {
		mode            string
		forfeitTeam     *int
		forfeitPlayerID *int64
		rows            []cardStatsSeatRow
		meta            []pulseCardSeat
	}
	var order []int64
	groups := map[int64]*pulseGroup{}
	for rows.Next() {
		var matchID int64
		var rawName, mode string
		var matchDate time.Time
		var code *string
		var isSB, hasCards bool
		var forfeitTeam *int
		var forfeitPlayerID *int64
		var seat int
		var playerID int64
		var player string
		var team, standing, score *int
		var result *string
		var leaders, wonders []string
		if err := rows.Scan(
			&matchID, &rawName, &matchDate, &code, &isSB,
			&mode, &forfeitTeam, &forfeitPlayerID,
			&seat, &playerID, &player, &team, &result, &standing, &score,
			&hasCards, &leaders, &wonders,
		); err != nil {
			return nil, fmt.Errorf("scanning Pulse seat for card stats: %w", err)
		}
		g := groups[matchID]
		if g == nil {
			g = &pulseGroup{mode: mode, forfeitTeam: forfeitTeam, forfeitPlayerID: forfeitPlayerID}
			groups[matchID] = g
			order = append(order, matchID)
		}
		culture := 0.0
		if score != nil {
			culture = float64(*score)
		}
		// Negative gameID guarantees Pulse match IDs never collide with games.game_id.
		g.rows = append(g.rows, cardStatsSeatRow{
			gameID:       -matchID,
			gameName:     pulseDisplayGameName(rawName),
			date:         matchDate,
			replayCode:   code,
			rated:        true,
			superBlitz:   isSB,
			seat:         seat,
			startingSeat: seat,
			playerID:     playerID,
			player:       player,
			culture:      culture,
			hasCards:     hasCards,
			leaders:      leaders,
			wonders:      wonders,
		})
		g.meta = append(g.meta, pulseCardSeat{
			playerID: playerID,
			team:     team,
			result:   result,
			standing: standing,
			score:    score,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating Pulse seats for card stats: %w", err)
	}

	var out []cardStatsSeatRow
	for _, mid := range order {
		g := groups[mid]
		places := pulseMatchSeatPlaces(g.mode, g.forfeitTeam, g.forfeitPlayerID, g.meta)
		for i := range g.rows {
			g.rows[i].place = places[i]
		}
		out = append(out, g.rows...)
	}
	return out, nil
}

// CardStats aggregates appearances, normalized score, Option B format-adjusted deltas,
// and continuous Glicko-D expected score deltas across all logged game seats matching f.
func (r *RatingsReader) CardStats(ctx context.Context, f CardStatsFilter) (CardStatsResult, error) {
	data, err := r.loadCardStatsData(ctx, f)
	if err != nil {
		return CardStatsResult{}, err
	}
	loggedGames, baseline, cards := computeCardStats(f, data.seats, data.histRatings, data.availableTiers)
	return CardStatsResult{
		LoggedGames:     loggedGames,
		Baseline:        baseline,
		Cards:           cards,
		AvailableSeries: data.availableSeries,
		AvailableYears:  data.availableYears,
		AvailableTiers:  data.availableTiers,
	}, nil
}

// CardDetail returns aggregated stats, 2P/3P/4P breakdown, and paginated games for a single card or combo.
func (r *RatingsReader) CardDetail(ctx context.Context, cardID string, withIDs []string, f CardStatsFilter, page int) (CardDetailResult, error) {
	card, ok := ttacards.LookupStatCard(cardID)
	if !ok {
		return CardDetailResult{}, fmt.Errorf("%w: unknown card %q", ErrBadGameCards, cardID)
	}
	withCards := make([]ttacards.Card, 0, len(withIDs))
	seen := map[string]bool{card.ID: true}
	for _, id := range withIDs {
		if id == "" || seen[id] {
			continue
		}
		wc, ok := ttacards.LookupStatCard(id)
		if !ok {
			return CardDetailResult{}, fmt.Errorf("%w: unknown card %q", ErrBadGameCards, id)
		}
		seen[wc.ID] = true
		withCards = append(withCards, wc)
	}
	data, err := r.loadCardStatsData(ctx, f)
	if err != nil {
		return CardDetailResult{}, err
	}
	res := computeCardDetail(card, withCards, f, data.seats, data.histRatings, data.availableTiers, page)
	res.AvailableSeries = data.availableSeries
	res.AvailableYears = data.availableYears
	res.AvailableTiers = data.availableTiers
	return res, nil
}
