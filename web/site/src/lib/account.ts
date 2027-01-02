/** A player's account on the site: who is signed in, what the account page and nav show for them, and their requests to the api, made with the session cookie. */
import { tr } from '@ttac/shared/i18n';
import { hashTab } from '@ttac/shared/tabs';
import type { components } from '@ttac/shared/api';
import type { Question } from '@ttac/shared/Dialog';
import { hasOwnName, isOpenID, PROVIDER_NAMES, type Provider } from '@ttac/shared/providers';
import { errorFields } from '@ttac/shared/ratings';
import { englishPath } from './languages';
import { playerHref } from './player-view';
import { ZONE_COUNTRIES } from './zone-countries';
import type { MenuItem, Waiting, WaitingEntry } from '@ttac/shared/AccountMenu';
import { editionHref } from '@ttac/shared/blitz';

export type Me = components['schemas']['Me'];
export type MyMember = components['schemas']['MyMember'];

/** AccountState is what the account page shows: signed out; signed in but not linked; or linked to a member. */
export type AccountState = { kind: 'signed-out' } | { kind: 'unlinked' } | { kind: 'linked'; member: MyMember; playerHref: string | null };

/** accountState reads who is signed in into what the account page shows. */
export function accountState(me: Me | null): AccountState {
  if (me === null) return { kind: 'signed-out' };
  if (me.member !== null) {
    return { kind: 'linked', member: me.member, playerHref: me.member.player === '' ? null : playerHref(me.member.player) };
  }
  return { kind: 'unlinked' };
}

/** myPlayer is the signed-in player's name on the ratings pages; null for nobody, or an account with no rated player. */
export function myPlayer(me: Me | null): string | null {
  return me?.member?.player || null;
}

/** meToOffer is the reader's player for a search's own-name button, as the search spells them: null for nobody, one already chosen, or one not among its players once those are loaded. */
export function meToOffer(me: string | null, players: readonly { name: string }[], chosen: readonly string[] = []): string | null {
  if (me === null) return null;
  const isMe = (name: string) => name.toLowerCase() === me.toLowerCase();
  if (chosen.some(isMe)) return null;
  return players.length === 0 ? me : (players.find((p) => isMe(p.name))?.name ?? null);
}

/** banNotice is a banned member's ban, with the reason the admin gave ('' for none), or null for anyone else. */
export function banNotice(state: AccountState): { reason: string } | null {
  return state.kind === 'linked' && state.member.banned ? { reason: state.member.ban_reason } : null;
}

/** deleteQuestion asks before deleting the account, which cannot be undone, saying what goes: every way in, and a linked member's Discord name, country, zone and an email from the sign-ins. */
export function deleteQuestion(state: AccountState): Question {
  const text =
    state.kind === 'linked'
      ? tr("Every way you sign in goes, with every session, and the Discord name, country and time zone on {name}, and an email address your sign-ins gave it, are cleared. {name}'s games and ratings stay. This cannot be undone.", { name: state.member.name })
      : tr('Every way you sign in goes, with every session and the details you gave. This cannot be undone.');
  return { heading: tr('Delete your account?'), text, action: tr('Delete account'), final: true };
}

/** navLabel is the nav's account link: Sign in, a member's TTA username, their Discord name, or their Microsoft or Google account's name; never an email address, which the page would show to anyone looking. */
export function navLabel(me: Me | null): string {
  if (me === null) return tr('Sign in');
  if (me.member !== null) return me.member.name;
  if (me.provider === 'discord') return me.display_name || me.username;
  const discord = me.logins.find((l) => l.provider === 'discord');
  if (discord !== undefined) return discord.display_name || discord.username;
  const named = me.logins.find((l) => isOpenID(l.provider) && hasOwnName(l.provider, l.username));
  return named === undefined ? tr('Your account') : named.username;
}

/** showsAdminLink says whether the nav offers the way to admin: to admins and organisers, a convenience only, as admin itself is behind Access. */
export function showsAdminLink(me: Me | null): boolean {
  return me !== null && me.admin_role !== null;
}

/** menuWaiting is what waits for a signed-in player in their menu: new Pulse achievements on their player page, and blitz notices not seen, leading to the newest's game; undefined when nothing does. */
export function menuWaiting(me: Me | null): Waiting | undefined {
  const entries: WaitingEntry[] = [];
  const pulse = me?.unseen_pulse_achievements ?? 0;
  if (pulse > 0 && me?.member?.player) entries.push({ label: tr('New Pulse achievements'), href: `${playerHref(me.member.player, 'pulse')}#pulse-achievements`, count: pulse });
  const blitz = me?.unseen_blitz;
  if (blitz !== undefined && blitz.count > 0 && blitz.tournament !== null && blitz.edition !== null) {
    entries.push({ label: tr('New in your blitz game'), href: `${editionHref(blitz.tournament, blitz.edition)}#your-game`, count: blitz.count });
  }
  return entries.length === 0 ? undefined : { entries, total: entries.reduce((n, e) => n + e.count, 0), none: '' };
}

/** accountMenu is what the nav's menu under a signed-in player's name offers, each with its icon: their player page once linked to one, each tab of the account page at account (the account page's address with the way back), and admin for admins and organisers; null when nobody is signed in, for the Sign in link. */
export function accountMenu(me: Me | null, account: string, adminUrl: string): MenuItem[] | null {
  if (me === null) return null;
  const state = accountState(me);
  const tabs: Record<AccountTab, Omit<MenuItem, 'href'>> = {
    stats: { label: tr('Your stats'), icon: 'stats' },
    news: { label: tr('News'), icon: 'news' },
    notifications: { label: tr('Notifications'), icon: 'settings' },
    pulse: { label: 'TTA Pulse', icon: 'settings' },
    'sign-in': { label: tr('Sign-in & details'), icon: 'settings' },
    data: { label: tr('Your data'), icon: 'data' },
    help: { label: tr('Help & feedback'), icon: 'help' },
  };
  return [
    ...(state.kind === 'linked' && state.playerHref !== null ? [{ label: tr('Your player page'), href: state.playerHref, icon: 'player' as const }] : []),
    ...ACCOUNT_TABS.map((t) => ({ ...tabs[t], href: `${account}#${t}` })),
    ...(showsAdminLink(me) ? [{ label: tr('Admin'), href: adminUrl, icon: 'admin' as const }] : []),
  ];
}

/** adminHref is where the nav's admin link leads from the page at path: on a challenge page, admin's Challenges tab; elsewhere its home. */
export function adminHref(adminUrl: string, path: string): string {
  const home = adminUrl.replace(/\/+$/, '');
  return path.startsWith('/challenges/') ? `${home}/#challenges` : home;
}

/** signedInAs heads the account page: how this browser signed in and as whom, with the Discord username under a display name. */
export function signedInAs(me: Me): { heading: string; detail: string } {
  if (me.provider === 'email') return { heading: tr('Signed in by email as {username}', { username: me.username }), detail: '' };
  if (isOpenID(me.provider)) return { heading: tr('Signed in with {provider} as {username}', { provider: PROVIDER_NAMES[me.provider], username: me.username }), detail: '' };
  if (me.provider === 'cge') return { heading: tr('Signed in with your CGE account as {username}', { username: me.username }), detail: '' };
  return { heading: tr('Signed in with Discord as {username}', { username: me.display_name || me.username }), detail: me.display_name === '' ? '' : tr('Discord username: {username}', { username: me.username }) };
}


/** WayIn is one way into the account as the page lists it, whether it may be removed (only while another remains), whether it may be changed (an email address, for a new one), and for a CGE account what CGE says of the New Leaders & Wonders expansion (null for any other). */
export type WayIn = { provider: Provider; label: string; removable: boolean; changeable: boolean; expansion: Expansion | null };

/** Expansion is what CGE says of the player's New Leaders & Wonders expansion; unknown until they next go through CGE's sign-in. */
export type Expansion = 'owned' | 'missing' | 'unknown';

/** waysIn lists the account's ways in, and which kinds may be added beside them; a CGE account is added by connecting it (cgeAccount). */
export function waysIn(me: Me): { ways: WayIn[]; canAdd: Record<Exclude<Provider, 'cge'>, boolean> } {
  const removable = me.logins.length > 1;
  const ways = me.logins.map((l) => {
    const also = isOpenID(l.provider) ? l.email : l.display_name;
    const name = also === '' || also === l.username ? l.username : `${l.username} (${also})`;
    return { provider: l.provider, label: `${PROVIDER_NAMES[l.provider]}: ${name}`, removable, changeable: l.provider === 'email', expansion: l.provider === 'cge' ? expansionOf(l.owns_expansion) : null };
  });
  const has = (p: Provider) => me.logins.some((l) => l.provider === p);
  return { ways, canAdd: { discord: !has('discord'), email: !has('email'), microsoft: !has('microsoft'), google: !has('google') } };
}

function expansionOf(owns: boolean | null): Expansion {
  if (owns === null) return 'unknown';
  return owns ? 'owned' : 'missing';
}

/** removeQuestion asks before removing the way in listed as label; for a CGE account it says where to withdraw CGE's leave to put the player into games. */
export function removeQuestion(provider: Provider, label: string): Question {
  const cge = provider === 'cge' ? tr('To stop us putting you into games, also remove TTA Community under Connected applications in your CGE profile.') : '';
  return { heading: tr('Remove {name}?', { name: label }), text: [tr('You will no longer sign in that way. You can add it again later.'), cge].filter((s) => s !== '').join(' '), action: tr('Remove') };
}

/** CGEAccount is what the account page shows of the player's CGE account: nothing where CGE is not set up, the way to connect one, or the login of the one connected. */
export type CGEAccount = { kind: 'off' } | { kind: 'connect'; href: string } | { kind: 'connected'; login: string };

/** cgeAccount reads who is signed in into what the page shows of their CGE account; connecting opens the api, which comes back to the account page. */
export function cgeAccount(apiUrl: string, me: Me): CGEAccount {
  const connected = me.logins.find((l) => l.provider === 'cge');
  if (connected !== undefined) return { kind: 'connected', login: connected.username };
  if (!me.cge_ready) return { kind: 'off' };
  return { kind: 'connect', href: `${apiUrl.replace(/\/+$/, '')}/v1/auth/cge?add=true` };
}

/** SIGNERS are the ways in that sign in through their own site, in the order the page offers them. */
export const SIGNERS = ['discord', 'microsoft', 'google'] as const;

/** Signer is a way in that signs in through its own site: Discord, Microsoft or Google. */
export type Signer = (typeof SIGNERS)[number];

/** signInHref opens the api's sign-in with provider, one of SIGNERS or a CGE account, which comes back to the page at back. */
export function signInHref(apiUrl: string, provider: Signer | 'cge', back: string): string {
  return `${apiUrl.replace(/\/+$/, '')}/v1/auth/${provider}?${new URLSearchParams({ return: back })}`;
}

/** addWayInHref opens the api's sign-in with provider to add it to the signed-in account, or to read a CGE account there again, which comes back to the account page. */
export function addWayInHref(apiUrl: string, provider: Signer | 'cge'): string {
  return `${apiUrl.replace(/\/+$/, '')}/v1/auth/${provider}?add=true`;
}

const ACCOUNT = '/account/';

/** backPath is a page on the site to go back to after signing in, with any query, or null for anything else: another site, a fragment, the account page itself. The api applies the same rules. */
export function backPath(value: string | null): string | null {
  if (value === null || value.length > 300 || !value.startsWith('/') || value.startsWith('//') || /[\\#]/.test(value)) return null;
  const page = englishPath(value);
  if (!/^[\x21-\x7e]+$/.test(value) || page === ACCOUNT || page.startsWith(ACCOUNT + '?')) return null;
  return value;
}

/** accountHref is a link to the account page, carrying the page it is on as the way back; resume, for a page's own sign-in link, comes back to that page once signed in. */
export function accountHref(path: string, search: string, resume = false): string {
  const back = backPath(withoutSignInParam(path, search));
  if (back === null) return ACCOUNT;
  return `${ACCOUNT}?${new URLSearchParams(resume ? { back, resume: '1' } : { back })}`;
}

/** signInReturn is where signing in on the account page comes back to: the page a page's own sign-in link came from, else the account page, keeping the way back. */
export function signInReturn(params: URLSearchParams): string {
  const back = backPath(params.get('back'));
  if (back === null) return ACCOUNT;
  return params.get('resume') === '1' ? back : `${ACCOUNT}?${new URLSearchParams({ back })}`;
}

/** isFirstSignIn says whether the api sent the browser here from an account's first sign-in. */
export function isFirstSignIn(params: URLSearchParams): boolean {
  return params.get('signin') === 'first';
}

/** backLabel names the way back from the account page: plain when nothing changed, a warning when changes would be lost, and an invitation once saved. */
export function backLabel(changed: boolean, saved: boolean): string {
  if (saved) return tr('Back to where you were');
  return changed ? tr('Back without saving') : tr('Back');
}

/** SignInNotice is what the account page says on arriving: done (a way in added, an account deleted), or refused (a sign-in or an addition that did not finish). */
export type SignInNotice = SaveOutcome;

/** ACCOUNT_TABS are the signed-in account page's tabs, in order. */
export const ACCOUNT_TABS = ['stats', 'news', 'notifications', 'pulse', 'sign-in', 'data', 'help'] as const;
export type AccountTab = (typeof ACCOUNT_TABS)[number];

/** accountTab is the tab the account page opens on: the one the hash names, else sign-in and details after a first sign-in, one that did not finish or a way in added or refused, else the stats. */
export function accountTab(hash: string, params: URLSearchParams): AccountTab {
  const named = hashTab(ACCOUNT_TABS, hash);
  if (named !== null) return named;
  const result = params.get('signin');
  return result !== null && result !== 'deleted' && result !== 'ok' ? 'sign-in' : 'stats';
}

/** signInNotice reads the address the browser arrived at: a sign-in that did not finish, a way in added or refused (naming it), an account just deleted, or nothing to say. */
export function signInNotice(params: URLSearchParams): SignInNotice | null {
  const named = params.get('way');
  if (params.get('signin') === 'busy') return { kind: 'refused', text: tr('Too many sign-ins just now. Wait a minute, then try again.') };
  if (named === 'cge') return cgeNotice(params.get('signin'));
  const way = named === 'microsoft' || named === 'google' ? PROVIDER_NAMES[named] : 'Discord';
  switch (params.get('signin')) {
    case 'failed':
      return { kind: 'refused', text: tr('Signing in did not finish. Try again.') };
    case 'deleted':
      return { kind: 'done', text: tr('Your account is deleted, and this browser is signed out. Sign in again any time to start a new one.') };
    case 'added':
      return { kind: 'done', text: tr('{way} is added: you can sign in with it from now on.', { way }) };
    case 'email-added':
      return { kind: 'done', text: tr('Your email address is saved: you can sign in with a link sent to it from now on.') };
    case 'taken':
      return {
        kind: 'refused',
        text: tr('That {way} account has an account of its own here. To add it, sign in with it and delete that account, then sign in here again and add it.', { way }),
      };
    case 'has-kind':
      return { kind: 'refused', text: tr('Your account has a {way} account already. Remove it first to add another.', { way }) };
  }
  return null;
}

/** cgeNotice says how connecting a CGE account ended: connected, or why not. */
function cgeNotice(outcome: string | null): SignInNotice | null {
  switch (outcome) {
    case 'added':
      return { kind: 'done', text: tr('Your CGE account is connected: your account is linked to its TTA username, and you can sign in with it from now on.') };
    case 'failed':
      return { kind: 'refused', text: tr('Connecting your CGE account did not finish. Try again.') };
    case 'taken':
      return { kind: 'refused', text: tr('That CGE account is connected to another account here. Sign in with that account instead, or delete it there and connect it here.') };
    case 'has-kind':
      return { kind: 'refused', text: tr('Your account has a CGE account connected already. Remove it first to connect another.') };
    case 'name-linked':
      return {
        kind: 'refused',
        text: tr("That CGE account's TTA username is linked to another account here. If that is you, sign in with that account and connect your CGE account there."),
      };
    case 'other-member':
      return { kind: 'refused', text: tr('Your account is linked to a different TTA username than that CGE account. If the link is wrong, ask an admin to undo it, then connect again.') };
  }
  return null;
}

/** withoutSignInParam is the page's address without the sign-in's outcome, to put back in the address bar. */
export function withoutSignInParam(path: string, search: string): string {
  const params = new URLSearchParams(search);
  params.delete('signin');
  const rest = params.toString();
  return rest === '' ? path : `${path}?${rest}`;
}

const SIGNED_IN = 'ttac.signedIn';

/** rememberSignedIn marks this browser as one that has signed in, or not, so pages ask the api who it is only then; a refusing store, or none, is ignored. */
export function rememberSignedIn(store: Storage | null, on: boolean): void {
  if (store === null) return;
  try {
    if (on) store.setItem(SIGNED_IN, '1');
    else store.removeItem(SIGNED_IN);
  } catch {
    // Private windows and blocked storage refuse; the nav then shows Sign in until the account page is opened.
  }
}

/** seemsSignedIn says whether this browser has signed in and not out since. */
export function seemsSignedIn(store: Storage | null): boolean {
  if (store === null) return false;
  try {
    return store.getItem(SIGNED_IN) === '1';
  } catch {
    return false;
  }
}

/** zoneOptions are the zones a player may choose: Unknown, the zone they hold when the browser does not know it (a region an organiser set), then every zone the browser knows, in order. */
export function zoneOptions(supported: readonly string[], current: string): string[] {
  const known = [...supported].sort();
  return ['Unknown', ...(current === 'Unknown' || known.includes(current) ? [] : [current]), ...known];
}

/** suggestedCountry is the country to offer: the country of the zone chosen, else of the browser's zone; null when none is known. */
export function suggestedCountry(zone: string, browserZone: string): string | null {
  return ZONE_COUNTRIES[zone] ?? ZONE_COUNTRIES[browserZone] ?? null;
}

/** AccountApiError is an answer from the api other than the one asked for. */
export class AccountApiError extends Error {
  constructor(
    readonly status: number,
    message: string,
  ) {
    super(message);
  }
}

/** failureMessage reads an error answer's message, with its request id when the api gave one. */
export async function failureMessage(res: Response): Promise<string> {
  const { error, requestId } = errorFields(await res.json().catch(() => null));
  return (error ?? `request failed (${res.status})`) + (requestId === undefined ? '' : ` (ref ${requestId})`);
}

function url(base: string, path: string): string {
  return base.replace(/\/+$/, '') + path;
}

/** fetchMe returns who is signed in on this browser, or null for nobody. */
export async function fetchMe(base: string, fetchFn: typeof fetch = fetch): Promise<Me | null> {
  const res = await fetchFn(url(base, '/v1/me'), { credentials: 'include' });
  if (res.status === 401) return null;
  if (!res.ok) throw new AccountApiError(res.status, await failureMessage(res));
  return (await res.json()) as Me;
}

// One answer per page for the nav and the account page, as browsers do not all merge identical requests.
const shared = new WeakMap<typeof fetch, Map<string, Promise<Me | null>>>();

/** sharedMe is fetchMe asked once per page for every caller; a failure is asked again. */
export function sharedMe(base: string, fetchFn: typeof fetch = fetch): Promise<Me | null> {
  const byBase = shared.get(fetchFn) ?? new Map<string, Promise<Me | null>>();
  shared.set(fetchFn, byBase);
  let me = byBase.get(base);
  if (me === undefined) {
    me = fetchMe(base, fetchFn);
    byBase.set(base, me);
    me.catch(() => byBase.delete(base));
  }
  return me;
}

/** fetchCountries returns the countries a player may give, as codes. */
export async function fetchCountries(base: string, fetchFn: typeof fetch = fetch): Promise<string[]> {
  const res = await fetchFn(url(base, '/v1/countries'), { credentials: 'omit' });
  if (!res.ok) throw new AccountApiError(res.status, await failureMessage(res));
  return (await res.json()) as string[];
}

/** Done is how a change went: done, or refused with the api's message. */
export type Done = { ok: true } | { ok: false; message: string };

/** Answered is how a change went, with the api's answer when done (null for none). */
export type Answered<T> = { ok: true; answer: T | null } | { ok: false; message: string };

/** change sends a change to the api with the session cookie, answering how it went rather than throwing. */
export async function change(fetchFn: typeof fetch, base: string, method: string, path: string, body?: unknown): Promise<Done> {
  const got = await answered<unknown>(fetchFn, base, method, path, body);
  return got.ok ? { ok: true } : got;
}

/** answered is change, keeping the api's answer. */
export async function answered<T>(fetchFn: typeof fetch, base: string, method: string, path: string, body?: unknown): Promise<Answered<T>> {
  let res: Response;
  try {
    res = await fetchFn(url(base, path), {
      method,
      credentials: 'include',
      ...(body === undefined ? {} : { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }),
    });
  } catch {
    return { ok: false, message: tr('The site could not reach its server. Check your connection and try again.') };
  }
  if (!res.ok) return { ok: false, message: await failureMessage(res) };
  return { ok: true, answer: res.status === 204 ? null : ((await res.json().catch(() => null)) as T | null) };
}

/** changeMyDetails changes the player's own country ('' for none) and zone: their member's once linked, kept with the sign-in until then. */
export function changeMyDetails(base: string, details: { country: string; zone: string }, fetchFn: typeof fetch = fetch): Promise<Done> {
  return change(fetchFn, base, 'PATCH', '/v1/me/details', details);
}

/** DisplayPreferences are the leaderboard display settings stored on a signed-in account. */
export type DisplayPreferences = components['schemas']['MyPreferencesChange'];

/** saveDisplayPreferences saves rating decimals and/or rating delta on the signed-in player's account and refreshes cached account state. */
export async function saveDisplayPreferences(base: string, prefs: DisplayPreferences, fetchFn: typeof fetch = fetch): Promise<Done> {
  const done = await change(fetchFn, base, 'PATCH', '/v1/me/preferences', prefs);
  if (done.ok) shared.get(fetchFn)?.delete(base);
  return done;
}

/** Draft is the account form: the country ('' for none) and the zone. */
export type Draft = { country: string; zone: string };

/** draftChanged says whether saving the form would send anything: the country or the zone changed. */
export function draftChanged(saved: Draft, draft: Draft): boolean {
  return draft.country !== saved.country || draft.zone !== saved.zone;
}

/** SaveOutcome is what a save did: done, or refused and why; OutcomeNotice gives it its word. */
export type SaveOutcome = { kind: 'done' | 'refused'; text: string };

/** saveOutcome says what a save did from the details change, null when nothing was sent. */
export function saveOutcome(details: Done | null): SaveOutcome {
  if (details === null) return { kind: 'refused', text: tr('Nothing to save.') };
  return details.ok ? { kind: 'done', text: tr('Saved your country and time zone.') } : { kind: 'refused', text: details.message };
}

/** addEmail emails a link that adds the address to the signed-in player's account, in place of any it has, in the account's language or else language, the page's. */
export function addEmail(base: string, email: string, language: string, fetchFn: typeof fetch = fetch): Promise<Done> {
  return change(fetchFn, base, 'POST', '/v1/me/logins/email', { email: email.trim(), language });
}

/** removeWayIn removes one of the signed-in player's ways in. */
export function removeWayIn(base: string, provider: Provider, fetchFn: typeof fetch = fetch): Promise<Done> {
  return change(fetchFn, base, 'DELETE', `/v1/me/logins/${provider}`);
}

/** deleteAccount deletes the signed-in player's account and signs this browser out. */
export function deleteAccount(base: string, fetchFn: typeof fetch = fetch): Promise<Done> {
  return change(fetchFn, base, 'DELETE', '/v1/me');
}

/** signOut ends this browser's session. */
export function signOut(base: string, fetchFn: typeof fetch = fetch): Promise<Done> {
  return change(fetchFn, base, 'POST', '/v1/auth/sign-out');
}
