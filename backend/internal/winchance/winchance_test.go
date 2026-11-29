package winchance

import (
	"math"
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
			res, err := Compute([]Player{tc.a, tc.b}, nil)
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
		res, err := Compute(players, offsets)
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
	lowRD, err := Compute([]Player{{1700, 35}, {1550, 35}}, nil)
	if err != nil {
		t.Fatalf("lowRD failed: %v", err)
	}
	highRD, err := Compute([]Player{{1700, 220}, {1550, 220}}, nil)
	if err != nil {
		t.Fatalf("highRD failed: %v", err)
	}
	if highRD.SeatsUnknown[0].Places[0].SD <= lowRD.SeatsUnknown[0].Places[0].SD {
		t.Fatalf("expected highRD SD (%v) > lowRD SD (%v)", highRD.SeatsUnknown[0].Places[0].SD, lowRD.SeatsUnknown[0].Places[0].SD)
	}
}

func TestComputeRefusesInvalidCounts(t *testing.T) {
	for _, n := range []int{0, 1, 5} {
		if _, err := Compute(make([]Player, n), nil); err == nil {
			t.Fatalf("Compute(%d players) succeeded, want error", n)
		}
	}
}

func TestSeatOffsetsFromWinRates(t *testing.T) {
	offs := SeatOffsetsFromWinRates([]float64{55, 45})
	if len(offs) != 2 || offs[0] <= 0 || offs[1] >= 0 || math.Abs(offs[0]+offs[1]) > 1e-12 {
		t.Fatalf("unexpected offsets: %v", offs)
	}
	zero := SeatOffsetsFromWinRates([]float64{50, 0})
	if zero[0] != 0 || zero[1] != 0 {
		t.Fatalf("expected zeros for non-positive rate, got %v", zero)
	}
}

func glickoExpected(a, b Player) float64 {
	muA := (a.Rating - DefaultRating) / GlickoScale
	muB := (b.Rating - DefaultRating) / GlickoScale
	phi := math.Hypot(a.RD/GlickoScale, b.RD/GlickoScale)
	g := 1.0 / math.Sqrt(1.0+3.0*phi*phi/(math.Pi*math.Pi))
	return 1.0 / (1.0 + math.Exp(-g*(muA-muB)))
}
