package store

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"ttacommunity/backend/internal/cge"
)

func TestRefusedPulseLogins(t *testing.T) {
	tests := []struct {
		name   string
		msg    string
		logins []string
		want   []int
	}{
		{name: "exact match", msg: "Beta lacks expansion", logins: []string{"Alpha", "Beta"}, want: []int{1}},
		{name: "case insensitive match", msg: "beta has not approved games", logins: []string{"Alpha", "Beta"}, want: []int{1}},
		{name: "substring collision ignored", msg: "Anna lacks expansion", logins: []string{"Ann", "Anna"}, want: []int{1}},
		{name: "hyphenated login matched", msg: "Player Ten-Level-Soldier lacks expansion", logins: []string{"Alpha", "Ten-Level-Soldier"}, want: []int{1}},
		{name: "multiple players matched in seat order", msg: "Beta and Alpha lack expansion", logins: []string{"Alpha", "Beta", "Gamma"}, want: []int{0, 1}},
		{name: "no login matched", msg: "invalid request", logins: []string{"Alpha", "Beta"}, want: nil},
		{name: "empty logins skipped", msg: "missing", logins: []string{"", "Alpha"}, want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := refusedPulseLogins(tt.msg, tt.logins); !slices.Equal(got, tt.want) {
				t.Errorf("refusedPulseLogins(%q, %v) = %v, want %v", tt.msg, tt.logins, got, tt.want)
			}
		})
	}
}

func TestCGEErrorCode(t *testing.T) {
	long := strings.Repeat("a", 80)
	tests := []struct {
		name string
		err  error
		want string
	}{
		{name: "api error code", err: &cge.APIError{Status: 422, Code: " expansion_missing "}, want: "expansion_missing"},
		{name: "api error without code", err: &cge.APIError{Status: 422, Message: "bad"}, want: "refused"},
		{name: "plain error", err: errors.New("boom"), want: "refused"},
		{name: "truncated to 64 runes", err: &cge.APIError{Status: 422, Code: long}, want: strings.Repeat("a", 64)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := cgeErrorCode(tt.err); got != tt.want {
				t.Errorf("cgeErrorCode() = %q, want %q", got, tt.want)
			}
		})
	}
}
