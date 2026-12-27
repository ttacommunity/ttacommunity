import type { GroupTable } from '@ttac/shared/ratings';
import { describe, expect, it } from 'vitest';
import { byDivision, comparable, hasTables, parseTablesView, pickable, tablesHref } from './season-tables';

const group = (name: string, division: string, tiebreaker = false, players: string[] = []): GroupTable => ({
  name,
  division,
  tiebreaker,
  top_division: false,
  finished: true,
  players: players.map((player) => ({ name: player, place: 1, medal: null, points: 1, games: 1, placings: [1, 0, 0, 0], table_size: 2 })),
});

describe('tablesHref', () => {
  it.each([
    ['a season', { season: '35' }, { season: '35', group: '', player: '' }],
    ['a player in a group', { season: '10', group: 'Emperor, pl.5-7', player: 'a & b' }, { season: '10', group: 'Emperor, pl.5-7', player: 'a & b' }],
  ])('links to %s, as parseTablesView reads it', (_, asked, want) => {
    const { pathname, searchParams } = new URL(tablesHref('royal_league', asked), 'https://example.org');
    expect(pathname).toBe('/ratings/tournaments/');
    expect(searchParams.get('t')).toBe('royal_league');
    expect(parseTablesView(searchParams)).toEqual(want);
  });
});

describe('parseTablesView', () => {
  it('is null for an address that asks for no tables', () => {
    expect(parseTablesView(new URLSearchParams('t=international&season=35&group=Gold+3'))).toBeNull();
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
    ['intermezzo', true],
    ['royal_league', true],
    ['worlds', false],
  ])('%s: %s', (slug, want) => expect(hasTables(slug)).toBe(want));
});
