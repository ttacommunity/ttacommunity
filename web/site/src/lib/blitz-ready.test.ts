import { describe, expect, it, vi } from 'vitest';
import { readyFor, sayReady, type MyBlitzCGEGame } from './blitz-ready';
import type { MyBlitzMatch } from './blitz-report';

const now = Date.parse('2026-10-13T20:00:00Z');
const at = (seconds: number) => new Date(now + seconds * 1000).toISOString();
const game = (extra: Partial<MyBlitzCGEGame>): MyBlitzCGEGame => ({
  number: 1, state: 'ready', my_ready_until: null, their_ready_until: null, starts_at: null, first: null, age: null, ...extra,
});
const match = (g: MyBlitzCGEGame | null, extra: Partial<MyBlitzMatch> = {}): MyBlitzMatch => ({
  id: 21, round: 3, a: 'Ann', b: 'Bob', me: 'b', result: null, ruled: false, best_of: 1, best_of_offered: false, proposed_by: null,
  best_of_actions: [], games: [], next_game: 1, cge: { speed: 'liveBlitz', ready_minutes: 5, game: g }, ...extra,
});

describe('readyFor', () => {
  it.each([
    ['nobody ready yet', match(null), null, 'Mark ready and your opponent will be notified.', true],
    ['their own ready', match(game({ my_ready_until: at(252) })), 'Ready · 04:12 left', 'Waiting for Ann.', false],
    ["the opponent's ready", match(game({ their_ready_until: at(185) })), 'Ann is ready · 03:05 left', 'Ann is ready and waiting for you.', true],
    ['both ready', match(game({ state: 'counting', starts_at: at(42) })), 'Starting in 00:42', 'You are both ready. The game starts in the TTA app when the countdown ends.', false],
    ['made on CGE', match(game({ state: 'prepared', first: 'me' })), 'Launching', '', false],
    ['running', match(game({ state: 'running', first: 'me', age: 'II' })), 'In progress', '', false],
    ['a failed game', match(game({ state: 'failed' })), null, 'Mark ready and your opponent will be notified.', true],
    ['game 1 finished, game 2 next', match(game({ state: 'finished', first: 'me' }), { best_of: 3, next_game: 2 }), null, 'Mark ready and your opponent will be notified.', true],
  ])('reads %s', (_name, m, pill, text, canReady) => {
    const r = readyFor(m, now);
    expect(r?.pill ?? null).toBe(pill);
    expect(r?.text).toBe(text);
    expect(r?.canReady).toBe(canReady);
  });

  it.each([
    ['games the players make themselves', match(null, { cge: null })],
    ['a bye', match(null, { b: null, me: 'a', cge: null })],
    ['a decided match', match(game({ state: 'finished', first: 'me' }), { result: 'b', next_game: null })],
    ['an organiser ruling it during the countdown', match(game({ state: 'counting', starts_at: at(42) }), { result: 'a', ruled: true, next_game: null })],
  ])('shows nothing for %s', (_name, m) => {
    expect(readyFor(m, now)).toBeNull();
  });

  it('says a ready that lapsed while the page was open is gone', () => {
    expect(readyFor(match(game({ my_ready_until: at(-1) })), now)?.canReady).toBe(true);
  });

  it.each([
    ['they go first', 'me', ['Bob', 'Ann']],
    ['the opponent goes first', 'opponent', ['Ann', 'Bob']],
  ] as const)('seats the game once it is made: %s', (_name, first, order) => {
    const r = readyFor(match(game({ state: 'running', first, age: 'II' })), now);
    expect(r?.seats.map((s) => s.player)).toEqual(order);
    expect(r?.seats.map((s) => s.mine)).toEqual(order.map((p) => p === 'Bob'));
    expect(r?.age).toBe('Age II');
  });

  it('names the game in a best of 3', () => {
    expect(readyFor(match(game({ number: 2, their_ready_until: at(60) }), { best_of: 3, next_game: 2 }), now)?.pill).toBe('Game 2 · Ann is ready · 01:00 left');
  });
});

describe('sayReady', () => {
  it('posts to the match the player is ready', async () => {
    const fetchFn = vi.fn(async () => new Response('{"starting":false}', { status: 200 }));
    await sayReady('https://api.example/', 'us_open', '2026', 21, fetchFn as unknown as typeof fetch);
    expect(fetchFn).toHaveBeenCalledWith('https://api.example/v1/me/blitz/us_open/2026/matches/21/ready', expect.objectContaining({ method: 'POST', credentials: 'include' }));
  });
});
