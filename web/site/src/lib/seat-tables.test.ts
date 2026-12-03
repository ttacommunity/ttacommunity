import { describe, expect, it } from 'vitest';
import { seatGroupsFor, seatPlace } from './seat-tables';

describe('seatGroupsFor', () => {
  const groups = [{ player_count: 2 }, { player_count: 3 }, { player_count: 4 }];
  it.each([
    ['every player count for all formats', 0 as const, [2, 3, 4]],
    ['only its own for a format', 3 as const, [3]],
    ['only its own for another format', 4 as const, [4]],
  ])('gives %s', (_name, format, want) => {
    expect(seatGroupsFor(groups, format).map((g) => g.player_count)).toEqual(want);
  });

  it('gives none when the format has no group', () => {
    expect(seatGroupsFor([{ player_count: 2 }], 4)).toEqual([]);
  });
});

describe('seatPlace', () => {
  const places = [
    { place: 1, count: 1234, rate: 52.5 },
    { place: 2, count: 3, rate: 0.126 },
  ];
  it.each([
    ['a place the seat took, its rate to two decimals', 1, { rate: '52.50', count: 1234 }],
    ['a rate rounded', 2, { rate: '0.13', count: 3 }],
    ['zero for a place the seat never took', 3, { rate: '0.00', count: 0 }],
  ])('gives %s', (_name, place, want) => {
    expect(seatPlace(places, place)).toEqual(want);
  });
});
