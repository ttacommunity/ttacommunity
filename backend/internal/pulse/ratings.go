// Pluggable season rating engines for TTA Pulse: RB48 team Glicko-2 with 5-game
// retrospective calibration, conservative ranking (r - 3*RD), non-linear weekly
// inactivity RD drift, provisional opponent ranges, and pairwise Elo fallback.
package pulse

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"
)

const (
	// CalibrationThreshold is the default number of games before a player is ranked (Overall, 1v1, 2v2).
	CalibrationThreshold = 5
	// CalibrationThreshold3p is the calibration game count for 3p tables.
	CalibrationThreshold3p = 4
	// CalibrationThreshold4p is the calibration game count for 4p tables.
	CalibrationThreshold4p = 3
	// SeasonSealLeadTime is how long before season end remaining uncalibrated players are finalized.
	SeasonSealLeadTime = 14 * 24 * time.Hour
	// ConservativeMultiplier is the RD penalty factor for leaderboard ranking (r - 3*RD).
	ConservativeMultiplier = 3.0
	// MaxInactivityTier is the default maximum inactivity penalty tier (Overall, 1v1, 2v2).
	MaxInactivityTier = 5
	// MaxInactivityTierFFA is the lower maximum inactivity tier for less populated 3p and 4p tracks.
	MaxInactivityTierFFA = 3
)

// CalibrationThresholdForMode returns 3 for 4p, 4 for 3p, and 5 for overall/1v1/2v2.
func CalibrationThresholdForMode(mode MatchMode) int {
	switch mode {
	case Match4p:
		return CalibrationThreshold4p
	case Match3p:
		return CalibrationThreshold3p
	default:
		return CalibrationThreshold
	}
}

// MaxInactivityTierForMode returns 3 for 3p/4p and 5 for overall/1v1/2v2.
func MaxInactivityTierForMode(mode MatchMode) int {
	if mode == Match3p || mode == Match4p {
		return MaxInactivityTierFFA
	}
	return MaxInactivityTier
}

// inactivityPenaltyPoints maps inactivity tier 0..5 to conservative ranking penalty points.
// Scales non-linearly (roughly 3x our dampened weekly curve) without altering true Glicko-2 RD.
var inactivityPenaltyPoints = [MaxInactivityTier + 1]float64{0, 15, 55, 120, 215, 350}

// InactivityPenaltyForTier returns the ranking point penalty for inactivity tier 0..5.
func InactivityPenaltyForTier(tier int) float64 {
	if tier <= 0 {
		return 0
	}
	if tier >= MaxInactivityTier {
		return inactivityPenaltyPoints[MaxInactivityTier]
	}
	return inactivityPenaltyPoints[tier]
}

// FinishedPlayer holds one player's finished result in a completed Pulse match.
type FinishedPlayer struct {
	PlayerID    int64
	Name        string
	Team        int
	IsFixedPair bool
	Result      string
	Standing    *int
	Score       *int
}

// FinishedMatch holds the immutable match facts and any moderator pact ruling.
type FinishedMatch struct {
	MatchID               int64
	Mode                  MatchMode
	FinishedAt            time.Time
	RulingForfeitTeam     *int
	RulingForfeitPlayerID *int64
	Players               []FinishedPlayer
}

// MatchPlayerKey identifies one player's seat outcome in a finished match.
type MatchPlayerKey struct {
	MatchID  int64
	PlayerID int64
}

// MatchDelta holds one player's rating change in a finished match and whether
// any participant in that match is still uncalibrated (< 5 games).
type MatchDelta struct {
	Delta       float64
	Provisional bool
}

// StandingRow is one player's seasonal ranking entry.
type StandingRow struct {
	Rank               int
	PlayerID           int64
	Name               string
	Rating             float64
	RD                 *float64
	ConservativeRating float64
	InactivityTier     int
	InactivityPenalty  float64
	Provisional        bool
	CalibrationGames   int
	CalibrationTarget  int
	RangeLow           *float64
	RangeHigh          *float64
	RawRangeLow        *float64
	RawRangeHigh       *float64
	Games              int
	Wins               int
	Draws              int
	Losses             int
}

// PairStandingRow is one fixed 2v2 pair's seasonal ranking entry.
type PairStandingRow struct {
	Rank               int
	PlayerA            string
	PlayerB            string
	Rating             float64
	RD                 *float64
	ConservativeRating float64
	InactivityTier     int
	InactivityPenalty  float64
	Provisional        bool
	CalibrationGames   int
	CalibrationTarget  int
	Games              int
	Wins               int
	Draws              int
	Losses             int
}

// SeasonStandings holds individual rankings, fixed-pair rankings, and per-match rating deltas.
type SeasonStandings struct {
	Model              string
	Individual         []StandingRow
	Pairs              []PairStandingRow
	MatchDeltas        map[MatchPlayerKey]MatchDelta
	CalibratedCount    int
	CalibrationTarget  int
	ConservativeFactor float64
	MaxInactivityTier  int
}

// RatingEngine computes seasonal standings from a chronologically ordered slice of finished matches.
type RatingEngine interface {
	Name() string
	Rate(matches []FinishedMatch) SeasonStandings
	RateAt(matches []FinishedMatch, asOf time.Time) SeasonStandings
	RateSeason(matches []FinishedMatch, asOf time.Time, seasonEnded bool) SeasonStandings
	RateMode(mode MatchMode, matches []FinishedMatch, asOf time.Time, seasonEnded bool) SeasonStandings
}

// NewRatingEngine returns the RatingEngine for model ("elo" or "glicko2", defaulting to Glicko-2).
func NewRatingEngine(model string) RatingEngine {
	switch strings.ToLower(strings.TrimSpace(model)) {
	case "elo":
		return &eloEngine{}
	default:
		return &glicko2Engine{}
	}
}

type ratingState struct {
	id             int64
	name           string
	nameB          string
	rating         float64
	rd             float64
	vol            float64
	games          int
	wins           int
	draws          int
	losses         int
	hasRD          bool
	lastPlayed     time.Time
	inactivityTier int
}

type priorSnapshot struct {
	rating float64
	rd     float64
	vol    float64
}

type pairKey struct {
	low, high int64
}

func canonicalPair(a, b FinishedPlayer) (pairKey, string, string) {
	if a.PlayerID < b.PlayerID {
		return pairKey{a.PlayerID, b.PlayerID}, a.Name, b.Name
	}
	return pairKey{b.PlayerID, a.PlayerID}, b.Name, a.Name
}

// --- Elo Engine ---

type eloEngine struct{}

func (e *eloEngine) Name() string { return "elo" }

func (e *eloEngine) Rate(matches []FinishedMatch) SeasonStandings {
	return e.RateAt(matches, time.Time{})
}

func (e *eloEngine) RateAt(matches []FinishedMatch, asOf time.Time) SeasonStandings {
	return e.RateSeason(matches, asOf, false)
}

func (e *eloEngine) RateSeason(matches []FinishedMatch, asOf time.Time, seasonEnded bool) SeasonStandings {
	return e.RateMode(Match1v1, matches, asOf, seasonEnded)
}

func (e *eloEngine) RateMode(mode MatchMode, matches []FinishedMatch, _ time.Time, _ bool) SeasonStandings {
	maxTier := MaxInactivityTierForMode(mode)
	calTarget := CalibrationThresholdForMode(mode)
	pass := runPass(false, matches, updateElo, nil, nil, nil, nil, false, maxTier, calTarget)
	return buildStandings("elo", pass, nil, nil, time.Time{}, maxTier, calTarget)
}

func updateElo(st *ratingState, opps []oppOutcome) {
	if len(opps) == 0 {
		return
	}
	const kFactor = 32.0
	scale := kFactor / float64(len(opps))
	var delta float64
	for _, o := range opps {
		exp := 1.0 / (1.0 + math.Pow(10, (o.rating-st.rating)/400.0))
		delta += scale * (o.score - exp)
	}
	st.rating += delta
}

// --- RB48 Team Glicko-2 Engine ---

type glicko2Engine struct{}

func (g *glicko2Engine) Name() string { return "glicko2" }

func (g *glicko2Engine) Rate(matches []FinishedMatch) SeasonStandings {
	return g.RateAt(matches, time.Time{})
}

func (g *glicko2Engine) RateAt(matches []FinishedMatch, asOf time.Time) SeasonStandings {
	return g.RateSeason(matches, asOf, false)
}

func (g *glicko2Engine) RateSeason(matches []FinishedMatch, asOf time.Time, seasonEnded bool) SeasonStandings {
	return g.RateMode(Match1v1, matches, asOf, seasonEnded)
}

func (g *glicko2Engine) RateMode(mode MatchMode, matches []FinishedMatch, asOf time.Time, seasonEnded bool) SeasonStandings {
	maxTier := MaxInactivityTierForMode(mode)
	calTarget := CalibrationThresholdForMode(mode)
	// Pass 1 (Discovery): chronological run from default priors; snapshots each
	// player's and fixed pair's latent skill at their calTarget-th game.
	pass1 := runPass(true, matches, updateGlicko2, nil, nil, nil, nil, true, maxTier, calTarget)

	// In the final 2 weeks of a season (seasonEnded == true), finalize every remaining
	// uncalibrated player at their current game count so the closing title race has no pending swings.
	indivPriors := pass1.calibratedIndiv
	pairPriors := pass1.calibratedPairs
	if seasonEnded {
		indivPriors = make(map[int64]priorSnapshot, len(pass1.indiv))
		for id, st := range pass1.indiv {
			if pr, ok := pass1.calibratedIndiv[id]; ok {
				indivPriors[id] = pr
			} else if st.games > 0 {
				indivPriors[id] = priorSnapshot{rating: st.rating, rd: st.rd, vol: st.vol}
			}
		}
		pairPriors = make(map[pairKey]priorSnapshot, len(pass1.pairs))
		for k, st := range pass1.pairs {
			if pr, ok := pass1.calibratedPairs[k]; ok {
				pairPriors[k] = pr
			} else if st.games > 0 {
				pairPriors[k] = priorSnapshot{rating: st.rating, rd: st.rd, vol: st.vol}
			}
		}
	}

	// Pass 2: calibrated entities load their Pass-1 prior from game 1, stay frozen
	// during their calibration window (1..calTarget), and update dynamically afterward.
	pass2 := runPass(true, matches, updateGlicko2, indivPriors, pairPriors, nil, pass1.deltas, false, maxTier, calTarget)

	// Identify players still uncalibrated (< calTarget games before the 2-week cutoff).
	uncalPlayers := make(map[int64]*ratingState)
	if !seasonEnded {
		for id, st := range pass1.indiv {
			if st.games < calTarget {
				uncalPlayers[id] = st
			}
		}
	}
	var lowPass, highPass *passResult
	if len(uncalPlayers) > 0 {
		lowOverrides := make(map[int64]priorSnapshot, len(uncalPlayers))
		highOverrides := make(map[int64]priorSnapshot, len(uncalPlayers))
		for id, st := range uncalPlayers {
			lo := math.Max(1000, math.Min(2000, st.rating-st.rd))
			hi := math.Max(1000, math.Min(2000, st.rating+st.rd))
			lowOverrides[id] = priorSnapshot{rating: lo, rd: 120, vol: 0.06}
			highOverrides[id] = priorSnapshot{rating: hi, rd: 120, vol: 0.06}
		}
		lp := runPass(true, matches, updateGlicko2, indivPriors, pairPriors, lowOverrides, nil, false, maxTier, calTarget)
		hp := runPass(true, matches, updateGlicko2, indivPriors, pairPriors, highOverrides, nil, false, maxTier, calTarget)
		lowPass, highPass = &lp, &hp
	}

	return buildStandings("glicko2", pass2, lowPass, highPass, asOf, maxTier, calTarget)
}

const (
	glickoScale = 173.7178
	glickoTau   = 0.5
	glickoEps   = 1e-6
)

func glickoG(phi float64) float64 {
	return 1.0 / math.Sqrt(1.0+3.0*phi*phi/(math.Pi*math.Pi))
}

// advanceInactivityTier adds one tier per full idle week elapsed between from and to (capped at maxTier).
func advanceInactivityTier(tier int, from, to time.Time, maxTier int) int {
	if from.IsZero() || to.IsZero() || !to.After(from) {
		return tier
	}
	weeks := int(to.Sub(from) / (7 * 24 * time.Hour))
	if weeks <= 0 {
		return tier
	}
	next := tier + weeks
	if next > maxTier {
		return maxTier
	}
	return next
}

// recordActivity updates a player's inactivity tier when playing a match at finishedAt:
// first adds +1 tier per full idle week since their previous match, then reduces tier by 1 for playing.
func recordActivity(st *ratingState, finishedAt time.Time, maxTier int) {
	if !finishedAt.IsZero() {
		if !st.lastPlayed.IsZero() && finishedAt.After(st.lastPlayed) {
			st.inactivityTier = advanceInactivityTier(st.inactivityTier, st.lastPlayed, finishedAt, maxTier)
		}
		if st.inactivityTier > 0 {
			st.inactivityTier--
		}
		if finishedAt.After(st.lastPlayed) {
			st.lastPlayed = finishedAt
		}
	}
}

func updateGlicko2(st *ratingState, opps []oppOutcome) {
	if len(opps) == 0 {
		return
	}
	mu := (st.rating - 1500.0) / glickoScale
	phi := st.rd / glickoScale
	sigma := st.vol

	var vInv, deltaSum float64
	for _, o := range opps {
		muJ := (o.rating - 1500.0) / glickoScale
		phiJ := o.rd / glickoScale
		g := glickoG(phiJ)
		teamScale := o.teamScale
		if teamScale == 0 {
			teamScale = 1.0
		}
		weight := o.weight
		if weight == 0 {
			weight = 1.0
		}
		e := 1.0 / (1.0 + math.Exp(-teamScale*g*(mu-muJ)))
		vInv += weight * g * g * e * (1.0 - e)
		deltaSum += weight * g * (o.score - e)
	}
	if vInv <= 0 {
		return
	}
	v := 1.0 / vInv
	delta := v * deltaSum

	// Illinois algorithm for new volatility sigma'.
	a := math.Log(sigma * sigma)
	f := func(x float64) float64 {
		ex := math.Exp(x)
		d2 := delta * delta
		p2 := phi * phi
		num := ex * (d2 - p2 - v - ex)
		den := 2.0 * (p2 + v + ex) * (p2 + v + ex)
		return num/den - (x-a)/(glickoTau*glickoTau)
	}
	A := a
	var B float64
	if delta*delta > phi*phi+v {
		B = math.Log(delta*delta - phi*phi - v)
	} else {
		k := 1.0
		for f(a-k*glickoTau) < 0 {
			k++
		}
		B = a - k*glickoTau
	}
	fA, fB := f(A), f(B)
	for math.Abs(B-A) > glickoEps {
		C := A + (A-B)*fA/(fB-fA)
		fC := f(C)
		if fC*fB <= 0 {
			A, fA = B, fB
		} else {
			fA /= 2.0
		}
		B, fB = C, fC
	}
	sigmaPrime := math.Exp(A / 2.0)
	phiStar := math.Sqrt(phi*phi + sigmaPrime*sigmaPrime)
	phiPrime := 1.0 / math.Sqrt(1.0/(phiStar*phiStar)+1.0/v)
	muPrime := mu + phiPrime*phiPrime*deltaSum

	st.rating = 1500.0 + glickoScale*muPrime
	st.rd = math.Max(30.0, glickoScale*phiPrime)
	st.vol = sigmaPrime
}

// --- Shared Match Processing & Two-Pass Runner ---

type oppOutcome struct {
	rating    float64
	rd        float64
	score     float64
	teamScale float64
	weight    float64
}

type passResult struct {
	indiv           map[int64]*ratingState
	pairs           map[pairKey]*ratingState
	calibratedIndiv map[int64]priorSnapshot
	calibratedPairs map[pairKey]priorSnapshot
	deltas          map[MatchPlayerKey]MatchDelta
	facedUncal      map[int64]bool
}

func newRatingState(id int64, name, nameB string, hasRD bool) *ratingState {
	return &ratingState{id: id, name: name, nameB: nameB, rating: 1500, rd: 350, vol: 0.06, hasRD: hasRD}
}

func runPass(
	hasRD bool,
	matches []FinishedMatch,
	updater func(*ratingState, []oppOutcome),
	indivPriors map[int64]priorSnapshot,
	pairPriors map[pairKey]priorSnapshot,
	oppOverrides map[int64]priorSnapshot,
	fallbackDeltas map[MatchPlayerKey]MatchDelta,
	capturePriors bool,
	maxTier int,
	calTarget int,
) passResult {
	res := passResult{
		indiv:           make(map[int64]*ratingState),
		pairs:           make(map[pairKey]*ratingState),
		calibratedIndiv: make(map[int64]priorSnapshot),
		calibratedPairs: make(map[pairKey]priorSnapshot),
		deltas:          make(map[MatchPlayerKey]MatchDelta),
		facedUncal:      make(map[int64]bool),
	}

	getIndiv := func(p FinishedPlayer) *ratingState {
		st, ok := res.indiv[p.PlayerID]
		if !ok {
			st = newRatingState(p.PlayerID, p.Name, "", hasRD)
			if pr, found := indivPriors[p.PlayerID]; found {
				st.rating = pr.rating
				st.rd = pr.rd
				st.vol = pr.vol
			}
			res.indiv[p.PlayerID] = st
		}
		return st
	}
	getPair := func(a, b FinishedPlayer) *ratingState {
		k, na, nb := canonicalPair(a, b)
		st, ok := res.pairs[k]
		if !ok {
			st = newRatingState(0, na, nb, hasRD)
			if pr, found := pairPriors[k]; found {
				st.rating = pr.rating
				st.rd = pr.rd
				st.vol = pr.vol
			}
			res.pairs[k] = st
		}
		return st
	}

	// In Pass 2 (when indivPriors != nil), a calibrated player is frozen during games 1..calTarget.
	indivFrozen := func(st *ratingState) bool {
		if indivPriors == nil {
			return false
		}
		_, hasPrior := indivPriors[st.id]
		return hasPrior && st.games < calTarget
	}
	pairFrozen := func(k pairKey, st *ratingState) bool {
		if pairPriors == nil {
			return false
		}
		_, hasPrior := pairPriors[k]
		return hasPrior && st.games < calTarget
	}

	for _, m := range matches {
		// Record whether any participant in this match lacks a calibrated prior (in Pass 2),
		// and mark each player who faced at least one OTHER uncalibrated participant.
		anyUncal := false
		if indivPriors != nil {
			uncalCount := 0
			for _, p := range m.Players {
				if _, ok := indivPriors[p.PlayerID]; !ok {
					uncalCount++
				}
			}
			anyUncal = uncalCount > 0
			if anyUncal {
				for _, p := range m.Players {
					_, selfCal := indivPriors[p.PlayerID]
					if selfCal || uncalCount > 1 {
						res.facedUncal[p.PlayerID] = true
					}
				}
			}
		}

		if m.Mode == Match2v2 {
			apply2v2Match(m, getIndiv, getPair, updater, indivFrozen, pairFrozen, oppOverrides, capturePriors, anyUncal, fallbackDeltas, maxTier, calTarget, &res)
		} else {
			applyFFAMatch(m, getIndiv, updater, indivFrozen, oppOverrides, capturePriors, anyUncal, fallbackDeltas, maxTier, calTarget, &res)
		}
	}

	return res
}

func buildStandings(
	model string,
	pass passResult,
	lowPass *passResult,
	highPass *passResult,
	asOf time.Time,
	maxTier int,
	calTarget int,
) SeasonStandings {
	indRows := make([]StandingRow, 0, len(pass.indiv))
	calibratedCount := 0
	for _, st := range pass.indiv {
		tier := advanceInactivityTier(st.inactivityTier, st.lastPlayed, asOf, maxTier)
		penalty := InactivityPenaltyForTier(tier)
		var rd *float64
		cons := st.rating - penalty
		if st.hasRD {
			v := round1(st.rd)
			rd = &v
			cons = st.rating - ConservativeMultiplier*st.rd - penalty
		}
		provisional := st.games < calTarget
		if !provisional {
			calibratedCount++
		}
		calGames := st.games
		if calGames > calTarget {
			calGames = calTarget
		}

		var rangeLow, rangeHigh, rawLow, rawHigh *float64
		if st.hasRD && lowPass != nil && highPass != nil && pass.facedUncal[st.id] {
			if lSt, okL := lowPass.indiv[st.id]; okL {
				if hSt, okH := highPass.indiv[st.id]; okH {
					lCons := lSt.rating - ConservativeMultiplier*lSt.rd - penalty
					hCons := hSt.rating - ConservativeMultiplier*hSt.rd - penalty
					cLo := round1(math.Min(lCons, hCons))
					cHi := round1(math.Max(lCons, hCons))
					rLo := round1(math.Min(lSt.rating, hSt.rating))
					rHi := round1(math.Max(lSt.rating, hSt.rating))
					if cHi-cLo >= 0.5 || rHi-rLo >= 0.5 {
						rangeLow, rangeHigh = &cLo, &cHi
						rawLow, rawHigh = &rLo, &rHi
					}
				}
			}
		}

		indRows = append(indRows, StandingRow{
			PlayerID:           st.id,
			Name:               st.name,
			Rating:             round1(st.rating),
			RD:                 rd,
			ConservativeRating: round1(cons),
			InactivityTier:     tier,
			InactivityPenalty:  penalty,
			Provisional:        provisional,
			CalibrationGames:   calGames,
			CalibrationTarget:  calTarget,
			RangeLow:           rangeLow,
			RangeHigh:          rangeHigh,
			RawRangeLow:        rawLow,
			RawRangeHigh:       rawHigh,
			Games:              st.games,
			Wins:               st.wins,
			Draws:              st.draws,
			Losses:             st.losses,
		})
	}
	slices.SortFunc(indRows, func(a, b StandingRow) int {
		if a.Provisional != b.Provisional {
			if !a.Provisional {
				return -1
			}
			return 1
		}
		if c := cmp.Compare(b.ConservativeRating, a.ConservativeRating); c != 0 {
			return c
		}
		if c := cmp.Compare(b.Rating, a.Rating); c != 0 {
			return c
		}
		if c := cmp.Compare(b.Games, a.Games); c != 0 {
			return c
		}
		if c := cmp.Compare(b.Wins, a.Wins); c != 0 {
			return c
		}
		return cmp.Compare(a.Name, b.Name)
	})
	rank := 0
	for i := range indRows {
		if !indRows[i].Provisional {
			rank++
			indRows[i].Rank = rank
		}
	}

	pairRows := make([]PairStandingRow, 0, len(pass.pairs))
	for _, st := range pass.pairs {
		tier := advanceInactivityTier(st.inactivityTier, st.lastPlayed, asOf, maxTier)
		penalty := InactivityPenaltyForTier(tier)
		var rd *float64
		cons := st.rating - penalty
		if st.hasRD {
			v := round1(st.rd)
			rd = &v
			cons = st.rating - ConservativeMultiplier*st.rd - penalty
		}
		provisional := st.games < calTarget
		calGames := st.games
		if calGames > calTarget {
			calGames = calTarget
		}
		pairRows = append(pairRows, PairStandingRow{
			PlayerA:            st.name,
			PlayerB:            st.nameB,
			Rating:             round1(st.rating),
			RD:                 rd,
			ConservativeRating: round1(cons),
			InactivityTier:     tier,
			InactivityPenalty:  penalty,
			Provisional:        provisional,
			CalibrationGames:   calGames,
			CalibrationTarget:  calTarget,
			Games:              st.games,
			Wins:               st.wins,
			Draws:              st.draws,
			Losses:             st.losses,
		})
	}
	slices.SortFunc(pairRows, func(a, b PairStandingRow) int {
		if a.Provisional != b.Provisional {
			if !a.Provisional {
				return -1
			}
			return 1
		}
		if c := cmp.Compare(b.ConservativeRating, a.ConservativeRating); c != 0 {
			return c
		}
		if c := cmp.Compare(b.Rating, a.Rating); c != 0 {
			return c
		}
		if c := cmp.Compare(b.Games, a.Games); c != 0 {
			return c
		}
		return cmp.Compare(a.PlayerA+a.PlayerB, b.PlayerA+b.PlayerB)
	})
	pairRank := 0
	for i := range pairRows {
		if !pairRows[i].Provisional {
			pairRank++
			pairRows[i].Rank = pairRank
		}
	}

	return SeasonStandings{
		Model:              model,
		Individual:         indRows,
		Pairs:              pairRows,
		MatchDeltas:        pass.deltas,
		CalibratedCount:    calibratedCount,
		CalibrationTarget:  calTarget,
		ConservativeFactor: ConservativeMultiplier,
		MaxInactivityTier:  maxTier,
	}
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func applyFFAMatch(
	m FinishedMatch,
	getIndiv func(FinishedPlayer) *ratingState,
	updater func(*ratingState, []oppOutcome),
	frozen func(*ratingState) bool,
	oppOverrides map[int64]priorSnapshot,
	capturePriors bool,
	anyUncal bool,
	fallbackDeltas map[MatchPlayerKey]MatchDelta,
	maxTier int,
	calTarget int,
	res *passResult,
) {
	n := len(m.Players)
	if n < 2 {
		return
	}
	states := make([]*ratingState, n)
	snapRating := make([]float64, n)
	snapRD := make([]float64, n)
	rankKey := make([]int, n)
	for i, p := range m.Players {
		states[i] = getIndiv(p)
		snapRating[i] = states[i].rating
		snapRD[i] = states[i].rd
		if pr, ok := oppOverrides[states[i].id]; ok && states[i].games < calTarget {
			snapRating[i] = pr.rating
			snapRD[i] = pr.rd
		}
		rankKey[i] = effectiveRankKey(p, m.RulingForfeitPlayerID)
	}

	// Dilute 3p/4p pairwise updates by 1/sqrt(n-1) so multiplayer tables do not
	// over-shrink RD compared to 1v1 duels.
	pairWeight := 1.0 / math.Sqrt(float64(n-1))

	minRank := slices.Min(rankKey)
	for i := 0; i < n; i++ {
		var opps []oppOutcome
		for j := 0; j < n; j++ {
			if i == j {
				continue
			}
			score := 0.5
			if rankKey[i] < rankKey[j] {
				score = 1.0
			} else if rankKey[i] > rankKey[j] {
				score = 0.0
			}
			opps = append(opps, oppOutcome{
				rating:    snapRating[j],
				rd:        snapRD[j],
				score:     score,
				teamScale: 1.0,
				weight:    pairWeight,
			})
		}

		key := MatchPlayerKey{MatchID: m.MatchID, PlayerID: states[i].id}
		before := states[i].rating
		isFrozen := frozen(states[i])
		if !isFrozen {
			updater(states[i], opps)
		}
		if isFrozen && fallbackDeltas != nil {
			if fb, ok := fallbackDeltas[key]; ok {
				res.deltas[key] = MatchDelta{Delta: fb.Delta, Provisional: anyUncal}
			}
		} else {
			res.deltas[key] = MatchDelta{Delta: round1(states[i].rating - before), Provisional: anyUncal}
		}

		states[i].games++
		recordActivity(states[i], m.FinishedAt, maxTier)
		if capturePriors && states[i].games == calTarget {
			res.calibratedIndiv[states[i].id] = priorSnapshot{
				rating: states[i].rating,
				rd:     states[i].rd,
				vol:    states[i].vol,
			}
		}

		if rankKey[i] == minRank {
			tiedFirst := 0
			for _, r := range rankKey {
				if r == minRank {
					tiedFirst++
				}
			}
			if tiedFirst == 1 {
				states[i].wins++
			} else {
				states[i].draws++
			}
		} else {
			states[i].losses++
		}
	}
}

func effectiveRankKey(p FinishedPlayer, forfeitPID *int64) int {
	if forfeitPID != nil && p.PlayerID == *forfeitPID {
		return 100
	}
	if p.Result == "timed_out" {
		return 99
	}
	if p.Standing != nil {
		return *p.Standing
	}
	return 50
}

func apply2v2Match(
	m FinishedMatch,
	getIndiv func(FinishedPlayer) *ratingState,
	getPair func(a, b FinishedPlayer) *ratingState,
	updater func(*ratingState, []oppOutcome),
	indivFrozen func(*ratingState) bool,
	pairFrozen func(pairKey, *ratingState) bool,
	oppOverrides map[int64]priorSnapshot,
	capturePriors bool,
	anyUncal bool,
	fallbackDeltas map[MatchPlayerKey]MatchDelta,
	maxTier int,
	calTarget int,
	res *passResult,
) {
	var t1, t2 []FinishedPlayer
	var raw []PlayerResult
	for _, p := range m.Players {
		raw = append(raw, PlayerResult{PlayerID: p.PlayerID, Team: p.Team, Result: p.Result, Score: p.Score})
		if p.Team == 1 {
			t1 = append(t1, p)
		} else if p.Team == 2 {
			t2 = append(t2, p)
		}
	}
	if len(t1) != 2 || len(t2) != 2 {
		return
	}

	outcome := Score2v2(raw).Outcome
	if m.RulingForfeitTeam != nil {
		if *m.RulingForfeitTeam == 1 {
			outcome = OutcomeTeam2Win
		} else {
			outcome = OutcomeTeam1Win
		}
	}

	s1Score, s2Score := 0.5, 0.5
	switch outcome {
	case OutcomeTeam1Win:
		s1Score, s2Score = 1.0, 0.0
	case OutcomeTeam2Win:
		s1Score, s2Score = 0.0, 1.0
	}

	// RB48 team pooling: arithmetic mean rating, quadratic-mean (RMS) team RD.
	t1States := []*ratingState{getIndiv(t1[0]), getIndiv(t1[1])}
	t2States := []*ratingState{getIndiv(t2[0]), getIndiv(t2[1])}
	snapFor := func(st *ratingState) (float64, float64) {
		if pr, ok := oppOverrides[st.id]; ok && st.games < calTarget {
			return pr.rating, pr.rd
		}
		return st.rating, st.rd
	}
	t1R0, t1RD0 := snapFor(t1States[0])
	t1R1, t1RD1 := snapFor(t1States[1])
	t2R0, t2RD0 := snapFor(t2States[0])
	t2R1, t2RD1 := snapFor(t2States[1])
	t1SnapR := [2]float64{t1R0, t1R1}
	t2SnapR := [2]float64{t2R0, t2R1}
	t1SnapRD := [2]float64{t1RD0, t1RD1}
	t2SnapRD := [2]float64{t2RD0, t2RD1}

	t1AvgR := (t1SnapR[0] + t1SnapR[1]) / 2.0
	t2AvgR := (t2SnapR[0] + t2SnapR[1]) / 2.0
	t1QuadRD := math.Sqrt((t1SnapRD[0]*t1SnapRD[0] + t1SnapRD[1]*t1SnapRD[1]) / 2.0)
	t2QuadRD := math.Sqrt((t2SnapRD[0]*t2SnapRD[0] + t2SnapRD[1]*t2SnapRD[1]) / 2.0)

	// RB48 2v2 individual update: sqrt(2) expected-score scaling, and
	// w_match = (1/sqrt(2)) * g(phi_teammate) for Bayesian teammate clarity + dilution.
	sqrt2 := math.Sqrt(2.0)
	invSqrt2 := 1.0 / sqrt2
	updateTeamIndiv := func(team []*ratingState, snapRD [2]float64, oppR, oppRD, score float64) {
		for i, st := range team {
			mateRD := snapRD[1-i]
			wTeam := glickoG(mateRD / glickoScale)
			key := MatchPlayerKey{MatchID: m.MatchID, PlayerID: st.id}
			before := st.rating
			isFrozen := indivFrozen(st)
			if !isFrozen {
				updater(st, []oppOutcome{{
					rating:    oppR,
					rd:        oppRD,
					score:     score,
					teamScale: sqrt2,
					weight:    invSqrt2 * wTeam,
				}})
			}
			if isFrozen && fallbackDeltas != nil {
				if fb, ok := fallbackDeltas[key]; ok {
					res.deltas[key] = MatchDelta{Delta: fb.Delta, Provisional: anyUncal}
				}
			} else {
				res.deltas[key] = MatchDelta{Delta: round1(st.rating - before), Provisional: anyUncal}
			}
			recordWDL(st, score, m.FinishedAt, maxTier)
			if capturePriors && st.games == calTarget {
				res.calibratedIndiv[st.id] = priorSnapshot{rating: st.rating, rd: st.rd, vol: st.vol}
			}
		}
	}

	updateTeamIndiv(t1States, t1SnapRD, t2AvgR, t2QuadRD, s1Score)
	updateTeamIndiv(t2States, t2SnapRD, t1AvgR, t1QuadRD, s2Score)

	// Fixed pairs are rated as atomic N=1 units against the opposing pair or random team average.
	t1Fixed := t1[0].IsFixedPair && t1[1].IsFixedPair
	t2Fixed := t2[0].IsFixedPair && t2[1].IsFixedPair
	if t1Fixed || t2Fixed {
		var p1, p2 *ratingState
		var k1, k2 pairKey
		p1R, p1RD := t1AvgR, t1QuadRD
		p2R, p2RD := t2AvgR, t2QuadRD
		if t1Fixed {
			k1, _, _ = canonicalPair(t1[0], t1[1])
			p1 = getPair(t1[0], t1[1])
			p1R, p1RD = p1.rating, p1.rd
		}
		if t2Fixed {
			k2, _, _ = canonicalPair(t2[0], t2[1])
			p2 = getPair(t2[0], t2[1])
			p2R, p2RD = p2.rating, p2.rd
		}
		if p1 != nil {
			if !pairFrozen(k1, p1) {
				updater(p1, []oppOutcome{{rating: p2R, rd: p2RD, score: s1Score, teamScale: 1.0, weight: 1.0}})
			}
			recordWDL(p1, s1Score, m.FinishedAt, maxTier)
			if capturePriors && p1.games == calTarget {
				res.calibratedPairs[k1] = priorSnapshot{rating: p1.rating, rd: p1.rd, vol: p1.vol}
			}
		}
		if p2 != nil {
			if !pairFrozen(k2, p2) {
				updater(p2, []oppOutcome{{rating: p1R, rd: p1RD, score: s2Score, teamScale: 1.0, weight: 1.0}})
			}
			recordWDL(p2, s2Score, m.FinishedAt, maxTier)
			if capturePriors && p2.games == calTarget {
				res.calibratedPairs[k2] = priorSnapshot{rating: p2.rating, rd: p2.rd, vol: p2.vol}
			}
		}
	}
}

func recordWDL(st *ratingState, score float64, finishedAt time.Time, maxTier int) {
	st.games++
	recordActivity(st, finishedAt, maxTier)
	switch {
	case score > 0.5:
		st.wins++
	case score < 0.5:
		st.losses++
	default:
		st.draws++
	}
}
