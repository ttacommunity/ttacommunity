import { describe, expect, it } from 'vitest';
import { inboxWaiting } from './inbox';

describe('inboxWaiting', () => {
  it.each([
    ['nothing open', [], [], 0],
    [
      'open pact reports, leading to the Pulse tab',
      [{ kind: 'pulse_pact_reports' as const, count: 2 }],
      [{ label: 'Pulse pact reports', href: '/#pulse', count: 2 }],
      2,
    ],
  ])('%s', (_name, items, entries, total) => {
    expect(inboxWaiting({ items })).toEqual({ entries, total });
  });
});
