import type { GroupTable, TeamTable } from '@ttac/shared/ratings';
import { describe, expect, it } from 'vitest';
import { tableTitle, byDivision, comparable, groupsOf, hasTables, homeGroup, linesOf, parseTablesView, pickable, tablesHref, teamDivisions, teamPlayers, teamTablesOf } from './season-tables';

const group = (name: string, division: string, tiebreaker = false, players: string[] = []): GroupTable => ({
  name,
  division,
  tiebreaker,
  top_division: false,
  finished: true,
  players: players.map((player) => ({ name: player, place: 1, medal: null, standing: null, points: 1, games: 1, placings: [1, 0, 0, 0], table_size: 2 })),
});

const teams = (name: string, division: string, ...players: string[]): TeamTable => ({
  name,
  division,
  top_division: false,
  finished: true,
  teams: [{ name: `Team ${name}`, place: 1, medal: null, points: 1, ruling: null, players: players.map((player) => ({ name: player, points: 1, counted: true })) }],
});

describe('team tables', () => {
  const oak = teams('Oak', 'Oak', 'wren', 'Deleted player');
  const elm1 = teams('Elm 1', 'Elm', 'finch');
  const elm2 = teams('Elm 2', 'Elm', 'wren');

  it('go together by division', () => {
    expect(teamDivisions([oak, elm1, elm2])).toEqual([
      { division: 'Oak', tables: [oak] },
      { division: 'Elm', tables: [elm1, elm2] },
    ]);
  });

  it.each([
    ['nothing', ' ', [oak, elm1, elm2]],
    ['a player', 'Finch', [elm1]],
    ['a team', 'team elm', [elm1, elm2]],
    ['nobody there', 'robin', []],
  ])('are narrowed by a search for %s', (_, search, want) => {
    expect(teamTablesOf([oak, elm1, elm2], search)).toEqual(want);
  });

  it('suggest each player once, and no deleted account', () => {
    expect(teamPlayers([oak, elm1, elm2])).toEqual(['wren', 'finch']);
  });
});

describe('tablesHref', () => {
  it.each([
    ['a season', { season: '35' }, { season: '35', stage: undefined, group: '', player: '' }],
    ['a player in a group', { season: '10', group: 'Emperor, pl.5-7', player: 'a & b' }, { season: '10', stage: undefined, group: 'Emperor, pl.5-7', player: 'a & b' }],
    ['a player in a stage', { season: '2026', stage: 'Round 7', player: 'wren' }, { season: '2026', stage: 'Round 7', group: '', player: 'wren' }],
    ["a season's main stage, which has no label", { season: '10', stage: '' }, { season: '10', stage: '', group: '', player: '' }],
  ])('links to %s, as parseTablesView reads it', (_, asked, want) => {
    const { pathname, searchParams } = new URL(tablesHref('royal_league', asked), 'https://example.org');
    expect(pathname).toBe('/tournaments/');
    expect(searchParams.get('t')).toBe('royal_league');
    expect(parseTablesView(searchParams)).toEqual(want);
  });
});

describe('parseTablesView', () => {
  it('is null for an address that asks for no tables', () => {
    expect(parseTablesView(new URLSearchParams('t=international&season=35&group=Gold+3'))).toBeNull();
  });
});

describe('homeGroup', () => {
  const duke = group('Duke 1', 'Duke', false, ['wren', 'finch']);
  const tiebreak = group('Best Duke', 'Best Duke', true, ['wren', 'robin']);

  it.each([
    ['their division group before a tiebreaker', 'Wren', duke],
    ['a tiebreaker when it is their only group', 'robin', tiebreak],
    ['none for a player in no group', 'owl', null],
  ])('is %s', (_, player, want) => {
    expect(homeGroup([tiebreak, duke], player)).toBe(want);
  });
});

describe('byDivision', () => {
  it('puts groups together by division, and every tiebreaker in one with no name', () => {
    const got = byDivision([group('Emperor', 'Emperor'), group('Duke 1', 'Duke'), group('Duke 2', 'Duke'), group('Best Count', 'Best Count', true), group('Best Duke', 'Best Duke', true)]);
    expect(got.map((d) => [d.division, d.groups.map((g) => g.name)])).toEqual([
      ['Emperor', ['Emperor']],
      ['Duke', ['Duke 1', 'Duke 2']],
      ['', ['Best Count', 'Best Duke']],
    ]);
  });
});

describe('comparable', () => {
  it('leaves out deleted accounts', () => {
    expect(comparable(group('Duke 1', 'Duke', false, ['wren', 'Deleted player', 'finch']))).toEqual(['wren', 'finch']);
  });
});

describe('pickable', () => {
  it.each([
    ['no season asked for', undefined, ['35', '36']],
    ['a season with tables asked for', '35', ['35', '36']],
    ['a season without tables asked for', '2', ['2', '35', '36']],
  ])('%s', (_, asked, want) => {
    expect(pickable([{ label: '35' }, { label: '36' }], asked).map((s) => s.label)).toEqual(want);
  });
});

describe('hasTables', () => {
  it.each([
    ['international', true],
    ['worlds', false],
  ])('%s: %s', (slug, want) => expect(hasTables(slug)).toBe(want));
});

describe('groupsOf', () => {
  const groups = [group('A', '', false, ['wren', 'finch']), group('B', '', false, ['Heron', 'crane'])];
  it.each([
    ['nobody searched: every group', '', ['A', 'B']],
    ['a player: their group', 'heron ', ['B']],
    ['part of a name: every group with a match', 'n', ['A', 'B']],
    ['a player in none', 'owl', []],
  ])('%s', (_, search, want) => {
    expect(groupsOf(groups, search).map((g) => g.name)).toEqual(want);
  });
});

/** pool is a table of n players p1 to pn: the first `through` through, those after `last` out, the rest contending. */
const pool = (n: number, through: number, last: number) =>
  group('Pool', '', false, Array.from({ length: n }, (_, i) => `p${i + 1}`)).players.map((p, i) => ({
    ...p,
    place: i + 1,
    standing: i < through ? ('through' as const) : i < last ? ('contending' as const) : ('out' as const),
  }));

describe('linesOf', () => {
  const brief = (players: ReturnType<typeof pool>, places: number | null, expanded: boolean, search = '') =>
    linesOf(players, { places, expanded, search }).map((l) => (l.kind === 'player' ? l.player.name : l.kind === 'standing' ? l.standing : `line ${l.places}`));
  it.each([
    ['a heading where the standing changes, and a line under the last place', brief(pool(6, 1, 5), 3, false), ['through', 'p1', 'contending', 'p2', 'p3', 'line 3', 'p4', 'p5', 'out', 'p6']],
    ['no line when everyone contending gets through', brief(pool(4, 1, 3), 3, false), ['through', 'p1', 'contending', 'p2', 'p3', 'out', 'p4']],
    ['a long table: its first ten', brief(pool(60, 60, 60), null, false), ['through', 'p1', 'p2', 'p3', 'p4', 'p5', 'p6', 'p7', 'p8', 'p9', 'p10']],
    ['a search: only the players it finds, under where they stand', brief(pool(60, 10, 40), null, false, ' P5'), ['through', 'p5', 'out', 'p50', 'p51', 'p52', 'p53', 'p54', 'p55', 'p56', 'p57', 'p58', 'p59']],
    ['a search that finds many: its first ten', brief(pool(60, 60, 60), null, false, 'p').length, 11],
    ['a search in a short table', brief(pool(6, 6, 6), null, false, 'p3'), ['through', 'p3']],
    ['a table of a floor: whole', brief(pool(25, 25, 25), null, false).length, 26],
    ['a long table expanded: whole', brief(pool(60, 60, 60), null, true).length, 61],
  ])('%s', (_, got, want) => {
    expect(got).toEqual(want);
  });
});

describe('tableTitle', () => {
  it.each([
    ['a named group', 'Group 3', 'Final', 'Group 3'],
    ['a group named after its stage', 'Stage 8', 'Final', 'Final'],
    ['a group with no name', '', 'Final', 'Final'],
    ['no name and no stage', '', '', '2025'],
    ['a group named after a stage that has no name', 'Stage 0', '', '2025'],
    ['a group named by a number', '#2', 'Finals', 'Finals'],
  ])('names %s', (_, group, stage, want) => {
    expect(tableTitle(group, stage, '2025')).toBe(want);
  });
});
