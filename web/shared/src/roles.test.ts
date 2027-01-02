import { describe, expect, it } from 'vitest';
import { atLeast } from './roles';

describe('atLeast', () => {
  it.each([
    ['owner', 'admin', true],
    ['admin', 'admin', true],
    ['organiser', 'admin', false],
    ['organiser', 'organiser', true],
    ['tester', 'organiser', false],
    ['tester', 'tester', true],
    [null, 'tester', false],
    [undefined, 'tester', false],
  ] as const)('says whether %s is at least %s', (role, level, want) => {
    expect(atLeast(role, level)).toBe(want);
  });
});
