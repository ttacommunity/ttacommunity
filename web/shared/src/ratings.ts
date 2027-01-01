/** A client for the public ratings API. Types come from the generated spec. */
import { tr } from './i18n';
import type { components } from '../api/schema';

export type Run = components['schemas']['Run'];
export type Model = components['schemas']['Model'];
export type Format = components['schemas']['Format'];
export type Leaderboard = components['schemas']['Leaderboard'];
export type LeaderboardRow = components['schemas']['LeaderboardRow'];
export type History = components['schemas']['History'];
export type DeltaWindow = components['schemas']['DeltaWindow'];
export type TitleCode = NonNullable<components['schemas']['Title']>['code'];
export type Player = components['schemas']['Player'];
export type PlayerRating = components['schemas']['PlayerRating'];
export type PlayerHistory = components['schemas']['PlayerHistory'];
export type PlayerMatches = components['schemas']['PlayerMatches'];
export type PlayerMatch = components['schemas']['PlayerMatch'];
export type Rival = components['schemas']['Rival'];
export type HeadToHead = components['schemas']['HeadToHead'];
export type PlayerRivals = components['schemas']['PlayerRivals'];
export type PlayerCareer = components['schemas']['PlayerCareer'];
export type CareerYear = components['schemas']['CareerYear'];
export type PlayerVersus = components['schemas']['PlayerVersus'];
export type VersusMatch = components['schemas']['VersusMatch'];
export type PlayerMatrix = components['schemas']['PlayerMatrix'];
export type MatrixCell = components['schemas']['MatrixCell'];
export type Years = components['schemas']['Years'];
export type YearEntry = components['schemas']['YearEntry'];
export type YearLeaderboard = components['schemas']['YearLeaderboard'];
export type YearRow = components['schemas']['YearRow'];
export type Calibration = components['schemas']['Calibration'];
export type CalibrationRow = components['schemas']['CalibrationRow'];
export type Distribution = components['schemas']['Distribution'];
export type Agreement = components['schemas']['Agreement'];
export type ModelPair = components['schemas']['ModelPair'];
export type WinChance = components['schemas']['WinChance'];
export type Activity = components['schemas']['Activity'];
export type GameCards = components['schemas']['GameCards'];
export type GameSeatCards = components['schemas']['GameSeatCards'];
export type SeatCardsInput = components['schemas']['SeatCardsInput'];
export type SaveGameCardsRequest = components['schemas']['SaveGameCardsRequest'];
export type ParseGameCardsResponse = components['schemas']['ParseGameCardsResponse'];
export type DetectedIcon = components['schemas']['DetectedIcon'];
export type CardSpriteInput = components['schemas']['CardSpriteInput'];
export type CardSpriteItem = components['schemas']['CardSpriteItem'];
export type CardSpritesListResponse = components['schemas']['CardSpritesListResponse'];
export type SaveCardSpritesResponse = components['schemas']['SaveCardSpritesResponse'];
export type UpdateCardSpriteResponse = components['schemas']['UpdateCardSpriteResponse'];
export type DeleteCardSpriteResponse = components['schemas']['DeleteCardSpriteResponse'];
export type CardStats = components['schemas']['CardStats'];
export type CardStat = components['schemas']['CardStat'];
export type CardRef = components['schemas']['CardRef'];
export type CardFormatStat = components['schemas']['CardFormatStat'];
export type CardGameSeat = components['schemas']['CardGameSeat'];
export type CardGameHolder = components['schemas']['CardGameHolder'];
export type CardGameRow = components['schemas']['CardGameRow'];
export type CardGamesPage = components['schemas']['CardGamesPage'];
export type CardDetail = components['schemas']['CardDetail'];
export type CountryRatings = components['schemas']['CountryRatings'];
export type SeatAnalysis = components['schemas']['SeatAnalysis'];
export type RatingPercentiles = components['schemas']['RatingPercentiles'];
export type PercentileStatus = components['schemas']['PercentileStatus'];
export type PlayerPercentile = components['schemas']['PlayerPercentile'];
export type RatingBasis = components['schemas']['RatingBasis'];
export type SeatStatsGroup = components['schemas']['SeatStatsGroup'];
export type SeatWinrateRow = components['schemas']['SeatWinrateRow'];
export type SeatPlaceRate = components['schemas']['SeatPlaceRate'];
export type SeatAnalysisTier = components['schemas']['SeatAnalysis']['tier'];
export type SeatTierBand = components['schemas']['SeatTierBand'];
export type PlayerSeatStats = components['schemas']['PlayerSeatStats'];
export type PlayerSeatGroup = components['schemas']['PlayerSeatGroup'];
export type PlayerSeatRow = components['schemas']['PlayerSeatRow'];
export type PlayerSeatOverview = components['schemas']['PlayerSeatOverview'];
export type PlayerSeatDelta = components['schemas']['PlayerSeatDelta'];
export type Series = components['schemas']['Series'];
export type TournamentSeries = components['schemas']['TournamentSeries'];
export type SeriesMember = components['schemas']['SeriesMember'];
export type TrophyRow = components['schemas']['TrophyRow'];
export type SeasonRecord = components['schemas']['SeasonRecord'];
export type GameRecord = components['schemas']['GameRecord'];
export type HallOfFame = components['schemas']['HallOfFame'];
export type HallTournament = components['schemas']['HallTournament'];
export type HallPodium = components['schemas']['HallPodium'];
export type SeriesCount = components['schemas']['SeriesCount'];
export type Legend = components['schemas']['Legend'];
export type PlayerAchievements = components['schemas']['PlayerAchievements'];
export type AchievementSummary = NonNullable<components['schemas']['AchievementSummary']>;
export type TournamentRecord = components['schemas']['TournamentRecord'];
export type PlayerResult = components['schemas']['PlayerResult'];
export type CommunityEdition = components['schemas']['CommunityEdition'];
export type CommunityEditionItem = components['schemas']['CommunityEditionItem'];
export type CommunityLeaderboard = components['schemas']['CommunityLeaderboard'];
export type CommunityRow = components['schemas']['CommunityRow'];
export type Catalogue = components['schemas']['Catalogue'];
export type CatalogueEntry = components['schemas']['CatalogueEntry'];
export type CatalogueGroup = components['schemas']['CatalogueGroup'];
export type CatalogueTournament = components['schemas']['CatalogueTournament'];
export type CatalogueSeason = components['schemas']['CatalogueSeason'];
export type CatalogueStage = components['schemas']['CatalogueStage'];
export type CatalogueGames = components['schemas']['CatalogueGames'];
export type CGEProgress = components['schemas']['CGEProgress'];
export type StageGroups = components['schemas']['StageGroups'];
export type SeasonTables = components['schemas']['SeasonTables'];
export type GroupTable = components['schemas']['GroupTable'];
export type TableRow = components['schemas']['TableRow'];
export type TeamTable = components['schemas']['TeamTable'];
export type TeamRow = components['schemas']['TeamRow'];
export type LadderWin = components['schemas']['LadderWin'];
export type EditionRules = components['schemas']['EditionRules'];
export type CatalogueGame = components['schemas']['CatalogueGame'];
export type SeasonBracket = components['schemas']['SeasonBracket'];
export type BracketRound = components['schemas']['BracketRound'];
export type BracketGroup = components['schemas']['BracketGroup'];
export type BracketSeat = components['schemas']['BracketSeat'];
export type GameSeat = components['schemas']['GameSeat'];
export type PodiumPlace = components['schemas']['PodiumPlace'];
export type RecentPodiums = components['schemas']['RecentPodiums'];
export type RecentPodium = components['schemas']['RecentPodium'];
export type CGETournament = components['schemas']['CGETournament'];
export type CurrentTournament = components['schemas']['CurrentTournament'];
export type MyCurrentTournaments = components['schemas']['MyCurrentTournaments'];
export type CurrentTournamentPlayers = components['schemas']['CurrentTournamentPlayers'];
export type CurrentTournamentPlayer = components['schemas']['CurrentTournamentPlayer'];
export type SiteVisits = components['schemas']['SiteVisits'];
export type StoredImage = components['schemas']['StoredImage'];
export type BlitzEditions = components['schemas']['BlitzEditions'];
export type BlitzEditionRow = components['schemas']['BlitzEditionRow'];
export type BlitzEdition = components['schemas']['BlitzEdition'];
export type BlitzEntrant = components['schemas']['BlitzEntrant'];
export type ChallengeHighscores = components['schemas']['ChallengeHighscores'];
export type Challenge = components['schemas']['Challenge'];
export type ChallengeBest = components['schemas']['ChallengeBest'];
export type ChallengeScope = components['schemas']['ChallengeScope'];
export type ChallengeScopePlayer = components['schemas']['ChallengeScopePlayer'];
export type ChallengeBoard = components['schemas']['ChallengeBoard'];
export type ChallengeSubmission = components['schemas']['ChallengeSubmission'];
export type ChallengeRecordStep = components['schemas']['ChallengeRecordStep'];
export type ChallengePlayers = components['schemas']['ChallengePlayers'];
export type ChallengePlayerSummary = components['schemas']['ChallengePlayerSummary'];
export type ChallengePlayer = components['schemas']['ChallengePlayer'];
export type ChallengePlayerBest = components['schemas']['ChallengePlayerBest'];
export type ChallengePlayerEntry = components['schemas']['ChallengePlayerEntry'];
export type ChallengeWeeks = components['schemas']['ChallengeWeeks'];
export type ChallengeEntries = components['schemas']['ChallengeEntries'];
export type ChallengePlacing = components['schemas']['ChallengePlacing'];
export type NostradamusEditions = components['schemas']['NostradamusEditions'];
export type NostradamusEdition = components['schemas']['NostradamusEdition'];
export type NostradamusGame = components['schemas']['NostradamusGame'];
export type NostradamusRound = components['schemas']['NostradamusRound'];
export type NostradamusQuestion = components['schemas']['NostradamusQuestion'];
export type NostradamusStanding = components['schemas']['NostradamusStanding'];
export type NostradamusGiven = components['schemas']['NostradamusGiven'];
export type MyNostradamus = components['schemas']['MyNostradamus'];

/** isSlug says whether s matches the API's pattern for a tournament in a path. */
export function isSlug(s: string): boolean {
  return /^[a-z][a-z0-9_]{0,63}$/.test(s);
}

/** tournamentParam returns the tournament an address names (?t=), or null for none or one the API would refuse. */
export function tournamentParam(search: URLSearchParams): string | null {
  const t = search.get('t');
  return t !== null && isSlug(t) ? t : null;
}

/** An error response from the API, carrying its status and message. */
export class RatingsApiError extends Error {
  constructor(
    readonly status: number,
    message: string,
  ) {
    super(message);
    this.name = 'RatingsApiError';
  }
}

const titleNames: Record<TitleCode, string> = {
  WC: tr('World Champion'),
  SGM: tr('Super GM'),
  WCS: tr('WCS Silver'),
  WCB: tr('WCS Bronze'),
  GM: tr('Grandmaster'),
  M: tr('Master'),
  P: tr('Platinum'),
  G: tr('Gold'),
  S: tr('Silver'),
  B: tr('Bronze'),
  W: tr('Wood'),
};

/** titleName returns a title's full name, as the site and admin show it. */
export function titleName(code: TitleCode): string {
  return titleNames[code];
}

/** An error answer's message and request id, each undefined when the body lacks it as a string. */
export type ErrorFields = { error: string | undefined; requestId: string | undefined };

/** errorFields reads an error answer's body: `{ error, request_id }`, with a request id on a server error. */
export function errorFields(body: unknown): ErrorFields {
  if (typeof body !== 'object' || body === null) return { error: undefined, requestId: undefined };
  return {
    error: 'error' in body && typeof body.error === 'string' ? body.error : undefined,
    requestId: 'request_id' in body && typeof body.request_id === 'string' ? body.request_id : undefined,
  };
}

// One answer per page for every caller, as browsers do not all merge identical requests from their cache.
const currentRuns = new WeakMap<typeof fetch, Map<string, Promise<Run>>>();

/** Returns the run the site shows now for a ranking track, asking the API once per page for every caller; a failure is asked again. */
export function currentRun(base: string, ranking?: string, fetchFn?: typeof fetch): Promise<Run>;
export function currentRun(base: string, fetchFn?: typeof fetch): Promise<Run>;
export function currentRun(base: string, rankingOrFetch?: string | typeof fetch, fetchFnParam: typeof fetch = fetch): Promise<Run> {
  const ranking = typeof rankingOrFetch === 'string' ? rankingOrFetch : undefined;
  const fetchFn = typeof rankingOrFetch === 'function' ? rankingOrFetch : fetchFnParam;
  const byBase = currentRuns.get(fetchFn) ?? new Map<string, Promise<Run>>();
  currentRuns.set(fetchFn, byBase);
  const track = ranking && ranking !== 'community' ? ranking : '';
  const cacheKey = track ? `${base}|${track}` : base;
  const path = track ? `/v1/runs/current?ranking=${encodeURIComponent(track)}` : '/v1/runs/current';
  let run = byBase.get(cacheKey);
  if (run === undefined) {
    run = get<Run>(fetchFn, base, path);
    byBase.set(cacheKey, run);
    run.catch(() => byBase.delete(cacheKey));
  }
  return run;
}

/** Returns every rated player in one published run, model and format, in rank order. */
export async function leaderboard(
  base: string,
  run: number,
  model: Model,
  format: Format,
  fetchFn: typeof fetch = fetch,
): Promise<Leaderboard> {
  const query = new URLSearchParams({ model, format: String(format) });
  return get<Leaderboard>(fetchFn, base, `/v1/runs/${run}/leaderboard?${query}`);
}

/** Returns the past board a leaderboard delta window compares with: each player's rating and rank then. With live, the board Live figures compare with, a month on from the list's. */
export async function history(
  base: string,
  run: number,
  model: Model,
  format: Format,
  window: DeltaWindow,
  fetchFn: typeof fetch = fetch,
  live = false,
): Promise<History> {
  const query = new URLSearchParams({ model, format: String(format), window });
  if (live) query.set('live', 'true');
  return get<History>(fetchFn, base, `/v1/runs/${run}/history?${query}`);
}

function playerPath(run: number, name: string, rest = ''): string {
  return `/v1/runs/${run}/players/${encodeURIComponent(name)}${rest}`;
}

/** Returns one player's details and ratings in every page model and format. */
export async function player(base: string, run: number, name: string, fetchFn: typeof fetch = fetch): Promise<Player> {
  return get<Player>(fetchFn, base, playerPath(run, name));
}

/** Returns one player's rating after every period, by model, in one format. */
export async function playerHistory(
  base: string,
  run: number,
  name: string,
  format: Format,
  fetchFn: typeof fetch = fetch,
): Promise<PlayerHistory> {
  return get<PlayerHistory>(fetchFn, base, playerPath(run, name, `/history?format=${format}`));
}

/** Returns one page of a player's games in a format, with each rated game's estimated rating change in model; rated, unrated and optional card choose which games count. */
export async function playerMatches(
  base: string,
  run: number,
  name: string,
  format: Format,
  model: Model,
  page: number,
  unrated: boolean = false,
  rated: boolean = true,
  fetchFn: typeof fetch = fetch,
  card?: string,
): Promise<PlayerMatches> {
  const query = new URLSearchParams({ format: String(format), model, page: String(page) });
  if (unrated) query.set('unrated', 'true');
  if (!rated) query.set('rated', 'false');
  if (card) query.set('card', card);
  return get<PlayerMatches>(fetchFn, base, playerPath(run, name, `/matches?${query}`));
}

/** Returns the record between each two of 2 to 8 players, in one format's rated games. */
export async function headToHead(base: string, run: number, players: readonly string[], format: Format, fetchFn: typeof fetch = fetch): Promise<HeadToHead> {
  const query = new URLSearchParams([...players.map((name) => ['player', name]), ['format', String(format)]]);
  return get<HeadToHead>(fetchFn, base, `/v1/runs/${run}/head-to-head?${query}`);
}

/** Returns a player's record against the opponents they met most, in one format; rated and unrated choose which games count. */
export async function playerRivals(
  base: string,
  run: number,
  name: string,
  format: Format,
  unrated: boolean = false,
  rated: boolean = true,
  fetchFn: typeof fetch = fetch,
): Promise<PlayerRivals> {
  const query = new URLSearchParams({ format: String(format) });
  if (unrated) query.set('unrated', 'true');
  if (!rated) query.set('rated', 'false');
  return get<PlayerRivals>(fetchFn, base, playerPath(run, name, `/rivals?${query}`));
}

/** Returns a player's record each year and their peak, in one format and model. */
export async function playerCareer(
  base: string,
  run: number,
  name: string,
  format: Format,
  model: Model,
  fetchFn: typeof fetch = fetch,
): Promise<PlayerCareer> {
  const query = new URLSearchParams({ format: String(format), model });
  return get<PlayerCareer>(fetchFn, base, playerPath(run, name, `/career?${query}`));
}

/** Returns the latest games two players played together, with where each finished; rated and unrated choose which games count. */
export async function playerVersus(
  base: string,
  run: number,
  name: string,
  other: string,
  unrated: boolean = false,
  rated: boolean = true,
  fetchFn: typeof fetch = fetch,
): Promise<PlayerVersus> {
  const query = new URLSearchParams();
  if (unrated) query.set('unrated', 'true');
  if (!rated) query.set('rated', 'false');
  const qs = query.toString();
  return get<PlayerVersus>(fetchFn, base, playerPath(run, name, `/versus/${encodeURIComponent(other)}${qs ? `?${qs}` : ''}`));
}

/** Returns a player's rating in each page model for a format: the run's, or at the end of year. */
export async function playerMatrix(
  base: string,
  run: number,
  name: string,
  format: Format,
  year: number | null,
  fetchFn: typeof fetch = fetch,
): Promise<PlayerMatrix> {
  const query = new URLSearchParams({ format: String(format) });
  if (year !== null) query.set('year', String(year));
  return get<PlayerMatrix>(fetchFn, base, playerPath(run, name, `/matrix?${query}`));
}

/** Returns a player's seat statistics across formats, from the games rated and unrated choose. */
export async function playerSeats(
  base: string,
  run: number,
  name: string,
  unrated: boolean = false,
  rated: boolean = true,
  fetchFn: typeof fetch = fetch,
): Promise<PlayerSeatStats> {
  const query = new URLSearchParams();
  if (unrated) query.set('unrated', 'true');
  if (!rated) query.set('rated', 'false');
  const asked = query.size > 0 ? `?${query}` : '';
  return get<PlayerSeatStats>(fetchFn, base, playerPath(run, name, `/seats${asked}`));
}

/** Returns the years a run's ratings cover, newest first, and which have a World Champion. */
export async function years(base: string, run: number, fetchFn: typeof fetch = fetch): Promise<Years> {
  return get<Years>(fetchFn, base, `/v1/runs/${run}/years`);
}

/** Returns a run's ratings at the end of a year for a model and format, as upstream's season archive. */
export async function yearLeaderboard(
  base: string,
  run: number,
  year: number,
  model: Model,
  format: Format,
  fetchFn: typeof fetch = fetch,
): Promise<YearLeaderboard> {
  const query = new URLSearchParams({ model, format: String(format) });
  return get<YearLeaderboard>(fetchFn, base, `/v1/runs/${run}/years/${year}/leaderboard?${query}`);
}

/** Returns every model's calibration in a run, for both evaluation modes and all formats. */
export async function calibration(base: string, run: number, fetchFn: typeof fetch = fetch): Promise<Calibration> {
  return get<Calibration>(fetchFn, base, `/v1/runs/${run}/analysis/calibration`);
}

/** Returns how a run's players spread over rating bins in each engine, for a format. */
export async function distribution(base: string, run: number, format: Format, fetchFn: typeof fetch = fetch): Promise<Distribution> {
  return get<Distribution>(fetchFn, base, `/v1/runs/${run}/analysis/distribution?format=${format}`);
}

/** Returns the model pairs whose player rankings agree most and least, for a format. */
export async function agreement(base: string, run: number, format: Format, fetchFn: typeof fetch = fetch): Promise<Agreement> {
  return get<Agreement>(fetchFn, base, `/v1/runs/${run}/analysis/agreement?format=${format}`);
}

/** Returns a run's active players, games per format, titles and leading countries. */
export async function activity(base: string, run: number, fetchFn: typeof fetch = fetch): Promise<Activity> {
  return get<Activity>(fetchFn, base, `/v1/runs/${run}/analysis/activity`);
}

/** Returns seat win rates and placement rates grouped by player count and filtered by skill tier. */
export async function seatAnalysis(
  base: string,
  run: number,
  tier: SeatAnalysisTier = 'all',
  format: Format = 0,
  fetchFn: typeof fetch = fetch,
): Promise<SeatAnalysis> {
  const query = new URLSearchParams({ tier, format: String(format) });
  return get<SeatAnalysis>(fetchFn, base, `/v1/runs/${run}/analysis/seats?${query}`);
}

/** The percentiles page's choices: the leaderboard's model, format and filters, the rating counted, the bins' width, and a player's name or ''. */
export interface PercentileQuery {
  model: Model;
  format: Format;
  status: PercentileStatus;
  minOpps: number;
  title: TitleCode | null;
  rating: RatingBasis;
  binWidth: number;
  player: string;
}

/** Returns how the leaderboard's players spread over conservative ratings for q's filters, and where q's player stands. */
export async function ratingPercentiles(base: string, run: number, q: PercentileQuery, fetchFn: typeof fetch = fetch): Promise<RatingPercentiles> {
  const query = new URLSearchParams({
    model: q.model,
    format: String(q.format),
    status: q.status,
    min_opps: String(q.minOpps),
    rating: q.rating,
    bin_width: String(q.binWidth),
  });
  if (q.title !== null) query.set('title', q.title);
  if (q.player !== '') query.set('player', q.player);
  return get<RatingPercentiles>(fetchFn, base, `/v1/runs/${run}/analysis/percentiles?${query}`);
}

/** Returns what a tournament series' Hall of Fame page shows: counts, trophyboard, best seasons and games. */
export async function tournamentSeries(base: string, run: number, series: Series, fetchFn: typeof fetch = fetch): Promise<TournamentSeries> {
  return get<TournamentSeries>(fetchFn, base, `/v1/runs/${run}/tournaments/${series}`);
}

/** Returns the Hall of Fame overview: every series' counts, the all-time table, and the tops of the cups and ladders boards. */
export async function hallOfFame(base: string, run: number, fetchFn: typeof fetch = fetch): Promise<HallOfFame> {
  return get<HallOfFame>(fetchFn, base, `/v1/runs/${run}/tournaments`);
}

/** Returns every tournament with games: its seasons, games, players and first and last game. */
export async function catalogue(base: string, run: number, fetchFn: typeof fetch = fetch): Promise<Catalogue> {
  return get<Catalogue>(fetchFn, base, `/v1/runs/${run}/catalogue`);
}

/** Returns one tournament's seasons in order, each with its stages and recorded podium. */
export async function catalogueTournament(base: string, run: number, slug: string, fetchFn: typeof fetch = fetch): Promise<CatalogueTournament> {
  return get<CatalogueTournament>(fetchFn, base, `/v1/runs/${run}/catalogue/${encodeURIComponent(slug)}`);
}

/** Returns the groups of one stage of a tournament's season, each with how far it has got and its players. */
export async function stageGroups(base: string, run: number, slug: string, season: string, stage: string, fetchFn: typeof fetch = fetch): Promise<StageGroups> {
  return get<StageGroups>(fetchFn, base, `/v1/runs/${run}/catalogue/${encodeURIComponent(slug)}/groups?${new URLSearchParams({ season, stage })}`);
}

/** Returns a season's tables: a league's, or those of one stage, its last for no stage. */
export async function seasonTables(base: string, run: number, slug: string, season: string, stage?: string, fetchFn: typeof fetch = fetch): Promise<SeasonTables> {
  return get<SeasonTables>(fetchFn, base, `/v1/runs/${run}/catalogue/${encodeURIComponent(slug)}/tables?${new URLSearchParams(stage === undefined ? { season } : { season, stage })}`);
}

/** Returns a season of a tournament shown as a bracket: its rounds, groups and where each player went next. */
export async function seasonBracket(base: string, run: number, slug: string, season: string, fetchFn: typeof fetch = fetch): Promise<SeasonBracket> {
  return get<SeasonBracket>(fetchFn, base, `/v1/runs/${run}/catalogue/${encodeURIComponent(slug)}/bracket?${new URLSearchParams({ season })}`);
}

/** Returns the latest podiums of the tournaments played last, those finished last first, as the home page shows them. */
export async function recentPodiums(base: string, run: number, fetchFn: typeof fetch = fetch): Promise<RecentPodiums> {
  return get<RecentPodiums>(fetchFn, base, `/v1/runs/${run}/podiums`);
}

/** Which of a tournament's games to ask for: empty filters do not narrow; player keeps one player's games, coded those with a replay code. */
export interface GamesFilter {
  season?: string;
  stage?: string;
  group?: string;
  player?: string;
  coded?: boolean;
  state?: string;
  page: number;
  /** Opens on the page holding this game, when the filter keeps it. */
  game?: number;
}

/** Returns one page of a tournament's games, newest first, narrowed by the filter. */
export async function catalogueGames(base: string, run: number, slug: string, filter: GamesFilter, fetchFn: typeof fetch = fetch): Promise<CatalogueGames> {
  const query = new URLSearchParams({ page: String(filter.page) });
  for (const key of ['season', 'stage', 'group', 'player', 'state'] as const) {
    const value = filter[key];
    if (value !== undefined && value !== '') query.set(key, value);
  }
  if (filter.coded === true) query.set('coded', 'true');
  if (filter.game !== undefined) query.set('game', String(filter.game));
  return get<CatalogueGames>(fetchFn, base, `/v1/runs/${run}/catalogue/${encodeURIComponent(slug)}/games?${query}`);
}

// Public routes take no credentials, so none are ever sent.
/** Returns every edition of the blitz tournaments shown on the site. */
export async function blitzEditions(base: string, fetchFn: typeof fetch = fetch): Promise<BlitzEditions> {
  return get<BlitzEditions>(fetchFn, base, '/v1/blitz');
}

/** revalidating is fetchFn asking the server again instead of the browser's cached copy, for a page reading what it just changed. */
export function revalidating(fetchFn: typeof fetch = fetch): typeof fetch {
  return (input, init) => fetchFn(input, { ...init, cache: 'no-cache' });
}

/** Returns the keys of the features open to everyone, of those admin can hide. */
export async function openFeatures(base: string, fetchFn: typeof fetch = fetch): Promise<string[]> {
  return (await get<components['schemas']['Features']>(fetchFn, base, '/v1/features')).features;
}

/** Returns the tournaments on CGE's website that are not over: a feature admin can hide. */
export async function currentTournaments(base: string, fetchFn: typeof fetch = fetch): Promise<CurrentTournament[]> {
  return (await get<components['schemas']['CurrentTournaments']>(fetchFn, base, '/v1/current-tournaments')).tournaments;
}

/** Returns one of them, by CGE's id for it, with the players of its latest stage. */
export async function currentTournament(base: string, cgeTournament: number, fetchFn: typeof fetch = fetch): Promise<CurrentTournamentPlayers> {
  return get<CurrentTournamentPlayers>(fetchFn, base, `/v1/current-tournaments/${cgeTournament}`);
}

/** Returns which of them the signed-in player joined or waits for; fetchFn sends their session. */
export async function myCurrentTournaments(base: string, fetchFn: typeof fetch): Promise<MyCurrentTournaments> {
  return get<MyCurrentTournaments>(fetchFn, base, '/v1/me/current-tournaments');
}

/** Returns how many visits the site had in its last days, as Cloudflare Web Analytics counts them. */
export async function siteVisits(base: string, fetchFn: typeof fetch = fetch): Promise<SiteVisits> {
  return get<SiteVisits>(fetchFn, base, '/v1/site/visits');
}

/** Returns the images in the assets bucket, newest first. */
export async function assets(base: string, fetchFn: typeof fetch = fetch): Promise<StoredImage[]> {
  return get<StoredImage[]>(fetchFn, base, '/v1/assets');
}

/** challengeQuery is a challenge route's query: verified only unless told otherwise. */
function challengeQuery(verified: boolean, extra: Record<string, string> = {}): string {
  const q = new URLSearchParams(extra);
  if (!verified) q.set('verified', 'false');
  const text = q.toString();
  return text === '' ? '' : `?${text}`;
}

/** Returns the challenges' highscores: every challenge with its record, every scope's totals, and the most records held. */
export async function challengeHighscores(base: string, verified: boolean, fetchFn: typeof fetch = fetch): Promise<ChallengeHighscores> {
  return get<ChallengeHighscores>(fetchFn, base, `/v1/challenges${challengeQuery(verified)}`);
}

/** Returns one challenge's ranking, record history and entries. */
export async function challengeBoard(base: string, id: string, verified: boolean, fetchFn: typeof fetch = fetch): Promise<ChallengeBoard> {
  return get<ChallengeBoard>(fetchFn, base, `/v1/challenges/${encodeURIComponent(id)}${challengeQuery(verified)}`);
}

/** Returns every player with a counted challenge entry, by total domination. */
export async function challengePlayers(base: string, verified: boolean, fetchFn: typeof fetch = fetch): Promise<ChallengePlayers> {
  return get<ChallengePlayers>(fetchFn, base, `/v1/challenges/players${challengeQuery(verified)}`);
}

/** Returns every challenge entry not hidden, for download. */
export async function challengeEntries(base: string, fetchFn: typeof fetch = fetch): Promise<ChallengeEntries> {
  return get<ChallengeEntries>(fetchFn, base, '/v1/challenges/entries');
}

/** Returns every Nostradamus game, the newest tournament's first. */
export async function nostradamusEditions(base: string, fetchFn: typeof fetch = fetch): Promise<NostradamusEditions> {
  return get<NostradamusEditions>(fetchFn, base, '/v1/nostradamus');
}

/** Returns a Nostradamus game: its published rounds (outcomes and polls once closed) and its standings. */
export async function nostradamusGame(base: string, edition: string, fetchFn: typeof fetch = fetch): Promise<NostradamusGame> {
  return get<NostradamusGame>(fetchFn, base, `/v1/nostradamus/${encodeURIComponent(edition)}`);
}

/** Returns the weekly challenge's weeks, each with its winners and runners-up. */
export async function challengeWeeks(base: string, fetchFn: typeof fetch = fetch): Promise<ChallengeWeeks> {
  return get<ChallengeWeeks>(fetchFn, base, '/v1/challenges/weekly');
}

/** Returns one player's challenge results; asIfVerified counts their unproven entries too. */
export async function challengePlayer(
  base: string,
  name: string,
  verified: boolean,
  asIfVerified = false,
  fetchFn: typeof fetch = fetch,
): Promise<ChallengePlayer> {
  const extra: Record<string, string> = asIfVerified ? { as_if_verified: 'true' } : {};
  return get<ChallengePlayer>(fetchFn, base, `/v1/challenges/players/${encodeURIComponent(name)}${challengeQuery(verified, extra)}`);
}

/** Returns a blitz edition's format and the entrants still in. */
export async function blitzEdition(base: string, slug: string, edition: string, fetchFn: typeof fetch = fetch): Promise<BlitzEdition> {
  return get<BlitzEdition>(fetchFn, base, `/v1/blitz/${encodeURIComponent(slug)}/${encodeURIComponent(edition)}`);
}

/** Returns each player's chance of each place at a table of players, named in turn order, by model's ratings. */
export async function winChance(base: string, run: number, players: readonly string[], model: Model, fetchFn: typeof fetch = fetch, h2h = false, form = true): Promise<WinChance> {
  const query = new URLSearchParams(players.map((p) => ['player', p]));
  query.set('model', model);
  if (h2h) query.set('h2h', 'true');
  if (!form) query.set('form', 'false');
  return get<WinChance>(fetchFn, base, `/v1/runs/${run}/winchance?${query}`);
}

async function get<T>(fetchFn: typeof fetch, base: string, path: string): Promise<T> {
  const res = await fetchFn(base.replace(/\/+$/, '') + path, { credentials: 'omit' });
  if (!res.ok) {
    const { error, requestId } = errorFields(await res.json().catch(() => null));
    const ref = requestId === undefined ? '' : ` (ref ${requestId})`;
    throw new RatingsApiError(res.status, (error ?? `request failed (${res.status})`) + ref);
  }
  return (await res.json()) as T;
}

/** Returns a player's results, one for each edition of a tournament they played in: the running ones, then the latest finished. */
export async function playerResults(base: string, run: number, name: string, fetchFn: typeof fetch = fetch): Promise<PlayerResult[]> {
  return (await get<components['schemas']['PlayerResults']>(fetchFn, base, playerPath(run, name, '/results'))).results;
}

/** Returns a player's tournament medal summary and every record their achievements page lists. */
export async function playerAchievements(
  base: string,
  run: number,
  name: string,
  fetchFn: typeof fetch = fetch,
): Promise<PlayerAchievements> {
  return get<PlayerAchievements>(fetchFn, base, playerPath(run, name, '/achievements'));
}

/** Returns an edition of the community leaderboard, best rank first. */
export async function communityLeaderboard(
  base: string,
  run: number,
  edition: CommunityEdition,
  fetchFn: typeof fetch = fetch,
): Promise<CommunityLeaderboard> {
  return get<CommunityLeaderboard>(fetchFn, base, `/v1/runs/${run}/community/${encodeURIComponent(edition)}`);
}

/** Returns all visible editions of the community leaderboard. */
export async function communityEditions(
  base: string,
  fetchFn: typeof fetch = fetch,
): Promise<CommunityEditionItem[]> {
  return get<CommunityEditionItem[]>(fetchFn, base, '/v1/community/editions');
}

/** Returns a played game's seats and any logged leaders and wonders. */
export async function gameCards(base: string, gameId: number, fetchFn: typeof fetch = fetch): Promise<GameCards> {
  return get<GameCards>(fetchFn, base, `/v1/games/${gameId}/cards`);
}

export type CardStatsQuery = {
  player?: string;
  players?: 2 | 3 | 4;
  format?: '2p' | '3p' | '4p' | '4p_ffa' | '2v2';
  series?: string;
  year?: number;
  tier?: 'top_15' | 'top_45' | 'top_100' | 'top_250' | 'top_500' | 'top_1000' | 'below_1000';
  matchup?: 'favorite' | 'even' | 'underdog';
  time?: 'all' | 'superblitz' | 'rest';
  seat?: 1 | 2 | 3 | 4;
  rated?: 'all' | 'rated' | 'unrated';
  kind?: 'leader' | 'wonder';
  age?: 'A' | 'I' | 'II' | 'III';
};

/** Returns aggregated leader and wonder appearances and normalized scores. */
export async function cardStats(base: string, q: CardStatsQuery = {}, fetchFn: typeof fetch = fetch): Promise<CardStats> {
  const params = new URLSearchParams();
  if (q.player) params.set('player', q.player);
  if (q.players) params.set('players', String(q.players));
  if (q.format) params.set('format', q.format);
  if (q.series) params.set('series', q.series);
  if (q.year) params.set('year', String(q.year));
  if (q.tier) params.set('tier', q.tier);
  if (q.matchup) params.set('matchup', q.matchup);
  if (q.time && q.time !== 'all') params.set('time', q.time);
  if (q.seat) params.set('seat', String(q.seat));
  if (q.rated && q.rated !== 'all') params.set('rated', q.rated);
  if (q.kind) params.set('kind', q.kind);
  if (q.age) params.set('age', q.age);
  const qs = params.toString();
  return get<CardStats>(fetchFn, base, qs ? `/v1/cards/stats?${qs}` : '/v1/cards/stats');
}

export type CardDetailQuery = Omit<CardStatsQuery, 'players' | 'kind' | 'age'> & {
  with?: string[];
  page?: number;
};

/** Returns detailed stats, 2P/3P/4P breakdown, and paginated games for a single card or combination. */
export async function cardDetail(
  base: string,
  cardId: string,
  q: CardDetailQuery = {},
  fetchFn: typeof fetch = fetch,
): Promise<CardDetail> {
  const params = new URLSearchParams();
  if (q.with && q.with.length > 0) params.set('with', q.with.join(','));
  if (q.player) params.set('player', q.player);
  if (q.format) params.set('format', q.format);
  if (q.series) params.set('series', q.series);
  if (q.year) params.set('year', String(q.year));
  if (q.tier) params.set('tier', q.tier);
  if (q.matchup) params.set('matchup', q.matchup);
  if (q.time && q.time !== 'all') params.set('time', q.time);
  if (q.seat) params.set('seat', String(q.seat));
  if (q.rated && q.rated !== 'all') params.set('rated', q.rated);
  if (q.page && q.page > 1) params.set('page', String(q.page));
  const qs = params.toString();
  const path = `/v1/cards/${encodeURIComponent(cardId)}`;
  return get<CardDetail>(fetchFn, base, qs ? `${path}?${qs}` : path);
}

/** Saves shared leader and wonder logs for one or more seats of a played game. */
export async function saveGameCards(
  base: string,
  gameId: number,
  seats: readonly SeatCardsInput[],
  fetchFn: typeof fetch = fetch,
): Promise<void> {
  const res = await fetchFn(base.replace(/\/+$/, '') + `/v1/me/games/${gameId}/cards`, {
    method: 'PUT',
    credentials: 'include',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ seats }),
  });
  if (!res.ok) {
    const { error, requestId } = errorFields(await res.json().catch(() => null));
    const ref = requestId === undefined ? '' : ` (ref ${requestId})`;
    throw new RatingsApiError(res.status, (error ?? `request failed (${res.status})`) + ref);
  }
}

/** Parses an Online Game Results screenshot into per-seat leader and wonder IDs (admin only). */
export async function parseGameCards(
  base: string,
  gameId: number,
  mimeType: 'image/png' | 'image/jpeg' | 'image/webp',
  data: string,
  apiKey?: string,
  fetchFn: typeof fetch = fetch,
): Promise<ParseGameCardsResponse> {
  const payload = apiKey ? { mime_type: mimeType, data, api_key: apiKey } : { mime_type: mimeType, data };
  const res = await fetchFn(base.replace(/\/+$/, '') + `/v1/me/games/${gameId}/cards/parse`, {
    method: 'POST',
    credentials: 'include',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
  if (!res.ok) {
    const { error, requestId } = errorFields(await res.json().catch(() => null));
    const ref = requestId === undefined ? '' : ` (ref ${requestId})`;
    throw new RatingsApiError(res.status, (error ?? `request failed (${res.status})`) + ref);
  }
  return (await res.json()) as ParseGameCardsResponse;
}

/** Saves confirmed leader and wonder sprite signatures for deterministic local screenshot matching (admin only). */
export async function saveCardSprites(
  base: string,
  sprites: readonly CardSpriteInput[],
  fetchFn: typeof fetch = fetch,
): Promise<SaveCardSpritesResponse> {
  const res = await fetchFn(base.replace(/\/+$/, '') + `/v1/me/cards/sprites`, {
    method: 'POST',
    credentials: 'include',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ sprites }),
  });
  if (!res.ok) {
    const { error, requestId } = errorFields(await res.json().catch(() => null));
    const ref = requestId === undefined ? '' : ` (ref ${requestId})`;
    throw new RatingsApiError(res.status, (error ?? `request failed (${res.status})`) + ref);
  }
  return (await res.json()) as SaveCardSpritesResponse;
}

/** Lists all learned card sprites with thumbnails (admin only). */
export async function listCardSprites(base: string, fetchFn: typeof fetch = fetch): Promise<CardSpritesListResponse> {
  const res = await fetchFn(base.replace(/\/+$/, '') + `/v1/me/cards/sprites`, {
    method: 'GET',
    credentials: 'include',
  });
  if (!res.ok) {
    const { error, requestId } = errorFields(await res.json().catch(() => null));
    const ref = requestId === undefined ? '' : ` (ref ${requestId})`;
    throw new RatingsApiError(res.status, (error ?? `request failed (${res.status})`) + ref);
  }
  return (await res.json()) as CardSpritesListResponse;
}

/** Reassigns a learned card sprite to another canonical card ID (admin only). */
export async function updateCardSprite(
  base: string,
  spriteId: number,
  cardId: string,
  fetchFn: typeof fetch = fetch,
): Promise<UpdateCardSpriteResponse> {
  const res = await fetchFn(base.replace(/\/+$/, '') + `/v1/me/cards/sprites/${spriteId}`, {
    method: 'PATCH',
    credentials: 'include',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ card_id: cardId }),
  });
  if (!res.ok) {
    const { error, requestId } = errorFields(await res.json().catch(() => null));
    const ref = requestId === undefined ? '' : ` (ref ${requestId})`;
    throw new RatingsApiError(res.status, (error ?? `request failed (${res.status})`) + ref);
  }
  return (await res.json()) as UpdateCardSpriteResponse;
}

/** Deletes a learned card sprite (admin only). */
export async function deleteCardSprite(
  base: string,
  spriteId: number,
  fetchFn: typeof fetch = fetch,
): Promise<DeleteCardSpriteResponse> {
  const res = await fetchFn(base.replace(/\/+$/, '') + `/v1/me/cards/sprites/${spriteId}`, {
    method: 'DELETE',
    credentials: 'include',
  });
  if (!res.ok) {
    const { error, requestId } = errorFields(await res.json().catch(() => null));
    const ref = requestId === undefined ? '' : ` (ref ${requestId})`;
    throw new RatingsApiError(res.status, (error ?? `request failed (${res.status})`) + ref);
  }
  return (await res.json()) as DeleteCardSpriteResponse;
}
