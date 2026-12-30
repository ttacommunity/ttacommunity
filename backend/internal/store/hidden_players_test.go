//go:build integration

package store

// One test of the rule that a deleted or banned player is masked or left out wherever a name is shown.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
)

func TestEveryPageMasksAHiddenPlayer(t *testing.T) {
	pool := shared(t)
	run := publishedRun(t, pool)
	// The pages that read every player of a run share this one; each writes tables the others do not read.
	whole := publishedRun(t, pool)

	t.Run("player hides deleted and banned accounts", func(t *testing.T) {
		b := build(pool, "catalogue")
		r := NewRatingsReader(asReader(t, pool))
		ctx := context.Background()
		addPlayers(t, pool, b.n("ann"), b.n("bob"), b.n("dan"))
		hideAccount(t, pool, b.n("ann"), "deleted")
		hideAccount(t, pool, b.n("bob"), "banned")
		hideAccount(t, pool, b.n("dan"), "")

		for _, name := range []string{b.n("ann"), b.n("bob")} {
			if _, err := r.Player(ctx, run, name); !errors.Is(err, ErrPlayerNotFound) {
				t.Errorf("Player(%q) = %v, want ErrPlayerNotFound", name, err)
			}
		}
		if got, err := r.Player(ctx, run, b.n("dan")); err != nil || got.Name != b.n("dan") {
			t.Errorf("Player(dan) = %q, %v; want dan", got.Name, err)
		}
	})

	t.Run("player rivals leaves out hidden players", func(t *testing.T) {
		b := build(pool, "catalogue")
		ctx := context.Background()
		addGame(t, pool, run, "2025-01-01", "Cup", Seat{b.n("ann"), 9}, Seat{b.n("bob"), 5}, Seat{b.n("cat"), 3})
		addGame(t, pool, run, "2025-01-02", "Cup", Seat{b.n("ann"), 9}, Seat{b.n("bob"), 5})
		hideAccount(t, pool, b.n("bob"), "banned")

		_, got, err := NewRatingsReader(asReader(t, pool)).PlayerRivals(ctx, run, b.n("ann"), 0, true, false)
		if err != nil {
			t.Fatalf("PlayerRivals: %v", err)
		}
		if len(got) != 1 || got[0].Name != b.n("cat") {
			t.Errorf("PlayerRivals(ann) = %+v, want cat only: bob's account is banned", got)
		}
	})

	t.Run("versus masks a hidden players seat", func(t *testing.T) {
		b := build(pool, "catalogue")
		r := NewRatingsReader(asReader(t, pool))
		ctx := context.Background()
		addPlayers(t, pool, b.n("ann"), b.n("bob"), b.n("cy"))
		addGame(t, pool, run, "2024-02-01", "Cup", Seat{b.n("cy"), 9}, Seat{b.n("bob"), 7}, Seat{b.n("ann"), 5})
		hideAccount(t, pool, b.n("cy"), "deleted")

		_, _, got, err := r.Versus(ctx, run, b.n("ann"), b.n("bob"), true, false)
		if err != nil {
			t.Fatalf("Versus: %v", err)
		}
		if len(got) != 1 || got[0].Seats[0].Name != DeletedPlayer {
			t.Errorf("Versus(ann, bob) = %v, want the one game with cy's seat as %q", got, DeletedPlayer)
		}
	})

	t.Run("year board masks hidden champions", func(t *testing.T) {
		b := build(pool, "catalogue")
		ctx := context.Background()
		run := whole
		addGame(t, pool, run, "2025-06-01", "Cup", Seat{b.n("ann"), 9}, Seat{b.n("cat"), 5})
		addHistory(t, pool, run, "glicko2_std", 0, b.n("cat"), "2025-06-30", 1600)
		addYearlyTitle(t, pool, run, b.n("ann"), 2025, "WC")
		addYearlyTitle(t, pool, run, b.n("cat"), 2025, "WC")
		hideAccount(t, pool, b.n("ann"), "deleted")

		got, err := NewRatingsReader(asReader(t, pool)).YearBoard(ctx, run, 2025, "glicko2_std", 0)
		if err != nil {
			t.Fatalf("YearBoard: %v", err)
		}
		if want := "[{Deleted player false} {cat false}]"; b.plain(fmt.Sprint(got.Champions)) != want {
			t.Errorf("2025 champions = %v, want %s: ann's account is deleted", got.Champions, want)
		}
	})

	t.Run("catalogue masks a hidden organiser", func(t *testing.T) {
		b := build(pool, "catalogue")
		addSampleGames(t, pool, game{b.n("Wimbledon 2024 Stage 1 - group 1 game 1"), b.n("wimbledon"), "2024", "Stage 1", "group 1", 1, day("2024-07-01")})
		addPlayers(t, pool, b.n("cat"))
		hideAccount(t, pool, b.n("cat"), "banned")
		addCGETournaments(t, pool,
			cgeTournament{ID: b.num(4991), Name: "Wimbledon 2024", Status: "finished", Organiser: b.n("Cat"),
				Created: date("2024-06-01"), Finished: date("2025-02-24"), Tournament: b.n("wimbledon"), Season: "2024"},
			cgeTournament{ID: b.num(4992), Name: "Wimbledon 2025", Status: "running", Organiser: b.n("dan"),
				Created: date("2025-06-01"), Tournament: b.n("wimbledon"), Season: "2025"},
		)

		withSpans(t, pool, run)
		view, err := NewRatingsReader(asReader(t, pool)).Catalogue(context.Background(), run)
		if err != nil {
			t.Fatalf("Catalogue: %v", err)
		}
		var organisers []string
		for _, c := range ownCatalogue(b, view).CGE {
			organisers = append(organisers, c.Organiser)
		}
		if want := []string{b.n("dan"), "Deleted player"}; !slices.Equal(organisers, want) {
			t.Errorf("organisers = %q, want %q: cat's account is banned (named Cat)", organisers, want)
		}
	})

	t.Run("catalogue names and masks an organiser by their account", func(t *testing.T) {
		b := build(pool, "catalogue")
		ctx := context.Background()
		addSampleGames(t, pool, game{b.n("Wimbledon 2024 Stage 1 - group 1 game 1"), b.n("wimbledon"), "2024", "Stage 1", "group 1", 1, day("2024-07-01")})
		keeper, heron := b.n("Lantern_Keeper"), b.n("Quiet_Heron")
		addPlayers(t, pool, keeper, b.n("deleted_user_9"), heron)
		account := map[string]int64{}
		for _, a := range []struct {
			key, player, name string
			deleted, banned   bool
		}{
			{"keeper", keeper, keeper, false, false}, {"deleted", b.n("deleted_user_9"), b.n("deleted_user_9"), true, false},
			{"heron", heron, heron, false, false}, {"heron's old", heron, b.n("Quiet_Heron_old"), false, true},
		} {
			account[a.key] = cgeUser()
			addAccounts(t, pool, cgeAccount{CGEUser: account[a.key], Player: a.player, Name: a.name, Deleted: a.deleted, Banned: a.banned})
		}
		tests := []struct {
			name      string
			id        int
			organiser string
			account   int64
			want      string
		}{
			{"a held name is kept", b.num(61), "an organiser", account["keeper"], "an organiser"},
			{"an empty name comes from the account", b.num(62), "", account["keeper"], keeper},
			{"a deleted account is masked", b.num(63), "", account["deleted"], DeletedPlayer},
			{"a player with a banned account is masked", b.num(64), "", account["heron"], DeletedPlayer},
			{"no account leaves it empty", b.num(65), "", 0, ""},
			{"a held name is masked by its banned account", b.num(66), "Heron_of_old", account["heron"], DeletedPlayer},
		}
		var rows []cgeTournament
		for _, tt := range tests {
			rows = append(rows, cgeTournament{ID: tt.id, Name: tt.name, Status: "finished", Organiser: tt.organiser, Finished: date("2024-08-01")})
		}
		addCGETournaments(t, pool, rows...)
		for _, tt := range tests {
			showCGETournament(t, pool, tt.id)
			if tt.account != 0 {
				if _, err := pool.Exec(ctx, "UPDATE cge_tournaments SET organiser_user = $2 WHERE cge_tournament = $1", tt.id, tt.account); err != nil {
					t.Fatal(err)
				}
			}
		}

		withSpans(t, pool, run)
		view, err := NewRatingsReader(asReader(t, pool)).Catalogue(ctx, run)
		if err != nil {
			t.Fatalf("Catalogue: %v", err)
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				i := slices.IndexFunc(view.CGE, func(c CGEEntry) bool { return c.ID == tt.id })
				if i < 0 {
					t.Fatalf("CGE tournament %d not listed", tt.id)
				}
				if got := view.CGE[i].Organiser; got != tt.want {
					t.Errorf("organiser = %q, want %q", got, tt.want)
				}
			})
		}
	})

	t.Run("catalogue tournament hides a player banned since it was read", func(t *testing.T) {
		b := build(pool, "catalogue")
		addSampleGames(t, pool, game{b.n("Wimbledon 2024 Stage 1 - group 1 game 1"), b.n("wimbledon"), "2024", "Stage 1", "group 1", 1, day("2024-07-01")})
		setSeats(t, pool, b.n("%game 1"), Seat{b.n("ann"), 120}, Seat{b.n("bob"), 80})
		withSpans(t, pool, run)
		ctx := context.Background()
		r := NewRatingsReader(asReader(t, pool))
		if _, err := r.CatalogueTournament(ctx, run, b.n("wimbledon")); err != nil {
			t.Fatalf("CatalogueTournament: %v", err)
		}

		hideAccount(t, pool, b.n("ann"), "banned")
		got, err := r.CatalogueTournament(ctx, run, b.n("wimbledon"))
		if err != nil {
			t.Fatalf("CatalogueTournament again: %v", err)
		}
		if len(got.GameRecords) != 1 || got.GameRecords[0].Name != DeletedPlayer {
			t.Errorf("game records = %+v, want ann's win shown as %s", got.GameRecords, DeletedPlayer)
		}
		if slices.Contains(got.Players, b.n("ann")) {
			t.Errorf("players = %q, want ann left out once banned", got.Players)
		}
	})

	t.Run("catalogue tournament leaves out hidden players top tier wins and stories", func(t *testing.T) {
		b := build(pool, "catalogue")
		ctx := context.Background()
		addSampleGames(t, pool, game{b.n("Mercurial Season 20 - 3-Neon 2 game 4"), b.n("mercurial_ladder"), "20", "", "3-Neon 2", 4, day("2024-03-01")})
		addPlayers(t, pool, b.n("cat"))
		hideAccount(t, pool, b.n("ann"), "deleted")
		src := "the organisers' Hall of Fame"
		addLadderWins(t, pool,
			ladderWin{Ladder: b.n("mercurial_ladder"), Player: b.n("ann"), Wins: 4, Source: src},
			ladderWin{Ladder: b.n("mercurial_ladder"), Player: b.n("cat"), Wins: 1, Source: src},
		)
		if err := NewAdminStore(pool).SetStories(ctx, b.n("mercurial_ladder"), []Story{
			{Player: b.n("ann"), Title: "First", Text: "A story."}, {Player: b.n("cat"), Title: "Second", Text: "Another."},
		}); err != nil {
			t.Fatalf("SetStories: %v", err)
		}

		withSpans(t, pool, run)
		got, err := NewRatingsReader(asReader(t, pool)).CatalogueTournament(ctx, run, b.n("mercurial_ladder"))
		if err != nil {
			t.Fatalf("CatalogueTournament: %v", err)
		}
		if len(got.TopTierWins) != 1 || got.TopTierWins[0].Name != b.n("cat") {
			t.Errorf("top-tier wins = %+v, want cat's only: ann's account is deleted", got.TopTierWins)
		}
		if len(got.Stories) != 1 || got.Stories[0].Player != b.n("cat") {
			t.Errorf("stories = %+v, want cat's only: ann's left out", got.Stories)
		}
	})

	t.Run("catalogue tournament masks deleted and banned seats", func(t *testing.T) {
		b := build(pool, "catalogue")
		addSampleGames(t, pool, game{b.n("Wimbledon 2024 Stage 1 - group 1 game 1"), b.n("wimbledon"), "2024", "Stage 1", "group 1", 1, day("2024-07-01")})
		setSeats(t, pool, b.n("%game 1"), Seat{b.n("ann"), 120}, Seat{b.n("bob"), 80})
		ctx := context.Background()
		hideAccount(t, pool, b.n("ann"), "deleted")
		hideAccount(t, pool, b.n("bob"), "banned")

		withSpans(t, pool, run)
		got, err := NewRatingsReader(asReader(t, pool)).CatalogueTournament(ctx, run, b.n("wimbledon"))
		if err != nil {
			t.Fatalf("CatalogueTournament: %v", err)
		}
		want := []GameRecord{
			{Name: "Deleted player", Score: 120, Opponents: []Seat{{Name: "Deleted player", Score: 80}}, Tournament: b.n("Wimbledon 2024 Stage 1 - group 1 game 1"), Date: day("2024-07-01")},
		}
		if diff := cmp.Diff(want, got.GameRecords, cmpopts.IgnoreFields(GameRecord{}, "GameID", "Place")); diff != "" {
			t.Errorf("masked game records (-want +got):\n%s", diff)
		}
		if slices.Contains(got.Players, b.n("ann")) || slices.Contains(got.Players, b.n("bob")) {
			t.Errorf("got.Players = %v, want deleted/banned players excluded from suggestions", got.Players)
		}
	})

	t.Run("catalogue tournament masks hidden players on podiums", func(t *testing.T) {
		b := build(pool, "catalogue")
		ctx := context.Background()
		addSampleGames(t, pool,
			game{b.n("Wimbledon 2023 stage 1"), b.n("wimbledon"), "2023", "Stage 1", "", 0, day("2023-07-15")},
			game{b.n("Wimbledon 2024 Stage 1 - group 1 game 1"), b.n("wimbledon"), "2024", "Stage 1", "group 1", 1, day("2024-07-01")},
		)
		addPlayers(t, pool, b.n("cat"), b.n("dan"))
		hideAccount(t, pool, b.n("ann"), "deleted")
		hideAccount(t, pool, b.n("dan"), "banned")
		addPodiums(t, pool,
			podium{Cup: b.n("wimbledon"), Season: "2023", Place: 1, Player: b.n("ann"), Source: "CGE", Finished: day("2023-07-20")},
			podium{Cup: b.n("wimbledon"), Season: "2023", Place: 2, Player: b.n("cat"), Source: "CGE", Finished: day("2023-07-20")},
		)
		if err := NewAdminStore(pool).SetPodium(ctx, b.n("wimbledon"), "2024", []PodiumEntry{{Place: 1, Name: b.n("dan")}, {Place: 2, Name: b.n("cat")}}, ""); err != nil {
			t.Fatalf("SetPodium: %v", err)
		}

		withSpans(t, pool, run)
		got, err := NewRatingsReader(asReader(t, pool)).CatalogueTournament(ctx, run, b.n("wimbledon"))
		if err != nil {
			t.Fatalf("CatalogueTournament: %v", err)
		}
		if diff := cmp.Diff([][]string{{"Deleted player", b.n("cat")}, {"Deleted player", b.n("cat")}}, podiumNames(got.Seasons)); diff != "" {
			t.Errorf("podiums, ann (deleted) and dan (banned, set in admin) masked (-want +got):\n%s", diff)
		}
	})

	t.Run("recent podiums masks hidden players", func(t *testing.T) {
		b := build(pool, "catalogue")
		ctx := context.Background()
		run := whole
		addSampleGames(t, pool, game{b.n("Wimbledon 2023 stage 1"), b.n("wimbledon"), "2023", "Stage 1", "", 0, day("2023-07-15")})
		addPlayers(t, pool, b.n("cat"))
		hideAccount(t, pool, b.n("ann"), "banned")
		addPodiums(t, pool,
			podium{Cup: b.n("wimbledon"), Season: "2023", Place: 1, Player: b.n("ann"), Source: "CGE", Finished: day("2023-07-20")},
			podium{Cup: b.n("wimbledon"), Season: "2023", Place: 2, Player: b.n("cat"), Source: "CGE", Finished: day("2023-07-20")},
		)

		withOwnSpans(t, pool, run, b)
		got, err := NewRatingsReader(asReader(t, pool)).RecentPodiums(ctx, run, 12, 8)
		if err != nil {
			t.Fatalf("RecentPodiums: %v", err)
		}
		if diff := cmp.Diff([]string{"wimbledon 2023 2023-07-15 Deleted player,cat"}, ownLines(b, podiumLines(got))); diff != "" {
			t.Errorf("recent podiums, ann's account banned (-want +got):\n%s", diff)
		}
	})

	t.Run("history leaves out hidden players", func(t *testing.T) {
		b := build(pool, "catalogue")
		addPlayers(t, pool, b.n("ann"), b.n("cat"))
		hideAccount(t, pool, b.n("ann"), "deleted")
		for i, name := range []string{b.n("ann"), b.n("cat")} {
			addWindow(t, pool, whole, "glicko2_daneo", 0, "month", name, "2026-09-30", i+1, 1600)
		}
		_, rows, err := NewRatingsReader(asReader(t, pool)).History(context.Background(), whole, "glicko2_daneo", 0, "month")
		if err != nil || len(rows) != 1 || rows[0].Name != b.n("cat") {
			t.Errorf("History(month) = %+v, %v; want cat only: ann's account is deleted", rows, err)
		}
	})

	t.Run("history of the last update leaves out hidden players", func(t *testing.T) {
		pool := alone(t) // the last update is found from every data load in the database
		r := NewRatingsReader(asReader(t, pool))
		addPlayers(t, pool, "ann", "cat")
		hideAccount(t, pool, "ann", "deleted")
		addDataLoad(t, pool, time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), "2026-09-30")
		before := publishedRun(t, pool)
		startedAt(t, pool, before, time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC))
		addDataLoad(t, pool, time.Date(2026, 10, 3, 0, 0, 0, 0, time.UTC), "2026-10-02")
		run := publishedRun(t, pool)
		startedAt(t, pool, run, time.Date(2026, 10, 4, 0, 0, 0, 0, time.UTC))
		for i, name := range []string{"ann", "cat"} {
			addRating(t, pool, before, "glicko2_daneo", 0, name, ptr(i+1), 1600)
		}
		_, rows, err := r.History(context.Background(), run, "glicko2_daneo", 0, "last_update")
		if err != nil || len(rows) != 1 || rows[0].Name != "cat" {
			t.Errorf("History(last_update) = %+v, %v; want cat only: ann's account is deleted", rows, err)
		}
	})

	t.Run("leaderboard excludes deleted and banned players", func(t *testing.T) {
		b := build(pool, "catalogue")
		r := NewRatingsReader(asReader(t, pool))
		ctx := context.Background()
		run := whole
		addPlayers(t, pool, b.n("ann"), b.n("bob"), b.n("cat"))
		addRating(t, pool, run, "glicko2_daneo", 0, b.n("ann"), ptr(1), 1900)
		addRating(t, pool, run, "glicko2_daneo", 0, b.n("bob"), ptr(2), 1700)
		addRating(t, pool, run, "glicko2_daneo", 0, b.n("cat"), ptr(3), 1500)
		hideAccount(t, pool, b.n("ann"), "deleted")
		hideAccount(t, pool, b.n("bob"), "banned")

		got, err := r.Leaderboard(ctx, run, "glicko2_daneo", 0)
		if err != nil {
			t.Fatalf("Leaderboard: %v", err)
		}
		var names []string
		for _, p := range got {
			names = append(names, p.Name)
		}
		if want := []string{b.n("cat")}; !slices.Equal(names, want) {
			t.Errorf("Leaderboard names = %q, want %q (ann and bob omitted)", names, want)
		}
	})

	t.Run("community leaderboard excludes deleted and banned players", func(t *testing.T) {
		b := build(pool, "catalogue")
		r := NewRatingsReader(asReader(t, pool))
		ctx := context.Background()
		addPlayers(t, pool, b.n("ann"), b.n("bob"), b.n("dan"))
		hideAccount(t, pool, b.n("ann"), "deleted")
		hideAccount(t, pool, b.n("bob"), "banned")
		hideAccount(t, pool, b.n("dan"), "")
		var standings []communityStanding
		for i, name := range []string{b.n("ann"), b.n("bob"), b.n("dan")} {
			standings = append(standings, communityStanding{Edition: b.n("2024"), SheetRow: i + 1, Rank: i + 1, Player: name, Points: float64(7000 - 1000*i), Events: 10, Source: "s"})
		}
		addEdition(t, pool, b.n("2024"), 2024)
		addCommunityStandings(t, pool, standings...)

		got, err := r.CommunityLeaderboard(ctx, run, b.n("2024"))
		if err != nil {
			t.Fatalf("CommunityLeaderboard: %v", err)
		}
		if len(got) != 1 || got[0].Name != b.n("dan") {
			t.Errorf("CommunityLeaderboard = %+v, want only dan (ann and bob excluded)", got)
		}
	})

	t.Run("hall of fame leaves out hidden players", func(t *testing.T) {
		b := build(pool, "catalogue")
		ctx := context.Background()
		run := whole
		addPlayers(t, pool, b.n("ann"), b.n("bob"), b.n("cat"))
		hideAccount(t, pool, b.n("ann"), "deleted")
		hideAccount(t, pool, b.n("bob"), "banned")
		if _, err := pool.Exec(ctx, `INSERT INTO tournament_legends (run_id, position, player_id, world_titles, international_titles,
			    intermezzo_titles, royal_league_titles, gold, silver, bronze)
			SELECT $1, l.position, p.player_id, l.w, l.i, 0, 0, 1, 0, 0
			FROM (VALUES (1, $2, 1, 0), (2, $3, 1, 0), (3, $4, 0, 1)) AS l(position, name, w, i) JOIN players p USING (name)`,
			run, b.n("ann"), b.n("bob"), b.n("cat")); err != nil {
			t.Fatalf("adding legends: %v", err)
		}
		board := []string{b.n("ann"), b.n("bob")}
		for i := 1; i <= 10; i++ {
			board = append(board, b.n(fmt.Sprintf("g%02d", i)))
		}
		for i, name := range board {
			_, err := pool.Exec(ctx, `INSERT INTO tournament_boards (run_id, series, player_id, points, position)
				VALUES ($1, 'grand_slams', $2, 0, $3), ($1, 'ladders', $2, 0, $3)`, run, playerID(t, pool, name), i+1)
			if err != nil {
				t.Fatalf("adding board rows: %v", err)
			}
		}

		got, err := NewRatingsReader(asReader(t, pool)).HallOfFame(ctx, run)
		if err != nil {
			t.Fatalf("HallOfFame: %v", err)
		}
		if len(got.Legends) != 1 || got.Legends[0].Name != b.n("cat") {
			t.Errorf("legends = %+v, want cat only: ann's account is deleted, bob's banned", got.Legends)
		}
		for what, rows := range map[string][]TrophyRow{"grand slams": got.GrandSlams, "ladders": got.Ladders} {
			if len(rows) != 10 || rows[0].Name != b.n("g01") || rows[9].Name != b.n("g10") {
				t.Errorf("%s = %+v, want g01 to g10: ten rows without ann and bob", what, rows)
			}
		}
	})

	t.Run("tournament series hides hidden players", func(t *testing.T) {
		b := build(pool, "catalogue")
		ctx := context.Background()
		addPlayers(t, pool, b.n("ann"), b.n("cat"))
		hideAccount(t, pool, b.n("ann"), "deleted")
		addPeakTitle(t, pool, run, b.n("ann"), "WC", 2024)
		for i, name := range []string{b.n("ann"), b.n("cat")} {
			if _, err := pool.Exec(ctx, `INSERT INTO tournament_boards (run_id, series, player_id, points, position)
				VALUES ($1, $4, $2, 0, $3)`, run, playerID(t, pool, name), i+1, b.n("international")); err != nil {
				t.Fatalf("adding %s's board row: %v", name, err)
			}
			if _, err := pool.Exec(ctx, `INSERT INTO tournament_season_records (run_id, series, season, division, player_id, points,
				games, placings, last_date, first_match_id)
				VALUES ($1, $5, 30, 'Grandmaster', $2, $3, 7, '{3,1,1,0}', '2025-07-31', $4)`,
				run, playerID(t, pool, name), float64(30-i), i+1, b.n("international")); err != nil {
				t.Fatalf("adding %s's season: %v", name, err)
			}
		}

		got, err := NewRatingsReader(asReader(t, pool)).TournamentSeries(ctx, run, b.n("international"))
		if err != nil {
			t.Fatalf("TournamentSeries: %v", err)
		}
		if len(got.Board) != 1 || got.Board[0].Name != b.n("cat") {
			t.Errorf("board = %+v, want cat only: ann's account is deleted", got.Board)
		}
		var seasons []string
		for _, s := range got.SeasonRecords {
			seasons = append(seasons, fmt.Sprintf("%s %v %g", b.plain(s.Name), s.WorldChampion, s.Points))
		}
		if want := []string{"Deleted player false 30", "cat false 29"}; !slices.Equal(seasons, want) {
			t.Errorf("season records = %q, want %q: ann's season kept, its name and crown masked", seasons, want)
		}
	})

	t.Run("catalogue games masks deleted and banned seats", func(t *testing.T) {
		b := build(pool, "catalogue")
		ctx := context.Background()
		addSampleGames(t, pool, game{b.n("Wimbledon 2024 Stage 1 - group 1 game 1"), b.n("wimbledon"), "2024", "Stage 1", "group 1", 1, day("2024-07-01")})
		setSeats(t, pool, b.n("%game 1"), Seat{b.n("ann"), 100}, Seat{b.n("bob"), 80})
		hideAccount(t, pool, b.n("ann"), "deleted")
		hideAccount(t, pool, b.n("bob"), "banned")

		r := NewRatingsReader(asReader(t, pool))
		got, err := r.CatalogueGames(ctx, run, b.n("wimbledon"), CatalogueGamesFilter{})
		if err != nil {
			t.Fatalf("CatalogueGames: %v", err)
		}
		if len(got.Games) != 1 {
			t.Fatalf("games count = %d, want 1", len(got.Games))
		}
		wantSeats := []GameSeat{
			{Name: "Deleted player", Score: 100},
			{Name: "Deleted player", Score: 80},
		}
		if diff := cmp.Diff(wantSeats, got.Games[0].Seats); diff != "" {
			t.Errorf("masked seats (-want +got):\n%s", diff)
		}
	})

	t.Run("upset pairs leave out hidden players", func(t *testing.T) {
		r, pool, run, b := withMonthOfGames(t)
		hideAccount(t, pool, b.n("cy"), "deleted")
		_, _, pairs, err := r.UpsetPairs(context.Background(), run, 3)
		if err != nil {
			t.Fatalf("UpsetPairs: %v", err)
		}
		if got, want := ownLines(b, pairsOf(pairs)), []string{"Trio ann-bob 1800/60 vs 1600/70 0.0 false", "Trio bob-ann 1600/70 vs 1800/60 1.0 false"}; !slices.Equal(got, want) {
			t.Errorf("pairs = %q, want %q (none with cy)", got, want)
		}
	})

	t.Run("movies masks adeleted player of avideos game", func(t *testing.T) {
		pub, owner := moviesFixtureAndOwner(t)
		s4, _, _ := tagMovies(t, owner)
		addAccounts(t, owner, cgeAccount{CGEUser: 900001, Player: "bob", Deleted: true})
		feed, err := pub.Movies(context.Background(), MoviesQuery{Game: s4})
		if err != nil || len(feed.Videos) != 1 || feed.Videos[0].Game == nil {
			t.Fatalf("Movies(game %d): %v", s4, err)
		}
		if want := []string{"cat", "ann", DeletedPlayer}; !slices.Equal(feed.Videos[0].Game.Players, want) {
			t.Errorf("got players %q, want %q", feed.Videos[0].Game.Players, want)
		}
		if _, err := pub.Movies(context.Background(), MoviesQuery{Players: []string{"bob"}}); !errors.Is(err, ErrNoPlayer) {
			t.Errorf("Movies(players bob) error = %v, want ErrNoPlayer for a hidden player", err)
		}
	})

	t.Run("movies masks adeleted player of avideos pulse match", func(t *testing.T) {
		pub, owner := moviesFixtureAndOwner(t)
		a := NewAdminStore(asAdminLogin(t, owner))
		ctx := context.Background()
		code := pulseCode()
		linkPulseMatch(t, owner, "finished", time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC), code, "ann", "bob")
		if err := a.SetVideoTagging(ctx, "alice000030", VideoTagging{Tags: []string{"pulse"}, Code: code, By: "tagger"}, time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC)); err != nil {
			t.Fatalf("SetVideoTagging: %v", err)
		}
		addAccounts(t, owner, cgeAccount{CGEUser: 900003, Player: "bob", Deleted: true})
		feed, err := pub.Movies(ctx, MoviesQuery{Search: "Game 30"})
		if err != nil || len(feed.Videos) != 1 || feed.Videos[0].PulseMatch == nil {
			t.Fatalf("Movies: %v, want the video with its Pulse match", err)
		}
		if want := []string{"ann", DeletedPlayer}; !slices.Equal(feed.Videos[0].PulseMatch.Players, want) {
			t.Errorf("got players %q, want %q", feed.Videos[0].PulseMatch.Players, want)
		}
	})

	t.Run("movies masks ahidden player awaiting video names", func(t *testing.T) {
		pub, owner := moviesFixtureAndOwner(t)
		a := NewAdminStore(asAdminLogin(t, owner))
		ctx := context.Background()
		addPlayers(t, owner, "eve")
		addAccounts(t, owner, cgeAccount{CGEUser: 900002, Player: "eve", Banned: true})
		if err := a.SetVideoTagging(ctx, "alice000030", VideoTagging{Players: []string{"ann", "EVE"}, By: "tagger"}, time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC)); err != nil {
			t.Fatalf("SetVideoTagging: %v", err)
		}
		feed, err := pub.Movies(ctx, MoviesQuery{Search: "Game 30"})
		if err != nil || len(feed.Videos) != 1 {
			t.Fatalf("Movies: %v", err)
		}
		if want := []string{"ann", DeletedPlayer}; !slices.Equal(feed.Videos[0].Players, want) {
			t.Errorf("got players %q, want %q", feed.Videos[0].Players, want)
		}
	})
}
