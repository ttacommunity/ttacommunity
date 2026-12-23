import { describe, expect, it } from 'vitest';
import { formatName, modelLabel, rank, rating, cRating, rd, winRate, isTopThree, titleBadge, titleText, badgeHover, flagSrc, engineName, resetModeName, resetName, engineNote, delta } from './leaderboard-display';

describe('formatName', () => {
  it.each([
    [0, 'All Formats'],
    [2, '2-Player (Duel)'],
    [3, '3-Player'],
    [4, '4-Player'],
  ] as const)('names format %i as upstream does', (format, name) => {
    expect(formatName(format)).toBe(name);
  });
});

describe('modelLabel', () => {
  it.each([
    ['glicko2_daneo', 'GlickoD'],
    ['glicko2_daneo_softer', 'GlickoD · Season Reset'],
    ['glicko2_std', 'Glicko-2 Standard'],
  ] as const)('labels %s with upstream engine and mode names', (model, label) => {
    expect(modelLabel(model)).toBe(label);
  });
});

describe('numbers', () => {
  it('prefixes a rank with #', () => {
    expect(rank(7)).toBe('#7');
  });

  it('shows a dash for a player with no rank', () => {
    expect(rank(null)).toBe('–');
  });

  it('marks only ranks 1 to 3 as top three', () => {
    expect([1, 2, 3, 4].map(isTopThree)).toEqual([true, true, true, false]);
    expect(isTopThree(null)).toBe(false);
  });

  it('shows ratings and deviation as whole numbers by default, or to one place', () => {
    expect(cRating(1834.456)).toBe('1834');
    expect(cRating(1834.556)).toBe('1835');
    expect(cRating(1834.456, 1)).toBe('1834.5');
    expect(rating(2012.04)).toBe('2012');
    expect(rating(2012.04, 1)).toBe('2012.0');
  });

  it('shows the deviation with a plus-minus sign as whole numbers by default, or to one place', () => {
    expect(rd(59.26)).toBe('±59');
    expect(rd(59.26, 1)).toBe('±59.3');
  });

  it('shows the win rate as a percentage to one place', () => {
    expect(winRate(61.25)).toBe('61.3%');
    expect(winRate(0)).toBe('0.0%');
  });
});

describe('flagSrc', () => {
  it('points at the lower-case SVG for a country code', () => {
    expect(flagSrc('PL')).toBe('/flags/pl.svg');
  });
});

describe('engineName and resetModeName', () => {
  it.each([
    ['glicko2_daneo', 'GlickoD', 'Continuous (Career)'],
    ['glicko2_daneo_softer', 'GlickoD', 'Season Reset'],
    ['glicko2_std', 'Glicko-2 Standard', 'Continuous (Career)'],
  ] as const)('splits %s into upstream engine and reset mode names', (model, engine, mode) => {
    expect(engineName(model)).toBe(engine);
    expect(resetModeName(model)).toBe(mode);
  });
});

describe('resetName', () => {
  it.each([
    ['continuous', 'Continuous (Career)'],
    ['softer', 'Season Reset'],
  ] as const)('names reset mode %s as upstream does', (mode, name) => {
    expect(resetName(mode)).toBe(name);
  });
});

describe('engineNote', () => {
  it.each([
    ['glicko2_daneo', ''],
    ['glicko2_daneo_softer', ''],
    ['glicko2_std', 'Standard 1v1 naive baseline'],
  ] as const)('gives %s upstream note %j', (model, note) => {
    expect(engineNote(model)).toBe(note);
  });
});

describe('delta', () => {
  it.each([
    [12.34, '↑+12.3', 'delta-pos'],
    [-3.21, '↓-3.2', 'delta-neg'],
    [0.05, '—0.0', 'delta-zero'],
    [-0.05, '—0.0', 'delta-zero'],
  ] as const)('shows %d as upstream: %s', (value, text, kind) => {
    expect(delta(value)).toEqual({ text, kind });
  });
});

describe('titleBadge', () => {
  it("shows a title's code, with the run's reason on hover", () => {
    expect(titleBadge({ code: 'GM', reason: 'Played in Royal League' })).toEqual({
      code: 'GM',
      text: 'GM',
      hover: 'Played in Royal League',
    });
  });

  it("falls back to the title's full name on hover when the run gave no reason", () => {
    expect(titleBadge({ code: 'WC', reason: '' })?.hover).toBe('World Champion');
  });

  it('shows a Super GM as GM, in its own colour, as upstream', () => {
    expect(titleBadge({ code: 'SGM', reason: 'r' })).toMatchObject({ code: 'SGM', text: 'GM' });
  });

  it('gives nothing for a player without a title', () => {
    expect(titleBadge(null)).toBeNull();
  });
});

describe('titleText', () => {
  it.each([
    ['SGM', false, 'GM'],
    ['SGM', true, 'Super GM'],
    ['WC', false, 'WC'],
    ['WC', true, '💎 World Champion'],
    ['GM', false, 'GM'],
    ['GM', true, 'Grandmaster'],
  ] as const)('writes %s (long: %s) as %s', (code, long, want) => {
    expect(titleText(code, long)).toBe(want);
  });
});

describe('badgeHover', () => {
  it("shows an admin badge's description on hover, or its label when it has none", () => {
    expect(badgeHover({ label: 'Organiser', description: 'Runs a league' })).toBe('Runs a league');
    expect(badgeHover({ label: 'TD', description: '' })).toBe('TD');
  });
});
