package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

func TestAnAdminMakesChangesAndRemovesARuleset(t *testing.T) {
	const site, owner = "https://ttac-admin.example", "111111111111111111"
	f := &fakeAdmins{}
	for _, step := range []struct {
		method, path, body string
		want               int
	}{
		{http.MethodPost, "/v1/admin/rulesets", `{"name": "Duels", "description": "", "podium": "top_group", "rank_by": "points", "tiebreak_2p": "winnerScore", "tiebreak_3p_plus": "", "level_places": "shared"}`, http.StatusCreated},
		{http.MethodPut, "/v1/admin/rulesets/3", `{"name": "Ladders", "description": "", "podium": "top_group", "rank_by": "points", "level_places": "open"}`, http.StatusNoContent},
		{http.MethodDelete, "/v1/admin/rulesets/4", "", http.StatusNoContent},
	} {
		if rec := adminDoAs(t, f, owner, step.method, step.path, site, step.body); rec.Code != step.want {
			t.Errorf("%s %s = %d %s, want %d", step.method, step.path, rec.Code, rec.Body, step.want)
		}
	}
	if want := "add ruleset Duels top_group points winnerScore shared|set ruleset 3 Ladders|remove ruleset 4"; strings.Join(f.notes, "|") != want {
		t.Errorf("changes = %q, want %q", f.notes, want)
	}
	if want := owner + " ruleset.add Duels|" + owner + " ruleset.set 3|" + owner + " ruleset.remove 4"; strings.Join(f.audits, "|") != want {
		t.Errorf("audits = %q, want %q", f.audits, want)
	}
}

func TestAnOrganiserReadsTheRulesetsAndPicksOne(t *testing.T) {
	const site, org = "https://ttac-admin.example", "222222222222222222"
	f := &fakeAdmins{}
	rec := adminDoAs(t, f, org, http.MethodGet, "/v1/admin/rulesets", "", "")
	wantJSON(t, rec.Body.Bytes(), "0", `{"id": 3, "name": "Ladder", "podium": "top_group", "rank_by": "matches", "tiebreak_2p": "", "level_places": "shared", "used_by": ["Duel Cup"]}`)

	rec = adminDoAs(t, f, org, http.MethodPatch, "/v1/admin/tournaments/worlds", site, `{"ruleset_id": 3}`)
	if rec.Code != http.StatusNoContent || len(f.settings) != 1 || f.settings[0].Ruleset == nil || *f.settings[0].Ruleset != 3 {
		t.Errorf("PATCH ruleset = %d %s, settings %+v; want 204 and ruleset 3", rec.Code, rec.Body, f.settings)
	}
	rec = adminDoAs(t, f, org, http.MethodGet, "/v1/admin/tournaments/worlds", "", "")
	wantJSON(t, rec.Body.Bytes(), "", `{"ruleset_id": 3}`)
}

func TestARulesetChangeIsRefusedWhenItShouldBe(t *testing.T) {
	const site, owner, org = "https://ttac-admin.example", "111111111111111111", "222222222222222222"
	setting := func(name string) string {
		return `{"name": "` + name + `", "description": "", "podium": "top_group", "rank_by": "points", "level_places": "open"}`
	}
	tests := []struct {
		name, who, method, path, origin, body string
		want                                  int
	}{
		{"an organiser makes", org, http.MethodPost, "/v1/admin/rulesets", site, setting("X"), http.StatusForbidden},
		{"an organiser changes", org, http.MethodPut, "/v1/admin/rulesets/3", site, setting("X"), http.StatusForbidden},
		{"an organiser removes", org, http.MethodDelete, "/v1/admin/rulesets/4", site, "", http.StatusForbidden},
		{"another site", owner, http.MethodPost, "/v1/admin/rulesets", "https://evil.example", setting("X"), http.StatusForbidden},
		{"no name", owner, http.MethodPost, "/v1/admin/rulesets", site, setting(""), http.StatusBadRequest},
		{"a name taken", owner, http.MethodPost, "/v1/admin/rulesets", site, setting("Taken"), http.StatusConflict},
		{"changing to a name taken", owner, http.MethodPut, "/v1/admin/rulesets/3", site, setting("Taken"), http.StatusConflict},
		{"changing no ruleset", owner, http.MethodPut, "/v1/admin/rulesets/9", site, setting("X"), http.StatusNotFound},
		{"removing one in use", owner, http.MethodDelete, "/v1/admin/rulesets/3", site, "", http.StatusConflict},
		{"removing no ruleset", owner, http.MethodDelete, "/v1/admin/rulesets/9", site, "", http.StatusNotFound},
		{"giving a tournament no such ruleset", owner, http.MethodPatch, "/v1/admin/tournaments/worlds", site, `{"ruleset_id": 99}`, http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeAdmins{}
			if rec := adminDoAs(t, f, tt.who, tt.method, tt.path, tt.origin, tt.body); rec.Code != tt.want {
				t.Errorf("%s %s = %d %s, want %d", tt.method, tt.path, rec.Code, rec.Body, tt.want)
			}
			if len(f.notes)+len(f.audits)+len(f.settings) != 0 {
				t.Errorf("a refused change still changed something: %q %q %+v", f.notes, f.audits, f.settings)
			}
		})
	}
}
