// Season rating engine for TTA Pulse: RB48 team Glicko-2 with retrospective
// calibration, conservative ranking (r - 3*RD), weekly inactivity penalties,
// true season sealing, and provisional opponent ranges.
package pulse

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"
)

const (
	// CalibrationThreshold is the default number of calibration credits before a player is ranked (Overall, 1v1, 2v2).
	CalibrationThreshold = 5
	// CalibrationMaxPerOpponent caps how many 1v1 (or 2v2 opposing-pair) games against the same opponent count toward calibration.
	CalibrationMaxPerOpponent = 2
	// CalibrationThreshold3p is the calibration game count for 3p tables.
	CalibrationThreshold3p = 4
	// CalibrationThreshold4p is the calibration game count for 4p tables.
	CalibrationThreshold4p = 3
	// DefaultSeasonSealLeadDays is how many days before season end remaining uncalibrated players are finalized by default.
	DefaultSeasonSealLeadDays = 14
	// SeasonSealLeadTime is the default duration before season end remaining uncalibrated players are finalized.
	SeasonSealLeadTime = DefaultSeasonSealLeadDays * 24 * time.Hour
	// ConservativeMultiplier is the RD penalty factor for leaderboard ranking (r - 3*RD).
	ConservativeMultiplier = 3.0
	// MaxInactivityTier is the default maximum inactivity penalty tier (Overall, 1v1, 2v2).
	MaxInactivityTier = 5
	// MaxInactivityTierFFA is the lower maximum inactivity tier for less populated 3p and 4p tracks.
	MaxInactivityTierFFA = 3
	// UpsetShieldMinExpected is the expected win probability (E >= 0.90) above which a matchup counts as heavy favorite for Upset Shield.
	UpsetShieldMinExpected = 0.90
	// UpsetShieldMax is the maximum Upset Shield charges a player or fixed pair can bank per mode track.
	UpsetShieldMax = 10
	// UpsetShieldMaxSpend is the maximum Upset Shield charges consumed by a single upset loss.
	UpsetShieldMaxSpend = 5
	// UpsetShieldMitigationPerCharge is the upset-loss weight reduction per spent charge (up to 50% at 5 charges).
	UpsetShieldMitigationPerCharge = 0.10
	// UpsetShieldMaxMitigation is the maximum upset-loss reduction (50%, matching 5 spent charges).
	UpsetShieldMaxMitigation = float64(UpsetShieldMaxSpend) * UpsetShieldMitigationPerCharge
)

// PostSealUncalProtection returns the free post-seal upset-loss mitigation fraction for a calibrated player
// facing an opponent with calCredits out of calTarget credits: 50% * (1 - calCredits/calTarget), clamped to [0, 0.50].
func PostSealUncalProtection(calCredits, calTarget int) float64 {
	if calTarget <= 0 || calCredits >= calTarget {
		return 0
	}
	if calCredits <= 0 {
		return UpsetShieldMaxMitigation
	}
	return UpsetShieldMaxMitigation * (1.0 - float64(calCredits)/float64(calTarget))
}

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

// CalibrationMaxPerOpponentForMode returns 2 for overall/1v1/2v2 and 0 (no per-opponent cap) for 3p/4p.
func CalibrationMaxPerOpponentForMode(mode MatchMode) int {
	switch mode {
	case Match3p, Match4p:
		return 0
	default:
		return CalibrationMaxPerOpponent
	}
}

// expectedCalibratedRD returns the typical Glicko-2 RD of a freshly calibrated player
// for calTarget games under Glicko-D multiplayer weights (4x3p ≈ 6.47 and 3x4p ≈ 7.85
// effective 1v1 equivalents, leaving lower RD than 5x1v1).
func expectedCalibratedRD(calTarget int) float64 {
	switch calTarget {
	case CalibrationThreshold4p:
		return 140
	case CalibrationThreshold3p:
		return 155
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
	Delta             float64
	ConservativeDelta float64
	Provisional       bool
	ShieldDelta       int
	ShieldAfter       int
	ExpectedScore     float64
}

const (
	// OverallSecondaryWeight scales each secondary mode's ramped deviation from OverallNeutralFloor.
	OverallSecondaryWeight = 0.07
	// OverallNeutralFloor is the break-even conservative score for secondary modes in Overall.
	OverallNeutralFloor = 900.0
)

// OverallSecondaryUplift returns the signed Overall adjustment for a non-primary mode,
// ramped linearly from 0 to 1 as calCredits reaches calTarget.
func OverallSecondaryUplift(baseCons float64, calCredits, calTarget int) float64 {
	if calTarget <= 0 || calCredits <= 0 {
		return 0
	}
	ramp := math.Min(1.0, float64(calCredits)/float64(calTarget))
	return OverallSecondaryWeight * ramp * (baseCons - OverallNeutralFloor)
}

// BandDependency identifies an uncalibrated opponent whose calibration still affects a player's Rating Band.
type BandDependency struct {
	Player            string
	CalibrationGames  int
	CalibrationTarget int
	Capped            bool
}

// StandingRow is one player's seasonal ranking entry.
type StandingRow struct {
	Rank                 int
	PlayerID             int64
	Name                 string
	Rating               float64
	RD                   *float64
	ConservativeRating   float64
	InactivityTier       int
	InactivityPenalty    float64
	MaxInactivityTier    int
	UpsetShield          *int
	PeakUpsetShield      int
	UpsetShieldEarned    int
	FullShieldAt         time.Time
	CalibratedAt         time.Time
	ModeBonus            float64
	ModePrimary          *string
	Mode1v1Score         *float64
	Mode3pScore          *float64
	Mode4pScore          *float64
	Mode1v1Uplift        *float64
	Mode3pUplift         *float64
	Mode4pUplift         *float64
	Provisional          bool
	CalibrationGames     int
	CalibrationTarget    int
	CalibrationOpponents int
	RangeLow             *float64
	RangeHigh            *float64
	RawRangeLow          *float64
	RawRangeHigh         *float64
	RangeSealedNow       *float64
	RawRangeSealedNow    *float64
	RangeDependsOn       []BandDependency
	Games                int
	Wins                 int
	Draws                int
	Losses               int
	Placements           []int
}

// PairStandingRow is one fixed 2v2 pair's seasonal ranking entry.
type PairStandingRow struct {
	Rank                 int
	PlayerA              string
	PlayerB              string
	TeamName             *string
	Rating               float64
	RD                   *float64
	ConservativeRating   float64
	InactivityTier       int
	InactivityPenalty    float64
	UpsetShield          int
	Provisional          bool
	CalibrationGames     int
	CalibrationTarget    int
	CalibrationOpponents int
	Games                int
	Wins                 int
	Draws                int
	Losses               int
}

// SeasonStandings holds individual rankings, fixed-pair rankings, and per-match rating deltas.
type SeasonStandings struct {
	Individual                []StandingRow
	Pairs                     []PairStandingRow
	MatchDeltas               map[MatchPlayerKey]MatchDelta
	CalibratedCount           int
	CalibrationTarget         int
	CalibrationMaxPerOpponent int
	ConservativeFactor        float64
	MaxInactivityTier         int
	MaxUpsetShield            int
	// Settled is false when the calibration solver hit its limit of rounds before the priors stopped moving.
	Settled bool
}

// NewRatingEngine returns Pulse's rating engine, Glicko-2: it works out a season's standings from its finished matches, oldest first.
func NewRatingEngine() *RatingEngine {
	return &RatingEngine{}
}

type ratingState struct {
	id                int64
	name              string
	nameB             string
	rating            float64
	rd                float64
	vol               float64
	games             int
	calCredits        int
	oppGames          map[int64]int
	oppPairGames      map[pairKey]int
	wins              int
	draws             int
	losses            int
	hasRD             bool
	lastPlayed        time.Time
	inactivityTier    int
	maxInactivityTier int
	calibrated        bool
	calibratedAt      time.Time
	upsetShield       int
	peakUpsetShield   int
	upsetShieldEarned int
	fullShieldAt      time.Time
	places            [4]int
}

type priorSnapshot struct {
	rating float64
	rd     float64
	vol    float64
}

type pairKey struct {
	low, high int64
}

type pairMatchKey struct {
	matchID int64
	pair    pairKey
}

func canonicalPair(a, b FinishedPlayer) (pairKey, string, string) {
	if a.PlayerID < b.PlayerID {
		return pairKey{a.PlayerID, b.PlayerID}, a.Name, b.Name
	}
	return pairKey{b.PlayerID, a.PlayerID}, b.Name, a.Name
}

// --- RB48 Team Glicko-2 Engine ---

// RatingEngine is Pulse's Glicko-2 rating engine.
type RatingEngine struct{}

func (g *RatingEngine) Rate(matches []FinishedMatch) SeasonStandings {
	return g.RateAt(matches, time.Time{})
}

func (g *RatingEngine) RateAt(matches []FinishedMatch, asOf time.Time) SeasonStandings {
	return g.RateSeason(matches, asOf, false)
}

func (g *RatingEngine) RateSeason(matches []FinishedMatch, asOf time.Time, seasonEnded bool) SeasonStandings {
	return g.RateMode(Match1v1, matches, asOf, seasonEnded)
}

func (g *RatingEngine) RateMode(mode MatchMode, matches []FinishedMatch, asOf time.Time, seasonEnded bool) SeasonStandings {
	if seasonEnded {
		return g.RateModeAtSeal(mode, matches, asOf, asOf)
	}
	return g.RateModeAtSeal(mode, matches, asOf, time.Time{})
}

// RateModeAtSeal computes seasonal standings with a true seal at sealAt: when !sealAt.IsZero()
// and !asOf.Before(sealAt), all pre-seal calibration priors are finalized strictly on matches
// finished before sealAt, and matches finished at or after sealAt are rated forward-only so no
// pre-seal rating or match delta ever shifts again.
func (st *ratingState) recordFFACalibration(opps []int64, maxPerOpp int) {
	if st.oppGames == nil {
		st.oppGames = make(map[int64]int, len(opps))
	}
	for _, id := range opps {
		st.oppGames[id]++
	}
	if maxPerOpp <= 0 || len(opps) > 1 {
		st.calCredits++
		return
	}
	if len(opps) == 1 && st.oppGames[opps[0]] <= maxPerOpp {
		st.calCredits++
	}
}

func (st *ratingState) record2v2Calibration(oppPair pairKey, maxPerOpp int) {
	if st.oppPairGames == nil {
		st.oppPairGames = make(map[pairKey]int)
	}
	st.oppPairGames[oppPair]++
	if maxPerOpp <= 0 || st.oppPairGames[oppPair] <= maxPerOpp {
		st.calCredits++
	}
}

func (st *ratingState) distinctOpponents() int {
	if len(st.oppPairGames) > 0 {
		return len(st.oppPairGames)
	}
	return len(st.oppGames)
}

func (g *RatingEngine) RateModeAtSeal(mode MatchMode, matches []FinishedMatch, asOf, sealAt time.Time) SeasonStandings {
	if mode == MatchOverall {
		return g.rateOverallAtSeal(matches, asOf, sealAt)
	}
	maxTier := MaxInactivityTierForMode(mode)
	calTarget := CalibrationThresholdForMode(mode)
	maxPerOpp := CalibrationMaxPerOpponentForMode(mode)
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
		indivPriors, pairPriors, looIndiv, looPairs, settled := solveCalibratedPriors(preSeal, nil, maxTier, calTarget, maxPerOpp, true)
		pass := runPass(true, true, preSeal, updateGlicko2, indivPriors, pairPriors, looIndiv, looPairs, nil, false, true, maxTier, calTarget, maxPerOpp)
		applyForwardMatches(&pass, postSeal, updateGlicko2, maxTier, calTarget, maxPerOpp)
		standings := buildStandings(mode, pass, nil, nil, nil, asOf, maxTier, calTarget, maxPerOpp)
		standings.Settled = settled
		return standings
	}

	// Solve converged batch calibration priors via damped fixed-point relaxation (alpha = 0.5).
	indivPriors, pairPriors, _, _, settled := solveCalibratedPriors(matches, nil, maxTier, calTarget, maxPerOpp, false)

	// Final pass: calibrated players hold their converged prior throughout their calibration window
	// (preventing double valuation) and update chronologically once calibrated.
	pass2 := runPass(true, true, matches, updateGlicko2, indivPriors, pairPriors, nil, nil, nil, false, false, maxTier, calTarget, maxPerOpp)

	// Identify players still uncalibrated (< calTarget credits before the season seal cutoff).
	uncalPlayers := make(map[int64]*ratingState)
	for id, st := range pass2.indiv {
		if st.calCredits < calTarget {
			uncalPlayers[id] = st
		}
	}
	var lowPass, highPass, sealNowPass *passResult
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
		lowIndiv, lowPair, _, _, lowSettled := solveCalibratedPriors(matches, lowOverrides, maxTier, calTarget, maxPerOpp, false)
		highIndiv, highPair, _, _, highSettled := solveCalibratedPriors(matches, highOverrides, maxTier, calTarget, maxPerOpp, false)
		sealIndiv, sealPair, sealLOOIndiv, sealLOOPair, sealSettled := solveCalibratedPriors(matches, nil, maxTier, calTarget, maxPerOpp, true)
		settled = settled && lowSettled && highSettled && sealSettled
		lp := runPass(true, true, matches, updateGlicko2, lowIndiv, lowPair, nil, nil, lowOverrides, false, false, maxTier, calTarget, maxPerOpp)
		hp := runPass(true, true, matches, updateGlicko2, highIndiv, highPair, nil, nil, highOverrides, false, false, maxTier, calTarget, maxPerOpp)
		sp := runPass(true, true, matches, updateGlicko2, sealIndiv, sealPair, sealLOOIndiv, sealLOOPair, nil, false, true, maxTier, calTarget, maxPerOpp)
		lowPass, highPass, sealNowPass = &lp, &hp, &sp
	}

	standings := buildStandings(mode, pass2, lowPass, highPass, sealNowPass, asOf, maxTier, calTarget, maxPerOpp)
	standings.Settled = settled
	return standings
}

// solveCalibratedPriors finds fixed-point batch calibration priors using damped relaxation (alpha = 0.5), running
// until no prior moves by 0.01 points in a round. It reports false when 500 rounds did not settle them.
func solveCalibratedPriors(
	matches []FinishedMatch,
	oppOverrides map[int64]priorSnapshot,
	maxTier int,
	calTarget int,
	maxPerOpp int,
	finalizeAll bool,
) (map[int64]priorSnapshot, map[pairKey]priorSnapshot, map[MatchPlayerKey]priorSnapshot, map[pairMatchKey]priorSnapshot, bool) {
	const (
		maxIter    = 500
		relaxAlpha = 0.5
		tolerance  = 0.01
	)
	var indivPriors map[int64]priorSnapshot
	var pairPriors map[pairKey]priorSnapshot
	var looIndiv map[MatchPlayerKey]priorSnapshot
	var looPairs map[pairMatchKey]priorSnapshot

	relax := func(cur, next priorSnapshot, maxDiff *float64) priorSnapshot {
		if dr := math.Abs(next.rating - cur.rating); dr > *maxDiff {
			*maxDiff = dr
		}
		if drd := math.Abs(next.rd - cur.rd); drd > *maxDiff {
			*maxDiff = drd
		}
		return priorSnapshot{
			rating: (1.0-relaxAlpha)*cur.rating + relaxAlpha*next.rating,
			rd:     (1.0-relaxAlpha)*cur.rd + relaxAlpha*next.rd,
			vol:    next.vol,
		}
	}

	for it := 0; it < maxIter; it++ {
		pass := runPass(true, true, matches, updateGlicko2, indivPriors, pairPriors, looIndiv, looPairs, oppOverrides, true, finalizeAll, maxTier, calTarget, maxPerOpp)
		if len(pass.calibratedIndiv) == 0 && len(pass.calibratedPairs) == 0 && len(pass.looIndiv) == 0 && len(pass.looPairs) == 0 {
			return pass.calibratedIndiv, pass.calibratedPairs, pass.looIndiv, pass.looPairs, true
		}
		if it == 0 {
			indivPriors = pass.calibratedIndiv
			pairPriors = pass.calibratedPairs
			looIndiv = pass.looIndiv
			looPairs = pass.looPairs
			continue
		}
		maxDiff := 0.0
		nextIndiv := make(map[int64]priorSnapshot, len(pass.calibratedIndiv))
		for id, next := range pass.calibratedIndiv {
			if cur, ok := indivPriors[id]; ok {
				nextIndiv[id] = relax(cur, next, &maxDiff)
			} else {
				nextIndiv[id] = next
			}
		}
		nextPairs := make(map[pairKey]priorSnapshot, len(pass.calibratedPairs))
		for k, next := range pass.calibratedPairs {
			if cur, ok := pairPriors[k]; ok {
				nextPairs[k] = relax(cur, next, &maxDiff)
			} else {
				nextPairs[k] = next
			}
		}
		nextLOOIndiv := make(map[MatchPlayerKey]priorSnapshot, len(pass.looIndiv))
		for k, next := range pass.looIndiv {
			if cur, ok := looIndiv[k]; ok {
				nextLOOIndiv[k] = relax(cur, next, &maxDiff)
			} else {
				nextLOOIndiv[k] = next
			}
		}
		nextLOOPairs := make(map[pairMatchKey]priorSnapshot, len(pass.looPairs))
		for k, next := range pass.looPairs {
			if cur, ok := looPairs[k]; ok {
				nextLOOPairs[k] = relax(cur, next, &maxDiff)
			} else {
				nextLOOPairs[k] = next
			}
		}
		indivPriors = nextIndiv
		pairPriors = nextPairs
		looIndiv = nextLOOIndiv
		looPairs = nextLOOPairs
		if maxDiff < tolerance {
			return indivPriors, pairPriors, looIndiv, looPairs, true
		}
	}
	return indivPriors, pairPriors, looIndiv, looPairs, false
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
			if st.calibrated && st.inactivityTier > st.maxInactivityTier {
				st.maxInactivityTier = st.inactivityTier
			}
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

// solveCalibrationBatch computes a player's calibration batch posterior around prior (1500, RD=350).
// Multi-game FFA and pair batches use 1D Newton-Raphson MAP estimation to prevent logistic divergence;
// single-game batches and 2v2 team-pooled batches delegate to updateGlicko2Batch.
func solveCalibrationBatch(groups []matchOppGroup) (float64, float64, float64, map[int64]float64) {
	if len(groups) == 0 {
		return 1500, 350, 0.06, nil
	}
	if len(groups) == 1 {
		return updateGlicko2Batch(1500, 350, 0.06, groups)
	}
	for _, grp := range groups {
		for _, o := range grp.opps {
			if o.hasSelfRating {
				return updateGlicko2Batch(1500, 350, 0.06, groups)
			}
		}
	}
	phi0 := 350.0 / glickoScale
	invPhi0Sq := 1.0 / (phi0 * phi0)
	mu := 0.0
	for iter := 0; iter < 25; iter++ {
		grad := -mu * invPhi0Sq
		hess := invPhi0Sq
		for _, grp := range groups {
			for _, o := range grp.opps {
				muJ := (o.rating - 1500.0) / glickoScale
				g := glickoG(o.rd / glickoScale)
				ts := o.teamScale
				if ts == 0 {
					ts = 1.0
				}
				w := o.weight
				if w == 0 {
					w = 1.0
				}
				e := 1.0 / (1.0 + math.Exp(-ts*g*(mu-muJ)))
				grad += w * g * (o.score - e)
				hess += w * ts * g * g * e * (1.0 - e)
			}
		}
		if hess <= 0 {
			break
		}
		step := grad / hess
		mu += step
		if math.Abs(step) < 1e-9 {
			break
		}
	}
	var vInv float64
	deltas := make(map[int64]float64, len(groups))
	for _, grp := range groups {
		var mSum float64
		for _, o := range grp.opps {
			muJ := (o.rating - 1500.0) / glickoScale
			g := glickoG(o.rd / glickoScale)
			ts := o.teamScale
			if ts == 0 {
				ts = 1.0
			}
			w := o.weight
			if w == 0 {
				w = 1.0
			}
			e := 1.0 / (1.0 + math.Exp(-ts*g*(mu-muJ)))
			vInv += w * ts * g * g * e * (1.0 - e)
			mSum += w * g * (o.score - e)
		}
		deltas[grp.matchID] = glickoScale * phi0 * phi0 * mSum
	}
	phiPrime := 1.0 / math.Sqrt(invPhi0Sq+vInv)
	return 1500.0 + glickoScale*mu, math.Max(30.0, glickoScale*phiPrime), 0.06, deltas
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

func expectedOutcomeScore(st *ratingState, o oppOutcome) float64 {
	muSelf := (st.rating - 1500.0) / glickoScale
	if o.hasSelfRating {
		muSelf = (o.selfRating - 1500.0) / glickoScale
	}
	muJ := (o.rating - 1500.0) / glickoScale
	g := glickoG(o.rd / glickoScale)
	ts := o.teamScale
	if ts == 0 {
		ts = 1.0
	}
	return 1.0 / (1.0 + math.Exp(-ts*g*(muSelf-muJ)))
}

func weightedExpectedScore(st *ratingState, opps []oppOutcome) float64 {
	var total, wSum float64
	for _, o := range opps {
		w := o.weight
		if w == 0 {
			w = 1.0
		}
		total += w * expectedOutcomeScore(st, o)
		wSum += w
	}
	if wSum <= 0 {
		return 0
	}
	return total / wSum
}

func recordShieldStats(st *ratingState, shieldDelta, shieldAfter int, finishedAt time.Time) {
	if shieldDelta > 0 {
		st.upsetShieldEarned += shieldDelta
	}
	if shieldAfter > st.peakUpsetShield {
		st.peakUpsetShield = shieldAfter
	}
	if shieldAfter >= UpsetShieldMax && st.fullShieldAt.IsZero() {
		st.fullShieldAt = finishedAt
	}
}

func markCalibrated(st *ratingState, calTarget int, finishedAt time.Time) {
	if !st.calibrated && st.calCredits >= calTarget {
		st.calibrated = true
		st.calibratedAt = finishedAt
	}
}

// applyUpsetShield updates a calibrated player's shield charges and applies both free post-seal
// upset protection (against uncalibrated opponents) and banked heavy-favorite shield mitigation.
func applyUpsetShield(st *ratingState, opps []oppOutcome, calTarget int) ([]oppOutcome, int, int) {
	if st.calCredits < calTarget || len(opps) == 0 {
		return opps, 0, st.upsetShield
	}
	var upsetIdxs []int
	hasFreeLoss := false
	wonHeavy := false
	for i, o := range opps {
		if o.score == 0.0 && o.freeProtection > 0 {
			hasFreeLoss = true
		}
		if expectedOutcomeScore(st, o) < UpsetShieldMinExpected {
			continue
		}
		if o.score == 0.0 && o.freeProtection < UpsetShieldMaxMitigation {
			upsetIdxs = append(upsetIdxs, i)
		} else if o.score == 1.0 {
			wonHeavy = true
		}
	}
	spent := 0
	if len(upsetIdxs) > 0 && st.upsetShield > 0 {
		maxGap := 0.0
		for _, idx := range upsetIdxs {
			if gap := UpsetShieldMaxMitigation - opps[idx].freeProtection; gap > maxGap {
				maxGap = gap
			}
		}
		maxUseful := int(math.Ceil(maxGap/UpsetShieldMitigationPerCharge - 1e-9))
		spent = min(st.upsetShield, min(UpsetShieldMaxSpend, maxUseful))
		st.upsetShield -= spent
	}
	if hasFreeLoss || spent > 0 {
		adjusted := slices.Clone(opps)
		for i, o := range adjusted {
			if o.score != 0.0 {
				continue
			}
			mit := o.freeProtection
			if spent > 0 && slices.Contains(upsetIdxs, i) {
				mit = min(UpsetShieldMaxMitigation, mit+float64(spent)*UpsetShieldMitigationPerCharge)
			}
			if mit > 0 {
				w := adjusted[i].weight
				if w == 0 {
					w = 1.0
				}
				adjusted[i].weight = w * (1.0 - mit)
			}
		}
		if len(upsetIdxs) == 0 && wonHeavy && st.upsetShield < UpsetShieldMax {
			st.upsetShield++
			return adjusted, 1, st.upsetShield
		}
		return adjusted, -spent, st.upsetShield
	}
	if len(upsetIdxs) == 0 && wonHeavy && st.upsetShield < UpsetShieldMax {
		st.upsetShield++
		return opps, 1, st.upsetShield
	}
	return opps, 0, st.upsetShield
}

// --- Shared Match Processing & Two-Pass Runner ---

type oppOutcome struct {
	rating         float64
	rd             float64
	score          float64
	teamScale      float64
	weight         float64
	selfRating     float64
	hasSelfRating  bool
	freeProtection float64
}

type passResult struct {
	indiv           map[int64]*ratingState
	pairs           map[pairKey]*ratingState
	calibratedIndiv map[int64]priorSnapshot
	calibratedPairs map[pairKey]priorSnapshot
	looIndiv        map[MatchPlayerKey]priorSnapshot
	looPairs        map[pairMatchKey]priorSnapshot
	deltas          map[MatchPlayerKey]MatchDelta
	facedUncal      map[int64]map[int64]bool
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
	looIndiv map[MatchPlayerKey]priorSnapshot,
	looPairs map[pairMatchKey]priorSnapshot,
	oppOverrides map[int64]priorSnapshot,
	capturePriors bool,
	finalizeAll bool,
	maxTier int,
	calTarget int,
	maxPerOpp int,
) passResult {
	res := passResult{
		indiv:           make(map[int64]*ratingState),
		pairs:           make(map[pairKey]*ratingState),
		calibratedIndiv: make(map[int64]priorSnapshot),
		calibratedPairs: make(map[pairKey]priorSnapshot),
		looIndiv:        make(map[MatchPlayerKey]priorSnapshot),
		looPairs:        make(map[pairMatchKey]priorSnapshot),
		deltas:          make(map[MatchPlayerKey]MatchDelta),
		facedUncal:      make(map[int64]map[int64]bool),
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

	for _, m := range matches {
		// snapIndiv returns the (rating, RD) other participants see for st in match m:
		// during st's calibration window, use oppOverrides (band passes), indivPriors, or leave-one-out priors (seal).
		snapIndiv := func(st *ratingState) (float64, float64) {
			if st.calCredits < calTarget {
				if pr, ok := oppOverrides[st.id]; ok {
					return pr.rating, pr.rd
				}
				if pr, ok := indivPriors[st.id]; ok {
					return pr.rating, pr.rd
				}
				if pr, ok := looIndiv[MatchPlayerKey{MatchID: m.MatchID, PlayerID: st.id}]; ok {
					return pr.rating, pr.rd
				}
			}
			return st.rating, st.rd
		}
		snapPair := func(k pairKey, st *ratingState) (float64, float64) {
			if st.calCredits < calTarget {
				if pr, ok := pairPriors[k]; ok {
					return pr.rating, pr.rd
				}
				if pr, ok := looPairs[pairMatchKey{matchID: m.MatchID, pair: k}]; ok {
					return pr.rating, pr.rd
				}
			}
			return st.rating, st.rd
		}

		// Record whether any participant in this match lacks a calibrated prior (in open final pass),
		// and mark each player who faced at least one OTHER uncalibrated participant.
		anyUncal := false
		if !capturePriors && !finalizeAll && hasRD {
			var uncalIDs []int64
			for _, p := range m.Players {
				if _, ok := indivPriors[p.PlayerID]; !ok {
					uncalIDs = append(uncalIDs, p.PlayerID)
				}
			}
			anyUncal = len(uncalIDs) > 0
			if anyUncal {
				for _, p := range m.Players {
					for _, uid := range uncalIDs {
						if uid == p.PlayerID {
							continue
						}
						deps := res.facedUncal[p.PlayerID]
						if deps == nil {
							deps = make(map[int64]bool)
							res.facedUncal[p.PlayerID] = deps
						}
						deps[uid] = true
					}
				}
			}
		}

		if m.Mode == Match2v2 {
			apply2v2Match(m, batchCal, false, getIndiv, getPair, updater, snapIndiv, snapPair, indivPriors, pairPriors, calGroupsIndiv, calGroupsPairs, anyUncal, maxTier, calTarget, maxPerOpp, &res)
		} else {
			applyFFAMatch(m, batchCal, false, getIndiv, updater, snapIndiv, indivPriors, calGroupsIndiv, anyUncal, maxTier, calTarget, maxPerOpp, &res)
		}
	}

	if batchCal {
		for id, groups := range calGroupsIndiv {
			st := res.indiv[id]
			if capturePriors {
				if st.calCredits >= calTarget {
					rB, rdB, volB, _ := solveCalibrationBatch(groups)
					res.calibratedIndiv[id] = priorSnapshot{rating: rB, rd: rdB, vol: volB}
				} else if finalizeAll && st.games > 0 {
					for idx, grp := range groups {
						others := make([]matchOppGroup, 0, len(groups)-1)
						others = append(others, groups[:idx]...)
						others = append(others, groups[idx+1:]...)
						rL, rdL, volL, _ := solveCalibrationBatch(others)
						res.looIndiv[MatchPlayerKey{MatchID: grp.matchID, PlayerID: id}] = priorSnapshot{rating: rL, rd: rdL, vol: volL}
					}
				}
			}
			if !capturePriors {
				rB, rdB, volB, bDeltas := solveCalibrationBatch(groups)
				perGameRD := 0.0
				if len(groups) > 0 {
					perGameRD = (rdB - 350.0) / float64(len(groups))
				}
				for _, grp := range groups {
					rawD := bDeltas[grp.matchID]
					res.deltas[MatchPlayerKey{MatchID: grp.matchID, PlayerID: id}] = MatchDelta{
						Delta:             round1(rawD),
						ConservativeDelta: round1(rawD - ConservativeMultiplier*perGameRD),
						Provisional:       grp.provisional,
					}
				}
				if _, hasPrior := indivPriors[id]; !hasPrior {
					st.rating, st.rd, st.vol = rB, rdB, volB
				}
			}
		}
		for k, groups := range calGroupsPairs {
			st := res.pairs[k]
			if capturePriors {
				if st.calCredits >= calTarget {
					rB, rdB, volB, _ := solveCalibrationBatch(groups)
					res.calibratedPairs[k] = priorSnapshot{rating: rB, rd: rdB, vol: volB}
				} else if finalizeAll && st.games > 0 {
					for idx, grp := range groups {
						others := make([]matchOppGroup, 0, len(groups)-1)
						others = append(others, groups[:idx]...)
						others = append(others, groups[idx+1:]...)
						rL, rdL, volL, _ := solveCalibrationBatch(others)
						res.looPairs[pairMatchKey{matchID: grp.matchID, pair: k}] = priorSnapshot{rating: rL, rd: rdL, vol: volL}
					}
				}
			}
			if !capturePriors {
				if _, hasPrior := pairPriors[k]; !hasPrior {
					rB, rdB, volB, _ := solveCalibrationBatch(groups)
					st.rating, st.rd, st.vol = rB, rdB, volB
				}
			}
		}
	}

	return res
}

// applyForwardMatches rates post-seal matches chronologically on top of a sealed pre-seal passResult
// without revisiting any pre-seal calibration priors or pre-seal match deltas.
func applyForwardMatches(res *passResult, matches []FinishedMatch, updater func(*ratingState, []oppOutcome), maxTier, calTarget, maxPerOpp int) {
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
			apply2v2Match(m, false, true, getIndiv, getPair, updater, snapIndiv, snapPair, nil, nil, nil, nil, false, maxTier, calTarget, maxPerOpp, res)
		} else {
			applyFFAMatch(m, false, true, getIndiv, updater, snapIndiv, nil, nil, false, maxTier, calTarget, maxPerOpp, res)
		}
	}
}

type overallModeEntry struct {
	mode     MatchMode
	order    int
	row      StandingRow
	baseCons float64
	baseLo   float64
	baseHi   float64
	baseSeal float64
}

func evalOverallScore(entries []overallModeEntry, pick func(overallModeEntry) float64) float64 {
	sorted := slices.Clone(entries)
	slices.SortFunc(sorted, func(a, b overallModeEntry) int {
		if c := cmp.Compare(pick(b), pick(a)); c != 0 {
			return c
		}
		if a.row.Provisional != b.row.Provisional {
			if !a.row.Provisional {
				return -1
			}
			return 1
		}
		if c := cmp.Compare(b.row.Games, a.row.Games); c != 0 {
			return c
		}
		return cmp.Compare(a.order, b.order)
	})
	total := pick(sorted[0])
	for _, e := range sorted[1:] {
		total += OverallSecondaryUplift(pick(e), e.row.CalibrationGames, e.row.CalibrationTarget)
	}
	return total
}

func (g *RatingEngine) rateOverallAtSeal(matches []FinishedMatch, asOf, sealAt time.Time) SeasonStandings {
	var m1v1, m3p, m4p, allFFA []FinishedMatch
	for _, m := range matches {
		switch m.Mode {
		case Match1v1:
			m1v1 = append(m1v1, m)
			allFFA = append(allFFA, m)
		case Match3p:
			m3p = append(m3p, m)
			allFFA = append(allFFA, m)
		case Match4p:
			m4p = append(m4p, m)
			allFFA = append(allFFA, m)
		}
	}
	s1 := g.RateModeAtSeal(Match1v1, m1v1, asOf, sealAt)
	s3 := g.RateModeAtSeal(Match3p, m3p, asOf, sealAt)
	s4 := g.RateModeAtSeal(Match4p, m4p, asOf, sealAt)

	slices.SortStableFunc(allFFA, func(a, b FinishedMatch) int {
		return a.FinishedAt.Compare(b.FinishedAt)
	})
	activity := make(map[int64]*ratingState)
	for _, m := range allFFA {
		for _, p := range m.Players {
			st, ok := activity[p.PlayerID]
			if !ok {
				st = &ratingState{id: p.PlayerID, name: p.Name}
				activity[p.PlayerID] = st
			}
			recordActivity(st, m.FinishedAt, MaxInactivityTier)
		}
	}

	byPlayer := make(map[int64][]overallModeEntry)
	addRows := func(mode MatchMode, order int, rows []StandingRow) {
		for _, r := range rows {
			base := r.ConservativeRating + r.InactivityPenalty
			lo, hi, seal := base, base, base
			if r.RangeLow != nil {
				lo = *r.RangeLow + r.InactivityPenalty
			}
			if r.RangeHigh != nil {
				hi = *r.RangeHigh + r.InactivityPenalty
			}
			if r.RangeSealedNow != nil {
				seal = *r.RangeSealedNow + r.InactivityPenalty
			}
			byPlayer[r.PlayerID] = append(byPlayer[r.PlayerID], overallModeEntry{
				mode: mode, order: order, row: r, baseCons: base, baseLo: lo, baseHi: hi, baseSeal: seal,
			})
		}
	}
	addRows(Match1v1, 0, s1.Individual)
	addRows(Match3p, 1, s3.Individual)
	addRows(Match4p, 2, s4.Individual)

	indRows := make([]StandingRow, 0, len(byPlayer))
	calibratedCount := 0
	for id, entries := range byPlayer {
		slices.SortFunc(entries, func(a, b overallModeEntry) int {
			if c := cmp.Compare(b.baseCons, a.baseCons); c != 0 {
				return c
			}
			if a.row.Provisional != b.row.Provisional {
				if !a.row.Provisional {
					return -1
				}
				return 1
			}
			if c := cmp.Compare(b.row.Games, a.row.Games); c != 0 {
				return c
			}
			return cmp.Compare(a.order, b.order)
		})

		primary := entries[0]
		primaryStr := string(primary.mode)
		var modeBonus float64
		var s1v1, s3p, s4p *float64
		var u1v1, u3p, u4p *float64
		anyCal := false
		anyBand := false
		anySeal := false
		var games, wins, draws, losses int
		for i, e := range entries {
			v := round1(e.baseCons)
			switch e.mode {
			case Match1v1:
				s1v1 = &v
			case Match3p:
				s3p = &v
			case Match4p:
				s4p = &v
			}
			if i > 0 {
				u := OverallSecondaryUplift(e.baseCons, e.row.CalibrationGames, e.row.CalibrationTarget)
				modeBonus += u
				uv := round1(u)
				switch e.mode {
				case Match1v1:
					u1v1 = &uv
				case Match3p:
					u3p = &uv
				case Match4p:
					u4p = &uv
				}
			}
			if !e.row.Provisional {
				anyCal = true
			}
			if e.row.RangeLow != nil && e.row.RangeHigh != nil {
				anyBand = true
			}
			if e.row.RangeSealedNow != nil {
				anySeal = true
			}
			games += e.row.Games
			wins += e.row.Wins
			draws += e.row.Draws
			losses += e.row.Losses
		}

		tier := 0
		if st, ok := activity[id]; ok {
			tier = advanceInactivityTier(st.inactivityTier, st.lastPlayed, asOf, MaxInactivityTier)
		}
		penalty := InactivityPenaltyForTier(tier)
		cons := primary.baseCons + modeBonus - penalty
		provisional := !anyCal
		if !provisional {
			calibratedCount++
		}

		calRow := primary.row
		if provisional {
			bestFrac := -1.0
			for _, e := range entries {
				frac := 0.0
				if e.row.CalibrationTarget > 0 {
					frac = float64(e.row.CalibrationGames) / float64(e.row.CalibrationTarget)
				}
				if frac > bestFrac || (frac == bestFrac && e.order < primary.order) {
					bestFrac = frac
					calRow = e.row
				}
			}
		}

		var rangeLow, rangeHigh, rangeSealedNow *float64
		var rangeDeps []BandDependency
		if anyBand {
			loVal := evalOverallScore(entries, func(e overallModeEntry) float64 { return e.baseLo }) - penalty
			hiVal := evalOverallScore(entries, func(e overallModeEntry) float64 { return e.baseHi }) - penalty
			sealVal := evalOverallScore(entries, func(e overallModeEntry) float64 { return e.baseSeal }) - penalty
			cLo := round1(math.Min(loVal, hiVal))
			cHi := round1(math.Max(loVal, hiVal))
			if cHi-cLo >= 0.5 || (anySeal && math.Abs(sealVal-cons) >= 1.0) {
				rangeLow, rangeHigh = &cLo, &cHi
				if anySeal {
					cSeal := round1(sealVal)
					rangeSealedNow = &cSeal
				}
				type depEntry struct {
					dep   BandDependency
					order int
					ratio float64
				}
				merged := make(map[string]depEntry)
				for _, e := range entries {
					for _, d := range e.row.RangeDependsOn {
						key := strings.ToLower(d.Player)
						ratio := 1.0
						if d.CalibrationTarget > 0 {
							ratio = float64(d.CalibrationGames) / float64(d.CalibrationTarget)
						}
						prev, exists := merged[key]
						if !exists || ratio < prev.ratio || (ratio == prev.ratio && e.order < prev.order) {
							merged[key] = depEntry{dep: d, order: e.order, ratio: ratio}
						}
					}
				}
				if len(merged) > 0 {
					rangeDeps = make([]BandDependency, 0, len(merged))
					for _, entry := range merged {
						rangeDeps = append(rangeDeps, entry.dep)
					}
					sortBandDependencies(rangeDeps)
				}
			}
		}

		indRows = append(indRows, StandingRow{
			PlayerID:             id,
			Name:                 primary.row.Name,
			Rating:               primary.row.Rating,
			RD:                   primary.row.RD,
			ConservativeRating:   round1(cons),
			InactivityTier:       tier,
			InactivityPenalty:    penalty,
			ModeBonus:            round1(modeBonus),
			ModePrimary:          &primaryStr,
			Mode1v1Score:         s1v1,
			Mode3pScore:          s3p,
			Mode4pScore:          s4p,
			Mode1v1Uplift:        u1v1,
			Mode3pUplift:         u3p,
			Mode4pUplift:         u4p,
			Provisional:          provisional,
			CalibrationGames:     calRow.CalibrationGames,
			CalibrationTarget:    calRow.CalibrationTarget,
			CalibrationOpponents: calRow.CalibrationOpponents,
			RangeLow:             rangeLow,
			RangeHigh:            rangeHigh,
			RangeSealedNow:       rangeSealedNow,
			RangeDependsOn:       rangeDeps,
			Games:                games,
			Wins:                 wins,
			Draws:                draws,
			Losses:               losses,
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

	deltas := make(map[MatchPlayerKey]MatchDelta, len(s1.MatchDeltas)+len(s3.MatchDeltas)+len(s4.MatchDeltas))
	for k, v := range s1.MatchDeltas {
		deltas[k] = v
	}
	for k, v := range s3.MatchDeltas {
		deltas[k] = v
	}
	for k, v := range s4.MatchDeltas {
		deltas[k] = v
	}

	return SeasonStandings{
		Individual:                indRows,
		MatchDeltas:               deltas,
		CalibratedCount:           calibratedCount,
		CalibrationTarget:         CalibrationThreshold,
		CalibrationMaxPerOpponent: CalibrationMaxPerOpponent,
		ConservativeFactor:        ConservativeMultiplier,
		MaxInactivityTier:         MaxInactivityTier,
		MaxUpsetShield:            UpsetShieldMax,
		Settled:                   s1.Settled && s3.Settled && s4.Settled,
	}
}

func buildStandings(
	mode MatchMode,
	pass passResult,
	lowPass *passResult,
	highPass *passResult,
	sealNowPass *passResult,
	asOf time.Time,
	maxTier int,
	calTarget int,
	maxPerOpp int,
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
		provisional := st.calCredits < calTarget
		if !provisional {
			calibratedCount++
		}
		calGames := st.calCredits
		if calGames > calTarget {
			calGames = calTarget
		}

		var rangeLow, rangeHigh, rawLow, rawHigh, rangeSealedNow, rawRangeSealedNow *float64
		var rangeDeps []BandDependency
		if st.hasRD && lowPass != nil && highPass != nil {
			if lSt, okL := lowPass.indiv[st.id]; okL {
				if hSt, okH := highPass.indiv[st.id]; okH {
					lCons := lSt.rating - ConservativeMultiplier*lSt.rd - penalty
					hCons := hSt.rating - ConservativeMultiplier*hSt.rd - penalty
					cLo := round1(math.Min(lCons, hCons))
					cHi := round1(math.Max(lCons, hCons))
					rLo := round1(math.Min(lSt.rating, hSt.rating))
					rHi := round1(math.Max(lSt.rating, hSt.rating))
					var sCons, sRaw float64
					okS := false
					if sealNowPass != nil {
						if sSt, ok := sealNowPass.indiv[st.id]; ok {
							sCons = sSt.rating - ConservativeMultiplier*sSt.rd - penalty
							sRaw = sSt.rating
							okS = true
						}
					}
					directUncal := len(pass.facedUncal[st.id]) > 0
					hasSealShift := okS && math.Abs(sCons-cons) >= 1.0
					if (directUncal || hasSealShift) && (cHi-cLo >= 0.5 || rHi-rLo >= 0.5 || hasSealShift) {
						rangeLow, rangeHigh = &cLo, &cHi
						rawLow, rawHigh = &rLo, &rHi
						if okS {
							cSeal := round1(sCons)
							rSeal := round1(sRaw)
							rangeSealedNow = &cSeal
							rawRangeSealedNow = &rSeal
						}
						if directUncal {
							rangeDeps = make([]BandDependency, 0, len(pass.facedUncal[st.id]))
							for uid := range pass.facedUncal[st.id] {
								opp, ok := pass.indiv[uid]
								if !ok {
									continue
								}
								cg := opp.calCredits
								if cg > calTarget {
									cg = calTarget
								}
								rangeDeps = append(rangeDeps, BandDependency{
									Player:            opp.name,
									CalibrationGames:  cg,
									CalibrationTarget: calTarget,
									Capped:            maxPerOpp > 0,
								})
							}
							sortBandDependencies(rangeDeps)
						}
					}
				}
			}
		}

		var placements []int
		if mode == Match3p {
			placements = []int{st.places[0], st.places[1], st.places[2]}
		} else if mode == Match4p {
			placements = []int{st.places[0], st.places[1], st.places[2], st.places[3]}
		}

		shield := st.upsetShield
		maxTierSeen := st.maxInactivityTier
		if !provisional && tier > maxTierSeen {
			maxTierSeen = tier
		}
		indRows = append(indRows, StandingRow{
			PlayerID:             st.id,
			Name:                 st.name,
			Rating:               round1(st.rating),
			RD:                   rd,
			ConservativeRating:   round1(cons),
			InactivityTier:       tier,
			InactivityPenalty:    penalty,
			MaxInactivityTier:    maxTierSeen,
			UpsetShield:          &shield,
			PeakUpsetShield:      st.peakUpsetShield,
			UpsetShieldEarned:    st.upsetShieldEarned,
			FullShieldAt:         st.fullShieldAt,
			CalibratedAt:         st.calibratedAt,
			Provisional:          provisional,
			CalibrationGames:     calGames,
			CalibrationTarget:    calTarget,
			CalibrationOpponents: st.distinctOpponents(),
			RangeLow:             rangeLow,
			RangeHigh:            rangeHigh,
			RawRangeLow:          rawLow,
			RawRangeHigh:         rawHigh,
			RangeSealedNow:       rangeSealedNow,
			RawRangeSealedNow:    rawRangeSealedNow,
			RangeDependsOn:       rangeDeps,
			Games:                st.games,
			Wins:                 st.wins,
			Draws:                st.draws,
			Losses:               st.losses,
			Placements:           placements,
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
		provisional := st.calCredits < calTarget
		calGames := st.calCredits
		if calGames > calTarget {
			calGames = calTarget
		}
		pairRows = append(pairRows, PairStandingRow{
			PlayerA:              st.name,
			PlayerB:              st.nameB,
			Rating:               round1(st.rating),
			RD:                   rd,
			ConservativeRating:   round1(cons),
			InactivityTier:       tier,
			InactivityPenalty:    penalty,
			UpsetShield:          st.upsetShield,
			Provisional:          provisional,
			CalibrationGames:     calGames,
			CalibrationTarget:    calTarget,
			CalibrationOpponents: st.distinctOpponents(),
			Games:                st.games,
			Wins:                 st.wins,
			Draws:                st.draws,
			Losses:               st.losses,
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
		Individual:                indRows,
		Pairs:                     pairRows,
		MatchDeltas:               pass.deltas,
		CalibratedCount:           calibratedCount,
		CalibrationTarget:         calTarget,
		CalibrationMaxPerOpponent: maxPerOpp,
		ConservativeFactor:        ConservativeMultiplier,
		MaxInactivityTier:         maxTier,
		MaxUpsetShield:            UpsetShieldMax,
	}
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

// glickoDPairWeight returns Glicko-D's Golden Ratio pairwise weight w_N = phi^(N-2) / (N-1)
// for an N-player free-for-all table (W(N) = phi^(N-2) effective 1v1 match equivalents).
func glickoDPairWeight(n int) float64 {
	switch n {
	case 2:
		return 1.0
	case 3:
		return math.Phi / 2.0
	case 4:
		return (math.Phi * math.Phi) / 3.0
	default:
		if n <= 2 {
			return 1.0
		}
		return math.Pow(math.Phi, float64(n-2)) / float64(n-1)
	}
}

func applyFFAMatch(
	m FinishedMatch,
	batchCal bool,
	postSeal bool,
	getIndiv func(FinishedPlayer) *ratingState,
	updater func(*ratingState, []oppOutcome),
	snapIndiv func(*ratingState) (float64, float64),
	indivPriors map[int64]priorSnapshot,
	calGroupsIndiv map[int64][]matchOppGroup,
	anyUncal bool,
	maxTier int,
	calTarget int,
	maxPerOpp int,
	res *passResult,
) {
	n := len(m.Players)
	if n < 2 {
		return
	}
	states := make([]*ratingState, n)
	snapRating := make([]float64, n)
	snapRD := make([]float64, n)
	snapCredits := make([]int, n)
	rankKey := make([]int, n)
	for i, p := range m.Players {
		states[i] = getIndiv(p)
		snapRating[i], snapRD[i] = snapIndiv(states[i])
		snapCredits[i] = states[i].calCredits
		rankKey[i] = effectiveRankKey(p, m.RulingForfeitPlayerID)
	}

	pairWeight := glickoDPairWeight(n)

	minRank := slices.Min(rankKey)
	for i := 0; i < n; i++ {
		var opps []oppOutcome
		for j := 0; j < n; j++ {
			if i == j {
				continue
			}
			if m.Players[i].Result == "timed_out" && m.Players[j].Result == "timed_out" {
				continue
			}
			score := 0.5
			if rankKey[i] < rankKey[j] {
				score = 1.0
			} else if rankKey[i] > rankKey[j] {
				score = 0.0
			}
			freeProt := 0.0
			if postSeal && snapCredits[i] >= calTarget && snapCredits[j] < calTarget {
				freeProt = PostSealUncalProtection(snapCredits[j], calTarget)
			}
			opps = append(opps, oppOutcome{
				rating:         snapRating[j],
				rd:             snapRD[j],
				score:          score,
				teamScale:      1.0,
				weight:         pairWeight,
				freeProtection: freeProt,
			})
		}

		st := states[i]
		if batchCal && st.calCredits < calTarget {
			calGroupsIndiv[st.id] = append(calGroupsIndiv[st.id], matchOppGroup{
				matchID:     m.MatchID,
				provisional: anyUncal,
				opps:        opps,
			})
		}
		_, hasPrior := indivPriors[st.id]
		if !(batchCal && hasPrior && st.calCredits < calTarget) {
			key := MatchPlayerKey{MatchID: m.MatchID, PlayerID: st.id}
			before, beforeRD := st.rating, st.rd
			expected := weightedExpectedScore(st, opps)
			adjusted, shieldDelta, shieldAfter := applyUpsetShield(st, opps, calTarget)
			recordShieldStats(st, shieldDelta, shieldAfter, m.FinishedAt)
			updater(st, adjusted)
			res.deltas[key] = MatchDelta{
				Delta:             round1(st.rating - before),
				ConservativeDelta: round1((st.rating - ConservativeMultiplier*st.rd) - (before - ConservativeMultiplier*beforeRD)),
				Provisional:       anyUncal,
				ShieldDelta:       shieldDelta,
				ShieldAfter:       shieldAfter,
				ExpectedScore:     expected,
			}
		}

		oppIDs := make([]int64, 0, n-1)
		for j := 0; j < n; j++ {
			if j != i {
				oppIDs = append(oppIDs, states[j].id)
			}
		}
		st.recordFFACalibration(oppIDs, maxPerOpp)
		st.games++
		recordActivity(st, m.FinishedAt, maxTier)
		markCalibrated(st, calTarget, m.FinishedAt)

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
	places := Places(m.Players, m.RulingForfeitPlayerID)
	for i, pl := range places {
		if pl >= 1 && pl <= 4 {
			states[i].places[pl-1]++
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
	postSeal bool,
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
	maxPerOpp int,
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
	t1SnapCredits := [2]int{t1States[0].calCredits, t1States[1].calCredits}
	t2SnapCredits := [2]int{t2States[0].calCredits, t2States[1].calCredits}

	t1AvgR := (t1SnapR[0] + t1SnapR[1]) / 2.0
	t2AvgR := (t2SnapR[0] + t2SnapR[1]) / 2.0
	t1QuadRD := math.Sqrt((t1SnapRD[0]*t1SnapRD[0] + t1SnapRD[1]*t1SnapRD[1]) / 2.0)
	t2QuadRD := math.Sqrt((t2SnapRD[0]*t2SnapRD[0] + t2SnapRD[1]*t2SnapRD[1]) / 2.0)

	// RB48 2v2 individual update: sqrt(2) expected-score scaling, and
	// w_match = (1/sqrt(2)) * g(phi_teammate) for Bayesian teammate clarity + dilution.
	sqrt2 := math.Sqrt(2.0)
	invSqrt2 := 1.0 / sqrt2
	updateTeamIndiv := func(team []*ratingState, oppTeam []*ratingState, snapRD [2]float64, ownCredits, oppCredits [2]int, ownTeamR, oppR, oppRD, score float64) {
		oppPair := pairKey{low: oppTeam[0].id, high: oppTeam[1].id}
		if oppPair.low > oppPair.high {
			oppPair.low, oppPair.high = oppPair.high, oppPair.low
		}
		for i, st := range team {
			mateRD := snapRD[1-i]
			wTeam := glickoG(mateRD / glickoScale)
			freeProt := 0.0
			if postSeal && ownCredits[i] >= calTarget {
				freeProt = max(
					PostSealUncalProtection(ownCredits[1-i], calTarget),
					PostSealUncalProtection(oppCredits[0], calTarget),
					PostSealUncalProtection(oppCredits[1], calTarget),
				)
			}
			opps := []oppOutcome{{
				rating:         oppR,
				rd:             oppRD,
				score:          score,
				teamScale:      sqrt2,
				weight:         invSqrt2 * wTeam,
				selfRating:     ownTeamR,
				hasSelfRating:  true,
				freeProtection: freeProt,
			}}
			if batchCal && st.calCredits < calTarget {
				calGroupsIndiv[st.id] = append(calGroupsIndiv[st.id], matchOppGroup{
					matchID:     m.MatchID,
					provisional: anyUncal,
					opps:        opps,
				})
			}
			_, hasPrior := indivPriors[st.id]
			if !(batchCal && hasPrior && st.calCredits < calTarget) {
				key := MatchPlayerKey{MatchID: m.MatchID, PlayerID: st.id}
				before, beforeRD := st.rating, st.rd
				expected := weightedExpectedScore(st, opps)
				adjusted, shieldDelta, shieldAfter := applyUpsetShield(st, opps, calTarget)
				recordShieldStats(st, shieldDelta, shieldAfter, m.FinishedAt)
				updater(st, adjusted)
				res.deltas[key] = MatchDelta{
					Delta:             round1(st.rating - before),
					ConservativeDelta: round1((st.rating - ConservativeMultiplier*st.rd) - (before - ConservativeMultiplier*beforeRD)),
					Provisional:       anyUncal,
					ShieldDelta:       shieldDelta,
					ShieldAfter:       shieldAfter,
					ExpectedScore:     expected,
				}
			}
			st.record2v2Calibration(oppPair, maxPerOpp)
			recordWDL(st, score, m.FinishedAt, maxTier)
			markCalibrated(st, calTarget, m.FinishedAt)
		}
	}

	updateTeamIndiv(t1States, t2States, t1SnapRD, t1SnapCredits, t2SnapCredits, t1AvgR, t2AvgR, t2QuadRD, s1Score)
	updateTeamIndiv(t2States, t1States, t2SnapRD, t2SnapCredits, t1SnapCredits, t2AvgR, t1AvgR, t1QuadRD, s2Score)

	// Fixed pairs are rated as atomic N=1 units against the opposing pair or random team average.
	t1Fixed := t1[0].IsFixedPair && t1[1].IsFixedPair
	t2Fixed := t2[0].IsFixedPair && t2[1].IsFixedPair
	if t1Fixed || t2Fixed {
		var p1, p2 *ratingState
		var k1, k2 pairKey
		p1R, p1RD := t1AvgR, t1QuadRD
		p2R, p2RD := t2AvgR, t2QuadRD
		p1FreeProt := max(PostSealUncalProtection(t2SnapCredits[0], calTarget), PostSealUncalProtection(t2SnapCredits[1], calTarget))
		p2FreeProt := max(PostSealUncalProtection(t1SnapCredits[0], calTarget), PostSealUncalProtection(t1SnapCredits[1], calTarget))
		var p1Credits, p2Credits int
		if t1Fixed {
			k1, _, _ = canonicalPair(t1[0], t1[1])
			p1 = getPair(t1[0], t1[1])
			p1R, p1RD = snapPair(k1, p1)
			p1Credits = p1.calCredits
		}
		if t2Fixed {
			k2, _, _ = canonicalPair(t2[0], t2[1])
			p2 = getPair(t2[0], t2[1])
			p2R, p2RD = snapPair(k2, p2)
			p2Credits = p2.calCredits
		}
		if t2Fixed {
			p1FreeProt = PostSealUncalProtection(p2Credits, calTarget)
		}
		if t1Fixed {
			p2FreeProt = PostSealUncalProtection(p1Credits, calTarget)
		}
		updateFixedPair := func(k pairKey, oppK pairKey, st *ratingState, ownCredits int, oppFreeProt, oppR, oppRD, score float64) {
			freeProt := 0.0
			if postSeal && ownCredits >= calTarget {
				freeProt = oppFreeProt
			}
			opps := []oppOutcome{{rating: oppR, rd: oppRD, score: score, teamScale: 1.0, weight: 1.0, freeProtection: freeProt}}
			if batchCal && st.calCredits < calTarget {
				calGroupsPairs[k] = append(calGroupsPairs[k], matchOppGroup{
					matchID:     m.MatchID,
					provisional: anyUncal,
					opps:        opps,
				})
			}
			_, hasPrior := pairPriors[k]
			if !(batchCal && hasPrior && st.calCredits < calTarget) {
				adjusted, _, _ := applyUpsetShield(st, opps, calTarget)
				updater(st, adjusted)
			}
			st.record2v2Calibration(oppK, maxPerOpp)
			recordWDL(st, score, m.FinishedAt, maxTier)
		}
		oppK1 := pairKey{low: t2States[0].id, high: t2States[1].id}
		if oppK1.low > oppK1.high {
			oppK1.low, oppK1.high = oppK1.high, oppK1.low
		}
		oppK2 := pairKey{low: t1States[0].id, high: t1States[1].id}
		if oppK2.low > oppK2.high {
			oppK2.low, oppK2.high = oppK2.high, oppK2.low
		}
		if p1 != nil {
			updateFixedPair(k1, oppK1, p1, p1Credits, p1FreeProt, p2R, p2RD, s1Score)
		}
		if p2 != nil {
			updateFixedPair(k2, oppK2, p2, p2Credits, p2FreeProt, p1R, p1RD, s2Score)
		}
	}
}

func sortBandDependencies(deps []BandDependency) {
	slices.SortFunc(deps, func(a, b BandDependency) int {
		if c := cmp.Compare(strings.ToLower(a.Player), strings.ToLower(b.Player)); c != 0 {
			return c
		}
		return cmp.Compare(a.Player, b.Player)
	})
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
