/** The compare page's address: the players, the tab, and what each tab shows of them. */
import type { Format } from '@ttac/shared/ratings';
import type { Measure } from './compare-charts';
import { FORMATS } from './leaderboard-view';
import { namesIn } from './results';

/** The tabs, as the address names them; the first is the one shown at first. */
export const COMPARE_TABS = ['results', 'over-time', 'head-to-head', 'ratings', 'win-chance'] as const;
export type CompareTab = (typeof COMPARE_TABS)[number];

const MEASURES: readonly Measure[] = ['group', 'beaten', 'rank'];

/** The most players compared: enough for a whole league group. */
export const MAX_COMPARED = 8;

/** The most players at a table, so in the odds. */
export const TABLE_SEATS = 4;

/** CompareView is what the compare page shows. */
export interface CompareView {
  tab: CompareTab;
  players: string[];
  /** Results: the tournaments chosen, none for all. */
  tournaments: string[];
  /** Results: every edition one of them played in, not only those they all did. */
  everyEdition: boolean;
  /** Over time: what is charted, null for the tournament's best. */
  measure: Measure | null;
  /** Head to head and Ratings: the games that count, 0 for all. */
  format: Format;
  /** Ratings: the conservative rating. */
  conservative: boolean;
  /** Win Chance: recent form counts. */
  recentForm: boolean;
  /** Win Chance: the players sit in the order given. */
  seated: boolean;
  /** Win Chance: their record against each other counts. */
  h2h: boolean;
}

/** parseCompareView reads the compare page's address. */
export function parseCompareView(params: URLSearchParams): CompareView {
  return {
    tab: COMPARE_TABS.find((t) => t === params.get('tab')) ?? 'results',
    players: namesIn(params, 'player').slice(0, MAX_COMPARED),
    tournaments: namesIn(params, 'tournament'),
    everyEdition: params.get('editions') === 'all',
    measure: MEASURES.find((m) => m === params.get('show')) ?? null,
    format: FORMATS.find((f) => String(f) === params.get('format')) ?? 0,
    conservative: params.get('curve') === 'conservative',
    recentForm: params.get('form') !== '0',
    seated: params.get('seated') === '1',
    h2h: params.get('h2h') === '1',
  };
}

/** compareParams writes the compare page's address, leaving out what is as it starts. */
export function compareParams(view: CompareView): URLSearchParams {
  const params = new URLSearchParams();
  for (const name of view.players) params.append('player', name);
  for (const name of view.tournaments) params.append('tournament', name);
  if (view.everyEdition) params.set('editions', 'all');
  if (view.tab !== 'results') params.set('tab', view.tab);
  if (view.measure !== null) params.set('show', view.measure);
  if (view.format !== 0) params.set('format', String(view.format));
  if (view.conservative) params.set('curve', 'conservative');
  if (!view.recentForm) params.set('form', '0');
  if (view.seated) params.set('seated', '1');
  if (view.h2h) params.set('h2h', '1');
  return params;
}

/** compareHref links to the compare page with a view's choices made. */
export function compareHref(chosen: Partial<CompareView>): string {
  return `/ratings/compare/?${compareParams({ ...parseCompareView(new URLSearchParams()), ...chosen })}`;
}

/** movedWinChance is where an address of the old Win Chance page is now: the same players and settings, in the same language. */
export function movedWinChance({ pathname, search }: Pick<Location, 'pathname' | 'search'>): string {
  const view = parseCompareView(new URLSearchParams(search));
  return `${pathname.replace(/winchance\/?$/, 'compare/')}?${compareParams({ ...view, tab: 'win-chance' })}`;
}
