package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

func TestEachPulseAdminWriteIsAudited(t *testing.T) {
	tests := []struct {
		name, method, path, body, action string
	}{
		{"a new season", http.MethodPost, "/v1/admin/pulse/seasons",
			`{"slug":"s1-2027","name":"Season 1","starts_at":"2027-01-01T00:00:00Z","ends_at":"2027-04-01T00:00:00Z"}`, "pulse.season.add"},
		{"a season changed", http.MethodPatch, "/v1/admin/pulse/seasons/s1-2027", `{"name":"Season one"}`, "pulse.season.change"},
		{"a pact report ruled on", http.MethodPost, "/v1/admin/pulse/reports/7/resolve", `{"decision":"dismissed"}`, "pulse.report.rule"},
		{"a team name reset", http.MethodPost, "/v1/admin/pulse/teams/reset-name", `{"player_a":"Ann Example","player_b":"Ben Example"}`, "pulse.team.reset-name"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeAdmins{}
			rec := adminDo(t, f, tt.method, tt.path, adminOrigin, tt.body)
			if rec.Code < 200 || rec.Code > 299 {
				t.Fatalf("%s %s = %d %s, want it done", tt.method, tt.path, rec.Code, rec.Body)
			}
			if len(f.audits) != 1 || !strings.Contains(f.audits[0], " "+tt.action+" ") {
				t.Errorf("audits = %q, want one %s entry", f.audits, tt.action)
			}
		})
	}
}
