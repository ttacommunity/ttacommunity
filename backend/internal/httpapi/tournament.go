package httpapi

import (
	"context"
	"strings"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"ttacommunity/backend/internal/store"
)

// GetTournamentSeries returns what a series' Hall of Fame page shows.
func (s *server) GetTournamentSeries(ctx context.Context, req GetTournamentSeriesRequestObject) (GetTournamentSeriesResponseObject, error) {
	switch {
	case req.Run < 1:
		return GetTournamentSeries400JSONResponse{badRequestBody("bad parameter: run")}, nil
	case !req.Series.Valid():
		return GetTournamentSeries400JSONResponse{badRequestBody("unknown series")}, nil
	}
	t, err := s.ratings.TournamentSeries(ctx, req.Run, string(req.Series))
	if nf, ok := notFound(err); ok {
		return GetTournamentSeries404JSONResponse{nf}, nil
	}
	if err != nil {
		return nil, err
	}

	body := TournamentSeries{
		RunId: req.Run, Series: req.Series, Name: t.Name, Card: tournamentCard(t.Card), FirstGame: dateOf(t.FirstGame),
		Stories: storyList(t.Stories), Members: make([]SeriesMember, 0, len(t.Members)), Games: t.Games, Seasons: t.Seasons,
		SeasonRecords: make([]SeasonRecord, 0, len(t.SeasonRecords)),
	}
	for _, m := range t.Members {
		body.Members = append(body.Members, SeriesMember{Slug: m.Slug, Name: m.Name})
	}
	body.Board = trophyRows(t.Board)
	for _, r := range t.SeasonRecords {
		body.SeasonRecords = append(body.SeasonRecords, SeasonRecord{
			Name: r.Name, WorldChampion: r.WorldChampion, Points: r.Points, Games: r.Games, Placings: r.Placings,
			Season: r.Season, Division: r.Division, LastPlayed: openapi_types.Date{Time: r.LastPlayed},
		})
	}
	body.GameRecords = gameRecords(t.GameRecords)
	return GetTournamentSeries200JSONResponse{
		Body: body, Headers: GetTournamentSeries200ResponseHeaders{CacheControl: cacheRun},
	}, nil
}

func trophyRows(board []store.TrophyRow) []TrophyRow {
	out := make([]TrophyRow, 0, len(board))
	for _, b := range board {
		row := TrophyRow{
			Name: b.Name, WorldChampion: b.WorldChampion, Gold: b.Gold, Silver: b.Silver, Bronze: b.Bronze,
			Details: b.Details, Games: b.Games, Wins: b.Wins, WinRate: b.WinRate,
		}
		if b.Title != nil {
			title := TrophyRowTitle(*b.Title)
			row.Title = &title
		}
		out = append(out, row)
	}
	return out
}

// GetHallOfFame returns what the Hall of Fame overview shows.
func (s *server) GetHallOfFame(ctx context.Context, req GetHallOfFameRequestObject) (GetHallOfFameResponseObject, error) {
	if req.Run < 1 {
		return GetHallOfFame400JSONResponse{badRequestBody("bad parameter: run")}, nil
	}
	h, err := s.ratings.HallOfFame(ctx, req.Run)
	if nf, ok := notFound(err); ok {
		return GetHallOfFame404JSONResponse{nf}, nil
	}
	if err != nil {
		return nil, err
	}
	body := HallOfFame{
		RunId: req.Run, Series: make([]SeriesCount, 0, len(h.Series)), Legends: make([]Legend, 0, len(h.Legends)),
		GrandSlams: trophyRows(h.GrandSlams), Ladders: trophyRows(h.Ladders), Circuits: make([]Circuit, 0, len(h.Circuits)),
	}
	for _, c := range h.Circuits {
		body.Circuits = append(body.Circuits, Circuit{Series: Series(c.Slug), Name: c.Name, Card: tournamentCard(c.Card), FirstGame: dateOf(c.FirstGame)})
	}
	for _, c := range h.Series {
		body.Series = append(body.Series, SeriesCount{Series: Series(c.Series), Games: c.Games, Seasons: c.Seasons})
	}
	body.Tournaments = hallTournaments(h.Tournaments)
	for _, l := range h.Legends {
		body.Legends = append(body.Legends, Legend{
			Name: l.Name, WorldChampion: l.WorldChampion, WorldTitles: l.WorldTitles,
			InternationalTitles: l.InternationalTitles, IntermezzoTitles: l.IntermezzoTitles,
			RoyalLeagueTitles: l.RoyalLeagueTitles, Gold: l.Gold, Silver: l.Silver, Bronze: l.Bronze,
		})
	}
	return GetHallOfFame200JSONResponse{Body: body, Headers: GetHallOfFame200ResponseHeaders{CacheControl: cacheRun}}, nil
}

// GetPlayerAchievements returns what a player's achievements page shows.
func (s *server) GetPlayerAchievements(ctx context.Context, req GetPlayerAchievementsRequestObject) (GetPlayerAchievementsResponseObject, error) {
	if msg := playerRefusal(req.Run, req.Name, 0); msg != "" {
		return GetPlayerAchievements400JSONResponse{badRequestBody(msg)}, nil
	}
	name, summary, records, err := s.ratings.PlayerAchievements(ctx, req.Run, req.Name)
	if nf, ok := notFound(err); ok {
		return GetPlayerAchievements404JSONResponse{nf}, nil
	}
	if err != nil {
		return nil, err
	}

	body := PlayerAchievements{RunId: req.Run, Name: name, Records: make([]TournamentRecord, 0, len(records))}
	if summary != nil {
		body.Summary = &AchievementSummary{
			WorldTitles: summary.WorldTitles, InternationalTitles: summary.InternationalTitles,
			IntermezzoTitles: summary.IntermezzoTitles, RoyalLeagueTitles: summary.RoyalLeagueTitles,
			Gold: summary.Gold, Silver: summary.Silver, Bronze: summary.Bronze, Accolades: summary.Accolades,
		}
	}
	for _, r := range records {
		rec := TournamentRecord{
			Tournament: r.Tournament, Season: r.Season, Division: r.Division, Placement: r.Placement,
			Points: r.Points, Details: r.Details, FinishDate: r.FinishDate, Career: r.Career,
		}
		if r.Medal != nil {
			medal := TournamentRecordMedal(*r.Medal)
			rec.Medal = &medal
		}
		body.Records = append(body.Records, rec)
	}
	return GetPlayerAchievements200JSONResponse{
		Body: body, Headers: GetPlayerAchievements200ResponseHeaders{CacheControl: cacheRun},
	}, nil
}

// GetPlayerResults returns a player's result in each edition of a tournament they played in.
func (s *server) GetPlayerResults(ctx context.Context, req GetPlayerResultsRequestObject) (GetPlayerResultsResponseObject, error) {
	if msg := playerRefusal(req.Run, req.Name, 0); msg != "" {
		return GetPlayerResults400JSONResponse{badRequestBody(msg)}, nil
	}
	name, results, err := s.ratings.PlayerResults(ctx, req.Run, req.Name)
	if nf, ok := notFound(err); ok {
		return GetPlayerResults404JSONResponse{nf}, nil
	}
	if err != nil {
		return nil, err
	}
	body := PlayerResults{RunId: req.Run, Name: name, Results: make([]PlayerResult, 0, len(results))}
	for _, r := range results {
		x := PlayerResult{
			Slug: r.Slug, Tournament: r.Tournament, Kind: PlayerResultKind(r.Kind), Shown: r.Shown, Bracket: r.Bracket,
			Edition: r.Edition, Season: r.Season, SeasonName: r.SeasonName, StageName: r.StageName,
			Stage: r.Stage, StageNumber: r.StageNumber, Group: r.Group,
			Division: r.Division, Level: r.Level, TopDivision: r.TopDivision, Place: r.Place, Field: r.Field,
			Games: r.Games, Placings: r.Placings[:], TableSize: r.TableSize, Opponents: r.Opponents, Beaten: r.Beaten, LastPlayed: openapi_types.Date{Time: r.LastPlayed}, Rank: r.Rank,
		}
		if r.Finished != nil {
			x.Finished = &openapi_types.Date{Time: *r.Finished}
		}
		if medal, ok := medals[r.Medal]; ok {
			x.Medal = &medal
		}
		body.Results = append(body.Results, x)
	}
	return GetPlayerResults200JSONResponse{Body: body, Headers: GetPlayerResults200ResponseHeaders{CacheControl: cacheRun}}, nil
}

// medals names a podium's places.
var medals = map[int]PlayerResultMedal{1: PlayerResultMedalGold, 2: PlayerResultMedalSilver, 3: PlayerResultMedalBronze}

// GetCommunityLeaderboard returns an edition of the community leaderboard.
func (s *server) GetCommunityLeaderboard(ctx context.Context, req GetCommunityLeaderboardRequestObject) (GetCommunityLeaderboardResponseObject, error) {
	editionSlug := strings.TrimSpace(req.Edition)
	switch {
	case req.Run < 1:
		return GetCommunityLeaderboard400JSONResponse{badRequestBody("bad parameter: run")}, nil
	case editionSlug == "":
		return GetCommunityLeaderboard400JSONResponse{badRequestBody("unknown edition")}, nil
	}
	layout, err := s.ratings.CommunityLeaderboardLayout(ctx, req.Run, editionSlug)
	if nf, ok := notFound(err); ok {
		return GetCommunityLeaderboard404JSONResponse{nf}, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := s.ratings.CommunityLeaderboard(ctx, req.Run, editionSlug)
	if nf, ok := notFound(err); ok {
		return GetCommunityLeaderboard404JSONResponse{nf}, nil
	}
	if err != nil {
		return nil, err
	}

	body := CommunityLeaderboard{
		RunId:          req.Run,
		Edition:        req.Edition,
		CountingEvents: layout.CountingEvents,
		Info: CommunityEditionInfo{
			Id:             layout.Info.ID,
			Name:           layout.Info.Name,
			Title:          layout.Info.Title,
			Short:          layout.Info.Short,
			Badge:          layout.Info.Badge,
			Year:           layout.Info.Year,
			Wc:             layout.Info.WC,
			WcDesc:         layout.Info.WCDesc,
			Maintainer:     layout.Info.Maintainer,
			MaintainerNote: layout.Info.MaintainerNote,
		},
		Categories: make([]CommunityCategory, 0, len(layout.Categories)),
		Summary:    make([]CommunitySummaryGroup, 0, len(layout.Summary)),
		Rows:       make([]CommunityRow, 0, len(rows)),
	}

	for _, c := range layout.Categories {
		cols := make([]CommunityEventColumn, 0, len(c.Columns))
		for _, col := range c.Columns {
			var desc *string
			if col.Desc != "" {
				desc = &col.Desc
			}
			cols = append(cols, CommunityEventColumn{
				Id:     col.ID,
				Name:   col.Name,
				Short:  col.Short,
				MaxPts: col.MaxPts,
				Desc:   desc,
			})
		}
		body.Categories = append(body.Categories, CommunityCategory{
			Category:   c.Category,
			BadgeClass: c.BadgeClass,
			Columns:    cols,
		})
	}

	for _, sm := range layout.Summary {
		body.Summary = append(body.Summary, CommunitySummaryGroup{
			Id:         sm.ID,
			Name:       sm.Name,
			Short:      sm.Short,
			Cols:       append([]string{}, sm.Cols...),
			MaxPts:     sm.MaxPts,
			BadgeClass: sm.BadgeClass,
			Desc:       sm.Desc,
		})
	}

	for _, r := range rows {
		row := CommunityRow{Rank: r.Rank, Name: r.Name, Country: r.Country, Points: r.Points, Events: r.Events, Scores: r.Scores}
		if row.Scores == nil {
			row.Scores = map[string]float64{}
		}
		if r.Title != nil {
			title := TitleCode(*r.Title)
			row.Title = &title
		}
		body.Rows = append(body.Rows, row)
	}
	return GetCommunityLeaderboard200JSONResponse{
		Body: body, Headers: GetCommunityLeaderboard200ResponseHeaders{CacheControl: cacheRun},
	}, nil
}

// GetCommunityEditions returns all visible community leaderboard editions for the site.
func (s *server) GetCommunityEditions(ctx context.Context, _ GetCommunityEditionsRequestObject) (GetCommunityEditionsResponseObject, error) {
	editions, err := s.ratings.CommunityEditions(ctx)
	if err != nil {
		return nil, err
	}
	body := make([]CommunityEditionItem, 0, len(editions))
	for _, e := range editions {
		body = append(body, communityEditionItem(e))
	}
	return GetCommunityEditions200JSONResponse{
		Body:    body,
		Headers: GetCommunityEditions200ResponseHeaders{CacheControl: cacheCurrent},
	}, nil
}

// communityEditionItem is a community edition as the site and admin list it.
func communityEditionItem(e store.CommunityEdition) CommunityEditionItem {
	return CommunityEditionItem{
		Slug:           e.Slug,
		Name:           e.Name,
		Title:          e.Title,
		ShortName:      e.ShortName,
		Badge:          e.Badge,
		Maintainer:     e.Maintainer,
		MaintainerNote: e.MaintainerNote,
		Year:           e.Year,
		CountingEvents: e.CountingEvents,
		Visible:        e.Visible,
		SortOrder:      e.SortOrder,
	}
}

// gameRecords turns games' winning records into the API's.
func gameRecords(games []store.GameRecord) []GameRecord {
	out := make([]GameRecord, 0, len(games))
	for _, g := range games {
		opponents := make([]Seat, 0, len(g.Opponents))
		for _, o := range g.Opponents {
			opponents = append(opponents, Seat{Name: o.Name, Score: o.Score})
		}
		out = append(out, GameRecord{
			Name: g.Name, WorldChampion: g.WorldChampion, Score: g.Score, Opponents: opponents,
			Tournament: g.Tournament, Place: gamePlace(g.Place), Date: openapi_types.Date{Time: g.Date},
		})
	}
	return out
}

// gamePlace turns where a game sits into the API's, with its name; a game with no number has a null one.
func gamePlace(p store.GamePlace) GamePlace {
	var number *int
	if p.Number > 0 {
		number = &p.Number
	}
	return GamePlace{Tournament: p.Tournament, TournamentName: p.TournamentName, Season: p.Season, Stage: p.Stage,
		Group: p.Group, Game: number, Name: p.Name()}
}

// hallTournaments turns the Hall of Fame's tournaments into the API's.
func hallTournaments(tournaments []store.HallTournament) []HallTournament {
	out := make([]HallTournament, 0, len(tournaments))
	for _, t := range tournaments {
		item := HallTournament{
			Slug: t.Slug, Name: t.Name, Rated: t.Rated, Teams: t.Teams, Group: t.Group, Card: tournamentCard(t.Card), Seasons: t.Seasons, SeasonName: t.SeasonName,
			Games: t.Span.Games, Players: t.Span.Players,
			Podiums: make([]HallPodium, 0, len(t.Podiums)), MostPodiums: make([]HallMedals, 0, len(t.MostPodiums)),
			Champions: make([]HallChampion, 0, len(t.Champions)), MostWins: make([]HallWins, 0, len(t.MostWins)),
		}
		if t.Span.Games > 0 {
			item.FirstGame = &openapi_types.Date{Time: t.Span.First}
			item.LastGame = &openapi_types.Date{Time: t.Span.Last}
		}
		for _, p := range t.Podiums {
			podium := HallPodium{Season: p.Season, InChampions: p.InChampions, Finished: openapi_types.Date{Time: p.Finished}, Places: make([]HallPlace, 0, len(p.Places))}
			for _, place := range p.Places {
				podium.Places = append(podium.Places, HallPlace{Place: place.Place, Players: append([]string{}, place.Players...), Team: place.Team})
			}
			if p.Tables != nil {
				podium.Tables = &SeasonRef{Tournament: p.Tables.Slug, Season: p.Tables.Season}
			}
			item.Podiums = append(item.Podiums, podium)
		}
		for _, m := range t.MostPodiums {
			item.MostPodiums = append(item.MostPodiums, HallMedals{Players: append([]string{}, m.Players...), Team: m.Team, EarlierTeams: append([]string{}, m.Earlier...),
				Gold: m.Gold, Silver: m.Silver, Bronze: m.Bronze})
		}
		for _, c := range t.Champions {
			item.Champions = append(item.Champions, HallChampion{Season: c.Season, Decided: openapi_types.Date{Time: c.Decided}, Players: append([]string{}, c.Players...)})
		}
		for _, w := range t.MostWins {
			item.MostWins = append(item.MostWins, HallWins{Name: w.Name, Wins: w.Wins})
		}
		out = append(out, item)
	}
	return out
}
