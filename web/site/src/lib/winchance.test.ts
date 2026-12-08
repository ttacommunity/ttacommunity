import { describe, expect, it } from 'vitest';
import {
  addPlayer,
  formNote,
  formatBand,
  formatChance,
  movePlayer,
  parsePlayersParam,
  parseRecentFormParam,
  parseSeatedParam,
  placeLabel,
  playerNote,
  predictedRows,
  winChanceHref,
  type WinChancePlayer,
  type WinChanceResponse,
} from './winchance';

describe('winchance helpers', () => {
  it('parses up to 4 distinct player names from query string', () => {
    expect(parsePlayersParam('?player=Alice&player=alice&player=Bob&player=Carol&player=Dave&player=Eve')).toEqual([
      'Alice',
      'Bob',
      'Carol',
      'Dave',
    ]);
  });

  it('builds shareable URLs for form, seating, and h2h toggles', () => {
    expect(winChanceHref(['Alice', 'Bob'], true)).toBe('/ratings/winchance/?player=Alice&player=Bob');
    expect(winChanceHref(['Alice', 'Bob'], false)).toBe('/ratings/winchance/?player=Alice&player=Bob&form=0');
    expect(parseRecentFormParam('?player=Alice')).toBe(true);
    expect(parseRecentFormParam('?form=0')).toBe(false);
    expect(winChanceHref(['Alice', 'Bob'], true, true, true)).toBe('/ratings/winchance/?player=Alice&player=Bob&seated=1&h2h=1');
    expect(winChanceHref(['Alice', 'Bob'], false, true)).toBe('/ratings/winchance/?player=Alice&player=Bob&form=0&seated=1');
    expect(parseSeatedParam('?player=Alice&seated=1')).toBe(true);
    expect(parseSeatedParam('?player=Alice&seated=0')).toBe(false);
    expect(parseSeatedParam('?player=Alice')).toBe(false);
  });

  it('adds and reorders players without duplicates or exceeding 4', () => {
    expect(addPlayer(['Alice'], 'alice')).toEqual(['Alice']);
    expect(addPlayer(['A', 'B', 'C', 'D'], 'E')).toEqual(['A', 'B', 'C', 'D']);
    expect(movePlayer(['Alice', 'Bob', 'Carol'], 2, 0)).toEqual(['Carol', 'Alice', 'Bob']);
  });

  it('formats chances, ±1 SD bands, ordinals, and fallback labels', () => {
    expect(formatChance(0.6423)).toBe('64.2%');
    expect(formatBand(0.64, 0.08)).toBe('56–72%');
    expect(formatBand(0.98, 0.05)).toBe('93–100%');
    expect(formatBand(0.5, 0.002)).toBeNull();
    expect(placeLabel(1)).toBe('1st');
    expect(placeLabel(4)).toBe('4th');
    expect(playerNote({ source: 'default', games: 0, few_games: true }, 3)).toContain('Unrated');
    expect(playerNote({ source: 'all_formats', games: 2, few_games: true }, 3)).toContain('3P');
    expect(playerNote({ source: 'format', games: 5, few_games: true }, 2)).toContain('5');
    expect(playerNote({ source: 'format', games: 25, few_games: false }, 2)).toBeNull();
  });

  it.each([
    ['seats unknown', 'unknown', ['Bob', 'Cat', 'Ann'], [2, 3, 1]],
    ['seats in order', 'ordered', ['Cat', 'Ann', 'Bob'], [3, 1, 2]],
  ] as const)('lists the players in the most likely order, %s, each with their seat', (_, mode, names, seats) => {
    const player = (name: string) => ({ name }) as WinChancePlayer;
    const data = {
      players: [player('Ann'), player('Bob'), player('Cat')],
      most_likely_order: { seats_unknown: { players: [1, 2, 0], chance: 0.3 }, seats_ordered: { players: [2, 0, 1], chance: 0.25 } },
    } as unknown as WinChanceResponse;
    const rows = predictedRows(data, mode);
    expect(rows.map((r) => r.player.name)).toEqual(names);
    expect(rows.map((r) => r.seat)).toEqual(seats);
  });

  it.each([
    ['a rise, signed', true, [3.24, -1], 0, 'form +3.2'],
    ['a fall', true, [3.24, -12.36], 1, 'form -12.4'],
    ['no form for this player', true, [3.24, 0], 1, null],
    ['form not weighted', false, [3.24, -12.36], 0, null],
    ['a player the offsets lack', true, [3.24], 1, null],
  ] as const)('notes a player’s recent form under their rating: %s', (_, form, offsets, index, want) => {
    expect(formNote({ form, form_offsets: [...offsets] }, index)).toBe(want);
  });
});
