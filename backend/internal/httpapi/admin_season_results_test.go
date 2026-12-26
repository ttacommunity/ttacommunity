package httpapi

import (
	"context"
	"net/http"
	"testing"

	"ttacommunity/backend/internal/store"
)

func (f *fakeAdmins) SeasonResults(_ context.Context, slug, season string) (store.SeasonResults, error) {
	if slug == "cge_1621" && season == "1" {
		return store.SeasonResults{Tournament: "Team Championship", SeasonWord: "Edition", Games: []store.SeasonGame{{Seats: []store.SeasonSeat{{Player: "Ann"}}}}}, nil
	}
	if slug != "royal_league" || season != "2017–" {
		return store.SeasonResults{}, store.ErrNoTournament
	}
	return store.SeasonResults{Tournament: "Royal League", Games: []store.SeasonGame{
		{Stage: "Stage 1", Group: "Duke 1", Number: 2, Seats: []store.SeasonSeat{
			{Player: "Ann", Position: 3, Culture: 210.5, Outcome: "finished"}, {Player: "=Bob", Position: 1, Culture: 0, Outcome: "finished"},
			{Player: "Cy", Position: 4, Outcome: "resigned"}, {Player: "Dee", Position: 2, Outcome: "timed_out"}}},
		{Number: 7, CGEName: "Stage 1A 2p Game 1", Seats: []store.SeasonSeat{{Player: "Ann", Culture: 150}, {Player: "Bob", Outcome: "placing_only"}}},
	}}, nil
}

func TestAdminSeasonResultsAsCSV(t *testing.T) {
	const path = "/v1/admin/tournaments/royal_league/seasons/2017%E2%80%93/results.csv"
	for role, who := range map[string]string{"organiser": "222222222222222222", "admin": "111111111111111111"} {
		t.Run(role, func(t *testing.T) {
			rec := adminDoAs(t, &fakeAdmins{}, who, http.MethodGet, path, "", "")
			if rec.Code != http.StatusOK {
				t.Fatalf("GET results as %s = %d %s, want 200", role, rec.Code, rec.Body)
			}
			for header, want := range map[string]string{
				"Content-Type":        "text/csv",
				"Cache-Control":       cacheNone,
				"Content-Disposition": `attachment; filename*=utf-8''Royal%20League%20-%20Season%202017%E2%80%93%20-%20Results.csv`,
			} {
				if got := rec.Header().Get(header); got != want {
					t.Errorf("%s = %q, want %q", header, got, want)
				}
			}
			want := "\ufeffTournament,Season,Stage,Group,Game,Players," +
				"Player 1,Starting position 1,Score 1,Player 2,Starting position 2,Score 2," +
				"Player 3,Starting position 3,Score 3,Player 4,Starting position 4,Score 4\r\n" +
				"Royal League,2017–,Stage 1,Duke 1,2,4,Ann,3,210.5,'=Bob,1,0,Cy,4,resigned,Dee,2,timed out\r\n" +
				"Royal League,2017–,,,Stage 1A 2p Game 1,2,Ann,,150,Bob,,,,,,,,\r\n"
			if got := rec.Body.String(); got != want {
				t.Errorf("body =\n%q\nwant\n%q", got, want)
			}
		})
	}
}

func TestTheResultsFileIsNamedForTheTournamentNotItsSlug(t *testing.T) {
	rec := adminDo(t, &fakeAdmins{}, http.MethodGet, "/v1/admin/tournaments/cge_1621/seasons/1/results.csv", "", "")
	want := `attachment; filename="Team Championship - Edition 1 - Results.csv"`
	if got := rec.Header().Get("Content-Disposition"); rec.Code != http.StatusOK || got != want {
		t.Errorf("GET = %d, Content-Disposition %q; want 200, %q", rec.Code, got, want)
	}
}

func TestAdminSeasonResultsRefuses(t *testing.T) {
	tests := []struct {
		name, who, path string
		want            int
	}{
		{"a season without played games", "222222222222222222", "/v1/admin/tournaments/royal_league/seasons/99/results.csv", http.StatusNotFound},
		{"someone who is not in admin", "333333333333333333", "/v1/admin/tournaments/royal_league/seasons/2017%E2%80%93/results.csv", http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if rec := adminDoAs(t, &fakeAdmins{}, tt.who, http.MethodGet, tt.path, "", ""); rec.Code != tt.want {
				t.Errorf("GET %s = %d %s, want %d", tt.path, rec.Code, rec.Body, tt.want)
			}
		})
	}
}
