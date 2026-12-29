import { describe, expect, it } from 'vitest';
import type { HallPodium, HallTournament } from '@ttac/shared/ratings';
import { hallFigures, latestPodiums, panelFigures, placeHolders, podiumTitle, teamTitle, winsText } from './hall-of-fame';

const podium = (season: string, finished: string, ...first: string[]): HallPodium => ({
  season,
  in_champions: true,
  tables: null,
  finished,
  places: first.map((name, i) => ({ place: i + 1, players: [name], team: '' })),
});

const tournament = (given: Partial<HallTournament>): HallTournament => ({
  slug: 'cup',
  name: 'Cup',
  rated: true,
  teams: false,
  group: false,
  card: { icon: '', tagline: '', summary: '', subtitle: '', cadence: '' },
  seasons: 1,
  season_name: 'Season',
  games: 0,
  players: 0,
  first_game: null,
  last_game: null,
  podiums: [],
  most_podiums: [],
  champions: [],
  most_wins: [],
  ...given,
});

describe('latestPodiums', () => {
  it.each([
    ['those finished in the year up to the latest, latest first', [podium('1', '2025-03-01'), podium('2', '2025-11-08'), podium('3', '2026-03-02'), podium('4', '2026-11-08')], ['4', '3']],
    ['one finished a year to the day before the latest is left out', [podium('1', '2025-11-08'), podium('2', '2026-11-08')], ['2']],
    ['an ended tournament shows its final year', [podium('8', '2023-12-01'), podium('9', '2024-10-15'), podium('7', '2023-01-01')], ['9', '8']],
    ['none has none', [], []],
  ])('%s', (_, podiums, want) => {
    expect(latestPodiums(podiums).map((p) => p.season)).toEqual(want);
  });
});

describe('podiumTitle', () => {
  it.each([
    ['a season after its tournament', tournament({ name: 'Royal League' }), '9', 'Royal League 9'],
    ['a team edition is named already', tournament({ name: 'Team Championship', teams: true }), 'Team Championship Season 5', 'Team Championship Season 5'],
    ['a season in a group is named already', tournament({ name: 'Mountains', group: true }), 'Hill Cup 2025', 'Hill Cup 2025'],
  ])('%s', (_, t, season, want) => {
    expect(podiumTitle(t, podium(season, '2026-01-01'))).toBe(want);
  });
});

describe('placeHolders', () => {
  it('lists who holds a place, those sharing it each on their own', () => {
    const owls = { place: 1, players: ['ann', 'bob'], team: 'Owls' };
    const cat = { place: 2, players: ['cat'], team: '' };
    const dan = { place: 2, players: ['dan'], team: '' };
    const p: HallPodium = { season: '1', in_champions: true, finished: '2026-01-01', places: [owls, cat, dan], tables: null };
    expect([1, 2, 3].map((n) => placeHolders(p, n))).toEqual([[owls], [cat, dan], []]);
  });
});

describe('teamTitle', () => {
  it.each([
    ['a team by its name', 'Owls', [], 'Owls'],
    ['its earlier names after it', 'Wrens', ['Owls', 'Larks'], 'Wrens (Owls, Larks)'],
    ['a team with no recorded name', '', [], 'Team'],
  ])('%s', (_, team, earlier, want) => {
    expect(teamTitle(team, earlier)).toBe(want);
  });
});

describe('panelFigures', () => {
  it.each([
    ['years, seasons in its word, games and players', tournament({ seasons: 35, games: 32826, players: 2102, first_game: '2017-10-06', last_game: '2026-12-23' }), ['2017 – 2026', '35 seasons', '32,826 games', '2,102 players']],
    ['one of each', tournament({ seasons: 1, season_name: 'Edition', games: 1, players: 1, first_game: '2026-01-06', last_game: '2026-02-01' }), ['2026', '1 edition', '1 game', '1 player']],
    ['no games yet, no years', tournament({ seasons: 0, season_name: 'Round' }), ['0 rounds', '0 games', '0 players']],
  ])('%s', (_, t, want) => {
    expect(panelFigures(t)).toEqual(want);
  });
});

describe('hallFigures', () => {
  it('counts the rated tournaments, their podiums and champions, their games and their first year', () => {
    const got = hallFigures([
      tournament({ games: 100, first_game: '2019-03-10', podiums: [podium('1', '2020-01-01'), podium('2', '2021-01-01')] }),
      tournament({ games: 50, first_game: '2017-09-25', champions: [{ season: '1', decided: '2018-01-01', players: ['ann'] }] }),
      tournament({ rated: false, games: 7, first_game: '2016-01-01', podiums: [podium('1', '2016-02-01')] }),
    ]);
    expect(got).toEqual({ rated: 2, podiums: 2, champions: 1, games: 150, since: '2017' });
  });

  it('has no first year before any game', () => {
    expect(hallFigures([]).since).toBe('—');
  });
});

describe('winsText', () => {
  it.each([
    [11, '11'],
    [13.5, '13 1/2'],
    [2 + 1 / 3 + 1 / 3, '2 2/3'],
    [1 / 3, '1/3'],
    [1 / 3 + 1 / 3 + 1 / 3, '1'],
    [1 + 1 / 2 + 1 / 3, '1 5/6'],
  ])('%s as %s', (wins, want) => {
    expect(winsText(wins)).toBe(want);
  });
});
