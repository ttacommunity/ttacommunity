// Season rating engine for TTA Pulse: RB48 team Glicko-2 with retrospective
// calibration, conservative ranking (r - 3*RD), weekly inactivity penalties,
// true season sealing, and provisional opponent ranges.
package pulse

import (
	"cmp"
	"math"
	"slices"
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

// expectedCalibratedRD returns the typical Glicko-2 RD of a freshly calibrated player
// for calTarget games (3p/4p are diluted by 1/sqrt(n-1), leaving slightly higher RD).
func expectedCalibratedRD(calTarget int) float64 {
	switch calTarget {
	case CalibrationThreshold4p:
		return 195
	case CalibrationThreshold3p:
		return 185
	default:
		return 175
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
	TeamName           *string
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
	// Settled is false when the calibration solver hit its limit of rounds before the priors stopped moving.
	Settled bool
}

// RatingEngine computes seasonal standings from a chronologically ordered slice of finished matches.
type RatingEngine interface {
	Name() string
	Rate(matches []FinishedMatch) SeasonStandings
	RateAt(matches []FinishedMatch, asOf time.Time) SeasonStandings
	RateSeason(matches []FinishedMatch, asOf time.Time, seasonEnded bool) SeasonStandings
	RateMode(mode MatchMode, matches []FinishedMatch, asOf time.Time, seasonEnded bool) SeasonStandings
	RateModeAtSeal(mode MatchMode, matches []FinishedMatch, asOf, sealAt time.Time) SeasonStandings
}

// NewRatingEngine returns Pulse's Glicko-2 RatingEngine.
func NewRatingEngine(_ string) RatingEngine {
	return &glicko2Engine{}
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
	if seasonEnded {
		return g.RateModeAtSeal(mode, matches, asOf, asOf)
	}
	return g.RateModeAtSeal(mode, matches, asOf, time.Time{})
}

// RateModeAtSeal computes seasonal standings with a true seal at sealAt: when !sealAt.IsZero()
// and !asOf.Before(sealAt), all pre-seal calibration priors are finalized strictly on matches
// finished before sealAt, and matches finished at or after sealAt are rated forward-only so no
// pre-seal rating or match delta ever shifts again.
func (g *glicko2Engine) RateModeAtSeal(mode MatchMode, matches []FinishedMatch, asOf, sealAt time.Time) SeasonStandings {
	maxTier := MaxInactivityTierForMode(mode)
	calTarget := CalibrationThresholdForMode(mode)
	sealed := !sealAt.IsZero() && !asOf.IsZero() && !asOf.Before(sealAt)

	if sealed {
		var preSeal, postSeal []FinishedMatch
		for _, m := range matches {
			if m.FinishedAt.Before(sealAt) {
				preSeal = append(preSeal, m)
			} else {
				postSeal = append(postSeal, m)
			}
		}
		indivPriors, pairPriors, settled := solveCalibratedPriors(preSeal, nil, maxTier, calTarget, true)
		pass := runPass(true, true, preSeal, updateGlicko2, indivPriors, pairPriors, nil, false, true, maxTier, calTarget)
		applyForwardMatches(&pass, postSeal, updateGlicko2, maxTier, calTarget)
		standings := buildStandings("glicko2", pass, nil, nil, asOf, maxTier, calTarget)
		standings.Settled = settled
		return standings
	}

	// Solve converged batch calibration priors via damped fixed-point relaxation (alpha = 0.5).
	indivPriors, pairPriors, settled := solveCalibratedPriors(matches, nil, maxTier, calTarget, false)

	// Final pass: calibrated players hold their converged prior across games 1..calTarget
	// (preventing double valuation) and update chronologically from game calTarget+1 onward.
	pass2 := runPass(true, true, matches, updateGlicko2, indivPriors, pairPriors, nil, false, false, maxTier, calTarget)

	// Identify players still uncalibrated (< calTarget games before the 2-week cutoff).
	uncalPlayers := make(map[int64]*ratingState)
	for id, st := range pass2.indiv {
		if st.games < calTarget {
			uncalPlayers[id] = st
		}
	}
	var lowPass, highPass *passResult
	if len(uncalPlayers) > 0 {
		calRD := expectedCalibratedRD(calTarget)
		lowOverrides := make(map[int64]priorSnapshot, len(uncalPlayers))
		highOverrides := make(map[int64]priorSnapshot, len(uncalPlayers))
		for id, st := range uncalPlayers {
			lo := math.Max(1000, math.Min(2000, st.rating-st.rd))
			hi := math.Max(1000, math.Min(2000, st.rating+st.rd))
			lowOverrides[id] = priorSnapshot{rating: lo, rd: calRD, vol: 0.06}
			highOverrides[id] = priorSnapshot{rating: hi, rd: calRD, vol: 0.06}
		}
		lowIndiv, lowPair, lowSettled := solveCalibratedPriors(matches, lowOverrides, maxTier, calTarget, false)
		highIndiv, highPair, highSettled := solveCalibratedPriors(matches, highOverrides, maxTier, calTarget, false)
		settled = settled && lowSettled && highSettled
		lp := runPass(true, true, matches, updateGlicko2, lowIndiv, lowPair, lowOverrides, false, false, maxTier, calTarget)
		hp := runPass(true, true, matches, updateGlicko2, highIndiv, highPair, highOverrides, false, false, maxTier, calTarget)
		lowPass, highPass = &lp, &hp
	}

	standings := buildStandings("glicko2", pass2, lowPass, highPass, asOf, maxTier, calTarget)
	standings.Settled = settled
	return standings
}

// solveCalibratedPriors finds fixed-point batch calibration priors using damped relaxation (alpha = 0.5), running
// until no prior moves by half a point in a round. It reports false when 500 rounds did not settle them.
func solveCalibratedPriors(
	matches []FinishedMatch,
	oppOverrides map[int64]priorSnapshot,
	maxTier int,
	calTarget int,
	finalizeAll bool,
) (map[int64]priorSnapshot, map[pairKey]priorSnapshot, bool) {
	const (
		maxIter    = 500
		relaxAlpha = 0.5
		tolerance  = 0.5
	)
	var indivPriors map[int64]priorSnapshot
	var pairPriors map[pairKey]priorSnapshot

	for it := 0; it < maxIter; it++ {
		pass := runPass(true, true, matches, updateGlicko2, indivPriors, pairPriors, oppOverrides, true, finalizeAll, maxTier, calTarget)
		if len(pass.calibratedIndiv) == 0 && len(pass.calibratedPairs) == 0 {
			return pass.calibratedIndiv, pass.calibratedPairs, true
		}
		if it == 0 {
			indivPriors = pass.calibratedIndiv
			pairPriors = pass.calibratedPairs
			continue
		}
		maxDiff := 0.0
		nextIndiv := make(map[int64]priorSnapshot, len(pass.calibratedIndiv))
		for id, next := range pass.calibratedIndiv {
			if cur, ok := indivPriors[id]; ok {
				dr := math.Abs(next.rating - cur.rating)
				drd := math.Abs(next.rd - cur.rd)
				if dr > maxDiff {
					maxDiff = dr
				}
				if drd > maxDiff {
					maxDiff = drd
				}
				nextIndiv[id] = priorSnapshot{
					rating: (1.0-relaxAlpha)*cur.rating + relaxAlpha*next.rating,
					rd:     (1.0-relaxAlpha)*cur.rd + relaxAlpha*next.rd,
					vol:    next.vol,
				}
			} else {
				nextIndiv[id] = next
			}
		}
		nextPairs := make(map[pairKey]priorSnapshot, len(pass.calibratedPairs))
		for k, next := range pass.calibratedPairs {
			if cur, ok := pairPriors[k]; ok {
				dr := math.Abs(next.rating - cur.rating)
				drd := math.Abs(next.rd - cur.rd)
				if dr > maxDiff {
					maxDiff = dr
				}
				if drd > maxDiff {
					maxDiff = drd
				}
				nextPairs[k] = priorSnapshot{
					rating: (1.0-relaxAlpha)*cur.rating + relaxAlpha*next.rating,
					rd:     (1.0-relaxAlpha)*cur.rd + relaxAlpha*next.rd,
					vol:    next.vol,
				}
			} else {
				nextPairs[k] = next
			}
		}
		indivPriors = nextIndiv
		pairPriors = nextPairs
		if maxDiff < tolerance {
			return indivPriors, pairPriors, true
		}
	}
	return indivPriors, pairPriors, false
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

type matchOppGroup struct {
	matchID     int64
	provisional bool
	opps        []oppOutcome
}

// updateGlicko2Batch evaluates one or more matches as a single Glicko-2 rating period
// from (r, rd, vol) and returns the new (r, rd, vol) plus each match's exact additive rating delta.
func updateGlicko2Batch(r, rd, vol float64, groups []matchOppGroup) (float64, float64, float64, map[int64]float64) {
	if len(groups) == 0 {
		return r, rd, vol, nil
	}
	mu := (r - 1500.0) / glickoScale
	phi := rd / glickoScale
	sigma := vol

	var vInv, deltaSum float64
	matchSums := make([]float64, len(groups))
	for gi, grp := range groups {
		var mSum float64
		for _, o := range grp.opps {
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
			muSelf := mu
			if o.hasSelfRating {
				muSelf = (o.selfRating - 1500.0) / glickoScale
			}
			e := 1.0 / (1.0 + math.Exp(-teamScale*g*(muSelf-muJ)))
			vInv += weight * g * g * e * (1.0 - e)
			mSum += weight * g * (o.score - e)
		}
		matchSums[gi] = mSum
		deltaSum += mSum
	}
	if vInv <= 0 {
		return r, rd, vol, nil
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

	deltas := make(map[int64]float64, len(groups))
	for gi, grp := range groups {
		deltas[grp.matchID] = glickoScale * phiPrime * phiPrime * matchSums[gi]
	}
	return 1500.0 + glickoScale*muPrime, math.Max(30.0, glickoScale*phiPrime), sigmaPrime, deltas
}

func updateGlicko2(st *ratingState, opps []oppOutcome) {
	if len(opps) == 0 {
		return
	}
	r, rd, vol, _ := updateGlicko2Batch(st.rating, st.rd, st.vol, []matchOppGroup{{opps: opps}})
	st.rating = r
	st.rd = rd
	st.vol = vol
}

// --- Shared Match Processing & Two-Pass Runner ---

type oppOutcome struct {
	rating        float64
	rd            float64
	score         float64
	teamScale     float64
	weight        float64
	selfRating    float64
	hasSelfRating bool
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
	batchCal bool,
	matches []FinishedMatch,
	updater func(*ratingState, []oppOutcome),
	indivPriors map[int64]priorSnapshot,
	pairPriors map[pairKey]priorSnapshot,
	oppOverrides map[int64]priorSnapshot,
	capturePriors bool,
	finalizeAll bool,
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
	calGroupsIndiv := make(map[int64][]matchOppGroup)
	calGroupsPairs := make(map[pairKey][]matchOppGroup)

	getIndiv := func(p FinishedPlayer) *ratingState {
		st, ok := res.indiv[p.PlayerID]
		if !ok {
			st = newRatingState(p.PlayerID, p.Name, "", hasRD)
			if batchCal {
				if pr, has := indivPriors[p.PlayerID]; has {
					st.rating, st.rd, st.vol = pr.rating, pr.rd, pr.vol
				}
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
			if batchCal {
				if pr, has := pairPriors[k]; has {
					st.rating, st.rd, st.vol = pr.rating, pr.rd, pr.vol
				}
			}
			res.pairs[k] = st
		}
		return st
	}

	// snapIndiv returns the (rating, RD) other participants see for st:
	// during st's calibration window, use oppOverrides (for band passes) or converged indivPriors.
	snapIndiv := func(st *ratingState) (float64, float64) {
		if st.games < calTarget {
			if pr, ok := oppOverrides[st.id]; ok {
				return pr.rating, pr.rd
			}
			if pr, ok := indivPriors[st.id]; ok {
				return pr.rating, pr.rd
			}
		}
		return st.rating, st.rd
	}
	snapPair := func(k pairKey, st *ratingState) (float64, float64) {
		if st.games < calTarget {
			if pr, ok := pairPriors[k]; ok {
				return pr.rating, pr.rd
			}
		}
		return st.rating, st.rd
	}

	for _, m := range matches {
		// Record whether any participant in this match lacks a calibrated prior (in final pass),
		// and mark each player who faced at least one OTHER uncalibrated participant.
		anyUncal := false
		if !capturePriors && hasRD {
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
			apply2v2Match(m, batchCal, getIndiv, getPair, updater, snapIndiv, snapPair, indivPriors, pairPriors, calGroupsIndiv, calGroupsPairs, anyUncal, maxTier, calTarget, &res)
		} else {
			applyFFAMatch(m, batchCal, getIndiv, updater, snapIndiv, indivPriors, calGroupsIndiv, anyUncal, maxTier, calTarget, &res)
		}
	}

	if batchCal {
		for id, groups := range calGroupsIndiv {
			rB, rdB, volB, bDeltas := updateGlicko2Batch(1500, 350, 0.06, groups)
			st := res.indiv[id]
			if capturePriors && (st.games >= calTarget || (finalizeAll && st.games > 0)) {
				res.calibratedIndiv[id] = priorSnapshot{rating: rB, rd: rdB, vol: volB}
			}
			if !capturePriors {
				for _, grp := range groups {
					res.deltas[MatchPlayerKey{MatchID: grp.matchID, PlayerID: id}] = MatchDelta{
						Delta:       round1(bDeltas[grp.matchID]),
						Provisional: grp.provisional,
					}
				}
				if _, hasPrior := indivPriors[id]; !hasPrior {
					st.rating, st.rd, st.vol = rB, rdB, volB
				}
			}
		}
		for k, groups := range calGroupsPairs {
			rB, rdB, volB, _ := updateGlicko2Batch(1500, 350, 0.06, groups)
			st := res.pairs[k]
			if capturePriors && (st.games >= calTarget || (finalizeAll && st.games > 0)) {
				res.calibratedPairs[k] = priorSnapshot{rating: rB, rd: rdB, vol: volB}
			}
			if !capturePriors {
				if _, hasPrior := pairPriors[k]; !hasPrior {
					st.rating, st.rd, st.vol = rB, rdB, volB
				}
			}
		}
	}

	return res
}

// applyForwardMatches rates post-seal matches chronologically on top of a sealed pre-seal passResult
// without revisiting any pre-seal calibration priors or pre-seal match deltas.
func applyForwardMatches(res *passResult, matches []FinishedMatch, updater func(*ratingState, []oppOutcome), maxTier, calTarget int) {
	if len(matches) == 0 {
		return
	}
	getIndiv := func(p FinishedPlayer) *ratingState {
		st, ok := res.indiv[p.PlayerID]
		if !ok {
			st = newRatingState(p.PlayerID, p.Name, "", true)
			res.indiv[p.PlayerID] = st
		}
		return st
	}
	getPair := func(a, b FinishedPlayer) *ratingState {
		k, na, nb := canonicalPair(a, b)
		st, ok := res.pairs[k]
		if !ok {
			st = newRatingState(0, na, nb, true)
			res.pairs[k] = st
		}
		return st
	}
	snapIndiv := func(st *ratingState) (float64, float64) { return st.rating, st.rd }
	snapPair := func(_ pairKey, st *ratingState) (float64, float64) { return st.rating, st.rd }
	for _, m := range matches {
		if m.Mode == Match2v2 {
			apply2v2Match(m, false, getIndiv, getPair, updater, snapIndiv, snapPair, nil, nil, nil, nil, false, maxTier, calTarget, res)
		} else {
			applyFFAMatch(m, false, getIndiv, updater, snapIndiv, nil, nil, false, maxTier, calTarget, res)
		}
	}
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
	batchCal bool,
	getIndiv func(FinishedPlayer) *ratingState,
	updater func(*ratingState, []oppOutcome),
	snapIndiv func(*ratingState) (float64, float64),
	indivPriors map[int64]priorSnapshot,
	calGroupsIndiv map[int64][]matchOppGroup,
	anyUncal bool,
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
		snapRating[i], snapRD[i] = snapIndiv(states[i])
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

		st := states[i]
		if batchCal && st.games < calTarget {
			calGroupsIndiv[st.id] = append(calGroupsIndiv[st.id], matchOppGroup{
				matchID:     m.MatchID,
				provisional: anyUncal,
				opps:        opps,
			})
		}
		_, hasPrior := indivPriors[st.id]
		if !(batchCal && hasPrior && st.games < calTarget) {
			key := MatchPlayerKey{MatchID: m.MatchID, PlayerID: st.id}
			before := st.rating
			updater(st, opps)
			res.deltas[key] = MatchDelta{Delta: round1(st.rating - before), Provisional: anyUncal}
		}

		st.games++
		recordActivity(st, m.FinishedAt, maxTier)

		if rankKey[i] == minRank {
			tiedFirst := 0
			for _, r := range rankKey {
				if r == minRank {
					tiedFirst++
				}
			}
			if tiedFirst == 1 {
				st.wins++
			} else {
				st.draws++
			}
		} else {
			st.losses++
		}
	}
}

// Places returns each player's place in a free-for-all match, in the order given, ranked as the ratings rank
// them: a ruled forfeit last, then seats that timed out, the rest by CGE's standing; equal seats share a place.
func Places(players []FinishedPlayer, forfeitPID *int64) []int {
	places := make([]int, len(players))
	for i, p := range players {
		key := effectiveRankKey(p, forfeitPID)
		places[i] = 1
		for _, o := range players {
			if effectiveRankKey(o, forfeitPID) < key {
				places[i]++
			}
		}
	}
	return places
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
	batchCal bool,
	getIndiv func(FinishedPlayer) *ratingState,
	getPair func(a, b FinishedPlayer) *ratingState,
	updater func(*ratingState, []oppOutcome),
	snapIndiv func(*ratingState) (float64, float64),
	snapPair func(pairKey, *ratingState) (float64, float64),
	indivPriors map[int64]priorSnapshot,
	pairPriors map[pairKey]priorSnapshot,
	calGroupsIndiv map[int64][]matchOppGroup,
	calGroupsPairs map[pairKey][]matchOppGroup,
	anyUncal bool,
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
	t1R0, t1RD0 := snapIndiv(t1States[0])
	t1R1, t1RD1 := snapIndiv(t1States[1])
	t2R0, t2RD0 := snapIndiv(t2States[0])
	t2R1, t2RD1 := snapIndiv(t2States[1])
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
	updateTeamIndiv := func(team []*ratingState, snapRD [2]float64, ownTeamR, oppR, oppRD, score float64) {
		for i, st := range team {
			mateRD := snapRD[1-i]
			wTeam := glickoG(mateRD / glickoScale)
			opps := []oppOutcome{{
				rating:        oppR,
				rd:            oppRD,
				score:         score,
				teamScale:     sqrt2,
				weight:        invSqrt2 * wTeam,
				selfRating:    ownTeamR,
				hasSelfRating: true,
			}}
			if batchCal && st.games < calTarget {
				calGroupsIndiv[st.id] = append(calGroupsIndiv[st.id], matchOppGroup{
					matchID:     m.MatchID,
					provisional: anyUncal,
					opps:        opps,
				})
			}
			_, hasPrior := indivPriors[st.id]
			if !(batchCal && hasPrior && st.games < calTarget) {
				key := MatchPlayerKey{MatchID: m.MatchID, PlayerID: st.id}
				before := st.rating
				updater(st, opps)
				res.deltas[key] = MatchDelta{Delta: round1(st.rating - before), Provisional: anyUncal}
			}
			recordWDL(st, score, m.FinishedAt, maxTier)
		}
	}

	updateTeamIndiv(t1States, t1SnapRD, t1AvgR, t2AvgR, t2QuadRD, s1Score)
	updateTeamIndiv(t2States, t2SnapRD, t2AvgR, t1AvgR, t1QuadRD, s2Score)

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
			p1R, p1RD = snapPair(k1, p1)
		}
		if t2Fixed {
			k2, _, _ = canonicalPair(t2[0], t2[1])
			p2 = getPair(t2[0], t2[1])
			p2R, p2RD = snapPair(k2, p2)
		}
		updateFixedPair := func(k pairKey, st *ratingState, oppR, oppRD, score float64) {
			opps := []oppOutcome{{rating: oppR, rd: oppRD, score: score, teamScale: 1.0, weight: 1.0}}
			if batchCal && st.games < calTarget {
				calGroupsPairs[k] = append(calGroupsPairs[k], matchOppGroup{
					matchID:     m.MatchID,
					provisional: anyUncal,
					opps:        opps,
				})
			}
			_, hasPrior := pairPriors[k]
			if !(batchCal && hasPrior && st.games < calTarget) {
				updater(st, opps)
			}
			recordWDL(st, score, m.FinishedAt, maxTier)
		}
		if p1 != nil {
			updateFixedPair(k1, p1, p2R, p2RD, s1Score)
		}
		if p2 != nil {
			updateFixedPair(k2, p2, p1R, p1RD, s2Score)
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
