import { describe, expect, it, vi } from 'vitest';
import { closesLine, confirmPlace, countLine, fetchMySignUp, signUp, signUpBox, withdraw, type MySignUp, type SignUps } from './sign-up';

const taking: SignUps = { open: true, closes_at: null, limit: null, state: 'entering', taking: true, waiting: 0, waiting_list: 0, cge: false };
const fromCGE: SignUps = { ...taking, limit: 32, cge: true };
const full: SignUps = { ...taking, limit: 32, state: 'waiting', taking: false };
const closed: SignUps = { ...taking, open: false, state: 'closed', taking: false };
const mine = (status: MySignUp['status'], linked: boolean, name: string | null = null, cge = true, place: number | null = null): MySignUp => ({ status, linked, name, cge, place });

describe('signUpBox', () => {
  it.each([
    ['closed, a visitor', closed, false, null, { kind: 'hidden' }],
    ['closed, an entrant', closed, false, mine('entered', true), { kind: 'hidden' }],
    ['closed, waiting for a link', closed, false, mine('pending', false, 'Newcomer'), { kind: 'pending', name: 'Newcomer', canWithdraw: false }],
    ['closed, on the waiting list', closed, true, mine('waiting', true, null, true, 2), { kind: 'waiting', place: 2 }],
    ['taking, still asking', taking, false, undefined, { kind: 'checking' }],
    ['taking, a visitor', taking, false, null, { kind: 'sign-in' }],
    ['taking, linked', taking, false, mine('none', true), { kind: 'enter' }],
    ['taking, unlinked without a CGE sign-in', taking, false, mine('none', false, null, false), { kind: 'connect-cge' }],
    ['taking, an entrant', taking, false, mine('entered', true), { kind: 'entered', canWithdraw: true }],
    ['taking, waiting for a link', taking, false, mine('pending', false, 'Newcomer'), { kind: 'pending', name: 'Newcomer', canWithdraw: true }],
    ['full, linked', full, false, mine('none', true), { kind: 'join-list' }],
    ['full, unlinked', full, false, mine('none', false), { kind: 'give-name' }],
    ['full, an entrant once round 1 is paired', full, true, mine('entered', true), { kind: 'entered', canWithdraw: false }],
    ['from CGE, linked', fromCGE, false, mine('none', true), { kind: 'confirm' }],
    ['from CGE, unlinked', fromCGE, false, mine('none', false), { kind: 'give-name' }],
    ['from CGE, without a CGE sign-in', fromCGE, false, mine('none', true, null, false), { kind: 'connect-cge' }],
    ['from CGE, confirmed', fromCGE, false, mine('entered', true), { kind: 'entered', canWithdraw: true }],
  ])('%s', (_name, s, paired, m, want) => {
    expect(signUpBox(s, paired, m)).toEqual(want);
  });
});

describe('countLine', () => {
  it.each([
    [0, 0, 0, 'No one has signed up yet.'],
    [1, 0, 0, '1 player entered.'],
    [12, 0, 0, '12 players entered.'],
    [12, 1, 0, '12 players entered, and 1 waiting for their account to be linked.'],
    [0, 3, 0, 'No one entered yet, and 3 waiting for their account to be linked.'],
    [32, 0, 4, '32 players entered, and 4 on the waiting list.'],
    [32, 1, 4, '32 players entered, 4 on the waiting list, and 1 waiting for their account to be linked.'],
  ])('%i entered, %i waiting for a link, %i on the list', (entered, waiting, listed, want) => {
    expect(countLine(entered, { ...taking, waiting, waiting_list: listed })).toBe(want);
  });
});

describe('closesLine', () => {
  it.each([
    ['a closing time', { ...taking, closes_at: '2026-12-01T07:00:00Z' }, 'Sign-ups close on 1 Dec 2026, 18:00 (Australia/Sydney), or when round 1 is paired.'],
    ['no closing time', taking, 'Sign-ups close when round 1 is paired.'],
    ['a limit', { ...taking, limit: 32 }, 'Sign-ups close at 32 players, or when round 1 is paired. After that, players join the waiting list.'],
    ['a limit and a closing time', { ...taking, limit: 32, closes_at: '2026-12-01T07:00:00Z' },
      'Sign-ups close at 32 players, on 1 Dec 2026, 18:00 (Australia/Sydney), or when round 1 is paired. After that, players join the waiting list.'],
    ['full', full, 'Sign-ups are full: players who sign up now join the waiting list, and take a place in turn when one comes free.'],
    ['closed', closed, null],
    ['from CGE, whose places decide, not the limit', fromCGE, 'Sign-ups close when round 1 is paired.'],
  ])('%s', (_name, s, want) => {
    expect(closesLine(s, 'Australia/Sydney')).toBe(want);
  });
});

describe('requests', () => {
  const answering = (status: number, body: unknown = null) => vi.fn(async () => new Response(body === null ? null : JSON.stringify(body), { status }));
  it('reads the sign-up with the session, null when signed out', async () => {
    const ok = answering(200, mine('entered', true));
    expect(await fetchMySignUp('https://api.example/', 'us_open', '2027', ok)).toEqual(mine('entered', true));
    expect(ok).toHaveBeenCalledWith('https://api.example/v1/me/sign-ups/us_open/2027', { credentials: 'include' });
    expect(await fetchMySignUp('https://api.example', 'us_open', '2027', answering(401, { error: 'not signed in' }))).toBeNull();
  });
  it.each([
    ['signing up linked', (f: typeof fetch) => signUp('https://api.example', 'us_open', '2027', null, f), 'PUT', '{}'],
    ['signing up with a username', (f: typeof fetch) => signUp('https://api.example', 'us_open', '2027', '  Newcomer ', f), 'PUT', '{"tta_name":"Newcomer"}'],
  ])('sends %s with the session', async (_name, send, method, body) => {
    const ok = answering(200, mine('pending', false, 'Newcomer'));
    expect(await send(ok as unknown as typeof fetch)).toEqual({ ok: true });
    expect(ok).toHaveBeenCalledWith('https://api.example/v1/me/sign-ups/us_open/2027', expect.objectContaining({ method, credentials: 'include', body }));
  });
  it.each([
    ['entered', 200, { ...mine('entered', true) }, { ok: true, waiting: false }],
    ['waiting on CGE', 200, { ...mine('waiting', true, null, true, 3) }, { ok: true, waiting: true }],
    ['not accepted on CGE yet', 200, { ...mine('none', true), cge_answer: 'requested' },
      { ok: false, message: 'The organisers have not accepted you in this tournament on CGE yet. Confirm your place again once they have.' }],
    ['invited on CGE', 200, { ...mine('none', true), cge_answer: 'invited' },
      { ok: false, message: 'CGE has invited you to this tournament: accept the invitation in the TTA app, then confirm your place again.' }],
    ['not in the tournament on CGE', 200, { ...mine('none', true), cge_answer: 'none' },
      { ok: false, message: 'CGE does not have you in this tournament: join it in the TTA app first, then confirm your place.' }],
    ['never read from CGE', 200, { ...mine('none', true), cge_answer: 'unread' },
      { ok: false, message: 'We have not read this tournament from CGE yet. Try again in a little while.' }],
    ['CGE not answering', 503, { error: 'CGE did not answer: try again in a minute' }, { ok: false, message: 'CGE did not answer: try again in a minute' }],
  ])('confirming a place: %s', async (_name, status, body, want) => {
    const f = answering(status, body);
    expect(await confirmPlace('https://api.example', 'us_open', '2027', f as unknown as typeof fetch)).toEqual(want);
    expect(f).toHaveBeenCalledWith('https://api.example/v1/me/sign-ups/us_open/2027', expect.objectContaining({ method: 'PUT', credentials: 'include', body: '{}' }));
  });
  it('withdraws with the session, and answers a refusal with its message', async () => {
    const ok = answering(204);
    expect(await withdraw('https://api.example', 'us_open', '2027', ok as unknown as typeof fetch)).toEqual({ ok: true });
    expect(ok).toHaveBeenCalledWith('https://api.example/v1/me/sign-ups/us_open/2027', expect.objectContaining({ method: 'DELETE', credentials: 'include' }));
    const refused = answering(409, { error: 'sign-ups are closed' });
    expect(await withdraw('https://api.example', 'us_open', '2027', refused as unknown as typeof fetch)).toEqual({ ok: false, message: 'sign-ups are closed' });
  });
});
