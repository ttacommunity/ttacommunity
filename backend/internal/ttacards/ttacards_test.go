package ttacards

import (
	"slices"
	"testing"
)

func TestCatalogHasUniqueIDsAndAllAges(t *testing.T) {
	all := All()
	if len(all) != 80 {
		t.Fatalf("got %d cards, want 80 (48 leaders + 32 wonders)", len(all))
	}
	seen := map[string]bool{}
	for _, c := range all {
		if seen[c.ID] {
			t.Fatalf("duplicate card ID %q", c.ID)
		}
		seen[c.ID] = true
	}
}

func TestValidateLeaders(t *testing.T) {
	tests := []struct {
		name    string
		in      []string
		want    []string
		wantErr bool
	}{
		{
			name: "sorts by age",
			in:   []string{"nelson_mandela", "moses", "johann_sebastian_bach"},
			want: []string{"moses", "johann_sebastian_bach", "nelson_mandela"},
		},
		{name: "empty is valid", in: nil, want: []string{}},
		{name: "unknown leader", in: []string{"not_a_leader"}, wantErr: true},
		{name: "wonder rejected as leader", in: []string{"pyramids"}, wantErr: true},
		{name: "duplicate leader", in: []string{"moses", "moses"}, wantErr: true},
		{name: "two leaders in same age", in: []string{"moses", "homer"}, wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ValidateLeaders(tc.in)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr = %v", err, tc.wantErr)
			}
			if !tc.wantErr && !slices.Equal(got, tc.want) {
				t.Fatalf("got = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestValidateWonders(t *testing.T) {
	tests := []struct {
		name    string
		in      []string
		want    []string
		wantErr bool
	}{
		{
			name: "multiple in same age allowed and sorted",
			in:   []string{"eiffel_tower", "taj_mahal", "colosseum"},
			want: []string{"colosseum", "taj_mahal", "eiffel_tower"},
		},
		{name: "unknown wonder", in: []string{"bogus"}, wantErr: true},
		{name: "leader rejected as wonder", in: []string{"moses"}, wantErr: true},
		{name: "duplicate wonder", in: []string{"pyramids", "pyramids"}, wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ValidateWonders(tc.in)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr = %v", err, tc.wantErr)
			}
			if !tc.wantErr && !slices.Equal(got, tc.want) {
				t.Fatalf("got = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSkippedCardsAreStatsOnly(t *testing.T) {
	skipped := SkippedCards()
	if len(skipped) != 8 {
		t.Fatalf("got %d skipped cards, want 8", len(skipped))
	}
	for _, sc := range skipped {
		if !IsSkipped(sc.ID) {
			t.Errorf("IsSkipped(%q) = false, want true", sc.ID)
		}
		if _, ok := LookupStatCard(sc.ID); !ok {
			t.Errorf("LookupStatCard(%q) = false, want true", sc.ID)
		}
		if _, ok := Lookup(sc.ID); ok {
			t.Errorf("Lookup(%q) = true, want false for synthetic entry", sc.ID)
		}
	}
	if IsSkipped("moses") {
		t.Errorf("IsSkipped(moses) = true, want false")
	}
	if _, ok := LookupStatCard("moses"); !ok {
		t.Errorf("LookupStatCard(moses) = false, want true")
	}
	if _, err := ValidateLeaders([]string{"none_leader_a"}); err == nil {
		t.Errorf("ValidateLeaders accepted synthetic none_leader_a")
	}
	if _, err := ValidateWonders([]string{"none_wonder_a"}); err == nil {
		t.Errorf("ValidateWonders accepted synthetic none_wonder_a")
	}
	if AgeRank(AgeA) != 0 || AgeRank(AgeI) != 1 || AgeRank(AgeII) != 2 || AgeRank(AgeIII) != 3 {
		t.Errorf("unexpected AgeRank ordering: A=%d I=%d II=%d III=%d", AgeRank(AgeA), AgeRank(AgeI), AgeRank(AgeII), AgeRank(AgeIII))
	}
}
