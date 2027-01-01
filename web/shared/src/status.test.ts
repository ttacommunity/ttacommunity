import { describe, expect, it } from 'vitest';
import { statusClass } from './status';

describe('statusClass', () => {
  it.each([
    { name: 'muted is the status alone', tone: 'muted' as const, want: 'status' },
    { name: 'gold adds its tone', tone: 'gold' as const, want: 'status status-gold' },
  ])('$name', ({ tone, want }) => {
    expect(statusClass(tone)).toBe(want);
  });
});
