// Preference-ordered matchmaking for TTA Pulse half-hour slots.
package pulse

import (
	"cmp"
	"math"
	"math/rand/v2"
	"slices"
	"time"
)

const (
	rematchMaxAvoidProb       = 0.95
	rematchGameDecayRate      = 0.45             // ~37% of max after 2 games, ~10% after 5 games
	rematchTimeDecayRate      = 0.02888113252333 // ln(2) / 24h: half-life of 24 hours
	rematchSoftPenalty        = 150.0            // rating-equivalent cost when rematch override triggers
	sealedSeparationPenalty   = 350.0            // below sitoutPriorityBonus (500) and strandPenalty (1000)
	sitoutPriorityBonus       = 500.0            // per missed slot, below strandPenalty (1000)
	emptySlotStepBonus        = 167.0            // ~1/3 of sitoutPriorityBonus per consecutive empty ready slot
	emptySlotMaxBonus         = 500.0            // caps at one full sit-out priority after 3 consecutive empty slots
	queueWaitMaxBonus         = 50.0             // max rating-equivalent priority for waiting longer in the queue
	queueWaitScaleMinutes     = 15.0             // wait-time lead reaching ~63% of queueWaitMaxBonus (~37 pts at 20 min)
	timeoutLowPriorityPenalty = 1e6              // dominates every other metric so frequent-timeout players sit out first
)

// PairKey identifies an unordered pair of members for rematch-avoidance history.
type PairKey struct {
	A, B int64
}

// NewPairKey returns the canonical PairKey for members a and b.
func NewPairKey(a, b int64) PairKey {
	if a > b {
		a, b = b, a
	}
	return PairKey{A: a, B: b}
}

// LastMeeting describes the most recent 1v1 or 2v2 match two members played as opponents.
type LastMeeting struct {
	GamesAfter int
	Age        time.Duration
}

// RematchAvoidProb returns the probability of overriding strict rating-closest matching
// to avoid pairing two players who previously met as opponents.
func RematchAvoidProb(gamesAfter int, age time.Duration) float64 {
	g := float64(max(0, gamesAfter))
	hours := max(0.0, age.Hours())
	return rematchMaxAvoidProb * math.Exp(-rematchGameDecayRate*g) * math.Exp(-rematchTimeDecayRate*hours)
}

// Config controls matchmaking behaviour for a slot.
type Config struct {
	Seating2v2 SeatingPolicy
	// History maps unordered MemberID pairs to their most recent 1v1 or 2v2 meeting as opponents.
	History map[PairKey]LastMeeting
	// SeparateCalibrated softly avoids mixing calibrated and uncalibrated entries once the season seals.
	SeparateCalibrated bool
}

// DefaultConfig returns the standard Pulse matchmaking settings.
func DefaultConfig() Config {
	return Config{Seating2v2: SeatingRandom}
}

// Entry is one ready member in a slot's matchmaking pool, by their member id and TTA username.
// Modes are Preferred (tier 0) and FallbackModes are Fallback (tier 1).
// PartnerIDs lists up to 6 preferred 2v2 partners, members too, in priority order.
// Priority counts recent slots where this member was ready and left unmatched while games launched.
// EmptySlots counts consecutive recent ready slots where no games launched at all.
// JoinedAt records when this member joined the queue (preserved across auto-requeue carry-over).
// LowPriority marks members who timed out regularly and always sit out before normal entries.
type Entry struct {
	MemberID      int64
	Name          string
	Rating        float64
	Calibrated    bool
	Modes         []PreferenceMode
	FallbackModes []PreferenceMode
	PartnerIDs    []int64
	Priority      int
	EmptySlots    int
	JoinedAt      time.Time
	LowPriority   bool
}

// SeatedPlayer is one participant placed into a proposed match.
type SeatedPlayer struct {
	MemberID    int64
	Name        string
	Seat        int
	Team        int
	IsFixedPair bool
}

// MatchProposal is a ready-to-launch match produced by Match.
type MatchProposal struct {
	Mode    MatchMode
	Players []SeatedPlayer
}

// Result holds the proposed matches and any players who could not be placed.
type Result struct {
	Matches   []MatchProposal
	Unmatched []Entry
}

type teamUnit struct {
	a, b    Entry
	isFixed bool
	avg     float64
	prefSum int
}

// Match assigns pool entries into matches. Preferred modes come first: matches are made from them alone, and
// only the entries those leave over are matched again with their Fallback modes too. When players would still
// be left unmatched and enough entries accept 3p or 4p as a Fallback mode, Match retries with a 3p/4p group
// if doing so strictly reduces the number of unmatched players.
func Match(entries []Entry, cfg Config, rng *rand.Rand) Result {
	if rng == nil {
		rng = rand.New(rand.NewPCG(1, 1))
	}
	base := matchPreferredThenFallback(entries, cfg, rng)
	if len(base.Unmatched) == 0 {
		return base
	}
	return rescueWithFFAFallback(entries, base, cfg, rng)
}

func matchPreferredThenFallback(entries []Entry, cfg Config, rng *rand.Rand) Result {
	preferred := make([]Entry, len(entries))
	for i, e := range entries {
		preferred[i] = e
		preferred[i].FallbackModes = nil
	}
	first := matchOnce(preferred, cfg, rng)
	left := make([]Entry, 0, len(first.Unmatched))
	for _, e := range entries {
		if slices.ContainsFunc(first.Unmatched, func(u Entry) bool { return u.MemberID == e.MemberID }) {
			left = append(left, e)
		}
	}
	second := matchOnce(left, cfg, rng)
	return Result{Matches: append(first.Matches, second.Matches...), Unmatched: second.Unmatched}
}

func rescueWithFFAFallback(entries []Entry, base Result, cfg Config, rng *rand.Rand) Result {
	specs := []struct {
		match MatchMode
		mode  PreferenceMode
		size  int
	}{
		{Match3p, Mode3p, 3},
		{Match4p, Mode4p, 4},
	}
	seed1, seed2 := rng.Uint64(), rng.Uint64()
	latest := latestJoinedAt(entries)
	best := base
	bestUnmatchedNormal := countNormal(base.Unmatched)
	bestFallbackSeats := math.MaxInt
	bestMixPenalty := math.Inf(1)
	bestScore := math.Inf(1)

	for _, sp := range specs {
		eligible := filterByMode(entries, sp.mode)
		if len(eligible) < sp.size {
			continue
		}
		if !slices.ContainsFunc(eligible, func(e Entry) bool { return modeTier(e, sp.mode) == 1 }) {
			continue
		}
		slices.SortFunc(eligible, compareByRatingThenWait)
		for i := 0; i <= len(eligible)-sp.size; i++ {
			win := eligible[i : i+sp.size]
			fbSeats := 0
			for _, e := range win {
				if modeTier(e, sp.mode) == 1 {
					fbSeats++
				}
			}
			if fbSeats == 0 {
				continue
			}
			excluded := make(map[int64]bool, sp.size)
			for _, e := range win {
				excluded[e.MemberID] = true
			}
			rest := make([]Entry, 0, len(entries)-sp.size)
			for _, e := range entries {
				if !excluded[e.MemberID] {
					rest = append(rest, e)
				}
			}
			subRNG := rand.New(rand.NewPCG(seed1+uint64(i), seed2+uint64(sp.size)))
			rem := matchPreferredThenFallback(rest, cfg, subRNG)
			if len(rem.Unmatched) >= len(base.Unmatched) {
				continue
			}
			mixPenalty := groupSealedMixPenalty(win, cfg.SeparateCalibrated)
			spread := win[len(win)-1].Rating - win[0].Rating
			var unmatchedWait float64
			for _, u := range rem.Unmatched {
				unmatchedWait += entryWaitBonus(u, latest)
			}
			score := spread + unmatchedWait
			unmatchedNormal := countNormal(rem.Unmatched)
			better := len(rem.Unmatched) < len(best.Unmatched) ||
				(len(rem.Unmatched) == len(best.Unmatched) && unmatchedNormal < bestUnmatchedNormal) ||
				(len(rem.Unmatched) == len(best.Unmatched) && unmatchedNormal == bestUnmatchedNormal && fbSeats < bestFallbackSeats) ||
				(len(rem.Unmatched) == len(best.Unmatched) && unmatchedNormal == bestUnmatchedNormal && fbSeats == bestFallbackSeats && mixPenalty < bestMixPenalty) ||
				(len(rem.Unmatched) == len(best.Unmatched) && unmatchedNormal == bestUnmatchedNormal && fbSeats == bestFallbackSeats && mixPenalty == bestMixPenalty && score < bestScore)
			if better {
				prop := buildFFA(sp.match, win, subRNG)
				matches := append([]MatchProposal{prop}, rem.Matches...)
				best = Result{Matches: matches, Unmatched: rem.Unmatched}
				bestUnmatchedNormal = unmatchedNormal
				bestFallbackSeats = fbSeats
				bestMixPenalty = mixPenalty
				bestScore = score
			}
		}
	}
	return best
}

// matchOnce assigns entries into matches by the modes each lists, maximizing matched players, preference
// satisfaction and rating closeness while honoring mutual 2v2 fixed-partner priority rules.
func matchOnce(entries []Entry, cfg Config, rng *rand.Rand) Result {
	if rng == nil {
		rng = rand.New(rand.NewPCG(1, 1))
	}
	if cfg.Seating2v2 == "" {
		cfg.Seating2v2 = SeatingRandom
	}

	byID := make(map[int64]Entry, len(entries))
	for _, e := range entries {
		byID[e.MemberID] = e
	}
	used := make(map[int64]bool, len(entries))
	avoid := rollRematchAvoidance(cfg.History, rng)
	var matches []MatchProposal

	// 1. Identify mutual fixed pairs where at least one partner ranks 2v2_fixed above 1v1.
	priorityFixed, deferredFixed := findMutualFixedPairs(entries, byID)
	matches = append(matches, matchFixedTeams(priorityFixed, entries, used, avoid, cfg.SeparateCalibrated, cfg.Seating2v2, rng)...)

	// 2. Match remaining players across 1v1, 3p, 4p and 2v2_random.
	matches = append(matches, matchRemaining(entries, deferredFixed, used, avoid, cfg.SeparateCalibrated, cfg.Seating2v2, rng)...)

	var unmatched []Entry
	for _, e := range entries {
		if !used[e.MemberID] {
			unmatched = append(unmatched, e)
		}
	}
	return Result{Matches: matches, Unmatched: unmatched}
}

func partnerRank(e Entry, otherID int64) int {
	return slices.Index(e.PartnerIDs, otherID)
}

func findMutualFixedPairs(entries []Entry, byID map[int64]Entry) (priority, deferred []teamUnit) {
	type pairCandidate struct {
		a, b    Entry
		rankSum int
		rankMax int
		prio    bool
	}
	var cands []pairCandidate
	for _, a := range entries {
		if modeRank(a, Mode2v2Fixed) < 0 {
			continue
		}
		for rankA, pid := range a.PartnerIDs {
			if pid <= a.MemberID {
				continue
			}
			b, ok := byID[pid]
			if !ok || modeRank(b, Mode2v2Fixed) < 0 {
				continue
			}
			rankB := partnerRank(b, a.MemberID)
			if rankB < 0 {
				continue
			}
			cands = append(cands, pairCandidate{
				a:       a,
				b:       b,
				rankSum: rankA + rankB,
				rankMax: max(rankA, rankB),
				prio:    prefersFixedOver1v1(a) || prefersFixedOver1v1(b),
			})
		}
	}
	// Prefer priority pairs first, then highest mutual partner rank (lowest rankSum, then rankMax).
	slices.SortFunc(cands, func(x, y pairCandidate) int {
		if x.prio != y.prio {
			if x.prio {
				return -1
			}
			return 1
		}
		if c := cmp.Compare(x.rankSum, y.rankSum); c != 0 {
			return c
		}
		if c := cmp.Compare(x.rankMax, y.rankMax); c != 0 {
			return c
		}
		if c := cmp.Compare(math.Abs(x.a.Rating-x.b.Rating), math.Abs(y.a.Rating-y.b.Rating)); c != 0 {
			return c
		}
		if c := cmp.Compare(x.a.MemberID, y.a.MemberID); c != 0 {
			return c
		}
		return cmp.Compare(x.b.MemberID, y.b.MemberID)
	})

	seen := make(map[int64]bool, len(entries))
	for _, c := range cands {
		if seen[c.a.MemberID] || seen[c.b.MemberID] {
			continue
		}
		seen[c.a.MemberID] = true
		seen[c.b.MemberID] = true
		u := teamUnit{
			a:       c.a,
			b:       c.b,
			isFixed: true,
			avg:     (c.a.Rating + c.b.Rating) / 2,
			prefSum: modeRank(c.a, Mode2v2Fixed) + modeRank(c.b, Mode2v2Fixed),
		}
		if c.prio {
			priority = append(priority, u)
		} else {
			deferred = append(deferred, u)
		}
	}
	compareTeam := func(x, y teamUnit) int {
		if c := cmp.Compare(teamLowPriorityCount(x), teamLowPriorityCount(y)); c != 0 {
			return c
		}
		if c := cmp.Compare(x.avg, y.avg); c != 0 {
			return c
		}
		if c := cmp.Compare(teamPriorityBonus(y), teamPriorityBonus(x)); c != 0 {
			return c
		}
		if c := compareJoinedAt(latestPairJoin(x), latestPairJoin(y)); c != 0 {
			return c
		}
		if c := cmp.Compare(x.a.MemberID, y.a.MemberID); c != 0 {
			return c
		}
		return cmp.Compare(x.b.MemberID, y.b.MemberID)
	}
	slices.SortFunc(priority, compareTeam)
	slices.SortFunc(deferred, compareTeam)
	return priority, deferred
}

func prefersFixedOver1v1(e Entry) bool {
	rFixed := modeTier(e, Mode2v2Fixed)
	if rFixed < 0 {
		return false
	}
	r1v1 := modeTier(e, Mode1v1)
	// When 2v2_fixed is at the same or higher tier than 1v1, keep mutual partners together.
	return r1v1 < 0 || rFixed <= r1v1
}

func rollRematchAvoidance(history map[PairKey]LastMeeting, rng *rand.Rand) map[PairKey]bool {
	if len(history) == 0 {
		return nil
	}
	// Roll in deterministic key order so seeded RNG tests stay reproducible.
	keys := make([]PairKey, 0, len(history))
	for k := range history {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(x, y PairKey) int {
		if c := cmp.Compare(x.A, y.A); c != 0 {
			return c
		}
		return cmp.Compare(x.B, y.B)
	})
	avoid := make(map[PairKey]bool, len(keys))
	for _, k := range keys {
		m := history[k]
		if rng.Float64() < RematchAvoidProb(m.GamesAfter, m.Age) {
			avoid[k] = true
		}
	}
	return avoid
}

func groupSealedMixPenalty(win []Entry, separate bool) float64 {
	if !separate || len(win) < 2 {
		return 0
	}
	first := win[0].Calibrated
	for _, e := range win[1:] {
		if e.Calibrated != first {
			return sealedSeparationPenalty
		}
	}
	return 0
}

func teamSealedMixPenalty(t1, t2 teamUnit, separate bool) float64 {
	if !separate {
		return 0
	}
	first := t1.a.Calibrated
	if t1.b.Calibrated != first || t2.a.Calibrated != first || t2.b.Calibrated != first {
		return sealedSeparationPenalty
	}
	return 0
}

func teamRematchPenalty(t1, t2 teamUnit, avoid map[PairKey]bool) float64 {
	if len(avoid) == 0 {
		return 0
	}
	var hits int
	for _, p1 := range [2]int64{t1.a.MemberID, t1.b.MemberID} {
		for _, p2 := range [2]int64{t2.a.MemberID, t2.b.MemberID} {
			if avoid[NewPairKey(p1, p2)] {
				hits++
			}
		}
	}
	return float64(hits) * (rematchSoftPenalty / 4)
}

func entryPriorityBonus(e Entry) float64 {
	if e.LowPriority {
		return 0
	}
	return float64(max(0, e.Priority))*sitoutPriorityBonus + min(float64(max(0, e.EmptySlots))*emptySlotStepBonus, emptySlotMaxBonus)
}

func teamPriorityBonus(t teamUnit) float64 {
	return entryPriorityBonus(t.a) + entryPriorityBonus(t.b)
}

func teamLowPriorityCount(t teamUnit) int {
	n := 0
	if t.a.LowPriority {
		n++
	}
	if t.b.LowPriority {
		n++
	}
	return n
}

func countNormal(entries []Entry) int {
	n := 0
	for _, e := range entries {
		if !e.LowPriority {
			n++
		}
	}
	return n
}

func compareJoinedAt(a, b time.Time) int {
	switch {
	case a.IsZero() && b.IsZero():
		return 0
	case a.IsZero():
		return 1
	case b.IsZero():
		return -1
	default:
		return a.Compare(b)
	}
}

func compareByRatingThenWait(a, b Entry) int {
	if c := cmp.Compare(a.Rating, b.Rating); c != 0 {
		return c
	}
	if c := compareJoinedAt(a.JoinedAt, b.JoinedAt); c != 0 {
		return c
	}
	return cmp.Compare(a.MemberID, b.MemberID)
}

func latestJoinedAt(entries []Entry) time.Time {
	var latest time.Time
	for _, e := range entries {
		if !e.JoinedAt.IsZero() && (latest.IsZero() || e.JoinedAt.After(latest)) {
			latest = e.JoinedAt
		}
	}
	return latest
}

func latestPairJoin(t teamUnit) time.Time {
	if t.a.JoinedAt.IsZero() {
		return t.b.JoinedAt
	}
	if t.b.JoinedAt.IsZero() || t.a.JoinedAt.After(t.b.JoinedAt) {
		return t.a.JoinedAt
	}
	return t.b.JoinedAt
}

func entryWaitBonus(e Entry, latest time.Time) float64 {
	if latest.IsZero() || e.JoinedAt.IsZero() {
		return 0
	}
	lead := latest.Sub(e.JoinedAt).Minutes()
	if lead <= 0 {
		return 0
	}
	return queueWaitMaxBonus * (1 - math.Exp(-lead/queueWaitScaleMinutes))
}

func teamWaitBonus(t teamUnit, latest time.Time) float64 {
	return (entryWaitBonus(t.a, latest) + entryWaitBonus(t.b, latest)) / 2
}

func matchFixedTeams(fixed []teamUnit, all []Entry, used map[int64]bool, avoid map[PairKey]bool, separate bool, policy SeatingPolicy, rng *rand.Rand) []MatchProposal {
	var out []MatchProposal
	var latest time.Time
	for _, t := range fixed {
		for _, e := range [2]Entry{t.a, t.b} {
			if !e.JoinedAt.IsZero() && (latest.IsZero() || e.JoinedAt.After(latest)) {
				latest = e.JoinedAt
			}
		}
	}
	// First pair fixed teams against each other by closest average rating, rematch penalty, sealed separation, sit-out priority and wait time.
	for i := 0; i < len(fixed); i++ {
		if used[fixed[i].a.MemberID] || used[fixed[i].b.MemberID] {
			continue
		}
		bestJ := -1
		bestCost := math.Inf(1)
		for j := i + 1; j < len(fixed); j++ {
			if used[fixed[j].a.MemberID] || used[fixed[j].b.MemberID] {
				continue
			}
			cost := math.Abs(fixed[i].avg-fixed[j].avg) + teamRematchPenalty(fixed[i], fixed[j], avoid) + teamSealedMixPenalty(fixed[i], fixed[j], separate) + float64(teamLowPriorityCount(fixed[j]))*timeoutLowPriorityPenalty - teamPriorityBonus(fixed[j]) - teamWaitBonus(fixed[j], latest)
			if cost < bestCost {
				bestCost = cost
				bestJ = j
			}
		}
		if bestJ >= 0 {
			out = append(out, build2v2(fixed[i], fixed[bestJ], policy, rng))
			markUsed(used, fixed[i].a, fixed[i].b, fixed[bestJ].a, fixed[bestJ].b)
			continue
		}
		// Otherwise try matching this fixed team against two 2v2_random players.
		if opp, ok := pickRandomTeam(all, used, fixed[i], avoid, separate); ok {
			out = append(out, build2v2(fixed[i], opp, policy, rng))
			markUsed(used, fixed[i].a, fixed[i].b, opp.a, opp.b)
		}
	}
	return out
}

func pickRandomTeam(all []Entry, used map[int64]bool, fixed teamUnit, avoid map[PairKey]bool, separate bool) (teamUnit, bool) {
	var cand []Entry
	for _, e := range all {
		if used[e.MemberID] || e.MemberID == fixed.a.MemberID || e.MemberID == fixed.b.MemberID {
			continue
		}
		if modeRank(e, Mode2v2Random) >= 0 {
			cand = append(cand, e)
		}
	}
	if len(cand) < 2 {
		return teamUnit{}, false
	}
	latest := latestJoinedAt(cand)
	bestScore := math.Inf(1)
	var best teamUnit
	for i := 0; i < len(cand); i++ {
		for j := i + 1; j < len(cand); j++ {
			avg := (cand[i].Rating + cand[j].Rating) / 2
			team := teamUnit{a: cand[i], b: cand[j], isFixed: false, avg: avg}
			score := math.Abs(avg-fixed.avg) + 0.25*math.Abs(cand[i].Rating-cand[j].Rating) +
				float64(modeRank(cand[i], Mode2v2Random)+modeRank(cand[j], Mode2v2Random))*50 +
				teamRematchPenalty(fixed, team, avoid) + teamSealedMixPenalty(fixed, team, separate) + float64(teamLowPriorityCount(team))*timeoutLowPriorityPenalty - teamPriorityBonus(team) - teamWaitBonus(team, latest)
			if score < bestScore {
				bestScore = score
				best = team
			}
		}
	}
	return best, true
}

type candidateGroup struct {
	mode    MatchMode
	entries []Entry
	cost    float64
}

func matchRemaining(all []Entry, deferredFixed []teamUnit, used map[int64]bool, avoid map[PairKey]bool, separate bool, policy SeatingPolicy, rng *rand.Rand) []MatchProposal {
	var out []MatchProposal
	for {
		avail := remainingEntries(all, used)
		if len(avail) < 2 {
			break
		}
		// If exactly 3 players remain and all accept 3p, form a 3p game to avoid stranding 1 player.
		if len(avail) == 3 && allAccept(avail, Mode3p) {
			out = append(out, buildFFA(Match3p, avail, rng))
			markUsed(used, avail...)
			break
		}
		best, ok := bestNextGroup(avail, avoid, separate, rng)
		if !ok {
			// Try any deferred fixed pairs if they can still form a 2v2 match.
			extra := matchFixedTeams(deferredFixed, all, used, avoid, separate, policy, rng)
			if len(extra) == 0 {
				break
			}
			out = append(out, extra...)
			continue
		}
		if best.mode == Match2v2 {
			t1, t2 := splitIntoBalancedTeams(best.entries, avoid)
			out = append(out, build2v2(t1, t2, policy, rng))
		} else {
			out = append(out, buildFFA(best.mode, best.entries, rng))
		}
		markUsed(used, best.entries...)
	}
	return out
}

func bestNextGroup(avail []Entry, avoid map[PairKey]bool, separate bool, rng *rand.Rand) (candidateGroup, bool) {
	specs := []struct {
		pref MatchMode
		mode PreferenceMode
		size int
	}{
		{Match1v1, Mode1v1, 2},
		{Match3p, Mode3p, 3},
		{Match4p, Mode4p, 4},
		{Match2v2, Mode2v2Random, 4},
	}
	// Shuffle mode order per pass so tied Preferred modes vary randomly across slots.
	rng.Shuffle(len(specs), func(i, j int) { specs[i], specs[j] = specs[j], specs[i] })

	var best candidateGroup
	found := false
	for _, sp := range specs {
		eligible := filterByMode(avail, sp.mode)
		if len(eligible) < sp.size {
			continue
		}
		for _, win := range partitionEligible(eligible, sp.pref, sp.mode, sp.size, avoid, separate, rng) {
			rematchPenalty := groupRematchPenalty(win, sp.pref, avoid)
			mixPenalty := groupSealedMixPenalty(win, separate)
			cost := groupCost(win, sp.mode, len(avail)-sp.size, rematchPenalty+mixPenalty) + rng.Float64()*1e-3
			if !found || cost < best.cost {
				found = true
				best = candidateGroup{
					mode:    sp.pref,
					entries: append([]Entry(nil), win...),
					cost:    cost,
				}
			}
		}
	}
	return best, found
}

func groupRematchPenalty(win []Entry, pref MatchMode, avoid map[PairKey]bool) float64 {
	if len(avoid) == 0 {
		return 0
	}
	if pref == Match1v1 && avoid[NewPairKey(win[0].MemberID, win[1].MemberID)] {
		return rematchSoftPenalty
	}
	if pref == Match2v2 {
		t1, t2 := splitIntoBalancedTeams(win, avoid)
		return teamRematchPenalty(t1, t2, avoid)
	}
	return 0
}

func blockCost(win []Entry, pref MatchMode, mode PreferenceMode, avoid map[PairKey]bool, separate bool) float64 {
	var tierSum float64
	lo, hi := win[0].Rating, win[0].Rating
	for _, e := range win {
		tierSum += float64(modeTier(e, mode))
		lo = min(lo, e.Rating)
		hi = max(hi, e.Rating)
	}
	avgTier := tierSum / float64(len(win))
	return avgTier*200 + (hi - lo) + groupRematchPenalty(win, pref, avoid) + groupSealedMixPenalty(win, separate)
}

// partitionEligible finds a minimum-cost partition of eligible into groups of size (skipping len%size entries)
// so greedy mode selection never peels a tight middle pair and strands the extremes. When separate is true
// and both calibrated and uncalibrated players are present, it also tries partitioning by (Calibrated, Rating)
// so interleaved ratings cleanly separate when the separation penalty outweighs rating spread.
func partitionEligible(eligible []Entry, pref MatchMode, mode PreferenceMode, size int, avoid map[PairKey]bool, separate bool, rng *rand.Rand) [][]Entry {
	latest := latestJoinedAt(eligible)
	byRating := append([]Entry(nil), eligible...)
	slices.SortFunc(byRating, compareByRatingThenWait)
	groups, bestCost := partitionSorted(byRating, pref, mode, size, avoid, separate, latest, rng)
	if separate && hasMixedCalibration(eligible) {
		byCal := append([]Entry(nil), eligible...)
		slices.SortFunc(byCal, func(a, b Entry) int {
			if a.Calibrated != b.Calibrated {
				if !a.Calibrated {
					return -1
				}
				return 1
			}
			return compareByRatingThenWait(a, b)
		})
		calGroups, calCost := partitionSorted(byCal, pref, mode, size, avoid, separate, latest, rng)
		if calCost < bestCost {
			return calGroups
		}
	}
	return groups
}

func hasMixedCalibration(entries []Entry) bool {
	if len(entries) < 2 {
		return false
	}
	first := entries[0].Calibrated
	for _, e := range entries[1:] {
		if e.Calibrated != first {
			return true
		}
	}
	return false
}

func partitionSorted(sorted []Entry, pref MatchMode, mode PreferenceMode, size int, avoid map[PairKey]bool, separate bool, latest time.Time, rng *rand.Rand) ([][]Entry, float64) {
	n := len(sorted)
	rem := n % size
	stride := rem + 1
	states := (n + 1) * stride
	idx := func(pos, skipped int) int { return pos*stride + skipped }

	cost := make([]float64, states)
	for i := range cost {
		cost[i] = math.Inf(1)
	}
	type dpStep struct {
		nextPos  int
		nextSkip int
		groups   [][]Entry
	}
	choice := make([]dpStep, states)
	cost[idx(n, rem)] = 0

	consider := func(pos, skipped, npos, nskip int, stepCost float64, groups [][]Entry) {
		total := stepCost + cost[idx(npos, nskip)]
		cur := idx(pos, skipped)
		if total < cost[cur] {
			cost[cur] = total
			choice[cur] = dpStep{nextPos: npos, nextSkip: nskip, groups: groups}
		}
	}

	skipCost := func(pos int) float64 {
		if sorted[pos].LowPriority {
			return entryWaitBonus(sorted[pos], latest)
		}
		return timeoutLowPriorityPenalty + entryPriorityBonus(sorted[pos]) + entryWaitBonus(sorted[pos], latest)
	}

	for pos := n - 1; pos >= 0; pos-- {
		for skipped := rem; skipped >= 0; skipped-- {
			if skipped < rem {
				consider(pos, skipped, pos+1, skipped+1, skipCost(pos)+rng.Float64()*1e-3, nil)
			}
			if pos+size <= n {
				win := sorted[pos : pos+size]
				consider(pos, skipped, pos+size, skipped, blockCost(win, pref, mode, avoid, separate)+rng.Float64()*1e-3, [][]Entry{win})
			}
			// Allow skipping k interior entries inside a group window so wait time, priority, or rematch avoidance can bridge them.
			for k := 1; k <= rem-skipped && pos+size+k <= n; k++ {
				span := pos + size + k
				forInteriorSkips(pos+1, span-1, k, nil, func(skipIdxs []int) {
					win := make([]Entry, 0, size)
					var sCost float64
					si := 0
					for i := pos; i < span; i++ {
						if si < len(skipIdxs) && skipIdxs[si] == i {
							sCost += skipCost(i)
							si++
						} else {
							win = append(win, sorted[i])
						}
					}
					c := sCost + blockCost(win, pref, mode, avoid, separate) + rng.Float64()*1e-3
					consider(pos, skipped, span, skipped+k, c, [][]Entry{win})
				})
			}
			if size == 2 && len(avoid) > 0 && pos+4 <= n {
				swaps := [][2][]Entry{
					{{sorted[pos], sorted[pos+2]}, {sorted[pos+1], sorted[pos+3]}},
					{{sorted[pos], sorted[pos+3]}, {sorted[pos+1], sorted[pos+2]}},
				}
				for _, sw := range swaps {
					c := blockCost(sw[0], pref, mode, avoid, separate) + blockCost(sw[1], pref, mode, avoid, separate) + rng.Float64()*1e-3
					consider(pos, skipped, pos+4, skipped, c, [][]Entry{sw[0], sw[1]})
				}
			}
		}
	}

	var out [][]Entry
	for pos, skipped := 0, 0; pos < n; {
		st := choice[idx(pos, skipped)]
		out = append(out, st.groups...)
		pos, skipped = st.nextPos, st.nextSkip
	}
	return out, cost[idx(0, 0)]
}

func forInteriorSkips(lo, hi, k int, chosen []int, fn func([]int)) {
	if k == 0 {
		fn(chosen)
		return
	}
	for i := lo; i <= hi-k; i++ {
		forInteriorSkips(i+1, hi, k-1, append(chosen, i), fn)
	}
}

func groupCost(group []Entry, mode PreferenceMode, leftover int, rematchPenalty float64) float64 {
	var tierSum float64
	var priorityBonus float64
	lo, hi := group[0].Rating, group[0].Rating
	for _, e := range group {
		tierSum += float64(modeTier(e, mode))
		priorityBonus += entryPriorityBonus(e)
		lo = min(lo, e.Rating)
		hi = max(hi, e.Rating)
	}
	avgTier := tierSum / float64(len(group))
	spread := hi - lo
	// Strongly penalize leaving exactly 1 player stranded when a clean partition exists.
	strandPenalty := 0.0
	if leftover == 1 {
		strandPenalty = 1000
	}
	return strandPenalty + avgTier*200 + spread + rematchPenalty - priorityBonus
}

func splitIntoBalancedTeams(four []Entry, avoid map[PairKey]bool) (teamUnit, teamUnit) {
	// four is sorted by rating: default to (0,3) vs (1,2) for balanced team averages,
	// switching splits when rematch avoidance outweighs the rating difference.
	splits := [][2]teamUnit{
		{
			{a: four[0], b: four[3], avg: (four[0].Rating + four[3].Rating) / 2},
			{a: four[1], b: four[2], avg: (four[1].Rating + four[2].Rating) / 2},
		},
		{
			{a: four[0], b: four[2], avg: (four[0].Rating + four[2].Rating) / 2},
			{a: four[1], b: four[3], avg: (four[1].Rating + four[3].Rating) / 2},
		},
		{
			{a: four[0], b: four[1], avg: (four[0].Rating + four[1].Rating) / 2},
			{a: four[2], b: four[3], avg: (four[2].Rating + four[3].Rating) / 2},
		},
	}
	if len(avoid) == 0 {
		return splits[0][0], splits[0][1]
	}
	best := splits[0]
	bestCost := math.Abs(best[0].avg-best[1].avg) + teamRematchPenalty(best[0], best[1], avoid)
	for _, s := range splits[1:] {
		cost := math.Abs(s[0].avg-s[1].avg) + teamRematchPenalty(s[0], s[1], avoid)
		if cost < bestCost {
			bestCost = cost
			best = s
		}
	}
	return best[0], best[1]
}

func buildFFA(mode MatchMode, entries []Entry, rng *rand.Rand) MatchProposal {
	ordered := append([]Entry(nil), entries...)
	rng.Shuffle(len(ordered), func(i, j int) { ordered[i], ordered[j] = ordered[j], ordered[i] })
	players := make([]SeatedPlayer, len(ordered))
	for i, e := range ordered {
		players[i] = SeatedPlayer{MemberID: e.MemberID, Name: e.Name, Seat: i + 1}
	}
	return MatchProposal{Mode: mode, Players: players}
}

func build2v2(t1, t2 teamUnit, policy SeatingPolicy, rng *rand.Rand) MatchProposal {
	if rng.IntN(2) == 1 {
		t1, t2 = t2, t1
	}
	p1 := []SeatedPlayer{
		{MemberID: t1.a.MemberID, Name: t1.a.Name, Team: 1, IsFixedPair: t1.isFixed},
		{MemberID: t1.b.MemberID, Name: t1.b.Name, Team: 1, IsFixedPair: t1.isFixed},
	}
	p2 := []SeatedPlayer{
		{MemberID: t2.a.MemberID, Name: t2.a.Name, Team: 2, IsFixedPair: t2.isFixed},
		{MemberID: t2.b.MemberID, Name: t2.b.Name, Team: 2, IsFixedPair: t2.isFixed},
	}
	if rng.IntN(2) == 1 {
		p1[0], p1[1] = p1[1], p1[0]
	}
	if rng.IntN(2) == 1 {
		p2[0], p2[1] = p2[1], p2[0]
	}

	var seated []SeatedPlayer
	switch policy {
	case SeatingABAB:
		seated = []SeatedPlayer{p1[0], p2[0], p1[1], p2[1]}
	case SeatingABBA:
		seated = []SeatedPlayer{p1[0], p2[0], p2[1], p1[1]}
	default:
		seated = []SeatedPlayer{p1[0], p1[1], p2[0], p2[1]}
		rng.Shuffle(len(seated), func(i, j int) { seated[i], seated[j] = seated[j], seated[i] })
	}
	for i := range seated {
		seated[i].Seat = i + 1
	}
	return MatchProposal{Mode: Match2v2, Players: seated}
}

// modeTier returns 0 for Preferred, 1 for Fallback, or -1 when unselected.
func modeTier(e Entry, m PreferenceMode) int {
	if slices.Contains(e.Modes, m) {
		return 0
	}
	if slices.Contains(e.FallbackModes, m) {
		return 1
	}
	return -1
}

func modeRank(e Entry, m PreferenceMode) int {
	return modeTier(e, m)
}

func filterByMode(entries []Entry, m PreferenceMode) []Entry {
	var out []Entry
	for _, e := range entries {
		if modeRank(e, m) >= 0 {
			out = append(out, e)
		}
	}
	return out
}

func allAccept(entries []Entry, m PreferenceMode) bool {
	for _, e := range entries {
		if modeRank(e, m) < 0 {
			return false
		}
	}
	return true
}

func remainingEntries(all []Entry, used map[int64]bool) []Entry {
	var out []Entry
	for _, e := range all {
		if !used[e.MemberID] {
			out = append(out, e)
		}
	}
	return out
}

func markUsed(used map[int64]bool, entries ...Entry) {
	for _, e := range entries {
		used[e.MemberID] = true
	}
}
