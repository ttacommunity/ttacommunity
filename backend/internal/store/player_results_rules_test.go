package store

import (
	"slices"
	"testing"
)

// played returns what the player played in a group of an edition of a shown cup, changed by with.
func played(season, stage, last string, with func(*playedGroup)) playedGroup {
	g := playedGroup{
		slug: "cup", name: "Cup", kind: "cup", shown: true, seasonID: 1, season: season, stageID: 1, stage: stage,
		games: 1, over: true, last: day(last), seasonLast: day(last), stageLast: day(last),
	}
	if with != nil {
		with(&g)
	}
	return g
}

func TestAPlayersResultIsOneAnEdition(t *testing.T) {
	inStage := func(id int64, number int) func(*playedGroup) {
		return func(g *playedGroup) { g.stageID, g.stageNumber = id, number }
	}
	ladder := func(id int64) func(*playedGroup) {
		return func(g *playedGroup) { g.kind, g.stageID = "ladder", id }
	}
	for _, tt := range []struct {
		name     string
		groups   []playedGroup
		editions map[string][]stageEdition
		want     []string
	}{
		{"a cup's stages are one result, at the last one reached",
			[]playedGroup{played("2024", "Round 1", "2024-01-05", inStage(1, 1)), played("2024", "Round 2", "2024-02-05", inStage(2, 2))},
			nil, []string{"2024 Round 2"}},
		{"stages that end on one day give the later stage",
			[]playedGroup{played("2024", "Final", "2024-02-05", inStage(2, 2)), played("2024", "Semifinal", "2024-02-05", inStage(1, 1))},
			nil, []string{"2024 Final"}},
		{"each round of a ladder is a result",
			[]playedGroup{played("2017–", "Round 1", "2024-01-05", ladder(1)), played("2017–", "Round 2", "2024-02-05", ladder(2))},
			nil, []string{"Round 2 ", "Round 1 "}},
		{"a ladder whose seasons are its rounds is named by its season",
			[]playedGroup{played("18", "", "2024-01-05", ladder(1))},
			nil, []string{"18 "}},
		{"a season run in editions is split where each edition finished, the stages counted from its first",
			[]playedGroup{played("1", "Stage 2", "2024-01-20", inStage(2, 2)), played("1", "Stage 3", "2024-02-05", inStage(3, 3)), played("1", "Stage 5", "2024-03-05", inStage(5, 5))},
			map[string][]stageEdition{"cup": {{number: 1, finished: day("2024-01-31"), lastStage: 2}, {number: 2, finished: day("2024-02-28"), lastStage: 4}}},
			[]string{"3 Stage 1", "2 Stage 1", "1 Stage 2"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, r := range playerResults("Ann", tt.groups, nil, nil, tt.editions, nil) {
				got = append(got, r.Edition+" "+r.Stage)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("results = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAPlayersResultAddsUpTheirGames(t *testing.T) {
	groups := []playedGroup{
		played("2024", "Round 1", "2024-01-05", func(g *playedGroup) {
			g.games, g.Placings, g.TableSize, g.Opponents, g.Beaten = 3, [4]int{1, 0, 0, 2}, 3, 6, 2.5
		}),
		played("2024", "Round 2", "2024-02-05", func(g *playedGroup) {
			g.games, g.Placings, g.TableSize, g.Opponents, g.Beaten, g.stageID = 4, [4]int{0, 2, 1, 1}, 4, 12, 5, 2
		}),
	}
	got := playerResults("Ann", groups, nil, nil, nil, nil)
	if len(got) != 1 {
		t.Fatalf("results = %+v, want one", got)
	}
	if r := got[0]; r.Games != 7 || r.Placings != [4]int{1, 2, 1, 3} || r.TableSize != 4 || r.Opponents != 18 || r.Beaten != 7.5 {
		t.Errorf("result = %+v, want 7 games placed [1 2 1 3] at up to 4 players, 7.5 of 18 opponents beaten", r)
	}
}

func TestAPlayersMedalAndRankComeWithAFinishedShownTournament(t *testing.T) {
	seasons := map[string]*CatalogueTournament{"cup": {Seasons: []CatalogueSeason{{Label: "2024", Podium: []PodiumPlace{{Place: 1, Name: "Bob"}, {Place: 2, Name: "Ann"}}}}}}
	ranks := []periodRank{{day("2023-12-31"), 9}, {day("2024-01-31"), 5}, {day("2024-02-29"), 3}}
	for _, tt := range []struct {
		name  string
		with  func(*playedGroup)
		medal int
		rank  *int
	}{
		{"the medal, and the rank from the last ratings by the finish", nil, 2, ptr(5)},
		{"the finish is the edition's last game, not the player's", func(g *playedGroup) { g.seasonLast = day("2024-02-29") }, 2, ptr(3)},
		{"no rank before the player's first", func(g *playedGroup) { g.seasonLast = day("2023-06-01") }, 2, nil},
		{"none while it runs", func(g *playedGroup) { g.over = false }, 0, nil},
		{"none for a hidden tournament", func(g *playedGroup) { g.shown = false }, 0, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := playerResults("Ann", []playedGroup{played("2024", "Final", "2024-02-05", tt.with)}, nil, seasons, nil, ranks)
			if len(got) != 1 || got[0].Medal != tt.medal || !samePtr(got[0].Rank, tt.rank) {
				t.Errorf("results = %+v, want one with medal %d and rank %v", got, tt.medal, orNone(tt.rank))
			}
		})
	}
}

func TestAPlayersResultHasABracketWhereItsSeasonDoes(t *testing.T) {
	seasons := map[string]*CatalogueTournament{"cup": {Seasons: []CatalogueSeason{{Label: "2024", Bracket: true}, {Label: "2025"}}}}
	for _, tt := range []struct {
		name, season string
		seasons      map[string]*CatalogueTournament
		want         bool
	}{
		{"a season shown as a bracket", "2024", seasons, true},
		{"a season without one", "2025", seasons, false},
		{"a tournament the site does not show", "2024", nil, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := playerResults("Ann", []playedGroup{played(tt.season, "Final", "2024-02-05", nil)}, nil, tt.seasons, nil, nil)
			if len(got) != 1 || got[0].Bracket != tt.want {
				t.Errorf("results = %+v, want one with bracket %v", got, tt.want)
			}
		})
	}
}

func TestAPlayersEditionMedalIsThatEditions(t *testing.T) {
	editions := map[string][]stageEdition{"cup": {
		{number: 1, finished: day("2024-01-31"), lastStage: 1}, {number: 2, finished: day("2024-02-28"), lastStage: 2, medal: 1},
	}}
	groups := []playedGroup{
		played("1", "Stage 1", "2024-01-20", func(g *playedGroup) { g.stageNumber = 1 }),
		played("1", "Stage 2", "2024-02-20", func(g *playedGroup) { g.stageID, g.stageNumber = 2, 2 }),
	}
	got := playerResults("Ann", groups, nil, nil, editions, nil)
	if len(got) != 2 || got[0].Medal != 1 || got[1].Medal != 0 {
		t.Errorf("results = %+v, want gold in edition 2 and nothing in edition 1", got)
	}
	if len(got) == 2 && (got[0].Finished == nil || !got[0].Finished.Equal(day("2024-02-28"))) {
		t.Errorf("edition 2 finished %v, want 2024-02-28", got[0].Finished)
	}
}

func TestAPlayersPlaceIsTheirMainGroups(t *testing.T) {
	standings := []playerStanding{
		{slug: "cup", season: "10", group: "Baron 1", division: "Baron", place: 5, field: 8, played: 7, finished: true},
		{slug: "cup", season: "10", group: "Best Baron", division: "Baron", place: 1, field: 3, played: 1, finished: true},
	}
	for _, tt := range []struct {
		name, season string
		place        *int
	}{
		{"the group they played most in, not a tiebreak's", "10", ptr(5)},
		{"by the number a season's label starts with", "10 (2024)", ptr(5)},
		{"none in a season without standings", "11", nil},
		{"none in a play-off of the season's number", "10 Play Off", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := playerResults("Ann", []playedGroup{played(tt.season, "", "2024-02-05", nil)}, standings, nil, nil, nil)
			if len(got) != 1 || !samePtr(got[0].Place, tt.place) {
				t.Errorf("results = %+v, want one placed %v", got, orNone(tt.place))
			}
		})
	}
}

func TestATopDivisionsResultIsOverOnceItsPodiumIsDecided(t *testing.T) {
	for _, tt := range []struct {
		name               string
		top, decided, over bool
		finished           string
	}{
		{name: "the top division, its podium decided while CGE runs the season", top: true, decided: true, finished: "2024-01-31"},
		{name: "the top division, its podium not decided", top: true},
		{name: "a lower division while CGE runs the season", decided: true},
		{name: "a lower division of a season CGE has finished", decided: true, over: true, finished: "2024-01-31"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			group := played("10", "", "2024-01-31", func(g *playedGroup) { g.over = tt.over })
			standing := playerStanding{slug: "cup", season: "10", top: tt.top, place: 1, field: 8, played: 7, finished: tt.decided}
			finished := ""
			if got := playerResults("Ann", []playedGroup{group}, []playerStanding{standing}, nil, nil, nil)[0]; got.Finished != nil {
				finished = got.Finished.Format("2006-01-02")
			}
			if finished != tt.finished {
				t.Errorf("finished = %q, want %q", finished, tt.finished)
			}
		})
	}
}

func TestResultsRunningComeFirstThenTheLatestFinished(t *testing.T) {
	season := func(id int64, over bool) func(*playedGroup) {
		return func(g *playedGroup) { g.seasonID, g.over = id, over }
	}
	got := playerResults("Ann", []playedGroup{
		played("2022", "", "2022-05-01", season(1, true)), played("2024", "", "2024-05-01", season(2, true)), played("2023", "", "2023-05-01", season(3, false)),
	}, nil, nil, nil, nil)
	var order []string
	for _, r := range got {
		order = append(order, r.Edition)
	}
	if want := []string{"2023", "2024", "2022"}; !slices.Equal(order, want) {
		t.Fatalf("results in order %v, want %v: the running one, then the latest finished", order, want)
	}
	if got[0].Finished != nil || got[1].Finished == nil {
		t.Errorf("finished %v and %v, want none for the running edition and a day for the other", got[0].Finished, got[1].Finished)
	}
}

func TestALaddersRungsCountFromTheTopOfTheirRound(t *testing.T) {
	for _, tt := range []struct {
		name, slug string
		rungs      []string
		group      string
		want       *int
	}{
		{"the lowest number is the top", "transcontinental_ladder", []string{"Rung 10", "Rung 2", "Rung 1"}, "Rung 10", ptr(3)},
		{"the highest number is the top", "sodium_ladder", []string{"49-Indium", "Sodium Ladder 50-Tin", "51 Rung - G1"}, "49-Indium", ptr(3)},
		{"the groups of a rung are level", "mercurial_ladder", []string{"17T / Gr 1", "17T / Gr 2", "18T / Gr 1", "16T / Gr 1"}, "16T / Gr 1", ptr(3)},
		{"a rung below nought is lower still", "mercurial_ladder", []string{"1-Hydrogen 1", "0 Tier 1", "-1-Tier 2", "Tier -2"}, "Tier -2", ptr(4)},
		{"a named rung is above the numbers", "mercurial_ladder", []string{"15T - Gr 1", "Silver 2", "Gold 1", "Premium"}, "15T - Gr 1", ptr(4)},
		{"an element is its number, not the named rung", "sodium_ladder", []string{"48-Cadmium", "Sodium Ladder 47-Silver 2", "46-Palladium"}, "Sodium Ladder 47-Silver 2", ptr(2)},
		{"but for Fun, which is below them", "mercurial_ladder", []string{"Fun", "1T - Gr 1"}, "Fun", ptr(2)},
		{"a group with no rung in its name has no level", "transcontinental_ladder", []string{"", "Rung 1"}, "", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := rungLevel(tt.slug, tt.rungs, tt.group); !samePtr(got, tt.want) {
				t.Errorf("rungLevel(%q in %q) = %v, want %v", tt.group, tt.rungs, orNone(got), orNone(tt.want))
			}
		})
	}
}
