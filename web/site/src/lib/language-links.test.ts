import { afterEach, describe, expect, it, vi } from 'vitest';
import { linkAddress } from './language-links';

afterEach(() => vi.unstubAllGlobals());

describe('linkAddress', () => {
  const here = { pathname: '/fr/ratings/', search: '?format=3', hash: '#top' };
  it.each([
    ["a page's link, in the page's language", 'fr', '/news/', undefined, '/fr/news/'],
    ["a page's link on an English page", 'en', '/news/', undefined, '/news/'],
    ['the picker, to the same view in the language picked', 'fr', '/zh-hans/ratings/', 'zh-hans', '/zh-hans/ratings/?format=3#top'],
    ['the picker, to the same view in English', 'fr', '/ratings/', 'en', '/ratings/?format=3#top'],
  ] as const)('leads %s', (_, lang, href, picked, want) => {
    vi.stubGlobal('document', { documentElement: { lang } });
    expect(linkAddress(href, picked, here)).toBe(want);
  });
});
