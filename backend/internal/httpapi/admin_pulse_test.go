package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"ttacommunity/backend/internal/store"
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
		{"a block cleared", http.MethodDelete, "/v1/admin/pulse/blocks/7", "", "pulse.block.clear"},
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

func TestAdminPulseSeasonSealLeadDays(t *testing.T) {
	f := &fakeAdmins{}
	rec := adminDo(t, f, http.MethodPost, "/v1/admin/pulse/seasons", adminOrigin,
		`{"slug":"christmas-2026","name":"Christmas Season","starts_at":"2026-12-24T00:00:00Z","ends_at":"2027-01-01T00:00:00Z","seal_lead_days":2}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST season = %d %s, want 201", rec.Code, rec.Body)
	}
	var created PulseSeasonInfo
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal created: %v", err)
	}
	if created.SealLeadDays != 2 {
		t.Errorf("created.SealLeadDays = %d, want 2", created.SealLeadDays)
	}

	rec = adminDo(t, f, http.MethodPatch, "/v1/admin/pulse/seasons/christmas-2026", adminOrigin, `{"seal_lead_days":0}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH season = %d %s, want 200", rec.Code, rec.Body)
	}
	var updated PulseSeasonInfo
	if err := json.Unmarshal(rec.Body.Bytes(), &updated); err != nil {
		t.Fatalf("unmarshal updated: %v", err)
	}
	if updated.SealLeadDays != 0 {
		t.Errorf("updated.SealLeadDays = %d, want 0", updated.SealLeadDays)
	}
}

func TestAdminPulseBlocksRoutes(t *testing.T) {
	now := time.Date(2026, 12, 28, 21, 0, 0, 0, time.UTC)
	matchID := int64(42)
	f := &fakeAdmins{
		pulseBlocks: []store.AdminPulseBlock{
			{MemberID: 7, Player: "PulseBeta", Reason: "expansion_missing", CardSet: "mix", MatchID: &matchID, BlockedAt: now},
		},
	}
	rec := adminDo(t, f, http.MethodGet, "/v1/admin/pulse/blocks", adminOrigin, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET blocks = %d %s, want 200", rec.Code, rec.Body)
	}
	wantJSON(t, rec.Body.Bytes(), "blocks.0.player", `"PulseBeta"`)
	wantJSON(t, rec.Body.Bytes(), "blocks.0.reason", `"expansion_missing"`)
	wantJSON(t, rec.Body.Bytes(), "blocks.0.card_set", `"mix"`)

	rec = adminDo(t, f, http.MethodDelete, "/v1/admin/pulse/blocks/7", adminOrigin, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE block = %d %s, want 204", rec.Code, rec.Body)
	}

	f.pulseDeleteBlockErr = store.ErrPulseBlockNotFound
	rec = adminDo(t, f, http.MethodDelete, "/v1/admin/pulse/blocks/999", adminOrigin, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("DELETE missing block = %d %s, want 404", rec.Code, rec.Body)
	}
}
