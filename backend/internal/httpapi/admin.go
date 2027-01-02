// Admin routes: every request under /v1/admin/ carries a Cloudflare Access token that must verify,
// and the Discord id in it must be an admin or organiser. Here too: who is in admin, and the replies
// every admin route shares. Each resource's routes are in their own admin_*.go.

package httpapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"strings"
	"time"

	"ttacommunity/backend/internal/access"
	"ttacommunity/backend/internal/adminroles"
	"ttacommunity/backend/internal/blitz"
	"ttacommunity/backend/internal/store"
	"ttacommunity/backend/internal/twitch"
)

// adminPrefix is where the admin routes sit.
const adminPrefix = "/v1/admin/"

// Admins verifies who is calling admin, makes their changes, and records them: each area's part, together.
type Admins interface {
	AdminAccess
	TeamAdmin
	TournamentAdmin
	DataAdmin
	GameChangeAdmin
	BadgeAdmin
	RulesetAdmin
	RunAdmin
	CommunityAdmin
	BlitzAdmin
	SeedingAdmin
	MemberAdmin
	AccountAdmin
	ChallengeAdmin
	NostradamusAdmin
	NotificationAdmin
	RSSAdmin
	YouTubeAdmin
	BotAdmin
	MovieAdmin
	NewsAdmin
	FAQAdmin
	TwitchAdmin
	PulseAdmin
	InboxAdmin
	FeedbackAdmin
	FeatureAdmin
}

// PulseAdmin manages TTA Pulse seasons, pact violation reports and forfeit rulings.
type PulseAdmin interface {
	PulseSeasons(ctx context.Context) ([]store.PulseSeasonRow, error)
	CreatePulseSeason(ctx context.Context, in store.PulseSeasonInput) (store.PulseSeasonRow, error)
	UpdatePulseSeason(ctx context.Context, slug string, p store.PulseSeasonPatch) (store.PulseSeasonRow, error)
	PulsePactReports(ctx context.Context, state string) ([]store.PulsePactReportRow, error)
	ResolvePulsePactReport(ctx context.Context, reportID int64, decision, forfeitPlayerName string, forfeitTeam *int, note string, at time.Time) error
	ListAdminPulseTeams(ctx context.Context) ([]store.AdminPulseTeam, error)
	ResetAdminPulseTeamName(ctx context.Context, playerA, playerB string, lockRenames bool, now time.Time, rng *rand.Rand) (store.AdminPulseTeam, error)
	ListAdminPulseBlocks(ctx context.Context) ([]store.AdminPulseBlock, error)
	DeleteAdminPulseBlock(ctx context.Context, memberID int64) (string, error)
}

// MovieAdmin manages YouTube creator channels and video visibility, and starts the Movies job.
type MovieAdmin interface {
	AdminMovies(ctx context.Context) (store.AdminMoviesState, error)
	AddMovieChannel(ctx context.Context, channelID, name string, player *string, includeAll bool, now time.Time) (store.AdminVideoChannel, error)
	UpdateMovieChannel(ctx context.Context, channelID string, name *string, player *string, clearPlayer bool, includeAll *bool) error
	DeleteMovieChannel(ctx context.Context, channelID string) error
	SetMovieVideoOverride(ctx context.Context, videoID string, override *bool) error
	SetVideoTagging(ctx context.Context, videoID string, vt store.VideoTagging, now time.Time) error
	LinkWaitingVideos(ctx context.Context) (checked, linked int, err error)
	ResolveMovieChannel(ctx context.Context, raw string) (string, error)
	// StartMovieJob starts the Movies job for channelID alone, or every channel when empty, and returns the
	// Job's name: store.ErrNoChannel when channelID is not linked, enginejob.ErrRunning while one is going,
	// enginejob.ErrNotSetUp when no Movies CronJob is set up here.
	StartMovieJob(ctx context.Context, channelID string) (string, error)
	// MovieJobGoing reports whether a Movies Job has not finished: enginejob.ErrNotSetUp as StartMovieJob.
	MovieJobGoing(ctx context.Context) (bool, error)
	// StartSync starts a sync with CGE's API now and returns the Job's name: enginejob.ErrRunning while one is
	// going, enginejob.ErrNotSetUp when no sync CronJob is set up here.
	StartSync(ctx context.Context) (string, error)
	// SyncGoing reports whether a sync's Job has not finished: enginejob.ErrNotSetUp as StartSync.
	SyncGoing(ctx context.Context) (bool, error)
	// StartSignUpsFetch starts a sync that reads only the sign-ups, as StartSync starts a whole one: of the
	// tournament alone when it is not 0, and of its stage's players when that is not 0.
	StartSignUpsFetch(ctx context.Context, tournament, stage int) (string, error)
	// CGESignUpTournaments lists every tournament of CGE's whose stages were listed, with its latest stage.
	CGESignUpTournaments(ctx context.Context) ([]store.CGESignUpTournament, error)
	// CGESignUpStages returns the tournament and its stages, the latest first; false when we hold none.
	CGESignUpStages(ctx context.Context, tournament int) (store.CGESignUpTournament, []store.CGESignUpCounts, bool, error)
	// CGESignUpPlayers returns the stage's players in CGE's order, with their timeouts at now; false when they were never read.
	CGESignUpPlayers(ctx context.Context, tournament, stage int, now time.Time) (store.CGESignUpPlayers, bool, error)
}

// TwitchAdmin is the Twitch streamers whose streams are posted: the feeds, and Twitch's side of them, looking a
// streamer up and subscribing to their events, which answer ErrTwitchNotSetUp when Twitch is not set up here.
type TwitchAdmin interface {
	TwitchFeeds(ctx context.Context) ([]store.TwitchFeed, error)
	TwitchFeed(ctx context.Context, id int64) (store.TwitchFeed, error)
	AddTwitchFeed(ctx context.Context, login, userID, displayName string, now time.Time) (int64, error)
	SetTwitchFeedPaused(ctx context.Context, id int64, paused bool) error
	RemoveTwitchFeed(ctx context.Context, id int64) error
	SetTwitchSubscription(ctx context.Context, feed int64, typ, id, status string, now time.Time) error
	TwitchUser(ctx context.Context, login string) (twitch.User, error)
	SubscribeTwitch(ctx context.Context, typ, userID string) (twitch.Subscription, error)
	UnsubscribeTwitch(ctx context.Context, id string) error
}

// NotificationAdmin is the webhooks notifications are posted to, and a test post to one.
type NotificationAdmin interface {
	NotificationEndpoints(ctx context.Context) ([]store.NotificationEndpoint, error)
	NotificationEndpoint(ctx context.Context, id int64) (store.NotificationEndpoint, error)
	AddNotificationEndpoint(ctx context.Context, e store.NotificationEndpoint, now time.Time) (int64, error)
	SetNotificationEndpoint(ctx context.Context, e store.NotificationEndpoint) error
	RemoveNotificationEndpoint(ctx context.Context, id int64) error
	// PostTestNotification posts notify.TestText to e: a *notify.RefusedError when Discord refuses it.
	PostTestNotification(ctx context.Context, e store.NotificationEndpoint) error
}

// BotAdmin is the Discord bot's commands' saved settings, when they were registered, and its application's id (""
// when none is set up here).
type BotAdmin interface {
	DiscordCommands(ctx context.Context) ([]store.CommandSettings, error)
	SetDiscordCommand(ctx context.Context, c store.CommandSettings) error
	BotRegistration(ctx context.Context) (store.BotRegistration, error)
	DiscordAppID() string
}

// RSSAdmin is the RSS and Atom feeds whose new items are posted to Discord.
type RSSAdmin interface {
	RSSFeeds(ctx context.Context) ([]store.RSSFeed, error)
	AddRSSFeed(ctx context.Context, url string, now time.Time) (int64, error)
	SetRSSFeed(ctx context.Context, id int64, paused bool) error
	RemoveRSSFeed(ctx context.Context, id int64) error
}

// YouTubeAdmin is the YouTube Live feed, which posts Movies' channels' live streams to Discord.
type YouTubeAdmin interface {
	YouTubeFeeds(ctx context.Context) ([]store.YouTubeFeed, error)
	AddYouTubeFeed(ctx context.Context, now time.Time) (int64, error)
	SetYouTubeFeedPaused(ctx context.Context, id int64, paused bool) error
	RemoveYouTubeFeed(ctx context.Context, id int64) error
}

// AdminAccess is what every admin route shares: who is calling, the transaction a change runs in, and its audit.
type AdminAccess interface {
	Verify(ctx context.Context, token string) (access.Identity, error)
	// Admin is the person on admin's list, or store.ErrNotAdmin.
	Admin(ctx context.Context, discordID string) (store.Admin, error)
	// ServerRoles is the Discord server whose roles let people in, or nil when admin's list does.
	ServerRoles() ServerRoles
	// SeenByRole records a person their Discord role lets in, for the audit log to name; ForgetRole removes the
	// record of one it no longer does.
	SeenByRole(ctx context.Context, a store.Admin) error
	ForgetRole(ctx context.Context, discordID string) error
	// Audit records a change; it runs inside Change, so the audit row commits with the change or not at all.
	Audit(ctx context.Context, discordID, action, target string, detail any) error
	// Change runs fn in one transaction, given Admins whose writes are in it, committed only when fn returns nil.
	Change(ctx context.Context, fn func(tx Admins) error) error
	// AllowedOrigin is the admin site's origin, the only one a change may come from.
	AllowedOrigin() string
}

// TeamAdmin is who may use admin, with which role, and the audit log of what they did.
type TeamAdmin interface {
	Admins(ctx context.Context) ([]store.Admin, error)
	AuditLog(ctx context.Context, filter store.AuditFilter, page int) (store.AuditPage, error)
	SetAdmin(ctx context.Context, a store.Admin) error
	RemoveAdmin(ctx context.Context, discordID string) error
}

// TournamentAdmin is the tournament catalogue: tournaments, their seasons and groups.
type TournamentAdmin interface {
	TournamentRows(ctx context.Context) ([]store.AdminTournamentRow, error)
	Tournament(ctx context.Context, slug string) (store.AdminTournament, error)
	SeasonResults(ctx context.Context, slug, season string) (store.SeasonResults, error)
	// ChangeTournament sets every part of a change in one transaction: a refused part changes nothing.
	ChangeTournament(ctx context.Context, slug string, c store.TournamentChange) error
	// ChangeSeason sets every part of a season change in one transaction: a refused part changes nothing.
	ChangeSeason(ctx context.Context, slug, season string, c store.SeasonChange) error
	CreateGroup(ctx context.Context, g store.Group) (string, error)
	// CardLists are the lists of cards the site shows, each in its order; SetCardOrder orders one.
	CardLists(ctx context.Context) ([]store.CardList, error)
	SetCardOrder(ctx context.Context, group string, cards []string) error
	CreateTournament(ctx context.Context, name, kind, description string) (string, error)
	RemoveTournament(ctx context.Context, slug string) error
	AddSeason(ctx context.Context, slug, label string) error
	RemoveSeason(ctx context.Context, slug, label string) error
}

// DataAdmin is the data as a whole: its summary, the standings check and the export.
type DataAdmin interface {
	DataSummary(ctx context.Context) (store.DataSummary, error)
	// NewestCGESync returns the newest sync with CGE's API recorded, and false when none ever was.
	NewestCGESync(ctx context.Context) (store.CGESyncState, bool, error)
	CheckStandings(ctx context.Context) (store.StandingsCheck, error)
	// ExportZip writes every input table, as the load job's export, as a zip to w.
	ExportZip(ctx context.Context, w io.Writer) error
	ImportGameCards(ctx context.Context, games []store.ImportGameCardsInput, dryRun, overwrite bool) (store.GameCardsImportResult, error)
	UpdateCardSprite(ctx context.Context, spriteID int64, cardID string) (store.CardSprite, error)
	DeleteCardSprite(ctx context.Context, spriteID int64) error
}

// BadgeAdmin is the badges and the players' titles set by hand.
type BadgeAdmin interface {
	Badges(ctx context.Context) ([]store.Badge, error)
	AddBadge(ctx context.Context, b store.Badge) (int64, error)
	SetBadge(ctx context.Context, b store.Badge) error
	RemoveBadge(ctx context.Context, id int64) error
	TitleOverrides(ctx context.Context) ([]store.TitleOverride, error)
	SetTitle(ctx context.Context, o store.TitleOverride) error
	ClearTitle(ctx context.Context, name string) error
}

// RulesetAdmin is the rulesets podiums are worked out by.
type RulesetAdmin interface {
	Rulesets(ctx context.Context) ([]store.Ruleset, error)
	AddRuleset(ctx context.Context, r store.Ruleset) (int64, error)
	SetRuleset(ctx context.Context, r store.Ruleset) error
	RemoveRuleset(ctx context.Context, id int64) error
}

// RunAdmin is the rating runs and the engine that makes them.
type RunAdmin interface {
	Runs(ctx context.Context) ([]store.AdminRun, error)
	SetRunProtected(ctx context.Context, run int64, protected bool) error
	// StartDeleteRun marks a run for deletion; DeleteRun then removes it, in the background.
	StartDeleteRun(ctx context.Context, run int64, engineGoing bool) error
	DeleteRun(ctx context.Context, run int64) error
	RunsMarkedForDeletion(ctx context.Context) ([]int64, error)
	Publish(ctx context.Context, run int64) error
	// PrewarmPlayerPages loads a run's player pages into the database's memory and returns the blocks loaded.
	PrewarmPlayerPages(ctx context.Context, run int64) (int64, error)
	RunChanges(ctx context.Context, run, before int64) (store.RunChanges, error)
	// StartRun starts the engine now, on every ranking, and returns its Job's name, or enginejob.ErrRunning or ErrNotSetUp.
	StartRun(ctx context.Context) (string, error)
	// StopRun stops the engine's unfinished Jobs and returns their names, or enginejob.ErrNotRunning or ErrNotSetUp.
	StopRun(ctx context.Context) ([]string, error)
	// EngineGoing reports whether an engine Job has not finished, or returns enginejob.ErrNotSetUp.
	EngineGoing(ctx context.Context) (bool, error)
}

// CommunityAdmin is the community leaderboard's editions.
type CommunityAdmin interface {
	AdminCommunityEditions(ctx context.Context) ([]store.CommunityEdition, error)
	SetCommunityEdition(ctx context.Context, slug string, c store.CommunityEditionChange) error
	CreateCommunityEdition(ctx context.Context, e store.CommunityEdition) error
}

// BlitzAdmin is running a blitz tournament's edition: its format, entrants, rounds and results.
type BlitzAdmin interface {
	BlitzEditions(ctx context.Context) ([]store.BlitzEditionRow, error)
	BlitzEdition(ctx context.Context, slug, edition string) (store.BlitzEdition, error)
	SetBlitzFormat(ctx context.Context, slug, edition string, f store.BlitzFormat) error
	// AddBlitzEntrants adds every entrant or none, and returns their ids in order.
	AddBlitzEntrants(ctx context.Context, slug, edition string, entrants []store.BlitzEntrant) ([]int64, error)
	SetBlitzEntrant(ctx context.Context, slug, edition string, id int64, c store.BlitzEntrantChange) error
	// People finds up to limit members and ratings players whose name holds q, best first; BlitzCandidates those
	// of them not in the edition.
	People(ctx context.Context, q string, limit int) ([]store.Candidate, error)
	BlitzCandidates(ctx context.Context, slug, edition, q string, limit int) ([]store.Candidate, error)
	RemoveBlitzEntrant(ctx context.Context, slug, edition string, id int64, now time.Time) error
	// SignUpsOf, PendingSignUps, SetSignUps, AcceptSignUp and RemoveSignUp are a tournament's sign-ups: reading them
	// and those waiting for a link, opening or closing them, and entering or removing one waiting. WaitingList,
	// RemoveFromWaitingList and SwapInWaiting are its waiting list: reading it, taking a member off, and swapping one
	// in for an entrant.
	SignUpsOf(ctx context.Context, slug, edition string) (store.SignUps, error)
	PendingSignUps(ctx context.Context, slug, edition string) ([]store.PendingSignUp, error)
	SetSignUps(ctx context.Context, slug, edition string, s store.SignUps, now time.Time) error
	AcceptSignUp(ctx context.Context, slug, edition string, id int64, now time.Time) error
	RemoveSignUp(ctx context.Context, slug, edition string, id int64) error
	WaitingList(ctx context.Context, slug, edition string) ([]store.WaitingPlayer, error)
	UnconfirmedOnCGE(ctx context.Context, slug, edition string) ([]store.UnconfirmedPlayer, error)
	RemoveFromWaitingList(ctx context.Context, slug, edition string, member int64) error
	SwapInWaiting(ctx context.Context, slug, edition string, out, member int64, now time.Time) error
	// SkipBlitzRound has an entrant sit out the next Swiss round and returns its number; UnskipBlitzRound undoes a
	// skip of a round not yet published.
	SkipBlitzRound(ctx context.Context, slug, edition string, id int64) (int, error)
	UnskipBlitzRound(ctx context.Context, slug, edition string, id int64) error
	// AddBlitzRound makes the edition's next round as a draft and returns it with its ids and number.
	AddBlitzRound(ctx context.Context, slug, edition string, r store.BlitzRound) (store.BlitzRound, error)
	SetBlitzRoundMatches(ctx context.Context, slug, edition string, roundID int64, matches []store.BlitzMatch) error
	PublishBlitzRound(ctx context.Context, slug, edition string, roundID int64) error
	DeleteBlitzRound(ctx context.Context, slug, edition string, roundID int64) error
	// SwapBlitzOpponents gives each seed joining a stepladder's draft round the other's opponent.
	SwapBlitzOpponents(ctx context.Context, slug, edition string, roundID int64) error
	// ReplaceBlitzPlayer puts an active entrant not in the knockout round in the place of a player who dropped.
	ReplaceBlitzPlayer(ctx context.Context, slug, edition string, roundID, matchID, out, in int64) error
	// RecordBlitzGame records or corrects a game of a match; RecordBlitzRuling decides the match by ruling.
	RecordBlitzGame(ctx context.Context, slug, edition string, matchID int64, number int, g store.BlitzGame) error
	RecordBlitzRuling(ctx context.Context, slug, edition string, matchID int64, result, reason string) error
	// SetBlitzRoundBestOf sets whether a knockout round's matches may be best of 3; SetBlitzMatchBestOf sets one
	// match's games.
	SetBlitzRoundBestOf(ctx context.Context, slug, edition string, roundID int64, bestOf int) error
	SetBlitzMatchBestOf(ctx context.Context, slug, edition string, matchID int64, games int) error
	// ResetBlitzResult and ResetBlitzRound undo a match's or the latest round's results, games and all;
	// ResetBlitzEdition starts the edition again from its entrants.
	ResetBlitzResult(ctx context.Context, slug, edition string, matchID int64) error
	ResetBlitzRound(ctx context.Context, slug, edition string, roundID int64) error
	ResetBlitzEdition(ctx context.Context, slug, edition string) error
	// AddBlitzOrganiser and RemoveBlitzOrganiser change who the edition's Discord threads tell players to ping;
	// SetBlitzRoundDeadline sets the deadline a round's threads give.
	AddBlitzOrganiser(ctx context.Context, slug, edition string, member int64) error
	RemoveBlitzOrganiser(ctx context.Context, slug, edition string, member int64) error
	SetBlitzRoundDeadline(ctx context.Context, slug, edition string, roundID int64, at time.Time, zone string) error
	// SetBlitzPoints sets what each outcome of the edition is worth.
	SetBlitzPoints(ctx context.Context, slug, edition string, points blitz.Scoring) error
	// SetBlitzThreadText replaces what the edition's thread messages say; ResetBlitzThreadText puts back the default.
	SetBlitzThreadText(ctx context.Context, slug, edition string, t store.BlitzThreadText) error
	// BlitzCGEChoices returns the CGE tournament the edition takes its players from (nil for none) and the ones it can
	// take; LinkBlitzCGE links it to one of them, or to none.
	BlitzCGEChoices(ctx context.Context, slug, edition string) (*int, []store.CGEChoice, error)
	LinkBlitzCGE(ctx context.Context, slug, edition string, cge *int) error
	ResetBlitzThreadText(ctx context.Context, slug, edition string) error
	// SetBlitzPairing sets how the edition's Swiss rounds are paired.
	SetBlitzPairing(ctx context.Context, slug, edition string, p store.BlitzPairing) error
	// SetBlitzStartingRanks gives the entries named their starting ranks, the others' kept, and records what fixed them.
	SetBlitzStartingRanks(ctx context.Context, slug, edition string, ranks map[int64]int, fixedBy string) error
}

// SeedingAdmin reads the players an organiser names to seed, or those who joined a stage on CGE.
type SeedingAdmin interface {
	SeedingPlayers(ctx context.Context, names []string, tournament string, now time.Time) (store.SeedingPlayers, error)
	// SeedingSignUps reads those who joined a stage of CGE's; false when its players were never read.
	SeedingSignUps(ctx context.Context, cgeTournament, stage int, tournament string, now time.Time) (store.SeedingPlayers, bool, error)
}

// MemberAdmin is the community's members: listed, added (returning the id), changed, banned and unbanned, removed.
type MemberAdmin interface {
	Members(ctx context.Context) ([]store.Member, error)
	AddMember(ctx context.Context, m store.Member) (int64, error)
	SetMember(ctx context.Context, id int64, c store.MemberChange) error
	BanMember(ctx context.Context, id int64, reason string) error
	UnbanMember(ctx context.Context, id int64) error
	RemoveMember(ctx context.Context, id int64) error
}

// AccountAdmin is players' accounts: listed with their ways in, an account unlinked from its member or removed.
type AccountAdmin interface {
	Accounts(ctx context.Context) ([]store.AccountRow, error)
	UnlinkAccount(ctx context.Context, account int64) error
	RemoveAccount(ctx context.Context, account int64) error
}

// ChallengeAdmin is the challenge entries: every one listed, newest first; one changed; a name's merged into another
// name or a member.
type ChallengeAdmin interface {
	ChallengeEntriesForAdmin(ctx context.Context) ([]store.AdminChallengeEntry, error)
	SetChallengeEntry(ctx context.Context, id int64, c store.ChallengeEntryChange) error
	MergeChallengeName(ctx context.Context, from, to string) (store.ChallengeNameMerged, error)
}

// ServerRoles is a Discord server whose roles make people admins and organisers: one person as it has them
// (their role "" for neither) and whether they are in it at all, and everyone its roles let in, by name.
type ServerRoles interface {
	Of(ctx context.Context, discordID string) (adminroles.Person, bool, error)
	Everyone(ctx context.Context) ([]adminroles.Person, error)
}

// errRoleUnknown means Discord could not say what role a person holds.
var errRoleUnknown = errors.New("the person's Discord role could not be read")

// signedIn returns the admin or organiser a verified person is: where a Discord server's roles let people in,
// what their role there makes them, under the name they go by there, and otherwise who admin's list says. It
// returns store.ErrNotAdmin for neither, and errRoleUnknown when Discord cannot say: the list is no way round.
func signedIn(ctx context.Context, admins Admins, id access.Identity, log *slog.Logger) (store.Admin, error) {
	roles := admins.ServerRoles()
	if roles == nil {
		return admins.Admin(ctx, id.DiscordID)
	}
	p, inServer, err := roles.Of(ctx, id.DiscordID)
	if err != nil {
		log.Warn("reading a Discord role failed", "err", err)
		return store.Admin{}, errRoleUnknown
	}
	if !inServer || p.Role == "" {
		if err := admins.ForgetRole(ctx, id.DiscordID); err != nil {
			return store.Admin{}, err
		}
		return store.Admin{}, store.ErrNotAdmin
	}
	a := store.Admin{DiscordID: id.DiscordID, Name: p.Name, Role: p.Role}
	if a.Name == "" {
		a.Name = "Discord " + id.DiscordID
	}
	return a, admins.SeenByRole(ctx, a)
}

type adminKey struct{}

// adminGate lets a request under adminPrefix through only for a verified admin or organiser (signedIn),
// whom it puts in the context. With admins nil, every admin request is refused.
func adminGate(next http.Handler, admins Admins, log *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", cacheNone)
		if admins == nil {
			writeError(w, http.StatusUnauthorized, "admin is not configured")
			return
		}
		id, err := admins.Verify(r.Context(), r.Header.Get("Cf-Access-Jwt-Assertion"))
		if err != nil {
			log.Info("admin token refused", "err", err)
			writeError(w, http.StatusUnauthorized, "sign in through ttac-admin")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead &&
			(admins.AllowedOrigin() == "" || r.Header.Get("Origin") != admins.AllowedOrigin()) {
			log.Info("admin change refused: not from the admin site")
			writeError(w, http.StatusForbidden, "changes come only from the admin site")
			return
		}
		a, err := signedIn(r.Context(), admins, id, log)
		if errors.Is(err, store.ErrNotAdmin) {
			log.Info("admin refused: not an admin or organiser")
			writeError(w, http.StatusForbidden, "not an admin or organiser")
			return
		}
		if errors.Is(err, errRoleUnknown) {
			log.Info("admin refused: the Discord role could not be read")
			writeError(w, http.StatusServiceUnavailable, "your role in the Discord server could not be checked; try again in a minute")
			return
		}
		if err != nil {
			log.Error("reading an admin failed", "request_id", requestID(r.Context()), "err", err)
			serverError(w, r)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), adminKey{}, a)))
	})
}

// adminFrom returns the admin the gate verified for this request.
func adminFrom(ctx context.Context) (store.Admin, bool) {
	a, ok := ctx.Value(adminKey{}).(store.Admin)
	return a, ok
}

// routeAdmin sends admin paths through the gate, and every other path to public.
func routeAdmin(public, admin http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, adminPrefix) {
			admin.ServeHTTP(w, r)
			return
		}
		public.ServeHTTP(w, r)
	})
}

func (s *server) GetAdminMe(ctx context.Context, _ GetAdminMeRequestObject) (GetAdminMeResponseObject, error) {
	a, ok := adminFrom(ctx)
	if !ok {
		return nil, errors.New("admin route reached without the gate")
	}
	return GetAdminMe200JSONResponse{
		Body:    AdminMe{Name: a.Name, Role: Role(a.Role), RolesFromDiscord: s.admins.ServerRoles() != nil},
		Headers: GetAdminMe200ResponseHeaders{CacheControl: cacheNone},
	}, nil
}

func forbidden(msg string) ForbiddenJSONResponse {
	return ForbiddenJSONResponse{Body: Error{Error: msg}, Headers: ForbiddenResponseHeaders{CacheControl: cacheNone}}
}

// adminOnly returns the signed-in admin, or ok false when they are an organiser.
func adminOnly(ctx context.Context) (store.Admin, bool, error) {
	a, ok := adminFrom(ctx)
	if !ok {
		return store.Admin{}, false, errors.New("admin route reached without the gate")
	}
	return a, a.Role == store.RoleAdmin, nil
}

func (s *server) GetAdminAdmins(ctx context.Context, _ GetAdminAdminsRequestObject) (GetAdminAdminsResponseObject, error) {
	_, ok, err := adminOnly(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return GetAdminAdmins403JSONResponse{forbidden("only admins manage admin")}, nil
	}
	var out []AdminPerson
	if roles := s.admins.ServerRoles(); roles != nil {
		people, err := roles.Everyone(ctx)
		if err != nil {
			s.log.Warn("listing the Discord server's roles failed", "err", err)
			return GetAdminAdmins503JSONResponse{unavailable503("Discord did not say who holds the roles; try again in a minute")}, nil
		}
		out = make([]AdminPerson, len(people))
		for i, p := range people {
			out[i] = AdminPerson{DiscordId: p.DiscordID, Name: p.Name, Role: Role(p.Role)}
		}
	} else {
		list, err := s.admins.Admins(ctx)
		if err != nil {
			return nil, err
		}
		out = make([]AdminPerson, len(list))
		for i, a := range list {
			out[i] = AdminPerson{DiscordId: a.DiscordID, Name: a.Name, Role: Role(a.Role)}
		}
	}
	return GetAdminAdmins200JSONResponse{Body: out, Headers: GetAdminAdmins200ResponseHeaders{CacheControl: cacheNone}}, nil
}

// rolesDecide is the refusal of a change to admin's list where a Discord server's roles let people in.
const rolesDecide = "roles in the Discord server decide who is in admin here; give or remove the role there"

func (s *server) PutAdminAdmin(ctx context.Context, req PutAdminAdminRequestObject) (PutAdminAdminResponseObject, error) {
	me, ok, err := adminOnly(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return PutAdminAdmin403JSONResponse{forbidden("only admins manage admin")}, nil
	}
	if s.admins.ServerRoles() != nil {
		return PutAdminAdmin403JSONResponse{forbidden(rolesDecide)}, nil
	}
	b := req.Body
	if b == nil || b.Name == "" || len(b.Name) > 64 || !b.Role.Valid() {
		return PutAdminAdmin400JSONResponse{BadRequestJSONResponse{Body: Error{Error: "a name and a role (admin or organiser)"}, Headers: BadRequestResponseHeaders{CacheControl: cacheNone}}}, nil
	}
	err = s.admins.Change(ctx, func(tx Admins) error {
		if err := tx.SetAdmin(ctx, store.Admin{DiscordID: req.DiscordId, Name: b.Name, Role: string(b.Role)}); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "admin.set", req.DiscordId, b)
	})
	if errors.Is(err, store.ErrLastAdmin) {
		return PutAdminAdmin403JSONResponse{forbidden("admin must keep at least one admin; make someone else admin first")}, nil
	}
	if err != nil {
		return nil, err
	}
	return PutAdminAdmin204Response{}, nil
}

func (s *server) DeleteAdminAdmin(ctx context.Context, req DeleteAdminAdminRequestObject) (DeleteAdminAdminResponseObject, error) {
	me, ok, err := adminOnly(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return DeleteAdminAdmin403JSONResponse{forbidden("only admins manage admin")}, nil
	}
	if s.admins.ServerRoles() != nil {
		return DeleteAdminAdmin403JSONResponse{forbidden(rolesDecide)}, nil
	}
	err = s.admins.Change(ctx, func(tx Admins) error {
		if err := tx.RemoveAdmin(ctx, req.DiscordId); err != nil {
			return err
		}
		return tx.Audit(ctx, me.DiscordID, "admin.remove", req.DiscordId, map[string]any{})
	})
	if errors.Is(err, store.ErrLastAdmin) {
		return DeleteAdminAdmin403JSONResponse{forbidden("admin must keep at least one admin; make someone else admin first")}, nil
	}
	if errors.Is(err, store.ErrNotAdmin) {
		return DeleteAdminAdmin404JSONResponse{NotFoundJSONResponse{Body: Error{Error: "not in admin"}, Headers: NotFoundResponseHeaders{CacheControl: cacheNone}}}, nil
	}
	if err != nil {
		return nil, err
	}
	return DeleteAdminAdmin204Response{}, nil
}

func badRequest400(msg string) BadRequestJSONResponse {
	return BadRequestJSONResponse{Body: Error{Error: msg}, Headers: BadRequestResponseHeaders{CacheControl: cacheNone}}
}

func notFound404(msg string) NotFoundJSONResponse {
	return NotFoundJSONResponse{Body: Error{Error: msg}, Headers: NotFoundResponseHeaders{CacheControl: cacheNone}}
}

func unavailable503(msg string) UnavailableJSONResponse {
	return UnavailableJSONResponse{Body: Error{Error: msg}, Headers: UnavailableResponseHeaders{CacheControl: cacheNone}}
}

func conflict409(msg string) ConflictJSONResponse {
	return ConflictJSONResponse{Body: Error{Error: msg}, Headers: ConflictResponseHeaders{CacheControl: cacheNone}}
}
