// Unit tests of a Blitz edition's settings and entrant rules, applied to what was read: no database.
package store

import (
	"errors"
	"testing"
)

func TestCheckBlitzFormat(t *testing.T) {
	tests := []struct {
		name string
		f    BlitzFormat
		want error
	}{
		{name: "Swiss only", f: BlitzFormat{SwissRounds: 7}},
		{name: "the most Swiss rounds", f: BlitzFormat{SwissRounds: 30, KnockoutSize: 32}},
		{name: "no Swiss round", f: BlitzFormat{SwissRounds: 0}, want: ErrBadBlitzFormat},
		{name: "too many Swiss rounds", f: BlitzFormat{SwissRounds: 31}, want: ErrBadBlitzFormat},
		{name: "a knockout of six", f: BlitzFormat{SwissRounds: 5, KnockoutSize: 6}, want: ErrBadBlitzFormat},
		{name: "a stepladder knockout of eight", f: BlitzFormat{SwissRounds: 5, KnockoutSize: 8, Stepladder: true}},
		{name: "a stepladder knockout of sixteen", f: BlitzFormat{SwissRounds: 5, KnockoutSize: 16, Stepladder: true}, want: ErrBadBlitzFormat},
		{name: "stepladder without a knockout", f: BlitzFormat{SwissRounds: 5, Stepladder: true}, want: ErrBadBlitzFormat},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := checkBlitzFormat(tt.f); !errors.Is(err, tt.want) {
				t.Errorf("checkBlitzFormat(%+v) = %v, want %v", tt.f, err, tt.want)
			}
		})
	}
}

func TestFormatLock(t *testing.T) {
	was := BlitzFormat{SwissRounds: 5, KnockoutSize: 8}
	tests := []struct {
		name           string
		f              BlitzFormat
		started, final bool
		want           error
	}{
		{name: "anything before the knockout", f: BlitzFormat{SwissRounds: 6, KnockoutSize: 4, ThirdPlace: true}},
		{name: "more Swiss rounds once the knockout started", f: BlitzFormat{SwissRounds: 6, KnockoutSize: 8}, started: true, want: ErrBlitzFormatLocked},
		{name: "another knockout size once it started", f: BlitzFormat{SwissRounds: 5, KnockoutSize: 4}, started: true, want: ErrBlitzFormatLocked},
		{name: "stepladder once it started", f: BlitzFormat{SwissRounds: 5, KnockoutSize: 8, Stepladder: true}, started: true, want: ErrBlitzFormatLocked},
		{name: "a third place match until the final", f: BlitzFormat{SwissRounds: 5, KnockoutSize: 8, ThirdPlace: true}, started: true},
		{name: "a third place match once the final is paired", f: BlitzFormat{SwissRounds: 5, KnockoutSize: 8, ThirdPlace: true}, started: true, final: true, want: ErrBlitzThirdPlaceLocked},
		{name: "the same format with the final paired", f: was, started: true, final: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := formatLock(was, tt.f, tt.started, tt.final); !errors.Is(err, tt.want) {
				t.Errorf("formatLock(%+v → %+v) = %v, want %v", was, tt.f, err, tt.want)
			}
		})
	}
}

func TestCheckBlitzPairing(t *testing.T) {
	good := BlitzPairing{First: BlitzFirstMethods[0], Later: BlitzLaterMethods[0], FirstOrder: "rating", LaterOrder: "random"}
	tests := []struct {
		name string
		p    BlitzPairing
		want error
	}{
		{name: "known methods and orders", p: good},
		{name: "an unknown first method", p: BlitzPairing{First: "nope", Later: good.Later, FirstOrder: "rating", LaterOrder: "rating"}, want: ErrBadBlitzPairing},
		{name: "an unknown later method", p: BlitzPairing{First: good.First, Later: "nope", FirstOrder: "rating", LaterOrder: "rating"}, want: ErrBadBlitzPairing},
		{name: "an unknown order", p: BlitzPairing{First: good.First, Later: good.Later, FirstOrder: "height", LaterOrder: "rating"}, want: ErrBadBlitzPairing},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := checkBlitzPairing(tt.p); !errors.Is(err, tt.want) {
				t.Errorf("checkBlitzPairing(%+v) = %v, want %v", tt.p, err, tt.want)
			}
		})
	}
}

func TestPairingClash(t *testing.T) {
	tests := []struct {
		name                  string
		first, later, fixedBy string
		want                  error
	}{
		{name: "any order before the ranks are fixed", first: "lot", later: "rating"},
		{name: "the order that fixed them", first: "rating", later: "rating", fixedBy: "rating"},
		{name: "random is always free", first: "random", later: "rating", fixedBy: "rating"},
		{name: "another order once fixed", first: "rating", later: "lot", fixedBy: "rating", want: ErrBlitzRanksFixed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := BlitzPairing{FirstOrder: tt.first, LaterOrder: tt.later}
			if err := pairingClash(p, tt.fixedBy); !errors.Is(err, tt.want) {
				t.Errorf("pairingClash(%s, %s; fixed by %q) = %v, want %v", tt.first, tt.later, tt.fixedBy, err, tt.want)
			}
		})
	}
}

func TestCleanEntrants(t *testing.T) {
	entrants := []BlitzEntrant{{Name: "  Ann "}, {MemberID: 7}}
	if err := cleanEntrants(entrants); err != nil || entrants[0].Name != "Ann" {
		t.Errorf("cleanEntrants = %v, names %q; want nil and Ann trimmed", err, entrants[0].Name)
	}
	if err := cleanEntrants([]BlitzEntrant{{Name: "Ann"}, {Name: "  "}}); !errors.Is(err, ErrBadBlitzEntrant) {
		t.Errorf("an entrant with neither member nor name = %v, want ErrBadBlitzEntrant", err)
	}
}

func TestRemovalRefusal(t *testing.T) {
	tests := []struct {
		name                    string
		known, played, knockout bool
		want                    error
	}{
		{name: "an entrant who has not played", known: true},
		{name: "an unknown entrant", want: ErrNoBlitzEntrant},
		{name: "one who has played", known: true, played: true, want: ErrBlitzEntrantPlayed},
		{name: "one in a knockout match", known: true, knockout: true, want: ErrBlitzEntrantInKnockout},
		{name: "played comes before the knockout", known: true, played: true, knockout: true, want: ErrBlitzEntrantPlayed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := removalRefusal(tt.known, tt.played, tt.knockout); !errors.Is(err, tt.want) {
				t.Errorf("removalRefusal(known %v, played %v, knockout %v) = %v, want %v", tt.known, tt.played, tt.knockout, err, tt.want)
			}
		})
	}
}

func TestCheckBlitzStatus(t *testing.T) {
	active, gone := "active", "gone"
	tests := []struct {
		name   string
		status *string
		want   error
	}{
		{name: "unchanged", status: nil},
		{name: "active", status: &active},
		{name: "a status that is not one", status: &gone, want: ErrBadBlitzStatus},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := checkBlitzStatus(tt.status); !errors.Is(err, tt.want) {
				t.Errorf("checkBlitzStatus = %v, want %v", err, tt.want)
			}
		})
	}
}
