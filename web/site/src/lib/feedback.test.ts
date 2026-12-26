import { describe, expect, it } from 'vitest';
import { FEEDBACK_STATES, feedbackMailto, followUpMailto, pageCameFrom } from './feedback';

describe('feedbackMailto', () => {
  it.each([
    ['a problem, from a page', 'problem' as const, 'The board is blank', '/ratings/', 'mailto:support@ttacommunity.org?subject=Problem%20on%20%2Fratings%2F&body=The%20board%20is%20blank'],
    ['feedback, from a page', 'feedback' as const, 'Love it & more', '/pulse/', 'mailto:support@ttacommunity.org?subject=Feedback%20on%20%2Fpulse%2F&body=Love%20it%20%26%20more'],
    ['nothing typed yet', 'feedback' as const, '', '/', 'mailto:support@ttacommunity.org?subject=Feedback%20on%20%2F'],
    ['lines kept as the player typed them', 'problem' as const, 'One\nTwo', '/', 'mailto:support@ttacommunity.org?subject=Problem%20on%20%2F&body=One%0D%0ATwo'],
  ])('%s', (_name, kind, message, page, want) => {
    expect(feedbackMailto(kind, message, page)).toBe(want);
  });
});

describe('followUpMailto', () => {
  it('names the feedback followed up, by its number and day, for us to find it', () => {
    expect(followUpMailto({ id: 9, kind: 'problem', page: '/ratings/', sent_at: '2026-12-26T09:00:00Z' })).toBe(
      'mailto:support@ttacommunity.org?subject=Follow-up%20on%20problem%20%239%20sent%202026-12-26%20from%20%2Fratings%2F',
    );
  });
});

describe('FEEDBACK_STATES', () => {
  it('names how each stands, as the player reads it', () => {
    expect(Object.values(FEEDBACK_STATES)).toEqual(['Open', 'Backlogged', 'Actioned', 'Denied']);
  });
});

describe('pageCameFrom', () => {
  it.each([
    ['the page the menu was opened on', '/ratings/?season=2026', '/ratings/?season=2026'],
    ['in English, from a page in another language', '/fr/ratings/', '/ratings/'],
    ['none, opened straight', null, ''],
  ])('%s', (_name, back, want) => {
    expect(pageCameFrom(back)).toBe(want);
  });
});
