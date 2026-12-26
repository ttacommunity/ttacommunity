import { describe, expect, it } from 'vitest';
import { compareHref, compareParams, movedWinChance, parseCompareView, type CompareView } from './compare';

const START: CompareView = { tab: 'results', players: [], tournaments: [], everyEdition: false, measure: null, format: 0, conservative: false, recentForm: true, seated: false, h2h: false };

describe('the compare page’s address', () => {
  it.each<[string, string, Partial<CompareView>]>([
    ['the results tab with nothing chosen', '', {}],
    ['players and tournaments', 'player=Ann&player=Bob&tournament=Cup', { players: ['Ann', 'Bob'], tournaments: ['Cup'] }],
    ['every edition any of them played', 'player=Ann&player=Bob&editions=all', { players: ['Ann', 'Bob'], everyEdition: true }],
    ['results over time', 'player=Ann&tournament=Cup&tab=over-time&show=rank', { tab: 'over-time', players: ['Ann'], tournaments: ['Cup'], measure: 'rank' }],
    ['duels between them', 'player=Ann&player=Bob&tab=head-to-head&format=2', { tab: 'head-to-head', players: ['Ann', 'Bob'], format: 2 }],
    ['conservative ratings', 'player=Ann&tab=ratings&curve=conservative', { tab: 'ratings', players: ['Ann'], conservative: true }],
    ['the odds', 'player=Ann&player=Bob&tab=win-chance', { tab: 'win-chance', players: ['Ann', 'Bob'] }],
    ['the odds as set', 'player=Ann&tab=win-chance&form=0&seated=1&h2h=1', { tab: 'win-chance', players: ['Ann'], recentForm: false, seated: true, h2h: true }],
  ])('reads and writes %s', (_, address, view) => {
    expect(parseCompareView(new URLSearchParams(address))).toEqual({ ...START, ...view });
    expect(compareParams({ ...START, ...view }).toString()).toBe(address);
  });
  it.each([
    ['what it does not know as it starts', 'tab=nothing&show=x&format=9&curve=x', START],
    ['the first eight players', 'player=A&player=B&player=C&player=D&player=E&player=F&player=G&player=H&player=I', { ...START, players: ['A', 'B', 'C', 'D', 'E', 'F', 'G', 'H'] }],
    ['a name twice, in any case or spaced, once', 'player=Ann&player=%20ann%20&player=', { ...START, players: ['Ann'] }],
  ])('reads %s', (_, address, want) => {
    expect(parseCompareView(new URLSearchParams(address))).toEqual(want);
  });
});

describe('compareHref', () => {
  it.each([
    ['players', compareHref({ players: ['a b', 'c&d'] }), '/ratings/compare/?player=a+b&player=c%26d'],
    ['a tab', compareHref({ players: ['Ann'], tab: 'win-chance' }), '/ratings/compare/?player=Ann&tab=win-chance'],
  ])('links to %s', (_, got, want) => {
    expect(got).toBe(want);
  });
});

describe('movedWinChance', () => {
  it.each([
    ['keeps the players and settings', '/ratings/winchance/', '?player=a+b&player=Bob&form=0&seated=1', '/ratings/compare/?player=a+b&player=Bob&tab=win-chance&form=0&seated=1'],
    ['keeps the language', '/fr/ratings/winchance/', '?player=Ann', '/fr/ratings/compare/?player=Ann&tab=win-chance'],
    ['opens the tab with nobody chosen', '/ratings/winchance', '', '/ratings/compare/?tab=win-chance'],
  ])('%s', (_, pathname, search, want) => {
    expect(movedWinChance({ pathname, search })).toBe(want);
  });
});
