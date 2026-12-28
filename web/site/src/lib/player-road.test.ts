import type { CatalogueGame, PlayerResult } from '@ttac/shared/ratings';
import { describe, expect, it } from 'vitest';
import { allPages, climbPoints, gamesByStage, roadGames, roadHref, roadShown, tournamentsEntered } from './player-road';

const entered = (slug: string, season: string, last_played: string, more: Partial<PlayerResult> = {}) =>
  ({ slug, tournament: slug.toUpperCase(), season, edition: season, season_name: '', last_played, shown: true, bracket: false, kind: 'cup', group: '', level: null, ...more }) as PlayerResult;

const results = [entered('open', '2024', '2024-12-01'), entered('cup', '2026', '2026-05-01'), entered('open', '2025', '2025-12-01'), entered('cup', '2025', '2025-06-01')];

const game = (match_id: number, more: Partial<CatalogueGame> = {}) =>
  ({ match_id, date: '2025-01-01', season: '1', stage: '', group: 'Master 1', game: 1, cge_name: null, state: 'played', seats: [{ name: 'Ann', score: 200, outcome: 'finished' }, { name: 'Bob', score: 100, outcome: 'finished' }], ...more }) as CatalogueGame;

const seats = (...scores: [string, number][]) => scores.map(([name, score]) => ({ name, score, outcome: 'finished' as const }));

describe('tournamentsEntered', () => {
  it('lists the tournaments the player was in, the latest played first, their seasons oldest first', () => {
    expect(tournamentsEntered(results).map((t) => [t.slug, t.seasons.map((s) => s.label)])).toEqual([
      ['cup', ['2025', '2026']],
      ['open', ['2024', '2025']],
    ]);
  });

  it('lists a season once, however many editions the player had in it', () => {
    expect(tournamentsEntered([entered('open', '2025', '2025-01-01'), entered('open', '2025', '2025-02-01')])[0]?.seasons).toHaveLength(1);
  });

  it('leaves out a tournament the site has no page for', () => {
    expect(tournamentsEntered([entered('small', '1', '2025-01-01', { shown: false })])).toEqual([]);
  });
});

describe('roadShown', () => {
  it.each([
    ['the latest road when the address names none', null, null, ['cup', '2026']],
    ["a tournament's latest when it names no season", 'open', null, ['open', '2025']],
    ['the season it names', 'open', '2024', ['open', '2024']],
    ["the tournament's latest for a season not played", 'open', '1999', ['open', '2025']],
    ['the latest road for a tournament not played', 'other', '2024', ['cup', '2026']],
  ])('is %s', (_, slug, season, want) => {
    const shown = roadShown(tournamentsEntered(results), slug, season);
    expect([shown?.entered.slug, shown?.season]).toEqual(want);
  });

  it('is none for a player who has been in no tournament', () => {
    expect(roadShown([], null, null)).toBeNull();
  });
});

describe('roadHref', () => {
  it.each([
    ["a player's roads", undefined, { name: 'Ann B' }],
    ['one road', { slug: 'open', season: '2025' }, { name: 'Ann B', t: 'open', s: '2025' }],
  ])('links to %s', (_, at, want) => {
    const url = new URL(roadHref('Ann B', at), 'https://site.example');
    expect(url.pathname).toBe('/ratings/player/road/');
    expect(Object.fromEntries(url.searchParams)).toEqual(want);
  });
});

describe('allPages', () => {
  it('gathers every page in order', async () => {
    const pages = [[game(3)], [game(2)], [game(1)]];
    const all = await allPages((page) => Promise.resolve({ pages: 3, games: pages[page - 1] ?? [] }));
    expect(all.map((g) => g.match_id)).toEqual([3, 2, 1]);
  });
});

describe('roadGames', () => {
  it('puts the games, given newest first, in the order played', () => {
    expect(roadGames([game(2), game(1)], 'Ann', []).map((g) => g.id)).toEqual([1, 2]);
  });

  it.each(['never_played', 'prepared', 'replaced', 'removed'] as const)('leaves out a game that is %s', (state) => {
    expect(roadGames([game(1, { state })], 'Ann', [])).toEqual([]);
  });

  it.each([
    ['the winner', 'Ann', seats(['Ann', 200], ['Bob', 100]), 1],
    ['the loser, by name in any case', 'bob', seats(['Ann', 200], ['Bob', 100]), 2],
    ['a tie for second', 'Cat', seats(['Ann', 200], ['Bob', 100], ['Cat', 100]), 2],
  ])('gives the place of %s', (_, player, at, want) => {
    expect(roadGames([game(1, { seats: at })], player, [])[0]?.place).toBe(want);
  });

  it('gives no place while the game is being played', () => {
    expect(roadGames([game(1, { state: 'running' })], 'Ann', [])[0]?.place).toBeNull();
  });

  it.each([
    ['its season', { season: '18', group: 'Neon' }, 5],
    ['its round, in a ladder of one season', { season: '2017–', stage: 'Round 9', group: 'Rung 2' }, 2],
    ['nothing, for a group with no result', { season: '18', group: 'Other' }, null],
  ])('finds the rung by %s', (_, at, want) => {
    const ladder = [
      entered('l', '18', '2026-01-01', { group: 'Neon', level: 5 }),
      entered('l', '2017–', '2026-01-01', { edition: 'Round 8', group: 'Rung 2', level: 7 }),
      entered('l', '2017–', '2026-01-01', { edition: 'Round 9', group: 'Rung 2', level: 2 }),
    ];
    expect(roadGames([game(1, at)], 'Ann', ladder)[0]?.level).toBe(want);
  });
});

describe('gamesByStage', () => {
  it('keeps each stage and group together, in the order they began', () => {
    const played = roadGames([game(4, { group: 'tiebreak' }), game(3), game(2, { stage: 'Stage 2', group: 'Stage 2' }), game(1)], 'Ann', []);
    expect(gamesByStage(played).map((s) => [s.name, s.games.map((g) => g.id)])).toEqual([
      ['Master 1', [1, 3]],
      ['Stage 2', [2]],
      ['tiebreak', [4]],
    ]);
  });
});

describe('climbPoints', () => {
  it('runs from the first game on the left, the highest rung reached at the top', () => {
    expect(climbPoints([{ level: 9 }, { level: 4 }, { level: 5 }])).toEqual([
      { column: 0, row: 5 },
      { column: 1, row: 0 },
      { column: 2, row: 1 },
    ]);
  });

  it('keeps a game with no known rung level with the one before it', () => {
    expect(climbPoints([{ level: 3 }, { level: null }, { level: 1 }]).map((p) => p.row)).toEqual([2, 2, 0]);
  });
});
