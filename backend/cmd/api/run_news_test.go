package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"ttacommunity/backend/internal/store"
)

// stubBoards holds each run's board, by run, all active with enough opponents, best first.
type stubBoards struct {
	boards  map[int64][]string
	reads   int
	listDay *time.Time
	// before is the board a month before listDay's, nil for none; hall the tournaments with their champions.
	before []string
	hall   []store.HallTournament
	failed error
}

func (s *stubBoards) Leaderboard(_ context.Context, run int64, model string, format int) ([]store.LeaderboardRow, error) {
	s.reads++
	names, ok := s.boards[run]
	if !ok || model != "glicko2_daneo" || format != 0 {
		return nil, store.ErrRunNotFound
	}
	last := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	var rows []store.LeaderboardRow
	for i, n := range names {
		rows = append(rows, store.LeaderboardRow{Name: n, CRating: 2000 - float64(i), Opponents: 40, LastPlayed: &last})
	}
	return rows, nil
}

func (s *stubBoards) RunListDay(context.Context, int64) (*time.Time, error) { return s.listDay, nil }

func (s *stubBoards) RunLastGame(context.Context, int64) (*time.Time, error) {
	last := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	return &last, nil
}

func (s *stubBoards) History(_ context.Context, _ int64, model string, format int, window string) (time.Time, []store.HistoryRow, error) {
	if s.failed != nil {
		return time.Time{}, nil, s.failed
	}
	if s.before == nil || model != "glicko2_daneo" || format != 0 || window != "month" {
		return time.Time{}, nil, store.ErrNoPastBoard
	}
	var rows []store.HistoryRow
	for i, n := range s.before {
		rows = append(rows, store.HistoryRow{Name: n, CRating: 2000 - float64(i)})
	}
	return time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC), rows, nil
}

func (s *stubBoards) HallOfFame(context.Context, int64) (store.HallOfFame, error) {
	return store.HallOfFame{Tournaments: s.hall}, nil
}

// MonthPlayed counts December 2026's games only.
func (s *stubBoards) MonthPlayed(_ context.Context, _ int64, first, last time.Time) (int, int, error) {
	if first.Format(time.DateOnly) != "2026-12-01" || last.Format(time.DateOnly) != "2026-12-31" {
		return 0, 0, errors.New("asked for another month")
	}
	return 20, 12, nil
}

func board(names ...string) []string { return names }

func TestWithRunNews(t *testing.T) {
	ten := board("a", "b", "c", "d", "e", "f", "g", "h", "i", "j")
	tests := []struct {
		name     string
		n        store.Notification
		boards   map[int64][]string
		wantPost bool
		wantIn   []string
		wantErr  bool
	}{
		{name: "a run published", n: store.Notification{Kind: "ratings_run", Run: store.RunNotice{ID: 7, BeforeID: 6}}, wantPost: true},
		{name: "the top 10 changed", n: store.Notification{Kind: "ratings_top10", Run: store.RunNotice{ID: 7, BeforeID: 6}},
			boards: map[int64][]string{6: ten, 7: board("a", "b", "c", "d", "e", "f", "g", "h", "i", "k", "j")}, wantPost: true, wantIn: []string{"k"}},
		{name: "the top 10 the same", n: store.Notification{Kind: "ratings_top10", Run: store.RunNotice{ID: 7, BeforeID: 6}},
			boards: map[int64][]string{6: ten, 7: ten}},
		{name: "the run before deleted", n: store.Notification{Kind: "ratings_top10", Run: store.RunNotice{ID: 7}},
			boards: map[int64][]string{7: ten}},
		{name: "a board that cannot be read", n: store.Notification{Kind: "ratings_top10", Run: store.RunNotice{ID: 7, BeforeID: 6}},
			boards: map[int64][]string{7: ten}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, post, err := withRunNews(context.Background(), &stubBoards{boards: tt.boards}, "https://site.example", tt.n)
			if (err != nil) != tt.wantErr || post != tt.wantPost {
				t.Fatalf("withRunNews = post %v, %v; want post %v, error %v", post, err, tt.wantPost, tt.wantErr)
			}
			if post && got.Run.Link != "https://site.example/ratings/" {
				t.Errorf("link = %q, want the site's leaderboard", got.Run.Link)
			}
			if !slices.Equal(got.Top10.In, tt.wantIn) {
				t.Errorf("into the top 10 = %q, want %q", got.Top10.In, tt.wantIn)
			}
		})
	}
}

func TestRunNewsIsWorkedOutOncePerNotification(t *testing.T) {
	boards := &stubBoards{boards: map[int64][]string{6: board("a"), 7: board("b")}}
	news := newRunNews(boards, stubEditions{}, stubEditions{}, "https://site.example")
	n := store.Notification{ID: 1, Kind: "ratings_top10", Run: store.RunNotice{ID: 7, BeforeID: 6}}
	for range 3 {
		if _, post, err := news.fill(context.Background(), n); !post || err != nil {
			t.Fatalf("fill = post %v, %v; want a post", post, err)
		}
	}
	if boards.reads != 2 {
		t.Errorf("boards read = %d, want 2: each run's once for every endpoint", boards.reads)
	}
}

func TestNewsOfARatingListSaysHowItsBoardMovedAndWhatWasPlayed(t *testing.T) {
	closed := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	n := store.Notification{Kind: "ratings_list", Run: store.RunNotice{ID: 7}}
	boards := map[int64][]string{7: {"Ann", "Bob"}}
	tests := []struct {
		name     string
		boards   *stubBoards
		wantPost bool
		wantErr  bool
		wantWas  int
	}{
		{name: "with a month before", boards: &stubBoards{boards: boards, listDay: &closed, before: board("Bob", "Ann")}, wantPost: true, wantWas: 2},
		{name: "the first month", boards: &stubBoards{boards: boards, listDay: &closed}, wantPost: true, wantWas: 1},
		{name: "a run that kept no list", boards: &stubBoards{boards: boards}},
		{name: "a past board that cannot be read", boards: &stubBoards{boards: boards, listDay: &closed, failed: errors.New("no database")}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, post, err := withRunNews(context.Background(), tt.boards, "https://site.example", n)
			if post != tt.wantPost || (err != nil) != tt.wantErr {
				t.Fatalf("withRunNews = post %v, %v; want post %v, error %v", post, err, tt.wantPost, tt.wantErr)
			}
			if !post {
				return
			}
			l := got.List
			if l.Month != "2027-01" || !l.Closed.Equal(closed) || got.Run.Link != "https://site.example/ratings/" || l.Games != 20 || l.Players != 12 {
				t.Errorf("list news = %+v linking %q, want January 2027 with December's 20 games by 12 players", l, got.Run.Link)
			}
			if len(l.Top) != 2 || l.Top[0].Name != "Ann" || l.Top[0].Was != tt.wantWas {
				t.Errorf("top 10 = %+v, want Ann first, from place %d", l.Top, tt.wantWas)
			}
		})
	}
}

func TestChampionsOfAMonth(t *testing.T) {
	on := func(s string) time.Time {
		d, err := time.Parse(time.DateOnly, s)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	podium := func(finished string, counts bool, winner ...string) store.HallPodium {
		return store.HallPodium{Finished: on(finished), InChampions: counts, Places: []store.HallPlace{
			{Place: 1, Players: winner}, {Place: 2, Players: []string{"runner-up"}}}}
	}
	got := championsOf([]store.HallTournament{
		{Name: "Cup", Podiums: []store.HallPodium{podium("2026-11-30", true, "too early"), podium("2026-12-01", true, "ann"),
			podium("2026-12-31", true, "bob"), podium("2027-01-01", true, "too late"), podium("2026-12-10", false, "left out")}},
		{Name: "Hidden Cup", Podiums: []store.HallPodium{podium("2026-12-10", true, store.DeletedPlayer)}},
		{Name: "Ladder", Champions: []store.HallChampion{{Decided: on("2026-12-14"), Players: []string{"cy", store.DeletedPlayer}}}},
	}, on("2026-12-01"), on("2026-12-31"))
	var won []string
	for _, c := range got {
		won = append(won, c.Tournament+": "+strings.Join(c.Players, ", "))
	}
	if want := []string{"Cup: ann", "Cup: bob", "Ladder: cy"}; !slices.Equal(won, want) {
		t.Errorf("champions = %q, want %q", won, want)
	}
}
