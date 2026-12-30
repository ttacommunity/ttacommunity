import { tr } from '@ttac/shared/i18n';
import { videoTagValues, type components } from '@ttac/shared/api';
import { videoTagGroups } from '@ttac/shared/video-tags';
import { count, numberLocale } from '@ttac/shared/numbers';

export { videoTagGroups };

export type MovieCreator = components['schemas']['MovieCreator'];
export type MovieVideo = components['schemas']['MovieVideo'];
export type MoviesFeed = components['schemas']['MoviesFeed'];
export type MovieGame = components['schemas']['MovieGame'];
export type MovieTournament = components['schemas']['MovieTournament'];
export type VideoTag = components['schemas']['VideoTag'];

/** The words naming a video's Pulse match: its season and players. */
export type MoviePulseMatch = Pick<components['schemas']['MoviePulseMatch'], 'season_name' | 'players'>;
export type MovieSort = components['schemas']['MovieSort'];

/**
 * A view of the Movies page: the creators or player chosen (every creator when neither is), the search, the sort and the page,
 * and the filters: tags, the game's tournament, season and stage, up to four players who all played in it, or one game or TTA Pulse match.
 */
export interface MoviesView {
  creators: string[];
  player: string;
  /** Words the titles hold; empty for every title. */
  search: string;
  sort: MovieSort;
  page: number;
  tags: VideoTag[];
  tournament: string;
  season: string;
  stage: string;
  players: string[];
  game: number | null;
  pulseMatch: number | null;
}

/** The most players a view filters by. */
export const maxPlayers = 4;

/** The sorts the Movies page offers, in the order it shows them. */
export const movieSorts: readonly { value: MovieSort; label: string }[] = [
  { value: 'newest', label: tr('Newest') },
  { value: 'oldest', label: tr('Oldest') },
  { value: 'title', label: tr('Title') },
  { value: 'creator', label: tr('Creator') },
];

/** Reads a view from the page's address; an unknown sort or a bad page gives the default. */
export function moviesView(search: string): MoviesView {
  const q = new URLSearchParams(search);
  const sort = movieSorts.find((s) => s.value === q.get('sort'))?.value ?? 'newest';
  const page = Number(q.get('page') ?? '1');
  const tournament = (q.get('tournament') ?? '').trim();
  const season = tournament === '' ? '' : (q.get('season') ?? '').trim();
  const id = (key: string) => {
    const n = Number(q.get(key) ?? '');
    return Number.isInteger(n) && n >= 1 ? n : null;
  };
  const game = id('game');
  return {
    creators: q.getAll('creator'),
    player: q.get('player') ?? '',
    search: (q.get('q') ?? '').trim(),
    sort,
    page: Number.isInteger(page) && page >= 1 ? page : 1,
    tags: videoTagValues.filter((t) => q.getAll('tag').includes(t)),
    tournament,
    season,
    stage: season === '' ? '' : (q.get('stage') ?? '').trim(),
    players: q.getAll('players').reduce<string[]>((names, n) => withName(names, n), []),
    game,
    pulseMatch: game === null ? id('pulse_match') : null,
  };
}

/** withName adds a trimmed name to names unless it is blank, already there in any case, or would be a fifth. */
function withName(names: readonly string[], name: string): string[] {
  const n = name.trim();
  if (n === '' || names.length >= maxPlayers || names.some((x) => x.toLowerCase() === n.toLowerCase())) return [...names];
  return [...names, n];
}

/** Writes a view as both the page's address and the API's query, leaving out the defaults. */
export function moviesParams(view: MoviesView): URLSearchParams {
  const q = new URLSearchParams();
  if (view.player !== '') q.set('player', view.player);
  for (const c of view.creators) q.append('creator', c);
  if (view.search !== '') q.set('q', view.search);
  if (view.sort !== 'newest') q.set('sort', view.sort);
  if (view.page > 1) q.set('page', String(view.page));
  for (const t of view.tags) q.append('tag', t);
  if (view.tournament !== '') q.set('tournament', view.tournament);
  if (view.season !== '') q.set('season', view.season);
  if (view.stage !== '') q.set('stage', view.stage);
  for (const p of view.players) q.append('players', p);
  if (view.game !== null) q.set('game', String(view.game));
  if (view.pulseMatch !== null) q.set('pulse_match', String(view.pulseMatch));
  return q;
}

/** The channels a view chooses: its creators, or every channel of its player in any case; none for every creator. */
export function chosenCreators(view: MoviesView, creators: readonly MovieCreator[]): Set<string> {
  const player = view.player.toLowerCase();
  return new Set(creators.filter((c) => view.creators.includes(c.channel_id) || (player !== '' && c.player?.toLowerCase() === player)).map((c) => c.channel_id));
}

/** Shows the creators chosen (none for every creator), replacing a player's choice, back on the first page. */
export function withCreators(view: MoviesView, chosen: ReadonlySet<string>): MoviesView {
  return { ...view, creators: [...chosen], player: '', page: 1 };
}

/** Searches the words typed, trimmed (none clears the search), back on the first page. */
export function withSearch(view: MoviesView, typed: string): MoviesView {
  return { ...view, search: typed.trim(), page: 1 };
}

/** Chooses tags of one kind (none for all of that kind), keeping the other kinds', back on the first page. */
export function withKindTags(view: MoviesView, kind: readonly VideoTag[], chosen: ReadonlySet<string>): MoviesView {
  const tags = videoTagValues.filter((t) => (kind.includes(t) ? chosen.has(t) : view.tags.includes(t)));
  return { ...view, tags, page: 1 };
}

/** Chooses a tournament, season or stage, back on the first page: a new tournament clears its season and stage, a new season its stage. */
export function withPlace(view: MoviesView, change: Partial<Pick<MoviesView, 'tournament' | 'season' | 'stage'>>): MoviesView {
  if (change.tournament !== undefined) return { ...view, tournament: change.tournament, season: '', stage: '', page: 1 };
  if (change.season !== undefined) return { ...view, season: change.season, stage: '', page: 1 };
  return { ...view, stage: change.stage ?? view.stage, page: 1 };
}

/** Adds a player the videos' games all had, trimmed, once in any case and at most four, back on the first page. */
export function withPlayer(view: MoviesView, name: string): MoviesView {
  return { ...view, players: withName(view.players, name), page: 1 };
}

/** Drops a player from the filter, back on the first page. */
export function withoutPlayer(view: MoviesView, name: string): MoviesView {
  return { ...view, players: view.players.filter((p) => p !== name), page: 1 };
}

/** Clears the creators and every filter, keeping the search and sort, back on the first page. */
export function withoutFilters(view: MoviesView): MoviesView {
  return { ...view, creators: [], player: '', tags: [], tournament: '', season: '', stage: '', players: [], game: null, pulseMatch: null, page: 1 };
}

/** Shows every game's and Pulse match's videos again, back on the first page. */
export function withoutGame(view: MoviesView): MoviesView {
  return { ...view, game: null, pulseMatch: null, page: 1 };
}

/** How many kinds of filter a view has chosen: creators, tags, a tournament, players and a game or Pulse match, each once. */
export function filtersChosen(view: MoviesView): number {
  return [view.creators.length > 0 || view.player !== '', view.tags.length > 0, view.tournament !== '', view.players.length > 0, view.game !== null || view.pulseMatch !== null].filter(Boolean)
    .length;
}

/** A chosen filter as a chip: what it says, what removing it says, and the view without it. */
export interface ChosenFilter {
  key: string;
  label: string;
  removeLabel: string;
  next: MoviesView;
}

/** Each chosen filter of a view, in the drawer's order, the game or Pulse match last (named when given); the search and sort are not filters. */
export function chosenFilters(view: MoviesView, creators: readonly MovieCreator[], tournaments: readonly MovieTournament[], game: MovieGame | null, pulseMatch: MoviePulseMatch | null = null): ChosenFilter[] {
  const out: ChosenFilter[] = [];
  const add = (key: string, label: string, name: string, next: MoviesView) => out.push({ key, label, removeLabel: tr('Remove {name}', { name }), next });
  for (const t of view.tags) add(`tag:${t}`, `🏷️ ${t}`, t, { ...view, tags: view.tags.filter((x) => x !== t), page: 1 });
  if (view.tournament !== '') {
    const name = tournaments.find((t) => t.tournament === view.tournament)?.name ?? view.tournament;
    add('tournament', `🏆 ${name}`, name, withPlace(view, { tournament: '' }));
  }
  if (view.season !== '') add('season', `📅 ${view.season}`, `season ${view.season}`, withPlace(view, { season: '' }));
  if (view.stage !== '') add('stage', `🎯 ${view.stage}`, view.stage, withPlace(view, { stage: '' }));
  for (const p of view.players) add(`player:${p}`, `👤 ${p}`, p, withoutPlayer(view, p));
  const chosen = chosenCreators(view, creators);
  for (const c of creators.filter((c) => chosen.has(c.channel_id))) {
    add(`creator:${c.channel_id}`, `🎬 ${c.name}`, c.name, withCreators(view, new Set([...chosen].filter((id) => id !== c.channel_id))));
  }
  if (view.game !== null) {
    const name = game === null ? `game ${view.game}` : game.name;
    add('game', `🎲 ${name}`, name, withoutGame(view));
  }
  if (view.pulseMatch !== null) {
    const name = pulseMatch === null ? `game ${view.pulseMatch}` : pulseMatchLine(pulseMatch);
    add('game', `🎲 ${name}`, name, withoutGame(view));
  }
  return out;
}

/** A choice in a tournament, season or stage field, with how many videos it holds. */
export interface PlaceChoice {
  value: string;
  label: string;
  videos: number;
}

/** The tournaments shown videos' games are from, the chosen tournament's seasons (newest first) and the chosen season's stages. */
export function placeChoices(tournaments: readonly MovieTournament[], view: MoviesView): { tournaments: PlaceChoice[]; seasons: PlaceChoice[]; stages: PlaceChoice[] } {
  const tally = (rows: readonly MovieTournament[], key: (t: MovieTournament) => [string, string]): PlaceChoice[] => {
    const out: PlaceChoice[] = [];
    for (const t of rows) {
      const [value, label] = key(t);
      if (value === '') continue;
      const seen = out.find((c) => c.value === value);
      if (seen) seen.videos += t.videos;
      else out.push({ value, label, videos: t.videos });
    }
    return out;
  };
  const ofTournament = tournaments.filter((t) => t.tournament === view.tournament);
  const seasons = tally(ofTournament, (t) => [t.season, t.season]).sort((a, b) => b.value.localeCompare(a.value, undefined, { numeric: true }));
  return {
    tournaments: tally(tournaments, (t) => [t.tournament, t.name]),
    seasons: view.tournament === '' ? [] : seasons,
    stages: view.season === '' ? [] : tally(ofTournament.filter((t) => t.season === view.season), (t) => [t.stage, t.stage]),
  };
}

/** Names the players, in starting order, of a video's game we do not hold yet; "" when none are known. */
export function waitingLine(players: readonly string[]): string {
  return players.length === 0 ? '' : tr('Players: {players}', { players: players.join(', ') });
}

/** The line naming the TTA Pulse match a video shows: its season and its players in seat order. */
export function pulseMatchLine(match: MoviePulseMatch): string {
  return tr('TTA Pulse · {season} · {players}', { season: match.season_name, players: match.players.join(', ') });
}

/** What the page says when a view finds no video. */
export function nothingFound(view: MoviesView): string {
  const filtered = view.tags.length > 0 || view.tournament !== '' || view.players.length > 0 || view.game !== null || view.pulseMatch !== null;
  const some = view.creators.length > 0 || view.player !== '';
  if (view.search !== '') {
    const search = view.search;
    if (filtered) return tr('No video titles that match the chosen filters hold “{search}”.', { search });
    return some ? tr('No video titles from the chosen creators hold “{search}”.', { search }) : tr('No video titles hold “{search}”.', { search });
  }
  if (filtered) return tr('No videos match the chosen filters.');
  return some ? tr('No videos from the chosen creators yet.') : tr('No videos yet.');
}

/** How many videos the page shows from every creator. */
export function everyVideo(creators: readonly MovieCreator[]): number {
  return creators.reduce((n, c) => n + c.videos, 0);
}

/** Appends the next page's videos, leaving out any already shown: a new video moves each later page along by one. */
export function addPage(shown: readonly MovieVideo[], next: readonly MovieVideo[]): MovieVideo[] {
  const ids = new Set(shown.map((v) => v.video_id));
  return [...shown, ...next.filter((v) => !ids.has(v.video_id))];
}

/** Returns the standard YouTube watch URL for a video ID. */
export function youtubeWatchUrl(videoId: string): string {
  return `https://www.youtube.com/watch?v=${encodeURIComponent(videoId)}`;
}

/** Returns the privacy-enhanced YouTube embed URL for a video ID. */
export function youtubeEmbedUrl(videoId: string): string {
  return `https://www.youtube-nocookie.com/embed/${encodeURIComponent(videoId)}?autoplay=1&rel=0`;
}

/** Formats an ISO UTC timestamp in the viewer's local date. */
export function formatMovieDate(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return new Intl.DateTimeFormat(numberLocale(), { dateStyle: 'medium' }).format(d);
}

/** The Movies page filtered to a player's channels. */
export function moviesHref(player: string): string {
  return `/movies/?${new URLSearchParams({ player })}`;
}

/** Names a game's videos, by count, for its link to Movies: "Video", or "3 videos". */
export function gameVideosLabel(n: number): string {
  return n === 1 ? tr('Video') : tr('{count} videos', { count: count(n) });
}

/** What a videos link is for: a tournament game, by its match_id, or a TTA Pulse match. */
export type VideosOf = { game: number } | { pulseMatch: number };

/** The Movies page showing the videos of one game or Pulse match. */
export function moviesGameHref(of: VideosOf): string {
  return `/movies/?${new URLSearchParams('game' in of ? { game: String(of.game) } : { pulse_match: String(of.pulseMatch) })}`;
}
