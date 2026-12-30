import { describe, expect, it } from 'vitest';
import {
  accountHref,
  accountTab,
  signInReturn,
  draftChanged,
  accountState,
  backLabel,
  backPath,
  banNotice,
  cgeAccount,
  changeMyDetails,
  addWayInHref,
  addEmail,
  deleteAccount,
  deleteQuestion,
  removeWayIn,
  signedInAs,
  waysIn,
  fetchCountries,
  fetchMe,
  isFirstSignIn,
  sharedMe,
  myPlayer, navLabel,
  needsContact,
  showsAdminLink,
  rememberSignedIn,
  removeQuestion,
  saveDisplayPreferences,
  saveOutcome,
  seemsSignedIn,
  signInHref,
  signInNotice,
  signOut,
  suggestedCountry,
  withoutSignInParam,
  zoneOptions,
  type Me,
  adminHref,
  accountMenu,
} from './account';

const discord = { provider: 'discord' as const, username: 'player_one', display_name: '', email: '', owns_expansion: null };
const email = { provider: 'email' as const, username: 'player@example.test', display_name: '', email: 'player@example.test', owns_expansion: null };
const base: Me = { provider: 'discord', username: 'player_one', display_name: '', logins: [discord], member: null, admin_role: null, country: null, zone: 'Unknown', cge_ready: true, rating_decimals: 0, rating_delta: 'none' };
const byEmail: Me = { ...base, provider: 'email', username: 'player@example.test', logins: [email] };
const microsoft = { provider: 'microsoft' as const, username: 'Player One', display_name: '', email: 'player@example.test', owns_expansion: null };
const unnamed = { ...microsoft, username: 'Microsoft account', email: '' };
const byMicrosoft: Me = { ...base, provider: 'microsoft', username: 'Player One', logins: [microsoft] };
const google = { provider: 'google' as const, username: 'Player One', display_name: '', email: 'player@example.test', owns_expansion: null };
const byGoogle: Me = { ...base, provider: 'google', username: 'Player One', logins: [google] };
const cge = { provider: 'cge' as const, username: 'Player_One', display_name: '', email: '', owns_expansion: null };
const byCGE: Me = { ...base, provider: 'cge', username: 'Player_One', logins: [cge] };
const ann = { name: 'ann', player: 'Ann', banned: false, ban_reason: '' };

describe('myPlayer', () => {
  it.each([
    ['nobody signed in', null, null],
    ['an account linked to no member', base, null],
    ['a member with no rated games', { ...base, member: { ...ann, player: '' } }, null],
    ['a member with rated games: the name on the ratings pages', { ...base, member: ann }, 'Ann'],
  ])('of %s', (_, me, want) => {
    expect(myPlayer(me)).toBe(want);
  });
});

describe('accountTab', () => {
  it.each([
    ['nothing named: the stats', '', '', 'stats'],
    ['a tab named in the hash', '#data', '', 'data'],
    ['the news named in the hash', '#news', '', 'news'],
    ['the notification settings named in the hash', '#notifications', '', 'notifications'],
    ['the Pulse options named in the hash', '#pulse', '', 'pulse'],
    ['the hash wins over a sign-in result', '#notifications', '?signin=added', 'notifications'],
    ['an unknown hash: the stats', '#pairings', '', 'stats'],
    ['signed in again: the stats', '', '?signin=ok', 'stats'],
    ['a first sign-in: details to fill in', '', '?signin=first', 'sign-in'],
    ['a way in just added', '', '?signin=added&way=google', 'sign-in'],
    ['a way in refused', '', '?signin=taken', 'sign-in'],
    ['an account just deleted is signed out: no tab', '', '?signin=deleted', 'stats'],
  ])('%s', (_name, hash, search, want) => {
    expect(accountTab(hash, new URLSearchParams(search))).toBe(want);
  });
});

describe('accountState', () => {
  it.each([
    ['nobody signed in', null, { kind: 'signed-out' }],
    ['a sign-in not linked', base, { kind: 'unlinked' }],
    ['a member who has played', { ...base, member: ann }, { kind: 'linked', member: ann, playerHref: '/ratings/player/?name=Ann' }],
    ['a member who has not played', { ...base, member: { ...ann, player: '' } }, { kind: 'linked', member: { ...ann, player: '' }, playerHref: null }],
  ])('%s', (_name, me, want) => {
    expect(accountState(me)).toEqual(want);
  });
});

describe('showsAdminLink', () => {
  it.each([
    ['nobody signed in', null, false],
    ['a player', base, false],
    ['an organiser', { ...base, admin_role: 'organiser' as const }, true],
    ['an admin', { ...base, admin_role: 'admin' as const }, true],
  ])('%s', (_name, me, want) => {
    expect(showsAdminLink(me)).toBe(want);
  });
});

describe('accountMenu', () => {
  const tabs = ['Your stats', 'News', 'Notifications', 'TTA Pulse', 'Sign-in & details', 'Your data', 'Help & feedback'];
  it.each([
    ['nobody signed in: no menu, the Sign in link', null, null],
    ['a sign-in not linked: the account tabs', base, tabs],
    ['a member who has played: their player page first', { ...base, member: ann }, ['Your player page', ...tabs]],
    ['a member who has not played: no player page', { ...base, member: { ...ann, player: '' } }, tabs],
    ['an organiser: admin last', { ...base, admin_role: 'organiser' as const }, [...tabs, 'Admin']],
    ['an admin: admin last', { ...base, admin_role: 'admin' as const }, [...tabs, 'Admin']],
  ])('%s', (_name, me, want) => {
    expect(accountMenu(me, '/account/', 'https://admin.example.test')?.map((i) => i.label) ?? null).toEqual(want);
  });

  it('marks each item with the icon of what it is, every tab of settings with the gear', () => {
    const items = accountMenu({ ...base, member: ann, admin_role: 'admin' }, '/account/', 'https://admin.example.test') ?? [];
    expect(items.map((i) => i.icon)).toEqual(['player', 'stats', 'news', 'settings', 'settings', 'settings', 'data', 'help', 'admin']);
  });

  it('leads to each tab of the account page, keeping the way back, and to admin', () => {
    const items = accountMenu({ ...base, member: ann, admin_role: 'admin' }, '/account/?back=%2Fratings%2F', 'https://admin.example.test') ?? [];
    expect(items.map((i) => i.href)).toEqual([
      '/ratings/player/?name=Ann',
      '/account/?back=%2Fratings%2F#stats',
      '/account/?back=%2Fratings%2F#news',
      '/account/?back=%2Fratings%2F#notifications',
      '/account/?back=%2Fratings%2F#pulse',
      '/account/?back=%2Fratings%2F#sign-in',
      '/account/?back=%2Fratings%2F#data',
      '/account/?back=%2Fratings%2F#help',
      'https://admin.example.test',
    ]);
  });
});

describe('navLabel', () => {
  it.each([
    ['nobody signed in', null, 'Sign in'],
    ['a linked member, by their TTA username', { ...base, display_name: 'Player One', member: ann }, 'ann'],
    ['an unlinked sign-in with a display name', { ...base, display_name: 'Player One' }, 'Player One'],
    ['an unlinked sign-in without one', base, 'player_one'],
    ['an unlinked email sign-in, never by its address', byEmail, 'Your account'],
    ['an email sign-in to an account with Discord, by the Discord name', { ...byEmail, logins: [{ ...discord, display_name: 'Player One' }, email] }, 'Player One'],
    ['a Microsoft sign-in, by its name', byMicrosoft, 'Player One'],
    ['a Microsoft sign-in with no name', { ...byMicrosoft, username: 'Microsoft account', logins: [unnamed] }, 'Your account'],
    ['an email sign-in to an account with Microsoft, by its name', { ...byEmail, logins: [email, microsoft] }, 'Player One'],
    ['a Google sign-in, by its name', byGoogle, 'Player One'],
    ['a Google sign-in with no name', { ...byGoogle, username: 'Google account', logins: [{ ...google, username: 'Google account' }] }, 'Your account'],
    ['an email sign-in to an account with Google, by its name', { ...byEmail, logins: [email, google] }, 'Player One'],
  ])('%s', (_name, me, want) => {
    expect(navLabel(me)).toBe(want);
  });
});

describe('signedInAs', () => {
  it.each([
    ['by Discord, with a display name', { ...base, display_name: 'Player One' }, { heading: 'Signed in with Discord as Player One', detail: 'Discord username: player_one' }],
    ['by Discord, without one', base, { heading: 'Signed in with Discord as player_one', detail: '' }],
    ['by email', byEmail, { heading: 'Signed in by email as player@example.test', detail: '' }],
    ['by Microsoft', byMicrosoft, { heading: 'Signed in with Microsoft as Player One', detail: '' }],
    ['by Google', byGoogle, { heading: 'Signed in with Google as Player One', detail: '' }],
    ['by a CGE account', byCGE, { heading: 'Signed in with your CGE account as Player_One', detail: '' }],
  ])('%s', (_name, me, want) => {
    expect(signedInAs(me)).toEqual(want);
  });
});

describe('waysIn', () => {
  it.each([
    ['Discord alone: email may be added, nothing removed', base, ['Discord: player_one'], [false], { discord: false, email: true, microsoft: true, google: true }],
    [
      'both, each removable',
      { ...base, logins: [{ ...discord, display_name: 'Player One' }, email] },
      ['Discord: player_one (Player One)', 'Email: player@example.test'],
      [true, true],
      { discord: false, email: false, microsoft: true, google: true },
    ],
    ['Discord and a CGE account, each removable', { ...base, logins: [discord, cge] }, ['Discord: player_one', 'CGE: Player_One'], [true, true], { discord: false, email: true, microsoft: true, google: true }],
    ['a CGE account alone: the others may be added', byCGE, ['CGE: Player_One'], [false], { discord: true, email: true, microsoft: true, google: true }],
    ['email alone: Discord may be added', byEmail, ['Email: player@example.test'], [false], { discord: true, email: false, microsoft: true, google: true }],
    ['Microsoft, with the email it gave', byMicrosoft, ['Microsoft: Player One (player@example.test)'], [false], { discord: true, email: true, microsoft: false, google: true }],
    ['Microsoft, with no name or email', { ...byMicrosoft, logins: [unnamed] }, ['Microsoft: Microsoft account'], [false], { discord: true, email: true, microsoft: false, google: true }],
    ['Google, with the email it gave', byGoogle, ['Google: Player One (player@example.test)'], [false], { discord: true, email: true, microsoft: true, google: false }],
    [
      'Google, with no name or email',
      { ...byGoogle, logins: [{ ...google, username: 'Google account', email: '' }] },
      ['Google: Google account'],
      [false],
      { discord: true, email: true, microsoft: true, google: false },
    ],
  ])('%s', (_name, me, labels, removable, canAdd) => {
    const got = waysIn(me);
    expect(got.ways.map((w) => w.label)).toEqual(labels);
    expect(got.ways.map((w) => w.removable)).toEqual(removable);
    expect(got.ways.map((w) => w.changeable)).toEqual(got.ways.map((w) => w.provider === 'email'));
    expect(got.canAdd).toEqual(canAdd);
  });
});

describe("waysIn's expansion", () => {
  it.each([
    { said: true, want: 'owned' },
    { said: false, want: 'missing' },
    { said: null, want: 'unknown' },
  ])('is $want for a CGE account when CGE says $said, and null for another way in', ({ said, want }) => {
    expect(waysIn({ ...base, logins: [{ ...cge, owns_expansion: said }, discord] }).ways.map((w) => w.expansion)).toEqual([want, null]);
  });
});

describe('cgeAccount', () => {
  it.each([
    ['CGE is set up and none is connected: connect one', base, { kind: 'connect', href: 'https://api.example/v1/auth/cge?add=true' }],
    ['CGE is not set up here: nothing to offer', { ...base, cge_ready: false }, { kind: 'off' }],
    ['one is connected: its login', { ...base, logins: [discord, cge] }, { kind: 'connected', login: 'Player_One' }],
    ['one is connected where CGE is no longer set up: still shown', { ...base, cge_ready: false, logins: [discord, cge] }, { kind: 'connected', login: 'Player_One' }],
  ])('%s', (_name, me, want) => {
    expect(cgeAccount('https://api.example/', me)).toEqual(want);
  });
});

describe('removeQuestion', () => {
  it.each([
    ['a Discord account', 'discord' as const, 'Discord: player_one', false],
    ['a CGE account, which CGE goes on trusting us with until removed there', 'cge' as const, 'CGE: Player_One', true],
  ])('%s', (_name, provider, label, namesCGEProfile) => {
    const q = removeQuestion(provider, label);
    expect(q.heading).toBe(`Remove ${label}?`);
    expect((q.text ?? '').includes('Connected applications')).toBe(namesCGEProfile);
  });
});

describe('addWayInHref', () => {
  it.each([
    ['discord' as const, 'https://api.example/v1/auth/discord?add=true'],
    ['microsoft' as const, 'https://api.example/v1/auth/microsoft?add=true'],
    ['google' as const, 'https://api.example/v1/auth/google?add=true'],
  ])('opens the api to add %s, coming back to the account page', (provider, want) => {
    expect(addWayInHref('https://api.example/', provider)).toBe(want);
  });
});

describe('signInHref', () => {
  it.each([
    ['discord' as const, 'https://api.example/v1/auth/discord?return=%2Fblitz%2F'],
    ['microsoft' as const, 'https://api.example/v1/auth/microsoft?return=%2Fblitz%2F'],
    ['google' as const, 'https://api.example/v1/auth/google?return=%2Fblitz%2F'],
    ['cge' as const, 'https://api.example/v1/auth/cge?return=%2Fblitz%2F'],
  ])('opens the api, which sends the browser to %s and back to the page', (provider, want) => {
    expect(signInHref('https://api.example/', provider, '/blitz/')).toBe(want);
  });
});

describe('needsContact', () => {
  it.each([
    ['Discord', base, false],
    ['an email way in', byEmail, false],
    ['Microsoft with an email', byMicrosoft, false],
    ['Microsoft with none', { ...byMicrosoft, logins: [unnamed] }, true],
    ['Google with an email', byGoogle, false],
    ['Google with none', { ...byGoogle, logins: [{ ...google, email: '' }] }, true],
  ])('%s', (_name, me, want) => {
    expect(needsContact(me)).toBe(want);
  });
});

describe('signInNotice', () => {
  it.each([
    ['a sign-in that finished', '?signin=ok', null],
    ['nothing to say', '', null],
    ['one that did not', '?signin=failed', 'refused'],
    ['too many sign-ins this minute', '?signin=busy', 'refused'],
    ['too many while connecting a CGE account', '?signin=busy&way=cge', 'refused'],
    ['an account just deleted', '?signin=deleted', 'done'],
    ['Discord added', '?signin=added', 'done'],
    ['an email added', '?signin=email-added', 'done'],
    ['a Discord account with an account of its own', '?signin=taken', 'refused'],
    ['an account with another Discord', '?signin=has-kind', 'refused'],
    ['a CGE account connected', '?signin=added&way=cge', 'done'],
    ['a CGE account that signs in to another account', '?signin=taken&way=cge', 'refused'],
    ['an account with another CGE account', '?signin=has-kind&way=cge', 'refused'],
    ["a CGE account whose TTA username is another account's", '?signin=name-linked&way=cge', 'refused'],
    ['a CGE account for an account linked to another TTA username', '?signin=other-member&way=cge', 'refused'],
    ['anything else', '?signin=other', null],
  ])('%s', (_name, search, want) => {
    expect(signInNotice(new URLSearchParams(search))?.kind ?? null).toBe(want);
  });
  it.each([
    ['added', 'discord', 'Discord'],
    ['added', 'microsoft', 'Microsoft'],
    ['taken', 'microsoft', 'Microsoft'],
    ['has-kind', 'microsoft', 'Microsoft'],
    ['added', 'google', 'Google'],
    ['taken', 'google', 'Google'],
    ['has-kind', 'google', 'Google'],
    ['added', 'cge', 'CGE'],
    ['taken', 'cge', 'CGE'],
    ['has-kind', 'cge', 'CGE'],
    ['name-linked', 'cge', 'CGE'],
    ['other-member', 'cge', 'CGE'],
  ])('%s names the way in, %s', (outcome, way, name) => {
    expect(signInNotice(new URLSearchParams({ signin: outcome, way }))?.text).toContain(name);
  });
});

describe('withoutSignInParam', () => {
  it.each([
    ['the only parameter', '/account/', '?signin=ok', '/account/'],
    ['among others', '/blitz/', '?t=us_open&signin=ok&e=2026', '/blitz/?t=us_open&e=2026'],
  ])('drops it as %s', (_name, path, search, want) => {
    expect(withoutSignInParam(path, search)).toBe(want);
  });
});

/** memoryStore is a Storage that keeps values in a map; refusing makes every call throw, as a blocked store does. */
function memoryStore(refusing = false): Storage {
  const m = new Map<string, string>();
  const no = () => {
    throw new Error('blocked');
  };
  return {
    get length() {
      return m.size;
    },
    clear: () => m.clear(),
    key: (i) => [...m.keys()][i] ?? null,
    getItem: (k) => (refusing ? no() : (m.get(k) ?? null)),
    setItem: (k, v) => (refusing ? no() : void m.set(k, v)),
    removeItem: (k) => (refusing ? no() : void m.delete(k)),
  };
}

describe('the signed-in mark', () => {
  it('is kept after a sign-in and dropped after signing out', () => {
    const store = memoryStore();
    expect(seemsSignedIn(store)).toBe(false);
    rememberSignedIn(store, true);
    expect(seemsSignedIn(store)).toBe(true);
    rememberSignedIn(store, false);
    expect(seemsSignedIn(store)).toBe(false);
  });

  it('is never there without a store', () => {
    rememberSignedIn(null, true);
    expect(seemsSignedIn(null)).toBe(false);
  });

  it('is never there in a store that refuses', () => {
    const store = memoryStore(true);
    rememberSignedIn(store, true);
    expect(seemsSignedIn(store)).toBe(false);
  });
});

describe('zoneOptions', () => {
  it.each([
    ['a zone the browser knows', 'Europe/Berlin', ['Unknown', 'Europe/Berlin', 'Pacific/Auckland']],
    ['Unknown', 'Unknown', ['Unknown', 'Europe/Berlin', 'Pacific/Auckland']],
    ['a region an organiser set', 'US East', ['Unknown', 'US East', 'Europe/Berlin', 'Pacific/Auckland']],
  ])('offers Unknown, the zone held when the browser does not know it, then every zone it knows: %s', (_name, current, want) => {
    expect(zoneOptions(['Pacific/Auckland', 'Europe/Berlin'], current)).toEqual(want);
  });
});

/** recorded is a fetch that answers with status and body, keeping each request it was given. */
function recorded(status: number, body: unknown) {
  const calls: { url: string; init: RequestInit | undefined }[] = [];
  const fetchFn = (async (url: string, init?: RequestInit) => {
    calls.push({ url, init });
    return new Response(status === 204 ? null : JSON.stringify(body), { status });
  }) as typeof fetch;
  return { calls, fetchFn };
}

describe('fetchMe', () => {
  it('asks with credentials and returns who is signed in', async () => {
    const { calls, fetchFn } = recorded(200, base);
    expect(await fetchMe('https://api.example', fetchFn)).toEqual(base);
    expect(calls[0]).toEqual({ url: 'https://api.example/v1/me', init: { credentials: 'include' } });
  });

  it('returns null when nobody is signed in', async () => {
    expect(await fetchMe('https://api.example', recorded(401, { error: 'not signed in' }).fetchFn)).toBeNull();
  });

  it('fails on any other answer', async () => {
    await expect(fetchMe('https://api.example', recorded(500, { error: 'boom', request_id: 'r1' }).fetchFn)).rejects.toThrow('boom (ref r1)');
  });
});

describe('sharedMe', () => {
  it('asks the api once for every part of the page', async () => {
    const { calls, fetchFn } = recorded(200, base);
    await Promise.all([sharedMe('https://api.example', fetchFn), sharedMe('https://api.example', fetchFn)]);
    expect(calls).toHaveLength(1);
  });

  it('asks again after a failure', async () => {
    const { calls, fetchFn } = recorded(500, { error: 'boom' });
    await expect(sharedMe('https://api.example', fetchFn)).rejects.toThrow('boom');
    await expect(sharedMe('https://api.example', fetchFn)).rejects.toThrow('boom');
    expect(calls).toHaveLength(2);
  });
});

describe('fetchCountries', () => {
  it('reads the codes without credentials', async () => {
    const { calls, fetchFn } = recorded(200, ['DE', 'NZ']);
    expect(await fetchCountries('https://api.example', fetchFn)).toEqual(['DE', 'NZ']);
    expect(calls[0]).toEqual({ url: 'https://api.example/v1/countries', init: { credentials: 'omit' } });
  });
});

describe('the changes a player makes', () => {
  it.each([
    ['changing their details', (f: typeof fetch) => changeMyDetails('https://api.example', { country: 'DE', zone: 'Europe/Berlin' }, f), 'PATCH', '/v1/me/details', { country: 'DE', zone: 'Europe/Berlin' }],
    ['saving display preferences', (f: typeof fetch) => saveDisplayPreferences('https://api.example', { rating_decimals: 1, rating_delta: 'month' }, f), 'PATCH', '/v1/me/preferences', { rating_decimals: 1, rating_delta: 'month' }],
    ['signing out', (f: typeof fetch) => signOut('https://api.example', f), 'POST', '/v1/auth/sign-out', undefined],
    ['deleting their account', (f: typeof fetch) => deleteAccount('https://api.example', f), 'DELETE', '/v1/me', undefined],
    ['adding an email', (f: typeof fetch) => addEmail('https://api.example', ' Player@example.test ', f), 'POST', '/v1/me/logins/email', { email: 'Player@example.test' }],
    ['removing a way in', (f: typeof fetch) => removeWayIn('https://api.example', 'discord', f), 'DELETE', '/v1/me/logins/discord', undefined],
  ])('%s sends credentials and JSON', async (_name, call, method, path, body) => {
    const { calls, fetchFn } = recorded(204, null);
    expect(await call(fetchFn)).toEqual({ ok: true });
    expect(calls[0].url).toBe('https://api.example' + path);
    expect(calls[0].init?.method).toBe(method);
    expect(calls[0].init?.credentials).toBe('include');
    expect(calls[0].init?.body === undefined ? undefined : JSON.parse(String(calls[0].init.body))).toEqual(body);
  });

  it("returns the api's refusal", async () => {
    expect(await changeMyDetails('https://api.example', { country: 'XX', zone: 'UTC' }, recorded(400, { error: 'not a country' }).fetchFn)).toEqual({
      ok: false,
      message: 'not a country',
    });
  });

  it('says so when the api cannot be reached, rather than throwing', async () => {
    const unreachable = (() => Promise.reject(new TypeError('Failed to fetch'))) as typeof fetch;
    expect(await changeMyDetails('https://api.example', { country: '', zone: 'UTC' }, unreachable)).toEqual({
      ok: false,
      message: 'The site could not reach its server. Check your connection and try again.',
    });
  });
});

describe('banNotice', () => {
  const linked = (member: typeof ann) => accountState({ ...base, member });
  it.each([
    ['a sign-in not linked', accountState(base), null],
    ['a member not banned', linked(ann), null],
    ['a banned member, with the reason', linked({ ...ann, banned: true, ban_reason: 'Left games unfinished' }), 'Left games unfinished'],
    ['a banned member, no reason given', linked({ ...ann, banned: true }), ''],
  ])('%s', (_name, state, wantReason) => {
    const got = banNotice(state);
    expect(got === null ? null : got.reason).toBe(wantReason);
  });
});

describe('deleteQuestion', () => {
  it.each([
    ['a linked member, naming whose details are cleared', accountState({ ...base, member: ann }), 'ann'],
    ['a sign-in not linked', accountState(base), null],
  ])('asks before an action that cannot be undone: %s', (_name, state, names) => {
    const q = deleteQuestion(state);
    expect(q.final).toBe(true);
    expect(names === null || (q.text ?? '').includes(names)).toBe(true);
  });
});

describe('suggestedCountry', () => {
  it.each([
    ["the chosen zone's country", 'Europe/Berlin', 'UTC', 'DE'],
    ["the browser's zone when the chosen one has no country", 'Unknown', 'Asia/Calcutta', 'IN'],
    ['nothing when neither zone has one', 'US East', 'UTC', null],
  ])('%s', (_name, zone, browserZone, want) => {
    expect(suggestedCountry(zone, browserZone)).toBe(want);
  });
});

describe('backPath', () => {
  it.each([
    ['a page', '/blitz/', '/blitz/'],
    ['a page with a query', '/ratings/player/?name=a+b', '/ratings/player/?name=a+b'],
    ['nothing', null, null],
    ['another site', 'https://evil.example/', null],
    ['another site, scheme-relative', '//evil.example/', null],
    ['a backslash', '/\\evil.example', null],
    ['a fragment', '/ratings/#top', null],
    ['the account page itself', '/account/', null],
    ['the account page with a query', '/account/?x=1', null],
    ['the account page in another language', '/fr/account/?x=1', null],
    ['a page in another language', '/fr/blitz/', '/fr/blitz/'],
    ['something too long', '/' + 'a'.repeat(300), null],
  ])('%s', (_name, value, want) => {
    expect(backPath(value)).toBe(want);
  });
});

describe('accountHref', () => {
  it.each([
    ['from a page', '/blitz/', '?t=us_open&e=2026', '/account/?back=%2Fblitz%2F%3Ft%3Dus_open%26e%3D2026'],
    ['from the account page', '/account/', '?back=%2Fblitz%2F', '/account/'],
    ['dropping how a sign-in ended', '/ratings/', '?signin=ok', '/account/?back=%2Fratings%2F'],
  ])('%s', (_name, path, search, want) => {
    expect(accountHref(path, search)).toBe(want);
  });

  it.each([
    ['from a page', '/blitz/', '', '/account/?back=%2Fblitz%2F&resume=1'],
    ['from the account page', '/account/', '', '/account/'],
  ])('a link that signs in to carry on: %s', (_name, path, search, want) => {
    expect(accountHref(path, search, true)).toBe(want);
  });
});

describe('signInReturn', () => {
  it.each([
    ["the nav's sign-in, from a page: the account page, keeping the way back", '?back=%2Fblitz%2F', '/account/?back=%2Fblitz%2F'],
    ["the nav's sign-in on the account page: the account page", '', '/account/'],
    ["a page's sign-in link: back to that page", '?back=%2Fblitz%2F&resume=1', '/blitz/'],
    ["a page's link with no way back: the account page", '?resume=1', '/account/'],
    ['a way back off the site: the account page', '?back=%2F%2Fevil.test&resume=1', '/account/'],
  ])('%s', (_name, search, want) => {
    expect(signInReturn(new URLSearchParams(search))).toBe(want);
  });
});

describe('isFirstSignIn', () => {
  it.each([
    ['a first sign-in', '?signin=first&back=%2Fblitz%2F', true],
    ['a later one', '?signin=ok', false],
    ['none', '', false],
  ])('%s', (_name, search, want) => {
    expect(isFirstSignIn(new URLSearchParams(search))).toBe(want);
  });
});

describe('backLabel', () => {
  it.each([
    ['nothing changed', false, false, 'Back'],
    ['changes not saved', true, false, 'Back without saving'],
    ['saved', false, true, 'Back to where you were'],
  ])('%s', (_name, changed, saved, want) => {
    expect(backLabel(changed, saved)).toBe(want);
  });
});

describe('draftChanged', () => {
  const saved = { country: 'NZ', zone: 'Pacific/Auckland' };
  it.each([
    ['nothing changed', saved, false],
    ['the country', { ...saved, country: '' }, true],
    ['the zone', { ...saved, zone: 'UTC' }, true],
  ])('%s', (_name, draft, want) => {
    expect(draftChanged(saved, draft)).toBe(want);
  });
});

describe('saveOutcome', () => {
  const ok = { ok: true } as const;
  const no = { ok: false, message: 'Not signed in.' } as const;
  it.each([
    ['the details saved', ok, { kind: 'done', text: 'Saved your country and time zone.' }],
    ['the details refused', no, { kind: 'refused', text: 'Not signed in.' }],
    ['nothing sent', null, { kind: 'refused', text: 'Nothing to save.' }],
  ] as const)('%s', (_name, details, want) => {
    expect(saveOutcome(details)).toEqual(want);
  });
});

describe('adminHref', () => {
  it.each([
    ['a challenge page, to its tab', '/challenges/epic1_exp/', 'https://admin.example/#challenges'],
    ['the highscores, to its tab', '/challenges/', 'https://admin.example/#challenges'],
    ["any other page, to admin's home", '/ratings/', 'https://admin.example'],
  ])('leads from %s', (_name, path, want) => {
    expect(adminHref('https://admin.example/', path)).toBe(want);
  });
});
