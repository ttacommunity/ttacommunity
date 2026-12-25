import { describe, expect, it } from 'vitest';
import { audienceLabel, draftChanged, draftOf, emptyDraft, settingOf, type AdminNewsItem } from './news';

const ITEM: AdminNewsItem = {
  id: 3, title: 'Ratings out', body: 'Every game of November.', link: '/ratings/', link_text: 'November ratings', audience: 'site',
  published_at: '2026-12-01T09:00:00Z', banner_until: '2026-12-08T09:00:00Z', seen: 214,
};
/** utc reads a form's local time as UTC, as a browser in UTC does. */
const utc = (local: string) => new Date(`${local}:00Z`).toISOString();

describe('settingOf', () => {
  it.each([
    ['trimmed, an empty link none', { ...emptyDraft('2026-12-01T09:00'), title: ' Hi ', body: ' Text \n', link: '  ', linkText: ' ' },
      { title: 'Hi', body: 'Text', link: null, link_text: null, audience: 'news_page', published_at: '2026-12-01T09:00:00.000Z', banner_until: null }],
    ['a link with its text, trimmed', { ...emptyDraft('2026-12-01T09:00'), title: 'Hi', link: ' /blitz/ ', linkText: ' Sign up ' },
      { title: 'Hi', body: '', link: '/blitz/', link_text: 'Sign up', audience: 'news_page', published_at: '2026-12-01T09:00:00.000Z', banner_until: null }],
    ['a whole-site banner end kept', { ...emptyDraft('2026-12-01T09:00'), title: 'Hi', audience: 'site', bannerUntil: '2026-12-08T09:00' },
      { title: 'Hi', body: '', link: null, link_text: null, audience: 'site', published_at: '2026-12-01T09:00:00.000Z', banner_until: '2026-12-08T09:00:00.000Z' }],
    ['a banner end dropped for another audience', { ...emptyDraft('2026-12-01T09:00'), title: 'Hi', audience: 'players', bannerUntil: '2026-12-08T09:00' },
      { title: 'Hi', body: '', link: null, link_text: null, audience: 'players', published_at: '2026-12-01T09:00:00.000Z', banner_until: null }],
  ] as const)('%s', (_name, draft, want) => {
    expect(settingOf(draft, utc)).toEqual(want);
  });
});

describe('draftOf', () => {
  it("fills the form from an item, on the zone's clocks", () => {
    expect(draftOf(ITEM, 'Australia/Sydney')).toEqual({
      title: 'Ratings out', body: 'Every game of November.', link: '/ratings/', linkText: 'November ratings', audience: 'site',
      published: '2026-12-01T20:00', bannerUntil: '2026-12-08T20:00',
    });
  });
  it('is unchanged until a field changes', () => {
    const d = draftOf(ITEM, 'UTC');
    expect(draftChanged(d, ITEM, 'UTC')).toBe(false);
    expect(draftChanged({ ...d, title: 'Ratings out ' }, ITEM, 'UTC')).toBe(false);
    expect(draftChanged({ ...d, audience: 'players' }, ITEM, 'UTC')).toBe(true);
    expect(draftChanged({ ...d, linkText: 'December ratings' }, ITEM, 'UTC')).toBe(true);
  });
});

describe('audienceLabel', () => {
  it.each([
    ['news_page', 'News page only'],
    ['players', 'Signed-in players'],
    ['site', 'Whole site'],
  ] as const)('names %s', (audience, want) => {
    expect(audienceLabel(audience)).toBe(want);
  });
});
