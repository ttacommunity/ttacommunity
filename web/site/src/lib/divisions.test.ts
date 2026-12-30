import { describe, expect, it } from 'vitest';
import { divisionLevel, divisionTagClass } from './divisions';

describe('divisionLevel', () => {
  it.each([
    ['Grandmaster', 'International Championship', 1],
    ['Master 2', 'International Championship', 2],
    ['Wood 15', 'International Championship', 8],
    ['Emperor', 'Royal League', 1],
    ['Prince 2', 'royal_league', 3],
    ['Baron 22', 'Royal League', 8],
    ['  grandmaster ', 'International Championship', 1],
    ['Division 1', 'International Championship', 1],
    ['Division 3 2', 'international', 3],
    ['Division 5', 'International Championship', 5],
    ['Gold Division', 'Intermezzo Championship', 1],
  ])('places %j in %j at level %i', (name, tournament, level) => {
    expect(divisionLevel(name, tournament)).toBe(level);
  });

  it.each([
    ['Emperor', 'International Championship'],
    ['Grandmaster', 'Royal League'],
    ['Pool', 'World Championship'],
    ['', 'Royal League'],
  ])('gives %j in %j no level', (name, tournament) => {
    expect(divisionLevel(name, tournament)).toBeNull();
  });
});

describe('divisionTagClass', () => {
  it.each([
    ['Emperor', 'Royal League', 'tag tag-level-1'],
    ['Silver 3', 'International Championship', 'tag tag-level-6'],
    ['Pool', 'World Championship', 'tag'],
  ])('draws %j in %j as %j', (name, tournament, want) => {
    expect(divisionTagClass(name, tournament)).toBe(want);
  });
});
