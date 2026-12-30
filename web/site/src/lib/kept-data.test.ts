import { describe, expect, it } from 'vitest';
import { formatTime } from '@ttac/shared/time';
import { fetchMyData, keptGroups, type KeptGroup, type MyData } from './kept-data';

const ZONE = 'Australia/Sydney';
const at = (instant: string) => formatTime(instant, ZONE);
const country = (code: string) => `country ${code}`;

const member: NonNullable<MyData['member']> = {
  name: 'Ann',
  cge_user: 501,
  player: 'Ann',
  discord_name: 'player_one',
  email: 'ann@example.test',
  country: 'NZ',
  zone: 'Pacific/Auckland',
  banned: false,
  ban_reason: '',
  banned_at: null,
  created_at: '2026-10-01T00:00:00Z',
};

const data: MyData = {
  account: { created_at: '2026-10-18T12:00:00Z', country: null, zone: null, linked_how: 'approved', linked_at: '2026-10-18T13:00:00Z', auto_link: true, rating_decimals: 0, rating_delta: 'none' },
  logins: [
    { provider: 'discord', id: '100000000000000001', username: 'player_one', display_name: 'Player One', email: '', created_at: '2026-10-18T12:00:00Z', signed_in_at: '2026-10-20T12:00:00Z', owns_expansion: null },
    { provider: 'email', id: 'ann@example.test', username: 'ann@example.test', display_name: '', email: '', created_at: '2026-10-19T12:00:00Z', signed_in_at: '2026-10-19T12:00:00Z', owns_expansion: null },
    { provider: 'google', id: '100000000000000000002', username: 'Ann', display_name: '', email: 'ann@gmail.example', created_at: '2026-10-19T12:00:00Z', signed_in_at: '2026-10-19T12:00:00Z', owns_expansion: null },
    { provider: 'microsoft', id: 'AAAAAAAAAAAAAAAAAAAAAIkzqFVrSaSaFHy782bbtaQ', username: 'Ann', display_name: '', email: '', created_at: '2026-10-19T12:00:00Z', signed_in_at: '2026-10-19T12:00:00Z', owns_expansion: null },
  ],
  member,
  sign_ups: [{ tournament: 'US Open 2027', name: 'Ann', signed_up_at: '2026-10-18T12:45:00Z' }],
  sessions: [
    { provider: 'discord', created_at: '2026-10-18T12:00:00Z', ends_at: '2026-11-17T12:00:00Z', this_browser: false },
    { provider: 'email', created_at: '2026-10-20T12:00:00Z', ends_at: '2026-11-19T12:00:00Z', this_browser: true },
  ],
  email_links: [
    { address: 'ann@example.test', return_path: '/account/', created_at: '2026-10-21T12:00:00Z', expires_at: '2026-10-21T13:00:00Z', used_at: null, kept_until: '2026-10-23T12:00:00Z' },
  ],
  pulse: null,
  feedback: [{ id: 4, kind: 'problem', message: 'The board is blank', page: '/ratings/', state: 'actioned', note: 'Fixed', sent_at: '2026-10-18T13:00:00Z', resolved_at: '2026-10-19T09:00:00Z' }],
};

const pulse: NonNullable<MyData['pulse']> = {
  modes: ['1v1', '2v2_fixed'],
  fallback_modes: ['3p'],
  partners: ['Ben', 'Cat'],
  stay_queued: true,
  discord_alerts: false,
  push_alerts: false,
  push_devices: ['2026-12-01T09:00:00Z', '2026-12-05T10:30:00Z'],
  queued_for: ['2026-12-16T11:30:00Z'],
  teams: ['Golden Bronze Knights'],
};

/** group finds a group by id, failing the test when it is missing. */
function group(groups: KeptGroup[], id: string): KeptGroup {
  const g = groups.find((x) => x.id === id);
  if (g === undefined) throw new Error(`no group ${id} in ${groups.map((x) => x.id).join(', ')}`);
  return g;
}

/** fact is the value of the fact key in the list listId of group groupId, or undefined when it is not there. */
function fact(groups: KeptGroup[], groupId: string, listId: string, key: string): string | undefined {
  return group(groups, groupId)
    .lists.find((l) => l.id === listId)
    ?.facts.find((f) => f.key === key)?.value;
}

describe('keptGroups', () => {
  it('lists the player record and its challenge dominations first, as the part a player knows best, and leaves them out before a link', () => {
    expect(keptGroups(data, ZONE, country).map((g) => g.id)).toEqual(['member', 'challenges', 'account', 'logins', 'sign-ups', 'sessions', 'links', 'feedback']);
    expect(keptGroups({ ...data, member: null }, ZONE, country).map((g) => g.id)).toEqual(['account', 'logins', 'sign-ups', 'sessions', 'links', 'feedback']);
  });

  it.each([
    { owns: true, want: 'Yes' },
    { owns: false, want: 'No' },
    { owns: null, want: undefined },
  ])('says whether CGE told us the player owns the expansion: $owns', ({ owns, want }) => {
    const groups = keptGroups({ ...data, logins: data.logins.slice(0, 1).map((l) => ({ ...l, provider: 'cge' as const, owns_expansion: owns })) }, ZONE, country);
    expect(fact(groups, 'logins', 'cge', 'owns_expansion')).toBe(want);
  });

  it('gives every group a rule saying when what it lists is removed', () => {
    const groups = keptGroups(data, ZONE, country);
    expect(groups).toHaveLength(8);
    for (const g of groups) {
      const rules = [g.rule, ...g.lists.map((l) => l.rule)].filter((r) => r !== '');
      expect(rules.length, g.id).toBeGreaterThan(0);
    }
  });

  it.each([
    ['discord', '100000000000000001'],
    ['email', 'ann@example.test'],
    ['google', '100000000000000000002'],
    ['microsoft', 'AAAAAAAAAAAAAAAAAAAAAIkzqFVrSaSaFHy782bbtaQ'],
  ])('shows the %s way in by its id, saying what the id is', (provider, id) => {
    const way = group(keptGroups(data, ZONE, country), 'logins').lists.find((l) => l.id === provider);
    const idFact = way?.facts.find((f) => f.key === 'id');
    expect(idFact?.value).toBe(id);
    expect(idFact?.note).not.toBe('');
  });

  it('gives each way in its names, the email it gave, and when it was added and last used', () => {
    const groups = keptGroups(data, ZONE, country);
    expect(fact(groups, 'logins', 'discord', 'display_name')).toBe('Player One');
    expect(fact(groups, 'logins', 'google', 'email')).toBe('ann@gmail.example');
    expect(fact(groups, 'logins', 'discord', 'added')).toBe(at('2026-10-18T12:00:00Z'));
    expect(fact(groups, 'logins', 'discord', 'last_used')).toBe(at('2026-10-20T12:00:00Z'));
  });

  it("leaves out an email way in's name, which is its id again, and names and emails a way in does not have", () => {
    const groups = keptGroups(data, ZONE, country);
    expect(fact(groups, 'logins', 'email', 'name')).toBeUndefined();
    expect(fact(groups, 'logins', 'microsoft', 'email')).toBeUndefined();
    expect(fact(groups, 'logins', 'google', 'display_name')).toBeUndefined();
  });

  it("lists the player record's email as cleared by deleting the account", () => {
    const groups = keptGroups({ ...data, member }, ZONE, country);
    expect(fact(groups, 'member', 'cleared', 'email')).toBe('ann@example.test');
    expect(fact(groups, 'member', 'stays', 'email')).toBeUndefined();
  });

  it.each([
    ['tta_name', 'stays'],
    ['cge_user', 'stays'],
    ['player', 'stays'],
    ['ban', 'stays'],
    ['created', 'stays'],
    ['discord_name', 'cleared'],
    ['country', 'cleared'],
    ['zone', 'cleared'],
  ])('keeps the player record’s %s in the list for what deleting the account does to it (%s)', (key, list) => {
    expect(fact(keptGroups(data, ZONE, country), 'member', list, key)).not.toBeUndefined();
  });

  it.each([
    ['not banned', member, 'None'],
    ['banned', { ...member, banned: true, ban_reason: 'Abusive', banned_at: '2026-10-19T00:00:00Z' }, `Since ${at('2026-10-19T00:00:00Z')}: Abusive`],
  ])('shows a ban when %s', (_name, m, want) => {
    expect(fact(keptGroups({ ...data, member: m }, ZONE, country), 'member', 'stays', 'ban')).toBe(want);
  });

  it('names the country, and leaves out a Discord name, email or country the record does not have', () => {
    expect(fact(keptGroups(data, ZONE, country), 'member', 'cleared', 'country')).toBe('country NZ');
    const bare = keptGroups({ ...data, member: { ...member, discord_name: '', email: '', country: null } }, ZONE, country);
    for (const [list, key] of [['cleared', 'discord_name'], ['stays', 'email'], ['cleared', 'country']]) {
      expect(fact(bare, 'member', list, key), key).toBeUndefined();
    }
  });

  it.each([
    ['linked by an admin', { linked_how: 'approved' as const }, true],
    ['linked by a matching name', { linked_how: 'match' as const }, true],
    ['linked by a CGE account', { linked_how: 'cge' as const }, true],
    ['not linked', { linked_how: null, linked_at: null }, false],
  ])('says how the account was linked: %s', (_name, change, linked) => {
    const value = fact(keptGroups({ ...data, account: { ...data.account, ...change } }, ZONE, country), 'account', 'account', 'linked');
    expect(value?.includes(at('2026-10-18T13:00:00Z'))).toBe(linked);
  });

  it.each([
    ['approved', 'By an admin'],
    ['match', 'By your matching Discord name or email'],
    ['cge', 'By your CGE account'],
  ] as const)('names the link made by %s', (linked_how, want) => {
    expect(fact(keptGroups({ ...data, account: { ...data.account, linked_how } }, ZONE, country), 'account', 'account', 'linked')).toContain(want);
  });

  it.each([
    ['before a link, the ones given', { linked_how: null, linked_at: null, country: 'NZ', zone: 'Pacific/Auckland' }, 'country NZ', 'Pacific/Auckland'],
    ['before a link, none given', { linked_how: null, linked_at: null }, 'None given', 'None given'],
    ['once linked, none: they moved to the record', {}, undefined, undefined],
  ])("shows the account's own country and zone %s", (_name, change, wantCountry, wantZone) => {
    const groups = keptGroups({ ...data, account: { ...data.account, ...change } }, ZONE, country);
    expect(fact(groups, 'account', 'account', 'country')).toBe(wantCountry);
    expect(fact(groups, 'account', 'account', 'zone')).toBe(wantZone);
  });

  it("gives each session its way in, when it started and when it is removed, marking this browser's", () => {
    const sessions = group(keptGroups(data, ZONE, country), 'sessions').lists;
    expect(sessions.map((s) => s.thisBrowser)).toEqual([false, true]);
    expect(sessions[1].facts.find((f) => f.key === 'removed')?.value).toBe(at('2026-11-19T12:00:00Z'));
    expect(sessions[1].facts.find((f) => f.key === 'started')?.value).toBe(at('2026-10-20T12:00:00Z'));
  });

  it('gives each sign-up waiting for a link its tournament, the username given and when', () => {
    const s = group(keptGroups(data, ZONE, country), 'sign-ups').lists[0];
    expect(s.title).toBe('US Open 2027');
    expect(s.facts.find((f) => f.key === 'name')?.value).toBe('Ann');
    expect(s.facts.find((f) => f.key === 'signed_up')?.value).toBe(at('2026-10-18T12:45:00Z'));
  });

  it('gives each emailed link where it went, where it returns, when it was sent and used, and when it is removed', () => {
    const link = group(keptGroups(data, ZONE, country), 'links').lists[0];
    expect(link.title).toBe('ann@example.test');
    expect(link.facts.find((f) => f.key === 'return_path')?.value).toBe('/account/');
    expect(link.facts.find((f) => f.key === 'used')?.value).toBe('Not used');
    expect(link.facts.find((f) => f.key === 'removed')?.value).toBe(at('2026-10-23T12:00:00Z'));
  });

  it('gives each feedback sent its kind, what was written, the page, when, and how it stands', () => {
    const f = group(keptGroups(data, ZONE, country), 'feedback').lists[0];
    expect(f.title).toBe('A problem');
    expect(f.facts.map((x) => [x.key, x.value])).toEqual([
      ['message', 'The board is blank'],
      ['page', '/ratings/'],
      ['sent', at('2026-10-18T13:00:00Z')],
      ['state', 'Actioned'],
      ['note', 'Fixed'],
      ['ruled', at('2026-10-19T09:00:00Z')],
    ]);
  });

  it('leaves out when open feedback was ruled on, and a note never written', () => {
    const open = { ...data, feedback: [{ ...data.feedback[0], kind: 'feedback' as const, state: 'open' as const, note: '', resolved_at: null }] };
    const f = group(keptGroups(open, ZONE, country), 'feedback').lists[0];
    expect([f.title, f.facts.map((x) => x.key), f.facts.find((x) => x.key === 'state')?.value]).toEqual(['Feedback', ['message', 'page', 'sent', 'state'], 'Open']);
  });

  it.each([
    ['sign-ups', { sign_ups: [] }],
    ['links', { email_links: [] }],
    ['feedback', { feedback: [] }],
  ])('says so when there are no %s', (id, change) => {
    const g = group(keptGroups({ ...data, ...change }, ZONE, country), id);
    expect(g.lists).toEqual([]);
    expect(g.empty).not.toBe('');
  });
});

/** recorded is a fetch that answers status with body, keeping each call. */
function recorded(status: number, body: unknown) {
  const calls: { url: string; init: RequestInit | undefined }[] = [];
  const fetchFn = (async (url: string, init?: RequestInit) => {
    calls.push({ url, init });
    return new Response(JSON.stringify(body), { status });
  }) as typeof fetch;
  return { calls, fetchFn };
}

describe('fetchMyData', () => {
  it('asks with credentials and returns what is kept', async () => {
    const { calls, fetchFn } = recorded(200, data);
    expect(await fetchMyData('https://api.example/', fetchFn)).toEqual(data);
    expect(calls[0]).toEqual({ url: 'https://api.example/v1/me/data', init: { credentials: 'include' } });
  });

  it('returns null when nobody is signed in', async () => {
    expect(await fetchMyData('https://api.example', recorded(401, { error: 'not signed in' }).fetchFn)).toBeNull();
  });

  it('fails on any other answer', async () => {
    await expect(fetchMyData('https://api.example', recorded(500, { error: 'boom', request_id: 'r1' }).fetchFn)).rejects.toThrow('boom (ref r1)');
  });
});

describe('keptGroups for TTA Pulse', () => {
  it.each([
    ['an account whose member has no player', null],
    ['a player Pulse holds nothing of', { ...pulse, modes: [], fallback_modes: [], partners: [], stay_queued: false, push_devices: [], queued_for: [], teams: [] }],
  ])('has no Pulse group for %s', (_, held) => {
    expect(keptGroups({ ...data, pulse: held }, ZONE, country).map((g) => g.id)).not.toContain('pulse');
  });

  it.each([
    ['removed', 'modes', '1v1 Duel, 2v2 (Fixed Partner)'],
    ['removed', 'fallback_modes', '3-Player'],
    ['removed', 'partners', 'Ben, Cat'],
    ['removed', 'stay_queued', 'Yes'],
    ['removed', 'push_devices', `${at('2026-12-01T09:00:00Z')}; ${at('2026-12-05T10:30:00Z')}`],
    ['removed', 'queued_for', at('2026-12-16T11:30:00Z')],
    ['stays', 'teams', 'Golden Bronze Knights'],
  ])('lists under %s the %s Pulse holds', (listId, key, want) => {
    expect(fact(keptGroups({ ...data, pulse }, ZONE, country), 'pulse', listId, key)).toBe(want);
  });

  it('leaves out a choice that is off', () => {
    expect(fact(keptGroups({ ...data, pulse }, ZONE, country), 'pulse', 'removed', 'discord_alerts')).toBeUndefined();
  });
});
