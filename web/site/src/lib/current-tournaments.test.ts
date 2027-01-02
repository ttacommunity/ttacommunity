import { describe, expect, it } from 'vitest';
import type { CurrentTournament, MyCurrentTournaments } from '@ttac/shared/ratings';
import { cgeTournamentParam, currentHref, currentParts, myGroupHref, myPlace, playersNamed, playersText, seasonText, statusText } from './current-tournaments';

const NOW = new Date('2031-03-31T12:00:00Z');

const cup = (name: string, t: Partial<CurrentTournament>): CurrentTournament => ({
  cge_tournament: 1,
  name,
  state: 'running',
  slug: null,
  stage: 1,
  season: null,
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
    ['between stages, when nobody can sign up', { joined: 20, places: 36, state: 'between_stages' as const }, '20'],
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
    ['?t=poker-cup-6051', 6051],
    ['?t=french-open-2026-even-games-5894', 5894],
    ['?t=an-older-name-6051', 6051],
    ['', null],
    ['?t=worlds', null],
    ['?t=australian-open-0', null],
    ['?t=poker-cup6051', null],
    ['?t=0', null],
    ['?t=1.5', null],
  ])('reads %s', (search, want) => {
    expect(cgeTournamentParam(new URLSearchParams(search))).toBe(want);
  });
});

describe('currentHref', () => {
  it.each([
    ['Poker Cup', 'poker-cup-7'],
    ['French Open 2026 (even games)', 'french-open-2026-even-games-7'],
    ['  Coupe d’Été & friends! ', 'coupe-d-ete-friends-7'],
    ['锦标赛', '7'],
  ])('names %s in its address, which still reads as its id', (name, want) => {
    const href = currentHref({ cge_tournament: 7, name });
    expect(href).toBe(`/tournaments/current/?t=${want}`);
    expect(cgeTournamentParam(new URL(href, 'https://example.org').searchParams)).toBe(7);
  });
  it('is the list for no tournament', () => {
    expect(currentHref()).toBe('/tournaments/current/');
  });
});

describe('playersNamed', () => {
  const players = ['Wren', 'Finch', 'Goldfinch'].map((name) => ({ name }));
  it.each([
    ['', ['Wren', 'Finch', 'Goldfinch']],
    [' ', ['Wren', 'Finch', 'Goldfinch']],
    [' FINCH ', ['Finch', 'Goldfinch']],
    ['owl', []],
  ])('finds "%s"', (search, want) => {
    expect(playersNamed(players, search).map((p) => p.name)).toEqual(want);
  });
});

describe('myPlace', () => {
  const mine = {
    linked: true,
    tournaments: [
      { cge_tournament: 1, waiting: false, eliminated_in: null },
      { cge_tournament: 2, waiting: true, eliminated_in: null },
      { cge_tournament: 3, waiting: false, eliminated_in: 'Stage 2' },
    ],
  };
  it.each([
    { name: 'joined', t: cup('A', { cge_tournament: 1, stage: 3 }), who: mine, want: { text: 'You joined', tone: 'good' } },
    { name: 'waiting', t: cup('A', { cge_tournament: 2, stage: 1 }), who: mine, want: { text: 'Waiting for a place', tone: 'gold' } },
    { name: 'the last stage of one between stages, which they played', t: cup('A', { cge_tournament: 1, stage: 3, state: 'between_stages', started_at: '2031-03-01T00:00:00Z' }), who: mine, want: { text: 'You played', tone: 'muted' } },
    { name: 'through to the next round of one between stages', t: cup('A', { cge_tournament: 1, stage: 4, state: 'between_stages' }), who: mine, want: { text: 'You joined', tone: 'good' } },
    { name: 'eliminated from a knockout still going on', t: cup('A', { cge_tournament: 3, stage: 4, state: 'between_stages' }), who: mine, want: { text: 'Eliminated in Stage 2', tone: 'muted' } },
    { name: 'in neither', t: cup('A', { cge_tournament: 4 }), who: mine, want: null },
    { name: 'nobody signed in', t: cup('A', { cge_tournament: 1 }), who: null, want: null },
  ])('$name', ({ t, who, want }) => {
    expect(myPlace(t, who)).toEqual(want);
  });
});

describe('myGroupHref', () => {
  const season = { label: '2031', season_name: 'Season', stage: 'Round 3', only: false, stages_are_seasons: false, chips: false };
  const started = { slug: 'cup', season, started_at: '2031-03-01T00:00:00Z' };
  const own = (o: Partial<MyCurrentTournaments['tournaments'][number]>) => ({ linked: true, tournaments: [{ cge_tournament: 1, waiting: false, eliminated_in: null, ...o }] });
  it.each([
    { name: 'the stage being played', t: started, who: own({}), want: '/tournaments/?t=cup&tables=2031&stage=Round+3&player=wren' },
    { name: "a league's main stage", t: { ...started, season: { ...season, stage: '' } }, who: own({}), want: '/tournaments/?t=cup&tables=2031&stage=&player=wren' },
    { name: 'the stage they went out in', t: started, who: own({ eliminated_in: 'Round 2' }), want: '/tournaments/?t=cup&tables=2031&stage=Round+2&player=wren' },
    { name: 'none before the stage starts', t: { ...started, started_at: null }, who: own({}), want: null },
    { name: 'none while waiting for a place', t: started, who: own({ waiting: true }), want: null },
    { name: 'none for a tournament we do not hold', t: { ...started, slug: null }, who: own({}), want: null },
    { name: 'none for a season we do not hold', t: { ...started, season: null }, who: own({}), want: null },
    { name: 'none in a tournament they are not in', t: started, who: own({ cge_tournament: 2 }), want: null },
  ])('is $name', ({ t, who, want }) => {
    expect(myGroupHref(cup('A', t), who, 'wren')).toBe(want);
  });
  it('is none until their player is known', () => {
    expect(myGroupHref(cup('A', started), own({}), null)).toBeNull();
  });
});

describe('seasonText', () => {
  const season = { label: '32', season_name: 'Season', stage: '', only: false, stages_are_seasons: true, chips: false };
  const cupSeason = { label: '2026', season_name: 'Season', stage: 'Round 7', only: false, stages_are_seasons: false, chips: false };
  const started_at = '2031-03-01T00:00:00Z';
  it.each([
    { name: 'a league taking players', t: { state: 'preparing' as const, season }, want: 'Season 32' },
    { name: 'a cup by season and round', t: { season: cupSeason, started_at }, want: '2026 · Round 7' },
    { name: 'the stage alone in the only season', t: { season: { ...cupSeason, only: true }, started_at }, want: 'Round 7' },
    { name: 'the last season between seasons', t: { state: 'between_stages' as const, season, started_at }, want: 'Last: Season 32' },
    { name: 'the next round when players are through to it', t: { state: 'between_stages' as const, season: cupSeason }, want: 'Next: 2026 · Round 7' },
    { name: "CGE's stage when we hold no season", t: { stage: 3 }, want: 'Stage 3' },
    { name: 'nothing with no stage', t: { stage: null }, want: '' },
  ])('$name', ({ t, want }) => {
    expect(seasonText(cup('A', t))).toBe(want);
  });
  it.each([
    { name: 'a league', t: { state: 'between_stages' as const, season }, want: 'Between seasons' },
    { name: 'a cup', t: { state: 'between_stages' as const, season: cupSeason }, want: 'Between stages' },
    { name: 'one taking players', t: { state: 'preparing' as const }, want: 'Taking players' },
  ])('statusText of $name', ({ t, want }) => {
    expect(statusText(cup('A', t))).toBe(want);
  });
});
