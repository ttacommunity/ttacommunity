// What the public routes read: Ratings, made of each route file's reads.
package httpapi

import (
	"context"
	"time"

	"ttacommunity/backend/internal/challenges"
	"ttacommunity/backend/internal/pulse"
	"ttacommunity/backend/internal/store"
)

// Ratings is what the public ratings routes read: each route file's reads, together.
type Ratings interface {
	RunReads
	BoardReads
	PlayerReads
	YearReads
	AnalysisReads
	TournamentReads
	CatalogueReads
	BlitzReads
	ChallengeReads
	MovieReads
	NewsReads
	FAQReads
	MyStatsReads
	NostradamusReads
	DiscordReads
	PulseReads
	FeatureReads
	CurrentTournamentReads
}

// PulseReads are pulse.go's public reads: active season, aggregate slot counts, recent matches, seasons, leaderboards and stats.
type PulseReads interface {
	PulseState(ctx context.Context, at time.Time) (store.PulsePublicState, bool, error)
	PulseMatches(ctx context.Context, seasonSlug, mode string, limit int, asOf time.Time) ([]store.PulseMatchRow, error)
	PulseMatchesPage(ctx context.Context, filter store.PulseMatchFilter, asOf time.Time) (store.PulseMatchPage, error)
	PulseMatchByID(ctx context.Context, id int64, asOf time.Time) (store.PulseMatchRow, bool, error)
	PulseSeasons(ctx context.Context) ([]store.PulseSeasonRow, error)
	PulsePlayers(ctx context.Context) ([]string, error)
	PulseLeaderboard(ctx context.Context, seasonSlug, mode string, asOf time.Time) (store.PulseLeaderboard, error)
	PulseStats(ctx context.Context, asOf time.Time) (store.PulseStats, error)
	PulsePlayerAchievements(ctx context.Context, name string, asOf time.Time) ([]pulse.Achievement, error)
	PulseSeasonAchievements(ctx context.Context, slug string, asOf time.Time) (store.PulseSeasonAwards, error)
	UnseenPulseAchievements(ctx context.Context, playerName string, seenAt *time.Time, asOf time.Time) (int, error)
}

// DiscordReads are the reads only the Discord bot makes (discord.go).
type DiscordReads interface {
	UpsetPairs(ctx context.Context, run int64, format int) (time.Time, time.Time, []store.UpsetPair, error)
}

// MovieReads are movies.go's reads: active YouTube creators and non-hidden videos.
type MovieReads interface {
	Movies(ctx context.Context, q store.MoviesQuery) (store.MoviesFeed, error)
	GameCandidates(ctx context.Context, q store.GameCandidatesQuery) ([]store.GameCandidate, error)
}

// ChallengeReads are challenges.go's reads: the challenges, every entry not hidden, and the weekly challenge.
type ChallengeReads interface {
	Challenges(ctx context.Context) ([]store.ChallengeRow, error)
	ChallengeEntries(ctx context.Context) ([]store.ChallengeEntry, error)
	ChallengeWeeks(ctx context.Context) ([]challenges.Week, error)
}

// BlitzReads are the site's blitz tournament reads: the shown editions, and one with its active entrants.
type BlitzReads interface {
	BlitzEditions(ctx context.Context) ([]store.BlitzEditionRow, error)
	BlitzEdition(ctx context.Context, slug, edition string) (store.BlitzEdition, error)
	// BlitzCGEGame reads where a match's latest game on CGE stands, nil before anyone was ready for one.
	BlitzCGEGame(ctx context.Context, match int64, now time.Time) (*store.BlitzCGEGame, error)
}

// RunReads are the reads every area shares: whether the database answers, the run the site shows, a run's last game.
type RunReads interface {
	Ping(ctx context.Context) error
	CurrentRun(ctx context.Context, ranking ...string) (store.PublishedRun, error)
	RunLastGame(ctx context.Context, run int64) (*time.Time, error)
	RunListDay(ctx context.Context, run int64) (*time.Time, error)
	ListDates(ctx context.Context, run int64) (published, corrected *time.Time, err error)
}

// BoardReads are the leaderboard's reads, here and in csv.go.
type BoardReads interface {
	Leaderboard(ctx context.Context, run int64, model string, format int) ([]store.LeaderboardRow, error)
	History(ctx context.Context, run int64, model string, format int, window string) (time.Time, []store.HistoryRow, error)
}

// PlayerReads are player.go's reads.
type PlayerReads interface {
	Player(ctx context.Context, run int64, name string) (store.Player, error)
	PlayerIn(ctx context.Context, run int64, name string, models []string) (store.Player, error)
	PlayerHistory(ctx context.Context, run int64, name string, format int) (string, []store.HistoryPoint, error)
	MonthEnds(ctx context.Context, run, player int64, model string, format int, through time.Time) ([]store.MonthEnd, error)
	PlayerMatches(ctx context.Context, run int64, name string, format, page int, rated, unrated bool, cardID string) (string, store.MatchPage, error)
	RatingsOf(ctx context.Context, run int64, model string, format int, names []string) (map[string]store.Rated, error)
	HistoricalRatingsOf(ctx context.Context, run int64, model string, format int, at []store.PlayerAt) (map[store.PlayerAt]store.Rated, error)
	HiddenNames(ctx context.Context, names []string) (map[string]bool, error)
	PlayerRivals(ctx context.Context, run int64, name string, format int, rated, unrated bool) (string, []store.Rival, error)
	HeadToHead(ctx context.Context, run int64, names []string, format int) ([]string, []store.Pair, error)
	PlayerCareer(ctx context.Context, run int64, name string, format int, model string) (string, []store.CareerYear, *store.CareerPeak, error)
	Versus(ctx context.Context, run int64, name, other string, rated, unrated bool) (string, string, []store.PlayerMatch, error)
	PlayerMatrix(ctx context.Context, run int64, name string, format int, year *int) (string, []store.MatrixCell, error)
	PlayerSeats(ctx context.Context, run int64, name string, rated, unrated bool) (store.PlayerSeatStats, error)
	GameCards(ctx context.Context, gameID int64) (store.GameCards, error)
	CardStats(ctx context.Context, f store.CardStatsFilter) (store.CardStatsResult, error)
	CardDetail(ctx context.Context, cardID string, withIDs []string, f store.CardStatsFilter, page int) (store.CardDetailResult, error)
	CardSprites(ctx context.Context) ([]store.CardSprite, error)
	AdminReplayCodesPreview(ctx context.Context, f store.ReplayCodesFilter) (store.ReplayCodesPreview, error)
	AdminReplayCodesList(ctx context.Context, f store.ReplayCodesFilter) ([]string, error)
}

// YearReads are year.go's reads, and csv.go's for one year.
type YearReads interface {
	YearBoard(ctx context.Context, run int64, year int, model string, format int) (store.YearBoard, error)
	Years(ctx context.Context, run int64) ([]store.Year, error)
}

// AnalysisReads are analysis.go's and winchance.go's reads.
type AnalysisReads interface {
	Calibration(ctx context.Context, run int64) ([]store.CalibrationRow, error)
	CheckPublished(ctx context.Context, run int64) error
	AnalysisRatings(ctx context.Context, run int64, format int) ([]store.ModelRating, error)
	ActivePlayers(ctx context.Context, run int64) (map[string]bool, error)
	PlayerNamesLike(ctx context.Context, run int64, term string, limit int) ([]string, error)
	Activity(ctx context.Context, run int64, inactiveOnOrBefore time.Time) (store.Activity, error)
	SeatAnalysis(ctx context.Context, run int64, format int, tier string) (store.SeatStats, error)
	WinChanceInputs(ctx context.Context, run int64, model string, format int) (store.WinChanceInputs, error)
	SharedGames(ctx context.Context, run int64, names []string) (store.SharedGames, error)
	PairwiseRecords(ctx context.Context, run int64, names []string) ([]store.PairwiseRecord, error)
	PlayerForms(ctx context.Context, run int64, model string, format int, names []string) ([]store.PlayerForm, error)
}

// TournamentReads are tournament.go's reads.
type TournamentReads interface {
	TournamentSeries(ctx context.Context, run int64, series string) (store.TournamentSeries, error)
	HallOfFame(ctx context.Context, run int64) (store.HallOfFame, error)
	PlayerAchievements(ctx context.Context, run int64, name string) (string, *store.AchievementSummary, []store.TournamentRecord, error)
	PlayerResults(ctx context.Context, run int64, name string) (string, []store.PlayerResult, error)
	CommunityLeaderboard(ctx context.Context, run int64, edition string) ([]store.CommunityRow, error)
	CommunityLeaderboardLayout(ctx context.Context, run int64, slug string) (store.CommunityEditionLayout, error)
	CommunityEditions(ctx context.Context) ([]store.CommunityEdition, error)
}

// CatalogueReads are catalogue.go's reads.
type CatalogueReads interface {
	Catalogue(ctx context.Context, run int64) (store.CatalogueView, error)
	CatalogueTournament(ctx context.Context, run int64, slug string) (store.CatalogueTournament, error)
	CatalogueStageGroups(ctx context.Context, run int64, slug, season, stage string) ([]store.StageGroup, error)
	SeasonTables(ctx context.Context, run int64, slug, season string, stage *string) (store.SeasonTables, error)
	SeasonChips(ctx context.Context, run int64, slug, season string) (store.SeasonChips, error)
	CatalogueGames(ctx context.Context, run int64, slug string, f store.CatalogueGamesFilter) (store.CatalogueGames, error)
	SeasonBracket(ctx context.Context, run int64, slug, season string) (store.SeasonBracket, error)
	RecentPodiums(ctx context.Context, run int64, played, shown int) ([]store.RecentPodium, error)
}
