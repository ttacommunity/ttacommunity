/** A player's sign-up for a tournament: what the sign-up box shows, its count and closing lines, and the requests that read, make and withdraw it. Any tournament that takes sign-ups uses it. */
import { tr } from '@ttac/shared/i18n';
import type { components } from '@ttac/shared/api';
import { formatInstant } from '@ttac/shared/time';
import { counted } from '@ttac/shared/numbers';
import { AccountApiError, answered, change, failureMessage, type Done } from './account';

export type SignUps = components['schemas']['SignUps'];
export type MySignUp = components['schemas']['MySignUp'];

/** SignUpBox is what the box shows: nothing, a wait while it asks, a sign-in note, a note to connect CGE first, the way to sign up (linked, or with a TTA username), to confirm a place taken on CGE, or to join the waiting list, or where the player's sign-up stands. */
export type SignUpBox =
  | { kind: 'hidden' }
  | { kind: 'checking' }
  | { kind: 'sign-in' }
  | { kind: 'connect-cge' }
  | { kind: 'enter' }
  | { kind: 'confirm' }
  | { kind: 'join-list' }
  | { kind: 'give-name' }
  | { kind: 'entered'; canWithdraw: boolean }
  | { kind: 'waiting'; place: number }
  | { kind: 'pending'; name: string; canWithdraw: boolean };

/** signUpBox decides the box from the tournament's sign-ups, whether round 1 is paired, and the viewer's sign-up (undefined while asking, null for nobody signed in): shown while sign-ups are not closed, and after only to a player on the waiting list or whose sign-up still waits for a link. */
export function signUpBox(s: SignUps, paired: boolean, mine: MySignUp | null | undefined): SignUpBox {
  if (mine?.status === 'pending') return { kind: 'pending', name: mine.name ?? '', canWithdraw: s.state !== 'closed' };
  if (mine?.status === 'waiting') return { kind: 'waiting', place: mine.place ?? 0 };
  if (s.state === 'closed') return { kind: 'hidden' };
  if (mine === undefined) return { kind: 'checking' };
  if (mine === null) return { kind: 'sign-in' };
  if (mine.status === 'entered') return { kind: 'entered', canWithdraw: !paired };
  if (!mine.cge) return { kind: 'connect-cge' };
  if (!mine.linked) return { kind: 'give-name' };
  if (s.cge) return { kind: 'confirm' };
  return s.state === 'waiting' ? { kind: 'join-list' } : { kind: 'enter' };
}

/** countLine says how many have entered, how many are on the waiting list, and how many wait for their account to be linked. */
export function countLine(entered: number, s: SignUps): string {
  const { waiting, waiting_list: listed } = s;
  if (entered === 0 && waiting === 0 && listed === 0) return tr('No one has signed up yet.');
  const players = entered === 0 ? tr('No one entered yet') : tr('{count} entered', { count: counted(entered, 'player') });
  if (listed > 0 && waiting > 0) return tr('{players}, {listed} on the waiting list, and {waiting} waiting for their account to be linked.', { players, listed, waiting });
  if (listed > 0) return tr('{players}, and {listed} on the waiting list.', { players, listed });
  return waiting === 0 ? `${players}.` : tr('{players}, and {waiting} waiting for their account to be linked.', { players, waiting });
}

/** closesLine says when sign-ups stop taking entries, at the player limit (none from CGE, whose places decide) or the closing time in the viewer's zone, named; once they are full, that sign-ups join the waiting list. Null once they are closed. */
export function closesLine(s: SignUps, zone: string): string | null {
  if (s.state === 'waiting') return tr('Sign-ups are full: players who sign up now join the waiting list, and take a place in turn when one comes free.');
  if (s.state === 'closed') return null;
  if (s.limit !== null && !s.cge) {
    const limit = counted(s.limit, 'player');
    return s.closes_at === null
      ? tr('Sign-ups close at {limit}, or when round 1 is paired. After that, players join the waiting list.', { limit })
      : tr('Sign-ups close at {limit}, on {time}, or when round 1 is paired. After that, players join the waiting list.', { limit, time: formatInstant(s.closes_at, zone) });
  }
  return s.closes_at === null ? tr('Sign-ups close when round 1 is paired.') : tr('Sign-ups close on {time}, or when round 1 is paired.', { time: formatInstant(s.closes_at, zone) });
}

function path(slug: string, season: string): string {
  return `/v1/me/sign-ups/${encodeURIComponent(slug)}/${encodeURIComponent(season)}`;
}

/** fetchMySignUp returns where the signed-in player's sign-up stands, or null when nobody is signed in. */
export async function fetchMySignUp(base: string, slug: string, season: string, fetchFn: typeof fetch = fetch): Promise<MySignUp | null> {
  const res = await fetchFn(base.replace(/\/+$/, '') + path(slug, season), { credentials: 'include' });
  if (res.status === 401) return null;
  if (!res.ok) throw new AccountApiError(res.status, await failureMessage(res));
  return (await res.json()) as MySignUp;
}

/** signUp signs the player up: a linked one with no name (null), an unlinked one under their TTA username. */
export function signUp(base: string, slug: string, season: string, name: string | null, fetchFn: typeof fetch = fetch): Promise<Done> {
  return change(fetchFn, base, 'PUT', path(slug, season), name === null ? {} : { tta_name: name.trim() });
}

/** CGE_ANSWERS say why confirming a place gave none, by what CGE has of the player. */
const CGE_ANSWERS: Record<NonNullable<MySignUp['cge_answer']>, () => string> = {
  requested: () => tr('The organisers have not accepted you in this tournament on CGE yet. Confirm your place again once they have.'),
  invited: () => tr('CGE has invited you to this tournament: accept the invitation in the TTA app, then confirm your place again.'),
  none: () => tr('CGE does not have you in this tournament: join it in the TTA app first, then confirm your place.'),
  unread: () => tr('We have not read this tournament from CGE yet. Try again in a little while.'),
};

/** Confirmed is how confirming a place went: entered, or on the waiting list; or refused, with why. */
export type Confirmed = { ok: true; waiting: boolean } | { ok: false; message: string };

/** confirmPlace confirms the place the player took on CGE, done once they are entered or on the waiting list; otherwise refused, saying what CGE has of them. */
export async function confirmPlace(base: string, slug: string, season: string, fetchFn: typeof fetch = fetch): Promise<Confirmed> {
  const got = await answered<MySignUp>(fetchFn, base, 'PUT', path(slug, season), {});
  if (!got.ok) return got;
  const why = got.answer?.cge_answer;
  return why === undefined ? { ok: true, waiting: got.answer?.status === 'waiting' } : { ok: false, message: CGE_ANSWERS[why]() };
}

/** withdraw takes the player out, off the waiting list, or their sign-up waiting for a link. */
export function withdraw(base: string, slug: string, season: string, fetchFn: typeof fetch = fetch): Promise<Done> {
  return change(fetchFn, base, 'DELETE', path(slug, season));
}
