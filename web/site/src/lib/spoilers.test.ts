import { describe, expect, it } from 'vitest';
import { flipItem, itemShown, keepSpoilersShown, spoilersShown, type Flips } from './spoilers';

describe('the choice to see results', () => {
  it('is no until the reader makes it, then is kept', () => {
    const kept = new Map<string, string>();
    const storage = { getItem: (k: string) => kept.get(k) ?? null, setItem: (k: string, v: string) => void kept.set(k, v) };
    expect(spoilersShown(storage)).toBe(false);
    keepSpoilersShown(storage, true);
    expect(spoilersShown(storage)).toBe(true);
    keepSpoilersShown(storage, false);
    expect(spoilersShown(storage)).toBe(false);
  });

  it('is no where the browser keeps nothing', () => {
    expect(spoilersShown(null)).toBe(false);
  });
});

describe('one item', () => {
  const none: Flips<string> = { from: false, keys: new Set() };

  it('is revealed alone, and covered again', () => {
    const one = flipItem(false, none, 'gold');
    expect(['gold', 'silver'].map((k) => itemShown(false, one, k))).toEqual([true, false]);
    expect(itemShown(false, flipItem(false, one, 'gold'), 'gold')).toBe(false);
  });

  it('is covered alone while the rest show', () => {
    const one = flipItem(true, none, 'gold');
    expect(['gold', 'silver'].map((k) => itemShown(true, one, k))).toEqual([false, true]);
  });

  it('follows the rest once all are shown or hidden', () => {
    const one = flipItem(false, none, 'gold');
    expect(itemShown(true, one, 'gold')).toBe(true);
    expect(itemShown(false, flipItem(true, one, 'silver'), 'gold')).toBe(false);
  });
});
