import type { PlayerHistory, PlayerResult } from '@ttac/shared/ratings';
import { describe, expect, it } from 'vitest';
import { chartedTournament, keepSlots, measuresOf, ratingChart, ratingSummaries, recordsOf, resultsChart } from './compare-charts';

const result = (over: Partial<PlayerResult>): PlayerResult => ({
  slug: 'league', tournament: 'League', kind: 'league', shown: true, edition: '1', season: '1', season_name: '', stage_name: '', stage: '', stage_number: 1,
  group: '', division: '', level: null, top_division: false, place: null, field: null, medal: null, games: 1, placings: [1, 0, 0, 0], table_size: 4, bracket: false,
  opponents: 3, beaten: 3, rank: null, finished: '2025-01-01', last_played: '2025-01-01', ...over,
});

describe('keepSlots', () => {
  it.each([
    ['gives the first players the first colours', {}, ['Ann', 'Bob'], { Ann: 0, Bob: 1 }],
    ['keeps a player’s colour when another leaves', { Ann: 0, Bob: 1, Cat: 2 }, ['Bob', 'Cat'], { Bob: 1, Cat: 2 }],
    ['gives a newcomer the first free colour', { Bob: 1, Cat: 2 }, ['Bob', 'Cat', 'Dan'], { Dan: 0, Bob: 1, Cat: 2 }],
  ])('%s', (_, before, names, want) => {
    expect(keepSlots(before, names)).toEqual(want);
  });
});

describe('chartedTournament', () => {
  const cup = (edition: string) => result({ tournament: 'Cup', slug: 'cup', edition });
  const players = [
    { name: 'Ann', results: [result({ edition: '1' }), cup('1'), cup('2'), cup('3')] },
    { name: 'Bob', results: [result({ edition: '1' }), result({ edition: '2' })] },
  ];
  it.each([
    ['the one chosen', ['Cup'], 'Cup'],
    ['the one most of them played, when none is', [], 'League'],
  ])('is %s', (_, chosen, want) => {
    expect(chartedTournament(players, chosen)).toBe(want);
  });
  it('is none without results', () => {
    expect(chartedTournament([{ name: 'Ann', results: [] }], [])).toBeNull();
  });
});

describe('measuresOf', () => {
  it.each([
    ['groups first where they have an order', [result({ level: 2 })], ['group', 'beaten', 'rank']],
    ['no groups where they have none', [result({})], ['beaten', 'rank']],
  ])('offers %s', (_, results, want) => {
    expect(measuresOf(results)).toEqual(want);
  });
});

describe('resultsChart', () => {
  const players = [
    { name: 'Ann', results: [result({ edition: '3', finished: '2025-03-01', level: 1, place: 1, field: 4, beaten: 3, rank: 5 }), result({ edition: '1', finished: '2025-01-01', level: 2, place: 3, field: 4, beaten: 0, rank: 9 })] },
    { name: 'Bob', results: [result({ edition: '2', finished: '2025-02-01', level: 3, beaten: 1.5 })] },
  ];
  it('puts the editions in order, the first first, whoever played them', () => {
    expect(resultsChart(players, 'beaten').editions).toEqual(['1', '2', '3']);
  });
  it.each([
    ['the level, and the place within it', 'group' as const, [[0, 2.5], [2, 1]], [[1, 3]]],
    ['the share of opponents beaten', 'beaten' as const, [[0, 0], [2, 100]], [[1, 50]]],
    ['the rank then, without the editions that have none', 'rank' as const, [[0, 9], [2, 5]], []],
  ])('draws %s', (_, measure, ann, bob) => {
    expect(resultsChart(players, measure).lines.map((l) => l.points.map((p) => [p.x, p.y]))).toEqual([ann, bob]);
  });
});

describe('ratings', () => {
  const history = (name: string, points: [string, number, number][]): PlayerHistory => ({
    run_id: 1, name, format: 0,
    series: [
      { model: 'glicko2_std', points: [{ date: '2025-01-31', rating: 1, c_rating: 1 }] },
      { model: 'glicko2_daneo', points: points.map(([date, rating, c_rating]) => ({ date, rating, c_rating })) },
    ],
  });
  const ann = history('Ann', [['2025-01-31', 1600, 1400], ['2025-02-28', 1700.44, 1450], ['2025-03-31', 1650, 1500]]);
  it.each([
    ['ratings', false, [1600, 1700.4, 1650]],
    ['conservative ratings', true, [1400, 1450, 1500]],
  ])('draws GlickoD %s', (_, conservative, want) => {
    expect(ratingChart([ann], conservative)[0].points.map((p) => p.y)).toEqual(want);
  });
  it('sums up the latest and the highest', () => {
    expect(ratingSummaries([ann, history('Bob', [])], false)).toEqual([
      { name: 'Ann', latest: 1650, highest: 1700.4, when: '2025-02-28' },
      { name: 'Bob', latest: null, highest: null, when: null },
    ]);
  });
});

describe('recordsOf', () => {
  it('turns each pair round for the other player, and adds a player’s up', () => {
    const pairs = [
      { name: 'Ann', other: 'Bob', games: 6, wins: 3, losses: 2, draws: 1 },
      { name: 'Ann', other: 'Cat', games: 1, wins: 1, losses: 0, draws: 0 },
      { name: 'Bob', other: 'Cat', games: 0, wins: 0, losses: 0, draws: 0 },
    ];
    const [ann, bob] = recordsOf({ players: ['Ann', 'Bob', 'Cat'], pairs });
    expect(ann.all).toEqual({ games: 7, wins: 4, losses: 2, draws: 1 });
    expect(bob.against).toEqual([{ games: 6, wins: 2, losses: 3, draws: 1 }, null, { games: 0, wins: 0, losses: 0, draws: 0 }]);
  });
});
