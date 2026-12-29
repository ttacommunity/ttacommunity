// Filtered replay share-code previews and export lists for tta-replay-capture.
package store

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	replayCodeSampleLimit = 25
	pulsePlayerCountExpr  = `(SELECT count(*) FROM pulse_match_players pc WHERE pc.match_id = pm.match_id)`
	pulseDateExpr         = `coalesce(pm.finished_at, pm.started_at, pm.created_at)::date`
)

// ReplayCodesFilter narrows played games and finished Pulse matches that carry a non-empty replay share code.
type ReplayCodesFilter struct {
	CardsLogged string // "", "unlogged", "all", "logged"
	Format      string // "", "2p", "3p", "4p", "4p_ffa", "2v2"
	Time        string // "", "all", "superblitz", "rest"
	Series      string // "", series slug or parent group slug ("pulse" for TTA Pulse)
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

func appendTierCondition(where []string, arg func(any) string, seatTable, matchCol, tier string, mainRunID int64, tiers []CardStatsTierOption) ([]string, bool) {
	if tier == "" {
		return where, true
	}
	if mainRunID == 0 {
		return nil, false
	}
	var opt *CardStatsTierOption
	for i := range tiers {
		if tiers[i].ID == tier {
			opt = &tiers[i]
			break
		}
	}
	if opt == nil {
		return nil, false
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
		FROM `+seatTable+` ms
		LEFT JOIN player_ratings pr
		       ON pr.run_id = `+runPh+`
		      AND pr.model_type = 'glicko2_daneo'
		      AND pr.player_count = 0
		      AND pr.player_id = ms.player_id
		WHERE ms.`+matchCol+`
		HAVING `+strings.Join(conds, " AND ")+`)`)
	return where, true
}

// buildReplayCodesWhere builds the WHERE clause and bound arguments for replay code queries over games.
// The third return value is false when the filter cannot match any game.
func buildReplayCodesWhere(f ReplayCodesFilter, mainRunID int64, tiers []CardStatsTierOption) (string, []any, bool) {
	if isPulseSeriesSlug(f.Series) {
		return "", nil, false
	}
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

	switch f.Time {
	case "superblitz":
		where = append(where, cardSuperBlitzExpr)
	case "rest":
		where = append(where, "NOT "+cardSuperBlitzExpr)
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

	var ok bool
	where, ok = appendTierCondition(where, arg, "seats", "game_id = g.game_id", f.Tier, mainRunID, tiers)
	if !ok {
		return "", nil, false
	}
	return strings.Join(where, " AND "), args, true
}

// buildPulseReplayCodesWhere builds the WHERE clause and bound arguments for replay code queries over pulse_matches.
// The third return value is false when the filter cannot match any Pulse match.
func buildPulseReplayCodesWhere(f ReplayCodesFilter, mainRunID int64, tiers []CardStatsTierOption) (string, []any, bool) {
	if s := strings.TrimSpace(f.Series); s != "" && !isPulseSeriesSlug(s) {
		return "", nil, false
	}
	// Pulse has its own seasonal ratings, so it counts as rated.
	if f.Rated == "unrated" {
		return "", nil, false
	}
	where := []string{
		"pm.state = 'finished'",
		"pm.cge_game_code IS NOT NULL",
		"btrim(pm.cge_game_code) <> ''",
		"NOT EXISTS (SELECT 1 FROM games gx WHERE gx.state = 'played' AND upper(gx.share_code) = upper(pm.cge_game_code))",
	}
	args := []any{}
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}

	switch f.CardsLogged {
	case "", "unlogged":
		where = append(where, "NOT EXISTS (SELECT 1 FROM pulse_match_seat_cards psc WHERE psc.match_id = pm.match_id)")
	case "logged":
		where = append(where, "EXISTS (SELECT 1 FROM pulse_match_seat_cards psc WHERE psc.match_id = pm.match_id)")
	case "all":
	}

	switch f.Format {
	case "2p":
		where = append(where, pulsePlayerCountExpr+" = 2")
	case "3p":
		where = append(where, pulsePlayerCountExpr+" = 3")
	case "4p":
		where = append(where, pulsePlayerCountExpr+" = 4")
	case "4p_ffa":
		where = append(where, pulsePlayerCountExpr+" = 4 AND pm.mode <> '2v2'")
	case "2v2":
		where = append(where, "pm.mode = '2v2'")
	}

	switch f.Time {
	case "superblitz":
		where = append(where, "ps.speed = 'superBlitz'")
	case "rest":
		where = append(where, "ps.speed <> 'superBlitz'")
	}

	if f.Year > 0 {
		where = append(where, "EXTRACT(YEAR FROM "+pulseDateExpr+")::int = "+arg(f.Year))
	}
	if f.From != nil {
		where = append(where, pulseDateExpr+" >= "+arg(f.From.Format(time.DateOnly))+"::date")
	}
	if f.To != nil {
		where = append(where, pulseDateExpr+" <= "+arg(f.To.Format(time.DateOnly))+"::date")
	}
	if p := strings.TrimSpace(f.Player); p != "" {
		ph := arg(p)
		where = append(where, "EXISTS (SELECT 1 FROM pulse_match_players pmp JOIN players p ON p.player_id = pmp.player_id WHERE pmp.match_id = pm.match_id AND lower(p.name) = lower("+ph+"))")
	}

	var ok bool
	where, ok = appendTierCondition(where, arg, "pulse_match_players", "match_id = pm.match_id", f.Tier, mainRunID, tiers)
	if !ok {
		return "", nil, false
	}
	return strings.Join(where, " AND "), args, true
}

func replayCodesOrder(order string) string {
	if order == "oldest" {
		return "g.date ASC, g.game_id ASC"
	}
	return "g.date DESC, g.game_id DESC"
}

func pulseReplayCodesOrder(order string) string {
	if order == "oldest" {
		return pulseDateExpr + " ASC, pm.match_id ASC"
	}
	return pulseDateExpr + " DESC, pm.match_id DESC"
}

func compareReplayItems(aDate time.Time, aID int64, bDate time.Time, bID int64, order string) int {
	cmp := aDate.Compare(bDate)
	if cmp == 0 {
		switch {
		case aID < bID:
			cmp = -1
		case aID > bID:
			cmp = 1
		}
	}
	if order == "oldest" {
		return cmp
	}
	return -cmp
}

// AdminReplayCodesPreview returns the count, first 25 sample rows, and filter options for replay codes.
func (r *RatingsReader) AdminReplayCodesPreview(ctx context.Context, f ReplayCodesFilter) (ReplayCodesPreview, error) {
	mainRunID, availTiers, err := r.rankingRunTiers(ctx, f.Time)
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

	var pulseSeriesCount int
	if err := r.pool.QueryRow(ctx, `
		SELECT count(*)::int
		FROM pulse_matches pm
		WHERE pm.state = 'finished'
		  AND pm.cge_game_code IS NOT NULL
		  AND btrim(pm.cge_game_code) <> ''
		  AND NOT EXISTS (SELECT 1 FROM games gx WHERE gx.state = 'played' AND upper(gx.share_code) = upper(pm.cge_game_code))`).Scan(&pulseSeriesCount); err != nil {
		return ReplayCodesPreview{}, fmt.Errorf("loading pulse replay code series option: %w", err)
	}
	if pulseSeriesCount > 0 {
		availSeries = append(availSeries, CardStatsSeriesOption{Slug: PulseSeriesSlug, Name: PulseSeriesName, Games: pulseSeriesCount})
		slices.SortFunc(availSeries, func(a, b CardStatsSeriesOption) int {
			if a.Games != b.Games {
				return b.Games - a.Games
			}
			return strings.Compare(a.Name, b.Name)
		})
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

	pulseYearRows, err := r.pool.Query(ctx, `
		SELECT DISTINCT EXTRACT(YEAR FROM `+pulseDateExpr+`)::int AS y
		FROM pulse_matches pm
		WHERE pm.state = 'finished'
		  AND pm.cge_game_code IS NOT NULL
		  AND btrim(pm.cge_game_code) <> ''
		  AND NOT EXISTS (SELECT 1 FROM games gx WHERE gx.state = 'played' AND upper(gx.share_code) = upper(pm.cge_game_code))`)
	if err != nil {
		return ReplayCodesPreview{}, fmt.Errorf("loading pulse replay code year options: %w", err)
	}
	pulseYears, err := pgx.CollectRows(pulseYearRows, pgx.RowTo[int])
	if err != nil {
		return ReplayCodesPreview{}, fmt.Errorf("scanning pulse replay code year options: %w", err)
	}
	if len(pulseYears) > 0 {
		availYears = mergeYearsDesc(availYears, pulseYears)
	}

	whereSQL, args, gameOK := buildReplayCodesWhere(f, mainRunID, availTiers)
	pulseWhereSQL, pulseArgs, pulseOK := buildPulseReplayCodesWhere(f, mainRunID, availTiers)
	if !gameOK && !pulseOK {
		return ReplayCodesPreview{
			Sample:          []ReplayCodeSample{},
			AvailableSeries: availSeries,
			AvailableYears:  availYears,
			AvailableTiers:  availTiers,
		}, nil
	}

	var total int
	if gameOK {
		var gameTotal int
		if err := r.pool.QueryRow(ctx, `
			SELECT count(*)::int
			FROM games g`+cardSeriesJoins+`
			WHERE `+whereSQL, args...).Scan(&gameTotal); err != nil {
			return ReplayCodesPreview{}, fmt.Errorf("counting matching replay codes: %w", err)
		}
		total += gameTotal
	}
	if pulseOK {
		var pulseTotal int
		if err := r.pool.QueryRow(ctx, `
			SELECT count(*)::int
			FROM pulse_matches pm
			JOIN pulse_seasons ps USING (season_id)
			WHERE `+pulseWhereSQL, pulseArgs...).Scan(&pulseTotal); err != nil {
			return ReplayCodesPreview{}, fmt.Errorf("counting matching pulse replay codes: %w", err)
		}
		total += pulseTotal
	}

	returned := total
	if f.Limit > 0 && returned > f.Limit {
		returned = f.Limit
	}
	sampleLimit := replayCodeSampleLimit
	if f.Limit > 0 && f.Limit < sampleLimit {
		sampleLimit = f.Limit
	}

	type keyedSample struct {
		sortID int64
		item   ReplayCodeSample
	}
	var merged []keyedSample
	if returned > 0 && gameOK {
		sampleArgs := append(append([]any{}, args...), sampleLimit)
		limitPh := fmt.Sprintf("$%d", len(sampleArgs))
		rows, err := r.pool.Query(ctx, `
			SELECT g.game_id,
			       upper(btrim(g.share_code)),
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
		items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (keyedSample, error) {
			var ks keyedSample
			return ks, row.Scan(&ks.sortID, &ks.item.ShareCode, &ks.item.Date, &ks.item.GameName, &ks.item.PlayerCount, &ks.item.Rated, &ks.item.CardsLogged, &ks.item.SeriesName)
		})
		if err != nil {
			return ReplayCodesPreview{}, fmt.Errorf("scanning replay code sample: %w", err)
		}
		merged = append(merged, items...)
	}
	if returned > 0 && pulseOK {
		sampleArgs := append(append([]any{}, pulseArgs...), sampleLimit)
		limitPh := fmt.Sprintf("$%d", len(sampleArgs))
		rows, err := r.pool.Query(ctx, `
			SELECT -pm.match_id,
			       upper(btrim(pm.cge_game_code)),
			       `+pulseDateExpr+`,
			       pm.game_name,
			       `+pulsePlayerCountExpr+`::int,
			       EXISTS (SELECT 1 FROM pulse_match_seat_cards psc WHERE psc.match_id = pm.match_id)
			FROM pulse_matches pm
			JOIN pulse_seasons ps USING (season_id)
			WHERE `+pulseWhereSQL+`
			ORDER BY `+pulseReplayCodesOrder(f.Order)+`
			LIMIT `+limitPh, sampleArgs...)
		if err != nil {
			return ReplayCodesPreview{}, fmt.Errorf("loading pulse replay code sample: %w", err)
		}
		pulseName := PulseSeriesName
		items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (keyedSample, error) {
			var ks keyedSample
			var rawName string
			err := row.Scan(&ks.sortID, &ks.item.ShareCode, &ks.item.Date, &rawName, &ks.item.PlayerCount, &ks.item.CardsLogged)
			ks.item.GameName = pulseDisplayGameName(rawName)
			ks.item.Rated = true
			ks.item.SeriesName = &pulseName
			return ks, err
		})
		if err != nil {
			return ReplayCodesPreview{}, fmt.Errorf("scanning pulse replay code sample: %w", err)
		}
		merged = append(merged, items...)
	}

	slices.SortFunc(merged, func(a, b keyedSample) int {
		return compareReplayItems(a.item.Date, a.sortID, b.item.Date, b.sortID, f.Order)
	})
	sample := make([]ReplayCodeSample, 0, min(sampleLimit, len(merged)))
	seen := make(map[string]bool, len(merged))
	for _, ks := range merged {
		if ks.item.ShareCode == "" || seen[ks.item.ShareCode] {
			continue
		}
		seen[ks.item.ShareCode] = true
		sample = append(sample, ks.item)
		if len(sample) >= sampleLimit {
			break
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
	mainRunID, availTiers, err := r.rankingRunTiers(ctx, f.Time)
	if err != nil {
		return nil, err
	}
	whereSQL, args, gameOK := buildReplayCodesWhere(f, mainRunID, availTiers)
	pulseWhereSQL, pulseArgs, pulseOK := buildPulseReplayCodesWhere(f, mainRunID, availTiers)
	if !gameOK && !pulseOK {
		return []string{}, nil
	}

	type keyedCode struct {
		code   string
		date   time.Time
		sortID int64
	}
	var merged []keyedCode

	if gameOK {
		query := `
			SELECT upper(btrim(g.share_code)), g.date, g.game_id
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
		items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (keyedCode, error) {
			var k keyedCode
			return k, row.Scan(&k.code, &k.date, &k.sortID)
		})
		if err != nil {
			return nil, fmt.Errorf("scanning replay codes: %w", err)
		}
		merged = append(merged, items...)
	}

	if pulseOK {
		query := `
			SELECT upper(btrim(pm.cge_game_code)), ` + pulseDateExpr + `, -pm.match_id
			FROM pulse_matches pm
			JOIN pulse_seasons ps USING (season_id)
			WHERE ` + pulseWhereSQL + `
			ORDER BY ` + pulseReplayCodesOrder(f.Order)
		if f.Limit > 0 {
			pulseArgs = append(pulseArgs, f.Limit)
			query += fmt.Sprintf(" LIMIT $%d", len(pulseArgs))
		}
		rows, err := r.pool.Query(ctx, query, pulseArgs...)
		if err != nil {
			return nil, fmt.Errorf("listing pulse replay codes: %w", err)
		}
		items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (keyedCode, error) {
			var k keyedCode
			return k, row.Scan(&k.code, &k.date, &k.sortID)
		})
		if err != nil {
			return nil, fmt.Errorf("scanning pulse replay codes: %w", err)
		}
		merged = append(merged, items...)
	}

	slices.SortFunc(merged, func(a, b keyedCode) int {
		return compareReplayItems(a.date, a.sortID, b.date, b.sortID, f.Order)
	})

	seen := make(map[string]bool, len(merged))
	out := make([]string, 0, len(merged))
	for _, k := range merged {
		if k.code == "" || seen[k.code] {
			continue
		}
		seen[k.code] = true
		out = append(out, k.code)
		if f.Limit > 0 && len(out) >= f.Limit {
			break
		}
	}
	return out, nil
}
