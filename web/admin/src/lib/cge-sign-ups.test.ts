import { describe, expect, it } from 'vitest';
import { sortRows } from '@ttac/shared/sort';
import { PLAYER_COLUMNS, TOURNAMENT_COLUMNS, fetchLine, fetchOfStage, fetchesPast, inOrder, playerRow, playerTabs, seedingHref, seedsFrom, stageHref, stageParam, stagesShown, timeoutShare, tournamentFilters, tournamentHref, tournamentParam, tournamentsShown, unknownPlayers, type SignUpPlayer, type SignUpStage, type SignUpTournament } from './cge-sign-ups';

const NONE = { invited: 0, requested: 0, joined: 0, waiting: 0, declined: 0, blocked: 0, not_participating: 0 };

function tournament(cge_tournament: number, state: SignUpTournament['state']): SignUpTournament {
  return { cge_tournament, name: `Cup ${cge_tournament}`, state, read_at: '2031-02-01T01:00:00Z', asked_at: '2031-02-01T01:00:00Z', stages: 1 };
}

function stage(over: Partial<SignUpStage>): SignUpStage {
  return { stage: 1, state: 'preparing', players: NONE, ...over };
}

function player(login: string, over: Partial<SignUpPlayer> = {}): SignUpPlayer {
  return { login, player: login, status: 'joined', changed_at: '2031-01-02T00:00:00Z', timed_out: 0, games: 10, tournament_timed_out: 0, tournament_games: 0, timeouts: [], ...over };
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

describe('a stage\'s players', () => {
  it('names the stage in its page\'s address, where the page reads it back', () => {
    const search = new URL(stageHref(61, 4), 'https://admin.example').searchParams;
    expect([tournamentParam(search), stageParam(search)]).toEqual([61, 4]);
    expect(stageParam(new URLSearchParams('?t=61&stage=0'))).toBeNull();
    expect(stageParam(new URLSearchParams('?t=61'))).toBeNull();
  });

  it('puts every player in the tab for where they stand, numbered in CGE\'s order', () => {
    const players = [
      player('Ida', { status: 'invited' }),
      player('Jo', { status: 'joined' }),
      player('Wes', { status: 'waiting' }),
      player('Wyn', { status: 'waiting' }),
      player('Rae', { status: 'requested' }),
      player('Dee', { status: 'declined' }),
      player('Bo', { status: 'blocked' }),
      player('Nat', { status: 'not_participating' }),
    ];
    expect(playerTabs(players).map((t) => [t.value, t.rows.map((r) => `${r.place} ${r.name}`)])).toEqual([
      ['joined', ['1 Jo']],
      ['waiting', ['1 Wes', '2 Wyn']],
      ['unanswered', ['1 Ida', '2 Rae']],
      ['out', ['1 Dee', '2 Bo', '3 Nat']],
    ]);
  });

  it('sorts the worst first by the share of games timed out, then by how many, and those with no games last', () => {
    const rows = [
      player('Clean'),
      player('Often', { timed_out: 11, games: 220 }),
      player('Unknown', { games: 0 }),
      player('Half', { timed_out: 1, games: 2 }),
      player('Half_Of_Many', { timed_out: 10, games: 20 }),
    ].map(playerRow);
    expect(sortRows(rows, PLAYER_COLUMNS, { col: 'timeouts', desc: true }).map((r) => r.name)).toEqual(['Half_Of_Many', 'Half', 'Often', 'Clean', 'Unknown']);
  });

  it('counts as unknown a player we do not hold and one with no games, never one with a clean record', () => {
    const rows = [player('Clean'), player('No_Games', { games: 0 }), player('New', { player: undefined, games: 0 }), player('Late', { timed_out: 1, games: 3 })].map(playerRow);
    expect(unknownPlayers(rows)).toEqual(['No_Games', 'New']);
  });

  it.each([
    ['our player of the same login', { login: 'Ann', player: 'Ann' }, 'Ann', []],
    ['our player of another login', { login: 'Ann2', player: 'Ann' }, 'Ann', ['Ann2 on CGE']],
    ['nobody of ours', { login: 'Zed', player: undefined }, 'Zed', ['New to the site']],
    ['a deleted account', { login: '', player: undefined }, 'Deleted account', ['New to the site']],
  ] as const)('names %s', (_name, over, name, notes) => {
    const row = playerRow(player('x', over), 0);
    expect([row.name, row.notes]).toEqual([name, notes]);
  });

  it.each([
    [10, 23, '10 of 23 (43%)'],
    [1, 233, '1 of 233 (0.4%)'],
    [0, 40, '0 of 40'],
    [0, 0, 'No games'],
  ])('writes %i timeouts in %i games as %s', (timedOut, games, want) => {
    expect(timeoutShare(timedOut, games)).toBe(want);
  });

  it.each([
    ['taking players: the whole tournament, so a stage that starts is read once more', 'preparing', { cge_tournament: 61 }],
    ['running', 'running', { cge_tournament: 61, stage: 2 }],
    ['finished', 'finished', { cge_tournament: 61, stage: 2 }],
  ] as const)('reads again a stage %s', (_name, state, want) => {
    expect(fetchOfStage(61, stage({ stage: 2, state }))).toEqual(want);
  });
});
