import { afterEach, describe, expect, it, vi } from 'vitest';
import { count, score, signed, counted, ordinal, plural, sizeText } from './numbers';

describe('count', () => {
  it.each([
    ['in an English browser', 1234567, 'en-US', '1,234,567'],
    ['in a German browser', 1234567, 'de-DE', '1.234.567'],
    ['below a thousand', 999, 'en-US', '999'],
  ])('writes a count %s', (_name, n, locale, want) => {
    expect(count(n, locale)).toBe(want);
  });

  it("writes a count in the browser's locale when given none", () => {
    expect(count(1234567)).toBe(new Intl.NumberFormat().format(1234567));
  });
});

describe('score', () => {
  it.each([
    ['a whole score', 197, '197'],
    ['a negative score', -2, '-2'],
    ['a half', 12.5, '12.5'],
    ['more decimals, to one place', 12.75, '12.8'],
  ])('writes %s', (_name, n, want) => {
    expect(score(n)).toBe(want);
  });
});

describe('signed', () => {
  it.each([
    ['a rise', 2.1, 1, '+2.1'],
    ['a fall', -3, 1, '-3.0'],
    ['zero', 0, 1, '0.0'],
    ['minus zero', -0, 1, '0.0'],
    ['a rise that rounds to zero', 0.04, 1, '0.0'],
    ['a fall that rounds to zero', -0.004, 2, '0.00'],
    ['a rise to two places', 2.47, 2, '+2.47'],
    ['a fall in whole points', -0.6, 0, '-1'],
    ['a small move in whole points', 0.4, 0, '0'],
  ])('writes %s', (_name, value, decimals, want) => {
    expect(signed(value, decimals)).toBe(want);
  });

  it.each([
    ['zero', 0, '±0'],
    ['a small move that rounds to zero', 0.4, '±0'],
    ['a rise', 5, '+5'],
  ])('writes %s with a zero of its own', (_name, value, want) => {
    expect(signed(value, 0, '±0')).toBe(want);
  });
});

describe('plural', () => {
  it.each([
    [0, 'entries'],
    [1, 'entry'],
    [2, 'entries'],
  ])('picks the word for %i', (n, want) => {
    expect(plural(n, 'entry', 'entries')).toBe(want);
  });

  it('adds an s when no plural is given', () => {
    expect(plural(2, 'game')).toBe('games');
  });
});

describe('counted', () => {
  it.each([
    [1, 'en', '1 entry'],
    [3, 'en', '3 entries'],
    [1234, 'en', '1,234 entries'],
  ])('writes %i in %s', (n, locale, want) => {
    expect(counted(n, 'entry', 'entries', locale)).toBe(want);
  });
});

describe('ordinal', () => {
  it.each([
    [1, '1st'],
    [2, '2nd'],
    [3, '3rd'],
    [4, '4th'],
    [11, '11th'],
    [12, '12th'],
    [13, '13th'],
    [21, '21st'],
    [22, '22nd'],
    [103, '103rd'],
    [111, '111th'],
  ])('writes %i as %s', (n, want) => {
    expect(ordinal(n)).toBe(want);
  });
});

describe("in the page's language", () => {
  afterEach(() => vi.unstubAllGlobals());

  it.each([
    ['fr', 1, '1er'],
    ['fr', 3, '3e'],
    ['zh-Hans', 3, '第 3'],
  ])('a place in %s: %i', (lang, n, want) => {
    vi.stubGlobal('document', { documentElement: { lang } });
    expect(ordinal(n)).toBe(want);
  });

  it.each([
    [1, '1 partie'],
    [2, '2 parties'],
  ])('a count of %i takes its own translation', (n, want) => {
    vi.stubGlobal('ttacPhrases', { '{count} game': '{count} partie', '{count} games': '{count} parties' });
    expect(counted(n, 'game')).toBe(want);
  });
});

describe('sizeText', () => {
  it.each([
    [4_000_000_000, '4.0 GB'],
    [350_000_000, '350.0 MB'],
    [12_500, '12.5 kB'],
  ])('writes %i bytes as %s: the largest unit under a thousand, one decimal', (bytes, want) => {
    expect(sizeText(bytes)).toBe(want);
  });

  it('writes nothing for a size not known yet, and 0 B for an empty run', () => {
    expect(sizeText(undefined)).toBe('');
    expect(sizeText(0)).toBe('0 B');
  });
});
