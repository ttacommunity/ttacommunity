/** Upstream's leaderboard view: its options and filters, ranking, search, sort and paging, all in the browser. */
import { dateLocale, tr } from '@ttac/shared/i18n';
import type { Load } from '@ttac/shared/load';
import type { DeltaWindow as PastWindow, Format, History, Leaderboard, LeaderboardRow, Model, TitleCode, YearLeaderboard } from '@ttac/shared/ratings';
import { TRACKS, type Track } from '@ttac/shared/tracks';

/** Upstream's fixed cutoff, kept for a run that recorded no last game. */
const UPSTREAM_CUTOFF = '2025-05-31';

/** inactiveCutoff returns the date on or before which a last game makes a player inactive: 12 months before a board's last day (its list's, or for Live the run's last game). */
export function inactiveCutoff(lastGame: string | null): string {
  if (lastGame === null) return UPSTREAM_CUTOFF;
  const d = new Date(`${lastGame}T00:00:00Z`);
  d.setUTCFullYear(d.getUTCFullYear() - 1);
  return d.toISOString().slice(0, 10);
}

/** Rows a page, and the fewest opponents a player needs to appear by default. */
export const PER_PAGE = 50;
export const MIN_OPPONENTS = 30;

/** Below this many games an active player is provisional, on every board but a past year's. */
const PROVISIONAL_BELOW = 15;

export const ENGINES = ['glicko2_daneo', 'glicko2_std'] as const;
export type Engine = (typeof ENGINES)[number];
export type { Track };
const TRACK_SLUGS: readonly Track[] = TRACKS.map((t) => t.value);
export type ResetMode = 'continuous' | 'softer';
export type Status = 'active' | 'all' | 'inactive';
export type SortKey = 'rank' | 'name' | 'c_rating' | 'rating' | 'opps' | 'win_rate' | 'last_played';
export type Order = 'asc' | 'desc';
export type DeltaWindow = 'none' | PastWindow;
export type RatingDecimals = 0 | 1;
export type StatsView = 'season' | 'career';
const DELTAS: readonly DeltaWindow[] = ['none', 'last_update', 'month', 'quarter', 'year'];
const DECIMALS: readonly RatingDecimals[] = [0, 1];

/** FORMATS are the formats a view can show, all first. */
export const FORMATS: readonly Format[] = [0, 2, 3, 4];
const STATUSES: readonly Status[] = ['active', 'all', 'inactive'];
const SORTS: readonly SortKey[] = ['rank', 'name', 'c_rating', 'rating', 'opps', 'win_rate', 'last_played'];
// Upstream orders GM, M, P and G; the rest come in its database's order, which both its sites show as this.
const TITLES: readonly TitleCode[] = ['GM', 'M', 'P', 'G', 'SGM', 'WC', 'WCS', 'WCB', 'S', 'W', 'B'];

/** Everything the reader has chosen, as upstream's query parameters carry it. */
export interface View {
  ranking: Track;
  engine: Engine;
  reset: ResetMode;
  format: Format;
  status: Status;
  title: TitleCode | null;
  minOpps: number;
  delta: DeltaWindow;
  decimals: RatingDecimals;
  search: string;
  sort: SortKey;
  order: Order;
  page: number;
  /** A year's archive, or null for the live board. */
  year: number | null;
  /** In a year's archive, the record shown: that year's, or the career up to it. */
  stats: StatsView;
  /** Rank and rate by every game so far, unofficially, not by the run's monthly list. */
  live: boolean;
}

/** The choices remembered between visits, as upstream's session remembers them. */
export type Remembered = Partial<Pick<View, 'engine' | 'reset' | 'format' | 'delta' | 'decimals'>>;

export const DEFAULT_VIEW: View = {
  ranking: 'community',
  engine: 'glicko2_daneo',
  reset: 'continuous',
  format: 0,
  status: 'active',
  title: null,
  minOpps: MIN_OPPONENTS,
  delta: 'none',
  decimals: 0,
  search: '',
  sort: 'rank',
  order: 'asc',
  page: 1,
  year: null,
  stats: 'season',
  live: false,
};

/** defaultMinOpps is upstream's default minimum opponents: 30 live (0 for blitz/pulse), none in a year's archive. */
export function defaultMinOpps(year: number | null, ranking: Track = 'community'): number {
  if (year !== null || ranking === 'superblitz' || ranking === 'pulse') return 0;
  return MIN_OPPONENTS;
}

/** withRanking switches the rating track and updates minOpps to the new track's default when moving between standard and blitz/pulse. */
export function withRanking(view: View, ranking: Track): View {
  const prevDefault = defaultMinOpps(view.year, view.ranking);
  const nextDefault = defaultMinOpps(view.year, ranking);
  const minOpps = view.minOpps === prevDefault || prevDefault !== nextDefault ? nextDefault : view.minOpps;
  return { ...view, ranking, minOpps, page: 1 };
}

/** A row as the table rates it, with the player's Live figures when they have played since the list closed. */
export type BoardRow = LeaderboardRow & { liveNow?: { rating: number; c_rating: number } | null };
export type RankedRow = BoardRow & { displayRank: number; active: boolean; provisional: boolean };
type RatingList = Leaderboard['list'];

/**
 * boardRows are the rows the table rates and ranks by: the run's monthly list, players first rated since left out,
 * each with their Live figures if they have played since it closed; or with live, or for a run that kept no list,
 * every game so far.
 */
export function boardRows(rows: readonly LeaderboardRow[], list: RatingList, live: boolean): BoardRow[] {
  if (live || list === null) return rows.map((p) => ({ ...p, liveNow: null }));
  return rows.flatMap((p) => {
    if (p.list === null) return [];
    const played = p.last_played !== null && p.last_played > list.through;
    return [{ ...p, ...p.list, liveNow: played ? { rating: p.rating, c_rating: p.c_rating } : null }];
  });
}

/** monthName names a month ('YYYY-MM') in full: "December 2026". */
export const monthName = (month: string) =>
  new Date(`${month}-01T00:00:00Z`).toLocaleDateString(dateLocale(), { month: 'long', year: 'numeric', timeZone: 'UTC' });
const dayName = (day: string) =>
  new Date(`${day}T00:00:00Z`).toLocaleDateString(dateLocale(), { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'UTC' });

/** nextMonth is the month after a 'YYYY-MM' one. */
function nextMonth(month: string): string {
  const d = new Date(`${month}-01T00:00:00Z`);
  d.setUTCMonth(d.getUTCMonth() + 1);
  return d.toISOString().slice(0, 7);
}

/** shortDay is the day an instant falls on in a zone, as "1 Dec". */
function shortDay(at: string, zone: string): string {
  return new Date(at).toLocaleDateString(dateLocale(), { day: 'numeric', month: 'short', timeZone: zone });
}

/**
 * listLine names what the table is ranked by, above it: the run's list, its last day, and when it was published and
 * last corrected, as days in the reader's zone; or Live and the list it becomes; nothing for a run that kept no list.
 */
export function listLine(list: RatingList, live: boolean, zone = 'UTC'): string {
  if (list === null) return '';
  if (live) return tr('Live · unofficial until the {month} ratings', { month: monthName(nextMonth(list.month)) });
  const published = list.published_at === null ? '' : ` · ${tr('published {date}', { date: shortDay(list.published_at, zone) })}`;
  const corrected = list.corrected_at === null ? '' : ` · ${tr('corrected {date}', { date: shortDay(list.corrected_at, zone) })}`;
  return `${tr('{month} ratings · games to {date}', { month: monthName(list.month), date: dayName(list.through) })}${published}${corrected}`;
}

/**
 * ratedInLists says which monthly lists games played from first to last ('YYYY-MM-DD') count in: each game in the
 * list of the month after it finished. Nothing without both dates.
 */
export function ratedInLists(first: string | null, last: string | null): string {
  if (first === null || last === null) return '';
  const from = nextMonth(first.slice(0, 7));
  const to = nextMonth(last.slice(0, 7));
  return from === to ? tr('count in the {month} ratings', { month: monthName(from) }) : tr('count in the ratings of {first} to {last}', { first: monthName(from), last: monthName(to) });
}

/** ratingNote is a rating column's note, saying on the list what the figure and the bracketed Live one beside it are. */
export function ratingNote(note: string, list: RatingList, live: boolean): string {
  if (list === null || live) return note;
  const said = tr('Official: the {month} ratings, games to {date}. In brackets, Live: with this month’s games so far, official in the {next} ratings.', {
    month: monthName(list.month),
    date: dayName(list.through),
    next: monthName(nextMonth(list.month)),
  });
  return `${note} ${said}`;
}

function oneOf<T>(values: readonly T[], value: unknown): T | undefined {
  return values.find((v) => String(v) === value);
}

function whole(value: string | null, min: number): number | undefined {
  if (value === null || !/^\d+$/.test(value)) return undefined;
  const n = Number(value);
  return n >= min ? n : undefined;
}

/** parseView reads a view from upstream's parameters, then remembered choices, then the defaults. */
export function parseView(params: URLSearchParams, remembered: Remembered): View {
  const get = (k: string) => params.get(k);
  const order = oneOf<Order>(['asc', 'desc'], get('order'));
  const y = get('year') ?? '';
  const year = /^\d{4}$/.test(y) && Number(y) >= 2000 && Number(y) <= 2100 ? Number(y) : null;
  const ranking = oneOf(TRACK_SLUGS, get('ranking')) ?? DEFAULT_VIEW.ranking;
  const live = get('live') === '1';
  const delta = oneOf(DELTAS, get('delta')) ?? remembered.delta ?? DEFAULT_VIEW.delta;
  const decimals = oneOf(DECIMALS, get('decimals')) ?? remembered.decimals ?? DEFAULT_VIEW.decimals;
  return {
    ranking,
    engine: oneOf(ENGINES, get('model')) ?? remembered.engine ?? DEFAULT_VIEW.engine,
    reset: oneOf<ResetMode>(['continuous', 'softer'], get('reset_mode')) ?? remembered.reset ?? DEFAULT_VIEW.reset,
    format: oneOf(FORMATS, get('format')) ?? remembered.format ?? DEFAULT_VIEW.format,
    status: oneOf(STATUSES, get('status')) ?? DEFAULT_VIEW.status,
    title: oneOf(TITLES, get('title')) ?? null,
    minOpps: whole(get('min_opps'), 0) ?? defaultMinOpps(year, ranking),
    // The list does not change between updates, so only Live compares with the last one.
    delta: delta === 'last_update' && !live ? DEFAULT_VIEW.delta : delta,
    decimals,
    search: (get('search') ?? '').trim(),
    sort: oneOf(SORTS, get('sort')) ?? DEFAULT_VIEW.sort,
    order: order ?? DEFAULT_VIEW.order,
    page: whole(get('page'), 1) ?? DEFAULT_VIEW.page,
    year,
    stats: oneOf<StatsView>(['season', 'career'], get('stats_view')) ?? DEFAULT_VIEW.stats,
    live,
  };
}

/**
 * viewParams writes a view as upstream's parameters, leaving out what equals the defaults. An explicit link always
 * names the remembered choices, so it shows the same view in any browser.
 */
export function viewParams(view: View, explicit = false): URLSearchParams {
  const p = new URLSearchParams();
  const remembered = new Set(['model', 'reset_mode', 'format']);
  const put = (k: string, v: string, d: string) => (v !== d || (explicit && remembered.has(k))) && p.set(k, v);
  put('ranking', view.ranking, DEFAULT_VIEW.ranking);
  put('model', view.engine, DEFAULT_VIEW.engine);
  put('reset_mode', view.reset, DEFAULT_VIEW.reset);
  put('format', String(view.format), String(DEFAULT_VIEW.format));
  put('status', view.status, DEFAULT_VIEW.status);
  put('title', view.title ?? '', '');
  put('min_opps', String(view.minOpps), String(defaultMinOpps(view.year, view.ranking)));
  put('delta', view.delta, DEFAULT_VIEW.delta);
  put('decimals', String(view.decimals), String(DEFAULT_VIEW.decimals));
  put('search', view.search, '');
  put('sort', view.sort, DEFAULT_VIEW.sort);
  put('order', view.order, DEFAULT_VIEW.order);
  put('page', String(view.page), '1');
  put('year', view.year === null ? '' : String(view.year), '');
  put('stats_view', view.stats, DEFAULT_VIEW.stats);
  put('live', view.live ? '1' : '', '');
  return p;
}

/** resetApplies reports whether the engine has a season-reset model: GlickoD alone does. */
export function resetApplies(engine: Engine): boolean {
  return engine === 'glicko2_daneo';
}

/** modelOf returns the stored model a view reads: the engine, with the season reset where the engine has one. */
export function modelOf(view: View): Model {
  const softer = view.reset === 'softer' && resetApplies(view.engine) ? '_softer' : '';
  return `${view.engine}${softer}` as Model;
}

const byName = (a: { name: string }, b: { name: string }) => (a.name < b.name ? -1 : a.name > b.name ? 1 : 0);

/**
 * rankPool keeps the players the status, opponent and title filters allow, ranked 1… by conservative rating. Active
 * means a last game after cutoff (inactiveCutoff), or in a year's archive, being among those who played that year.
 */
export function rankPool(
  rows: readonly BoardRow[],
  view: View,
  playedInYear?: ReadonlySet<string>,
  cutoff: string = UPSTREAM_CUTOFF,
): RankedRow[] {
  return rows
    .map((p) => {
      const active =
        view.year !== null && playedInYear
          ? playedInYear.has(p.name)
          : p.last_played !== null && p.last_played > cutoff;
      return { ...p, displayRank: 0, active, provisional: active && view.year === null && p.games < PROVISIONAL_BELOW };
    })
    .filter(
      (p) =>
        p.opponents >= view.minOpps &&
        (view.status === 'all' || p.active === (view.status === 'active')) &&
        (view.title === null || p.title?.code === view.title),
    )
    .sort((a, b) => b.c_rating - a.c_rating || byName(a, b))
    .map((p, i) => ({ ...p, displayRank: i + 1 }));
}

function matches(p: RankedRow, term: string): boolean {
  const t = term.toLowerCase();
  return p.name.toLowerCase().includes(t) || p.country?.toLowerCase() === t;
}

/** ParsedSearch separates positive matching terms from negative exclusion terms. */
export interface ParsedSearch {
  positive: string[];
  negative: string[];
}

/** parseSearch parses a search string into positive and negative exclusion terms. */
export function parseSearch(term: string): ParsedSearch {
  if (term.trim() === '') return { positive: [], negative: [] };
  const rawTerms = term.split(',').map((t) => t.trim()).filter((t) => t !== '');
  const positive: string[] = [];
  const negative: string[] = [];
  for (const t of rawTerms) {
    if (t.startsWith('-') || t.startsWith('!')) {
      const stripped = t.slice(1).trim();
      if (stripped !== '') negative.push(stripped);
    } else {
      positive.push(t);
    }
  }
  return { positive, negative };
}

/** excludePlayer adds a negative exclusion term for playerName to term, deduplicating and removing positive match. */
export function excludePlayer(term: string, playerName: string): string {
  const target = playerName.trim();
  if (!target) return term;
  const { negative } = parseSearch(term);
  if (negative.some((n) => n.toLowerCase() === target.toLowerCase())) {
    return term;
  }
  const parts = term
    .split(',')
    .map((t) => t.trim())
    .filter((t) => {
      if (t === '') return false;
      if (!t.startsWith('-') && !t.startsWith('!') && t.toLowerCase() === target.toLowerCase()) {
        return false;
      }
      return true;
    });
  parts.push(`-${target}`);
  return parts.join(', ');
}

/** includePlayer removes any negative exclusion for playerName from term. */
export function includePlayer(term: string, playerName: string): string {
  const target = playerName.trim().toLowerCase();
  if (!target) return term;
  const parts = term
    .split(',')
    .map((t) => t.trim())
    .filter((t) => {
      if (t === '') return false;
      if (t.startsWith('-') || t.startsWith('!')) {
        return t.slice(1).trim().toLowerCase() !== target;
      }
      return true;
    });
  return parts.join(', ');
}

/**
 * search applies upstream's search: a comma list shows its players; one term jumps to an exact name or a single
 * match, keeping the whole table; otherwise only the matches show, with their ranks. Negative terms (- or !)
 * exclude players matching that term.
 */
export function search(pool: RankedRow[], term: string): { rows: RankedRow[]; jumpTo: string | null } {
  if (term === '') return { rows: pool, jumpTo: null };
  const exact = pool.find((p) => p.name.toLowerCase() === term.toLowerCase());
  if (exact) return { rows: pool, jumpTo: exact.name };
  const { positive, negative } = parseSearch(term);
  const notExcluded = (p: RankedRow) => !negative.some((neg) => matches(p, neg));

  if (term.includes(',') || negative.length > 0) {
    if (positive.length === 0) {
      return { rows: pool.filter(notExcluded), jumpTo: null };
    }
    return {
      rows: pool.filter((p) => positive.some((t) => matches(p, t)) && notExcluded(p)),
      jumpTo: null,
    };
  }

  const found = pool.filter((p) => matches(p, term));
  if (found.length === 1) return { rows: pool, jumpTo: found[0].name };
  return { rows: found, jumpTo: null };
}

/** Players a search matches that the filters hide, and the view that shows them. */
export type Hidden = { names: string[]; reasons: ('opponents' | 'activity' | 'title')[]; show: View };

/**
 * hiddenMatches returns the players a search matches only outside the filters (minimum opponents, activity, title),
 * which filters hide them, and the view that relaxes just those; null when the search finds someone shown, or nobody.
 */
export function hiddenMatches(
  rows: readonly LeaderboardRow[],
  view: View,
  term: string,
  playedInYear?: ReadonlySet<string>,
  cutoff?: string,
): Hidden | null {
  if (term === '' || search(rankPool(rows, view, playedInYear, cutoff), term).rows.length > 0) return null;
  const terms = term.split(',').map((t) => t.trim()).filter((t) => t !== '');
  const found = rankPool(rows, { ...view, minOpps: 0, status: 'all', title: null }, playedInYear, cutoff).filter((p) =>
    terms.some((t) => matches(p, t)),
  );
  if (found.length === 0) return null;
  const fewOpps = found.filter((p) => p.opponents < view.minOpps);
  const inactive = view.status !== 'all' && found.some((p) => p.active !== (view.status === 'active'));
  const otherTitle = view.title !== null && found.some((p) => p.title?.code !== view.title);
  const reasons: Hidden['reasons'] = [];
  if (fewOpps.length > 0) reasons.push('opponents');
  if (inactive) reasons.push('activity');
  if (otherTitle) reasons.push('title');
  return {
    names: found.map((p) => p.name),
    reasons,
    show: {
      ...view,
      minOpps: fewOpps.length > 0 ? Math.min(...fewOpps.map((p) => p.opponents)) : view.minOpps,
      status: inactive ? 'all' : view.status,
      title: otherTitle ? null : view.title,
      page: 1,
    },
  };
}

/** hiddenNote says who a search found behind the filters, and which filters hide them. */
export function hiddenNote(h: Hidden, view: View, term: string): string {
  const why = h.reasons.map((r) =>
    r === 'opponents' ? tr('the minimum of {count} opponents', { count: view.minOpps }) : r === 'activity' ? tr(view.status === 'active' ? 'the Active only filter' : 'the Inactive only filter') : tr('the {title} title filter', { title: view.title ?? '' }),
  );
  const filters = why.join(tr(' and '));
  if (h.names.length > 1) return tr('{count} players matching "{search}" are hidden by {filters}.', { count: h.names.length, search: term, filters });
  return h.reasons.includes('opponents')
    ? tr('{name} is hidden by {filters} ({played} played).', { name: h.names[0], filters, played: h.show.minOpps })
    : tr('{name} is hidden by {filters}.', { name: h.names[0], filters });
}

/** Whether a board shows a player: shown; hidden by its filters, with why and the view that shows them; or absent. */
export type PlayerOnBoard = { kind: 'shown' | 'absent' } | { kind: 'hidden'; note: string; show: View };

/** findPlayer says whether the view's filters show the player of exactly this name. */
export function findPlayer(rows: readonly LeaderboardRow[], view: View, name: string, playedInYear?: ReadonlySet<string>, cutoff?: string): PlayerOnBoard {
  const own = rows.filter((p) => p.name.toLowerCase() === name.toLowerCase());
  if (own.length === 0) return { kind: 'absent' };
  const asked = { ...view, search: name };
  const hidden = hiddenMatches(own, asked, name, playedInYear, cutoff);
  return hidden === null ? { kind: 'shown' } : { kind: 'hidden', note: hiddenNote(hidden, asked, name), show: hidden.show };
}

const sortValue: Record<Exclude<SortKey, 'name' | 'last_played'>, (p: RankedRow) => number> = {
  rank: (p) => p.displayRank,
  c_rating: (p) => p.c_rating,
  rating: (p) => p.rating,
  opps: (p) => p.opponents,
  win_rate: (p) => p.win_rate,
};

/** sortRows orders rows by a column, ties by rank. */
export function sortRows(rows: RankedRow[], key: SortKey, order: Order): RankedRow[] {
  const cmp = (a: RankedRow, b: RankedRow): number => {
    if (key === 'name') return byName(a, b);
    if (key === 'last_played') return (a.last_played ?? '').localeCompare(b.last_played ?? '');
    return sortValue[key](a) - sortValue[key](b);
  };
  const dir = order === 'asc' ? 1 : -1;
  return [...rows].sort((a, b) => dir * cmp(a, b) || a.displayRank - b.displayRank);
}

/** nextSort is the sort a column header chooses: rank and name start ascending, the numbers descending. */
export function nextSort(view: View, key: SortKey): { sort: SortKey; order: Order } {
  const first: Order = key === 'rank' || key === 'name' ? 'asc' : 'desc';
  const flipped: Order = first === 'asc' ? 'desc' : 'asc';
  return { sort: key, order: view.sort === key && view.order === first ? flipped : first };
}

/** sortWay says which way view sorts by column key, as aria-sort says it, or undefined when it sorts by another. */
export function sortWay(view: View, key: SortKey): 'ascending' | 'descending' | undefined {
  if (view.sort !== key) return undefined;
  return view.order === 'desc' ? 'descending' : 'ascending';
}

/** page returns one page of rows: the page of the player jumped to, or the page asked for, within range. */
export function page(rows: RankedRow[], asked: number, jumpTo: string | null) {
  const pages = Math.max(1, Math.ceil(rows.length / PER_PAGE));
  const at = jumpTo === null ? -1 : rows.findIndex((p) => p.name === jumpTo);
  const n = at >= 0 ? Math.floor(at / PER_PAGE) + 1 : Math.min(Math.max(asked, 1), pages);
  return { rows: rows.slice((n - 1) * PER_PAGE, n * PER_PAGE), page: n, pages, total: rows.length };
}

/** viewAtPage is the view at another page, without a search that jumped to a player: that keeps to the player's page. */
export function viewAtPage(view: View, page: number, jumpTo: string | null): View {
  return { ...view, page, search: jumpTo === null ? view.search : '' };
}

/** hasOptions reports whether any option differs from upstream's defaults (the Options button's "Active"). */
export function hasOptions(view: View): boolean {
  return (
    view.ranking !== DEFAULT_VIEW.ranking ||
    view.engine !== DEFAULT_VIEW.engine ||
    view.reset !== DEFAULT_VIEW.reset ||
    view.decimals !== DEFAULT_VIEW.decimals ||
    hasFilters({ ...view, search: '' })
  );
}

/** A chosen filter as a chip: what it says, what removing it says, whether it leaves a player out, and the view without it. */
export interface ChosenFilter {
  key: string;
  label: string;
  removeLabel: string;
  out: boolean;
  next: View;
}

const trackNames: Record<Track, string> = {
  community: 'Standard',
  superblitz: 'SuperBlitz',
  community_superblitz: 'Standard + SuperBlitz',
  pulse: 'Pulse',
};

const deltaNames: Record<DeltaWindow, string> = {
  none: 'None',
  last_update: 'Last Update',
  month: '1M',
  quarter: '3M',
  year: '1Y',
};

/** chosenFilters lists each filter of a view that differs from the default, as a chip; removing one goes back to the first page. */
export function chosenFilters(view: View): ChosenFilter[] {
  const out: ChosenFilter[] = [];
  const add = (key: string, label: string, removeLabel: string, next: View, excludes = false) =>
    out.push({ key, label, removeLabel, out: excludes, next: { ...next, page: 1 } });
  const { positive, negative } = parseSearch(view.search);
  for (const name of new Set(positive)) {
    const rest = [...positive.filter((p) => p !== name), ...negative.map((n) => `-${n}`)];
    add(`search:${name}`, tr('Search: "{name}"', { name }), tr('Remove {name} from search', { name }), { ...view, search: rest.join(', ') });
  }
  for (const name of new Set(negative)) {
    add(`out:${name}`, tr('Excluded: "{name}"', { name }), tr('Remove exclusion for {name}', { name }), { ...view, search: includePlayer(view.search, name) }, true);
  }
  if (view.live) add('live', tr('Ranked by: Live (unofficial)'), tr('Rank by the monthly ratings'), { ...view, live: false });
  if (view.title !== null) add('title', tr('Title: {title}', { title: view.title }), tr('Clear title filter'), { ...view, title: null });
  if (view.status !== DEFAULT_VIEW.status) {
    add('status', tr('Status: {status}', { status: tr(view.status === 'all' ? 'All' : 'Inactive') }), tr('Clear status filter'), { ...view, status: DEFAULT_VIEW.status });
  }
  if (view.delta !== DEFAULT_VIEW.delta) add('delta', `Δ: ${tr(deltaNames[view.delta])}`, tr('Turn off deltas'), { ...view, delta: DEFAULT_VIEW.delta });
  if (view.ranking !== DEFAULT_VIEW.ranking) add('track', tr('Track: {track}', { track: tr(trackNames[view.ranking]) }), tr('Reset rating track'), withRanking(view, DEFAULT_VIEW.ranking));
  const minOpps = defaultMinOpps(view.year, view.ranking);
  if (view.minOpps !== minOpps) add('minOpps', tr('Min Opponents: ≥{count}', { count: view.minOpps }), tr('Clear minimum opponents'), { ...view, minOpps });
  return out;
}

/** withoutFilters clears every filter, keeping the board chosen (track, engine, reset, format, year), on the first page in the default sort. */
export function withoutFilters(view: View): View {
  const { ranking, engine, reset, format, year, stats } = view;
  return { ...DEFAULT_VIEW, ranking, engine, reset, format, year, stats, minOpps: defaultMinOpps(year, ranking) };
}

/** hasFilters reports whether a filter that "Clear filters" clears is chosen. */
export function hasFilters(view: View): boolean {
  return (
    view.search !== '' ||
    view.title !== null ||
    view.status !== DEFAULT_VIEW.status ||
    view.minOpps !== defaultMinOpps(view.year, view.ranking) ||
    view.live ||
    view.delta !== DEFAULT_VIEW.delta
  );
}

/** suggest returns up to 12 players for the last term typed: exact, then prefix, then substring matches. */
export function suggest<T extends { name: string }>(rows: readonly T[], input: string): T[] {
  let q = (input.split(',').pop() ?? '').trim().toLowerCase();
  if (q.startsWith('-') || q.startsWith('!')) q = q.slice(1).trim();
  if (q.length < 2) return [];
  const group = (name: string) => (name.toLowerCase() === q ? 0 : name.toLowerCase().startsWith(q) ? 1 : 2);
  return rows
    .filter((p) => p.name.toLowerCase().includes(q))
    .sort((a, b) => group(a.name) - group(b.name) || byName(a, b))
    .slice(0, 12);
}

/** pickPlayer returns the name typed in full (any case), else the top suggestion for it, else null. */
export function pickPlayer(names: readonly string[], typed: string): string | null {
  const t = typed.trim().toLowerCase();
  const exact = names.find((n) => n.toLowerCase() === t);
  if (exact !== undefined) return exact;
  return suggest(names.map((name) => ({ name })), t)[0]?.name ?? null;
}

/** titlesInOrder orders title codes as upstream does, GM, M, P and G first, each once. */
export function titlesInOrder(codes: readonly (TitleCode | undefined)[]): TitleCode[] {
  const held = new Set(codes);
  return TITLES.filter((t) => held.has(t));
}

/** titleOptions lists the titles some row holds, in titlesInOrder's order. */
export function titleOptions(rows: readonly LeaderboardRow[]): TitleCode[] {
  return titlesInOrder(rows.map((p) => p.title?.code));
}

/** Delta is a player's change over the chosen window, and their rank then (null without a past rating). */
export type Delta = { c_rating: number; rating: number; pastRank: number | null };

/**
 * deltas returns each row's rating and C-rating now minus on the past board, and their rank on it (0 and null for a
 * player not on it).
 */
export function deltas(rows: readonly LeaderboardRow[], past: History['players']): Map<string, Delta> {
  const then = new Map(past.map((h) => [h.name, h]));
  return new Map(
    rows.map((p) => {
      const h = then.get(p.name);
      return [
        p.name,
        h ? { c_rating: p.c_rating - h.c_rating, rating: p.rating - h.rating, pastRank: h.rank } : { c_rating: 0, rating: 0, pastRank: null },
      ];
    }),
  );
}

/**
 * rankNow is the rank a player's past rank is compared with: on the live board the run's own, every player counted as
 * on the past board; in a year's archive the rank shown, as yearDeltas ranks the year before.
 */
export function rankNow(p: RankedRow, view: View): number | null {
  return view.year === null ? p.rank : p.displayRank;
}

/** rankChange is how many places a player rose since the window's start (past rank minus the rank now), or 0. */
export function rankChange(d: Delta | undefined, shownRank: number | null): number {
  return d?.pastRank == null || shownRank === null ? 0 : d.pastRank - shownRank;
}

/**
 * csvUrl is the API's CSV of the table as shown, or of every player, inactive too, with the same title and search; in
 * a year's archive, that year's board in the record view shown.
 */
export function csvUrl(api: string, run: number, view: View, everyone: boolean): string {
  const q = new URLSearchParams({
    model: modelOf(view),
    format: String(view.format),
    status: everyone ? 'all' : view.status,
    min_opps: String(everyone ? 0 : view.minOpps),
  });
  if (view.title !== null) q.set('title', view.title);
  if (view.search !== '') q.set('search', view.search);
  q.set('sort', view.sort);
  q.set('order', view.order);
  if (view.year !== null) {
    q.set('year', String(view.year));
    q.set('stats_view', view.stats);
  } else if (view.live) q.set('live', 'true');
  return `${api.replace(/\/+$/, '')}/v1/runs/${run}/leaderboard.csv?${q}`;
}

/** boardOfYear gives the board a year's archive is shown as: the year's run with the chosen model and format, and no live players, as its rows come from the year (yearRows). */
export function boardOfYear(year: YearLeaderboard, model: Model, format: Format): Leaderboard {
  return { run_id: year.run_id, model, format, list: null, players: [] };
}

/**
 * yearRows turns a year's board into leaderboard rows carrying the season or career record, and names the players
 * who played that year (the archive's "active").
 */
export function yearRows(board: YearLeaderboard, stats: StatsView): { rows: LeaderboardRow[]; played: Set<string> } {
  const rows = board.players.map((p): LeaderboardRow => {
    const r = stats === 'career' ? p.career : p.season;
    return {
      rank: null,
      rank_delta: 0,
      list: null,
      name: p.name,
      rating: p.rating,
      rd: p.rd,
      c_rating: p.c_rating,
      games: r.opponents,
      opponents: r.opponents,
      wins: r.wins,
      losses: r.losses,
      draws: r.draws,
      win_rate: r.win_rate,
      last_played: p.last_played,
      country: p.country,
      title: p.title,
      has_videos: p.has_videos,
    };
  });
  return { rows, played: new Set(board.players.filter((p) => p.season.opponents > 0).map((p) => p.name)) };
}

/** yearDeltas returns each player's change since the previous year's end, and their rank then among the board's players; 0 without a rating then. */
export function yearDeltas(board: YearLeaderboard): Map<string, Delta> {
  const before = board.players.flatMap((p) => (p.previous ? [{ name: p.name, c_rating: p.previous.c_rating }] : []));
  before.sort((a, b) => b.c_rating - a.c_rating || a.name.localeCompare(b.name));
  const pastRank = new Map(before.map((h, i) => [h.name, i + 1]));
  return new Map(
    board.players.map((p) => [
      p.name,
      p.previous
        ? { c_rating: p.c_rating - p.previous.c_rating, rating: p.rating - p.previous.rating, pastRank: pastRank.get(p.name) ?? null }
        : { c_rating: 0, rating: 0, pastRank: null },
    ]),
  );
}

/** shownChanges is the delta column: nothing while it is off or its board loads, a year's own changes, else against the past board (none when that could not load). */
export function shownChanges(
  shown: { board: { players: readonly LeaderboardRow[] }; year: YearLeaderboard | null } | null,
  delta: DeltaWindow,
  past: Load<{ players: History['players'] }>,
): Map<string, Delta> | null {
  if (shown === null || delta === 'none') return null;
  if (shown.year !== null) return yearDeltas(shown.year);
  if (past.kind === 'loading') return null;
  if (past.kind === 'error') return new Map();
  return deltas(shown.board.players, past.data.players);
}
