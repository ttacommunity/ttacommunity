// Filtered replay share-code previews and export lists for tta-replay-capture.
package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const replayCodeSampleLimit = 25

// ReplayCodesFilter narrows played games that carry a non-empty replay share code.
type ReplayCodesFilter struct {
	CardsLogged string // "", "unlogged", "all", "logged"
	Format      string // "", "2p", "3p", "4p", "4p_ffa", "2v2"
	Series      string // "", series slug or parent group slug
	Year        int    // 0 = all
	From        *time.Time
	To          *time.Time
	Rated       string // "", "all", "rated", "unrated"
	Tier        string // "", "top_15", "top_45", "top_100", "top_250", "top_500", "top_1000", "below_1000"
	Player      string // "", exact case-insensitive TTA username
	Order       string // "", "newest", "oldest"
	Limit       int    // 0 = all matching
}

// ReplayCodeSample is one matching game shown in the admin preview table.
type ReplayCodeSample struct {
	ShareCode   string
	Date        time.Time
	GameName    string
	PlayerCount int
	Rated       bool
	CardsLogged bool
	SeriesName  *string
}

// ReplayCodesPreview summarizes matching replay codes, a sample, and available dropdown options.
type ReplayCodesPreview struct {
	TotalMatching   int
	ReturnedCount   int
	Sample          []ReplayCodeSample
	AvailableSeries []CardStatsSeriesOption
	AvailableYears  []int
	AvailableTiers  []CardStatsTierOption
}

// buildReplayCodesWhere builds the WHERE clause and bound arguments for replay code queries.
// The second return value is false when the requested tier cannot match any game.
func buildReplayCodesWhere(f ReplayCodesFilter, mainRunID int64, tiers []CardStatsTierOption) (string, []any, bool) {
	where := []string{
		"g.state = 'played'",
		"g.share_code IS NOT NULL",
		"btrim(g.share_code) <> ''",
	}
	args := []any{}
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}

	switch f.CardsLogged {
	case "", "unlogged":
		where = append(where, "NOT EXISTS (SELECT 1 FROM game_seat_cards gsc WHERE gsc.game_id = g.game_id)")
	case "logged":
		where = append(where, "EXISTS (SELECT 1 FROM game_seat_cards gsc WHERE gsc.game_id = g.game_id)")
	case "all":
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
	}

	if s := strings.TrimSpace(f.Series); s != "" {
		ph := arg(s)
		where = append(where, "(se.slug = "+ph+" OR pse.slug = "+ph+")")
	}
	if f.Year > 0 {
		where = append(where, "EXTRACT(YEAR FROM g.date)::int = "+arg(f.Year))
	}
	if f.From != nil {
		where = append(where, "g.date >= "+arg(f.From.Format(time.DateOnly))+"::date")
	}
	if f.To != nil {
		where = append(where, "g.date <= "+arg(f.To.Format(time.DateOnly))+"::date")
	}
	switch f.Rated {
	case "rated":
		where = append(where, "g.glicko_eligible = true")
	case "unrated":
		where = append(where, "g.glicko_eligible = false")
	}
	if p := strings.TrimSpace(f.Player); p != "" {
		ph := arg(p)
		where = append(where, "EXISTS (SELECT 1 FROM seats ms JOIN players p ON p.player_id = ms.player_id WHERE ms.game_id = g.game_id AND lower(p.name) = lower("+ph+"))")
	}

	if f.Tier != "" {
		if mainRunID == 0 {
			return "", nil, false
		}
		var opt *CardStatsTierOption
		for i := range tiers {
			if tiers[i].ID == f.Tier {
				opt = &tiers[i]
				break
			}
		}
		if opt == nil {
			return "", nil, false
		}
		runPh := arg(mainRunID)
		conds := []string{
			"count(pr.player_id) = count(ms.player_id)",
			"count(ms.player_id) > 0",
		}
		if opt.MinRating != nil {
			conds = append(conds, "avg(pr.rating) >= "+arg(*opt.MinRating))
		}
		if opt.MaxRating != nil {
			conds = append(conds, "avg(pr.rating) < "+arg(*opt.MaxRating))
		}
		where = append(where, `EXISTS (
			SELECT 1
			FROM seats ms
			LEFT JOIN player_ratings pr
			       ON pr.run_id = `+runPh+`
			      AND pr.model_type = 'glicko2_daneo'
			      AND pr.player_count = 0
			      AND pr.player_id = ms.player_id
			WHERE ms.game_id = g.game_id
			HAVING `+strings.Join(conds, " AND ")+`)`)
	}

	return strings.Join(where, " AND "), args, true
}

func replayCodesOrder(order string) string {
	if order == "oldest" {
		return "g.date ASC, g.game_id ASC"
	}
	return "g.date DESC, g.game_id DESC"
}

// AdminReplayCodesPreview returns the count, first 25 sample rows, and filter options for replay codes.
func (r *RatingsReader) AdminReplayCodesPreview(ctx context.Context, f ReplayCodesFilter) (ReplayCodesPreview, error) {
	mainRunID, availTiers, err := r.mainRunTiers(ctx)
	if err != nil {
		return ReplayCodesPreview{}, err
	}
	if availTiers == nil {
		availTiers = []CardStatsTierOption{}
	}

	seriesRows, err := r.pool.Query(ctx, `
		SELECT se.slug, se.name, count(*)::int AS games
		FROM games g`+cardSeriesJoins+`
		WHERE g.state = 'played'
		  AND g.share_code IS NOT NULL
		  AND btrim(g.share_code) <> ''
		  AND se.slug IS NOT NULL
		GROUP BY se.slug, se.name
		ORDER BY games DESC, se.name ASC`)
	if err != nil {
		return ReplayCodesPreview{}, fmt.Errorf("loading replay code series options: %w", err)
	}
	availSeries, err := pgx.CollectRows(seriesRows, func(row pgx.CollectableRow) (CardStatsSeriesOption, error) {
		var o CardStatsSeriesOption
		return o, row.Scan(&o.Slug, &o.Name, &o.Games)
	})
	if err != nil {
		return ReplayCodesPreview{}, fmt.Errorf("scanning replay code series options: %w", err)
	}

	yearRows, err := r.pool.Query(ctx, `
		SELECT DISTINCT EXTRACT(YEAR FROM g.date)::int AS y
		FROM games g
		WHERE g.state = 'played'
		  AND g.share_code IS NOT NULL
		  AND btrim(g.share_code) <> ''
		ORDER BY y DESC`)
	if err != nil {
		return ReplayCodesPreview{}, fmt.Errorf("loading replay code year options: %w", err)
	}
	availYears, err := pgx.CollectRows(yearRows, pgx.RowTo[int])
	if err != nil {
		return ReplayCodesPreview{}, fmt.Errorf("scanning replay code year options: %w", err)
	}

	whereSQL, args, ok := buildReplayCodesWhere(f, mainRunID, availTiers)
	if !ok {
		return ReplayCodesPreview{
			Sample:          []ReplayCodeSample{},
			AvailableSeries: availSeries,
			AvailableYears:  availYears,
			AvailableTiers:  availTiers,
		}, nil
	}

	var total int
	err = r.pool.QueryRow(ctx, `
		SELECT count(*)::int
		FROM games g`+cardSeriesJoins+`
		WHERE `+whereSQL, args...).Scan(&total)
	if err != nil {
		return ReplayCodesPreview{}, fmt.Errorf("counting matching replay codes: %w", err)
	}

	returned := total
	if f.Limit > 0 && returned > f.Limit {
		returned = f.Limit
	}
	sampleLimit := replayCodeSampleLimit
	if f.Limit > 0 && f.Limit < sampleLimit {
		sampleLimit = f.Limit
	}

	sample := []ReplayCodeSample{}
	if returned > 0 {
		sampleArgs := append(append([]any{}, args...), sampleLimit)
		limitPh := fmt.Sprintf("$%d", len(sampleArgs))
		rows, err := r.pool.Query(ctx, `
			SELECT upper(btrim(g.share_code)),
			       g.date,
			       g.name,
			       `+cardPlayerCountExpr+`::int,
			       g.glicko_eligible,
			       EXISTS (SELECT 1 FROM game_seat_cards gsc WHERE gsc.game_id = g.game_id),
			       se.name
			FROM games g`+cardSeriesJoins+`
			WHERE `+whereSQL+`
			ORDER BY `+replayCodesOrder(f.Order)+`
			LIMIT `+limitPh, sampleArgs...)
		if err != nil {
			return ReplayCodesPreview{}, fmt.Errorf("loading replay code sample: %w", err)
		}
		sample, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (ReplayCodeSample, error) {
			var s ReplayCodeSample
			return s, row.Scan(&s.ShareCode, &s.Date, &s.GameName, &s.PlayerCount, &s.Rated, &s.CardsLogged, &s.SeriesName)
		})
		if err != nil {
			return ReplayCodesPreview{}, fmt.Errorf("scanning replay code sample: %w", err)
		}
	}

	return ReplayCodesPreview{
		TotalMatching:   total,
		ReturnedCount:   returned,
		Sample:          sample,
		AvailableSeries: availSeries,
		AvailableYears:  availYears,
		AvailableTiers:  availTiers,
	}, nil
}

// AdminReplayCodesList returns ordered, uppercased replay share codes matching f.
func (r *RatingsReader) AdminReplayCodesList(ctx context.Context, f ReplayCodesFilter) ([]string, error) {
	mainRunID, availTiers, err := r.mainRunTiers(ctx)
	if err != nil {
		return nil, err
	}
	whereSQL, args, ok := buildReplayCodesWhere(f, mainRunID, availTiers)
	if !ok {
		return []string{}, nil
	}

	query := `
		SELECT upper(btrim(g.share_code))
		FROM games g` + cardSeriesJoins + `
		WHERE ` + whereSQL + `
		ORDER BY ` + replayCodesOrder(f.Order)
	if f.Limit > 0 {
		args = append(args, f.Limit)
		query += fmt.Sprintf(" LIMIT $%d", len(args))
	}

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("listing replay codes: %w", err)
	}
	codes, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("scanning replay codes: %w", err)
	}
	seen := make(map[string]bool, len(codes))
	out := make([]string, 0, len(codes))
	for _, c := range codes {
		if c == "" || seen[c] {
			continue
		}
		seen[c] = true
		out = append(out, c)
	}
	return out, nil
}
