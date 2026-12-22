//go:build integration

package store

import (
	"context"
	"errors"
	"slices"
	"testing"
	"ttacommunity/backend/internal/cgeextract"

	"github.com/jackc/pgx/v5/pgxpool"
)

// changeFixture is a group of two played games, coded b.code("AAAAAAAA") and b.code("BBBBBBBB"), and the players a new
// game seats.
func changeFixture(t *testing.T) (*pgxpool.Pool, *AdminStore, built) {
	t.Helper()
	pool, b := catalogue(t)
	addSampleGames(t, pool,
		game{b.n("Intermezzo S24 - Bronze 1 game 1"), b.n("intermezzo"), "24", "", "Bronze 1", 1, day("2024-09-16")},
		game{b.n("Intermezzo S24 - Bronze 1 game 2"), b.n("intermezzo"), "24", "", "Bronze 1", 2, day("2024-09-17")},
	)
	for name, code := range map[string]string{b.n("Intermezzo S24 - Bronze 1 game 1"): b.code("AAAAAAAA"), b.n("Intermezzo S24 - Bronze 1 game 2"): b.code("BBBBBBBB")} {
		if _, err := pool.Exec(context.Background(), "UPDATE games SET share_code = $2 WHERE name = $1", name, code); err != nil {
			t.Fatalf("coding %s: %v", name, err)
		}
	}
	ensurePlayers(t, pool, b.n("Player One"), b.n("Player Two"), b.n("Player Three"))
	return pool, NewAdminStore(asAdminLogin(t, pool)), b
}

// newEntry is a two-player game coded b.code(code), which Player One wins.
func newEntry(b built, code string) GameEntry {
	return GameEntry{Code: b.code(code), Date: day("2024-09-20"), Seats: []GameSeatEntry{
		{Player: b.n("Player One"), Place: 1, Outcome: "finished", Score: 120},
		{Player: b.n("Player Two"), Place: 2, Outcome: "timed_out", Score: 0},
	}}
}

// gameByCode returns the state, name, group and game number of the game coded code.
func gameByCode(t *testing.T, pool *pgxpool.Pool, code string) (state, name string, group *int64, number *int) {
	t.Helper()
	if err := pool.QueryRow(context.Background(), "SELECT state, name, group_id, game_number FROM games WHERE share_code = $1", code).
		Scan(&state, &name, &group, &number); err != nil {
		t.Fatalf("reading game %s: %v", code, err)
	}
	return state, name, group, number
}

// idOf returns the id of the game coded code.
func idOf(t *testing.T, pool *pgxpool.Pool, code string) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(context.Background(), "SELECT game_id FROM games WHERE share_code = $1", code).Scan(&id); err != nil {
		t.Fatalf("finding game %s: %v", code, err)
	}
	return id
}

func gameCount(t *testing.T, pool *pgxpool.Pool, code string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM games WHERE share_code = $1", code).Scan(&n); err != nil {
		t.Fatalf("counting games coded %s: %v", code, err)
	}
	return n
}

func TestReplaceGameKeepsTheOriginalAndPutsTheNewGameInItsPlace(t *testing.T) {
	ctx := context.Background()
	pool, a, b := changeFixture(t)
	_, origName, origGroup, origNumber := gameByCode(t, pool, b.code("AAAAAAAA"))

	id, err := a.ReplaceGame(ctx, idOf(t, pool, b.code("AAAAAAAA")), newEntry(b, "NEWGAME001"), "The players timed out")
	if err != nil {
		t.Fatalf("ReplaceGame: %v", err)
	}
	if state, _, _, _ := gameByCode(t, pool, b.code("AAAAAAAA")); state != "replaced" {
		t.Errorf("original's state = %q, want replaced", state)
	}
	state, name, group, number := gameByCode(t, pool, b.code("NEWGAME001"))
	if state != "played" || name != origName || *group != *origGroup || *number != *origNumber {
		t.Errorf("new game = %s %q group %d number %d, want played %q group %d number %d",
			state, name, *group, *number, origName, *origGroup, *origNumber)
	}
	changes, err := a.GameChanges(ctx)
	var own []GameChange
	for _, c := range changes {
		if c.Game != nil && c.Game.Code == b.code("AAAAAAAA") {
			own = append(own, c)
		}
	}
	if err != nil || len(own) != 1 {
		t.Fatalf("GameChanges of the game = %+v, %v; want the one change", own, err)
	}
	c := own[0]
	if c.ID != id || c.Action != "replace" || c.Game.Code != b.code("AAAAAAAA") || c.Added.Code != b.code("NEWGAME001") || c.Reason != "The players timed out" {
		t.Errorf("change = %+v, want replace AAAAAAAA by NEWGAME001 with its reason", c)
	}

	if err := a.UndoGameChange(ctx, id); err != nil {
		t.Fatalf("UndoGameChange: %v", err)
	}
	if state, _, _, _ := gameByCode(t, pool, b.code("AAAAAAAA")); state != "played" {
		t.Errorf("original's state once undone = %q, want played", state)
	}
	if n := gameCount(t, pool, b.code("NEWGAME001")); n != 0 {
		t.Errorf("new games once undone = %d, want 0", n)
	}
}

func TestRemoveGameKeepsItAndUndoGivesBackItsEarlierState(t *testing.T) {
	ctx := context.Background()
	pool, a, b := changeFixture(t)
	setGameState(t, pool, b.n("Intermezzo S24 - Bronze 1 game 2"), "never_played")

	id, err := a.RemoveGame(ctx, idOf(t, pool, b.code("BBBBBBBB")), "Not a tournament game")
	if err != nil {
		t.Fatalf("RemoveGame: %v", err)
	}
	if state, _, _, _ := gameByCode(t, pool, b.code("BBBBBBBB")); state != "removed" {
		t.Errorf("state = %q, want removed", state)
	}
	if err := a.UndoGameChange(ctx, id); err != nil {
		t.Fatalf("UndoGameChange: %v", err)
	}
	if state, _, _, _ := gameByCode(t, pool, b.code("BBBBBBBB")); state != "never_played" {
		t.Errorf("state once undone = %q, want never_played", state)
	}
}

func TestApplyCGEExtractKeepsWhatAdminChanged(t *testing.T) {
	ctx := context.Background()
	pool := migrated(t) // applies an extract to every game
	addSampleGames(t, pool,
		game{"Intermezzo S24 - Bronze 1 game 1", "intermezzo", "24", "", "Bronze 1", 1, day("2024-01-02")},
		game{"Intermezzo S24 - Bronze 1 game 2", "intermezzo", "24", "", "Bronze 1", 2, day("2024-01-09")},
	)
	setSeats(t, pool, "%game 1", Seat{"ann", 200}, Seat{"bob", 150})
	setSeats(t, pool, "%game 2", Seat{"cy", 120}, Seat{"dee", 90})
	setShareCode(t, pool, "Intermezzo S24 - Bronze 1 game 1", "CODEAAAA")
	setShareCode(t, pool, "Intermezzo S24 - Bronze 1 game 2", "CODEBBBB")
	a := NewAdminStore(asAdminLogin(t, pool))
	entry := GameEntry{Code: "CODENEWW", Date: day("2024-01-05"), Seats: []GameSeatEntry{
		{Player: "ann", Place: 1, Outcome: "finished", Score: 180}, {Player: "bob", Place: 2, Outcome: "finished", Score: 170}}}
	replaced, err := a.ReplaceGame(ctx, idOf(t, pool, "CODEAAAA"), entry, "Timed out")
	if err != nil {
		t.Fatalf("ReplaceGame: %v", err)
	}
	if _, err := a.RemoveGame(ctx, idOf(t, pool, "CODEBBBB"), "Not a tournament game"); err != nil {
		t.Fatalf("RemoveGame: %v", err)
	}

	cancelled := extractOf(19, 100, "CODEAAAA", cgeGone(1, "ann"), cgeGone(2, "bob"))
	for i := range cancelled {
		cancelled[i].State = "cancelled"
	}
	other := extractOf(19, 102, "CODENEWW", cgeDone(1, "ann", 1, 180), cgeDone(2, "bob", 2, 170))
	for i := range other {
		other[i].GroupID, other[i].GroupName = 72, "Bronze 3"
	}
	kept := extractOf(19, 101, "CODEBBBB", cgeDone(3, "cy", 1, 120), cgeDone(4, "dee", 2, 90))
	tournaments := map[int]cgeextract.Tournament{19: {ID: 19, Name: "Intermezzo Championship"}}
	for _, x := range []cgeextract.Extract{
		{Seats: slices.Concat(cancelled, other, kept), Tournaments: tournaments},
		{Seats: kept, Removed: slices.Concat(cancelled, other), Tournaments: tournaments},
	} {
		plan, err := PlanCGEExtract(ctx, pool, x, nil)
		if err != nil {
			t.Fatalf("PlanCGEExtract: %v", err)
		}
		if _, err := ApplyCGEExtract(ctx, pool, plan, CGEInput{Extract: x}); err != nil {
			t.Fatalf("ApplyCGEExtract: %v", err)
		}
	}

	got := rowsOf(t, pool, `SELECT g.share_code || ' ' || g.state || ' ' || coalesce(gr.name, '-') || ' ' || coalesce(gr.cge_group::text, '-')
		FROM games g LEFT JOIN groups gr USING (group_id) ORDER BY 1`)
	want := []string{"CODEAAAA replaced Bronze 1 70", "CODEBBBB removed Bronze 1 70", "CODENEWW played Bronze 1 70"}
	if !slices.Equal(got, want) {
		t.Errorf("games = %q, want %q: each change kept, the replacement in its original's group, nothing CGE removed deleted", got, want)
	}
	if err := a.UndoGameChange(ctx, replaced); !errors.Is(err, ErrAddedGameLoaded) {
		t.Errorf("UndoGameChange of a replacement an extract has matched = %v, want %v", err, ErrAddedGameLoaded)
	}
}
