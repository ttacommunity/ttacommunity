import { describe, expect, it } from 'vitest';
import { canAccept, limitOf, openBlocker, pendingNote, signUpsSummary, unconfirmedNote, waitingNote, type PendingSignUp, type SignUps, type WaitingPlayer } from './sign-ups';

const ZONE = 'Australia/Sydney';
const state = (extra: Partial<SignUps> = {}): SignUps => ({ open: false, closes_at: null, limit: null, state: 'closed', taking: false, waiting: 0, waiting_list: 0, cge: false, ...extra });

describe('signUpsSummary', () => {
  it.each([
    ['closed', state(), 'Closed.'],
    ['closed, with a limit', state({ limit: 32 }), 'Closed, with a limit of 32 players.'],
    ['open, no closing time', state({ open: true, state: 'entering', taking: true }), 'Open: players sign up on the site until round 1 is paired.'],
    ['open, closing', state({ open: true, state: 'entering', taking: true, closes_at: '2026-12-01T07:00:00Z' }), 'Open: players sign up on the site until 1 Dec 2026, 18:00 (Australia/Sydney) or round 1, whichever comes first.'],
    ['open, past its closing time or round 1', state({ open: true, closes_at: '2026-12-01T07:00:00Z' }), 'Open, but no longer taking entries: the closing time has passed or round 1 is paired.'],
    ['with sign-ups waiting', state({ open: true, state: 'entering', taking: true, waiting: 2 }), 'Open: players sign up on the site until round 1 is paired. 2 waiting for their account to be linked.'],
    ['open, with a limit', state({ open: true, state: 'entering', taking: true, limit: 32 }),
      'Open: players sign up on the site until 32 have entered or round 1 is paired, whichever comes first; then they join the waiting list.'],
    ['open, with a limit and a closing time', state({ open: true, state: 'entering', taking: true, limit: 32, closes_at: '2026-12-01T07:00:00Z' }),
      'Open: players sign up on the site until 32 have entered, 1 Dec 2026, 18:00 (Australia/Sydney), or round 1 is paired, whichever comes first; then they join the waiting list.'],
    ['full', state({ open: true, state: 'waiting', limit: 32 }),
      "Full at 32 players: players who sign up join the waiting list, until three days before round 1's deadline (until round 2 is paired when round 1 has none)."],
    ['past the swap cutoff', state({ open: true, limit: 32 }), "Open, but taking no one: three days before round 1's deadline has passed, or round 2 is paired."],
    ['open, from CGE, its limit not used', state({ open: true, state: 'entering', taking: true, limit: 32, cge: true }),
      "Open: players who joined the CGE tournament confirm their place on the site until round 1 is paired. CGE decides who has a place: joined enters them, waiting puts them on the waiting list."],
    ['closed, from CGE', state({ cge: true, limit: 32 }), 'Closed.'],
  ])('%s', (_name, s, want) => {
    expect(signUpsSummary(s, ZONE)).toBe(want);
  });
});

describe('limitOf', () => {
  it.each([
    ['empty, for no limit', ' ', null],
    ['a number', ' 32 ', 32],
  ])('%s', (_name, text, want) => {
    expect(limitOf(text)).toBe(want);
  });
});

describe('unconfirmedNote', () => {
  it.each([
    ['signing in here with that CGE account', true, 'Signs in here with that CGE account, but has not confirmed: not paired until they do.'],
    ['not signing in here', false, 'Has not signed in here with that CGE account: not paired until they sign in and confirm.'],
  ])('%s', (_name, signsIn, want) => {
    expect(unconfirmedNote({ login: 'Ivy', signs_in: signsIn })).toBe(want);
  });
});

describe('waitingNote', () => {
  const waiting = (cge: boolean): WaitingPlayer => ({ member: 1060, name: 'Ivy', joined_at: '2026-10-20T09:00:00Z', cge });
  it.each([
    ['signing in with CGE', waiting(true), 'Joined 20 Oct 2026, 20:00 (Australia/Sydney).'],
    ['no longer signing in with CGE', waiting(false), 'Joined 20 Oct 2026, 20:00 (Australia/Sydney). No longer signs in with CGE, so cannot be entered.'],
  ])('%s', (_name, w, want) => {
    expect(waitingNote(w, ZONE)).toBe(want);
  });
});

describe('openBlocker', () => {
  it.each([
    ['shown, no round', true, 0, ''],
    ['hidden', false, 0, 'Show the tournament on the site first, under Tournaments.'],
    ['round 1 paired', true, 1, 'Round 1 is paired: sign-ups can no longer open.'],
  ])('%s', (_name, shown, rounds, want) => {
    expect(openBlocker(shown, rounds)).toBe(want);
  });
});

describe('pendingNote', () => {
  const pending = (extra: Partial<PendingSignUp> = {}): PendingSignUp => ({ id: 3, account: 41, name: 'Newcomer', signed_up_at: '2026-10-20T09:00:00Z', linked: null, ...extra });
  it.each([
    ['linked since', pending({ linked: 'Newcomer' }), 'Signed up 20 Oct 2026, 20:00 (Australia/Sydney). Linked to Newcomer after sign-ups closed: Accept enters them.'],
    ['not linked yet', pending(), 'Signed up 20 Oct 2026, 20:00 (Australia/Sydney). Waiting for the player to link their account by connecting their CGE account.'],
  ])('%s', (_name, p, want) => {
    expect(pendingNote(p, ZONE)).toBe(want);
  });
});

describe('canAccept', () => {
  const pending = (linked: string | null): PendingSignUp => ({ id: 3, account: 41, name: 'Newcomer', signed_up_at: '2026-10-20T09:00:00Z', linked });
  it.each([
    ['linked since', pending('Newcomer'), true],
    ['not linked yet', pending(null), false],
  ])('%s', (_name, p, want) => {
    expect(canAccept(p)).toBe(want);
  });
});
