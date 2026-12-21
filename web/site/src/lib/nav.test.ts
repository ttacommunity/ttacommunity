import { describe, expect, it } from 'vitest';
import { breadcrumb, countText, devSignOutHref, placeOf, sections } from './nav';

describe('sections', () => {
  it('lists Home, then the sections with pages', () => {
    expect(sections.map((s) => s.label)).toEqual(['Home', 'Ratings', 'Tournaments', 'Leaders & Wonders', 'Bread & Circuses', 'Pulse', 'Movies']);
  });
  it('gives every page a description', () => {
    const pages = sections.flatMap((s) => s.pages);
    expect(pages.filter((p) => p.description === '')).toEqual([]);
  });
  it.each([
    ['Movies', 'movies'],
    ['Bread & Circuses', 'news'],
  ])('counts what is new on %s', (label, count) => {
    expect(sections.find((s) => s.label === label)?.count).toBe(count);
  });
  it('counts unseen news on the news page too', () => {
    expect(sections.flatMap((s) => s.pages).find((p) => p.href === '/news/')?.count).toBe('news');
  });
  it('lists each page once', () => {
    const hrefs = sections.flatMap((s) => s.pages.map((p) => p.href));
    expect(new Set(hrefs).size).toBe(hrefs.length);
  });
});

describe('placeOf', () => {
  it.each([
    ['the home page', '/', 'Home', undefined],
    ['the leaderboard', '/ratings/', 'Ratings', 'Leaderboard'],
    ['the leaderboard without its slash', '/ratings', 'Ratings', 'Leaderboard'],
    ['a player page', '/ratings/player/', 'Ratings', 'Leaderboard'],
    ["a player's achievements", '/ratings/player/achievements/', 'Ratings', 'Leaderboard'],
    ['model analysis', '/ratings/analysis/', 'Ratings', 'Model analysis'],
    ["a tab of model analysis", '/ratings/analysis/seats/', 'Ratings', 'Model analysis'],
    ['methodology', '/ratings/methodology/', 'Ratings', 'Methodology'],
    ['the FAQ', '/ratings/faq/', 'Ratings', 'FAQ & guide'],
    ['all tournaments', '/tournaments/', 'Tournaments', 'All tournaments'],
    ['brackets', '/tournaments/brackets/', 'Tournaments', 'Brackets'],
    ['the Hall of Fame', '/tournaments/hall-of-fame/', 'Tournaments', 'Hall of Fame'],
    ['a Hall of Fame series', '/tournaments/hall-of-fame/royal_league/', 'Tournaments', 'Hall of Fame'],
    ['the community leaderboard', '/tournaments/community/', 'Tournaments', 'Community leaderboard'],
    ['blitz', '/blitz/', 'Tournaments', 'Blitz'],
    ['card statistics', '/ratings/cards/', 'Leaders & Wonders', 'Card Statistics'],
    ['card combos', '/ratings/cards/combos/', 'Leaders & Wonders', 'Card Combos'],
    ['a card detail page', '/ratings/cards/hammurabi/', 'Leaders & Wonders', 'Card Statistics'],
    ['pulse lobby', '/pulse/', 'Pulse', 'Lobby & Standings'],
    ['pulse info', '/pulse/info/', 'Pulse', 'Rules & Rating Guide'],
    ['pulse faq', '/pulse/faq/', 'Pulse', 'FAQ'],
    ['pulse games', '/pulse/games/', 'Pulse', 'Games'],
    ['pulse stats', '/pulse/stats/', 'Pulse', 'Stats'],
    ['movies', '/movies/', 'Movies', undefined],
    ['Nostradamus', '/nostradamus/', 'Bread & Circuses', 'Nostradamus'],
    ['the news', '/news/', 'Bread & Circuses', 'News'],
    ['challenges', '/challenges/', 'Bread & Circuses', 'Challenges'],
    ['a challenge', '/challenges/1ai/', 'Bread & Circuses', 'Challenges'],
    ["a challenge tab's page", '/challenges/weekly/', 'Bread & Circuses', 'Challenges'],
  ])('puts %s in its section and page', (_name, path, section, page) => {
    const place = placeOf(path);
    expect([place?.section.label, place?.page?.label]).toEqual([section, page]);
  });

  it.each([
    ['the account page', '/account/'],
    ['privacy', '/privacy/'],
    ['the design page', '/design/'],
    ['a shared prefix', '/ratingsx/'],
    ['another shared prefix', '/blitzy/'],
  ])('puts %s nowhere', (_name, path) => {
    expect(placeOf(path)).toBeUndefined();
  });
});

describe('breadcrumb', () => {
  const home = { label: 'Home', href: '/' };
  it.each([
    ['a menu page', '/ratings/methodology/', [home, { label: 'Ratings' }, { label: 'Methodology', current: true }]],
    ['a menu page without its slash', '/blitz', [home, { label: 'Tournaments' }, { label: 'Blitz', current: true }]],
    ['a page below a menu page', '/ratings/player/', [home, { label: 'Ratings' }, { label: 'Leaderboard', href: '/ratings/' }]],
    [
      'a tab of a menu page',
      '/tournaments/hall-of-fame/royal_league/',
      [home, { label: 'Tournaments' }, { label: 'Hall of Fame', href: '/tournaments/hall-of-fame/' }],
    ],
  ])('leads from Home to %s', (_name, path, want) => {
    expect(breadcrumb(path)).toEqual(want);
  });

  it.each([
    ['the home page', '/'],
    ['a page in no section', '/account/'],
  ])('is empty on %s', (_name, path) => {
    expect(breadcrumb(path)).toEqual([]);
  });
});

describe('devSignOutHref', () => {
  it.each([
    ['the dev site, behind Access', 'dev.ttacommunity.org', '/cdn-cgi/access/logout'],
    ['the production site, public', 'ttacommunity.org', null],
    ['local dev, no Access', '127.0.0.1', null],
    ['before the browser knows the host', '', null],
  ] as const)('on %s', (_name, host, want) => {
    expect(devSignOutHref(host)).toBe(want);
  });
});

describe('countText', () => {
  it.each([
    [0, ''],
    [1, '1'],
    [99, '99'],
    [100, '99+'],
  ])('writes %i as %j', (n, want) => {
    expect(countText(n)).toBe(want);
  });
});
