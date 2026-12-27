import { describe, expect, it } from 'vitest';
import { sortRows } from '@ttac/shared/sort';
import { BLANK, groupsAsked, groupsBlocker, groupsOf, groupText, playerNotes, playerTags, SEED_COLUMNS, seedingBody, timeoutsNote, timeoutText, toCheck, type SeededPlayer, type Timeouts } from './seeding';

const player = (name: string, over: Partial<SeededPlayer> = {}): SeededPlayer => ({ name, given: name, known: true, rank: 1, group: null, timed_out: 0, games: 0, tournament_timed_out: 0, tournament_games: 0, timeouts: [], ...over });
const timeouts = (over: Partial<Timeouts> = {}): Timeouts => ({ tournament: 'Winter Cup', season: '2026', games: 1, last: false, ...over });

describe('the request', () => {
  const form = { ...BLANK, names: 'Ann, Bob', groups: '30', size: '3' };
  it('is by the ratings as a snake, looking at no tournament, unless said', () => {
    expect(seedingBody(form)).toEqual({ names: 'Ann, Bob', groups: 30, group_size: 3, ordering: 'ratings', deal: 'snake' });
  });
  it('may look for timeouts in a tournament', () => {
    expect(seedingBody({ ...form, tournament: 'wimbledon' })).toMatchObject({ tournament: 'wimbledon' });
  });
  it.each([
    ['no names', { ...form, names: ' \n' }],
    ['groups it cannot deal', { ...form, size: '1' }],
  ])('is not made with %s', (_, f) => {
    expect(seedingBody(f)).toBeNull();
  });
});

it.each([
  ['30', '3', 30],
  ['', '4', 0],
  ['1', '64', 1],
  ['0', '4', null],
  ['-1', '4', null],
  ['2.5', '4', null],
  ['8', '1', null],
  ['8', '65', null],
  ['257', '4', null],
])('reads %s groups of %s', (groups, size, want) => {
  expect(groupsAsked({ groups, size })).toBe(want);
});

it.each([
  [2, 8, ''],
  [2, 6, '2 more players needed: 2 groups of 4 take 8.'],
  [2, 9, '1 player too many: 2 groups of 4 take 8.'],
  [0, 8, 'Give the number of groups to deal the players into.'],
])('says why %i groups of 4 are not dealt %i players', (groups, players, want) => {
  expect(groupsBlocker({ groups, group_size: 4 }, players)).toBe(want);
});

it('lists the names to check, leaving out what has none', () => {
  const players = [player('Ann'), player('Zed', { known: false }), player('Bob', { timeouts: [timeouts({ last: true })] }), player('Cy', { timeouts: [timeouts()] })];
  expect(toCheck({ players, repeated: [] }).map((c) => c.names)).toEqual([['Zed'], ['Bob']]);
  expect(toCheck({ players: [player('Ann')], repeated: ['ANN'] }).map((c) => c.names)).toEqual([['ANN']]);
});

it.each([
  [2, 40, '2 of 40'],
  [0, 0, '–'],
])('shows %i timeouts in %i games', (timed_out, games, want) => {
  expect(timeoutText(timed_out, games)).toBe(want);
});

it.each([
  ['their name in another case', { given: 'ANN' }, []],
  ['a former name', { given: 'Annie' }, ['Given as Annie']],
  ['nobody’s name', { known: false }, ['Not a player here']],
])('notes %s', (_, over, want) => {
  expect(playerNotes(player('Ann', over))).toEqual(want);
});

it.each([
  ['3 timeouts', { timed_out: 3, timeouts: [timeouts({ games: 3 })] }, []],
  ['more than 3', { timed_out: 4, timeouts: [timeouts({ games: 4 })] }, [{ label: '4 timeouts', tone: 'warn' }]],
  ['one in the tournament’s last seasons', { timed_out: 1, timeouts: [timeouts({ last: true })] }, [{ label: 'Timed out in 2026', tone: 'bad' }]],
  ['one in a one-off', { timed_out: 1, timeouts: [timeouts({ season: '1', last: true })] }, [{ label: 'Timed out in Winter Cup', tone: 'bad' }]],
  ['both', { timed_out: 5, timeouts: [timeouts({ games: 5, last: true })] }, [{ label: 'Timed out in 2026', tone: 'bad' }, { label: '5 timeouts', tone: 'warn' }]],
])('tags a player with %s', (_, over, want) => {
  expect(playerTags(player('Ann', over))).toEqual(want);
});

it('says which tournaments a player timed out in', () => {
  expect(timeoutsNote([])).toBeUndefined();
  expect(timeoutsNote([timeouts({ games: 2 }), timeouts({ tournament: 'Team Cup', season: '1' })])).toBe('Timed out in Winter Cup 2026 (2 games), Team Cup (1 game)');
});

it.each([
  ['timeouts', false, ['Bob', 'Ann', 'Cy']],
  ['timeouts', true, ['Ann', 'Bob', 'Cy']],
  ['tournament', true, ['Bob', 'Ann', 'Cy']],
  ['rank', false, ['Bob', 'Ann', 'Cy']],
  ['seed', true, ['Cy', 'Bob', 'Ann']],
] as const)('sorts by %s (descending: %s), a player with none last', (col, desc, want) => {
  const rows = [
    { ...player('Ann', { rank: 12, timed_out: 10, games: 20, tournament_games: 6 }), seed: 1 },
    { ...player('Bob', { rank: 9, timed_out: 2, games: 30, tournament_timed_out: 1, tournament_games: 5 }), seed: 2 },
    { ...player('Cy', { rank: null }), seed: 3 },
  ];
  expect(sortRows(rows, SEED_COLUMNS, { col, desc }).map((r) => r.name)).toEqual(want);
});

it('puts each player in their group with their seed', () => {
  const groups = groupsOf([player('P1', { group: 1 }), player('P2', { group: 2 }), player('P3', { group: 2 }), player('P4', { group: 1 })]);
  expect(groups).toEqual([
    [{ seed: 1, name: 'P1' }, { seed: 4, name: 'P4' }],
    [{ seed: 2, name: 'P2' }, { seed: 3, name: 'P3' }],
  ]);
  expect(groups.map(groupText)).toEqual(['P1, P4', 'P2, P3']);
});
