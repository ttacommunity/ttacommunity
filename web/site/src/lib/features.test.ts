import { afterEach, describe, expect, it, vi } from 'vitest';
import type { Me } from './account';
import { fetchFor, shownFeatures } from './features';

const me = (features: string[]): Me => ({ provider: 'discord', username: 'player_one', display_name: '', logins: [], member: null, admin_role: null, features, country: null, zone: 'Unknown', cge_ready: true, rating_decimals: 0, rating_delta: 'none', language: null });

describe('shownFeatures', () => {
  it.each([
    ['a visitor: the open ones', ['board'], null, [['board', 'everyone']]],
    ['an admin: theirs too', ['board'], me(['atlas']), [['board', 'everyone'], ['atlas', 'admins']]],
    // The open list is up to a minute old, and who is signed in is not.
    ['one just closed to everyone else', ['board'], me(['board']), [['board', 'admins']]],
    ['none', [], me([]), []],
  ] as const)('shows %s', (_name, open, who, want) => {
    expect([...shownFeatures(open, who)]).toEqual(want);
  });
});

describe('fetchFor', () => {
  afterEach(() => vi.unstubAllGlobals());

  it.each([
    ['everyone', 'omit'],
    ['admins', 'include'],
  ] as const)('asks for a feature shown to %s with credentials: %s', async (audience, want) => {
    const sent: (RequestInit | undefined)[] = [];
    vi.stubGlobal('fetch', (_: unknown, init?: RequestInit) => (sent.push(init), Promise.resolve(new Response('{}'))));
    await fetchFor(audience)('https://api.example/v1/x', { credentials: 'omit' });
    expect(sent.map((i) => i?.credentials)).toEqual([want]);
  });

  // An effect that fetches lists it among what it depends on, and would ask again at each new one.
  it.each(['everyone', 'admins'] as const)('is the same function each time for %s', (audience) => {
    expect(fetchFor(audience)).toBe(fetchFor(audience));
  });
});
