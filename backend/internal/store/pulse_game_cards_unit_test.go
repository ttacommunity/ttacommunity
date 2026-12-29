package store

import (
	"slices"
	"testing"
)

func TestPulseMatchSeatPlaces(t *testing.T) {
	intPtr := func(v int) *int { return &v }
	int64Ptr := func(v int64) *int64 { return &v }
	strPtr := func(v string) *string { return &v }

	tests := []struct {
		name            string
		mode            string
		forfeitTeam     *int
		forfeitPlayerID *int64
		seats           []pulseCardSeat
		want            []int
	}{
		{
			name: "1v1 normal finish",
			mode: "1v1",
			seats: []pulseCardSeat{
				{playerID: 1, standing: intPtr(2), result: strPtr("finished")},
				{playerID: 2, standing: intPtr(1), result: strPtr("finished")},
			},
			want: []int{2, 1},
		},
		{
			name: "3p tie for first",
			mode: "3p",
			seats: []pulseCardSeat{
				{playerID: 1, standing: intPtr(1), result: strPtr("finished")},
				{playerID: 2, standing: intPtr(1), result: strPtr("finished")},
				{playerID: 3, standing: intPtr(3), result: strPtr("finished")},
			},
			want: []int{1, 1, 3},
		},
		{
			name: "1v1 timed out",
			mode: "1v1",
			seats: []pulseCardSeat{
				{playerID: 1, standing: intPtr(1), result: strPtr("timed_out")},
				{playerID: 2, standing: intPtr(2), result: strPtr("finished")},
			},
			want: []int{2, 1},
		},
		{
			name:            "1v1 ruling forfeit",
			mode:            "1v1",
			forfeitPlayerID: int64Ptr(1),
			seats: []pulseCardSeat{
				{playerID: 1, standing: intPtr(1), result: strPtr("finished")},
				{playerID: 2, standing: intPtr(2), result: strPtr("finished")},
			},
			want: []int{2, 1},
		},
		{
			name: "2v2 team 1 wins",
			mode: "2v2",
			seats: []pulseCardSeat{
				{playerID: 1, team: intPtr(1), result: strPtr("finished"), score: intPtr(200)},
				{playerID: 2, team: intPtr(2), result: strPtr("finished"), score: intPtr(150)},
				{playerID: 3, team: intPtr(1), result: strPtr("finished"), score: intPtr(120)},
				{playerID: 4, team: intPtr(2), result: strPtr("finished"), score: intPtr(140)},
			},
			want: []int{1, 3, 1, 3},
		},
		{
			name: "2v2 team 2 wins",
			mode: "2v2",
			seats: []pulseCardSeat{
				{playerID: 1, team: intPtr(1), result: strPtr("finished"), score: intPtr(100)},
				{playerID: 2, team: intPtr(2), result: strPtr("finished"), score: intPtr(150)},
				{playerID: 3, team: intPtr(1), result: strPtr("finished"), score: intPtr(120)},
				{playerID: 4, team: intPtr(2), result: strPtr("finished"), score: intPtr(140)},
			},
			want: []int{3, 1, 3, 1},
		},
		{
			name: "2v2 draw",
			mode: "2v2",
			seats: []pulseCardSeat{
				{playerID: 1, team: intPtr(1), result: strPtr("finished"), score: intPtr(150)},
				{playerID: 2, team: intPtr(2), result: strPtr("finished"), score: intPtr(150)},
				{playerID: 3, team: intPtr(1), result: strPtr("finished"), score: intPtr(100)},
				{playerID: 4, team: intPtr(2), result: strPtr("finished"), score: intPtr(100)},
			},
			want: []int{1, 1, 1, 1},
		},
		{
			name:        "2v2 ruling forfeit team 1",
			mode:        "2v2",
			forfeitTeam: intPtr(1),
			seats: []pulseCardSeat{
				{playerID: 1, team: intPtr(1), result: strPtr("finished"), score: intPtr(200)},
				{playerID: 2, team: intPtr(2), result: strPtr("finished"), score: intPtr(100)},
				{playerID: 3, team: intPtr(1), result: strPtr("finished"), score: intPtr(200)},
				{playerID: 4, team: intPtr(2), result: strPtr("finished"), score: intPtr(100)},
			},
			want: []int{3, 1, 3, 1},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := pulseMatchSeatPlaces(tc.mode, tc.forfeitTeam, tc.forfeitPlayerID, tc.seats)
			if !slices.Equal(got, tc.want) {
				t.Errorf("got = %v, want %v", got, tc.want)
			}
		})
	}
}
