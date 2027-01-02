/** What admin's sign-ups panel says: where a season's sign-ups stand, why they cannot open yet, what each sign-up waiting for a link needs, and each player on the waiting list. */
import type { components } from '@ttac/shared/api';
import { counted } from '@ttac/shared/numbers';
import type { StatusTone } from '@ttac/shared/status';
import { formatInstant } from '@ttac/shared/time';

export type SignUps = components['schemas']['SignUps'];
export type PendingSignUp = components['schemas']['AdminPendingSignUp'];
export type AdminSignUps = components['schemas']['AdminSignUps'];
export type WaitingPlayer = components['schemas']['AdminWaitingPlayer'];
export type UnconfirmedPlayer = components['schemas']['AdminUnconfirmedPlayer'];

/** signUpsSummary says whether sign-ups are open, until when (the limit, and the closing time in zone, named), and how many wait for a link; for an edition from CGE, that CGE decides the places, its limit unused. */
export function signUpsSummary(s: SignUps, zone: string): string {
  let line: string;
  const until = s.closes_at === null ? '' : `, ${formatInstant(s.closes_at, zone)},`;
  if (!s.open) line = s.limit === null || s.cge ? 'Closed.' : `Closed, with a limit of ${s.limit} players.`;
  else if (s.cge && s.state !== 'closed')
    line = 'Open: players who joined the CGE tournament confirm their place on the site until round 1 is paired. CGE decides who has a place: joined enters them, waiting puts them on the waiting list.';
  else if (s.state === 'waiting') line = `Full at ${s.limit} players: players who sign up join the waiting list, until three days before round 1's deadline (until round 2 is paired when round 1 has none).`;
  else if (s.state === 'closed' && s.limit !== null) line = "Open, but taking no one: three days before round 1's deadline has passed, or round 2 is paired.";
  else if (s.state === 'closed') line = 'Open, but no longer taking entries: the closing time has passed or round 1 is paired.';
  else if (s.limit !== null) line = `Open: players sign up on the site until ${s.limit} have entered${until} or round 1 is paired, whichever comes first; then they join the waiting list.`;
  else if (s.closes_at === null) line = 'Open: players sign up on the site until round 1 is paired.';
  else line = `Open: players sign up on the site until ${formatInstant(s.closes_at, zone)} or round 1, whichever comes first.`;
  return s.waiting === 0 ? line : `${line} ${s.waiting} waiting for their account to be linked.`;
}

/** limitOf reads the limit field: empty for no limit (null), else the number typed. The API refuses one out of range. */
export function limitOf(text: string): number | null {
  const t = text.trim();
  return t === '' ? null : Number(t);
}

/** unconfirmedSummary says, once for the list, that the players CGE has as joined are not paired until they confirm here, and how many sign in here with that CGE account. */
export function unconfirmedSummary(list: readonly UnconfirmedPlayer[]): string {
  const signIn = list.filter((u) => u.signs_in).length;
  const here = signIn === 0 ? 'None signs' : signIn === 1 ? '1 signs' : `${signIn} sign`;
  return `${counted(list.length, 'player')} joined on CGE without confirming their place here: none is paired until they do. ${here} in here with that CGE account.`;
}

/** unconfirmedStatus is a row's short state: whether the player signs in here with that CGE account, the gold of one who could confirm now. */
export function unconfirmedStatus(u: UnconfirmedPlayer): { label: string; tone: StatusTone } {
  return u.signs_in ? { label: 'Signed in', tone: 'gold' } : { label: 'Not signed in', tone: 'muted' };
}

/** waitingNote says when a player joined the waiting list (in zone, named), and when they no longer sign in with CGE, which entering needs. */
export function waitingNote(w: WaitingPlayer, zone: string): string {
  const when = `Joined ${formatInstant(w.joined_at, zone)}.`;
  return w.cge ? when : `${when} No longer signs in with CGE, so cannot be entered.`;
}

/** openBlocker says why sign-ups cannot open, '' when they can: the site must show the tournament, and no round be paired. The API refuses both too. */
export function openBlocker(shown: boolean, rounds: number): string {
  if (!shown) return 'Show the tournament on the site first, under Tournaments.';
  if (rounds > 0) return 'Round 1 is paired: sign-ups can no longer open.';
  return '';
}

/** pendingNote says when a sign-up came (in zone, named) and what accepting it does, or what it needs first. */
export function pendingNote(p: PendingSignUp, zone: string): string {
  const when = `Signed up ${formatInstant(p.signed_up_at, zone)}.`;
  if (p.linked !== null) return `${when} Linked to ${p.linked} after sign-ups closed: Accept enters them.`;
  return `${when} Waiting for the player to link their account by connecting their CGE account.`;
}

/** canAccept says whether accepting a sign-up can enter it: its account is linked by now. The API refuses the rest. */
export function canAccept(p: PendingSignUp): boolean {
  return p.linked !== null;
}
