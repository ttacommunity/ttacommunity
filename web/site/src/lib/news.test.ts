import { describe, expect, it } from 'vitest';
import { accountNews, unreadCount, bannerToShow, dismissedHere, externalLink, linkWords, dismissesBanner, rememberDismissed, type MyNewsItem, type NewsItem } from './news';

const item = (id: number, audience: NewsItem['audience']): NewsItem => ({
  id, title: `Item ${id}`, body: '', link: null, link_text: null, audience, published_at: '2026-12-01T09:00:00Z', banner_until: null,
});

/** memory is a Storage holding what it is given, or one that throws on every use when broken. */
function memory(broken = false): Storage {
  const held = new Map<string, string>();
  const fail = () => {
    throw new Error('blocked');
  };
  return {
    get length() { return held.size; },
    clear: () => held.clear(),
    key: (i) => [...held.keys()][i] ?? null,
    getItem: (k) => (broken ? fail() : held.get(k) ?? null),
    setItem: (k, v) => (broken ? fail() : void held.set(k, v)),
    removeItem: (k) => void held.delete(k),
  };
}

describe('bannerToShow', () => {
  it.each([
    ['no banner', null, null, null, false],
    ['not dismissed', item(5, 'site'), null, null, true],
    ['dismissed on another device', item(5, 'site'), 5, null, false],
    ['dismissed in this browser', item(5, 'site'), null, 5, false],
    ['an older one dismissed', item(5, 'site'), 4, 3, true],
  ])('%s', (_name, banner, server, here, shown) => {
    expect(bannerToShow(banner, server, here)).toBe(shown ? banner : null);
  });
});

describe('dismissesBanner', () => {
  it.each([
    ['/news/', false, true],
    ['/news', true, true],
    ['/news/#news-5', false, true],
    ['/account/', true, true],
    ['/account/#data', true, true],
    ['/account/', false, false],
    ['/', true, false],
    ['/newsletter/', true, false],
    ['/accounts/', true, false],
  ])('%s, signed in %s: %s', (path, signedIn, want) => {
    expect(dismissesBanner(path, signedIn)).toBe(want);
  });
});

describe('accountNews', () => {
  const mine = (id: number, audience: NewsItem['audience'], dismissed = false): MyNewsItem => ({ ...item(id, audience), unread: false, dismissed });
  it("keeps the signed-in players' and whole-site items not dismissed, in order", () => {
    const got = accountNews([mine(5, 'site', true), mine(4, 'site'), mine(3, 'players'), mine(2, 'news_page'), mine(1, 'players', true)]);
    expect(got.map((n) => n.id)).toEqual([4, 3]);
  });
});

describe('unreadCount', () => {
  const mine = (id: number, audience: NewsItem['audience'], unread: boolean, dismissed = false): MyNewsItem => ({ ...item(id, audience), unread, dismissed });
  it("counts the unread items the account page lists, not the news page's or those dismissed", () => {
    expect(unreadCount([mine(4, 'site', true, true), mine(3, 'players', true), mine(2, 'news_page', true), mine(1, 'site', false)])).toBe(1);
  });
});

describe('the banner this browser dismissed', () => {
  it('is remembered', () => {
    const store = memory();
    expect(dismissedHere(store)).toBeNull();
    rememberDismissed(store, 7);
    expect(dismissedHere(store)).toBe(7);
  });
  it.each([
    ['no storage', null],
    ['storage that throws', memory(true)],
  ])('is none with %s', (_name, store) => {
    rememberDismissed(store, 7);
    expect(dismissedHere(store)).toBeNull();
  });
});

describe('externalLink', () => {
  it.each([
    ['/blitz/', false],
    ['https://example.test/a', true],
  ])('%s is external: %s', (link, want) => {
    expect(externalLink(link)).toBe(want);
  });
});

describe('linkWords', () => {
  it.each([
    ['its link text', '/blitz/', 'Sign up', 'Sign up'],
    ['the link itself with no text', 'https://example.test/a', null, 'https://example.test/a'],
    ['a path itself with no text', '/blitz/', null, '/blitz/'],
  ])('shows %s', (_name, link, text, want) => {
    expect(linkWords({ link, link_text: text })).toBe(want);
  });
});
