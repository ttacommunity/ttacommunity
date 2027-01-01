import { describe, expect, it } from 'vitest';
import { slugOf } from './slug';

describe('slugOf', () => {
  it.each([
    ['Swiss rounds', 'swiss-rounds'],
    ['  Byes & forfeits! ', 'byes-forfeits'],
    ['Résultats et classement', 'resultats-et-classement'],
    ['Tie-breaks: Buchholz', 'tie-breaks-buchholz'],
    ['A'.repeat(50), 'a'.repeat(40)],
    ['!!!', ''],
  ])('makes an address of %j', (title, want) => {
    expect(slugOf(title)).toBe(want);
  });
});
