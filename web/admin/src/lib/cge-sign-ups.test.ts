import { describe, expect, it } from 'vitest';
import { fetchLine, fetchesPast, stagesShown, tournamentFilters, tournamentHref, tournamentParam, tournamentsShown, type SignUpStage, type SignUpTournament } from './cge-sign-ups';

const NONE = { invited: 0, requested: 0, joined: 0, waiting: 0, declined: 0, blocked: 0, not_participating: 0 };

function tournament(cge_tournament: number, state: SignUpTournament['state']): SignUpTournament {
  return { cge_tournament, name: `Cup ${cge_tournament}`, state, read_at: '2031-02-01T01:00:00Z', stages: 1 };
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

  it('reads back the tournament its own address names', () => {
    expect(tournamentParam(new URLSearchParams(tournamentHref(61).split('?')[1]))).toBe(61);
  });

  it.each([
    ['a sync is running', true, ['2031-02-01T01:00:00Z'], 'Reading from CGE…'],
    ['nothing was ever read', false, [], 'Nothing has been read from CGE yet'],
    ['the newest read of several', false, ['2031-02-01T01:00:00Z', '2031-02-03T01:00:00Z'], 'Last read 3 Feb 2031, 01:00 (UTC)'],
  ] as const)('says when the sign-ups were read: %s', (_name, running, readAt, want) => {
    expect(fetchLine(running, readAt, 'UTC')).toBe(want);
  });
});
