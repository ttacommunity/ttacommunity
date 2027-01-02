/** A season's tables: their address, the groups by division, and the lines a table shows. */
import type { GroupTable, TableRow, TeamRow, TeamTable } from '@ttac/shared/ratings';
import { shownRows } from './show-all';

/** The leagues whose results link to their tables. */
const LEAGUES = ['international', 'intermezzo', 'royal_league'];

/** hasTables reports whether a tournament's results and podiums link to its seasons' tables. */
export function hasTables(slug: string): boolean {
  return LEAGUES.includes(slug);
}

/** TablesView is what an address asks of the tables: a season, its stage ('' for its main one, undefined for the one being played), and a group and player to open them at. */
export type TablesView = { season: string; stage: string | undefined; group: string; player: string };

/** parseTablesView reads the tables an address names, null for none. */
export function parseTablesView(params: URLSearchParams): TablesView | null {
  const season = params.get('tables');
  return season === null ? null : { season, stage: params.get('stage') ?? undefined, group: params.get('group') ?? '', player: params.get('player') ?? '' };
}

/** tablesHref links to a season's tables, at a stage, and at a group or a player's row, when they are given. */
export function tablesHref(slug: string, { season, stage, group = '', player = '' }: { season: string; stage?: string; group?: string; player?: string }): string {
  const params = new URLSearchParams({ t: slug, tables: season });
  if (stage !== undefined) params.set('stage', stage);
  if (group !== '') params.set('group', group);
  if (player !== '') params.set('player', player);
  return `/tournaments/?${params}`;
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

/** homeGroup is the group a player's own row is looked for in: their division's before a tiebreaker; null when they are in none. */
export function homeGroup(groups: readonly GroupTable[], player: string): GroupTable | null {
  const theirs = groups.filter((g) => g.players.some((p) => p.name.toLowerCase() === player.toLowerCase()));
  return theirs.find((g) => !g.tiebreaker) ?? theirs[0] ?? null;
}

/** comparable lists a group's players who can be compared: all but deleted accounts. */
export function comparable(g: GroupTable): string[] {
  return g.players.map((p) => p.name).filter((name) => name !== 'Deleted player');
}

/** teamDivisions puts team tables together by division, in the order given; one of a season played in stages has none. */
export function teamDivisions(tables: readonly TeamTable[]): { division: string; tables: TeamTable[] }[] {
  const got: { division: string; tables: TeamTable[] }[] = [];
  for (const t of tables) {
    const last = got.at(-1);
    if (last?.division === t.division) last.tables.push(t);
    else got.push({ division: t.division, tables: [t] });
  }
  return got;
}

/** teamFound says whether a search finds a team: by its name or a player's; none for no search. */
export function teamFound(team: TeamRow, search: string): boolean {
  const text = search.trim().toLowerCase();
  return text !== '' && [team.name, ...team.players.map((p) => p.name)].some((name) => name.toLowerCase().includes(text));
}

/** teamTablesOf lists the tables with a team the search finds, or all of them for no search. */
export function teamTablesOf(tables: readonly TeamTable[], search: string): TeamTable[] {
  return search.trim() === '' ? [...tables] : tables.filter((t) => t.teams.some((team) => teamFound(team, search)));
}

/** teamPlayers lists every player in the tables once, but for deleted accounts. */
export function teamPlayers(tables: readonly TeamTable[]): string[] {
  const names = tables.flatMap((t) => t.teams.flatMap((team) => team.players.map((p) => p.name)));
  return [...new Set(names)].filter((name) => name !== 'Deleted player');
}

/** LONG is how many players a table shows whole; a longer one is cut to its first rows. */
export const LONG = 30;

/** matches says whether a player's name holds the text searched; everyone does for none. */
export function matches(p: TableRow, search: string): boolean {
  return p.name.toLowerCase().includes(search.trim().toLowerCase());
}

/** groupsOf lists the groups with a player the search finds, or all of them for no search. */
export function groupsOf(groups: readonly GroupTable[], search: string): GroupTable[] {
  return search.trim() === '' ? [...groups] : groups.filter((g) => g.players.some((p) => matches(p, search)));
}

/** Line is a line of a table: a player and where they are in it, a heading where a pool's standing changes, or the end of the places that get through. */
export type Line = { kind: 'player'; player: TableRow; at: number } | { kind: 'standing'; standing: NonNullable<TableRow['standing']> } | { kind: 'places'; places: number };

/** linesOf is the lines a table shows: the players the search finds, and only a long table's first rows until expanded. */
export function linesOf(players: readonly TableRow[], { places, expanded, search }: { places: number | null; expanded: boolean; search: string }): Line[] {
  let rows = players.map((p, at) => ({ player: p, at })).filter((r) => matches(r.player, search));
  if (rows.length > LONG) rows = shownRows(rows, expanded);
  const lines: Line[] = [];
  let before: TableRow | undefined;
  for (const { player: p, at } of rows) {
    if (p.standing !== null && p.standing !== before?.standing) lines.push({ kind: 'standing', standing: p.standing });
    else if (places !== null && p.standing === 'contending' && (before?.place ?? 0) <= places && (p.place ?? 0) > places) lines.push({ kind: 'places', places });
    lines.push({ kind: 'player', player: p, at });
    before = p;
  }
  return lines;
}

/** tableTitle names a group's table: by the group, else by its stage, else by its season. A group CGE names only by a number ("Stage 8", "#2") is the stage's only one, so its name says nothing. */
export function tableTitle(group: string, stage: string, season: string): string {
  return (/^(Stage |#)\d+$/.test(group) ? '' : group) || stage || season;
}
