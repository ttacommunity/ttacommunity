import { describe, expect, it } from 'vitest';
import { noticeHeading } from './outcome';

describe('noticeHeading', () => {
  it.each([
    ['done', 'Done'],
  ] as const)('names a %s outcome in words', (kind, want) => {
    expect(noticeHeading(kind)).toBe(want);
  });
});
