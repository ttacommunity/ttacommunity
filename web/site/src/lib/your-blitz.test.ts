import { describe, expect, it, vi } from 'vitest';
import { answerBestOf, bestOfStatus, fetchMyBlitz, gameLines, yourRow, type MyBlitzGame, type MyBlitzMatch } from './your-blitz';

const match = (extra: Partial<MyBlitzMatch> = {}): MyBlitzMatch => ({
  id: 21,
  round: 3,
  a: 'Ann',
  b: 'Bob',
  me: 'b',
  result: null,
  ruled: false,
  best_of: 1,
  best_of_offered: false,
  proposed_by: null,
  best_of_actions: [],
  games: [],
  next_game: 1,
  cge: null,
  ...extra,
});
const game = { share_code: 'REP-1', a_culture: 50, a_outcome: 'finished', a_turn: 2, b_culture: 40, b_outcome: 'finished', b_turn: 1, finished_at: '2026-10-14T19:30:00Z' } as const;
const played = (number: number, extra: Partial<MyBlitzGame> = {}): MyBlitzGame => ({ number, result: 'a', game, ...extra });
const cge: MyBlitzMatch['cge'] = { speed: 'liveBlitz', ready_minutes: 5, game: null };

describe('gameLines', () => {
  it.each([
    ['not played yet', match(), 'An organiser records this game once it is played.'],
    ["an organiser's game", match({ result: 'a', next_game: null, games: [played(1)] }), 'An organiser recorded this result: Ann won 50–40.'],
    ["an organiser's ruling", match({ result: 'b', ruled: true, next_game: null }), 'An organiser recorded this result: Bob won by forfeit.'],
    ['a bye', match({ b: null, me: 'a', next_game: null }), 'You have the bye this round.'],
  ] as const)('reads a one-game match %s as one line', (_name, m, text) => {
    const lines = gameLines(m);
    expect(lines).toHaveLength(1);
    expect(lines[0].heading).toBe('');
    expect(lines[0].text).toBe(text);
  });

  it('gives a best of 3 an organiser records a line for each game, and one for the next', () => {
    const m = match({ best_of: 3, games: [played(1), played(2, { result: 'b' })], next_game: 3 });
    expect(gameLines(m).map((l) => [l.number, l.heading])).toEqual([
      [1, 'Game 1'],
      [2, 'Game 2'],
      [3, 'Game 3'],
    ]);
    expect(gameLines(m)[1].text).toBe('An organiser recorded this result: Bob won 40–50.');
    expect(gameLines(m)[2].text).toBe('An organiser records this game once it is played.');
  });

  it.each([
    ['a one-game match not played yet', match({ cge }), ['']],
    ['a one-game match CGE recorded', match({ cge, result: 'a', next_game: null, games: [played(1)] }), ['Result: Ann won 50–40.']],
    ['a best of 3 after game 1', match({ cge, best_of: 3, next_game: 2, games: [played(1)] }), ['Result: Ann won 50–40.']],
  ])('reads a match whose games are made on CGE: %s', (_name, m, texts) => {
    expect(gameLines(m).map((l) => l.text)).toEqual(texts);
  });

  it('says when a best of 3 is decided by a ruling', () => {
    const lines = gameLines(match({ best_of: 3, result: 'b', ruled: true, games: [played(1)], next_game: null }));
    expect(lines.at(-1)?.text).toBe('An organiser decided the match: Bob goes through.');
  });
});

describe('bestOfStatus', () => {
  it.each([
    ['a round of one-game matches', match(), ''],
    ['nothing proposed', match({ best_of_offered: true, best_of_actions: ['propose'] }), 'may be best of 3 if you and Ann both agree before game 1'],
    ['their own proposal', match({ best_of_offered: true, proposed_by: 'b', best_of_actions: ['withdraw'] }), 'You proposed best of 3. Ann can accept it until game 1 is played.'],
    ["the opponent's proposal", match({ best_of_offered: true, proposed_by: 'a', best_of_actions: ['accept', 'decline'] }), 'Ann proposes best of 3'],
    ['agreed, one game each', match({ best_of: 3, games: [played(1), played(2, { result: 'b' })] }), 'Best of 3: Ann 1, Bob 1.'],
    ['decided by its games', match({ best_of: 3, result: 'b', games: [played(1, { result: 'b' }), played(2, { result: 'b' })] }), 'Best of 3: Ann 0, Bob 2. Bob goes through.'],
    ['settled as one game', match({ best_of_offered: true, games: [played(1)] }), ''],
  ])('%s', (_name, m, want) => {
    if (want === '') expect(bestOfStatus(m)).toBe('');
    else expect(bestOfStatus(m)).toContain(want);
  });
});

describe('the requests', () => {
  const answering = (status: number, body: unknown = null) => vi.fn(async () => new Response(body === null ? null : JSON.stringify(body), { status }));
  it('reads the match with the session, null when signed out', async () => {
    const ok = answering(200, { match: match() });
    expect(await fetchMyBlitz('https://api.example/', 'us_open', '2026', ok)).toEqual({ match: match() });
    expect(ok).toHaveBeenCalledWith('https://api.example/v1/me/blitz/us_open/2026', { credentials: 'include' });
    expect(await fetchMyBlitz('https://api.example', 'us_open', '2026', answering(401, { error: 'not signed in' }))).toBeNull();
  });
  it.each([
    ['a best-of-3 answer', (f: typeof fetch) => answerBestOf('https://api.example', 'us_open', '2026', 21, 'accept', f), 'POST', '/best-of', '{"answer":"accept"}'],
  ])('sends %s with the session and answers a refusal with its message', async (_name, send, method, end, body) => {
    const ok = answering(204);
    expect(await send(ok as unknown as typeof fetch)).toEqual({ ok: true });
    expect(ok).toHaveBeenCalledWith(`https://api.example/v1/me/blitz/us_open/2026/matches/21${end}`, expect.objectContaining({ method, credentials: 'include' }));
    if (body !== undefined) expect(ok).toHaveBeenCalledWith(expect.any(String), expect.objectContaining({ body }));
    expect(await send(answering(409, { error: 'this result can no longer be changed here' }) as unknown as typeof fetch)).toEqual({ ok: false, message: 'this result can no longer be changed here' });
  });
});

describe('yourRow', () => {
  it.each([
    ['to be played', match(), 'Your game'],
    ["the opponent's proposal", match({ best_of_offered: true, proposed_by: 'a', best_of_actions: ['accept', 'decline'] }), 'Your game: answer the best-of-3 proposal'],
    ['the next game of a best of 3', match({ best_of: 3, games: [played(1)], next_game: 2 }), 'Your game'],
    ['played', match({ result: 'a', next_game: null, games: [played(1)] }), 'Your game'],
    ['a game on CGE to play', match({ cge }), 'Your game'],
    ['a game on CGE being played', match({ cge: { ...cge, game: { number: 1, state: 'running', my_ready_until: null, their_ready_until: null, starts_at: null, first: 'me', age: 'I' } } }), 'Your game'],
    ['a match on CGE decided', match({ cge, result: 'a', next_game: null, games: [played(1)] }), 'Your game'],
  ])('%s', (_name, m, label) => {
    expect(yourRow(m)).toEqual({ round: 3, sideA: 'Ann', label });
  });
  it('is none without a match', () => {
    expect(yourRow(null)).toBeNull();
  });
});
