// Unit tests of how a tournament's records are put together and masked, after reading: no database.
package store

import (
	"slices"
	"testing"
)

func TestRecordBySeats(t *testing.T) {
	g := recordBySeats([]string{"bob", "ann", "cy"}, []float64{80, 120, 95}, []int16{3, 1, 2})
	if g.Name != "ann" || g.Score != 120 || len(g.Opponents) != 2 || g.Opponents[0].Name != "cy" || g.Opponents[1].Name != "bob" {
		t.Errorf("recordBySeats = %+v, want ann's 120 with cy then bob, by place", g)
	}
	if empty := recordBySeats(nil, nil, nil); empty.Name != "" || empty.Opponents != nil {
		t.Errorf("a game with no seats = %+v, want an empty record", empty)
	}
}

func TestGameRecordNames(t *testing.T) {
	games := []GameRecord{
		{Name: "ann", Opponents: []Seat{{Name: "bob"}, {Name: "cy"}}},
		{Name: "bob", Opponents: []Seat{{Name: "ann"}}},
	}
	if got := gameRecordNames(games); !slices.Equal(got, []string{"ann", "bob", "cy"}) {
		t.Errorf("gameRecordNames = %q, want each winner and opponent once, in order", got)
	}
}

func TestMaskRecords(t *testing.T) {
	games := []GameRecord{
		{Name: "ann", Opponents: []Seat{{Name: "bob"}, {Name: "cy"}}},
		{Name: "bob", Opponents: []Seat{{Name: "ann"}}},
	}
	maskRecords(games, map[string]bool{"bob": true})
	if games[0].Opponents[0].Name != DeletedPlayer || games[1].Name != DeletedPlayer || games[0].Name != "ann" || games[0].Opponents[1].Name != "cy" {
		t.Errorf("masked = %+v, want bob as %q wherever he is, the rest as they were", games, DeletedPlayer)
	}
}

func TestMarkChampions(t *testing.T) {
	games := []GameRecord{{Name: "ann"}, {Name: "bob", WorldChampion: true}}
	markChampions(games, []string{"ann"})
	if !games[0].WorldChampion || games[1].WorldChampion {
		t.Errorf("marked = %+v, want ann marked, bob unmarked", games)
	}
}

func TestClearHiddenChampions(t *testing.T) {
	records := []SeasonRecord{{Name: "ann", WorldChampion: true}, {Name: DeletedPlayer, WorldChampion: true}}
	clearHiddenChampions(records)
	if !records[0].WorldChampion || records[1].WorldChampion {
		t.Errorf("records = %+v, want a hidden player's champion mark cleared", records)
	}
}
