import { describe, expect, it } from 'vitest';
import { tournamentGameHref } from './catalogue-view';
import { tablesHref } from './season-tables';
import { openingTab } from './tournament-tabs';

const opens = (href: string) => {
  const url = new URL(href, 'https://example.org');
  return openingTab(url.hash, url.searchParams);
};

describe('openingTab', () => {
  it.each([
    ['a tournament', '/ratings/tournaments/?t=international', 'champions'],
    ["a season's tables", tablesHref('international', { season: '35' }), 'tables'],
    ['one game', tournamentGameHref({ tournament: 'worlds', season: '2026', stage: 'Final', group: 'A', match_id: 77 }), 'games'],
    ['a named tab', '/ratings/tournaments/?t=international#records', 'records'],
    ['a named tab over the tables asked for', '/ratings/tournaments/?t=international&tables=35#rules', 'rules'],
    ['a hash that is no tab', '/ratings/tournaments/?t=international#nothing', 'champions'],
  ])('opens %s', (_, href, want) => {
    expect(opens(href)).toBe(want);
  });
});
