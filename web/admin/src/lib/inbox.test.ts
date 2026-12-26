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
    [
      'feedback and pact reports, each leading to its tab, counted together',
      [{ kind: 'feedback' as const, count: 3 }, { kind: 'pulse_pact_reports' as const, count: 1 }],
      [{ label: 'Feedback', href: '/#feedback', count: 3 }, { label: 'Pulse pact reports', href: '/#pulse', count: 1 }],
      4,
    ],
  ])('%s', (_name, items, entries, total) => {
    expect(inboxWaiting({ items })).toEqual({ entries, total });
  });
});
