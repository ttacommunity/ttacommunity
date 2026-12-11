// Pluggable season rating engines for TTA Pulse (Glicko-2 and pairwise Elo).
package pulse

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"
)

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

// StandingRow is one player's seasonal ranking entry.
type StandingRow struct {
	Rank     int
	PlayerID int64
	Name     string
	Rating   float64
	RD       *float64
	Games    int
	Wins     int
	Draws    int
	Losses   int
}

// PairStandingRow is one fixed 2v2 pair's seasonal ranking entry.
type PairStandingRow struct {
	Rank    int
	PlayerA string
	PlayerB string
	Rating  float64
	RD      *float64
	Games   int
	Wins    int
	Draws   int
	Losses  int
}

// SeasonStandings holds both individual rankings and (for 2v2) fixed-pair rankings.
type SeasonStandings struct {
	Model      string
	Individual []StandingRow
	Pairs      []PairStandingRow
}

// RatingEngine computes seasonal standings from a chronologically ordered slice of finished matches.
type RatingEngine interface {
	Name() string
	Rate(matches []FinishedMatch) SeasonStandings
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
	id     int64
	name   string
	nameB  string
	rating float64
	rd     float64
	vol    float64
	games  int
	wins   int
	draws  int
	losses int
	hasRD  bool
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
	return rateMatches("elo", false, matches, updateElo)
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

// --- Glicko-2 Engine ---

type glicko2Engine struct{}

func (g *glicko2Engine) Name() string { return "glicko2" }

func (g *glicko2Engine) Rate(matches []FinishedMatch) SeasonStandings {
	return rateMatches("glicko2", true, matches, updateGlicko2)
}

const (
	glickoScale = 173.7178
	glickoTau   = 0.5
	glickoEps   = 1e-6
)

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
		g := 1.0 / math.Sqrt(1.0+3.0*phiJ*phiJ/(math.Pi*math.Pi))
		e := 1.0 / (1.0 + math.Exp(-g*(mu-muJ)))
		vInv += g * g * e * (1.0 - e)
		deltaSum += g * (o.score - e)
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

// --- Shared Match Processing ---

type oppOutcome struct {
	rating float64
	rd     float64
	score  float64
}

func newRatingState(id int64, name, nameB string, hasRD bool) *ratingState {
	return &ratingState{id: id, name: name, nameB: nameB, rating: 1500, rd: 350, vol: 0.06, hasRD: hasRD}
}

func rateMatches(model string, hasRD bool, matches []FinishedMatch, updater func(*ratingState, []oppOutcome)) SeasonStandings {
	indiv := make(map[int64]*ratingState)
	pairs := make(map[pairKey]*ratingState)

	getIndiv := func(p FinishedPlayer) *ratingState {
		st, ok := indiv[p.PlayerID]
		if !ok {
			st = newRatingState(p.PlayerID, p.Name, "", hasRD)
			indiv[p.PlayerID] = st
		}
		return st
	}
	getPair := func(a, b FinishedPlayer) *ratingState {
		k, na, nb := canonicalPair(a, b)
		st, ok := pairs[k]
		if !ok {
			st = newRatingState(0, na, nb, hasRD)
			pairs[k] = st
		}
		return st
	}

	for _, m := range matches {
		if m.Mode == Match2v2 {
			apply2v2Match(m, getIndiv, getPair, updater)
		} else {
			applyFFAMatch(m, getIndiv, updater)
		}
	}

	indRows := make([]StandingRow, 0, len(indiv))
	for _, st := range indiv {
		var rd *float64
		if st.hasRD {
			v := math.Round(st.rd*10) / 10
			rd = &v
		}
		indRows = append(indRows, StandingRow{
			PlayerID: st.id,
			Name:     st.name,
			Rating:   math.Round(st.rating*10) / 10,
			RD:       rd,
			Games:    st.games,
			Wins:     st.wins,
			Draws:    st.draws,
			Losses:   st.losses,
		})
	}
	slices.SortFunc(indRows, func(a, b StandingRow) int {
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
	for i := range indRows {
		indRows[i].Rank = i + 1
	}

	pairRows := make([]PairStandingRow, 0, len(pairs))
	for _, st := range pairs {
		var rd *float64
		if st.hasRD {
			v := math.Round(st.rd*10) / 10
			rd = &v
		}
		pairRows = append(pairRows, PairStandingRow{
			PlayerA: st.name,
			PlayerB: st.nameB,
			Rating:  math.Round(st.rating*10) / 10,
			RD:      rd,
			Games:   st.games,
			Wins:    st.wins,
			Draws:   st.draws,
			Losses:  st.losses,
		})
	}
	slices.SortFunc(pairRows, func(a, b PairStandingRow) int {
		if c := cmp.Compare(b.Rating, a.Rating); c != 0 {
			return c
		}
		if c := cmp.Compare(b.Games, a.Games); c != 0 {
			return c
		}
		return cmp.Compare(a.PlayerA+a.PlayerB, b.PlayerA+b.PlayerB)
	})
	for i := range pairRows {
		pairRows[i].Rank = i + 1
	}

	return SeasonStandings{Model: model, Individual: indRows, Pairs: pairRows}
}

func applyFFAMatch(m FinishedMatch, getIndiv func(FinishedPlayer) *ratingState, updater func(*ratingState, []oppOutcome)) {
	n := len(m.Players)
	if n < 2 {
		return
	}
	// Snapshot pre-match ratings so every pairwise comparison in the table uses simultaneous ratings.
	states := make([]*ratingState, n)
	snapRating := make([]float64, n)
	snapRD := make([]float64, n)
	rankKey := make([]int, n)
	for i, p := range m.Players {
		states[i] = getIndiv(p)
		snapRating[i] = states[i].rating
		snapRD[i] = states[i].rd
		rankKey[i] = effectiveRankKey(p, m.RulingForfeitPlayerID)
	}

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
			opps = append(opps, oppOutcome{rating: snapRating[j], rd: snapRD[j], score: score})
		}
		updater(states[i], opps)
		states[i].games++
		if rankKey[i] == minRank {
			// Check whether tied for 1st.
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

	// Individual 2v2 ratings update against opponent team average rating & RD.
	t1States := []*ratingState{getIndiv(t1[0]), getIndiv(t1[1])}
	t2States := []*ratingState{getIndiv(t2[0]), getIndiv(t2[1])}
	t1AvgR := (t1States[0].rating + t1States[1].rating) / 2
	t2AvgR := (t2States[0].rating + t2States[1].rating) / 2
	t1AvgRD := (t1States[0].rd + t1States[1].rd) / 2
	t2AvgRD := (t2States[0].rd + t2States[1].rd) / 2

	for _, st := range t1States {
		updater(st, []oppOutcome{{rating: t2AvgR, rd: t2AvgRD, score: s1Score}})
		recordWDL(st, s1Score)
	}
	for _, st := range t2States {
		updater(st, []oppOutcome{{rating: t1AvgR, rd: t1AvgRD, score: s2Score}})
		recordWDL(st, s2Score)
	}

	// Fixed pairs get their own dedicated pair rating (facing either another fixed pair or the random team average).
	t1Fixed := t1[0].IsFixedPair && t1[1].IsFixedPair
	t2Fixed := t2[0].IsFixedPair && t2[1].IsFixedPair
	if t1Fixed || t2Fixed {
		var p1, p2 *ratingState
		p1R, p1RD := t1AvgR, t1AvgRD
		p2R, p2RD := t2AvgR, t2AvgRD
		if t1Fixed {
			p1 = getPair(t1[0], t1[1])
			p1R, p1RD = p1.rating, p1.rd
		}
		if t2Fixed {
			p2 = getPair(t2[0], t2[1])
			p2R, p2RD = p2.rating, p2.rd
		}
		if p1 != nil {
			updater(p1, []oppOutcome{{rating: p2R, rd: p2RD, score: s1Score}})
			recordWDL(p1, s1Score)
		}
		if p2 != nil {
			updater(p2, []oppOutcome{{rating: p1R, rd: p1RD, score: s2Score}})
			recordWDL(p2, s2Score)
		}
	}
}

func recordWDL(st *ratingState, score float64) {
	st.games++
	switch {
	case score > 0.5:
		st.wins++
	case score < 0.5:
		st.losses++
	default:
		st.draws++
	}
}
