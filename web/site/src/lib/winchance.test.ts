import { describe, expect, it } from 'vitest';
import {
  addPlayer,
  formatBand,
  formatChance,
  movePlayer,
  parsePlayersParam,
  parseRecentFormParam,
  placeLabel,
  playerNote,
  winChanceApiUrl,
  winChanceHref,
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

  it('builds shareable and API URLs for both models', () => {
    expect(winChanceHref(['Alice', 'Bob'], false)).toBe('/ratings/winchance/?player=Alice&player=Bob');
    expect(winChanceHref(['Alice', 'Bob'], true)).toBe('/ratings/winchance/?player=Alice&player=Bob&model=glicko2_daneo_softer');
    expect(parseRecentFormParam('?model=glicko2_daneo_softer')).toBe(true);
    expect(parseRecentFormParam('?player=Alice')).toBe(false);
    expect(winChanceApiUrl('https://api.example', 12, ['Alice', 'Bob'], false)).toBe(
      'https://api.example/v1/runs/12/winchance?player=Alice&player=Bob&model=glicko2_daneo',
    );
    expect(winChanceApiUrl('https://api.example', 12, ['Alice', 'Bob'], true)).toBe(
      'https://api.example/v1/runs/12/winchance?player=Alice&player=Bob&model=glicko2_daneo_softer',
    );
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
});
