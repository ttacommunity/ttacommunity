package httpapi

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"ttacommunity/backend/internal/store"
)

// cgeSite is where CGE's tournament pages are.
const cgeSite = "https://account.czechgames.com"

// tournamentSlug is the spec's pattern for a tournament in a path.
var tournamentSlug = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

// GetCatalogue returns every tournament with placed games.
func (s *server) GetCatalogue(ctx context.Context, req GetCatalogueRequestObject) (GetCatalogueResponseObject, error) {
	if req.Run < 1 {
		return GetCatalogue400JSONResponse{badRequestBody("bad parameter: run")}, nil
	}
	view, err := s.ratings.Catalogue(ctx, req.Run)
	if nf, ok := notFound(err); ok {
		return GetCatalogue404JSONResponse{nf}, nil
	}
	if err != nil {
		return nil, err
	}
	body := Catalogue{
		RunId:          req.Run,
		Tournaments:    make([]CatalogueEntry, 0, len(view.Tournaments)),
		Groups:         make([]CatalogueGroup, 0, len(view.Groups)),
		CgeTournaments: make([]CGETournament, 0, len(view.CGE)),
	}
	for _, g := range view.Groups {
		body.Groups = append(body.Groups, CatalogueGroup{Slug: g.Slug, Name: g.Name, Parent: g.Parent, CardShown: g.CardShown, Place: g.Place, Card: tournamentCard(g.Card), Players: g.Players})
	}
	for _, e := range view.Tournaments {
		entry := CatalogueEntry{
			Slug: e.Slug, Name: e.Name, Parent: e.Parent, CardShown: e.CardShown, Place: e.Place, Card: tournamentCard(e.Card), Seasons: e.Seasons, Rankings: append([]string{}, e.Rankings...), Bracket: e.Bracket,
			Games: e.Span.Games, Players: e.Span.Players,
		}
		if e.Span.Games > 0 {
			entry.FirstGame = &openapi_types.Date{Time: e.Span.First}
			entry.LastGame = &openapi_types.Date{Time: e.Span.Last}
		}
		body.Tournaments = append(body.Tournaments, entry)
	}
	for _, c := range view.CGE {
		body.CgeTournaments = append(body.CgeTournaments, CGETournament{
			CgeTournament: c.ID, Name: c.Name, Status: c.Status, Organiser: c.Organiser,
			Started: optionalDate(c.Started), Finished: optionalDate(c.Finished),
			Url: fmt.Sprintf("%s/tournaments/detail/%d", cgeSite, c.ID), Tournament: c.Tournament, Rated: c.Rated,
			State: c.State, CurrentStage: c.CurrentStage, StagesTotal: c.StagesTotal,
		})
	}
	return GetCatalogue200JSONResponse{Body: body, Headers: GetCatalogue200ResponseHeaders{CacheControl: cacheRun}}, nil
}

// GetRecentPodiums returns the latest podiums of the twelve tournaments played last, the eight finished last first.
func (s *server) GetRecentPodiums(ctx context.Context, req GetRecentPodiumsRequestObject) (GetRecentPodiumsResponseObject, error) {
	if req.Run < 1 {
		return GetRecentPodiums400JSONResponse{badRequestBody("bad parameter: run")}, nil
	}
	podiums, err := s.ratings.RecentPodiums(ctx, req.Run, 12, 8)
	if nf, ok := notFound(err); ok {
		return GetRecentPodiums404JSONResponse{nf}, nil
	}
	if err != nil {
		return nil, err
	}
	body := RecentPodiums{RunId: req.Run, Podiums: make([]RecentPodium, 0, len(podiums))}
	for _, p := range podiums {
		out := RecentPodium{
			Slug: p.Slug, Name: p.Name, Season: p.Season, SeasonName: cmp.Or(p.SeasonName, "Season"),
			Finished: openapi_types.Date{Time: p.Finished}, Podium: make([]PodiumPlace, 0, len(p.Podium)),
		}
		for _, place := range p.Podium {
			out.Podium = append(out.Podium, PodiumPlace{
				Place: place.Place, Name: place.Name, Final: place.Final, Finished: openapi_types.Date{Time: place.Finished}, Source: place.Source,
			})
		}
		body.Podiums = append(body.Podiums, out)
	}
	return GetRecentPodiums200JSONResponse{Body: body, Headers: GetRecentPodiums200ResponseHeaders{CacheControl: cacheRun}}, nil
}

// GetCatalogueTournament returns one tournament's seasons, stages and podiums.
func (s *server) GetCatalogueTournament(ctx context.Context, req GetCatalogueTournamentRequestObject) (GetCatalogueTournamentResponseObject, error) {
	switch {
	case req.Run < 1:
		return GetCatalogueTournament400JSONResponse{badRequestBody("bad parameter: run")}, nil
	case !tournamentSlug.MatchString(req.Tournament):
		return GetCatalogueTournament400JSONResponse{badRequestBody("bad parameter: tournament")}, nil
	}
	t, err := s.ratings.CatalogueTournament(ctx, req.Run, req.Tournament)
	if nf, ok := notFound(err); ok {
		return GetCatalogueTournament404JSONResponse{nf}, nil
	}
	if err != nil {
		return nil, err
	}
	body := CatalogueTournament{
		RunId: req.Run, Slug: t.Slug, Name: t.Name, Card: tournamentCard(t.Card), Rated: t.Rated, GameRecords: gameRecords(t.GameRecords), Stories: storyList(t.Stories), Seasons: make([]CatalogueSeason, 0, len(t.Seasons)),
		Ladder: t.Ladder, Bracket: t.Bracket, TopTierWins: make([]LadderWin, 0, len(t.TopTierWins)), Players: append([]string{}, t.Players...),
		SeasonName: cmp.Or(t.SeasonName, "Season"), StageName: cmp.Or(t.StageName, "Stage"),
	}
	if t.Regulations != "" {
		body.Regulations = &t.Regulations
	}
	body.Rules = make([]EditionRules, 0, len(t.Rules))
	for _, e := range t.Rules {
		body.Rules = append(body.Rules, EditionRules{
			CgeTournament: e.CGETournament, Name: e.Name, Description: e.Description,
			Url: fmt.Sprintf("%s/tournaments/detail/%d", cgeSite, e.CGETournament),
		})
	}
	for _, w := range t.TopTierWins {
		body.TopTierWins = append(body.TopTierWins, LadderWin{Name: w.Name, Wins: w.Wins, Source: w.Source})
	}
	for _, season := range t.Seasons {
		out := CatalogueSeason{
			Label: season.Label, Bracket: season.Bracket, Tables: season.Tables, Chips: season.Chips, InChampions: season.InChampions, Games: season.Span.Games, Players: season.Span.Players,
			Stages: make([]CatalogueStage, 0, len(season.Stages)), Podium: make([]PodiumPlace, 0, len(season.Podium)),
			CgePages: make([]string, 0, len(season.CGE)), Progress: cgeProgress(season.Progress),
			CurrentStage: season.CurrentStage, StagesTotal: season.StagesTotal,
		}
		if season.Span.Games > 0 {
			out.FirstGame = &openapi_types.Date{Time: season.Span.First}
			out.LastGame = &openapi_types.Date{Time: season.Span.Last}
		}
		if season.Note != "" {
			out.Note = &season.Note
		}
		if season.Organiser != "" {
			out.Organiser = &season.Organiser
		}
		for _, l := range season.CGE {
			page := fmt.Sprintf("%s/tournaments/detail/%d", cgeSite, l.Tournament)
			if l.Season > 0 {
				page += fmt.Sprintf("/%d", l.Season)
			}
			out.CgePages = append(out.CgePages, page)
		}
		for _, st := range season.Stages {
			stage := CatalogueStage{Label: st.Label, Games: st.Span.Games, Players: st.Span.Players, Progress: cgeProgress(st.Progress)}
			if st.Span.Games > 0 {
				stage.FirstGame = &openapi_types.Date{Time: st.Span.First}
				stage.LastGame = &openapi_types.Date{Time: st.Span.Last}
			}
			if st.Note != "" {
				stage.Note = &st.Note
			}
			out.Stages = append(out.Stages, stage)
		}
		for _, p := range season.Podium {
			out.Podium = append(out.Podium, PodiumPlace{
				Place: p.Place, Name: p.Name, Final: p.Final, Finished: openapi_types.Date{Time: p.Finished}, Source: p.Source,
			})
		}
		body.Seasons = append(body.Seasons, out)
	}
	return GetCatalogueTournament200JSONResponse{
		Body: body, Headers: GetCatalogueTournament200ResponseHeaders{CacheControl: cacheRun},
	}, nil
}

// cgeProgress is p as the API gives it, nil for none.
func cgeProgress(p *store.CGEProgress) *CGEProgress {
	if p == nil {
		return nil
	}
	return &CGEProgress{State: p.State, Prepared: p.Prepared, Running: p.Running, Cancelled: p.Cancelled, Finished: p.Finished}
}

// GetCatalogueStageGroups returns the groups of one stage of a tournament's season, with their progress and players.
func (s *server) GetCatalogueStageGroups(ctx context.Context, req GetCatalogueStageGroupsRequestObject) (GetCatalogueStageGroupsResponseObject, error) {
	stage := ""
	if req.Params.Stage != nil {
		stage = *req.Params.Stage
	}
	switch {
	case req.Run < 1:
		return GetCatalogueStageGroups400JSONResponse{badRequestBody("bad parameter: run")}, nil
	case !tournamentSlug.MatchString(req.Tournament):
		return GetCatalogueStageGroups400JSONResponse{badRequestBody("bad parameter: tournament")}, nil
	case req.Params.Season == "" || len(req.Params.Season) > 64:
		return GetCatalogueStageGroups400JSONResponse{badRequestBody("bad parameter: season")}, nil
	case len(stage) > 64:
		return GetCatalogueStageGroups400JSONResponse{badRequestBody("bad parameter: stage")}, nil
	}
	groups, err := s.ratings.CatalogueStageGroups(ctx, req.Run, req.Tournament, req.Params.Season, stage)
	if nf, ok := notFound(err); ok {
		return GetCatalogueStageGroups404JSONResponse{nf}, nil
	}
	if err != nil {
		return nil, err
	}
	body := StageGroups{RunId: req.Run, Slug: req.Tournament, Season: req.Params.Season, Stage: stage, Groups: make([]StageGroup, 0, len(groups))}
	for _, g := range groups {
		body.Groups = append(body.Groups, StageGroup{Name: g.Name, Progress: cgeProgress(g.Progress), Players: append([]string{}, g.Players...), PlayerCount: g.PlayerCount})
	}
	return GetCatalogueStageGroups200JSONResponse{
		Body: body, Headers: GetCatalogueStageGroups200ResponseHeaders{CacheControl: cacheRun},
	}, nil
}

// GetCatalogueSeasonTables returns a season's groups, of one stage where it has several.
func (s *server) GetCatalogueSeasonTables(ctx context.Context, req GetCatalogueSeasonTablesRequestObject) (GetCatalogueSeasonTablesResponseObject, error) {
	switch {
	case req.Run < 1:
		return GetCatalogueSeasonTables400JSONResponse{badRequestBody("bad parameter: run")}, nil
	case !tournamentSlug.MatchString(req.Tournament):
		return GetCatalogueSeasonTables400JSONResponse{badRequestBody("bad parameter: tournament")}, nil
	case req.Params.Season == "" || len(req.Params.Season) > 64:
		return GetCatalogueSeasonTables400JSONResponse{badRequestBody("bad parameter: season")}, nil
	case req.Params.Stage != nil && len(*req.Params.Stage) > 64:
		return GetCatalogueSeasonTables400JSONResponse{badRequestBody("bad parameter: stage")}, nil
	}
	got, err := s.ratings.SeasonTables(ctx, req.Run, req.Tournament, req.Params.Season, req.Params.Stage)
	if nf, ok := notFound(err); ok {
		return GetCatalogueSeasonTables404JSONResponse{nf}, nil
	}
	if err != nil {
		return nil, err
	}
	body := SeasonTables{RunId: req.Run, Slug: req.Tournament, Season: req.Params.Season, Stages: append([]string{}, got.Stages...), Stage: got.Stage, RankedBy: SeasonTablesRankedByPoints, Groups: make([]GroupTable, 0, len(got.Groups)), Teams: teamTables(got.Teams), GameGroups: gameGroups(got.Games)}
	if got.ByMatches {
		body.RankedBy = SeasonTablesRankedByMatches
	}
	if got.Places > 0 {
		body.Places = &got.Places
	}
	for _, g := range got.Groups {
		table := GroupTable{Name: g.Name, Division: g.Division, TopDivision: g.Top, Tiebreaker: g.Tiebreaker, Finished: g.Finished, Players: make([]TableRow, 0, len(g.Rows))}
		for _, r := range g.Rows {
			row := TableRow{Name: r.Name, Place: r.Place, Points: r.Points, Games: r.Games, Placings: r.Placings[:], TableSize: r.TableSize}
			if medal, ok := medals[r.Medal]; ok {
				m := TableRowMedal(medal)
				row.Medal = &m
			}
			if r.Standing != "" {
				standing := TableRowStanding(r.Standing)
				row.Standing = &standing
			}
			table.Players = append(table.Players, row)
		}
		body.Groups = append(body.Groups, table)
	}
	return GetCatalogueSeasonTables200JSONResponse{
		Body: body, Headers: GetCatalogueSeasonTables200ResponseHeaders{CacheControl: cacheRun},
	}, nil
}

// teamTables returns a season's team tables as the API gives them.
func teamTables(tables []store.TeamTable) []TeamTable {
	got := make([]TeamTable, len(tables))
	for i, t := range tables {
		got[i] = TeamTable{Name: t.Name, Division: t.Division, TopDivision: t.Top, Finished: t.Finished, Teams: make([]TeamRow, len(t.Rows))}
		for j, r := range t.Rows {
			row := TeamRow{Name: r.Name, Place: r.Place, Points: r.Points, Players: make([]TeamPlayer, len(r.Players))}
			if medal, ok := medals[r.Medal]; ok {
				m := TeamRowMedal(medal)
				row.Medal = &m
			}
			if r.Ruling != "" {
				row.Ruling = &r.Ruling
			}
			for k, p := range r.Players {
				row.Players[k] = TeamPlayer{Name: p.Name, Points: p.Points, Counted: p.Counted}
			}
			got[i].Teams[j] = row
		}
	}
	return got
}

// GetCatalogueGames returns one page of a tournament's games, narrowed as asked.
func (s *server) GetCatalogueGames(ctx context.Context, req GetCatalogueGamesRequestObject) (GetCatalogueGamesResponseObject, error) {
	f := store.CatalogueGamesFilter{Page: 1}
	text := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	f.Season, f.Stage, f.Group, f.Player = text(req.Params.Season), text(req.Params.Stage), text(req.Params.Group), text(req.Params.Player)
	if req.Params.Coded != nil {
		f.Coded = *req.Params.Coded
	}
	if req.Params.State != nil {
		if !req.Params.State.Valid() {
			return GetCatalogueGames400JSONResponse{badRequestBody("bad parameter: state")}, nil
		}
		f.State = string(*req.Params.State)
	}
	if req.Params.Page != nil {
		f.Page = *req.Params.Page
	}
	if req.Params.Game != nil {
		f.Game = *req.Params.Game
	}
	var msg string
	switch {
	case req.Run < 1:
		msg = "bad parameter: run"
	case !tournamentSlug.MatchString(req.Tournament):
		msg = "bad parameter: tournament"
	case req.Params.Game != nil && f.Game < 1:
		msg = "bad parameter: game"
	case len(f.Season) > 64:
		msg = "bad parameter: season"
	case len(f.Stage) > 64:
		msg = "bad parameter: stage"
	case len(f.Group) > 64:
		msg = "bad parameter: group"
	case len(f.Player) > 64:
		msg = "bad parameter: player"
	case f.Page < 1:
		msg = "bad parameter: page"
	}
	if msg != "" {
		return GetCatalogueGames400JSONResponse{badRequestBody(msg)}, nil
	}
	got, err := s.ratings.CatalogueGames(ctx, req.Run, req.Tournament, f)
	if nf, ok := notFound(err); ok {
		return GetCatalogueGames404JSONResponse{nf}, nil
	}
	if err != nil {
		return nil, err
	}
	body := CatalogueGames{
		RunId: req.Run, Slug: req.Tournament, Page: got.Page, Pages: got.Pages, Total: got.Total, Coded: got.Coded,
		Groups: append([]string{}, got.Groups...), Games: make([]CatalogueGame, 0, len(got.Games)),
	}
	for _, g := range got.Games {
		out := CatalogueGame{
			MatchId: g.ID, Date: openapi_types.Date{Time: g.Date}, Season: g.Season, Stage: g.Stage, Group: g.Group,
			State: GameState(g.State), Seats: make([]GameSeat, 0, len(g.Seats)), Rated: g.Rated,
			Videos: g.Videos,
		}
		if g.Game > 0 {
			out.Game = &g.Game
		}
		if g.CGEName != "" {
			out.CgeName = &g.CGEName
		}
		if g.Ruling != nil {
			out.Ruling = &GameRuling{Reason: g.Ruling.Reason, Points: g.Ruling.Points}
		}
		if g.Code != "" {
			out.ReplayCode = &g.Code
		}
		for _, seat := range g.Seats {
			gs := GameSeat{Name: seat.Name, Score: seat.Score}
			if seat.Outcome != "" {
				o := GameOutcome(seat.Outcome)
				gs.Outcome = &o
			}
			out.Seats = append(out.Seats, gs)
		}
		body.Games = append(body.Games, out)
	}
	return GetCatalogueGames200JSONResponse{
		Body: body, Headers: GetCatalogueGames200ResponseHeaders{CacheControl: cacheRun},
	}, nil
}

// GetSeasonBracket serves a season of a tournament shown as a bracket.
func (s *server) GetSeasonBracket(ctx context.Context, req GetSeasonBracketRequestObject) (GetSeasonBracketResponseObject, error) {
	var msg string
	switch {
	case req.Run < 1:
		msg = "bad parameter: run"
	case !tournamentSlug.MatchString(req.Tournament):
		msg = "bad parameter: tournament"
	case req.Params.Season == "" || len(req.Params.Season) > 64:
		msg = "bad parameter: season"
	}
	if msg != "" {
		return GetSeasonBracket400JSONResponse{badRequestBody(msg)}, nil
	}
	got, err := s.ratings.SeasonBracket(ctx, req.Run, req.Tournament, req.Params.Season)
	if nf, ok := notFound(err); ok {
		return GetSeasonBracket404JSONResponse{nf}, nil
	}
	if err != nil {
		return nil, err
	}
	body := SeasonBracket{RunId: req.Run, Slug: req.Tournament, Season: got.Season, Rounds: make([]BracketRound, len(got.Rounds))}
	for i, r := range got.Rounds {
		round := BracketRound{Stage: r.Stage, Qualifiers: r.Qualifiers, Groups: make([]BracketGroup, len(r.Groups))}
		for j, g := range r.Groups {
			round.Groups[j] = bracketGroup(g)
		}
		body.Rounds[i] = round
	}
	if got.Stepladder {
		body.Stepladder = new(true)
	}
	if got.ThirdPlace != nil {
		body.ThirdPlace = new(bracketGroup(*got.ThirdPlace))
	}
	cache := cacheRun
	if got.Live {
		cache = cacheCurrent
	}
	return GetSeasonBracket200JSONResponse{Body: body, Headers: GetSeasonBracket200ResponseHeaders{CacheControl: cache}}, nil
}

// bracketGroup is a bracket's group as the API sends it.
func bracketGroup(g store.BracketGroup) BracketGroup {
	group := BracketGroup{Name: g.Name, Number: g.Number, State: GameState(g.State), Seats: make([]BracketSeat, len(g.Seats))}
	for k, seat := range g.Seats {
		ds := BracketSeat{Entrant: seat.Entrant, Name: seat.Name, Place: seat.Place, Points: seat.Points, Next: seat.Next}
		if seat.Seed > 0 {
			ds.Seed = new(seat.Seed)
		}
		if seat.Outcome != "" {
			o := GameOutcome(seat.Outcome)
			ds.Outcome = &o
		}
		group.Seats[k] = ds
	}
	return group
}

// optionalDate returns t as an API date, or nil for none.
func optionalDate(t *time.Time) *openapi_types.Date {
	if t == nil {
		return nil
	}
	return &openapi_types.Date{Time: *t}
}

// gameGroups returns groups without a table as the API gives them.
func gameGroups(groups []store.GameGroup) []GameGroup {
	got := make([]GameGroup, len(groups))
	for i, g := range groups {
		out := GameGroup{Name: g.Name, Status: GameGroupStatus(g.Status), Match: g.Match, Players: make([]GameGroupPlayer, len(g.Players)), Games: make([]GroupGame, len(g.Games))}
		for j, p := range g.Players {
			out.Players[j].Name = p.Name
			if g.Match {
				out.Players[j].Won = &g.Players[j].Won
			}
		}
		for j, x := range g.Games {
			game := GroupGame{Number: x.Number, State: GameState(x.State), Seats: make([]GroupSeat, len(x.Seats))}
			for k, s := range x.Seats {
				game.Seats[k] = GroupSeat{Name: s.Name, Place: s.Place, Score: s.Score}
				if s.Outcome != "" {
					outcome := GameOutcome(s.Outcome)
					game.Seats[k].Outcome = &outcome
				}
			}
			out.Games[j] = game
		}
		got[i] = out
	}
	return got
}
