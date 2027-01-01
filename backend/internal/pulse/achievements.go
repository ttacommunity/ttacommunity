// Seasonal awards and live personal milestones computed from Pulse match history.
package pulse

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"
)

// AchievementCode identifies a Pulse badge type.
type AchievementCode string

const (
	AchSeasonGold          AchievementCode = "season_gold"
	AchSeasonSilver        AchievementCode = "season_silver"
	AchSeasonBronze        AchievementCode = "season_bronze"
	AchSeasonTop10         AchievementCode = "season_top10"
	AchCultureKing         AchievementCode = "culture_king"
	AchInvincible          AchievementCode = "invincible"
	AchMostGames           AchievementCode = "most_games"
	AchBiggestWinstreak    AchievementCode = "biggest_winstreak"
	AchMostConsecutiveDays AchievementCode = "most_consecutive_days"
	AchBestNewcomer        AchievementCode = "best_newcomer"
	AchMostImproved        AchievementCode = "most_improved"
	AchGiantSlayer         AchievementCode = "giant_slayer"
	AchHighestWinRate      AchievementCode = "highest_win_rate"
	AchBestRandomPartner   AchievementCode = "best_random_partner"
	AchMostUniqueOpponents AchievementCode = "most_unique_opponents"
	AchMarathoner          AchievementCode = "marathoner"
	AchAllRounder          AchievementCode = "all_rounder"
	AchIronman             AchievementCode = "ironman"
	AchBulwark             AchievementCode = "bulwark"
	AchFoundingSeason      AchievementCode = "founding_season"
	AchFullShield          AchievementCode = "full_shield"
	AchSeasonVeteran       AchievementCode = "season_veteran"
	AchGamesMilestone      AchievementCode = "games_milestone"
)

// AchievementCategory groups badges on the player profile.
type AchievementCategory string

const (
	CatSeasonResult AchievementCategory = "season_result"
	CatSeasonAward  AchievementCategory = "season_award"
	CatMilestone    AchievementCategory = "milestone"
)

// Achievement is one earned Pulse badge for a player.
type Achievement struct {
	Code       AchievementCode
	Category   AchievementCategory
	SeasonSlug string
	SeasonName string
	Mode       string
	Rank       int
	Tier       int
	Value      float64
	Threshold  int
	FieldSize  int
	Partner    string
	TeamName   string
	EarnedAt   time.Time
}

// AchievementSeasonInput carries one Pulse season's metadata and finished matches.
type AchievementSeasonInput struct {
	Slug              string
	Name              string
	StartsAt          time.Time
	EndsAt            time.Time
	SealLeadDays      int
	HasRunningMatches bool
	Matches           []FinishedMatch
	TeamNames         map[string]string
	DeletedName       string
}

const (
	minCalibratedPlayers = 4
	minTop10Field        = 10
)

var (
	indivModes    = []MatchMode{Match1v1, Match3p, Match4p, Match2v2}
	allBoardModes = []MatchMode{MatchOverall, Match1v1, Match3p, Match4p, Match2v2}
	veteranTiers  = []int{3, 5, 10}
	gameTiers     = []int{25, 50, 100, 250}
)

// ComputeAchievements evaluates all seasonal awards and live personal milestones as of asOf.
func ComputeAchievements(seasons []AchievementSeasonInput, asOf time.Time) map[string][]Achievement {
	out := make(map[string][]Achievement)
	if len(seasons) == 0 {
		return out
	}
	ordered := slices.Clone(seasons)
	slices.SortFunc(ordered, func(a, b AchievementSeasonInput) int {
		if c := a.StartsAt.Compare(b.StartsAt); c != 0 {
			return c
		}
		return cmp.Compare(a.Slug, b.Slug)
	})

	playerNames := make(map[int64]string)
	everCal := make(map[int64]bool)
	lastCalRating := make(map[int64]map[string]float64)
	calSeasons := make(map[int64][]time.Time)
	allGames := make(map[int64][]time.Time)
	firstFullShield := make(map[int64]time.Time)

	add := func(playerID int64, name string, a Achievement) {
		if name == "" {
			name = playerNames[playerID]
		}
		if name == "" {
			return
		}
		out[name] = append(out[name], a)
	}

	engine := NewRatingEngine()
	for sIdx, season := range ordered {
		deleted := season.DeletedName
		effAsOf, sealAt := achievementSealTimes(asOf, season.StartsAt, season.EndsAt, season.SealLeadDays)
		ended := !asOf.IsZero() && !season.EndsAt.IsZero() && !asOf.Before(season.EndsAt) && !season.HasRunningMatches

		matches := slices.Clone(season.Matches)
		slices.SortFunc(matches, func(a, b FinishedMatch) int {
			if c := a.FinishedAt.Compare(b.FinishedAt); c != 0 {
				return c
			}
			return cmp.Compare(a.MatchID, b.MatchID)
		})
		byMode := make(map[MatchMode][]FinishedMatch, len(allBoardModes))
		for _, m := range matches {
			byMode[m.Mode] = append(byMode[m.Mode], m)
			if m.Mode == Match1v1 || m.Mode == Match3p || m.Mode == Match4p {
				byMode[MatchOverall] = append(byMode[MatchOverall], m)
			}
			for _, p := range m.Players {
				if isDeleted(p.Name, deleted) {
					continue
				}
				playerNames[p.PlayerID] = p.Name
				if asOf.IsZero() || !m.FinishedAt.After(asOf) {
					allGames[p.PlayerID] = append(allGames[p.PlayerID], m.FinishedAt)
				}
			}
		}

		boards := make(map[MatchMode]SeasonStandings, len(allBoardModes))
		calByMode := make(map[MatchMode]map[int64]StandingRow, len(allBoardModes))
		for _, mode := range allBoardModes {
			st := engine.RateModeAtSeal(mode, byMode[mode], effAsOf, sealAt)
			st.Individual = slices.DeleteFunc(st.Individual, func(r StandingRow) bool { return isDeleted(r.Name, deleted) })
			st.Pairs = slices.DeleteFunc(st.Pairs, func(r PairStandingRow) bool {
				return isDeleted(r.PlayerA, deleted) || isDeleted(r.PlayerB, deleted)
			})
			rerankStandings(st.Individual, st.Pairs)
			boards[mode] = st
			m := make(map[int64]StandingRow)
			for _, r := range st.Individual {
				if !r.Provisional {
					m[r.PlayerID] = r
				}
			}
			calByMode[mode] = m
		}

		seasonCal := make(map[int64]time.Time)
		for _, mode := range indivModes {
			for id, r := range calByMode[mode] {
				if !r.FullShieldAt.IsZero() {
					if cur, ok := firstFullShield[id]; !ok || r.FullShieldAt.Before(cur) {
						firstFullShield[id] = r.FullShieldAt
					}
				}
				t := r.CalibratedAt
				if t.IsZero() {
					if ended {
						t = season.EndsAt
					} else {
						t = season.StartsAt
					}
				}
				if cur, ok := seasonCal[id]; !ok || t.Before(cur) {
					seasonCal[id] = t
				}
			}
		}
		for id, t := range seasonCal {
			calSeasons[id] = append(calSeasons[id], t)
			if sIdx == 0 {
				add(id, "", Achievement{
					Code:       AchFoundingSeason,
					Category:   CatMilestone,
					SeasonSlug: season.Slug,
					SeasonName: season.Name,
					EarnedAt:   t,
				})
			}
		}

		if !ended {
			continue
		}

		awardedAt := season.EndsAt
		for _, m := range matches {
			if m.FinishedAt.After(awardedAt) {
				awardedAt = m.FinishedAt
			}
		}
		for _, mode := range allBoardModes {
			rows := boards[mode].Individual
			calCount := len(calByMode[mode])
			if calCount >= minCalibratedPlayers {
				for _, r := range rows {
					if r.Provisional || r.Rank <= 0 {
						continue
					}
					if a, ok := podiumOrTop10(r.Rank, calCount, season, string(mode), "", "", awardedAt); ok {
						add(r.PlayerID, r.Name, a)
					}
				}
			}
		}
		pairRows := boards[Match2v2].Pairs
		calPairs := 0
		for _, p := range pairRows {
			if !p.Provisional {
				calPairs++
			}
		}
		if calPairs >= minCalibratedPlayers {
			nameToID := make(map[string]int64, len(playerNames))
			for id, name := range playerNames {
				nameToID[name] = id
			}
			for _, p := range pairRows {
				if p.Provisional || p.Rank <= 0 {
					continue
				}
				teamName := lookupTeamName(season.TeamNames, p.PlayerA, p.PlayerB)
				if a, ok := podiumOrTop10(p.Rank, calPairs, season, "2v2_pairs", p.PlayerB, teamName, awardedAt); ok {
					add(nameToID[p.PlayerA], p.PlayerA, a)
				}
				if a, ok := podiumOrTop10(p.Rank, calPairs, season, "2v2_pairs", p.PlayerA, teamName, awardedAt); ok {
					add(nameToID[p.PlayerB], p.PlayerB, a)
				}
			}
		}

		awardModeSpecific(season, byMode, boards, calByMode, deleted, awardedAt, add)
		awardSeasonWide(season, sIdx, matches, boards, calByMode, seasonCal, everCal, lastCalRating, deleted, awardedAt, add)

		for id := range seasonCal {
			everCal[id] = true
		}
		for _, mode := range allBoardModes {
			if len(calByMode[mode]) == 0 {
				continue
			}
			for id, r := range calByMode[mode] {
				if lastCalRating[id] == nil {
					lastCalRating[id] = make(map[string]float64)
				}
				lastCalRating[id][string(mode)] = r.ConservativeRating
			}
		}
	}

	for id, t := range firstFullShield {
		add(id, "", Achievement{
			Code:     AchFullShield,
			Category: CatMilestone,
			Value:    float64(UpsetShieldMax),
			EarnedAt: t,
		})
	}
	for id, times := range calSeasons {
		slices.SortFunc(times, func(a, b time.Time) int { return a.Compare(b) })
		tier, earned := highestTier(len(times), times, veteranTiers)
		if tier > 0 {
			add(id, "", Achievement{
				Code:     AchSeasonVeteran,
				Category: CatMilestone,
				Tier:     tier,
				Value:    float64(len(times)),
				EarnedAt: earned,
			})
		}
	}
	for id, times := range allGames {
		slices.SortFunc(times, func(a, b time.Time) int { return a.Compare(b) })
		tier, earned := highestTier(len(times), times, gameTiers)
		if tier > 0 {
			add(id, "", Achievement{
				Code:     AchGamesMilestone,
				Category: CatMilestone,
				Tier:     tier,
				Value:    float64(len(times)),
				EarnedAt: earned,
			})
		}
	}

	for name := range out {
		sortAchievements(out[name])
	}
	return out
}

func awardModeSpecific(
	season AchievementSeasonInput,
	byMode map[MatchMode][]FinishedMatch,
	boards map[MatchMode]SeasonStandings,
	calByMode map[MatchMode]map[int64]StandingRow,
	deleted string,
	awardedAt time.Time,
	add func(int64, string, Achievement),
) {
	for _, mode := range indivModes {
		cal := calByMode[mode]
		if len(cal) < minCalibratedPlayers {
			continue
		}
		target := CalibrationThresholdForMode(mode)
		for id, r := range cal {
			if r.Losses == 0 && r.Wins >= target {
				add(id, r.Name, Achievement{
					Code:       AchInvincible,
					Category:   CatSeasonAward,
					SeasonSlug: season.Slug,
					SeasonName: season.Name,
					Mode:       string(mode),
					Value:      float64(r.Wins),
					FieldSize:  len(cal),
					EarnedAt:   awardedAt,
				})
			}
		}

		bestScore := math.Inf(-1)
		type scoreEntry struct {
			id   int64
			name string
		}
		var winners []scoreEntry
		seen := make(map[int64]bool)
		for _, m := range byMode[mode] {
			for _, p := range m.Players {
				if isDeleted(p.Name, deleted) || p.Score == nil {
					continue
				}
				if isRuledForfeit(m, p) {
					continue
				}
				sc := float64(*p.Score)
				if sc > bestScore {
					bestScore = sc
					winners = []scoreEntry{{p.PlayerID, p.Name}}
					clear(seen)
					seen[p.PlayerID] = true
				} else if sc == bestScore && !seen[p.PlayerID] {
					winners = append(winners, scoreEntry{p.PlayerID, p.Name})
					seen[p.PlayerID] = true
				}
			}
		}
		for _, w := range winners {
			add(w.id, w.name, Achievement{
				Code:       AchCultureKing,
				Category:   CatSeasonAward,
				SeasonSlug: season.Slug,
				SeasonName: season.Name,
				Mode:       string(mode),
				Value:      bestScore,
				FieldSize:  len(cal),
				EarnedAt:   awardedAt,
			})
		}

		if mode == Match2v2 {
			awardBestRandomPartner(season, byMode[mode], len(cal), deleted, awardedAt, add)
		}
	}
	_ = boards
}

func awardBestRandomPartner(
	season AchievementSeasonInput,
	matches []FinishedMatch,
	cal2v2 int,
	deleted string,
	awardedAt time.Time,
	add func(int64, string, Achievement),
) {
	type rec struct {
		name  string
		games int
		wins  float64
	}
	stats := make(map[int64]*rec)
	for _, m := range matches {
		t1, t2 := split2v2Teams(m.Players)
		if len(t1) != 2 || len(t2) != 2 {
			continue
		}
		s1, s2 := team2v2Scores(m)
		for _, side := range []struct {
			players []FinishedPlayer
			score   float64
		}{{t1, s1}, {t2, s2}} {
			if side.players[0].IsFixedPair && side.players[1].IsFixedPair {
				continue
			}
			for _, p := range side.players {
				if isDeleted(p.Name, deleted) {
					continue
				}
				r := stats[p.PlayerID]
				if r == nil {
					r = &rec{name: p.Name}
					stats[p.PlayerID] = r
				}
				r.games++
				r.wins += side.score
			}
		}
	}
	var eligible []int64
	var gameCounts []int
	for id, r := range stats {
		if r.games >= 3 {
			eligible = append(eligible, id)
			gameCounts = append(gameCounts, r.games)
		}
	}
	if len(eligible) < 2 {
		return
	}
	slices.SortFunc(gameCounts, func(a, b int) int { return cmp.Compare(b, a) })
	topN := max(2, int(math.Ceil(0.30*float64(len(gameCounts)))))
	minGames := max(3, gameCounts[min(topN, len(gameCounts))-1])
	bestWR := -1.0
	var winners []int64
	for _, id := range eligible {
		r := stats[id]
		if r.games < minGames {
			continue
		}
		wr := r.wins / float64(r.games)
		if wr > bestWR+0.0005 {
			bestWR = wr
			winners = []int64{id}
		} else if math.Abs(wr-bestWR) <= 0.0005 {
			winners = append(winners, id)
		}
	}
	for _, id := range winners {
		add(id, stats[id].name, Achievement{
			Code:       AchBestRandomPartner,
			Category:   CatSeasonAward,
			SeasonSlug: season.Slug,
			SeasonName: season.Name,
			Mode:       "2v2",
			Value:      round1(bestWR * 100),
			Threshold:  minGames,
			FieldSize:  cal2v2,
			EarnedAt:   awardedAt,
		})
	}
}

func awardSeasonWide(
	season AchievementSeasonInput,
	sIdx int,
	matches []FinishedMatch,
	boards map[MatchMode]SeasonStandings,
	calByMode map[MatchMode]map[int64]StandingRow,
	seasonCal map[int64]time.Time,
	everCal map[int64]bool,
	lastCalRating map[int64]map[string]float64,
	deleted string,
	awardedAt time.Time,
	add func(int64, string, Achievement),
) {
	field := len(seasonCal)
	if field < minCalibratedPlayers {
		return
	}

	type playerStats struct {
		name      string
		games     int
		wins      int
		draws     int
		losses    int
		curStreak int
		maxStreak int
		days      map[string]int
		opps      map[int64]bool
		isoWeeks  map[int]bool
	}
	pstats := make(map[int64]*playerStats)
	getStats := func(p FinishedPlayer) *playerStats {
		s := pstats[p.PlayerID]
		if s == nil {
			s = &playerStats{
				name:     p.Name,
				days:     make(map[string]int),
				opps:     make(map[int64]bool),
				isoWeeks: make(map[int]bool),
			}
			pstats[p.PlayerID] = s
		}
		return s
	}

	for _, m := range matches {
		outcomes := matchOutrightOutcomes(m)
		dayKey := m.FinishedAt.UTC().Format("2006-01-02")
		y, w := m.FinishedAt.UTC().ISOWeek()
		weekKey := y*100 + w
		for _, p := range m.Players {
			if isDeleted(p.Name, deleted) {
				continue
			}
			s := getStats(p)
			s.games++
			s.days[dayKey]++
			s.isoWeeks[weekKey] = true
			for _, opp := range m.Players {
				if opp.PlayerID == p.PlayerID || isDeleted(opp.Name, deleted) {
					continue
				}
				if m.Mode == Match2v2 && opp.Team == p.Team {
					continue
				}
				s.opps[opp.PlayerID] = true
			}
			switch outcomes[p.PlayerID] {
			case 1:
				s.wins++
				s.curStreak++
				if s.curStreak > s.maxStreak {
					s.maxStreak = s.curStreak
				}
			case 0:
				s.draws++
				s.curStreak = 0
			default:
				s.losses++
				s.curStreak = 0
			}
		}
	}

	awardMax(pstats, 1, func(s *playerStats) int { return s.games }, func(id int64, s *playerStats, v int) {
		add(id, s.name, Achievement{Code: AchMostGames, Category: CatSeasonAward, SeasonSlug: season.Slug, SeasonName: season.Name, Value: float64(v), FieldSize: field, EarnedAt: awardedAt})
	})
	awardMax(pstats, 3, func(s *playerStats) int { return s.maxStreak }, func(id int64, s *playerStats, v int) {
		add(id, s.name, Achievement{Code: AchBiggestWinstreak, Category: CatSeasonAward, SeasonSlug: season.Slug, SeasonName: season.Name, Value: float64(v), FieldSize: field, EarnedAt: awardedAt})
	})
	awardMax(pstats, 2, func(s *playerStats) int { return longestDayStreak(s.days) }, func(id int64, s *playerStats, v int) {
		add(id, s.name, Achievement{Code: AchMostConsecutiveDays, Category: CatSeasonAward, SeasonSlug: season.Slug, SeasonName: season.Name, Value: float64(v), FieldSize: field, EarnedAt: awardedAt})
	})
	awardMax(pstats, 4, func(s *playerStats) int { return len(s.opps) }, func(id int64, s *playerStats, v int) {
		add(id, s.name, Achievement{Code: AchMostUniqueOpponents, Category: CatSeasonAward, SeasonSlug: season.Slug, SeasonName: season.Name, Value: float64(v), FieldSize: field, EarnedAt: awardedAt})
	})
	awardMax(pstats, 3, func(s *playerStats) int { return busiestDayCount(s.days) }, func(id int64, s *playerStats, v int) {
		add(id, s.name, Achievement{Code: AchMarathoner, Category: CatSeasonAward, SeasonSlug: season.Slug, SeasonName: season.Name, Value: float64(v), FieldSize: field, EarnedAt: awardedAt})
	})

	calGamesList := make([]int, 0, field)
	for id := range seasonCal {
		if s := pstats[id]; s != nil {
			calGamesList = append(calGamesList, s.games)
		}
	}
	if len(calGamesList) >= 2 {
		slices.SortFunc(calGamesList, func(a, b int) int { return cmp.Compare(b, a) })
		topN := max(2, int(math.Ceil(0.30*float64(len(calGamesList)))))
		minGames := max(5, calGamesList[min(topN, len(calGamesList))-1])
		bestWR := -1.0
		var wrWinners []int64
		for id := range seasonCal {
			s := pstats[id]
			if s == nil || s.games < minGames {
				continue
			}
			wr := (float64(s.wins) + 0.5*float64(s.draws)) / float64(s.games)
			if wr > bestWR+0.0005 {
				bestWR = wr
				wrWinners = []int64{id}
			} else if math.Abs(wr-bestWR) <= 0.0005 {
				wrWinners = append(wrWinners, id)
			}
		}
		for _, id := range wrWinners {
			add(id, pstats[id].name, Achievement{
				Code:       AchHighestWinRate,
				Category:   CatSeasonAward,
				SeasonSlug: season.Slug,
				SeasonName: season.Name,
				Value:      round1(bestWR * 100),
				Threshold:  minGames,
				FieldSize:  field,
				EarnedAt:   awardedAt,
			})
		}
	}

	modesCal := make(map[int64]int)
	shieldEarned := make(map[int64]int)
	shieldNames := make(map[int64]string)
	for _, mode := range indivModes {
		for id, r := range calByMode[mode] {
			modesCal[id]++
			shieldNames[id] = r.Name
		}
		for _, r := range boards[mode].Individual {
			shieldEarned[r.PlayerID] += r.UpsetShieldEarned
			shieldNames[r.PlayerID] = r.Name
		}
	}
	bestModes := 1
	var modeWinners []int64
	for id, c := range modesCal {
		if c < 2 {
			continue
		}
		if c > bestModes {
			bestModes = c
			modeWinners = []int64{id}
		} else if c == bestModes {
			modeWinners = append(modeWinners, id)
		}
	}
	for _, id := range modeWinners {
		add(id, shieldNames[id], Achievement{
			Code:       AchAllRounder,
			Category:   CatSeasonAward,
			SeasonSlug: season.Slug,
			SeasonName: season.Name,
			Value:      float64(bestModes),
			FieldSize:  field,
			EarnedAt:   awardedAt,
		})
	}

	bestShield := 2
	var shieldWinners []int64
	for id, c := range shieldEarned {
		if c < 3 {
			continue
		}
		if c > bestShield {
			bestShield = c
			shieldWinners = []int64{id}
		} else if c == bestShield {
			shieldWinners = append(shieldWinners, id)
		}
	}
	for _, id := range shieldWinners {
		add(id, shieldNames[id], Achievement{
			Code:       AchBulwark,
			Category:   CatSeasonAward,
			SeasonSlug: season.Slug,
			SeasonName: season.Name,
			Value:      float64(bestShield),
			FieldSize:  field,
			EarnedAt:   awardedAt,
		})
	}

	for id := range seasonCal {
		s := pstats[id]
		if s == nil || len(s.isoWeeks) < 3 {
			continue
		}
		clean := true
		for _, mode := range indivModes {
			if r, ok := calByMode[mode][id]; ok {
				if r.InactivityTier > 0 || r.MaxInactivityTier > 0 {
					clean = false
					break
				}
			}
		}
		if clean {
			add(id, s.name, Achievement{
				Code:       AchIronman,
				Category:   CatSeasonAward,
				SeasonSlug: season.Slug,
				SeasonName: season.Name,
				Value:      float64(len(s.isoWeeks)),
				FieldSize:  field,
				EarnedAt:   awardedAt,
			})
		}
	}

	awardGiantSlayer(season, matches, boards, calByMode, deleted, field, awardedAt, add)

	if sIdx > 0 {
		awardBestNewcomer(season, boards, calByMode, seasonCal, everCal, field, awardedAt, add)
		awardMostImproved(season, calByMode, lastCalRating, field, awardedAt, add)
	}
}

func awardGiantSlayer(
	season AchievementSeasonInput,
	matches []FinishedMatch,
	boards map[MatchMode]SeasonStandings,
	calByMode map[MatchMode]map[int64]StandingRow,
	deleted string,
	field int,
	awardedAt time.Time,
	add func(int64, string, Achievement),
) {
	bestE := 0.50
	type gsWinner struct {
		id   int64
		name string
		mode string
		e    float64
	}
	var winners []gsWinner
	for _, m := range matches {
		cal := calByMode[m.Mode]
		if len(cal) < minCalibratedPlayers {
			continue
		}
		allCal := true
		for _, p := range m.Players {
			if isDeleted(p.Name, deleted) {
				allCal = false
				break
			}
			if _, ok := cal[p.PlayerID]; !ok {
				allCal = false
				break
			}
		}
		if !allCal {
			continue
		}
		outcomes := matchOutrightOutcomes(m)
		deltas := boards[m.Mode].MatchDeltas
		for _, p := range m.Players {
			if outcomes[p.PlayerID] != 1 {
				continue
			}
			d, ok := deltas[MatchPlayerKey{MatchID: m.MatchID, PlayerID: p.PlayerID}]
			if !ok || d.Provisional || d.ExpectedScore <= 0 || d.ExpectedScore >= 0.50 {
				continue
			}
			if d.ExpectedScore < bestE-0.001 {
				bestE = d.ExpectedScore
				winners = []gsWinner{{p.PlayerID, p.Name, string(m.Mode), d.ExpectedScore}}
			} else if math.Abs(d.ExpectedScore-bestE) <= 0.001 {
				winners = append(winners, gsWinner{p.PlayerID, p.Name, string(m.Mode), d.ExpectedScore})
			}
		}
	}
	for _, w := range winners {
		add(w.id, w.name, Achievement{
			Code:       AchGiantSlayer,
			Category:   CatSeasonAward,
			SeasonSlug: season.Slug,
			SeasonName: season.Name,
			Mode:       w.mode,
			Value:      round1(w.e * 100),
			FieldSize:  field,
			EarnedAt:   awardedAt,
		})
	}
}

func awardBestNewcomer(
	season AchievementSeasonInput,
	boards map[MatchMode]SeasonStandings,
	calByMode map[MatchMode]map[int64]StandingRow,
	seasonCal map[int64]time.Time,
	everCal map[int64]bool,
	field int,
	awardedAt time.Time,
	add func(int64, string, Achievement),
) {
	type cand struct {
		id     int64
		name   string
		mode   string
		rank   int
		cons   float64
		isOver bool
	}
	var cands []cand
	for id := range seasonCal {
		if everCal[id] {
			continue
		}
		if len(calByMode[MatchOverall]) >= minCalibratedPlayers {
			if r, ok := calByMode[MatchOverall][id]; ok && r.Rank > 0 {
				cands = append(cands, cand{id, r.Name, string(MatchOverall), r.Rank, r.ConservativeRating, true})
				continue
			}
		}
		var best *cand
		for _, mode := range indivModes {
			if len(calByMode[mode]) < minCalibratedPlayers {
				continue
			}
			r, ok := calByMode[mode][id]
			if !ok || r.Rank <= 0 {
				continue
			}
			c := cand{id, r.Name, string(mode), r.Rank, r.ConservativeRating, false}
			if best == nil || c.rank < best.rank || (c.rank == best.rank && c.cons > best.cons) {
				cp := c
				best = &cp
			}
		}
		if best != nil {
			cands = append(cands, *best)
		}
	}
	if len(cands) == 0 {
		return
	}
	slices.SortFunc(cands, func(a, b cand) int {
		if a.isOver != b.isOver {
			if a.isOver {
				return -1
			}
			return 1
		}
		if c := cmp.Compare(a.rank, b.rank); c != 0 {
			return c
		}
		return cmp.Compare(b.cons, a.cons)
	})
	w := cands[0]
	_ = boards
	add(w.id, w.name, Achievement{
		Code:       AchBestNewcomer,
		Category:   CatSeasonAward,
		SeasonSlug: season.Slug,
		SeasonName: season.Name,
		Mode:       w.mode,
		Rank:       w.rank,
		Value:      w.cons,
		FieldSize:  field,
		EarnedAt:   awardedAt,
	})
}

func awardMostImproved(
	season AchievementSeasonInput,
	calByMode map[MatchMode]map[int64]StandingRow,
	lastCalRating map[int64]map[string]float64,
	field int,
	awardedAt time.Time,
	add func(int64, string, Achievement),
) {
	type impWinner struct {
		id   int64
		name string
		mode string
		jump float64
	}
	bestJump := 0.0
	var winners []impWinner
	for _, mode := range allBoardModes {
		cal := calByMode[mode]
		if len(cal) < minCalibratedPlayers {
			continue
		}
		for id, r := range cal {
			prev, ok := lastCalRating[id][string(mode)]
			if !ok {
				continue
			}
			jump := r.ConservativeRating - prev
			if jump <= 0 {
				continue
			}
			if jump > bestJump+0.05 {
				bestJump = jump
				winners = []impWinner{{id, r.Name, string(mode), jump}}
			} else if math.Abs(jump-bestJump) <= 0.05 {
				winners = append(winners, impWinner{id, r.Name, string(mode), jump})
			}
		}
	}
	for _, w := range winners {
		add(w.id, w.name, Achievement{
			Code:       AchMostImproved,
			Category:   CatSeasonAward,
			SeasonSlug: season.Slug,
			SeasonName: season.Name,
			Mode:       w.mode,
			Value:      round1(w.jump),
			FieldSize:  field,
			EarnedAt:   awardedAt,
		})
	}
}

func achievementSealTimes(asOf, startsAt, endsAt time.Time, sealLeadDays int) (effAsOf, sealAt time.Time) {
	if asOf.IsZero() || endsAt.IsZero() {
		return asOf, time.Time{}
	}
	effAsOf = asOf
	if effAsOf.After(endsAt) {
		effAsOf = endsAt
	}
	sealAt = endsAt
	lead := time.Duration(sealLeadDays) * 24 * time.Hour
	if !startsAt.IsZero() && lead > 0 && endsAt.Sub(startsAt) > lead {
		sealAt = endsAt.Add(-lead)
	}
	return effAsOf, sealAt
}

func rerankStandings(ind []StandingRow, pairs []PairStandingRow) {
	rank := 0
	for i := range ind {
		if !ind[i].Provisional {
			rank++
			ind[i].Rank = rank
		} else {
			ind[i].Rank = 0
		}
	}
	rank = 0
	for i := range pairs {
		if !pairs[i].Provisional {
			rank++
			pairs[i].Rank = rank
		} else {
			pairs[i].Rank = 0
		}
	}
}

func podiumOrTop10(rank, field int, season AchievementSeasonInput, mode, partner, teamName string, earnedAt time.Time) (Achievement, bool) {
	var code AchievementCode
	switch {
	case rank == 1:
		code = AchSeasonGold
	case rank == 2:
		code = AchSeasonSilver
	case rank == 3:
		code = AchSeasonBronze
	case rank <= 10 && field >= minTop10Field:
		code = AchSeasonTop10
	default:
		return Achievement{}, false
	}
	return Achievement{
		Code:       code,
		Category:   CatSeasonResult,
		SeasonSlug: season.Slug,
		SeasonName: season.Name,
		Mode:       mode,
		Rank:       rank,
		FieldSize:  field,
		Partner:    partner,
		TeamName:   teamName,
		EarnedAt:   earnedAt,
	}, true
}

func matchOutrightOutcomes(m FinishedMatch) map[int64]int {
	res := make(map[int64]int, len(m.Players))
	if m.Mode == Match2v2 {
		t1, t2 := split2v2Teams(m.Players)
		s1, s2 := team2v2Scores(m)
		for _, p := range t1 {
			res[p.PlayerID] = scoreToInt(s1)
		}
		for _, p := range t2 {
			res[p.PlayerID] = scoreToInt(s2)
		}
		return res
	}
	keys := make([]int, len(m.Players))
	minKey := math.MaxInt
	for i, p := range m.Players {
		k := effectiveRankKey(p, m.RulingForfeitPlayerID)
		keys[i] = k
		if k < minKey {
			minKey = k
		}
	}
	tied := 0
	for _, k := range keys {
		if k == minKey {
			tied++
		}
	}
	for i, p := range m.Players {
		if keys[i] == minKey {
			if tied == 1 {
				res[p.PlayerID] = 1
			} else {
				res[p.PlayerID] = 0
			}
		} else {
			res[p.PlayerID] = -1
		}
	}
	return res
}

func scoreToInt(s float64) int {
	if s > 0.5 {
		return 1
	}
	if s < 0.5 {
		return -1
	}
	return 0
}

func split2v2Teams(players []FinishedPlayer) (t1, t2 []FinishedPlayer) {
	for _, p := range players {
		if p.Team == 1 {
			t1 = append(t1, p)
		} else if p.Team == 2 {
			t2 = append(t2, p)
		}
	}
	return t1, t2
}

func team2v2Scores(m FinishedMatch) (float64, float64) {
	raw := make([]PlayerResult, len(m.Players))
	for i, p := range m.Players {
		raw[i] = PlayerResult{PlayerID: p.PlayerID, Team: p.Team, Result: p.Result, Score: p.Score}
	}
	outcome := Score2v2(raw).Outcome
	if m.RulingForfeitTeam != nil {
		if *m.RulingForfeitTeam == 1 {
			outcome = OutcomeTeam2Win
		} else {
			outcome = OutcomeTeam1Win
		}
	}
	switch outcome {
	case OutcomeTeam1Win:
		return 1.0, 0.0
	case OutcomeTeam2Win:
		return 0.0, 1.0
	default:
		return 0.5, 0.5
	}
}

func isRuledForfeit(m FinishedMatch, p FinishedPlayer) bool {
	if m.RulingForfeitPlayerID != nil && p.PlayerID == *m.RulingForfeitPlayerID {
		return true
	}
	if m.RulingForfeitTeam != nil && p.Team == *m.RulingForfeitTeam {
		return true
	}
	return false
}

func isDeleted(name, deleted string) bool {
	return deleted != "" && name == deleted
}

func lookupTeamName(names map[string]string, a, b string) string {
	if len(names) == 0 {
		return ""
	}
	la, lb := strings.ToLower(a), strings.ToLower(b)
	if la > lb {
		la, lb = lb, la
	}
	return names[la+"\x00"+lb]
}

func longestDayStreak(days map[string]int) int {
	if len(days) == 0 {
		return 0
	}
	parsed := make([]time.Time, 0, len(days))
	for d := range days {
		t, err := time.Parse("2006-01-02", d)
		if err == nil {
			parsed = append(parsed, t)
		}
	}
	slices.SortFunc(parsed, func(a, b time.Time) int { return a.Compare(b) })
	best, cur := 0, 0
	for i, t := range parsed {
		if i > 0 && t.Sub(parsed[i-1]) == 24*time.Hour {
			cur++
		} else {
			cur = 1
		}
		if cur > best {
			best = cur
		}
	}
	return best
}

func busiestDayCount(days map[string]int) int {
	best := 0
	for _, c := range days {
		if c > best {
			best = c
		}
	}
	return best
}

func highestTier(count int, times []time.Time, tiers []int) (int, time.Time) {
	best := 0
	var earned time.Time
	for _, t := range tiers {
		if count >= t {
			best = t
			earned = times[t-1]
		}
	}
	return best, earned
}

func awardMax[T any](stats map[int64]*T, minVal int, val func(*T) int, emit func(int64, *T, int)) {
	best := minVal - 1
	var winners []int64
	for id, s := range stats {
		v := val(s)
		if v < minVal {
			continue
		}
		if v > best {
			best = v
			winners = []int64{id}
		} else if v == best {
			winners = append(winners, id)
		}
	}
	for _, id := range winners {
		emit(id, stats[id], best)
	}
}

func categoryOrder(c AchievementCategory) int {
	switch c {
	case CatSeasonResult:
		return 0
	case CatSeasonAward:
		return 1
	default:
		return 2
	}
}

func sortAchievements(list []Achievement) {
	slices.SortFunc(list, func(a, b Achievement) int {
		if c := b.EarnedAt.Compare(a.EarnedAt); c != 0 {
			return c
		}
		if c := cmp.Compare(categoryOrder(a.Category), categoryOrder(b.Category)); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Rank, b.Rank); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Code, b.Code); c != 0 {
			return c
		}
		return cmp.Compare(a.Mode, b.Mode)
	})
}
