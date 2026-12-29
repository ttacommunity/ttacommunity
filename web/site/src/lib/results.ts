/** A player's tournament results, one an edition: how each is written, their summary by tournament, the results page's address, and the tables' columns and filters. */
import { tr } from '@ttac/shared/i18n';
import type { PlayerResult } from '@ttac/shared/ratings';
import type { SortColumn, SortColumns } from '@ttac/shared/sort';
import { recordCategory } from './achievements';
import { bracketHref, groupName } from './bracket';
import { placeLabel, seasonName } from './catalogue-view';
import { hasTables, tablesHref } from './season-tables';

const PLACE = { gold: 1, silver: 2, bronze: 3 } as const;

/** editionName names a result's edition: "Season 36", "2025", or a ladder's "Round 143". */
export function editionName(r: PlayerResult): string {
  return seasonName(r.edition, r.season_name || undefined);
}

/** reached is how far the player got: their group in a league, else the last stage and group they played in (without a group CGE names after the stage, its only one), or a dash. */
export function reached(r: PlayerResult): string {
  return (r.division === '' ? whereIn(r.stage, r.group) : r.group) || '—';
}

/** whereIn names a stage and the group in it, without a group CGE names after the stage, its only one; '' for neither. */
export function whereIn(stage: string, group: string): string {
  const named = group === '' || (stage !== '' && /^Stage \d+$/.test(group)) ? '' : groupName(group, 0);
  return [stage, named].filter((p) => p !== '').join(' · ');
}

/** reachedHref is where to see how player's result came about: their group's table in a league, their road through a bracket, or null for neither. */
export function reachedHref(r: PlayerResult, player: string): string | null {
  if (r.place !== null && hasTables(r.slug)) return tablesHref(r.slug, { season: r.season, group: r.group, player });
  return r.bracket ? bracketHref(r.slug, r.season, player) : null;
}

/** resultText writes a result: a medal by its name, else the place in the group's standings, else a dash. */
export function resultText(r: PlayerResult): string {
  if (r.medal !== null) return placeLabel(PLACE[r.medal]);
  return r.place === null || r.field === null ? '—' : `${r.place} / ${r.field}`;
}

/** isPromotion reports whether a player won their group in a league's division below the top one. */
export function isPromotion(r: PlayerResult): boolean {
  return r.kind === 'league' && r.finished !== null && r.place === 1 && !r.top_division;
}

/** compareResults orders results best first, those level by the latest. */
function compareResults(a: PlayerResult, b: PlayerResult): number {
  return compareHow(a, b) || (b.finished ?? '').localeCompare(a.finished ?? '');
}

/** compareHow orders results by how well they went, best first: the medal, the level of the group, the place, then the stage reached. */
function compareHow(a: PlayerResult, b: PlayerResult): number {
  const medal = (r: PlayerResult) => (r.medal === null ? 4 : PLACE[r.medal]);
  return (
    medal(a) - medal(b) ||
    (a.level ?? 999) - (b.level ?? 999) ||
    (a.place ?? 99) - (b.place ?? 99) ||
    b.stage_number - a.stage_number
  );
}

/** peak is the best finished result of those given, or null. */
export function peak(results: readonly PlayerResult[]): PlayerResult | null {
  return results.filter((r) => r.finished !== null).sort(compareResults)[0] ?? null;
}

/** isOf reports whether a result is of a tournament called name, ignoring case: CGE has several of some names. */
export function isOf(r: PlayerResult, name: string): boolean {
  return r.tournament.toLowerCase() === name.toLowerCase();
}

/** tournamentsPlayed lists the names of the tournaments in results, once each, in order. */
export function tournamentsPlayed(results: readonly PlayerResult[]): string[] {
  return [...new Map([...results].reverse().map((r) => [r.tournament.toLowerCase(), r.tournament])).values()].sort((a, b) => a.localeCompare(b));
}

/** ResultTotals is how games went: how many ended first, second, third and last at the table, and how many of the opponents finished below. */
export type ResultTotals = { games: number; placings: number[]; tableSize: number; opponents: number; beaten: number };

/** resultTotals adds up results' games. */
export function resultTotals(results: readonly PlayerResult[]): ResultTotals {
  const add = (value: (r: PlayerResult) => number) => results.reduce((sum, r) => sum + value(r), 0);
  return {
    games: add((r) => r.games),
    placings: [0, 1, 2, 3].map((i) => add((r) => r.placings[i])),
    tableSize: Math.max(0, ...results.map((r) => r.table_size)),
    opponents: add((r) => r.opponents),
    beaten: add((r) => r.beaten),
  };
}

/** victoryRate writes the percentage of games finished first: "39.9". */
export function victoryRate({ games, placings }: ResultTotals): string {
  return (games === 0 ? 0 : (placings[0] / games) * 100).toFixed(1);
}

/** beatenShare is the share of the opponents beaten, null without any. */
function beatenShare({ opponents, beaten }: Pick<ResultTotals, 'opponents' | 'beaten'>): number | null {
  return opponents === 0 ? null : beaten / opponents;
}

/** beatenText writes the share of the opponents beaten: "66.7%", or a dash. */
export function beatenText(totals: ResultTotals): string {
  const share = beatenShare(totals);
  return share === null ? '—' : `${(share * 100).toFixed(1)}%`;
}

/** beatenNote says what "Beaten" is, for its column's ⓘ. */
export function beatenNote(): string {
  return tr('The share of their opponents who finished below them. First of four beats three of three, second beats two, last beats none; a tie counts as half. 50% is average at any table size.');
}

/** placingsNote says what the placings are, for their column's ⓘ. */
export function placingsNote(): string {
  return tr('Games finished first, second, third and last at the table. Three-player games have no third, only last, and duels are first or last.');
}

export type TablePlace = 'first' | 'second' | 'third' | 'last';

/** placingsShown gives the games by place, first to last, without the places its largest table does not have. */
export function placingsShown({ placings, tableSize }: Pick<ResultTotals, 'placings' | 'tableSize'>): { place: TablePlace; games: number }[] {
  const places: TablePlace[] = ['first', 'second', 'third', 'last'];
  return places.map((place, i) => ({ place, games: placings[i] })).filter(({ place }) => (place !== 'second' || tableSize > 2) && (place !== 'third' || tableSize > 3));
}

export type Medals = Record<'gold' | 'silver' | 'bronze', number>;

/** medalCounts counts the medals in results. */
export function medalCounts(results: readonly PlayerResult[]): Medals {
  const won = (medal: PlayerResult['medal']) => results.filter((r) => r.medal === medal).length;
  return { gold: won('gold'), silver: won('silver'), bronze: won('bronze') };
}

/** TournamentSummary is a player's editions of one tournament in one row; best is null while none has finished. */
export type TournamentSummary = { name: string; editions: number; best: PlayerResult | null; medals: Medals; totals: ResultTotals; lastPlayed: string };

const CATEGORY_ORDER = ['wcs', 'major', 'slam', 'ladder', 'other'];

/** tournamentSummaries folds results into one row a tournament: the major circuits, the slams, the ladders, then the rest, most editions first. */
export function tournamentSummaries(results: readonly PlayerResult[]): TournamentSummary[] {
  const order = (s: TournamentSummary) => CATEGORY_ORDER.indexOf(recordCategory(s.name));
  return tournamentsPlayed(results)
    .map((name) => {
      const rows = results.filter((r) => isOf(r, name));
      return {
        name,
        editions: rows.length,
        best: peak(rows),
        medals: medalCounts(rows),
        totals: resultTotals(rows),
        lastPlayed: rows.reduce((day, r) => (r.last_played > day ? r.last_played : day), ''),
      };
    })
    .sort((a, b) => order(a) - order(b) || b.editions - a.editions);
}

/** bestText writes a summary's best result: how far, and the place or medal there. */
export function bestText(best: PlayerResult | null): string {
  if (best === null) return '—';
  const [far, place] = [reached(best), resultText(best)];
  if (place === '—') return far;
  return far === '—' ? place : `${far} (${place})`;
}

/** medalsText counts the medals won: "🥇 2   🥉 1", or a dash. */
export function medalsText({ gold, silver, bronze }: Medals): string {
  const parts: [string, number][] = [['🥇', gold], ['🥈', silver], ['🥉', bronze]];
  return parts.filter(([, n]) => n > 0).map(([icon, n]) => `${icon} ${n}`).join('   ') || '—';
}

/** ResultsView is what the results page shows: a player's results ('' before one is chosen) in the tournaments named or, with none, in all. */
export type ResultsView = { player: string; tournaments: string[] };

/** withName adds a name to a list, unless it is blank or there in any case. */
export function withName(names: readonly string[], name: string): string[] {
  const added = name.trim();
  return added === '' || names.some((n) => n.toLowerCase() === added.toLowerCase()) ? [...names] : [...names, added];
}

/** namesIn reads every name an address gives under key, each once. */
export function namesIn(params: URLSearchParams, key: string): string[] {
  return params.getAll(key).reduce<string[]>(withName, []);
}

/** parseResultsView reads the results page's address. */
export function parseResultsView(params: URLSearchParams): ResultsView {
  return { player: namesIn(params, 'player')[0] ?? '', tournaments: namesIn(params, 'tournament') };
}

/** resultsParams writes the results page's address. */
export function resultsParams({ player, tournaments }: ResultsView): URLSearchParams {
  return new URLSearchParams([...(player === '' ? [] : [['player', player]]), ...tournaments.map((name) => ['tournament', name])]);
}

/** resultsHref links to a player's results, in tournaments when any are named. */
export function resultsHref(player: string, tournaments: string[] = []): string {
  return `/tournaments/results/?${resultsParams({ player, tournaments })}`;
}

/** ComparedEdition is an edition with each player's result in it, null for one who did not play; edition is any one of those. */
export type ComparedEdition = { edition: PlayerResult; results: (PlayerResult | null)[] };

/** compareEditions puts players' results side by side, an edition a row, the running then the latest finished first: those all of them played in, or every one. */
export function compareEditions(players: readonly (readonly PlayerResult[])[], everyEdition: boolean): ComparedEdition[] {
  const rows = new Map<string, ComparedEdition>();
  players.forEach((results, i) => {
    for (const r of results) {
      const key = JSON.stringify([r.slug, r.season, r.edition]);
      const row = rows.get(key) ?? { edition: r, results: players.map(() => null) };
      row.results[i] = r;
      rows.set(key, row);
    }
  });
  const day = ({ edition }: ComparedEdition) => edition.finished ?? '9999';
  return [...rows.values()].filter((row) => everyEdition || !row.results.includes(null)).sort((a, b) => day(b).localeCompare(day(a)));
}

/** matchesResult reports whether a result's tournament, edition or group holds the filter, ignoring case. */
export function matchesResult(r: PlayerResult, filter: string): boolean {
  return [r.tournament, editionName(r), reached(r)].some((text) => text.toLowerCase().includes(filter.toLowerCase()));
}

/** heights are what how far a result got sorts by, the highest first: the group's level, a cup's stage, the place, then the name. */
function heights(r: PlayerResult): (string | number | null)[] {
  return [r.level, r.kind === 'cup' ? -r.stage_number : 0, r.place, reached(r)];
}

export type ResultColumn = 'finished' | 'tournament' | 'edition' | 'reached' | 'result' | 'placings' | 'beaten' | 'rank';

/** RESULT_COLUMNS are the list's sortable columns; the list starts with the running editions, then the latest finished. */
export const RESULT_COLUMNS: SortColumns<PlayerResult, ResultColumn> = {
  finished: { value: (r) => r.finished, first: 'desc' },
  tournament: { value: (r) => r.tournament, first: 'asc' },
  edition: { value: (r) => r.edition, first: 'asc' },
  reached: { value: heights, first: 'asc' },
  result: { value: (r) => [r.medal === null ? null : PLACE[r.medal], r.place], first: 'asc' },
  placings: { value: (r) => r.placings, first: 'desc' },
  beaten: { value: beatenShare, first: 'desc' },
  rank: { value: (r) => r.rank, first: 'asc' },
};

/** timesAhead counts, for each player, the finished editions where they did better than every other player who was in it. */
export function timesAhead(editions: readonly ComparedEdition[], players: number): number[] {
  const ahead = Array.from({ length: players }, () => 0);
  for (const { results } of editions) {
    const [best, next] = results.filter((r): r is PlayerResult => r !== null && r.finished !== null).sort(compareHow);
    if (best && next && compareHow(best, next) < 0) ahead[results.indexOf(best)]++;
  }
  return ahead;
}

/** comparedColumns are the comparison's sortable columns: the edition's, then each player's results, best first. */
export function comparedColumns(players: number): SortColumns<ComparedEdition, string> {
  const own: SortColumns<ComparedEdition, string> = {
    tournament: { value: (e) => [e.edition.tournament, e.edition.edition], first: 'asc' },
  };
  const theirs = Array.from({ length: players }, (_, i): [string, SortColumn<ComparedEdition>] => [
    `player${i}`,
    { value: ({ results }) => (results[i] == null ? null : [results[i].medal === null ? 4 : PLACE[results[i].medal], ...heights(results[i])]), first: 'asc' },
  ]);
  return { ...own, ...Object.fromEntries(theirs) };
}

export type SummaryColumn = 'tournament' | 'editions' | 'medals' | 'placings' | 'beaten' | 'last';

/** SUMMARY_COLUMNS are the summary's sortable columns. */
export const SUMMARY_COLUMNS: SortColumns<TournamentSummary, SummaryColumn> = {
  tournament: { value: (s) => s.name, first: 'asc' },
  editions: { value: (s) => s.editions, first: 'desc' },
  medals: { value: (s) => [s.medals.gold, s.medals.silver, s.medals.bronze], first: 'desc' },
  placings: { value: (s) => s.totals.placings, first: 'desc' },
  beaten: { value: (s) => beatenShare(s.totals), first: 'desc' },
  last: { value: (s) => s.lastPlayed, first: 'desc' },
};

/** rankNote says what "Rank then" is, for its column's ⓘ. */
export function rankNote(): string {
  return tr('Their rank among every rated player, active or not, at the last monthly ratings before the tournament finished: GlickoD, all formats, by conservative rating.');
}
