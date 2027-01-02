/** Every request admin sends: each a path and the method and body adminRequest takes, names in paths escaped. */
import type { components } from '@ttac/shared/api';
import { adminRequest, type AdminResult } from './admin-api';
import { auditQuery, type AuditView } from './audit-log';
import type { View as ChallengeView } from './challenge-entries';

type Schemas = components['schemas'];
type Method = 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE';
export type SeasonFlag = 'rated' | 'champions' | 'community' | 'here';

/** Request is one request: where it goes, and how. */
export type Request = { path: string; init: { method: Method; json?: unknown; file?: Blob } };

const to = (path: string, method: Method, json?: unknown): Request => ({ path, init: { method, json } });
const get = (path: string): Request => ({ path, init: { method: 'GET' } });
const tournament = (slug: string) => `/api/tournaments/${slug}`;
const season = (slug: string, label: string) => `${tournament(slug)}/seasons/${encodeURIComponent(label)}`;
type Badge = Pick<Schemas['AdminBadge'], 'id' | 'label' | 'description' | 'players'>;

/** send makes the request and returns its result. */
export function send<T>(r: Request): Promise<AdminResult<T>> {
  return adminRequest<T>(r.path, r.init);
}

/** me is who is signed in to admin, and their role. */
export const me = get('/api/me');
/** inbox is what waits for an admin or organiser, by kind. */
export const inbox = get('/api/inbox');
/** tournaments lists every tournament and group. */
export const tournaments = get('/api/tournaments');

/** cardOrder is the lists of cards the site shows, each in its order; setCardOrder puts one list's cards in order. */
export const cardOrder = get('/api/card-order');
export const setCardOrder = (group: string, cards: string[]) => to('/api/card-order', 'PUT', { group, cards });
/** adminTournament is one tournament or group, with its seasons. */
export const adminTournament = (slug: string) => get(tournament(slug));
/** signUps lists a season's sign-ups. */
export const signUps = (slug: string, label: string) => get(`${season(slug, label)}/sign-ups`);

/** seed seeds the players named and deals them into groups, storing nothing. */
export const seed = (body: Schemas['SeedingRequest']) => to('/api/seeding', 'POST', body);

/** setTournament changes the settings given. */
export const setTournament = (slug: string, patch: Schemas['TournamentSettings']) => to(tournament(slug), 'PATCH', patch);
/** moveInto puts a tournament or group in the group parent, or out of every group for "". */
export const moveInto = (slug: string, parent: string) => to(tournament(slug), 'PATCH', { parent });
/** newGroup makes a group, or a tournament. */
export const newGroup = (body: Schemas['NewGroup']) => to('/api/tournaments', 'POST', body);
/** removeTournament removes a tournament with no seasons, or a group holding nothing. */
export const removeTournament = (slug: string) => to(tournament(slug), 'DELETE');
/** setMembers makes members exactly what a group holds. */
export const setMembers = (slug: string, members: string[]) => to(tournament(slug), 'PATCH', { members });
/** setCard saves how the tournament shows on the site. */
export const setCard = (slug: string, card: Schemas['TournamentCard']) => to(tournament(slug), 'PATCH', { card });
/** setRegulations saves the format and regulations text; an empty one shows CGE's again. */
export const setRegulations = (slug: string, text: string) => to(tournament(slug), 'PATCH', { regulations: text });
/** setStories saves the story cards, in order. */
export const setStories = (slug: string, stories: Schemas['Story'][]) => to(tournament(slug), 'PATCH', { stories });
/** addSeason adds a season with no games yet, its label trimmed. */
export const addSeason = (slug: string, label: string) => to(`${tournament(slug)}/seasons`, 'POST', { label: label.trim() });
/** setSignUps opens or closes a season's sign-ups, closing at a day and a time on a zone's clocks, or with no closing time (null), and at a player limit, or none (null). */
export const setSignUps = (slug: string, label: string, open: boolean, closes: Schemas['BlitzDeadlineSet'] | null, limit: number | null) =>
  to(`${season(slug, label)}/sign-ups`, 'PUT', { open, closes, limit });
/** removeWaiting takes a member off a season's waiting list. */
export const removeWaiting = (slug: string, label: string, member: number) => to(`${season(slug, label)}/waiting-list/${member}`, 'DELETE');
/** swapWaiting swaps a member on the waiting list in for the entrant out, who has played nothing. */
export const swapWaiting = (slug: string, label: string, member: number, out: number) => to(`${season(slug, label)}/waiting-list/${member}/swap`, 'POST', { out });
/** acceptSignUp enters a sign-up whose account is linked by now. */
export const acceptSignUp = (slug: string, label: string, id: number) => to(`${season(slug, label)}/sign-ups/${id}/accept`, 'POST');
/** removeSignUp removes a sign-up waiting for its account to be linked. */
export const removeSignUp = (slug: string, label: string, id: number) => to(`${season(slug, label)}/sign-ups/${id}`, 'DELETE');
/** removeSeason removes a season that has no games. */
export const removeSeason = (slug: string, label: string) => to(season(slug, label), 'DELETE');
/** moveSeason moves a season to another tournament, optionally with a new season label. */
export const moveSeason = (slug: string, label: string, toTournament: string, newSeason?: string) =>
  to(season(slug, label), 'PATCH', { move_to_tournament: toTournament, ...(newSeason ? { new_season: newSeason } : {}) });
/** renameSeason gives a season a new label in its own tournament, trimmed. */
export const renameSeason = (slug: string, label: string, newLabel: string) => to(season(slug, label), 'PATCH', { new_season: newLabel.trim() });
/** renameStage gives a season's stage ("" its main stage) a new name, trimmed. */
export const renameStage = (slug: string, label: string, stage: string, name: string) =>
  to(season(slug, label), 'PATCH', { stage_labels: { [stage]: name.trim() } });
/** setNote saves a season's note (stage "") or a stage's, trimmed; an empty one removes it. */
export function setNote(slug: string, label: string, stage: string, note: string): Request {
  const change: Schemas['SeasonChange'] = stage === '' ? { note: note.trim() } : { stage_notes: { [stage]: note.trim() } };
  return to(season(slug, label), 'PATCH', change);
}
/** setStageChampion records a stage's champion by name, trimmed; an empty one removes it. */
export const setStageChampion = (slug: string, label: string, stage: string, name: string) =>
  to(season(slug, label), 'PATCH', { stage_champions: { [stage]: name.trim() } });
/** setOrganiser saves who organised a season, trimmed; an empty name removes it. */
export const setOrganiser = (slug: string, label: string, name: string) => to(season(slug, label), 'PATCH', { organiser: name.trim() });
/** setSortDate places a season among its tournament's seasons by day (YYYY-MM-DD); an empty day places it by its first game again. */
export const setSortDate = (slug: string, label: string, day: string) =>
  to(season(slug, label), 'PATCH', day === '' ? { clear_sort_date: true } : { sort_date: day });
/** setSeasonRuleset gives a season its own ruleset, 0 for the tournament's. */
export const setSeasonRuleset = (slug: string, label: string, ruleset: number) => to(season(slug, label), 'PATCH', { ruleset_id: ruleset });
/** setSeasonPoints sets a season's time-out penalty or its points for each round a late entrant missed. */
export const setSeasonPoints = (slug: string, label: string, setting: 'timeout_penalty' | 'missed_round_points', points: number) =>
  to(season(slug, label), 'PATCH', { [setting]: points });
/** setPodium sets a season's podium by hand. */
export const setPodium = (slug: string, label: string, podium: Schemas['PodiumSetting']) => to(season(slug, label), 'PATCH', { podium });
/** clearPodium removes the podium set by hand from a season. */
export const clearPodium = (slug: string, label: string) => to(season(slug, label), 'PATCH', { clear_podium: true });

const FLAGS: Record<SeasonFlag, 'rated' | 'in_champions' | 'in_community' | 'run_here'> = {
  rated: 'rated',
  champions: 'in_champions',
  community: 'in_community',
  here: 'run_here',
};
/** setSeasonFlag turns one of a season's switches on or off: rated, among the champions, in the community leaderboard, run on this site. */
export const setSeasonFlag = (slug: string, label: string, flag: SeasonFlag, on: boolean) =>
  to(season(slug, label), 'PATCH', { [FLAGS[flag]]: on });

const blitz = (slug: string, edition: string) => `/api/blitz/${slug}/${encodeURIComponent(edition)}`;
/** blitzEditions lists every blitz edition. */
export const blitzEditions = get('/api/blitz');
/** blitzEdition is one blitz edition, its entrants and rounds. */
export const blitzEdition = (slug: string, edition: string) => get(blitz(slug, edition));
/** everyone is where every person is searched. */
export const everyone = '/api/people';
/** blitzCandidates is where the people an edition can enter are searched. */
export const blitzCandidates = (slug: string, edition: string) => `${blitz(slug, edition)}/candidates`;
/** searchPeople asks where (everyone, or an edition's candidates) for the people text finds. */
export const searchPeople = (where: string, text: string) => get(`${where}?q=${encodeURIComponent(text)}`);
/** regions lists the regions a person can be from. */
export const regions = get('/api/regions');
/** countries lists the countries a person can be from. */
export const countries = get('/api/countries');
/** addBlitzEntrants adds entrants to an edition, all or none. */
export const addBlitzEntrants = (slug: string, edition: string, entrants: Schemas['NewBlitzEntrant'][]) =>
  to(`${blitz(slug, edition)}/entrants`, 'POST', { entrants });
/** setBlitzEntrant changes an entrant's Discord name, time zone or status. */
export const setBlitzEntrant = (slug: string, edition: string, id: number, change: Schemas['BlitzEntrantChange']) =>
  to(`${blitz(slug, edition)}/entrants/${id}`, 'PATCH', change);
/** replaceBlitzPlayer puts an entrant in the place of a knockout player who dropped. */
export const replaceBlitzPlayer = (slug: string, edition: string, round: number, match: number, replacement: Schemas['BlitzReplacement']) =>
  to(`${blitz(slug, edition)}/rounds/${round}/matches/${match}/replacement`, 'PUT', replacement);
/** removeBlitzEntrant removes an entrant added by mistake. */
export const removeBlitzEntrant = (slug: string, edition: string, id: number) => to(`${blitz(slug, edition)}/entrants/${id}`, 'DELETE');
/** skipBlitzRound has an entrant sit out the next Swiss round. */
export const skipBlitzRound = (slug: string, edition: string, id: number) => to(`${blitz(slug, edition)}/entrants/${id}/skip`, 'POST');
/** unskipBlitzRound undoes an entrant's skip of a round not yet published. */
export const unskipBlitzRound = (slug: string, edition: string, id: number) => to(`${blitz(slug, edition)}/entrants/${id}/skip`, 'DELETE');
/** resetBlitzResult undoes a match's result in the latest round, game and all. */
export const resetBlitzResult = (slug: string, edition: string, round: number, match: number) =>
  to(`${blitz(slug, edition)}/rounds/${round}/matches/${match}/result`, 'DELETE');
/** resetBlitzRound undoes every result of the latest round, its pairing kept. */
export const resetBlitzRound = (slug: string, edition: string, round: number) => to(`${blitz(slug, edition)}/rounds/${round}/results`, 'DELETE');
/** resetBlitzEdition starts an edition again from its entrants. */
export const resetBlitzEdition = (slug: string, edition: string) => to(`${blitz(slug, edition)}/reset`, 'POST');
/** setBlitzFormat sets an edition's Swiss rounds and knockout size. */
export const setBlitzFormat = (slug: string, edition: string, format: Schemas['BlitzFormat']) => to(blitz(slug, edition), 'PATCH', format);
/** setBlitzPoints sets what each outcome of an edition is worth. */
export const setBlitzPoints = (slug: string, edition: string, points: Schemas['BlitzPoints']) => to(`${blitz(slug, edition)}/points`, 'PUT', points);
/** resetBlitzPoints puts FIDE's points back. */
export const resetBlitzPoints = (slug: string, edition: string) => to(`${blitz(slug, edition)}/points`, 'DELETE');
/** setBlitzPairing sets how an edition's Swiss rounds are paired, round 1 and the rounds after it. */
export const setBlitzPairing = (slug: string, edition: string, pairing: Schemas['BlitzPairingMethods']) => to(`${blitz(slug, edition)}/pairing`, 'PUT', pairing);
/** pairBlitzRound pairs the edition's next round as a draft, by its pairing methods. */
export const pairBlitzRound = (slug: string, edition: string) => to(`${blitz(slug, edition)}/rounds`, 'POST');
/** proposeBlitzPairing asks for a round with the matches in keep (and those with a result) as they are and everyone else paired, without saving it. */
export const proposeBlitzPairing = (slug: string, edition: string, round: number, pairing: Schemas['BlitzPairing']) =>
  to(`${blitz(slug, edition)}/rounds/${round}/pairing`, 'POST', pairing);
/** setBlitzRoundMatches replaces a round's matches, as paired by hand. */
export const setBlitzRoundMatches = (slug: string, edition: string, round: number, matches: Schemas['BlitzRoundMatches']['matches']) =>
  to(`${blitz(slug, edition)}/rounds/${round}/matches`, 'PUT', { matches });
/** publishBlitzRound makes a round public. */
export const publishBlitzRound = (slug: string, edition: string, round: number) => to(`${blitz(slug, edition)}/rounds/${round}/publish`, 'POST');
/** setBlitzRoundDeadline sets the deadline to play a round by, as a day and a time on the clocks of a zone. */
export const setBlitzRoundDeadline = (slug: string, edition: string, round: number, deadline: Schemas['BlitzDeadlineSet']) =>
  to(`${blitz(slug, edition)}/rounds/${round}/deadline`, 'PUT', deadline);
/** blitzThreadsPath is where a round's Discord threads download. */
export const blitzThreadsPath = (slug: string, edition: string, round: number) => `${blitz(slug, edition)}/rounds/${round}/threads`;
/** addBlitzOrganiser makes a member an organiser of the edition. */
export const addBlitzOrganiser = (slug: string, edition: string, member: number) => to(`${blitz(slug, edition)}/organisers`, 'POST', { member });
/** removeBlitzOrganiser stops a member organising the edition. */
export const removeBlitzOrganiser = (slug: string, edition: string, member: number) => to(`${blitz(slug, edition)}/organisers/${member}`, 'DELETE');
/** setBlitzThreadText saves what the edition's Discord thread messages say, trimmed. */
export const setBlitzThreadText = (slug: string, edition: string, text: Schemas['BlitzThreadTextSet']) =>
  to(`${blitz(slug, edition)}/thread-text`, 'PUT', { message: text.message.trim(), no_discord: text.no_discord.trim() });
/** blitzCge gives the CGE tournament the edition takes its players from, and the ones it can take. */
export const blitzCge = (slug: string, edition: string) => get(`${blitz(slug, edition)}/cge`);
/** linkBlitzCge links the edition to one of CGE's tournaments; unlinkBlitzCge to none. */
export const linkBlitzCge = (slug: string, edition: string, cge: number) => to(`${blitz(slug, edition)}/cge`, 'PUT', { cge_tournament: cge });
export const unlinkBlitzCge = (slug: string, edition: string) => to(`${blitz(slug, edition)}/cge`, 'DELETE');
/** resetBlitzThreadText puts the default thread text back. */
export const resetBlitzThreadText = (slug: string, edition: string) => to(`${blitz(slug, edition)}/thread-text`, 'DELETE');
/** deleteBlitzRound removes a draft round. */
export const deleteBlitzRound = (slug: string, edition: string, round: number) => to(`${blitz(slug, edition)}/rounds/${round}`, 'DELETE');
/** swapBlitzOpponents gives each seed joining a stepladder's draft round the other's opponent. */
export const swapBlitzOpponents = (slug: string, edition: string, round: number) => to(`${blitz(slug, edition)}/rounds/${round}/swap`, 'POST');
/** recordBlitzGame records, or corrects, game number of a match. */
export const recordBlitzGame = (slug: string, edition: string, round: number, match: number, number: number, game: Schemas['BlitzGameRecord']) =>
  to(`${blitz(slug, edition)}/rounds/${round}/matches/${match}/games/${number}`, 'PUT', game);
/** setBlitzRoundBestOf sets whether a knockout round's matches may be best of 3 (3) or are one game (1). */
export const setBlitzRoundBestOf = (slug: string, edition: string, round: number, bestOf: number) => to(`${blitz(slug, edition)}/rounds/${round}/best-of`, 'PUT', { best_of: bestOf });
/** setBlitzMatchBestOf sets one match to one game or best of 3, as an organiser decides. */
export const setBlitzMatchBestOf = (slug: string, edition: string, round: number, match: number, bestOf: number) =>
  to(`${blitz(slug, edition)}/rounds/${round}/matches/${match}/best-of`, 'PUT', { best_of: bestOf });
/** recordBlitzRuling decides a match by the organisers' ruling. */
export const recordBlitzRuling = (slug: string, edition: string, round: number, match: number, ruling: Schemas['BlitzRuling']) =>
  to(`${blitz(slug, edition)}/rounds/${round}/matches/${match}/ruling`, 'PUT', ruling);

/** members lists the community's members. */
export const members = get('/api/members');
/** accounts lists the players' accounts. */
export const accounts = get('/api/accounts');
/** admins lists the admins and organisers. */
export const admins = get('/api/admins');
/** badges lists the badges and who holds each. */
export const badges = get('/api/badges');
/** titles lists the titles set by hand. */
export const titles = get('/api/titles');
/** auditPage is a page of the audit log for view, its days taken in zone, or null when its from day is after its to day. */
export function auditPage(view: AuditView, zone: string): Request | null {
  const query = auditQuery(view, zone);
  return query === null ? null : get(`/api/audit${query}`);
}
/** notificationEndpoints lists the webhooks notifications post to. */
export const notificationEndpoints = get('/api/notification-endpoints');
/** twitchFeeds lists the Twitch streamers notified of. */
export const twitchFeeds = get('/api/twitch-feeds');
/** rssFeeds lists the RSS feeds notified of. */
export const rssFeeds = get('/api/rss-feeds');
/** youtubeFeeds lists the YouTube Live feed, when added. */
export const youtubeFeeds = get('/api/youtube-feeds');
/** discordBot is the Discord bot's state and its commands. */
export const discordBot = get('/api/discord-bot');
/** dataSummary counts what the database holds. */
export const dataSummary = get('/api/data');
/** syncState is whether a sync with CGE's API is running, and the newest one's step and log. */
export const syncState = get('/api/sync');
/** startSync starts a sync with CGE's API now. */
export const startSync = to('/api/sync', 'POST');
/** cgeSignUps lists CGE's tournaments whose stages were listed, each with its latest stage's players by status. */
export const cgeSignUps = get('/api/cge-sign-ups');
/** cgeSignUpStages gives one of CGE's tournaments with its stages. */
export const cgeSignUpStages = (tournament: number) => get(`/api/cge-sign-ups/${tournament}`);
/** cgeSignUpPlayers gives one of CGE's stages with its players and their timeouts. */
export const cgeSignUpPlayers = (tournament: number, stage: number) => get(`/api/cge-sign-ups/${tournament}/stages/${stage}`);
/** fetchCgeSignUps starts a read of sign-ups from CGE's API now: of every tournament, of one, or of one stage's players. */
export const fetchCgeSignUps = (body: Schemas['CgeSignUpsFetch'] = {}) => to('/api/cge-sign-ups/fetch', 'POST', body);
/** seasonResultsPath is where a season's played games download, as a CSV. */
export const seasonResultsPath = (slug: string, label: string) => `${season(slug, label)}/results.csv`;
/** exportPath is where every input table downloads, as a zip. */
export const exportPath = '/api/export';
/** gameChanges lists every game added, removed or replaced in admin, newest first. */
export const gameChanges = get('/api/game-changes');
/** makeGameChange adds, removes or replaces a game. */
export const makeGameChange = (body: Schemas['GameChangeRequest']) => to('/api/game-changes', 'POST', body);
/** editGameChange makes a change again as given, keeping its id. */
export const editGameChange = (id: number, body: Schemas['GameChangeRequest']) => to(`/api/game-changes/${id}`, 'PUT', body);
/** undoGameChange deletes a change, undoing it. */
export const undoGameChange = (id: number) => to(`/api/game-changes/${id}`, 'DELETE');
/** gameByCode finds the game with a replay code, trimmed. */
export const gameByCode = (code: string) => get(`/api/games/${encodeURIComponent(code.trim())}`);
/** seasonGroups lists a season's stages and groups, to add a game to. */
export const seasonGroups = (slug: string, label: string) => get(`${season(slug, label)}/groups`);
/** standingsCheck compares every stage's standings with its games. */
export const standingsCheck = get('/api/standings-check');

/** challengeEntries lists a view's challenge entries. */
export const challengeEntries = (view: ChallengeView) => get(view === 'all' ? '/api/challenges/entries' : `/api/challenges/entries?view=${view}`);
/** setChallengeEntry changes a challenge entry. */
export const setChallengeEntry = (id: number, change: Schemas['AdminChallengeEntryChange']) => to(`/api/challenges/entries/${id}`, 'PATCH', change);
/** mergeChallengeNames moves every entry under a name to the member of a TTA username. */
export const mergeChallengeNames = (name: string, member: string) => to('/api/challenges/names', 'POST', { from: name, to: member });

const channel = (id: string) => `/api/movies/channels/${encodeURIComponent(id)}`;
/** movieChannels is Movies' creators and their videos. */
export const movieChannels = get('/api/movies/channels');
/** startMoviesRun starts the Movies job for a creator's channel, or for every creator when null. */
export const startMoviesRun = (channelId: string | null) => to('/api/movies/run', 'POST', channelId === null ? {} : { channel: channelId });
/** addMovieChannel adds a creator to Movies. */
export const addMovieChannel = (body: Schemas['NewVideoChannel']) => to('/api/movies/channels', 'POST', body);
/** setMovieChannelIncludeAll sets whether every upload of a creator counts, or only those the TTA filter passes. */
export const setMovieChannelIncludeAll = (id: string, includeAll: boolean) => to(channel(id), 'PATCH', { include_all: includeAll });
/** removeMovieChannel removes a creator and their fetched videos. */
export const removeMovieChannel = (id: string) => to(channel(id), 'DELETE');
/** setVideoOverride shows a video (true) or keeps it off (false) whatever its verdict, or leaves it to its verdict (null). */
export const setVideoOverride = (id: string, override: boolean | null) => to(`/api/movies/videos/${encodeURIComponent(id)}`, 'PATCH', { override });
/** setVideoTagging sets a video's tags and its game, or the share code and players it waits with. */
export const setVideoTagging = (id: string, body: Schemas['VideoTagging']) => to(`/api/movies/videos/${encodeURIComponent(id)}/tagging`, 'PUT', body);
/** recheckMovies ties every video waiting for its game to it, where the game is now in our data. */
export const recheckMovies = () => to('/api/movies/recheck', 'POST', {});

/** addMember adds a member of the community. */
export const addMember = (member: Schemas['NewMember']) => to('/api/members', 'POST', member);
/** setMember changes a member's details. */
export const setMember = (id: number, change: Schemas['MemberChange']) => to(`/api/members/${id}`, 'PATCH', change);
/** removeMember removes a member added by mistake. */
export const removeMember = (id: number) => to(`/api/members/${id}`, 'DELETE');
/** banMember bans a member from taking part, with a reason. */
export const banMember = (id: number, reason: string) => to(`/api/members/${id}/ban`, 'PUT', { reason });
/** unbanMember lifts a member's ban. */
export const unbanMember = (id: number) => to(`/api/members/${id}/ban`, 'DELETE');

/** setAdmin adds or changes an admin. */
export const setAdmin = (id: string, name: string, role: string) => to(`/api/admins/${id}`, 'PUT', { name, role });
/** removeAdmin removes an admin. */
export const removeAdmin = (id: string) => to(`/api/admins/${id}`, 'DELETE');
/** unlinkAccount unlinks a player's account from its member. */
export const unlinkAccount = (account: number) => to(`/api/accounts/${account}/member`, 'DELETE');
/** removeAccount removes a player's account with every way in, signing the player out everywhere. */
export const removeAccount = (account: number) => to(`/api/accounts/${account}`, 'DELETE');
/** rulesets lists every ruleset, with what uses it. */
export const rulesets = get('/api/rulesets');
const trimmedRuleset = (r: Schemas['RulesetSetting']) => ({ ...r, name: r.name.trim(), description: r.description.trim() });
/** addRuleset makes a ruleset, trimmed. */
export const addRuleset = (r: Schemas['RulesetSetting']) => to('/api/rulesets', 'POST', trimmedRuleset(r));
/** setRuleset changes a ruleset, trimmed, for everything that uses it. */
export const setRuleset = (id: number, r: Schemas['RulesetSetting']) => to(`/api/rulesets/${id}`, 'PUT', trimmedRuleset(r));
/** removeRuleset removes a ruleset nothing uses. */
export const removeRuleset = (id: number) => to(`/api/rulesets/${id}`, 'DELETE');
/** addBadge makes a badge, trimmed. */
export const addBadge = (label: string, description: string) =>
  to('/api/badges', 'POST', { label: label.trim(), description: description.trim() });
/** setBadge changes a badge, trimmed. */
export const setBadge = (id: number, label: string, description: string) =>
  to(`/api/badges/${id}`, 'PUT', { label: label.trim(), description: description.trim() });
/** news lists every news item, with how many have seen each. */
export const news = get('/api/news');
/** addNews posts a news item. */
export const addNews = (n: Schemas['NewsSetting']) => to('/api/news', 'POST', n);
/** setNews changes a news item. */
export const setNews = (id: number, n: Schemas['NewsSetting']) => to(`/api/news/${id}`, 'PUT', n);
/** removeNews removes a news item. */
export const removeNews = (id: number) => to(`/api/news/${id}`, 'DELETE');
/** faqSections lists the tournaments FAQ's own sections, in their order. */
export const faqSections = get('/api/tournament-faq');
/** addFaqSection adds a section at the bottom of the FAQ. */
export const addFaqSection = (s: Schemas['FaqSection']) => to('/api/tournament-faq', 'POST', s);
/** setFaqSection changes a section's title and text. */
export const setFaqSection = (slug: string, s: Schemas['FaqSectionText']) => to(`/api/tournament-faq/${encodeURIComponent(slug)}`, 'PUT', s);
/** removeFaqSection removes a section. */
export const removeFaqSection = (slug: string) => to(`/api/tournament-faq/${encodeURIComponent(slug)}`, 'DELETE');
/** setFaqOrder puts the sections in the order given. */
export const setFaqOrder = (sections: string[]) => to('/api/tournament-faq-order', 'PUT', { sections });
/** removeBadge removes a badge. */
export const removeBadge = (id: number) => to(`/api/badges/${id}`, 'DELETE');
const holders = (b: Badge, players: string[]) =>
  to(`/api/badges/${b.id}`, 'PUT', { label: b.label, description: b.description, players });
/** giveBadge gives a saved badge to a player too, its label and description as saved. */
export const giveBadge = (b: Badge, player: string) =>
  holders(b, b.players.includes(player.trim()) ? b.players : [...b.players, player.trim()]);
/** takeBadge takes a saved badge from a player, its label and description as saved. */
export const takeBadge = (b: Badge, player: string) => holders(b, b.players.filter((p) => p !== player));
type EndpointSetting = Omit<Schemas['NotificationEndpointSetting'], 'format'>;
/** addEndpoint adds a Discord webhook to post notifications to. */
export const addEndpoint = (e: EndpointSetting) => to('/api/notification-endpoints', 'POST', { ...e, format: 'discord' });
/** setEndpoint changes a notification webhook. */
export const setEndpoint = (id: number, e: EndpointSetting) => to(`/api/notification-endpoints/${id}`, 'PUT', { ...e, format: 'discord' });
/** removeEndpoint removes a notification webhook. */
export const removeEndpoint = (id: number) => to(`/api/notification-endpoints/${id}`, 'DELETE');
/** testEndpoint posts a test message to a notification webhook. */
export const testEndpoint = (id: number) => to(`/api/notification-endpoints/${id}/test`, 'POST');
/** addTwitchFeed adds a Twitch streamer, as typed: their name or channel's address. */
export const addTwitchFeed = (login: string) => to('/api/twitch-feeds', 'POST', { login });
/** setTwitchFeed pauses or resumes a Twitch streamer. */
export const setTwitchFeed = (id: number, paused: boolean) => to(`/api/twitch-feeds/${id}`, 'PUT', { paused });
/** removeTwitchFeed removes a Twitch streamer, unsubscribing their events at Twitch. */
export const removeTwitchFeed = (id: number) => to(`/api/twitch-feeds/${id}`, 'DELETE');
/** addRSSFeed adds an RSS or Atom feed by its https address, as typed. */
export const addRSSFeed = (url: string) => to('/api/rss-feeds', 'POST', { url: url.trim() });
/** setRSSFeed pauses or resumes an RSS feed. */
export const setRSSFeed = (id: number, paused: boolean) => to(`/api/rss-feeds/${id}`, 'PUT', { paused });
/** removeRSSFeed removes an RSS feed. */
export const removeRSSFeed = (id: number) => to(`/api/rss-feeds/${id}`, 'DELETE');
/** addYouTubeFeed adds the YouTube Live feed, of Movies' channels' live streams. */
export const addYouTubeFeed = () => to('/api/youtube-feeds', 'POST');
/** setYouTubeFeed pauses or resumes the YouTube Live feed. */
export const setYouTubeFeed = (id: number, paused: boolean) => to(`/api/youtube-feeds/${id}`, 'PUT', { paused });
/** removeYouTubeFeed removes the YouTube Live feed. */
export const removeYouTubeFeed = (id: number) => to(`/api/youtube-feeds/${id}`, 'DELETE');
/** setCommand saves a Discord command's settings. */
export const setCommand = (name: string, setting: Schemas['DiscordCommandSetting']) => to(`/api/discord-bot/commands/${encodeURIComponent(name)}`, 'PUT', setting);
/** setTitle sets a player's title by hand, with its reason. */
export const setTitle = (player: string, title: string, reason: string) =>
  to(`/api/titles/${encodeURIComponent(player.trim())}`, 'PUT', { title, reason: reason.trim() });
/** clearTitle removes a title set by hand. */
export const clearTitle = (player: string) => to(`/api/titles/${encodeURIComponent(player.trim())}`, 'DELETE');

/** runs lists the rating runs. */
export const runs = get('/api/runs');
/** runChanges is how a run's results differ from the published run's. */
export const runChanges = (run: number) => get(`/api/runs/${run}/changes`);
/** startRun starts a rating run of every track, one after another. */
export const startRun = () => to('/api/runs', 'POST');
/** stopRun stops run, which must be the one going. */
export const stopRun = (run: number) => to(`/api/runs/${run}/stop`, 'POST');
/** publishRun makes a run the one the site shows. */
export const publishRun = (run: number) => to(`/api/runs/${run}/publish`, 'POST');
/** protectRun keeps a run from being deleted, or lets it be. */
export const protectRun = (run: number, on: boolean) => to(`/api/runs/${run}`, 'PATCH', { protected: on });
/** deleteRun deletes a run and its results. */
export const deleteRun = (run: number) => to(`/api/runs/${run}`, 'DELETE');

/** communityEditions lists the community leaderboard's editions. */
export const communityEditions = get('/api/community/editions');
/** createCommunityEdition makes a new community leaderboard edition. */
export const createCommunityEdition = (body: Schemas['CommunityEditionItem']) =>
  to('/api/community/editions', 'POST', body);
/** setCommunityEdition updates an edition of the community leaderboard. */
export const setCommunityEdition = (slug: string, patch: Schemas['CommunityEditionPatch']) =>
  to(`/api/community/editions/${encodeURIComponent(slug)}`, 'PATCH', patch);

/** features lists the site's features admin can hide. */
export const features = get('/api/features');
/** setFeature sets who a feature is shown to. */
export const setFeature = (feature: string, setting: Schemas['FeatureSetting']) => to(`/api/features/${encodeURIComponent(feature)}`, 'PUT', { setting });

const nostradamus = (slug: string) => `/api/nostradamus/${encodeURIComponent(slug)}`;
/** nostradamusGames lists the Nostradamus games. */
export const nostradamusGames = get('/api/nostradamus');
/** nostradamusGame is one Nostradamus game, its rounds and participants. */
export const nostradamusGame = (slug: string) => get(nostradamus(slug));
/** nostradamusAnswers is everyone's answers to a round. */
export const nostradamusAnswers = (slug: string, round: number) => get(`${nostradamus(slug)}/rounds/${round}/answers`);
/** addNostradamusGame makes a Nostradamus game over a tournament. */
export const addNostradamusGame = (body: Schemas['AdminNostradamusEditionNew']) => to('/api/nostradamus', 'POST', body);
/** setNostradamusFinished marks a game finished, or running again. */
export const setNostradamusFinished = (slug: string, finished: boolean) => to(`${nostradamus(slug)}/finished`, 'PUT', { finished });
/** addNostradamusRound drafts a round after the game's last. */
export const addNostradamusRound = (slug: string, round: Schemas['AdminNostradamusRoundDraft']) => to(`${nostradamus(slug)}/rounds`, 'POST', round);
/** setNostradamusRound changes a draft round. */
export const setNostradamusRound = (slug: string, id: number, round: Schemas['AdminNostradamusRoundDraft']) => to(`${nostradamus(slug)}/rounds/${id}`, 'PUT', round);
/** removeNostradamusRound removes a draft round. */
export const removeNostradamusRound = (slug: string, id: number) => to(`${nostradamus(slug)}/rounds/${id}`, 'DELETE');
/** addNostradamusQuestion adds a question to a draft round. */
export const addNostradamusQuestion = (slug: string, round: number, q: Schemas['AdminNostradamusQuestionDraft']) => to(`${nostradamus(slug)}/rounds/${round}/questions`, 'POST', q);
/** setNostradamusQuestion changes a draft round's question and its choices. */
export const setNostradamusQuestion = (slug: string, id: number, q: Schemas['AdminNostradamusQuestionDraft']) => to(`${nostradamus(slug)}/questions/${id}`, 'PUT', q);
/** removeNostradamusQuestion removes a draft round's question. */
export const removeNostradamusQuestion = (slug: string, id: number) => to(`${nostradamus(slug)}/questions/${id}`, 'DELETE');
/** publishNostradamusRound opens a draft for answers until a day and time on the clocks of a zone. */
export const publishNostradamusRound = (slug: string, id: number, deadline: Schemas['BlitzDeadlineSet']) => to(`${nostradamus(slug)}/rounds/${id}/publish`, 'POST', deadline);
/** unpublishNostradamusRound takes a published round back to a draft, to fix its questions. */
export const unpublishNostradamusRound = (slug: string, id: number) => to(`${nostradamus(slug)}/rounds/${id}/unpublish`, 'POST');
/** setNostradamusDeadline moves a published round's deadline to a day and time on the clocks of a zone. */
export const setNostradamusDeadline = (slug: string, id: number, deadline: Schemas['BlitzDeadlineSet']) => to(`${nostradamus(slug)}/rounds/${id}/deadline`, 'PUT', deadline);
/** closeNostradamusRound closes a round, publishing its results. */
export const closeNostradamusRound = (slug: string, id: number) => to(`${nostradamus(slug)}/rounds/${id}/close`, 'POST');
/** setNostradamusOutcome sets what happened for a question; none clears it. */
export const setNostradamusOutcome = (slug: string, id: number, outcome: string[]) => to(`${nostradamus(slug)}/questions/${id}/outcome`, 'PUT', { outcome });
/** setNostradamusBotAnswers replaces a bot's answers in an open round. */
export const setNostradamusBotAnswers = (slug: string, round: number, bot: number, answers: Schemas['NostradamusGiven'][]) =>
  to(`${nostradamus(slug)}/rounds/${round}/bots/${bot}/answers`, 'PUT', { answers });
/** addNostradamusParticipant adds a member as a blitz entrant names one (by id, or by TTA username with their details), or a bot by name and rule. */
export const addNostradamusParticipant = (slug: string, p: Schemas['AdminNostradamusEntrant']) => to(`${nostradamus(slug)}/participants`, 'POST', p);
/** setNostradamusStatus accepts or refuses a participant. */
export const setNostradamusStatus = (slug: string, id: number, status: Schemas['AdminNostradamusStatus']['status']) =>
  to(`${nostradamus(slug)}/participants/${id}/status`, 'PUT', { status });
/** linkNostradamusParticipant links a participant to the member of a TTA username; empty unlinks it. */
export const linkNostradamusParticipant = (slug: string, id: number, member: string) => to(`${nostradamus(slug)}/participants/${id}/member`, 'PUT', { member: member.trim() });

/** ImageBucket is a bucket images are kept in. */
export type ImageBucket = Schemas['ImageBucket'];
/** images lists a bucket's images. */
export const images = (bucket: ImageBucket) => get(`/api/images/${bucket}`);
/** uploadImage sends file to bucket under name, trimmed, or the file's own name when that is empty; the API checks and names it. */
export const uploadImage = (bucket: ImageBucket, file: File, name: string): Request => ({
  path: `/api/images/${bucket}?name=${encodeURIComponent(name.trim() || file.name)}`,
  init: { method: 'POST', file },
});
/** deleteImage deletes the image stored under key. */
export const deleteImage = (bucket: ImageBucket, key: string) => to(`/api/images/${bucket}/${encodeURIComponent(key)}`, 'DELETE');

/** TTA Pulse admin requests: seasons and pact violation reports. */
export const pulseSeasons = get('/api/pulse/seasons');
export const createPulseSeason = (body: Schemas['AdminPulseSeasonCreate']) => to('/api/pulse/seasons', 'POST', body);
export const updatePulseSeason = (slug: string, body: Schemas['AdminPulseSeasonPatch']) =>
  to(`/api/pulse/seasons/${encodeURIComponent(slug)}`, 'PATCH', body);
export const pulseReports = (state: 'open' | 'upheld' | 'dismissed' | '' = 'open') =>
  get(state ? `/api/pulse/reports?state=${encodeURIComponent(state)}` : '/api/pulse/reports');
export const resolvePulseReport = (reportId: number, body: Schemas['AdminPulseReportResolve']) =>
  to(`/api/pulse/reports/${reportId}/resolve`, 'POST', body);
/** feedback lists players' feedback, open first. */
export const feedback = get('/api/feedback');
/** resolveFeedback marks feedback backlogged, actioned or denied, with a note to the player. */
export const resolveFeedback = (id: number, body: Schemas['AdminFeedbackResolve']) => to(`/api/feedback/${id}/resolve`, 'POST', body);
/** deleteFeedback deletes feedback, for admins only. */
export const deleteFeedback = (id: number) => to(`/api/feedback/${id}`, 'DELETE');
export const pulseTeams = get('/api/pulse/teams');
export const resetPulseTeamName = (body: Schemas['AdminPulseTeamResetRequest']) =>
  to('/api/pulse/teams/reset-name', 'POST', body);
export const pulseBlocks = get('/api/pulse/blocks');
export const clearPulseBlock = (memberId: number) => to(`/api/pulse/blocks/${memberId}`, 'DELETE');

/** Card sprites: built-in and admin-learned leader/wonder icon templates. */
export const cardSprites = get('/api/card-sprites');
export const updateCardSprite = (spriteId: number, cardId: string) =>
  to(`/api/card-sprites/${spriteId}`, 'PATCH', { card_id: cardId });
export const deleteCardSprite = (spriteId: number) =>
  to(`/api/card-sprites/${spriteId}`, 'DELETE');
export const importGameCards = (body: Schemas['AdminGameCardsImportRequest']) =>
  to('/api/game-cards/import', 'POST', body);

/** replayCodes previews games matching the replay code export filters. */
export const replayCodes = (query: string) => get(`/api/replay-codes${query}`);
/** replayCodesTextPath is where filtered replay codes download as replay_codes.txt. */
export const replayCodesTextPath = (query: string) => `/api/replay-codes.txt${query}`;
