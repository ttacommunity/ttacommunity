import { describe, expect, it } from 'vitest';
import { TOURNAMENT_COLUMNS, fetchLine, fetchesPast, inOrder, seedingHref, seedsFrom, stagesShown, tournamentFilters, tournamentHref, tournamentParam, tournamentsShown, type SignUpStage, type SignUpTournament } from './cge-sign-ups';

const NONE = { invited: 0, requested: 0, joined: 0, waiting: 0, declined: 0, blocked: 0, not_participating: 0 };

function tournament(cge_tournament: number, state: SignUpTournament['state']): SignUpTournament {
  return { cge_tournament, name: `Cup ${cge_tournament}`, state, read_at: '2031-02-01T01:00:00Z', asked_at: '2031-02-01T01:00:00Z', stages: 1 };
}

function stage(over: Partial<SignUpStage>): SignUpStage {
  return { stage: 1, state: 'preparing', players: NONE, ...over };
}

const ALL = [tournament(61, 'preparing'), tournament(62, 'finished'), tournament(63, 'between_stages'), tournament(64, 'finished')];

describe('sign-ups from CGE', () => {
  it('offers the unfinished tournaments first, then each state a tournament is in, in CGE\'s order', () => {
    expect(tournamentFilters(ALL).map((f) => f.value)).toEqual(['current', 'preparing', 'between_stages', 'finished']);
  });

  it.each([
    ['current', [61, 63]],
    ['finished', [62, 64]],
    ['between_stages', [63]],
    ['running', []],
  ] as const)('lists under %s the tournaments that belong there', (filter, want) => {
    expect(tournamentsShown(ALL, filter).map((t) => t.cge_tournament)).toEqual(want);
  });

  it('lists a tournament\'s stages past planning, and counts the ones CGE only plans', () => {
    const stages = [stage({ stage: 4, state: 'planned' }), stage({ stage: 3, state: 'planned' }), stage({ stage: 2, state: 'preparing' }), stage({ stage: 1, state: 'finished' })];
    const got = stagesShown(stages);
    expect(got.shown.map((s) => s.stage)).toEqual([2, 1]);
    expect(got.planned).toBe(2);
  });

  it.each([
    ['a finished stage never read', stage({ state: 'finished' }), true],
    ['a running stage never read', stage({ state: 'running' }), true],
    ['a finished stage read', stage({ state: 'finished', players_read_at: '2031-02-01T01:00:00Z' }), false],
    ['a planned stage', stage({ state: 'planned' }), false],
  ] as const)('offers to read the players of %s: %s', (_name, s, want) => {
    expect(fetchesPast(s)).toBe(want);
  });

  it.each([
    ['?t=6084', 6084],
    ['', null],
    ['?t=0', null],
    ['?t=61x', null],
    ['?t=-3', null],
  ] as const)('reads the tournament from the address %s', (search, want) => {
    expect(tournamentParam(new URLSearchParams(search))).toBe(want);
  });

  it.each([
    ['a stage taking players, read', stage({ state: 'preparing', players_read_at: '2031-02-01T01:00:00Z' }), true],
    ['a stage taking players, never read', stage({ state: 'preparing' }), false],
    ['a running stage', stage({ state: 'running', players_read_at: '2031-02-01T01:00:00Z' }), false],
  ] as const)('links to the seeding of %s: %s', (_name, s, want) => {
    expect(seedsFrom(s)).toBe(want);
  });

  it('names the tournament in the seeding tab\'s address, where the tab reads it back', () => {
    const url = new URL(seedingHref(61), 'https://admin.example');
    expect(url.hash).toBe('#seeding');
    expect(tournamentParam(url.searchParams)).toBe(61);
  });

  it('reads back the tournament its own address names', () => {
    expect(tournamentParam(new URLSearchParams(tournamentHref(61).split('?')[1]))).toBe(61);
  });

  it.each([
    ['a sync is running', true, ['2031-02-01T01:00:00Z'], 'Reading from CGE…'],
    ['CGE was never asked', false, [], 'Nothing has been read from CGE yet'],
    ['the newest of several', false, ['2031-02-01T01:00:00Z', '2031-02-03T01:00:00Z'], 'CGE was last asked 3 Feb 2031, 01:00 (UTC)'],
  ] as const)('says when CGE was last asked: %s', (_name, running, askedAt, want) => {
    expect(fetchLine(running, askedAt, 'UTC')).toBe(want);
  });

  it('lists the tournaments taking players first, then those running, then by the latest finish', () => {
    const list = [
      { ...tournament(1, 'finished'), last_finished_at: '2031-01-20T00:00:00Z' },
      { ...tournament(2, 'between_stages'), last_finished_at: '2031-01-05T00:00:00Z' },
      { ...tournament(3, 'running') },
      { ...tournament(4, 'between_stages'), last_finished_at: '2031-01-25T00:00:00Z' },
      { ...tournament(5, 'preparing') },
      { ...tournament(6, 'ready') },
      { ...tournament(7, 'between_stages') },
    ];
    expect(inOrder(list).map((t) => t.cge_tournament)).toEqual([5, 6, 3, 4, 2, 7, 1]);
  });

  it('sorts by the last finish as a time, whatever its fraction of a second', () => {
    const early = { ...tournament(1, 'finished'), last_finished_at: '2031-01-20T00:00:00.5Z' };
    const late = { ...tournament(2, 'finished'), last_finished_at: '2031-01-20T00:00:01Z' };
    const value = TOURNAMENT_COLUMNS.finished.value;
    expect(value(early)).toBeLessThan(value(late) as number);
    expect(value(tournament(3, 'preparing'))).toBeNull();
  });
});
