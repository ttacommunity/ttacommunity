import type { PlayerResult } from '@ttac/shared/ratings';
import { describe, expect, it } from 'vitest';
import { medalMarks, medalsSummary } from './medal-marks';

const won = (over: Partial<PlayerResult>): PlayerResult => ({
  slug: 'cup', tournament: 'Cup', kind: 'cup', shown: true, edition: '2025', season: '2025', season_name: '', stage_name: '', stage: '', stage_number: 1,
  group: '', division: '', level: null, top_division: true, place: 1, field: 4, medal: 'gold', games: 1, placings: [1, 0, 0, 0], table_size: 4, bracket: false,
  opponents: 3, beaten: 3, rank: 5, finished: '2025-01-15', last_played: '2025-01-15', ...over,
});
/** A line from 1600 on day 10 of January to 1700 on day 20, drawn a unit a day. */
const line = [{ x: 10, y: 1600 }, { x: 20, y: 1700 }];
const dayOf = (date: string) => Number(date.slice(8));

describe('medalMarks', () => {
  it.each([
    ['on the line between two ratings', '2025-01-15', [15, 1650]],
    ['on a rating', '2025-01-20', [20, 1700]],
    ['at the first rating for a medal before it', '2025-01-02', [10, 1600]],
    ['at the last rating for a medal after it', '2025-01-28', [20, 1700]],
  ])('puts a medal %s', (_, finished, want) => {
    expect(medalMarks([won({ finished })], line, dayOf).map((m) => [m.x, m.y])).toEqual([want]);
  });
  it.each([
    ['a result without a medal', { medal: null }],
    ['a ladder round', { kind: 'ladder' as const }],
    ['a tournament the site does not show', { shown: false }],
    ['an edition still running', { finished: null }],
  ])('leaves out %s', (_, over) => {
    expect(medalMarks([won(over)], line, dayOf)).toEqual([]);
  });
  it('has none where no line is drawn', () => {
    expect(medalMarks([won({})], [], dayOf)).toEqual([]);
  });
  it.each([
    ['their rank then', { medal: 'silver' as const, rank: 7 }, ['Cup 2025', '🥈 Runner-Up · Rank #7']],
    ['the medal alone without a rank', { rank: null }, ['Cup 2025', '🥇 Champion']],
  ])('says the tournament, the medal and %s', (_, over, want) => {
    expect(medalMarks([won(over)], line, dayOf)[0].lines).toEqual(want);
  });
});

describe('medalsSummary', () => {
  it('lists the medals from the first', () => {
    const results = [won({ edition: '2026', finished: '2026-01-12' }), won({ medal: 'bronze', rank: null })];
    expect(medalsSummary(results)).toBe('Medals: Cup 2025: 🥉 3rd Place; Cup 2026: 🥇 Champion · Rank #5');
  });
  it('is empty without any', () => {
    expect(medalsSummary([won({ medal: null })])).toBe('');
  });
});
