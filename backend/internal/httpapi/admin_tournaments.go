// Admin's tournaments: the list, one tournament, and changes to a tournament or one of its seasons.
package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"ttacommunity/backend/internal/store"
)

// refused are the store's answers to a change it will not make, each a request the admin can correct.
var refused = []error{store.ErrBadScoring, store.ErrBadLevelName, store.ErrBadPlayerCounts, store.ErrBadPointsTables, store.ErrTwoRatedTracks, store.ErrBadKind, store.ErrNoRuleset, store.ErrLeagueRuleset, store.ErrGroupCycle,
	store.ErrBadLeagueRules,
	store.ErrBadGroup, store.ErrNotAGroup, store.ErrBadPenalty, store.ErrBadMissedRoundPoints, store.ErrBadPodium, store.ErrBadCard, store.ErrBadStory,
	store.ErrSeasonHasGames, store.ErrSeasonExists, store.ErrNoPlayer, store.ErrStageExists, store.ErrBadStageLabel, store.ErrMoveChangesRatings}

// refusal returns the status and message for a store error a change can meet: 400 for a refused change, 404 for no
// such tournament or season, or 0 for an error that is not the admin's to correct.
func refusal(err error) (int, string) {
	if errors.Is(err, store.ErrNoTournament) {
		return http.StatusNotFound, "no such tournament or season"
	}
	for _, r := range refused {
		if errors.Is(err, r) {
			return http.StatusBadRequest, r.Error()
		}
	}
	return 0, ""
}

func (s *server) GetAdminTournaments(ctx context.Context, _ GetAdminTournamentsRequestObject) (GetAdminTournamentsResponseObject, error) {
	rows, err := s.admins.TournamentRows(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]AdminTournamentRow, len(rows))
	for i, r := range rows {
		out[i] = AdminTournamentRow{Slug: r.Slug, Name: r.Name, Kind: TournamentKind(r.Kind), Parent: r.Parent, IsGroup: r.IsGroup,
			Description: r.Description, CgeAbout: r.CGEAbout, Visible: r.Visible, Rated: r.Rated, SuperblitzRated: r.SuperBlitzRated, Community: r.Community, Blitz: r.Blitz, Bracket: r.Bracket,
			Games: r.Games, FirstGame: dateOf(r.FirstGame), LastGame: dateOf(r.LastGame)}
	}
	return GetAdminTournaments200JSONResponse{Body: out, Headers: GetAdminTournaments200ResponseHeaders{CacheControl: cacheNone}}, nil
}

func (s *server) GetAdminTournament(ctx context.Context, req GetAdminTournamentRequestObject) (GetAdminTournamentResponseObject, error) {
	t, err := s.admins.Tournament(ctx, req.Tournament)
	if errors.Is(err, store.ErrNoTournament) {
		return GetAdminTournament404JSONResponse{notFound404("no such tournament")}, nil
	}
	if err != nil {
		return nil, err
	}
	seasons := make([]AdminSeason, len(t.Seasons))
	for j, se := range t.Seasons {
		stages := make([]AdminStage, len(se.Stages))
		for k, st := range se.Stages {
			stages[k] = AdminStage{Label: st.Label, OriginalName: st.OriginalName, Note: st.Note, Champion: st.Champion, Number: st.Number, Games: st.Games,
				Finished: st.Finished, Players: st.Players}
		}
		seasons[j] = AdminSeason{Label: se.Label, OriginalName: se.OriginalName, Note: se.Note, HasGames: se.HasGames, Rated: se.Rated,
			InChampions: se.InChampions, InCommunity: se.InCommunity, RunHere: se.RunHere, Organiser: se.Organiser, CgeOrganiser: se.CGEOrganiser,
			SortDate: dateOf(se.SortDate), FirstGame: dateOf(se.FirstGame), RulesetId: se.Ruleset,
			TimeoutPenalty: se.TimeoutPenalty, MissedRoundPoints: se.MissedRoundPoints, Stages: stages,
			Podium: podiumEntries(se.Podium), PodiumNote: se.PodiumNote, SuggestedPodium: podiumEntries(se.Suggested),
			SuggestedFrom: AdminSeasonSuggestedFrom(se.SuggestedFrom), Games: se.Games, Finished: se.Finished, Players: se.Players}
	}
	out := AdminTournament{Slug: t.Slug, Name: t.Name, OriginalName: t.OriginalName, Parent: t.Parent, Description: t.Description,
		IsGroup: t.IsGroup, Games: t.Games, FirstGame: dateOf(t.FirstGame), LastGame: dateOf(t.LastGame), Kind: TournamentKind(t.Kind),
		RulesetId:    t.Ruleset,
		TopDivisions: append([]string{}, t.TopDivisions...), Visible: t.Visible, Rated: t.Rated, SuperblitzRated: t.SuperBlitzRated, Community: t.Community, Blitz: t.Blitz, Bracket: t.Bracket, PointsTables: PointsTables(t.PointsTables), CardShown: t.CardShown, HallPanel: t.HallPanel, SeasonChampions: t.SeasonChampions,
		Points2p: append(PlacePoints{}, t.Points[2]...), Points3p: append(PlacePoints{}, t.Points[3]...),
		Points4p: append(PlacePoints{}, t.Points[4]...), SeasonName: t.SeasonName, StageName: t.StageName, Card: tournamentCard(t.Card),
		Stories: storyList(t.Stories), RatedPlayerCounts: append([]int{}, t.RatedPlayerCounts...), Regulations: t.Regulations,
		CgeRegulations: t.CGERegulations, Seasons: seasons, Divisions: leagueDivisions(t.Divisions), SuperGm: t.SuperGM,
		RecordMinGames: t.RecordMinGames}
	return GetAdminTournament200JSONResponse{Body: out, Headers: GetAdminTournament200ResponseHeaders{CacheControl: cacheNone}}, nil
}

// leagueDivisions returns a league's divisions as the API gives them.
func leagueDivisions(list []store.Division) []LeagueDivision {
	out := make([]LeagueDivision, len(list))
	for i, d := range list {
		out[i] = LeagueDivision{Name: d.Name, Tier: d.Tier}
	}
	return out
}

// tournamentSettings returns the store's settings from a patch, and whether it asks for any of them.
func tournamentSettings(b *TournamentSettings) (store.TournamentSettings, bool) {
	settings := store.TournamentSettings{Visible: b.Visible, Rated: b.Rated, SuperBlitzRated: b.SuperblitzRated, Community: b.Community, Blitz: b.Blitz, Bracket: b.Bracket, CardShown: b.CardShown, HallPanel: b.HallPanel,
		SeasonName: b.SeasonName, StageName: b.StageName, Parent: b.Parent, Description: b.Description, Name: b.Name,
		SuperGM: b.SuperGm, RecordMinGames: b.RecordMinGames, Ruleset: b.RulesetId}
	if b.Divisions != nil {
		settings.Divisions = make([]store.Division, len(*b.Divisions))
		for i, d := range *b.Divisions {
			settings.Divisions[i] = store.Division{Name: d.Name, Tier: d.Tier}
		}
	}
	if b.RatedPlayerCounts != nil {
		settings.RatedPlayerCounts = *b.RatedPlayerCounts
	}
	if b.Kind != nil {
		settings.Kind = string(*b.Kind)
	}
	if b.PointsTables != nil {
		tables := string(*b.PointsTables)
		settings.PointsTables = &tables
	}
	if b.TopDivisions != nil {
		settings.TopDivisions = *b.TopDivisions
	}
	for players, points := range map[int]*PlacePoints{2: b.Points2p, 3: b.Points3p, 4: b.Points4p} {
		if points != nil {
			if settings.Points == nil {
				settings.Points = map[int][]float64{}
			}
			settings.Points[players] = append([]float64{}, *points...)
		}
	}
	asked := b.Visible != nil || b.Rated != nil || b.SuperblitzRated != nil || b.Community != nil || b.Blitz != nil || b.Bracket != nil || b.PointsTables != nil || b.CardShown != nil || b.HallPanel != nil || b.RatedPlayerCounts != nil || b.Kind != nil ||
		b.RulesetId != nil || b.TopDivisions != nil || settings.Points != nil || b.SeasonName != nil || b.StageName != nil ||
		b.Parent != nil || b.Description != nil || b.Name != nil || leagueRules(b)
	return settings, asked
}

// leagueRules reports whether a patch changes a league's rules, which only admins may.
func leagueRules(b *TournamentSettings) bool {
	return b.Divisions != nil || b.SuperGm != nil || b.RecordMinGames != nil
}

func (s *server) PatchAdminTournament(ctx context.Context, req PatchAdminTournamentRequestObject) (PatchAdminTournamentResponseObject, error) {
	a, ok := adminFrom(ctx)
	if !ok {
		return nil, errors.New("admin route reached without the gate")
	}
	b := req.Body
	if b == nil {
		return PatchAdminTournament400JSONResponse{badRequest400("nothing to change")}, nil
	}
	if leagueRules(b) && a.Role != store.RoleAdmin {
		return PatchAdminTournament403JSONResponse{forbidden("only admins change a league's divisions, Super GM and season record games")}, nil
	}
	settings, anySetting := tournamentSettings(b)
	if !anySetting && b.Card == nil && b.Regulations == nil && b.Stories == nil && b.Members == nil {
		return PatchAdminTournament400JSONResponse{badRequest400("nothing to change")}, nil
	}
	if b.Regulations != nil && len(*b.Regulations) > 10000 {
		return PatchAdminTournament400JSONResponse{badRequest400("regulations are at most 10,000 characters")}, nil
	}
	if b.Stories != nil && len(*b.Stories) > 12 {
		return PatchAdminTournament400JSONResponse{badRequest400("at most 12 stories")}, nil
	}
	change := store.TournamentChange{Regulations: b.Regulations, Members: b.Members}
	if anySetting {
		change.Settings = &settings
	}
	if c := b.Card; c != nil {
		change.Card = &store.Card{Icon: c.Icon, Tagline: c.Tagline, Summary: c.Summary, Subtitle: c.Subtitle, Cadence: c.Cadence}
	}
	if b.Stories != nil {
		list := make([]store.Story, len(*b.Stories))
		for i, st := range *b.Stories {
			list[i] = store.Story{Player: st.Player, Badge: st.Badge, Title: st.Title, Text: st.Text}
		}
		change.Stories = &list
	}
	err := s.admins.Change(ctx, func(tx Admins) error {
		if err := tx.ChangeTournament(ctx, req.Tournament, change); err != nil {
			return err
		}
		return tx.Audit(ctx, a.DiscordID, "tournament.settings", req.Tournament, b)
	})
	switch code, msg := refusal(err); code {
	case http.StatusNotFound:
		return PatchAdminTournament404JSONResponse{notFound404(msg)}, nil
	case http.StatusBadRequest:
		return PatchAdminTournament400JSONResponse{badRequest400(msg)}, nil
	}
	if err != nil {
		return nil, err
	}
	return PatchAdminTournament204Response{}, nil
}

// seasonChange returns the store change a season change asks for, or a message when it is not one the API takes.
func seasonChange(season string, b *SeasonChange) (store.SeasonChange, string) {
	switch {
	case len(season) > 64:
		return store.SeasonChange{}, "a season's label is at most 64 characters"
	case b.Podium != nil && b.ClearPodium != nil && *b.ClearPodium:
		return store.SeasonChange{}, "set a podium or clear it, not both"
	case b.SortDate != nil && b.ClearSortDate != nil && *b.ClearSortDate:
		return store.SeasonChange{}, "set a sort date or clear it, not both"
	case b.Podium != nil && (len(b.Podium.Podium) == 0 || len(b.Podium.Podium) > 8 || len(b.Podium.Note) > 500):
		return store.SeasonChange{}, "a podium has one to eight players and a note of at most 500 characters"
	case b.Note != nil && len(*b.Note) > 2000:
		return store.SeasonChange{}, "a note is at most 2,000 characters"
	case b.Organiser != nil && len(strings.TrimSpace(*b.Organiser)) > 100:
		return store.SeasonChange{}, "an organiser's name is at most 100 characters"
	case b.NewSeason != nil && (strings.TrimSpace(*b.NewSeason) == "" || len(strings.TrimSpace(*b.NewSeason)) > 64):
		return store.SeasonChange{}, "a season's label is 1 to 64 characters"
	}
	if b.StageLabels != nil {
		for stage, name := range *b.StageLabels {
			name = strings.TrimSpace(name)
			if _, renamed := (*b.StageLabels)[name]; renamed && name != stage {
				return store.SeasonChange{}, "a stage cannot take the name of another being renamed: rename them one at a time"
			}
			if len(stage) > 64 || name == "" || len(name) > 64 {
				return store.SeasonChange{}, "a stage's name is 1 to 64 characters"
			}
		}
	}
	c := store.SeasonChange{Rated: b.Rated, InChampions: b.InChampions, InCommunity: b.InCommunity, RunHere: b.RunHere,
		TimeoutPenalty: b.TimeoutPenalty, MissedRoundPoints: b.MissedRoundPoints, Note: b.Note, ClearPodium: b.ClearPodium != nil && *b.ClearPodium,
		ClearSortDate: b.ClearSortDate != nil && *b.ClearSortDate, Ruleset: b.RulesetId}
	if b.SortDate != nil {
		c.SortDate = &b.SortDate.Time
	}
	if p := b.Podium; p != nil {
		podium := make([]store.PodiumEntry, len(p.Podium))
		for i, e := range p.Podium {
			if len(e.Name) > 64 {
				return store.SeasonChange{}, "a player's name is at most 64 characters"
			}
			podium[i] = store.PodiumEntry{Place: e.Place, Name: e.Name}
		}
		c.Podium, c.PodiumNote = &podium, strings.TrimSpace(p.Note)
	}
	if b.Organiser != nil {
		o := strings.TrimSpace(*b.Organiser)
		c.Organiser = &o
	}
	if b.StageNotes != nil {
		for stage, note := range *b.StageNotes {
			if stage == "" || len(stage) > 64 || len(note) > 2000 {
				return store.SeasonChange{}, "a stage's label is 1 to 64 characters and its note at most 2,000"
			}
		}
		c.StageNotes = *b.StageNotes
	}
	if b.StageChampions != nil {
		c.StageChampions = map[string]string{}
		for stage, name := range *b.StageChampions {
			if stage == "" || len(stage) > 64 || len(name) > 64 {
				return store.SeasonChange{}, "a stage's label is 1 to 64 characters and a player's name at most 64"
			}
			c.StageChampions[stage] = strings.TrimSpace(name)
		}
	}
	if b.MoveToTournament != nil && strings.TrimSpace(*b.MoveToTournament) != "" {
		m := strings.TrimSpace(*b.MoveToTournament)
		c.MoveToTournament = &m
	}
	if b.NewSeason != nil {
		ns := strings.TrimSpace(*b.NewSeason)
		c.NewSeason = &ns
	}
	if b.StageLabels != nil {
		c.StageLabels = *b.StageLabels
	}
	if c.Podium == nil && !c.ClearPodium && c.Rated == nil && c.InChampions == nil && c.InCommunity == nil && c.RunHere == nil &&
		c.Organiser == nil && c.SortDate == nil && !c.ClearSortDate && c.Ruleset == nil && c.TimeoutPenalty == nil && c.MissedRoundPoints == nil && c.Note == nil && len(c.StageNotes) == 0 && len(c.StageChampions) == 0 && c.MoveToTournament == nil &&
		c.NewSeason == nil && len(c.StageLabels) == 0 {
		return store.SeasonChange{}, "nothing to change"
	}
	return c, ""
}

func (s *server) PatchAdminSeason(ctx context.Context, req PatchAdminSeasonRequestObject) (PatchAdminSeasonResponseObject, error) {
	a, ok := adminFrom(ctx)
	if !ok {
		return nil, errors.New("admin route reached without the gate")
	}
	if req.Body == nil {
		return PatchAdminSeason400JSONResponse{badRequest400("nothing to change")}, nil
	}
	change, msg := seasonChange(req.Season, req.Body)
	if msg != "" {
		return PatchAdminSeason400JSONResponse{badRequest400(msg)}, nil
	}
	err := s.admins.Change(ctx, func(tx Admins) error {
		if err := tx.ChangeSeason(ctx, req.Tournament, req.Season, change); err != nil {
			return err
		}
		return tx.Audit(ctx, a.DiscordID, "tournament.season", req.Tournament, map[string]any{"season": req.Season, "change": req.Body})
	})
	switch code, msg := refusal(err); code {
	case http.StatusNotFound:
		return PatchAdminSeason404JSONResponse{notFound404(msg)}, nil
	case http.StatusBadRequest:
		return PatchAdminSeason400JSONResponse{badRequest400(msg)}, nil
	}
	if err != nil {
		return nil, err
	}
	return PatchAdminSeason204Response{}, nil
}

func (s *server) DeleteAdminSeason(ctx context.Context, req DeleteAdminSeasonRequestObject) (DeleteAdminSeasonResponseObject, error) {
	a, ok := adminFrom(ctx)
	if !ok {
		return nil, errors.New("admin route reached without the gate")
	}
	err := s.admins.Change(ctx, func(tx Admins) error {
		if err := tx.RemoveSeason(ctx, req.Tournament, req.Season); err != nil {
			return err
		}
		return tx.Audit(ctx, a.DiscordID, "tournament.season.remove", req.Tournament, map[string]string{"label": req.Season})
	})
	switch {
	case errors.Is(err, store.ErrNoTournament):
		return DeleteAdminSeason404JSONResponse{notFound404("no such season")}, nil
	case errors.Is(err, store.ErrSeasonHasGames):
		return DeleteAdminSeason400JSONResponse{badRequest400("the season has games, so it stays")}, nil
	case err != nil:
		return nil, err
	}
	return DeleteAdminSeason204Response{}, nil
}

func (s *server) PostAdminSeason(ctx context.Context, req PostAdminSeasonRequestObject) (PostAdminSeasonResponseObject, error) {
	a, ok := adminFrom(ctx)
	if !ok {
		return nil, errors.New("admin route reached without the gate")
	}
	if req.Body == nil || strings.TrimSpace(req.Body.Label) == "" || len(req.Body.Label) > 64 {
		return PostAdminSeason400JSONResponse{badRequest400("a season needs a label")}, nil
	}
	label := strings.TrimSpace(req.Body.Label)
	err := s.admins.Change(ctx, func(tx Admins) error {
		if err := tx.AddSeason(ctx, req.Tournament, label); err != nil {
			return err
		}
		return tx.Audit(ctx, a.DiscordID, "tournament.season.add", req.Tournament, map[string]string{"label": label})
	})
	switch {
	case errors.Is(err, store.ErrNoTournament):
		return PostAdminSeason404JSONResponse{notFound404("no such tournament")}, nil
	case errors.Is(err, store.ErrSeasonExists):
		return PostAdminSeason400JSONResponse{badRequest400("the tournament already has that season")}, nil
	case err != nil:
		return nil, err
	}
	return PostAdminSeason204Response{}, nil
}

// tournamentCard turns a tournament's card into the API's.
func tournamentCard(c store.Card) TournamentCard {
	return TournamentCard{Icon: c.Icon, Tagline: c.Tagline, Summary: c.Summary, Subtitle: c.Subtitle, Cadence: c.Cadence}
}

// storyList turns a tournament's stories into the API's.
func storyList(list []store.Story) []Story {
	out := make([]Story, len(list))
	for i, st := range list {
		out[i] = Story{Player: st.Player, Badge: st.Badge, Title: st.Title, Text: st.Text}
	}
	return out
}

// dateOf returns t as an API date, or nil for none.
func dateOf(t *time.Time) *openapi_types.Date {
	if t == nil {
		return nil
	}
	return &openapi_types.Date{Time: *t}
}

// podiumEntries returns a podium as the API's, empty for none.
func podiumEntries(p []store.PodiumEntry) []PodiumEntry {
	out := make([]PodiumEntry, len(p))
	for i, e := range p {
		out[i] = PodiumEntry{Place: e.Place, Name: e.Name}
	}
	return out
}
