import { describe, expect, it } from 'vitest';
import { englishPath, localPath, offeredLanguage } from './languages';

describe('localPath', () => {
  it.each([
    ['a page', 'fr', '/ratings/', '/fr/ratings/'],
    ['the home page', 'zh-hans', '/', '/zh-hans/'],
    ['a page with a view and a place in it', 'fr', '/news/?p=2#news-4', '/fr/news/?p=2#news-4'],
    ['a page already in the language', 'fr', '/fr/ratings/', '/fr/ratings/'],
    ['a page in another language', 'fr', '/zh-hans/ratings/', '/fr/ratings/'],
    ['a translated page, back to English', 'en', '/fr/ratings/', '/ratings/'],
    ['the home page, back to English', 'en', '/fr/', '/'],
    ['a page whose name starts like a language', 'zh-hans', '/france/', '/zh-hans/france/'],
    ['a file', 'fr', '/img/HubLogo.png', '/img/HubLogo.png'],
    ['a page whose view holds a dot', 'fr', '/ratings/player/?name=a.b', '/fr/ratings/player/?name=a.b'],
    ["Cloudflare's own address", 'fr', '/cdn-cgi/access/logout', '/cdn-cgi/access/logout'],
    ['another site', 'fr', '//example.org/', '//example.org/'],
    ['a view of the same page', 'fr', '?page=2', '?page=2'],
  ] as const)('leads to %s', (_, path, href, want) => {
    expect(localPath(path, href)).toBe(want);
  });
});

describe('englishPath', () => {
  it.each([
    ['/fr/ratings/', '/ratings/'],
    ['/fr', '/'],
    ['/zh-hans/', '/'],
    ['/ratings/', '/ratings/'],
    ['/france/', '/france/'],
  ])('reads %s as %s', (path, want) => {
    expect(englishPath(path)).toBe(want);
  });
});

describe('offeredLanguage', () => {
  it.each([
    ['French', ['fr-CA', 'en'], 'fr'],
    ['Chinese as written in China', ['zh-CN', 'zh'], 'zh-hans'],
    ['Chinese, not saying which script', ['zh'], 'zh-hans'],
    ['the first language we have', ['de', 'fr'], 'fr'],
    ['nothing to a reader of English first', ['en-AU', 'fr'], null],
    ['nothing in the script we do not have', ['zh-TW', 'zh-Hant-HK'], null],
    ['nothing in a language we do not have', ['de'], null],
  ])('offers %s', (_, browser, want) => {
    expect(offeredLanguage(browser)).toBe(want);
  });
});
