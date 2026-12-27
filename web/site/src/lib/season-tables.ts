/** A league season's tables: their address, and the groups by division. */
import type { GroupTable } from '@ttac/shared/ratings';

/** The leagues whose seasons have tables. */
const LEAGUES = ['international', 'intermezzo', 'royal_league'];

/** hasTables reports whether a tournament's seasons have tables. */
export function hasTables(slug: string): boolean {
  return LEAGUES.includes(slug);
}

/** TablesView is what an address asks of the tables: a season, and a group and player to open them at. */
export type TablesView = { season: string; group: string; player: string };

/** parseTablesView reads the tables an address names, null for none. */
export function parseTablesView(params: URLSearchParams): TablesView | null {
  const season = params.get('tables');
  return season === null ? null : { season, group: params.get('group') ?? '', player: params.get('player') ?? '' };
}

/** tablesHref links to a season's tables, at a group with a player's row singled out when they are given. */
export function tablesHref(slug: string, { season, group = '', player = '' }: { season: string; group?: string; player?: string }): string {
  const params = new URLSearchParams({ t: slug, tables: season });
  if (group !== '') params.set('group', group);
  if (player !== '') params.set('player', player);
  return `/ratings/tournaments/?${params}`;
}

/** pickable is the seasons to choose from, oldest first: those with tables, and the one the address asks for even without. */
export function pickable(seasons: readonly { label: string }[], asked?: string): { label: string }[] {
  const known = asked === undefined || seasons.some((s) => s.label === asked);
  return known ? [...seasons] : [{ label: asked }, ...seasons];
}

/** DivisionTables is a division's groups; tiebreakers are together as one, with no name. */
export type DivisionTables = { division: string; groups: GroupTable[] };

/** byDivision puts groups together by division, in the order given. */
export function byDivision(groups: readonly GroupTable[]): DivisionTables[] {
  const got: DivisionTables[] = [];
  for (const g of groups) {
    const division = g.tiebreaker ? '' : g.division;
    const last = got.at(-1);
    if (last?.division === division) last.groups.push(g);
    else got.push({ division, groups: [g] });
  }
  return got;
}

/** comparable lists a group's players who can be compared: all but deleted accounts. */
export function comparable(g: GroupTable): string[] {
  return g.players.map((p) => p.name).filter((name) => name !== 'Deleted player');
}
