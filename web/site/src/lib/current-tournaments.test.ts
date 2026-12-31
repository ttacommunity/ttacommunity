import { describe, expect, it } from 'vitest';
import type { CurrentTournament } from '@ttac/shared/ratings';
import { cgeTournamentParam, currentParts, myPlaceText, playersText } from './current-tournaments';

const NOW = new Date('2031-03-31T12:00:00Z');

const cup = (name: string, t: Partial<CurrentTournament>): CurrentTournament => ({
  cge_tournament: 1,
  name,
  state: 'running',
  slug: null,
  stage: 1,
  joined: null,
  waiting: null,
  places: null,
  started_at: null,
  last_finished_at: null,
  asked_at: '2031-03-31T00:00:00Z',
  ...t,
});

describe('currentParts', () => {
  const list = [
    cup('Taking', { state: 'preparing' }),
    cup('Full, not started', { state: 'ready' }),
    cup('Running', { state: 'running' }),
    cup('Between, 30 days ago', { state: 'between_stages', last_finished_at: '2031-03-01T12:00:00Z' }),
    cup('Between, longer ago', { state: 'between_stages', last_finished_at: '2031-03-01T11:59:00Z' }),
    cup('Between, no date', { state: 'between_stages' }),
  ];
  const names = (all: CurrentTournament[]) => all.map((t) => t.name);

  it('lists those taking players apart from those under way, leaving out the ones between stages with no game in 30 days', () => {
    const got = currentParts(list, false, NOW);
    expect(names(got.taking)).toEqual(['Taking', 'Full, not started']);
    expect(names(got.underWay)).toEqual(['Running', 'Between, 30 days ago']);
    expect(got.quiet).toBe(2);
  });

  it('lists every one when asked for all', () => {
    expect(names(currentParts(list, true, NOW).underWay)).toEqual(['Running', 'Between, 30 days ago', 'Between, longer ago', 'Between, no date']);
  });
});

describe('playersText', () => {
  it.each([
    ['joined out of the places', { joined: 1200, places: 1500 }, '1,200 / 1,500'],
    ['joined, with no limit', { joined: 20 }, '20'],
    ['nobody yet', { joined: 0 }, '0'],
    ['never read', {}, '—'],
  ])('%s', (_, t, want) => {
    expect(playersText(cup('Cup', t))).toBe(want);
  });
});

describe('cgeTournamentParam', () => {
  it.each([
    ['?t=5982', 5982],
    ['', null],
    ['?t=worlds', null],
    ['?t=0', null],
    ['?t=1.5', null],
  ])('reads %s', (search, want) => {
    expect(cgeTournamentParam(new URLSearchParams(search))).toBe(want);
  });
});

describe('myPlaceText', () => {
  const mine = {
    linked: true,
    tournaments: [
      { cge_tournament: 1, waiting: false },
      { cge_tournament: 2, waiting: true },
    ],
  };
  it.each([
    { name: 'joined', t: cup('A', { cge_tournament: 1, stage: 3 }), who: mine, want: 'You joined stage 3' },
    { name: 'waiting', t: cup('A', { cge_tournament: 2, stage: 1 }), who: mine, want: 'You are waiting for stage 1' },
    { name: 'in neither', t: cup('A', { cge_tournament: 4 }), who: mine, want: null },
    { name: 'nobody signed in', t: cup('A', { cge_tournament: 1 }), who: null, want: null },
  ])('$name', ({ t, who, want }) => {
    expect(myPlaceText(t, who)).toBe(want);
  });
});
