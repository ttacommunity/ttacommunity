import type { GameGroup } from '@ttac/shared/ratings';
import { describe, expect, it } from 'vitest';
import { cardsOf, cardTitle, comparableIn, findCards, homeCard, statusCounts } from './game-groups';

type Seat = [name: string, place: number | null, score: number | null, outcome?: 'resigned'];

const game = (number: number | null, ...seats: Seat[]): GameGroup['games'][number] => ({
  number,
  state: seats.some(([, place]) => place === null) ? 'running' : 'played',
  seats: seats.map(([name, place, score, outcome]) => ({ name, place, score, outcome: outcome ?? null })),
});

const group = (name: string, games: GameGroup['games'], over: Partial<GameGroup> = {}): GameGroup => {
  const names = [...new Set(games.flatMap((g) => g.seats.map((s) => s.name)))];
  return { name, status: 'finished', match: false, players: names.map((n) => ({ name: n, won: null })), games, ...over };
};

describe('cardsOf', () => {
  it('gives a finished game its places and scores, and says who resigned', () => {
    const [card] = cardsOf([group('Low 1', [game(1, ['wren', 1, 244], ['finch', 2, null, 'resigned'])])]);
    expect(card).toMatchObject({ group: 'Low 1', game: null, kind: 'game', status: 'finished' });
    expect(card?.rows).toEqual([
      { name: 'wren', place: 1, score: 244, note: '', won: null, scores: [] },
      { name: 'finch', place: 2, score: null, note: 'resigned', won: null, scores: [] },
    ]);
  });

  it('gives a game still going only its players', () => {
    const [card] = cardsOf([group('Low 2', [game(1, ['wren', null, null], ['finch', null, null])], { status: 'running' })]);
    expect([card?.kind, card?.status, card?.rows.map((r) => r.name)]).toEqual(['players', 'running', ['wren', 'finch']]);
  });

  it('gives a group whose games have not been made its members', () => {
    const [card] = cardsOf([group('Low 3', [], { status: 'waiting', players: [{ name: 'wren', won: null }] })]);
    expect([card?.kind, card?.status, card?.rows.map((r) => r.name)]).toEqual(['players', 'waiting', ['wren']]);
  });

  it('gives a match the games each won, with their scores in every game played', () => {
    const games = [game(1, ['wren', 1, 207], ['finch', 2, 198]), game(2, ['wren', 1, 90], ['finch', 2, null, 'resigned']), game(3, ['wren', null, null], ['finch', null, null])];
    const [card, ...rest] = cardsOf([group('Semifinal 1', games, { match: true, status: 'running', players: [{ name: 'wren', won: 2 }, { name: 'finch', won: 0 }] })]);
    expect([card?.kind, card?.status, rest]).toEqual(['match', 'running', []]);
    expect(card?.rows.map((r) => [r.name, r.won, r.scores])).toEqual([
      ['wren', 2, ['207', '90']],
      ['finch', 0, ['198', 'resigned']],
    ]);
  });

  it('gives each of several separate games a card of its own, numbered, with its own status', () => {
    const cards = cardsOf([group('', [game(7, ['wren', 1, 9], ['finch', 2, 8]), game(null, ['robin', null, null], ['wren', null, null])], { status: 'running' })]);
    expect(cards.map((c) => [c.game, c.status, c.kind])).toEqual([
      [7, 'finished', 'game'],
      [2, 'running', 'players'],
    ]);
  });
});

describe('cardTitle', () => {
  const card = (name: string, number: number | null) => ({ group: name, game: number, status: 'finished' as const, kind: 'game' as const, rows: [] });
  it.each([
    ['the group', 'Low 14', null, 'Low 14'],
    ['the stage of a group with no name', '', null, 'Round 50'],
    ['the game alone in a group with no name', '', 3, 'Game 3'],
    ['the group and the game', 'Gold 1', 3, 'Gold 1 · Game 3'],
  ])('names %s', (_, name, number, want) => {
    expect(cardTitle(card(name, number), 'Round 50', '2017')).toBe(want);
  });
});

describe('finding a player', () => {
  const cards = cardsOf([
    group('A', [game(1, ['Wren', 1, 9], ['finch', 2, 8])]),
    group('B', [game(1, ['wren', null, null], ['robin', null, null])], { status: 'running' }),
    group('C', [game(1, ['wren', 1, 9], ['Deleted player', 2, 8])]),
  ]);

  it.each([
    ['', ['A', 'B', 'C']],
    [' FIN', ['A']],
    ['owl', []],
  ])('a search for "%s" keeps the cards with them', (search, want) => {
    expect(findCards(cards, search).map((c) => c.group)).toEqual(want);
  });

  it.each([
    ['the game they are playing before one over', 'WREN', 'B'],
    ['their latest when none is going', 'finch', 'A'],
    ['none for a player in no card', 'owl', undefined],
  ])('goes to %s', (_, player, want) => {
    expect(homeCard(cards, player)?.group).toBe(want);
  });

  it('compares every player but a deleted one', () => {
    expect(cards.map(comparableIn)).toEqual([['Wren', 'finch'], ['wren', 'robin'], ['wren']]);
  });
});

describe('statusCounts', () => {
  it('counts the statuses some have, in the order finished, running, not started', () => {
    expect(statusCounts(['running', 'finished', 'finished'])).toBe('Finished: 2 · Running: 1');
    expect(statusCounts(['waiting'])).toBe('Not started: 1');
  });
});
