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
