package winchance

import (
	"math"
	"slices"
	"testing"
)

func TestComputeTwoPlayerMatchesGlickoExpected(t *testing.T) {
	cases := []struct {
		name   string
		a, b   Player
		maxErr float64
	}{
		{name: "equal ratings", a: Player{1600, 60}, b: Player{1600, 60}, maxErr: 1e-9},
		{name: "200 point gap low RD", a: Player{1700, 50}, b: Player{1500, 50}, maxErr: 0.005},
		{name: "400 point gap mixed RD", a: Player{1900, 40}, b: Player{1500, 200}, maxErr: 0.015},
		{name: "large RD widens toward 50%", a: Player{1800, 350}, b: Player{1500, 350}, maxErr: 0.02},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := Compute([]Player{tc.a, tc.b}, nil, nil)
			if err != nil {
				t.Fatalf("Compute failed: %v", err)
			}
			got := res.SeatsUnknown[0].Places[0].Chance
			want := glickoExpected(tc.a, tc.b)
			if math.Abs(got-want) > tc.maxErr {
				t.Fatalf("got = %.5f, want %.5f (±%.4f)", got, want, tc.maxErr)
			}
		})
	}
}

func TestComputeStochasticMatrixAndOrdering(t *testing.T) {
	for _, players := range [][]Player{
		{{1750, 50}, {1500, 80}},
		{{1800, 45}, {1650, 70}, {1450, 110}},
		{{1850, 40}, {1700, 60}, {1550, 90}, {1400, 150}},
	} {
		n := len(players)
		offsets := make([]float64, n)
		for i := range n {
			offsets[i] = 0.08 * float64(n-1-2*i)
		}
		exponents := map[int][]float64{3: {1.2, 0.77}, 4: {1, 0.79, 0.54}}[n]
		res, err := Compute(players, offsets, exponents)
		if err != nil {
			t.Fatalf("%dp Compute failed: %v", n, err)
		}
		for _, mode := range [][]PlayerResult{res.SeatsUnknown, res.SeatsOrdered} {
			for i, pr := range mode {
				var rowSum float64
				for _, pl := range pr.Places {
					rowSum += pl.Chance
					if pl.SD < 0 || pl.SD > 0.5 {
						t.Fatalf("unexpected SD %v", pl.SD)
					}
				}
				if math.Abs(rowSum-1.0) > 1e-9 {
					t.Fatalf("player %d sum = %.9f, want 1", i, rowSum)
				}
			}
			for r := range n {
				var colSum float64
				for i := range n {
					colSum += mode[i].Places[r].Chance
				}
				if math.Abs(colSum-1.0) > 1e-9 {
					t.Fatalf("place %d sum = %.9f, want 1", r+1, colSum)
				}
			}
		}
		// Seat 1 has positive offset, so player 0's win chance is higher when seated first than when seats are unknown.
		if res.SeatsOrdered[0].Places[0].Chance <= res.SeatsUnknown[0].Places[0].Chance {
			t.Fatalf("%dp: expected ordered Seat 1 win chance > unknown", n)
		}
	}
}

func TestComputeUncertaintyGrowsWithRD(t *testing.T) {
	lowRD, err := Compute([]Player{{1700, 35}, {1550, 35}}, nil, nil)
	if err != nil {
		t.Fatalf("lowRD failed: %v", err)
	}
	highRD, err := Compute([]Player{{1700, 220}, {1550, 220}}, nil, nil)
	if err != nil {
		t.Fatalf("highRD failed: %v", err)
	}
	if highRD.SeatsUnknown[0].Places[0].SD <= lowRD.SeatsUnknown[0].Places[0].SD {
		t.Fatalf("expected highRD SD (%v) > lowRD SD (%v)", highRD.SeatsUnknown[0].Places[0].SD, lowRD.SeatsUnknown[0].Places[0].SD)
	}
}

func TestComputeRefusesInvalidCounts(t *testing.T) {
	for _, n := range []int{0, 1, 5} {
		if _, err := Compute(make([]Player, n), nil, nil); err == nil {
			t.Fatalf("Compute(%d players) succeeded, want error", n)
		}
	}
}

func TestComputeRefusesBadExponents(t *testing.T) {
	players := []Player{{1700, 50}, {1600, 60}, {1500, 70}}
	tests := []struct {
		name      string
		exponents []float64
	}{
		{name: "one too few", exponents: []float64{1}},
		{name: "one too many", exponents: []float64{1, 1, 1}},
		{name: "zero", exponents: []float64{1, 0}},
		{name: "negative", exponents: []float64{-1, 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Compute(players, nil, tt.exponents); err == nil {
				t.Errorf("Compute with exponents %v succeeded, want error", tt.exponents)
			}
		})
	}
}

func TestComputeExponentsOfOneArePlainPlackettLuce(t *testing.T) {
	players := []Player{{1850, 40}, {1700, 60}, {1550, 90}, {1400, 150}}
	offsets := []float64{0.09, 0.03, -0.03, -0.09}
	plain, err := Compute(players, offsets, nil)
	if err != nil {
		t.Fatalf("Compute plain: %v", err)
	}
	ones, err := Compute(players, offsets, []float64{1, 1, 1})
	if err != nil {
		t.Fatalf("Compute with ones: %v", err)
	}
	for i := range players {
		for r := range players {
			if got, want := ones.SeatsOrdered[i].Places[r].Chance, plain.SeatsOrdered[i].Places[r].Chance; math.Abs(got-want) > 1e-12 {
				t.Errorf("player %d place %d: got = %.6f, want %.6f", i, r+1, got, want)
			}
		}
	}
}

func TestComputeBluntedLaterPlacesKeepTheWinnerAndSpreadTheRest(t *testing.T) {
	players := []Player{{1850, 40}, {1700, 60}, {1550, 90}, {1300, 60}}
	plain, err := Compute(players, nil, nil)
	if err != nil {
		t.Fatalf("Compute plain: %v", err)
	}
	blunted, err := Compute(players, nil, []float64{1, 0.8, 0.55})
	if err != nil {
		t.Fatalf("Compute blunted: %v", err)
	}
	for i := range players {
		if got, want := blunted.SeatsUnknown[i].Places[0].Chance, plain.SeatsUnknown[i].Places[0].Chance; math.Abs(got-want) > 1e-12 {
			t.Errorf("player %d win: got = %.6f, want %.6f", i, got, want)
		}
	}
	weakestLast := func(r TableResult) float64 { return r.SeatsUnknown[3].Places[3].Chance }
	if got, plainLast := weakestLast(blunted), weakestLast(plain); got >= plainLast {
		t.Errorf("weakest player's last place: got = %.4f, want below plain's %.4f", got, plainLast)
	}
}

func glickoExpected(a, b Player) float64 {
	muA := (a.Rating - DefaultRating) / GlickoScale
	muB := (b.Rating - DefaultRating) / GlickoScale
	phi := math.Hypot(a.RD/GlickoScale, b.RD/GlickoScale)
	g := 1.0 / math.Sqrt(1.0+3.0*phi*phi/(math.Pi*math.Pi))
	return 1.0 / (1.0 + math.Exp(-g*(muA-muB)))
}

func TestComputeMostLikelyOrder(t *testing.T) {
	tests := []struct {
		name          string
		players       []Player
		offsets       []float64
		unknown, seat []int
	}{
		{name: "the stronger first", players: []Player{{1900, 30}, {1500, 30}, {1100, 30}}, unknown: []int{0, 1, 2}, seat: []int{0, 1, 2}},
		{name: "players named weakest first", players: []Player{{1100, 30}, {1500, 30}, {1900, 30}}, unknown: []int{2, 1, 0}, seat: []int{2, 1, 0}},
		{name: "equal players, the best seat first when seated", players: []Player{{1500, 30}, {1500, 30}, {1500, 30}, {1600, 30}},
			offsets: []float64{-0.6, 0, 0.6, 0}, unknown: []int{3}, seat: []int{2, 3, 1, 0}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := Compute(tt.players, tt.offsets, nil)
			if err != nil {
				t.Fatalf("Compute: %v", err)
			}
			if got := res.LikelyUnknown.Players; !slices.Equal(got[:len(tt.unknown)], tt.unknown) {
				t.Errorf("most likely order, seats unknown = %v, want it to start %v", got, tt.unknown)
			}
			if got := res.LikelyOrdered.Players; !slices.Equal(got, tt.seat) {
				t.Errorf("most likely order, seated = %v, want %v", got, tt.seat)
			}
		})
	}
}

func TestComputeMostLikelyOrderIsTheLikeliestOfAll(t *testing.T) {
	players := []Player{{1720, 60}, {1700, 150}, {1500, 80}, {1480, 300}}
	res, err := Compute(players, []float64{0.08, 0.03, -0.03, -0.08}, []float64{1, 0.8, 0.55})
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}
	for _, o := range []Order{res.LikelyUnknown, res.LikelyOrdered} {
		if o.Chance <= 1.0/24 || o.Chance >= 1 {
			t.Errorf("most likely order %v has chance %.4f, want more than 1 in 24 and less than 1", o.Players, o.Chance)
		}
		if len(o.Players) != 4 {
			t.Errorf("most likely order = %v, want all 4 players", o.Players)
		}
	}
}

func TestApplyPairwiseOffsets(t *testing.T) {
	base := []Player{{1600, 60}, {1600, 60}, {1600, 60}}

	// Equal observed vs expected (50%) yields zero adjustment.
	adj, offs := ApplyPairwiseOffsets(base, []PairwiseRecord{{A: 0, B: 1, Games: 20, ScoreA: 10}})
	if offs[0] != 0 || offs[1] != 0 || adj[0].Rating != 1600 {
		t.Fatalf("expected zero adjustment when observed == expected, got %v", offs)
	}

	// Small sample (3-0) gives a modest positive nudge, much smaller than large sample (30-0).
	_, smallOffs := ApplyPairwiseOffsets(base[:2], []PairwiseRecord{{A: 0, B: 1, Games: 3, ScoreA: 3}})
	_, largeOffs := ApplyPairwiseOffsets(base[:2], []PairwiseRecord{{A: 0, B: 1, Games: 30, ScoreA: 30}})
	if smallOffs[0] <= 0 || smallOffs[0] >= largeOffs[0] {
		t.Fatalf("expected 0 < small (%v) < large (%v)", smallOffs[0], largeOffs[0])
	}
	if math.Abs(smallOffs[0]+smallOffs[1]) > 1e-9 {
		t.Fatalf("expected zero-sum offsets, got %v", smallOffs)
	}
	if largeOffs[0] > MaxH2HPairRatingOffset+1e-9 {
		t.Fatalf("expected cap at %.1f, got %v", MaxH2HPairRatingOffset, largeOffs[0])
	}
}
