import { describe, expect, it, vi } from 'vitest';
import { answerBestOf, answerTime, bestOfStatus, choiceText, chooseOpponent, fetchMyBlitz, gameLines, markBlitzSeen, timeStatus, yourRow, type MyBlitzGame, type MyBlitzMatch } from './your-blitz';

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
  cge: { game: null },
  time: null,
  time_actions: [],
  ...extra,
});
const game = { share_code: 'REP-1', a_culture: 50, a_outcome: 'finished', a_turn: 2, b_culture: 40, b_outcome: 'finished', b_turn: 1, finished_at: '2026-10-14T19:30:00Z' } as const;
const played = (number: number, extra: Partial<MyBlitzGame> = {}): MyBlitzGame => ({ number, result: 'a', game, ...extra });

describe('choiceText and chooseOpponent', () => {
  const choice = { match: 24, by: { entrant: 3, name: 'Cy', seed: 3 }, options: [{ entrant: 8, name: 'Hal', seed: 8 }, { entrant: 6, name: 'Fay', seed: 6 }], chosen: null };
  it.each([
    ['whom they meet if they do not choose', null, /you meet \(8\) Hal, the lowest seed left/],
    ['whom they chose, and that they may change it', 6, /^You chose \(6\) Fay\. You can change it/],
  ])('says %s', (_name, chosen, want) => {
    expect(choiceText({ ...choice, chosen })).toMatch(want);
  });
  it('sends the choice for the bye it is made on', async () => {
    const fetchFn = vi.fn<typeof fetch>().mockResolvedValue(new Response(null, { status: 204 }));
    expect(await chooseOpponent('http://api', 'us_open', '2026', 24, 6, fetchFn)).toEqual({ ok: true });
    const [url, init] = fetchFn.mock.calls[0];
    expect([url, init?.method, init?.body]).toEqual(['http://api/v1/me/blitz/us_open/2026/matches/24/opponent', 'POST', '{"opponent":6}']);
  });
});

describe('gameLines', () => {
  it.each([
    ['not played yet, its state beside it', match(), ''],
    ['played', match({ result: 'a', next_game: null, games: [played(1)] }), 'Result: Ann won 50–40.'],
    ["decided by an organiser's ruling", match({ result: 'b', ruled: true, next_game: null }), 'Result: Bob won by forfeit.'],
    ['a bye', match({ b: null, me: 'a', next_game: null }), 'You have the bye this round.'],
  ] as const)('reads a one-game match %s as one line', (_name, m, text) => {
    const lines = gameLines(m);
    expect(lines).toHaveLength(1);
    expect(lines[0].heading).toBe('');
    expect(lines[0].text).toBe(text);
  });

  it('gives a best of 3 a line for each game played, the ready bar showing the next', () => {
    const m = match({ best_of: 3, games: [played(1), played(2, { result: 'b' })], next_game: 3 });
    expect(gameLines(m).map((l) => [l.number, l.heading, l.text])).toEqual([
      [1, 'Game 1', 'Result: Ann won 50–40.'],
      [2, 'Game 2', 'Result: Bob won 40–50.'],
    ]);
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
  it('records the game seen with the session, false when the api refuses', async () => {
    const ok = answering(204);
    expect(await markBlitzSeen('https://api.example', ok)).toBe(true);
    expect(ok).toHaveBeenCalledWith('https://api.example/v1/me/blitz/seen', { method: 'POST', credentials: 'include' });
    expect(await markBlitzSeen('https://api.example', answering(401, { error: 'not signed in' }))).toBe(false);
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
  ])('%s', (_name, m, label) => {
    expect(yourRow(m)).toEqual({ round: 3, sideA: 'Ann', label });
  });
  it('is none without a match', () => {
    expect(yourRow(null)).toBeNull();
  });
});

describe('timeStatus and answerTime', () => {
  const now = Date.parse('2027-01-02T12:00:00Z');
  const zones = { mine: 'Europe/Berlin', theirs: 'Australia/Sydney' };
  const proposed = (extra: Partial<NonNullable<MyBlitzMatch['time']>> = {}) => ({ proposed_by: 'a' as const, starts_at: '2027-01-02T17:00:00Z', message: '', agreed: false, ...extra });
  it.each([
    ['that nothing is proposed', match({ time_actions: ['propose'] }), zones, /^No time agreed yet/],
    ["the opponent's proposal in both zones", match({ time: proposed() }), zones, /^Ann proposes 2 Jan 2027, 18:00 \(Europe\/Berlin\), 3 Jan 2027, 04:00 for Ann\./],
    ['their own proposal, waiting', match({ me: 'a', time: proposed() }), zones, /^You proposed 2 Jan 2027, 18:00 \(Europe\/Berlin\)/],
    ['a proposal passed', match({ time: proposed({ starts_at: '2027-01-02T11:00:00Z' }) }), zones, /which has passed/],
    ['the agreed time, not binding', match({ time: proposed({ agreed: true }) }), zones, /^Agreed: .*Either of you can propose another time\./],
    ["one zone only when the opponent's cannot be read", match({ time: proposed() }), { mine: 'Europe/Berlin', theirs: 'US East' }, /^Ann proposes 2 Jan 2027, 18:00 \(Europe\/Berlin\)\.$/],
    ["one zone only when the opponent's clocks read the same", match({ time: proposed() }), { mine: 'Europe/Berlin', theirs: 'Europe/Paris' }, /^Ann proposes 2 Jan 2027, 18:00 \(Europe\/Berlin\)\.$/],
  ])('says %s', (_name, m, z, want) => {
    expect(timeStatus(m, z, now)).toMatch(want);
  });
  it('says nothing for a bye', () => {
    expect(timeStatus(match({ b: null }), zones, now)).toBe('');
  });
  it('sends a proposal with its time and message, and an acceptance with the time it accepts', async () => {
    const fetchFn = vi.fn<typeof fetch>().mockResolvedValue(new Response(null, { status: 204 }));
    await answerTime('http://api', 'us_open', '2026', 21, 'propose', '2027-01-02T17:00:00.000Z', 'after work?', fetchFn);
    await answerTime('http://api', 'us_open', '2026', 21, 'accept', '2027-01-02T17:00:00Z', '', fetchFn);
    expect(fetchFn.mock.calls.map(([url, init]) => [url, init?.body])).toEqual([
      ['http://api/v1/me/blitz/us_open/2026/matches/21/time', '{"answer":"propose","starts_at":"2027-01-02T17:00:00.000Z","message":"after work?"}'],
      ['http://api/v1/me/blitz/us_open/2026/matches/21/time', '{"answer":"accept","starts_at":"2027-01-02T17:00:00Z"}'],
    ]);
  });
});
