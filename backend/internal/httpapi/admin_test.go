package httpapi

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"ttacommunity/backend/internal/access"
	"ttacommunity/backend/internal/adminroles"
	"ttacommunity/backend/internal/blitz"
	"ttacommunity/backend/internal/enginejob"
	"ttacommunity/backend/internal/store"
)

// fakeAdmins accepts the token "good-<id>" for Discord id <id>, and knows one admin and one organiser.
// It records each tournament change and audit, and knows one tournament, worlds.
type fakeAdmins struct {
	// featureSettings is what FeatureSettings answers (features_test.go).
	featureSettings map[string]store.FeatureSetting
	// toSeed is what naming players to seed finds.
	toSeed store.SeedingPlayers
	// serverRoles, when set, is the Discord server whose roles let people in.
	serverRoles *fakeServerRoles
	// blitzHidden hides the blitz series on the site: its rounds are not published.
	blitzHidden bool
	// nostradamusErr, when set, is what every Nostradamus change answers (nostradamus_test.go).
	nostradamusErr error
	settings       []store.TournamentSettings
	notes          []string
	audits         []string
	// feeds is the feeds the last endpoint added or changed takes; options its other settings.
	feeds   []int64
	options string
	// twitchErr is what looking a streamer up on Twitch answers, when set; twitchPaused the last pause set.
	twitchErr error
	// youtubeThere makes adding the YouTube Live feed find it there already.
	youtubeThere bool
	// feedOptions is the feed options the last endpoint added or changed takes.
	feedOptions  string
	twitchPaused *bool
	// details is each audit's detail, as JSON.
	details  []string
	startErr error
	stopErr  error
	// moviesErr is what starting the Movies job answers; moviesGoing what MovieJobGoing does.
	moviesErr   error
	moviesGoing bool
	// syncErr is what starting a sync answers; syncGoing what SyncGoing does.
	syncErr   error
	syncGoing bool
	// cgeSignUps are the tournaments CGESignUpTournaments answers, each with the stages CGESignUpStages answers
	// for it; signUpPlayers and signUpSeries what CGESignUpPlayers answers for its stage 1.
	cgeSignUps    []fakeSignUps
	signUpPlayers []store.CGESignUpPlayer
	signUpSeries  string
	sync          store.CGESyncState
	// engine is what EngineGoing answers: "" for a run going, "ended" for none, "unset" for not set up,
	// "unreachable" for an error.
	engine string
	// deleted receives each run DeleteRun removes, from the handler's background delete.
	deleted chan int64
	// prewarmed receives each run PrewarmPlayerPages loads, from the handler's background prewarm.
	prewarmed chan int64
	// entrants, format, points (FIDE's while zero) and rounds are the blitz edition us_open 2026's
	// (admin_blitz_test.go, admin_blitz_rounds_test.go).
	entrants []store.BlitzEntrant
	format   store.BlitzFormat
	points   blitz.Scoring
	pairing  store.BlitzPairing
	// games is the blitz edition's game settings, the default while unset.
	// ranksFixedBy is what fixed the blitz edition's starting ranks, "" before round 1.
	ranksFixedBy string
	rounds       []store.BlitzRound
	// organisers and threadText are us_open 2026's (admin_blitz_discord_test.go).
	organisers []store.BlitzOrganiser
	threadText *store.BlitzThreadText
	// members are the community's (admin_members_test.go).
	members []store.Member
	// signUps and pending are us_open 2026's sign-ups; signUpErr what changing them answers (sign_ups_test.go).
	signUps   store.SignUps
	pending   []store.PendingSignUp
	signUpErr error
	// waiting is us_open 2026's waiting list.
	waiting []store.WaitingPlayer
	// postErr is what posting a test notification returns (admin_notifications_test.go); kind the last endpoint
	// added's kind and channel.
	postErr error
	kind    string
	// added is every entrant AddBlitzEntrants was given; candidates is what BlitzCandidates finds, and searched
	// what it was asked (admin_blitz_test.go).
	added      []store.BlitzEntrant
	candidates []store.Candidate
	searched   string
	// inChange is set while Change runs fn; auditErr is what Audit answers there.
	inChange bool
	auditErr error
	// logAsked is the filter and page AuditLog was last asked for (admin_audit_test.go).
	logAsked *store.AuditFilter
	logPage  int

	pulseReports        []store.PulsePactReportRow
	pulseResolveErr     error
	pulseBlocks         []store.AdminPulseBlock
	pulseDeleteBlockErr error

	// inbox is what Inbox answers; inboxAsked says it was asked (admin_inbox_test.go).
	inbox      []store.InboxItem
	inboxAsked bool
	// feedback is what Feedback answers, feedbackAsked says it was asked, and feedbackErr is what ResolveFeedback
	// answers when set (feedback_test.go).
	feedback      []store.Feedback
	feedbackAsked bool
	feedbackErr   error
}

// fakeRuns are runs 4 (complete, published third, after a roll back), 5 (complete, published first),
// 6 (complete, never published), 7 (complete, published second, current), 8 (complete) and 9 (running).
var fakeRuns = []store.AdminRun{
	{ID: 9, Ranking: "community", Status: "running", Progress: "[3/10] models 2p"},
	{ID: 8, Ranking: "community", Status: "complete", Games: 100, Bytes: 3_500_000_000, DiskBytes: 9_000_000_000},
	{ID: 7, Ranking: "community", Status: "complete", Games: 90, Current: true, PublishedAt: at("2026-10-02T10:00:00Z"), Bytes: 4_000_000_000},
	{ID: 6, Ranking: "community", Status: "complete"},
	{ID: 5, Ranking: "community", Status: "complete", PublishedAt: at("2026-10-01T10:00:00Z")},
	{ID: 4, Ranking: "community", Status: "complete", PublishedAt: at("2026-10-03T10:00:00Z")},
}

func at(s string) *time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return &t
}

func (*fakeAdmins) Runs(context.Context) ([]store.AdminRun, error) { return fakeRuns, nil }

func (f *fakeAdmins) Publish(_ context.Context, run int64) error {
	switch run {
	case 7, 8:
		f.notes = append(f.notes, fmt.Sprintf("publish %d", run))
		return nil
	case 9:
		return store.ErrRunNotComplete
	}
	return store.ErrRunNotFound
}

func (*fakeAdmins) RunChanges(_ context.Context, run, before int64) (store.RunChanges, error) {
	if run < 4 || run > 9 || before < 4 || before > 9 {
		return store.RunChanges{}, store.ErrRunNotFound
	}
	twenty, more := "20", "21"
	return store.RunChanges{Ratings: int(run), RatingsBefore: int(before), Biggest: []store.RunMove{{Name: "dan", Before: 1500, After: 1380, Change: -120}},
		Sections: []store.RunSection{{Section: "counts", Total: 2, Rows: []store.RunChange{
			{Where: "3-Player", What: "games", Before: &twenty, After: &more},
			{Player: "ann", Where: "2-Player (Duel)", What: "players", After: &twenty},
		}}}}, nil
}

func (f *fakeAdmins) StopRun(context.Context) ([]string, error) {
	if f.stopErr != nil {
		return nil, f.stopErr
	}
	f.notes = append(f.notes, "stop")
	return []string{"engine-dev-admin-x7k2p"}, nil
}

func (f *fakeAdmins) EngineGoing(context.Context) (bool, error) {
	switch f.engine {
	case "ended":
		return false, nil
	case "unset":
		return false, enginejob.ErrNotSetUp
	case "unreachable":
		return false, errors.New("GET /apis/batch/v1/namespaces/ttac/jobs: dial tcp: i/o timeout")
	}
	return true, nil
}

func (f *fakeAdmins) StartRun(context.Context) (string, error) {
	if f.startErr != nil {
		return "", f.startErr
	}
	f.notes = append(f.notes, "start")
	return "engine-dev-admin-x7k2p", nil
}

func (*fakeAdmins) AllowedOrigin() string { return "https://ttac-admin.example" }

// In the fake, run 4 is protected, 7 current and 9 running; 99 does not exist.
func (f *fakeAdmins) SetRunProtected(_ context.Context, run int64, protected bool) error {
	if run == 99 {
		return store.ErrRunNotFound
	}
	f.notes = append(f.notes, fmt.Sprintf("protect %d %t", run, protected))
	return nil
}

func (f *fakeAdmins) StartDeleteRun(_ context.Context, run int64, engineGoing bool) error {
	switch {
	case run == 99:
		return store.ErrRunNotFound
	case run == 4:
		return store.ErrRunProtected
	case run == 7:
		return store.ErrRunCurrent
	case run == 9 && engineGoing:
		return store.ErrRunRunning
	}
	f.notes = append(f.notes, fmt.Sprintf("delete %d", run))
	return nil
}

func (f *fakeAdmins) PrewarmPlayerPages(_ context.Context, run int64) (int64, error) {
	if f.prewarmed != nil {
		f.prewarmed <- run
	}
	return 1, nil
}

func (f *fakeAdmins) DeleteRun(_ context.Context, run int64) error {
	if f.deleted != nil {
		f.deleted <- run
	}
	return nil
}

func (*fakeAdmins) RunsMarkedForDeletion(context.Context) ([]int64, error) { return nil, nil }

func (*fakeAdmins) Tournament(_ context.Context, slug string) (store.AdminTournament, error) {
	if slug != "worlds" {
		return store.AdminTournament{}, store.ErrNoTournament
	}
	sortDate, firstGame := time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC), time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC)
	return store.AdminTournament{Slug: "worlds", Name: "World Championship", Visible: true, Rated: true, Community: true, Blitz: true, Bracket: true, CardShown: true, HallPanel: true,
		Regulations: "Mine.", CGERegulations: "CGE's.",
		Card: store.Card{Icon: "🏆", Tagline: "Annual World Championship", Summary: "The pinnacle.", Subtitle: "4-Player", Cadence: "Annual"},
		Kind: "cup", OriginalName: "World Championships", Points: map[int][]float64{2: nil, 3: {5, 2, 0}, 4: {6, 3, 1, 0}}, StageName: "Round",
		Stories:           []store.Story{{Player: "alder440", Badge: "Reigning World Champion", Title: "2025", Text: "Won."}},
		RatedPlayerCounts: []int{3, 4},
		Ruleset:           new(int64(3)),
		Divisions:         []store.Division{{Name: "Final", Tier: 1}, {Name: "Semi-final", Tier: 2}}, SuperGM: true, RecordMinGames: 3,
		Seasons: []store.AdminSeason{{Label: "2025", OriginalName: "2025 Edition", Rated: true, InChampions: true, InCommunity: true, RunHere: true, Organiser: "Ember_Wolf", CGEOrganiser: "Lantern_Keeper", SortDate: &sortDate, FirstGame: &firstGame, Ruleset: new(int64(4)), TimeoutPenalty: -1, MissedRoundPoints: 4, Games: 3, Finished: 2, Players: 5, Stages: []store.AdminStage{{Label: "Stage 1", OriginalName: "Groups", Note: "n", Number: 1, Games: 2, Finished: 1, Players: 5}},
			Podium: []store.PodiumEntry{{Place: 1, Name: "alder440"}}, PodiumNote: "CGE",
			Suggested: []store.PodiumEntry{{Place: 1, Name: "birch550"}}, SuggestedFrom: "final_stage"}}}, nil
}

func (*fakeAdmins) TournamentRows(context.Context) ([]store.AdminTournamentRow, error) {
	first := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
	return []store.AdminTournamentRow{{Slug: "worlds", Name: "World Championship", Kind: "cup", Rated: true, Blitz: true, Bracket: true, Games: 3, FirstGame: &first,
		LastGame: &first, CGEAbout: "CGE's."}}, nil
}

func (f *fakeAdmins) SetTournament(_ context.Context, slug string, s store.TournamentSettings) error {
	if slug != "worlds" {
		return store.ErrNoTournament
	}
	if slices.Contains(s.RatedPlayerCounts, 5) {
		return store.ErrBadPlayerCounts
	}
	if s.Ruleset != nil && *s.Ruleset == 99 {
		return store.ErrNoRuleset
	}
	if s.Kind == "tour" {
		return store.ErrBadKind
	}
	if s.Rated != nil && *s.Rated && s.SuperBlitzRated != nil && *s.SuperBlitzRated {
		return store.ErrTwoRatedTracks
	}
	if slices.ContainsFunc(s.Divisions, func(d store.Division) bool { return d.Tier > 7 }) {
		return store.ErrBadLeagueRules
	}
	if len(s.Points[3]) == 2 {
		return store.ErrBadScoring
	}
	if s.SeasonName != nil && len(*s.SeasonName) > 32 {
		return store.ErrBadLevelName
	}
	if s.Parent != nil && *s.Parent == "worlds" {
		return store.ErrGroupCycle
	}
	f.settings = append(f.settings, s)
	return nil
}

func (*fakeAdmins) CardLists(context.Context) ([]store.CardList, error) {
	return []store.CardList{{Cards: []store.OrderedCard{{Slug: "worlds", Name: "World Championship"}}},
		{Group: "cups", Name: "Cups", Cards: []store.OrderedCard{{Slug: "minis", Name: "Minis", IsGroup: true}}}}, nil
}

func (f *fakeAdmins) SetCardOrder(_ context.Context, group string, cards []string) error {
	if group == "no_such" {
		return store.ErrNoTournament
	}
	if slices.Contains(cards, "no_such") {
		return store.ErrNotInList
	}
	f.notes = append(f.notes, fmt.Sprintf("card order %s %v", group, cards))
	return nil
}

func (f *fakeAdmins) SetMembers(_ context.Context, group string, members []string) error {
	if group == "worlds" {
		return store.ErrNotAGroup
	}
	if slices.Contains(members, "no_such") {
		return store.ErrNoTournament
	}
	f.notes = append(f.notes, fmt.Sprintf("members %s %v", group, members))
	return nil
}

func (f *fakeAdmins) ChangeTournament(ctx context.Context, slug string, c store.TournamentChange) error {
	if c.Settings != nil {
		if err := f.SetTournament(ctx, slug, *c.Settings); err != nil {
			return err
		}
	}
	if c.Card != nil {
		if err := f.SetCard(ctx, slug, *c.Card); err != nil {
			return err
		}
	}
	if c.Regulations != nil {
		if err := f.SetRegulations(ctx, slug, *c.Regulations); err != nil {
			return err
		}
	}
	if c.Stories != nil {
		if err := f.SetStories(ctx, slug, *c.Stories); err != nil {
			return err
		}
	}
	if c.Members != nil {
		return f.SetMembers(ctx, slug, *c.Members)
	}
	return nil
}

func (f *fakeAdmins) ChangeSeason(ctx context.Context, slug, season string, c store.SeasonChange) error {
	steps := []struct {
		asked bool
		do    func() error
	}{
		{c.Podium != nil, func() error { return f.SetPodium(ctx, slug, season, *c.Podium, c.PodiumNote) }},
		{c.ClearPodium, func() error { return f.ClearPodium(ctx, slug, season) }},
		{c.Rated != nil, func() error { return f.SetSeasonRated(ctx, slug, season, *c.Rated) }},
		{c.InChampions != nil, func() error { return f.SetSeasonInChampions(ctx, slug, season, *c.InChampions) }},
		{c.InCommunity != nil, func() error { return f.SetSeasonInCommunity(ctx, slug, season, *c.InCommunity) }},
		{c.RunHere != nil, func() error {
			f.notes = append(f.notes, fmt.Sprintf("season %s run here %v", season, *c.RunHere))
			return nil
		}},
		{c.Organiser != nil, func() error {
			if season == "1999" {
				return store.ErrNoTournament
			}
			f.notes = append(f.notes, fmt.Sprintf("season %s organiser %s", season, *c.Organiser))
			return nil
		}},
		{c.SortDate != nil, func() error {
			if season == "1999" {
				return store.ErrNoTournament
			}
			f.notes = append(f.notes, fmt.Sprintf("season %s sorted by %s", season, c.SortDate.Format(time.DateOnly)))
			return nil
		}},
		{c.ClearSortDate, func() error {
			f.notes = append(f.notes, fmt.Sprintf("season %s sorted by its first game", season))
			return nil
		}},
		{c.Ruleset != nil, func() error {
			if *c.Ruleset == 99 {
				return store.ErrNoRuleset
			}
			f.notes = append(f.notes, fmt.Sprintf("season %s ruleset %d", season, *c.Ruleset))
			return nil
		}},
		{c.TimeoutPenalty != nil, func() error { return f.SetSeasonPenalty(ctx, slug, season, *c.TimeoutPenalty) }},
		{c.MissedRoundPoints != nil, func() error {
			if *c.MissedRoundPoints < 0 {
				return store.ErrBadMissedRoundPoints
			}
			f.notes = append(f.notes, fmt.Sprintf("season %s missed round points %g", season, *c.MissedRoundPoints))
			return nil
		}},
		{c.Note != nil, func() error { return f.SetNote(ctx, slug, season, "", *c.Note) }},
		{len(c.StageChampions) > 0, func() error {
			for _, stage := range slices.Sorted(maps.Keys(c.StageChampions)) {
				if c.StageChampions[stage] == "ghost" {
					return store.ErrNoPlayer
				}
				f.notes = append(f.notes, fmt.Sprintf("stage %s|%s won by %q", season, stage, c.StageChampions[stage]))
			}
			return nil
		}},
		{len(c.StageLabels) > 0, func() error {
			for _, from := range slices.Sorted(maps.Keys(c.StageLabels)) {
				f.notes = append(f.notes, fmt.Sprintf("stage %s|%s named %s", season, from, c.StageLabels[from]))
			}
			return nil
		}},
		{c.MoveToTournament != nil || c.NewSeason != nil, func() error {
			if deref(c.MoveToTournament) == "unranked" {
				return store.ErrMoveChangesRatings
			}
			f.notes = append(f.notes, fmt.Sprintf("season %s to %s as %s", season, deref(c.MoveToTournament), deref(c.NewSeason)))
			return nil
		}},
	}
	for _, st := range steps {
		if st.asked {
			if err := st.do(); err != nil {
				return err
			}
		}
	}
	for stage, note := range c.StageNotes {
		if err := f.SetNote(ctx, slug, season, stage, note); err != nil {
			return err
		}
	}
	return nil
}

func (f *fakeAdmins) CreateGroup(_ context.Context, g store.Group) (string, error) {
	if g.Name == "!" {
		return "", store.ErrBadGroup
	}
	if g.Kind == "bowl" {
		return "", store.ErrBadKind
	}
	if slices.Contains(g.Members, "no_such") {
		return "", store.ErrNoTournament
	}
	f.notes = append(f.notes, fmt.Sprintf("group %s %s %v", g.Name, g.Kind, g.Members))
	return "big_cups", nil
}

func (f *fakeAdmins) CreateTournament(_ context.Context, name, kind, description string) (string, error) {
	f.notes = append(f.notes, fmt.Sprintf("tournament %s %s %s", name, kind, description))
	return "grand_prix", nil
}

func (f *fakeAdmins) RemoveTournament(_ context.Context, slug string) error {
	switch slug {
	case "worlds":
		return store.ErrTournamentNotEmpty
	case "cge_4280":
		return store.ErrCGELinked
	case "no_such":
		return store.ErrNoTournament
	}
	f.notes = append(f.notes, "removed "+slug)
	return nil
}

func (f *fakeAdmins) SetSeasonPenalty(_ context.Context, slug, season string, penalty float64) error {
	if slug != "worlds" || season == "1999" {
		return store.ErrNoTournament
	}
	if penalty > 0 {
		return store.ErrBadPenalty
	}
	f.notes = append(f.notes, fmt.Sprintf("season %s penalty %g", season, penalty))
	return nil
}

func (f *fakeAdmins) SetSeasonRated(_ context.Context, slug, season string, rated bool) error {
	if slug != "worlds" || season == "1999" {
		return store.ErrNoTournament
	}
	f.notes = append(f.notes, fmt.Sprintf("season %s rated %v", season, rated))
	return nil
}

func (f *fakeAdmins) SetSeasonInChampions(_ context.Context, slug, season string, in bool) error {
	if slug != "worlds" || season == "1999" {
		return store.ErrNoTournament
	}
	f.notes = append(f.notes, fmt.Sprintf("season %s champions %v", season, in))
	return nil
}

func (f *fakeAdmins) SetSeasonInCommunity(_ context.Context, slug, season string, in bool) error {
	if slug != "worlds" || season == "1999" {
		return store.ErrNoTournament
	}
	f.notes = append(f.notes, fmt.Sprintf("season %s community %v", season, in))
	return nil
}

func (f *fakeAdmins) AuditLog(_ context.Context, filter store.AuditFilter, page int) (store.AuditPage, error) {
	f.logAsked, f.logPage = &filter, page
	return store.AuditPage{Page: page, Pages: 3, Total: 101, Actions: []string{"badge.add"}, Entries: []store.AuditEntry{
		{ID: 7, At: time.Date(2026, 10, 28, 1, 13, 0, 0, time.UTC), Admin: "Owner", Action: "badge.add", Target: "Gold", Detail: []byte(`{"label": "Gold"}`)},
	}}, nil
}

func (f *fakeAdmins) Admins(context.Context) ([]store.Admin, error) {
	return []store.Admin{{DiscordID: "111111111111111111", Name: "Owner", Role: store.RoleAdmin}}, nil
}

func (f *fakeAdmins) SetAdmin(_ context.Context, a store.Admin) error {
	if a.DiscordID == "111111111111111111" && a.Role != store.RoleAdmin {
		return store.ErrLastAdmin
	}
	f.notes = append(f.notes, "set "+a.DiscordID+" "+a.Name+" "+a.Role)
	return nil
}

func (f *fakeAdmins) RemoveAdmin(_ context.Context, id string) error {
	if id == "999999999999999999" {
		return store.ErrNotAdmin
	}
	if id == "111111111111111111" {
		return store.ErrLastAdmin
	}
	f.notes = append(f.notes, "remove "+id)
	return nil
}

func (f *fakeAdmins) AddSeason(_ context.Context, slug, label string) error {
	switch {
	case slug != "worlds":
		return store.ErrNoTournament
	case label == "2025":
		return store.ErrSeasonExists
	}
	f.notes = append(f.notes, "add season "+label)
	return nil
}

func (f *fakeAdmins) RemoveSeason(_ context.Context, slug, label string) error {
	switch {
	case slug != "worlds" || label == "1999":
		return store.ErrNoTournament
	case label == "2025":
		return store.ErrSeasonHasGames
	}
	f.notes = append(f.notes, "remove season "+label)
	return nil
}

func (f *fakeAdmins) SetPodium(_ context.Context, slug, season string, podium []store.PodiumEntry, note string) error {
	switch {
	case slug != "worlds" || season == "1999":
		return store.ErrNoTournament
	case len(podium) > 0 && podium[0].Name == "twice":
		return store.ErrBadPodium
	case len(podium) > 0 && podium[0].Name == "ghost":
		return store.ErrNoPlayer
	}
	f.notes = append(f.notes, fmt.Sprintf("podium %s %v %s", season, podium, note))
	return nil
}

func (*fakeAdmins) ExportZip(_ context.Context, w io.Writer) error {
	_, err := io.WriteString(w, "PK zip bytes")
	return err
}

func (f *fakeAdmins) ImportGameCards(_ context.Context, games []store.ImportGameCardsInput, dryRun, overwrite bool) (store.GameCardsImportResult, error) {
	if len(games) == 1 && games[0].ShareCode == "BAD" {
		return store.GameCardsImportResult{}, store.ErrBadGameCards
	}
	if !dryRun {
		f.notes = append(f.notes, fmt.Sprintf("import %d overwrite=%v", len(games), overwrite))
	}
	return store.GameCardsImportResult{
		DryRun:          dryRun,
		TotalGames:      len(games),
		MatchedGames:    len(games),
		ImportedGames:   len(games),
		SeatsImported:   len(games) * 2,
		BySeat:          len(games) * 2,
		UnmatchedCodes:  []string{},
		MismatchedCodes: []string{},
		Mappings:        []store.ImportGamePreview{},
	}, nil
}

func (*fakeAdmins) DataSummary(context.Context) (store.DataSummary, error) {
	latest := time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC)
	return store.DataSummary{Games: 144691, NeverPlayed: 36, Unplaced: 0, Players: 5210, LatestGame: &latest, DatabaseBytes: 2_019_000_000, RunsDiskBytes: 1_765_000_000}, nil
}

func (*fakeAdmins) CheckStandings(context.Context) (store.StandingsCheck, error) {
	return store.StandingsCheck{StagesOnlyOnCGE: 18, Stages: []store.StageCheck{{
		CGETournament: 19, CGESeason: 4, Name: "Intermezzo Championship", Players: 520, Agree: 519,
		Differences: []store.StandingDifference{{
			CGEUser: 80023, Player: "Heron_Hill", Kind: store.DiffPlacesTimeout, CGEGames: 6, HeldGames: 6, CGEPoints: 2,
			CGEPlaces: store.Places{P3: []int{0, 1, 5}}, HeldPlaces: store.Places{P3: []int{0, 4, 2}},
		}},
	}}}, nil
}

func (*fakeAdmins) Badges(context.Context) ([]store.Badge, error) {
	return []store.Badge{{ID: 3, Label: "Organiser", Description: "Runs a league", Players: []string{"Ann"}}}, nil
}

func (f *fakeAdmins) AddBadge(_ context.Context, b store.Badge) (int64, error) {
	if b.Label == "Organiser" {
		return 0, store.ErrBadgeExists
	}
	f.notes = append(f.notes, "add badge "+b.Label)
	return 4, nil
}

func (f *fakeAdmins) SetBadge(_ context.Context, b store.Badge) error {
	switch {
	case b.ID != 3:
		return store.ErrNoBadge
	case slices.Contains(b.Players, "Nobody"):
		return store.ErrNoPlayer
	}
	f.notes = append(f.notes, fmt.Sprintf("set badge %d %s %v", b.ID, b.Label, b.Players))
	return nil
}

func (f *fakeAdmins) RemoveBadge(_ context.Context, id int64) error {
	if id != 3 {
		return store.ErrNoBadge
	}
	f.notes = append(f.notes, fmt.Sprintf("remove badge %d", id))
	return nil
}

func (*fakeAdmins) Rulesets(context.Context) ([]store.Ruleset, error) {
	return []store.Ruleset{{ID: 3, Name: "Ladder", Podium: "top_group", RankBy: "matches", Tiebreak2p: new(""), Tiebreak3pPlus: new(""), LevelPlaces: "shared", UsedBy: []string{"Duel Cup"}}}, nil
}

func (f *fakeAdmins) AddRuleset(_ context.Context, r store.Ruleset) (int64, error) {
	if err := fakeRuleset(r); err != nil {
		return 0, err
	}
	f.notes = append(f.notes, fmt.Sprintf("add ruleset %s %s %s %s %s", r.Name, r.Podium, r.RankBy, deref(r.Tiebreak2p), r.LevelPlaces))
	return 4, nil
}

func (f *fakeAdmins) SetRuleset(_ context.Context, r store.Ruleset) error {
	if r.ID != 3 {
		return store.ErrNoRuleset
	}
	if err := fakeRuleset(r); err != nil {
		return err
	}
	f.notes = append(f.notes, fmt.Sprintf("set ruleset %d %s", r.ID, r.Name))
	return nil
}

func (f *fakeAdmins) RemoveRuleset(_ context.Context, id int64) error {
	switch id {
	case 3:
		return store.ErrRulesetUsed
	case 4:
		f.notes = append(f.notes, "remove ruleset 4")
		return nil
	}
	return store.ErrNoRuleset
}

// fakeRuleset refuses a taken name and an empty one.
func fakeRuleset(r store.Ruleset) error {
	switch r.Name {
	case "Taken":
		return store.ErrRulesetExists
	case "":
		return store.ErrBadRuleset
	}
	return nil
}

func (*fakeAdmins) TitleOverrides(context.Context) ([]store.TitleOverride, error) {
	return []store.TitleOverride{{Name: "Ann", Title: "SGM", Reason: "won 2019"}}, nil
}

func (f *fakeAdmins) SetTitle(_ context.Context, o store.TitleOverride) error {
	if o.Name == "Nobody" {
		return store.ErrNoPlayer
	}
	if o.Title == "WC" {
		return store.ErrBadTitle
	}
	f.notes = append(f.notes, "title "+o.Name+" "+o.Title+" "+o.Reason)
	return nil
}

func (f *fakeAdmins) ClearTitle(_ context.Context, name string) error {
	if name != "Ann" {
		return store.ErrNoTitle
	}
	f.notes = append(f.notes, "clear title "+name)
	return nil
}

func (f *fakeAdmins) SetStories(_ context.Context, slug string, list []store.Story) error {
	if slug != "worlds" {
		return store.ErrNoTournament
	}
	if len(list) > 0 && list[0].Title == "" {
		return store.ErrBadStory
	}
	for _, st := range list {
		f.notes = append(f.notes, "story "+st.Player+"|"+st.Title)
	}
	return nil
}

func (f *fakeAdmins) SetCard(_ context.Context, slug string, c store.Card) error {
	if slug != "worlds" {
		return store.ErrNoTournament
	}
	if c.Icon == "toolong" {
		return store.ErrBadCard
	}
	f.notes = append(f.notes, "card "+c.Icon+"|"+c.Tagline+"|"+c.Summary+"|"+c.Subtitle+"|"+c.Cadence)
	return nil
}

func (f *fakeAdmins) SetRegulations(_ context.Context, slug, text string) error {
	if slug != "worlds" {
		return store.ErrNoTournament
	}
	f.notes = append(f.notes, "regulations "+text)
	return nil
}

func (f *fakeAdmins) ClearPodium(_ context.Context, slug, season string) error {
	if slug != "worlds" || season == "1999" {
		return store.ErrNoTournament
	}
	f.notes = append(f.notes, "clear podium "+season)
	return nil
}

func (f *fakeAdmins) SetNote(_ context.Context, slug, season, stage, note string) error {
	if slug != "worlds" {
		return store.ErrNoTournament
	}
	f.notes = append(f.notes, season+"|"+stage+"|"+note)
	return nil
}

func (f *fakeAdmins) AdminCommunityEditions(_ context.Context) ([]store.CommunityEdition, error) {
	return []store.CommunityEdition{{
		Slug: "race26", Name: "Race to 2026", Title: "Race to 2026 Title", ShortName: "Race26",
		Badge: "⭐ Community", Maintainer: "dee", MaintainerNote: "Note", Year: 2026,
		CountingEvents: 8, Visible: true, SortOrder: 1,
	}}, nil
}

func (f *fakeAdmins) SetCommunityEdition(_ context.Context, slug string, c store.CommunityEditionChange) error {
	if slug != "race26" {
		return store.ErrNoCommunityEdition
	}
	f.notes = append(f.notes, "community_edition "+slug)
	return nil
}

func (f *fakeAdmins) CreateCommunityEdition(_ context.Context, e store.CommunityEdition) error {
	f.notes = append(f.notes, "create_community_edition "+e.Slug)
	return nil
}

func (*fakeAdmins) Verify(_ context.Context, token string) (access.Identity, error) {
	if len(token) > 5 && token[:5] == "good-" {
		return access.Identity{DiscordID: token[5:]}, nil
	}
	return access.Identity{}, errors.New("bad token")
}

// fakeServerRoles is a Discord server: its members as its roles make them (Role "" for neither), err when it
// cannot be asked, and listErr when only its list of members cannot.
type fakeServerRoles struct {
	members []adminroles.Person
	err     error
	listErr error
}

func (s fakeServerRoles) Of(_ context.Context, id string) (adminroles.Person, bool, error) {
	if s.err != nil {
		return adminroles.Person{}, false, s.err
	}
	for _, m := range s.members {
		if m.DiscordID == id {
			return m, true, nil
		}
	}
	return adminroles.Person{}, false, nil
}

func (s fakeServerRoles) Everyone(context.Context) ([]adminroles.Person, error) {
	if err := cmp.Or(s.err, s.listErr); err != nil {
		return nil, err
	}
	var let []adminroles.Person
	for _, m := range s.members {
		if m.Role != "" {
			let = append(let, m)
		}
	}
	return let, nil
}

func (f *fakeAdmins) ServerRoles() ServerRoles {
	if f.serverRoles == nil {
		return nil
	}
	return *f.serverRoles
}

func (f *fakeAdmins) SeenByRole(_ context.Context, a store.Admin) error {
	f.notes = append(f.notes, "seen "+a.DiscordID+" "+a.Name+" "+a.Role)
	return nil
}

func (f *fakeAdmins) ForgetRole(_ context.Context, id string) error {
	f.notes = append(f.notes, "forgot "+id)
	return nil
}

func (*fakeAdmins) Admin(_ context.Context, id string) (store.Admin, error) {
	switch id {
	case "111111111111111111":
		return store.Admin{DiscordID: id, Name: "Owner", Role: store.RoleAdmin}, nil
	case "222222222222222222":
		return store.Admin{DiscordID: id, Name: "Org", Role: store.RoleOrganiser}, nil
	case "777777777777777777":
		return store.Admin{DiscordID: id, Name: "Top", Role: store.RoleOwner}, nil
	case "888888888888888888":
		return store.Admin{DiscordID: id, Name: "Tess", Role: store.RoleTester}, nil
	}
	return store.Admin{}, store.ErrNotAdmin
}

func (f *fakeAdmins) Change(_ context.Context, fn func(tx Admins) error) error {
	f.inChange = true
	defer func() { f.inChange = false }()
	return fn(f)
}

func (f *fakeAdmins) Audit(_ context.Context, id, action, target string, detail any) error {
	if !f.inChange {
		return errors.New("audited outside a Change: " + action)
	}
	if f.auditErr != nil {
		return f.auditErr
	}
	b, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	f.audits = append(f.audits, id+" "+action+" "+target)
	f.details = append(f.details, string(b))
	return nil
}

func adminGet(t *testing.T, admins Admins, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/v1/admin/me", nil)
	if token != "" {
		req.Header.Set("Cf-Access-Jwt-Assertion", token)
	}
	rec := httptest.NewRecorder()
	newMux(&fakeRatings{}, admins, slog.New(slog.DiscardHandler)).ServeHTTP(rec, req)
	return rec
}

func TestAdminMeNamesTheSignedInAdminAndTheirRole(t *testing.T) {
	for _, tt := range []struct{ id, name, role string }{
		{"111111111111111111", "Owner", "admin"},
		{"222222222222222222", "Org", "organiser"},
	} {
		rec := adminGet(t, &fakeAdmins{}, "good-"+tt.id)
		var got AdminMe
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("GET /v1/admin/me as %s = %d %s", tt.name, rec.Code, rec.Body)
		}
		if got.Name != tt.name || string(got.Role) != tt.role || got.RolesFromDiscord {
			t.Errorf("me = %+v, want %s as %s, let in by the list alone", got, tt.name, tt.role)
		}
		if rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Errorf("headers = %v, want no-store and no CORS", rec.Header())
		}
	}
}

func TestAdminRoutesRefuseWithoutAVerifiedAdmin(t *testing.T) {
	tests := []struct {
		name   string
		admins Admins
		token  string
		want   int
	}{
		{"no token", &fakeAdmins{}, "", http.StatusUnauthorized},
		{"a token that does not verify", &fakeAdmins{}, "forged", http.StatusUnauthorized},
		{"a valid token for someone not in admin", &fakeAdmins{}, "good-333333333333333333", http.StatusForbidden},
		{"admin not configured", nil, "good-111111111111111111", http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := adminGet(t, tt.admins, tt.token)
			if rec.Code != tt.want {
				t.Errorf("GET /v1/admin/me with %s = %d, want %d", tt.name, rec.Code, tt.want)
			}
			if rec.Header().Get("Cache-Control") != "no-store" {
				t.Errorf("Cache-Control = %q, want no-store", rec.Header().Get("Cache-Control"))
			}
		})
	}
}

func TestWhereDiscordRolesLetPeopleInTheListIsNoWayRound(t *testing.T) {
	// 111… is on admin's list as an admin and 222… as an organiser (fakeAdmins.Admin); 333… and 444… are on no list.
	const listedAdmin, listedOrganiser, unlisted, unnamed = "111111111111111111", "222222222222222222", "333333333333333333", "444444444444444444"
	down := fakeServerRoles{err: errors.New("calling Discord: timeout")}
	in := func(id, name, role string) fakeServerRoles {
		return fakeServerRoles{members: []adminroles.Person{{DiscordID: id, Name: name, Role: role}}}
	}
	tests := []struct {
		name     string
		server   fakeServerRoles
		id       string
		want     int
		wantMe   AdminMe
		wantNote string
	}{
		{name: "an unlisted person holding the admin role", server: in(unlisted, "Their Server Name", "admin"), id: unlisted,
			want: http.StatusOK, wantMe: AdminMe{Name: "Their Server Name", Role: "admin"}, wantNote: "seen " + unlisted + " Their Server Name admin"},
		{name: "a role holder Discord gives no name", server: in(unnamed, "", "organiser"), id: unnamed,
			want: http.StatusOK, wantMe: AdminMe{Name: "Discord " + unnamed, Role: "organiser"}, wantNote: "seen " + unnamed + " Discord " + unnamed + " organiser"},
		{name: "a listed admin holding only the organiser role", server: in(listedAdmin, "Their Server Name", "organiser"), id: listedAdmin,
			want: http.StatusOK, wantMe: AdminMe{Name: "Their Server Name", Role: "organiser"}},
		{name: "an unlisted person holding the owner role", server: in(unlisted, "Top", "owner"), id: unlisted,
			want: http.StatusOK, wantMe: AdminMe{Name: "Top", Role: "owner"}, wantNote: "seen " + unlisted + " Top owner"},
		{name: "a listed admin holding only the tester role", server: in(listedAdmin, "Tess", "tester"), id: listedAdmin,
			want: http.StatusForbidden, wantNote: "seen " + listedAdmin + " Tess tester"},
		{name: "a listed admin in the server with no role", server: in(listedAdmin, "Their Server Name", ""), id: listedAdmin,
			want: http.StatusForbidden, wantNote: "forgot " + listedAdmin},
		{name: "a listed organiser outside the server", server: fakeServerRoles{}, id: listedOrganiser,
			want: http.StatusForbidden, wantNote: "forgot " + listedOrganiser},
		{name: "an unlisted person outside the server", server: fakeServerRoles{}, id: unlisted,
			want: http.StatusForbidden, wantNote: "forgot " + unlisted},
		{name: "a listed admin while Discord does not answer", server: down, id: listedAdmin, want: http.StatusServiceUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeAdmins{serverRoles: &tt.server}
			rec := adminGet(t, f, "good-"+tt.id)
			if rec.Code != tt.want {
				t.Fatalf("GET /v1/admin/me = %d %s, want %d", rec.Code, rec.Body, tt.want)
			}
			if tt.want == http.StatusOK {
				var got AdminMe
				tt.wantMe.RolesFromDiscord = true
				if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got != tt.wantMe {
					t.Errorf("me = %+v, %v; want %+v", got, err, tt.wantMe)
				}
			}
			if tt.wantNote != "" && !slices.Contains(f.notes, tt.wantNote) {
				t.Errorf("the store was told %v, want %q among it", f.notes, tt.wantNote)
			}
			if tt.want != http.StatusOK && slices.ContainsFunc(f.notes, func(n string) bool { return strings.HasPrefix(n, "seen ") && !strings.HasSuffix(n, " tester") }) {
				t.Errorf("the store was told %v: a refused person must not be recorded as let in", f.notes)
			}
		})
	}
}

func TestWhereDiscordRolesLetPeopleInTheAdminsListIsTheirsAndCannotBeChanged(t *testing.T) {
	const site, admin = "https://ttac-admin.example", "333333333333333333"
	server := fakeServerRoles{members: []adminroles.Person{
		{DiscordID: admin, Name: "Ada", Role: "admin"},
		{DiscordID: "444444444444444444", Name: "Bo", Role: "organiser"},
		{DiscordID: "555555555555555555", Name: "No Role"},
	}}
	t.Run("the list is everyone a role lets in", func(t *testing.T) {
		rec := adminDoAs(t, &fakeAdmins{serverRoles: &server}, admin, http.MethodGet, "/v1/admin/admins", "", "")
		var got []AdminPerson
		want := []AdminPerson{{DiscordId: admin, Name: "Ada", Role: "admin"}, {DiscordId: "444444444444444444", Name: "Bo", Role: "organiser"}}
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK || !slices.Equal(got, want) {
			t.Errorf("GET /v1/admin/admins = %d %s, want Discord's two role holders and nobody from admin's list", rec.Code, rec.Body)
		}
	})
	t.Run("Discord not listing its members is a 503, never admin's list", func(t *testing.T) {
		failing := server
		failing.listErr = errors.New("calling Discord: timeout")
		rec := adminDoAs(t, &fakeAdmins{serverRoles: &failing}, admin, http.MethodGet, "/v1/admin/admins", "", "")
		if rec.Code != http.StatusServiceUnavailable || strings.Contains(rec.Body.String(), "Owner") {
			t.Errorf("GET /v1/admin/admins = %d %s, want 503 and nobody listed", rec.Code, rec.Body)
		}
	})
	changes := []struct{ name, method, path, body string }{
		{"adding someone", http.MethodPut, "/v1/admin/admins/666666666666666666", `{"name": "X", "role": "admin"}`},
		{"removing someone", http.MethodDelete, "/v1/admin/admins/444444444444444444", ""},
	}
	for _, tt := range changes {
		t.Run(tt.name+" is refused", func(t *testing.T) {
			f := &fakeAdmins{serverRoles: &server}
			rec := adminDoAs(t, f, admin, tt.method, tt.path, site, tt.body)
			if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "Discord") {
				t.Errorf("%s %s = %d %s, want 403 saying Discord's roles decide", tt.method, tt.path, rec.Code, rec.Body)
			}
			if len(f.audits) != 0 || slices.ContainsFunc(f.notes, func(n string) bool { return strings.HasPrefix(n, "set ") || strings.HasPrefix(n, "remove ") }) {
				t.Errorf("a refused change still changed something: %q %q", f.notes, f.audits)
			}
		})
	}
}

func TestAnAuditThatFailsAnswers500(t *testing.T) {
	const site, owner = "https://ttac-admin.example", "111111111111111111"
	tests := []struct{ name, method, path, body string }{
		{"adding a badge", http.MethodPost, "/v1/admin/badges", `{"label": "TD", "description": ""}`},
		{"removing a badge", http.MethodDelete, "/v1/admin/badges/3", ""},
		{"publishing a run", http.MethodPost, "/v1/admin/runs/8/publish", ""},
		{"exporting the data", http.MethodGet, "/v1/admin/export", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeAdmins{auditErr: errors.New("the audit row was refused")}
			if rec := adminDoAs(t, f, owner, tt.method, tt.path, site, tt.body); rec.Code != http.StatusInternalServerError {
				t.Errorf("%s %s with the audit failing = %d %s, want 500", tt.method, tt.path, rec.Code, rec.Body)
			}
		})
	}
}

func TestNoPathReachesAnAdminRouteAroundTheGate(t *testing.T) {
	for _, path := range []string{"/v1/./admin/me", "/v1//admin/me", "/v1/x/../admin/me", "/v1/%61dmin/me", "/v1/admin/me/"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		newMux(&fakeRatings{}, &fakeAdmins{}, slog.New(slog.DiscardHandler)).ServeHTTP(rec, req)
		if rec.Code == http.StatusOK {
			t.Errorf("GET %s without a token = 200 %s, want a refusal", path, rec.Body)
		}
	}
}

func adminDo(t *testing.T, admins Admins, method, path, origin, body string) *httptest.ResponseRecorder {
	t.Helper()
	return adminDoAs(t, admins, "222222222222222222", method, path, origin, body)
}

func adminDoAs(t *testing.T, admins Admins, who, method, path, origin, body string) *httptest.ResponseRecorder {
	t.Helper()
	return adminDoWith(t, &fakeRatings{}, admins, who, method, path, origin, body)
}

// adminDoWith is adminDoAs for a route that also reads ratings.
func adminDoWith(t *testing.T, ratings Ratings, admins Admins, who, method, path, origin, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Cf-Access-Jwt-Assertion", "good-"+who)
	req.Header.Set("Content-Type", "application/json")
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	rec := httptest.NewRecorder()
	newMux(ratings, admins, slog.New(slog.DiscardHandler)).ServeHTTP(rec, req)
	return rec
}

func TestAdminChangesRefuseAnotherOriginOrABadRequest(t *testing.T) {
	tests := []struct {
		name, method, path, origin, body string
		want                             int
	}{
		{"no Origin", http.MethodPatch, "/v1/admin/tournaments/worlds", "", `{"visible": true}`, http.StatusForbidden},
		{"another site", http.MethodPatch, "/v1/admin/tournaments/worlds", "https://evil.example", `{"visible": true}`, http.StatusForbidden},
		{"an unknown tournament", http.MethodPatch, "/v1/admin/tournaments/nope", "https://ttac-admin.example", `{"visible": true}`, http.StatusNotFound},
		{"an unknown setting", http.MethodPatch, "/v1/admin/tournaments/worlds", "https://ttac-admin.example", `{"deleted": true}`, http.StatusBadRequest},
		{"nothing to change", http.MethodPatch, "/v1/admin/tournaments/worlds", "https://ttac-admin.example", `{}`, http.StatusBadRequest},
		{"nothing to change in a season", http.MethodPatch, "/v1/admin/tournaments/worlds/seasons/2025", "https://ttac-admin.example", `{}`, http.StatusBadRequest},
		{"a stage note without a stage", http.MethodPatch, "/v1/admin/tournaments/worlds/seasons/2025", "https://ttac-admin.example", `{"stage_notes": {"": "x"}}`, http.StatusBadRequest},
		{"a long stage note", http.MethodPatch, "/v1/admin/tournaments/worlds/seasons/2025", "https://ttac-admin.example", `{"stage_notes": {"Stage 1": "` + strings.Repeat("x", 2001) + `"}}`, http.StatusBadRequest},
		{"a long season note", http.MethodPatch, "/v1/admin/tournaments/worlds/seasons/2025", "https://ttac-admin.example", `{"note": "` + strings.Repeat("x", 2001) + `"}`, http.StatusBadRequest},
		{"a stage renamed to nothing", http.MethodPatch, "/v1/admin/tournaments/worlds/seasons/2025", "https://ttac-admin.example", `{"stage_labels": {"Stage 1": " "}}`, http.StatusBadRequest},
		{"a long stage name", http.MethodPatch, "/v1/admin/tournaments/worlds/seasons/2025", "https://ttac-admin.example", `{"stage_labels": {"Stage 1": "` + strings.Repeat("x", 65) + `"}}`, http.StatusBadRequest},
		{"stage names that swap", http.MethodPatch, "/v1/admin/tournaments/worlds/seasons/2025", "https://ttac-admin.example", `{"stage_labels": {"Stage 1": "Stage 2", "Stage 2": "Stage 1"}}`, http.StatusBadRequest},
		{"a move that changes which games count", http.MethodPatch, "/v1/admin/tournaments/worlds/seasons/2025", "https://ttac-admin.example", `{"move_to_tournament": "unranked"}`, http.StatusBadRequest},
		{"a season renamed to nothing", http.MethodPatch, "/v1/admin/tournaments/worlds/seasons/2025", "https://ttac-admin.example", `{"new_season": " "}`, http.StatusBadRequest},
		{"a long season label", http.MethodPatch, "/v1/admin/tournaments/worlds/seasons/" + strings.Repeat("x", 65), "https://ttac-admin.example", `{"note": "x"}`, http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeAdmins{}
			rec := adminDo(t, f, tt.method, tt.path, tt.origin, tt.body)
			if rec.Code != tt.want {
				t.Errorf("%s %s = %d %s, want %d", tt.method, tt.path, rec.Code, rec.Body, tt.want)
			}
			if len(f.settings)+len(f.notes)+len(f.audits) != 0 {
				t.Errorf("a refused change still changed something: %+v %q %q", f.settings, f.notes, f.audits)
			}
		})
	}
}

type countingReader struct {
	r    io.Reader
	read int
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.read += n
	return n, err
}

func TestRequestBodiesAreLimited(t *testing.T) {
	tests := []struct {
		name string
		body string
		want int
	}{
		{"a body over the limit", `{"name": "` + strings.Repeat("x", 2<<20) + `"}`, http.StatusRequestEntityTooLarge},
		{"bad JSON under the limit", `{"name": `, http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := &countingReader{r: strings.NewReader(tt.body)}
			req := httptest.NewRequest(http.MethodPost, "/v1/admin/tournaments", body)
			req.Header.Set("Cf-Access-Jwt-Assertion", "good-222222222222222222")
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Origin", "https://ttac-admin.example")
			rec := httptest.NewRecorder()

			newMux(&fakeRatings{}, &fakeAdmins{}, slog.New(slog.DiscardHandler)).ServeHTTP(rec, req)

			if rec.Code != tt.want {
				t.Errorf("POST %d bytes: code = %d %s, want %d", len(tt.body), rec.Code, rec.Body, tt.want)
			}
			if body.read > 1<<20+1 {
				t.Errorf("POST %d bytes: read %d, want at most the 1 MiB limit", len(tt.body), body.read)
			}
		})
	}
}

func TestAnAdminManagesOthersInAdmin(t *testing.T) {
	const site, owner = "https://ttac-admin.example", "111111111111111111"
	f := &fakeAdmins{}
	rec := adminDoAs(t, f, owner, http.MethodGet, "/v1/admin/admins", "", "")
	var got []AdminPerson
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK || len(got) != 1 || got[0].Name != "Owner" {
		t.Fatalf("GET admins = %d %s", rec.Code, rec.Body)
	}
	if rec := adminDoAs(t, f, owner, http.MethodPut, "/v1/admin/admins/100000000000000002", site, `{"name": "Dahlia", "role": "organiser"}`); rec.Code != http.StatusNoContent {
		t.Errorf("PUT another = %d %s, want 204", rec.Code, rec.Body)
	}
	if rec := adminDoAs(t, f, owner, http.MethodDelete, "/v1/admin/admins/100000000000000002", site, ""); rec.Code != http.StatusNoContent {
		t.Errorf("DELETE another = %d %s, want 204", rec.Code, rec.Body)
	}
	if want := []string{"set 100000000000000002 Dahlia organiser", "remove 100000000000000002"}; strings.Join(f.notes, "|") != strings.Join(want, "|") || len(f.audits) != 2 {
		t.Errorf("changes = %q, audits %q", f.notes, f.audits)
	}
}

func TestWhatEachLevelMayDoInAdmin(t *testing.T) {
	const site = "https://ttac-admin.example"
	const owner, admin, organiser, tester = "777777777777777777", "111111111111111111", "222222222222222222", "888888888888888888"
	leagueRules := `{"divisions": [{"name": "Gold", "tier": 1}], "super_gm": true, "record_min_games": 4}`
	tests := []struct {
		name, who, method, path, body string
		want                          int
	}{
		{"an owner enters admin", owner, http.MethodGet, "/v1/admin/me", "", http.StatusOK},
		{"an owner lists the admins", owner, http.MethodGet, "/v1/admin/admins", "", http.StatusOK},
		{"an owner sets a league's rules", owner, http.MethodPatch, "/v1/admin/tournaments/worlds", leagueRules, http.StatusNoContent},
		{"an admin lists the admins", admin, http.MethodGet, "/v1/admin/admins", "", http.StatusOK},
		{"an organiser enters admin", organiser, http.MethodGet, "/v1/admin/me", "", http.StatusOK},
		{"an organiser lists the admins", organiser, http.MethodGet, "/v1/admin/admins", "", http.StatusForbidden},
		{"an organiser lists community editions", organiser, http.MethodGet, "/v1/admin/community/editions", "", http.StatusOK},
		{"an organiser edits a community edition", organiser, http.MethodPatch, "/v1/admin/community/editions/race26", `{"visible": false}`, http.StatusNoContent},
		{"an organiser sets a league's rules", organiser, http.MethodPatch, "/v1/admin/tournaments/worlds", leagueRules, http.StatusNoContent},
		{"a tester enters admin", tester, http.MethodGet, "/v1/admin/me", "", http.StatusForbidden},
		{"a tester lists tournaments", tester, http.MethodGet, "/v1/admin/tournaments", "", http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := adminDoAs(t, &fakeAdmins{}, tt.who, tt.method, tt.path, site, tt.body)
			if rec.Code != tt.want {
				t.Errorf("%s %s = %d %s, want %d", tt.method, tt.path, rec.Code, rec.Body, tt.want)
			}
		})
	}
}

func TestAdminListChangesAreRefusedWhenTheyShouldBe(t *testing.T) {
	const site, owner, org = "https://ttac-admin.example", "111111111111111111", "222222222222222222"
	tests := []struct {
		name, who, method, path, body string
		want                          int
	}{
		{"an organiser lists", org, http.MethodGet, "/v1/admin/admins", "", http.StatusForbidden},
		{"an organiser promotes themselves", org, http.MethodPut, "/v1/admin/admins/" + org, `{"name": "Org", "role": "admin"}`, http.StatusForbidden},
		{"the last admin demotes themselves", owner, http.MethodPut, "/v1/admin/admins/" + owner, `{"name": "Owner", "role": "organiser"}`, http.StatusForbidden},
		{"the last admin removes themselves", owner, http.MethodDelete, "/v1/admin/admins/" + owner, "", http.StatusForbidden},
		{"no name", owner, http.MethodPut, "/v1/admin/admins/333333333333333333", `{"name": "", "role": "admin"}`, http.StatusBadRequest},
		{"an unknown role", owner, http.MethodPut, "/v1/admin/admins/333333333333333333", `{"name": "X", "role": "root"}`, http.StatusBadRequest},
		{"someone not in admin", owner, http.MethodDelete, "/v1/admin/admins/999999999999999999", "", http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeAdmins{}
			rec := adminDoAs(t, f, tt.who, tt.method, tt.path, site, tt.body)
			if rec.Code != tt.want {
				t.Errorf("%s %s = %d %s, want %d", tt.method, tt.path, rec.Code, rec.Body, tt.want)
			}
			if len(f.audits) != 0 || (tt.want != http.StatusNotFound && len(f.notes) != 0) {
				t.Errorf("a refused change still changed something: %q %q", f.notes, f.audits)
			}
		})
	}
}

func TestAnAdminRenamesThemselves(t *testing.T) {
	f := &fakeAdmins{}
	rec := adminDoAs(t, f, "111111111111111111", http.MethodPut, "/v1/admin/admins/111111111111111111", "https://ttac-admin.example",
		`{"name": "Owner, renamed", "role": "admin"}`)
	if rec.Code != http.StatusNoContent || len(f.audits) != 1 {
		t.Errorf("PUT self = %d %s, audits %q; want 204 and audited", rec.Code, rec.Body, f.audits)
	}
}

// deref is the string p points at, or "".
func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func TestARefusedAdminTokenIsLoggedWithItsReason(t *testing.T) {
	var logs bytes.Buffer
	req := httptest.NewRequest(http.MethodGet, "/v1/admin/me", nil)
	req.Header.Set("Cf-Access-Jwt-Assertion", "secret-token")
	rec := httptest.NewRecorder()
	newMux(&fakeRatings{}, &fakeAdmins{}, slog.New(slog.NewJSONHandler(&logs, nil))).ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
	if got := logs.String(); !strings.Contains(got, `"err":"bad token"`) || strings.Contains(got, "secret-token") {
		t.Errorf("log = %s, want the reason %q and not the token", got, "bad token")
	}
}
