// Bulk import of leader and wonder logs matched to played games by share code and 3-tier seat bijection.
package store

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"ttacommunity/backend/internal/ttacards"
)

const (
	maxImportGames        = 5000
	maxImportListReported = 100
	maxImportPreviews     = 100
)

// ImportPlacementInput is one player placement from an offline replay-capture export.
type ImportPlacementInput struct {
	Placement  int
	Seat       *int
	PlayerName string
	OcrName    string
	Leaders    []string
	Wonders    []string
}

// ImportGameCardsInput is one game entry from an offline replay-capture export.
type ImportGameCardsInput struct {
	ShareCode  string
	SeatCount  int
	Placements []ImportPlacementInput
}

// ImportSeatMapping describes how one imported placement mapped onto a database seat.
type ImportSeatMapping struct {
	Placement    int
	Seat         int
	Player       string
	OcrName      string
	Method       string // "seat", "name", or "rank"
	LeadersCount int
	WondersCount int
}

// ImportGamePreview summarizes one matched game for the dry-run preview or post-import report.
type ImportGamePreview struct {
	ShareCode     string
	GameID        int64
	GameName      string
	Date          time.Time
	Rated         bool
	AlreadyLogged bool
	Action        string // "import", "update", or "skip_existing"
	Seats         []ImportSeatMapping
}

// GameCardsImportResult reports counts, unmatched/mismatched codes, and sample seat mappings for an import.
type GameCardsImportResult struct {
	DryRun              bool
	TotalGames          int
	MatchedGames        int
	ImportedGames       int
	SkippedExisting     int
	UnmatchedGames      int
	MismatchedSeatCount int
	SeatsImported       int
	BySeat              int
	ByName              int
	ByRank              int
	UnmatchedCodes      []string
	MismatchedCodes     []string
	Mappings            []ImportGamePreview
}

type validatedImportPlacement struct {
	placement  int
	seat       *int
	playerName string
	ocrName    string
	leaders    []string
	wonders    []string
}

type validatedImportGame struct {
	shareCode  string
	seatCount  int
	placements []validatedImportPlacement
}

type dbImportSeat struct {
	seat     int
	playerID int64
	player   string
	place    int
	culture  float64
	aliases  []string
}

type dbImportGame struct {
	gameID        int64
	isPulse       bool
	shareCode     string
	gameName      string
	date          time.Time
	rated         bool
	alreadyLogged bool
	seats         []dbImportSeat
}

// ImportGameCards validates and optionally upserts bulk leader/wonder logs matched by replay share code.
func (a *AdminStore) ImportGameCards(ctx context.Context, games []ImportGameCardsInput, dryRun, overwrite bool) (GameCardsImportResult, error) {
	if len(games) > maxImportGames {
		return GameCardsImportResult{}, fmt.Errorf("%w: too many games (%d, max %d)", ErrBadGameCards, len(games), maxImportGames)
	}
	res := GameCardsImportResult{
		DryRun:          dryRun,
		TotalGames:      len(games),
		UnmatchedCodes:  []string{},
		MismatchedCodes: []string{},
		Mappings:        []ImportGamePreview{},
	}
	if len(games) == 0 {
		return res, nil
	}

	seenCodes := make(map[string]bool, len(games))
	clean := make([]validatedImportGame, 0, len(games))
	codes := make([]string, 0, len(games))
	for _, g := range games {
		code := strings.ToUpper(strings.TrimSpace(g.ShareCode))
		if code == "" {
			return GameCardsImportResult{}, fmt.Errorf("%w: missing share_code", ErrBadGameCards)
		}
		if seenCodes[code] {
			return GameCardsImportResult{}, fmt.Errorf("%w: duplicate share_code %q", ErrBadGameCards, code)
		}
		seenCodes[code] = true
		if g.SeatCount < 2 || g.SeatCount > 4 {
			return GameCardsImportResult{}, fmt.Errorf("%w: %s: seat_count %d outside 2..4", ErrBadGameCards, code, g.SeatCount)
		}
		seenPlacements := map[int]bool{}
		ps := make([]validatedImportPlacement, 0, len(g.Placements))
		for _, p := range g.Placements {
			if p.Placement < 1 || p.Placement > g.SeatCount {
				return GameCardsImportResult{}, fmt.Errorf("%w: %s: placement %d outside 1..%d", ErrBadGameCards, code, p.Placement, g.SeatCount)
			}
			if seenPlacements[p.Placement] {
				return GameCardsImportResult{}, fmt.Errorf("%w: %s: duplicate placement %d", ErrBadGameCards, code, p.Placement)
			}
			seenPlacements[p.Placement] = true
			if p.Seat != nil && (*p.Seat < 1 || *p.Seat > g.SeatCount) {
				return GameCardsImportResult{}, fmt.Errorf("%w: %s: seat %d outside 1..%d", ErrBadGameCards, code, *p.Seat, g.SeatCount)
			}
			leaders, err := ttacards.ValidateLeaders(p.Leaders)
			if err != nil {
				return GameCardsImportResult{}, fmt.Errorf("%w: %s placement %d: %w", ErrBadGameCards, code, p.Placement, err)
			}
			wonders, err := ttacards.ValidateWonders(p.Wonders)
			if err != nil {
				return GameCardsImportResult{}, fmt.Errorf("%w: %s placement %d: %w", ErrBadGameCards, code, p.Placement, err)
			}
			ps = append(ps, validatedImportPlacement{
				placement:  p.Placement,
				seat:       p.Seat,
				playerName: strings.TrimSpace(p.PlayerName),
				ocrName:    strings.TrimSpace(p.OcrName),
				leaders:    leaders,
				wonders:    wonders,
			})
		}
		clean = append(clean, validatedImportGame{shareCode: code, seatCount: g.SeatCount, placements: ps})
		codes = append(codes, code)
	}

	dbGames, err := a.loadGamesForCardImport(ctx, codes)
	if err != nil {
		return GameCardsImportResult{}, err
	}

	type seatUpsert struct {
		gameID  int64
		isPulse bool
		seat    int
		leaders []string
		wonders []string
	}
	var upserts []seatUpsert
	previews := make([]ImportGamePreview, 0, len(clean))

	for _, g := range clean {
		dg, ok := dbGames[g.shareCode]
		if !ok {
			res.UnmatchedGames++
			if len(res.UnmatchedCodes) < maxImportListReported {
				res.UnmatchedCodes = append(res.UnmatchedCodes, g.shareCode)
			}
			continue
		}
		if len(dg.seats) != g.seatCount {
			res.MismatchedSeatCount++
			if len(res.MismatchedCodes) < maxImportListReported {
				res.MismatchedCodes = append(res.MismatchedCodes, g.shareCode)
			}
			continue
		}
		res.MatchedGames++

		mapped := resolvePlacementSeats(g.placements, dg.seats)
		action := "import"
		if dg.alreadyLogged && !overwrite {
			action = "skip_existing"
			res.SkippedExisting++
		} else {
			if dg.alreadyLogged {
				action = "update"
			}
			res.ImportedGames++
			for _, m := range mapped {
				switch m.method {
				case "seat":
					res.BySeat++
				case "name":
					res.ByName++
				case "rank":
					res.ByRank++
				}
				if len(m.leaders) > 0 || len(m.wonders) > 0 {
					res.SeatsImported++
					upserts = append(upserts, seatUpsert{
						gameID:  dg.gameID,
						isPulse: dg.isPulse,
						seat:    m.dbSeat.seat,
						leaders: m.leaders,
						wonders: m.wonders,
					})
				}
			}
		}

		seatPreviews := make([]ImportSeatMapping, 0, len(mapped))
		for _, m := range mapped {
			seatPreviews = append(seatPreviews, ImportSeatMapping{
				Placement:    m.placement,
				Seat:         m.dbSeat.seat,
				Player:       m.dbSeat.player,
				OcrName:      m.ocrName,
				Method:       m.method,
				LeadersCount: len(m.leaders),
				WondersCount: len(m.wonders),
			})
		}
		previews = append(previews, ImportGamePreview{
			ShareCode:     g.shareCode,
			GameID:        dg.gameID,
			GameName:      dg.gameName,
			Date:          dg.date,
			Rated:         dg.rated,
			AlreadyLogged: dg.alreadyLogged,
			Action:        action,
			Seats:         seatPreviews,
		})
	}

	if !dryRun && len(upserts) > 0 {
		tx, err := a.pool.Begin(ctx)
		if err != nil {
			return GameCardsImportResult{}, fmt.Errorf("starting game cards import tx: %w", err)
		}
		defer tx.Rollback(ctx) //nolint:errcheck // rollback after commit is a no-op
		for _, u := range upserts {
			if u.isPulse {
				if _, err := tx.Exec(ctx, `
					INSERT INTO pulse_match_seat_cards (match_id, seat, leaders, wonders, updated_by, updated_at)
					VALUES ($1, $2, $3, $4, NULL, now())
					ON CONFLICT (match_id, seat) DO UPDATE
					SET leaders = EXCLUDED.leaders,
					    wonders = EXCLUDED.wonders,
					    updated_by = NULL,
					    updated_at = now()`,
					u.gameID, u.seat, u.leaders, u.wonders); err != nil {
					return GameCardsImportResult{}, fmt.Errorf("upserting pulse match %d seat %d cards: %w", u.gameID, u.seat, err)
				}
				continue
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO game_seat_cards (game_id, seat, leaders, wonders, updated_by, updated_at)
				VALUES ($1, $2, $3, $4, NULL, now())
				ON CONFLICT (game_id, seat) DO UPDATE
				SET leaders = EXCLUDED.leaders,
				    wonders = EXCLUDED.wonders,
				    updated_by = NULL,
				    updated_at = now()`,
				u.gameID, u.seat, u.leaders, u.wonders); err != nil {
				return GameCardsImportResult{}, fmt.Errorf("upserting game %d seat %d cards: %w", u.gameID, u.seat, err)
			}
		}
		if err := tx.Commit(ctx); err != nil {
			return GameCardsImportResult{}, fmt.Errorf("committing game cards import: %w", err)
		}
	}

	// Surface name/rank-resolved games first so reviewers inspect the non-trivial mappings first.
	slices.SortStableFunc(previews, func(x, y ImportGamePreview) int {
		px, py := previewPriority(x), previewPriority(y)
		if px != py {
			return px - py
		}
		return strings.Compare(x.ShareCode, y.ShareCode)
	})
	if len(previews) > maxImportPreviews {
		previews = previews[:maxImportPreviews]
	}
	res.Mappings = previews
	return res, nil
}

func previewPriority(p ImportGamePreview) int {
	hasRank, hasName := false, false
	for _, s := range p.Seats {
		if s.Method == "rank" {
			hasRank = true
		} else if s.Method == "name" {
			hasName = true
		}
	}
	switch {
	case hasRank:
		return 0
	case hasName:
		return 1
	case p.Action == "update":
		return 2
	case p.Action == "import":
		return 3
	default:
		return 4
	}
}

func (a *AdminStore) loadGamesForCardImport(ctx context.Context, codes []string) (map[string]*dbImportGame, error) {
	rows, err := a.pool.Query(ctx, `
		SELECT g.game_id, upper(g.share_code), g.name, g.date, g.glicko_eligible,
		       EXISTS (SELECT 1 FROM game_seat_cards gsc WHERE gsc.game_id = g.game_id),
		       coalesce(se.slug, ''), coalesce(se.name, ''), coalesce(se.tournament_noun, ''),
		       coalesce(t.label, ''),
		       t.tournament_id IS NOT NULL AND NOT EXISTS (
		           SELECT 1 FROM tournaments o WHERE o.series_id = t.series_id AND o.tournament_id <> t.tournament_id
		       ),
		       coalesce(st.label, ''), coalesce(gr.name, ''), coalesce(g.game_number, 0)
		FROM games g
		LEFT JOIN groups gr ON gr.group_id = g.group_id
		LEFT JOIN stages st ON st.stage_id = gr.stage_id
		LEFT JOIN tournaments t ON t.tournament_id = st.tournament_id
		LEFT JOIN series se ON se.series_id = t.series_id
		WHERE upper(g.share_code) = ANY($1) AND g.state = 'played'`, codes)
	if err != nil {
		return nil, fmt.Errorf("loading games for card import: %w", err)
	}

	byCode := make(map[string]*dbImportGame, len(codes))
	byID := make(map[int64]*dbImportGame, len(codes))
	var gameIDs []int64
	for rows.Next() {
		var g dbImportGame
		var rawName string
		var p GamePlace
		if err := rows.Scan(
			&g.gameID, &g.shareCode, &rawName, &g.date, &g.rated, &g.alreadyLogged,
			&p.Tournament, &p.TournamentName, &p.SeasonWord, &p.Season, &p.OnlySeason,
			&p.Stage, &p.Group, &p.Number,
		); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scanning game for card import: %w", err)
		}
		if p.TournamentName != "" {
			g.gameName = p.Name()
		} else {
			g.gameName = rawName
		}
		cp := g
		byCode[cp.shareCode] = &cp
		byID[cp.gameID] = &cp
		gameIDs = append(gameIDs, cp.gameID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating games for card import: %w", err)
	}

	playerIDSet := map[int64]bool{}
	var playerIDs []int64
	if len(gameIDs) > 0 {
		seatRows, err := a.pool.Query(ctx, `
			SELECT s.game_id, s.seat, s.player_id, p.name, s.place, s.culture
			FROM seats s
			JOIN players p ON p.player_id = s.player_id
			WHERE s.game_id = ANY($1)
			ORDER BY s.game_id, s.seat`, gameIDs)
		if err != nil {
			return nil, fmt.Errorf("loading seats for card import: %w", err)
		}
		for seatRows.Next() {
			var gameID int64
			var s dbImportSeat
			if err := seatRows.Scan(&gameID, &s.seat, &s.playerID, &s.player, &s.place, &s.culture); err != nil {
				seatRows.Close()
				return nil, fmt.Errorf("scanning seat for card import: %w", err)
			}
			byID[gameID].seats = append(byID[gameID].seats, s)
			if !playerIDSet[s.playerID] {
				playerIDSet[s.playerID] = true
				playerIDs = append(playerIDs, s.playerID)
			}
		}
		if err := seatRows.Err(); err != nil {
			return nil, fmt.Errorf("iterating seats for card import: %w", err)
		}
	}

	var missing []string
	for _, code := range codes {
		if _, ok := byCode[code]; !ok {
			missing = append(missing, code)
		}
	}
	pulseByID := map[int64]*dbImportGame{}
	if len(missing) > 0 {
		type pulseMeta struct {
			mode            string
			forfeitTeam     *int
			forfeitPlayerID *int64
			seats           []pulseCardSeat
		}
		pulseMetas := map[int64]*pulseMeta{}
		var pulseIDs []int64
		pRows, err := a.pool.Query(ctx, `
			SELECT pm.match_id, upper(pm.cge_game_code), pm.game_name,
			       coalesce(pm.finished_at, pm.started_at, pm.created_at)::date,
			       EXISTS (SELECT 1 FROM pulse_match_seat_cards psc WHERE psc.match_id = pm.match_id),
			       pm.mode, pm.ruling_forfeit_team, pm.ruling_forfeit_player_id
			FROM pulse_matches pm
			WHERE upper(pm.cge_game_code) = ANY($1) AND pm.state = 'finished'`, missing)
		if err != nil {
			return nil, fmt.Errorf("loading Pulse matches for card import: %w", err)
		}
		for pRows.Next() {
			var g dbImportGame
			var rawName string
			var pm pulseMeta
			if err := pRows.Scan(
				&g.gameID, &g.shareCode, &rawName, &g.date, &g.alreadyLogged,
				&pm.mode, &pm.forfeitTeam, &pm.forfeitPlayerID,
			); err != nil {
				pRows.Close()
				return nil, fmt.Errorf("scanning Pulse match for card import: %w", err)
			}
			g.isPulse = true
			g.rated = true
			g.gameName = pulseDisplayGameName(rawName)
			cp := g
			byCode[cp.shareCode] = &cp
			pulseByID[cp.gameID] = &cp
			pulseMetas[cp.gameID] = &pm
			pulseIDs = append(pulseIDs, cp.gameID)
		}
		if err := pRows.Err(); err != nil {
			return nil, fmt.Errorf("iterating Pulse matches for card import: %w", err)
		}
		if len(pulseIDs) > 0 {
			psRows, err := a.pool.Query(ctx, `
				SELECT pmp.match_id, pmp.seat, pmp.player_id, p.name, pmp.team, pmp.result, pmp.standing, pmp.score
				FROM pulse_match_players pmp
				JOIN players p ON p.player_id = pmp.player_id
				WHERE pmp.match_id = ANY($1)
				ORDER BY pmp.match_id, pmp.seat`, pulseIDs)
			if err != nil {
				return nil, fmt.Errorf("loading Pulse seats for card import: %w", err)
			}
			for psRows.Next() {
				var matchID int64
				var s dbImportSeat
				var meta pulseCardSeat
				if err := psRows.Scan(&matchID, &s.seat, &s.playerID, &s.player, &meta.team, &meta.result, &meta.standing, &meta.score); err != nil {
					psRows.Close()
					return nil, fmt.Errorf("scanning Pulse seat for card import: %w", err)
				}
				meta.playerID = s.playerID
				if meta.score != nil {
					s.culture = float64(*meta.score)
				}
				pulseByID[matchID].seats = append(pulseByID[matchID].seats, s)
				pulseMetas[matchID].seats = append(pulseMetas[matchID].seats, meta)
				if !playerIDSet[s.playerID] {
					playerIDSet[s.playerID] = true
					playerIDs = append(playerIDs, s.playerID)
				}
			}
			if err := psRows.Err(); err != nil {
				return nil, fmt.Errorf("iterating Pulse seats for card import: %w", err)
			}
			for _, mid := range pulseIDs {
				pm := pulseMetas[mid]
				places := pulseMatchSeatPlaces(pm.mode, pm.forfeitTeam, pm.forfeitPlayerID, pm.seats)
				for i := range pulseByID[mid].seats {
					pulseByID[mid].seats[i].place = places[i]
				}
			}
		}
	}

	if len(byCode) == 0 {
		return byCode, nil
	}

	if len(playerIDs) > 0 {
		aliasRows, err := a.pool.Query(ctx, `
			SELECT player_id, name FROM player_accounts WHERE player_id = ANY($1)`, playerIDs)
		if err != nil {
			return nil, fmt.Errorf("loading player aliases for card import: %w", err)
		}
		aliases := map[int64][]string{}
		for aliasRows.Next() {
			var pid int64
			var name string
			if err := aliasRows.Scan(&pid, &name); err != nil {
				aliasRows.Close()
				return nil, fmt.Errorf("scanning player alias: %w", err)
			}
			aliases[pid] = append(aliases[pid], name)
		}
		if err := aliasRows.Err(); err != nil {
			return nil, fmt.Errorf("iterating player aliases: %w", err)
		}
		for _, g := range byID {
			for i := range g.seats {
				g.seats[i].aliases = aliases[g.seats[i].playerID]
			}
		}
		for _, g := range pulseByID {
			for i := range g.seats {
				g.seats[i].aliases = aliases[g.seats[i].playerID]
			}
		}
	}
	return byCode, nil
}

type resolvedSeatMapping struct {
	placement int
	dbSeat    dbImportSeat
	ocrName   string
	method    string
	leaders   []string
	wonders   []string
}

func normalizeAlnum(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func candidateNames(p validatedImportPlacement) []string {
	var out []string
	if p.playerName != "" {
		out = append(out, p.playerName)
	}
	if p.ocrName != "" && !strings.EqualFold(p.ocrName, p.playerName) {
		out = append(out, p.ocrName)
	}
	return out
}

func seatMatchesName(s dbImportSeat, name string, norm bool) bool {
	if name == "" {
		return false
	}
	if !norm {
		if strings.EqualFold(s.player, name) {
			return true
		}
		for _, al := range s.aliases {
			if strings.EqualFold(al, name) {
				return true
			}
		}
		return false
	}
	target := normalizeAlnum(name)
	if target == "" {
		return false
	}
	if normalizeAlnum(s.player) == target {
		return true
	}
	for _, al := range s.aliases {
		if normalizeAlnum(al) == target {
			return true
		}
	}
	return false
}

func placementMatchesSeat(p validatedImportPlacement, s dbImportSeat, norm bool) bool {
	for _, n := range candidateNames(p) {
		if seatMatchesName(s, n, norm) {
			return true
		}
	}
	return false
}

func resolvePlacementSeats(placements []validatedImportPlacement, dbSeats []dbImportSeat) []resolvedSeatMapping {
	seatByNum := make(map[int]dbImportSeat, len(dbSeats))
	for _, s := range dbSeats {
		seatByNum[s.seat] = s
	}
	claimedP := map[int]bool{}
	claimedS := map[int]bool{}
	out := make([]resolvedSeatMapping, 0, len(placements))

	// Tier 1: explicit seat number, unless the supplied name disagrees and uniquely matches a different seat.
	for _, p := range placements {
		if p.seat == nil {
			continue
		}
		target, ok := seatByNum[*p.seat]
		if !ok || claimedS[target.seat] {
			continue
		}
		if len(candidateNames(p)) > 0 && !placementMatchesSeat(p, target, false) {
			matches := 0
			for _, s := range dbSeats {
				if s.seat != target.seat && placementMatchesSeat(p, s, false) {
					matches++
				}
			}
			if matches == 1 {
				continue
			}
		}
		claimedP[p.placement] = true
		claimedS[target.seat] = true
		out = append(out, resolvedSeatMapping{
			placement: p.placement,
			dbSeat:    target,
			ocrName:   p.ocrName,
			method:    "seat",
			leaders:   p.leaders,
			wonders:   p.wonders,
		})
	}

	// Tier 2: unique 1-to-1 match by player name or player_accounts alias (exact first, then alnum).
	for _, norm := range []bool{false, true} {
		for pass := 0; pass < 2; pass++ {
			type pair struct {
				p validatedImportPlacement
				s dbImportSeat
			}
			var cands []pair
			pCount := map[int]int{}
			sCount := map[int]int{}
			for _, p := range placements {
				if claimedP[p.placement] {
					continue
				}
				for _, s := range dbSeats {
					if claimedS[s.seat] {
						continue
					}
					if placementMatchesSeat(p, s, norm) {
						cands = append(cands, pair{p: p, s: s})
						pCount[p.placement]++
						sCount[s.seat]++
					}
				}
			}
			matchedAny := false
			for _, c := range cands {
				if pCount[c.p.placement] == 1 && sCount[c.s.seat] == 1 && !claimedP[c.p.placement] && !claimedS[c.s.seat] {
					claimedP[c.p.placement] = true
					claimedS[c.s.seat] = true
					out = append(out, resolvedSeatMapping{
						placement: c.p.placement,
						dbSeat:    c.s,
						ocrName:   c.p.ocrName,
						method:    "name",
						leaders:   c.p.leaders,
						wonders:   c.p.wonders,
					})
					matchedAny = true
				}
			}
			if !matchedAny {
				break
			}
		}
	}

	// Tier 3: rank fallback pairing remaining placements by placement ASC with remaining seats by (place, culture DESC, seat).
	var remP []validatedImportPlacement
	for _, p := range placements {
		if !claimedP[p.placement] {
			remP = append(remP, p)
		}
	}
	slices.SortFunc(remP, func(a, b validatedImportPlacement) int { return a.placement - b.placement })

	var remS []dbImportSeat
	for _, s := range dbSeats {
		if !claimedS[s.seat] {
			remS = append(remS, s)
		}
	}
	slices.SortFunc(remS, func(a, b dbImportSeat) int {
		if a.place != b.place {
			return a.place - b.place
		}
		if a.culture != b.culture {
			if a.culture > b.culture {
				return -1
			}
			return 1
		}
		return a.seat - b.seat
	})
	for i := 0; i < len(remP) && i < len(remS); i++ {
		out = append(out, resolvedSeatMapping{
			placement: remP[i].placement,
			dbSeat:    remS[i],
			ocrName:   remP[i].ocrName,
			method:    "rank",
			leaders:   remP[i].leaders,
			wonders:   remP[i].wonders,
		})
	}

	slices.SortFunc(out, func(a, b resolvedSeatMapping) int { return a.placement - b.placement })
	return out
}
