package httpapi

import (
	"slices"

	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"ttacommunity/backend/internal/enginejob"
	"ttacommunity/backend/internal/store"
)

func TestAdminDataSummaryIsForAdminsAndOrganisers(t *testing.T) {
	for _, who := range []string{"111111111111111111", "222222222222222222"} {
		rec := adminDoAs(t, &fakeAdmins{}, who, http.MethodGet, "/v1/admin/data", "", "")
		var got DataSummary
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("GET data as %s = %d %s", who, rec.Code, rec.Body)
		}
		if got.Games != 144691 || got.NeverPlayed != 36 || got.LatestGame == nil || got.LastLoad != nil {
			t.Errorf("data = %+v", got)
		}
		wantJSON(t, rec.Body.Bytes(), "", `{"database_bytes": 2019000000, "runs_disk_bytes": 1765000000}`)
	}
}

func TestAdminStandingsCheckIsForAdminsAndOrganisers(t *testing.T) {
	for _, who := range []string{"111111111111111111", "222222222222222222"} {
		rec := adminDoAs(t, &fakeAdmins{}, who, http.MethodGet, "/v1/admin/standings-check", "", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET standings check as %s = %d %s", who, rec.Code, rec.Body)
		}
		body := rec.Body.Bytes()
		wantJSON(t, body, "stages_only_on_cge", `18`)
		wantJSON(t, body, "stages.0", `{"cge_tournament": 19, "cge_season": 4, "players": 520, "agree": 519}`)
		wantJSON(t, body, "stages.0.differences.0", `{"player": "Heron_Hill", "kind": "places_after_a_timeout", "cge_games": 6, "held_never_played": 0}`)
		wantJSON(t, body, "stages.0.differences.0.cge_places", `{"p2": null, "p3": [0, 1, 5], "p4": null}`)
	}
}

func TestAdminsAndOrganisersDownloadTheData(t *testing.T) {
	const org = "222222222222222222"
	f := &fakeAdmins{}
	rec := adminDoAs(t, f, org, http.MethodGet, "/v1/admin/export", "", "")
	if rec.Code != http.StatusOK || rec.Body.String() != "PK zip bytes" {
		t.Fatalf("GET export = %d %q, want 200 and the zip", rec.Code, rec.Body)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/zip" {
		t.Errorf("Content-Type = %q", got)
	}
	if got := rec.Header().Get("Content-Disposition"); got != `attachment; filename="ttacommunity-data.zip"` {
		t.Errorf("Content-Disposition = %q", got)
	}
	if rec.Header().Get("Cache-Control") != "no-store" || strings.Join(f.audits, "|") != org+" data.export all" {
		t.Errorf("Cache-Control %q, audits %q", rec.Header().Get("Cache-Control"), f.audits)
	}
	if rec := adminDoAs(t, &fakeAdmins{}, "111111111111111111", http.MethodGet, "/v1/admin/export", "", ""); rec.Code != http.StatusOK {
		t.Errorf("an admin's export = %d, want 200", rec.Code)
	}
}

// brokenExport writes part of the zip, then fails.
type brokenExport struct{ fakeAdmins }

func (*brokenExport) ExportZip(_ context.Context, w io.Writer) error {
	if _, err := w.Write(bytes.Repeat([]byte("PK"), 32<<10)); err != nil {
		return err
	}
	return errors.New("connection reset")
}

func TestAnExportThatFailsPartWayIsAborted(t *testing.T) {
	var logs bytes.Buffer
	requests := &recordedRequests{}
	srv := httptest.NewServer(NewMux(&fakeRatings{}, &brokenExport{}, nil, nil, nil, nil, nil, nil, slog.New(slog.NewJSONHandler(&logs, nil)), requests, stepClock(time.Millisecond)))
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/admin/export", nil)
	req.Header.Set("Cf-Access-Jwt-Assertion", "good-111111111111111111")

	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("GET export: %v", err)
	}
	body, readErr := io.ReadAll(res.Body)
	_ = res.Body.Close()
	srv.Close() // waits for the handler, so its log and report are in

	if !errors.Is(readErr, io.ErrUnexpectedEOF) {
		t.Errorf("reading the export: err = %v, want io.ErrUnexpectedEOF", readErr)
	}
	if bytes.Contains(body, []byte("internal error")) {
		t.Errorf("the export ends with an error body: %q", body[max(0, len(body)-80):])
	}
	id := res.Header.Get("X-Request-Id")
	if !strings.Contains(logs.String(), `"msg":"request failed"`) || !strings.Contains(logs.String(), `"request_id":"`+id+`"`) {
		t.Errorf("log = %q, want a request failed line with request id %q", logs.String(), id)
	}
	if len(requests.got) != 1 || requests.got[0].status != 0 {
		t.Errorf("reported %+v, want one with status 0 (aborted)", requests.got)
	}
}

func (f *fakeAdmins) StartSync(context.Context) (string, error) {
	if f.syncErr != nil {
		return "", f.syncErr
	}
	f.notes = append(f.notes, "start sync")
	return "sync-admin-x1y2z", nil
}

func (f *fakeAdmins) SyncGoing(context.Context) (bool, error) {
	return f.syncGoing, f.syncErr
}

func (f *fakeAdmins) NewestCGESync(context.Context) (store.CGESyncState, bool, error) {
	return f.sync, f.sync.Status != "", nil
}

func TestAnAdminStartsASync(t *testing.T) {
	const site, owner, org = "https://ttac-admin.example", "111111111111111111", "222222222222222222"
	tests := []struct {
		name, as string
		err      error
		wantCode int
		started  bool
	}{
		{"an admin", owner, nil, http.StatusAccepted, true},
		{"a sync already going", owner, enginejob.ErrRunning, http.StatusConflict, false},
		{"no sync set up here", owner, enginejob.ErrNotSetUp, http.StatusServiceUnavailable, false},
		{"an organiser", org, nil, http.StatusForbidden, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeAdmins{syncErr: tt.err}
			rec := adminDoAs(t, f, tt.as, http.MethodPost, "/v1/admin/sync", site, "")
			if rec.Code != tt.wantCode {
				t.Fatalf("status = %d %s, want %d", rec.Code, rec.Body, tt.wantCode)
			}
			wantNotes, wantAudits := []string(nil), []string(nil)
			if tt.started {
				wantJSON(t, rec.Body.Bytes(), "", `{"job": "sync-admin-x1y2z"}`)
				wantNotes, wantAudits = []string{"start sync"}, []string{owner + " sync.start sync-admin-x1y2z"}
			}
			if !slices.Equal(f.notes, wantNotes) || !slices.Equal(f.audits, wantAudits) {
				t.Errorf("notes %q, audits %q; want %q, %q", f.notes, f.audits, wantNotes, wantAudits)
			}
		})
	}
}

func TestAdminDataSaysWhetherASyncIsGoing(t *testing.T) {
	tests := []struct {
		name string
		f    *fakeAdmins
		want string
	}{
		{"a sync going", &fakeAdmins{syncGoing: true}, "true"},
		{"none going", &fakeAdmins{}, "false"},
		{"syncs not set up here", &fakeAdmins{syncErr: enginejob.ErrNotSetUp}, "false"},
		{"the cluster answers with an error", &fakeAdmins{syncGoing: true, syncErr: errors.New("no answer")}, "false"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := adminDoAs(t, tt.f, "111111111111111111", http.MethodGet, "/v1/admin/data", "", "")
			if rec.Code != http.StatusOK {
				t.Fatalf("GET data = %d %s", rec.Code, rec.Body)
			}
			wantJSON(t, rec.Body.Bytes(), "sync_running", tt.want)
		})
	}
}

func TestAnAdminSeesWhereTheNewestSyncIs(t *testing.T) {
	const owner, org = "111111111111111111", "222222222222222222"
	going := store.CGESyncState{
		StartedAt: time.Date(2026, 12, 15, 1, 0, 0, 0, time.UTC), Status: "running", Log: "fetched\n",
		Step: store.CGESyncStep{Number: 4, Of: 5, Name: "Rating and publishing", Done: 9, Total: 31},
	}

	rec := adminDoAs(t, &fakeAdmins{sync: going, syncGoing: true}, owner, http.MethodGet, "/v1/admin/sync", "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET sync = %d %s", rec.Code, rec.Body)
	}
	wantJSON(t, rec.Body.Bytes(), "running", `true`)
	wantJSON(t, rec.Body.Bytes(), "last.step", `{"number": 4, "of": 5, "name": "Rating and publishing", "done": 9, "total": 31}`)
	wantJSON(t, rec.Body.Bytes(), "last.log", `"fetched\n"`)

	rec = adminDoAs(t, &fakeAdmins{}, owner, http.MethodGet, "/v1/admin/sync", "", "")
	wantJSON(t, rec.Body.Bytes(), "", `{"running": false, "last": null}`)

	// Where no Job runs the sync, its record says whether it is going.
	rec = adminDoAs(t, &fakeAdmins{sync: going, syncErr: enginejob.ErrNotSetUp}, owner, http.MethodGet, "/v1/admin/sync", "", "")
	wantJSON(t, rec.Body.Bytes(), "running", `true`)

	if rec := adminDoAs(t, &fakeAdmins{sync: going}, org, http.MethodGet, "/v1/admin/sync", "", ""); rec.Code != http.StatusForbidden {
		t.Errorf("an organiser's GET sync = %d, want 403", rec.Code)
	}
}
