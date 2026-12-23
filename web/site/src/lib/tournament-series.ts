/** Upstream's Hall of Fame series pages: the series tabs, the majors and circuits, and how their figures are written. */
import { tr } from '@ttac/shared/i18n';
import { count } from '@ttac/shared/numbers';
import { isCircuit } from '@ttac/shared/circuits';
import type { Legend, Series, SeriesMember } from '@ttac/shared/ratings';
import type { RegulationsBox } from './catalogue-view';

export { CIRCUITS, type Circuit } from '@ttac/shared/circuits';

/** A tab in the series bar: the Hall of Fame overview or one series. */
export interface SeriesTab {
  slug: 'overview' | Series | 'worlds' | 'grand_slams' | 'ladders';
  icon: string;
  label: string;
}

/** The series bar's tabs, in upstream's order. */
export const SERIES_NAV: SeriesTab[] = [
  { slug: 'overview', icon: '🏆', label: tr('Overview') },
  { slug: 'international', icon: '🌐', label: 'International (3/4P)' },
  { slug: 'intermezzo', icon: '⚔️', label: 'Intermezzo (3P)' },
  { slug: 'royal_league', icon: '👑', label: 'Royal League (2P)' },
  { slug: 'worlds', icon: '🏆', label: 'World Championship' },
  { slug: 'grand_slams', icon: '🎾', label: 'Grand Slams' },
  { slug: 'ladders', icon: '🪜', label: tr('Competitive Ladders') },
];

/** The tabs whose page exists yet; the others show without a link. */
export const BUILT: ReadonlySet<SeriesTab['slug']> = new Set([
  'overview',
  'international',
  'intermezzo',
  'royal_league',
  'worlds',
  'grand_slams',
  'ladders',
]);

/** seriesHref returns the address of a series' page (a major's own tournament page), or of the Hall of Fame for the overview. */
export function seriesHref(slug: SeriesTab['slug']): string {
  if (slug === 'overview') return '/ratings/hall_of_fame/';
  return isCircuit(slug) ? `/ratings/hall_of_fame/${slug}/` : `/ratings/tournaments/?t=${slug}`;
}

/** A major: one tournament, whose page is its own; its card, header, rules and stories are written in admin. */
export interface Major {
  slug: Series;
  /** The name the Hall of Fame gives it, as upstream's. */
  name: string;
}

/** The four majors, in the series bar's order. */
export const MAJORS: Major[] = [
  { slug: 'international', name: 'International Championship' },
  { slug: 'intermezzo', name: 'Intermezzo Championship' },
  { slug: 'royal_league', name: 'Royal League' },
  { slug: 'worlds', name: 'Through the Ages World Championship' },
];

/** majorName returns the Hall of Fame's name for a major, or undefined for any other tournament. */
export function majorName(slug: string): string | undefined {
  return MAJORS.find((m) => m.slug === slug)?.name;
}

/** circuitEra writes a circuit's "Historical Era" from the day of its first game, or says it has none. */
export function circuitEra(firstGame: string | null): string {
  return firstGame === null ? tr('No games yet') : tr('{year} – Present', { year: firstGame.slice(0, 4) });
}

/** circuitBox lists a circuit's tournaments that have a format in brief, each after its name, as its format and regulations; null for none. */
export function circuitBox(members: readonly SeriesMember[]): RegulationsBox | null {
  const lines = members.filter((m) => (m.format ?? '').trim() !== '').map((m) => `${m.name}: ${(m.format ?? '').trim()}`);
  return lines.length === 0 ? null : { lines, source: null };
}

/** circuitTitle is a circuit page's document title, by the circuit's name. */
export function circuitTitle(name: string): string {
  return tr('{name} | Tournaments Circuit', { name });
}

/** medalCells returns a board row's gold, silver, bronze and total cells; a board without medals leaves them empty, as upstream. */
export function medalCells(row: { gold: number | null; silver: number | null; bronze: number | null }): string[] {
  const { gold, silver, bronze } = row;
  if (gold === null || silver === null || bronze === null) return ['', '', '', ''];
  return [gold, silver, bronze, gold + silver + bronze].map(String);
}

type BoardRow = { gold: number | null; silver: number | null; bronze: number | null; games: number | null; wins: number | null; win_rate: number | null };

/** boardCells returns a trophyboard's column headings, their classes and cells: medals, a ladder's games, wins and win rate, or its top-tier wins alone. */
export function boardCells(rows: readonly BoardRow[]): { headings: string[]; classes: string[]; rows: string[][] } {
  if (rows.length > 0 && rows.every((r) => r.gold === null && r.games === null && r.wins !== null)) {
    return { headings: [`🏆 ${tr('Top-tier wins')}`], classes: ['medal-gold'], rows: rows.map((r) => [String(r.wins)]) };
  }
  if (rows.some((r) => r.gold === null && r.wins !== null)) {
    const n = (x: number | null) => (x === null ? '' : count(x));
    return {
      headings: [tr('Games'), tr('Wins'), tr('Win %')],
      classes: ['', '', ''],
      rows: rows.map((r) => [n(r.games), n(r.wins), r.win_rate === null ? '' : `${r.win_rate.toFixed(1)}%`]),
    };
  }
  return {
    headings: [tr('🥇 Gold'), tr('🥈 Silver'), tr('🥉 Bronze'), tr('Total')],
    classes: ['medal-gold', 'medal-silver', 'medal-bronze', 'medal-total'],
    rows: rows.map(medalCells),
  };
}

/** leaguePoints writes a season's points with one decimal, as upstream's "%.1f pts". */
export function leaguePoints(points: number): string {
  return tr('{points} pts', { points: points.toFixed(1) });
}

/** cultureScore writes a game's winning score whole, as upstream's "%.0f pts". */
export function cultureScore(score: number): string {
  return tr('{points} pts', { points: score.toFixed(0) });
}

/** opponentsLine lists a game's other players, a whole score without its decimal, as upstream does. */
export function opponentsLine(opponents: { name: string; score: number }[]): string {
  if (opponents.length === 0) return '';
  return tr('vs {opponents}', { opponents: opponents.map((o) => tr('{name} ({score} pts)', { name: o.name, score: o.score })).join(', ') });
}

/** seriesRecord writes a season's places, or a Royal League season's wins/losses (wins/draws/losses with draws), as upstream. */
export function seriesRecord(series: Series, placings: number[]): string {
  if (series === 'royal_league') {
    const [wins = 0, draws = 0, losses = 0] = placings;
    return draws === 0 ? `${wins}/${losses}` : `${wins}/${draws}/${losses}`;
  }
  return placings.join('/');
}

/** titleCell writes a legend's titles in one circuit: the count (with a crown for World titles), or a dash for none. */
export function titleCell(titles: number, crown = false): string {
  if (titles <= 0) return '-';
  return crown ? `${titles} 👑` : String(titles);
}

/** legendMark returns WC for a World Champion, GM for three or more major titles, else null, as upstream's overview. */
export function legendMark(l: Legend): 'WC' | 'GM' | null {
  if (l.world_champion || l.world_titles > 0) return 'WC';
  return majorTitles(l) >= 3 ? 'GM' : null;
}

/** majorTitles returns a legend's titles across the four circuits. */
export function majorTitles(l: Legend): number {
  return l.world_titles + l.international_titles + l.intermezzo_titles + l.royal_league_titles;
}

/** majorMedals writes a legend's medals and their total as upstream's overview. */
export function majorMedals(l: Legend): string {
  return `🥇${l.gold}  🥈${l.silver}  🥉${l.bronze} (${l.gold + l.silver + l.bronze})`;
}

/** showsWorldChampion says whether a World Champion's WC mark shows: only on the World Championship's own page. */
export function showsWorldChampion(series: string, champion: boolean): boolean {
  return series === 'worlds' && champion;
}
