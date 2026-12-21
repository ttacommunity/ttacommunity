import { beforeAll, describe, expect, it } from 'vitest';
import { adminApiPath, apiOriginFor, keyCache, verifyAccessToken, type Jwk } from './proxy';

const TEAM = 'https://team.cloudflareaccess.com';
const AUD = 'aud-of-the-admin-app';
const NOW = Date.UTC(2026, 9, 3, 12) / 1000;

function b64url(b: ArrayBuffer | string): string {
  const raw = typeof b === 'string' ? new TextEncoder().encode(b) : new Uint8Array(b);
  return btoa(String.fromCharCode(...raw)).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

async function keyPair() {
  const pair = await crypto.subtle.generateKey(
    { name: 'RSASSA-PKCS1-v1_5', modulusLength: 2048, publicExponent: new Uint8Array([1, 0, 1]), hash: 'SHA-256' },
    true,
    ['sign', 'verify'],
  );
  const jwk = (await crypto.subtle.exportKey('jwk', pair.publicKey)) as Jwk;
  return { pair, jwk: { ...jwk, kid: 'key-1' } };
}

async function token(pair: CryptoKeyPair, claims: Record<string, unknown>, header: Record<string, unknown> = {}) {
  const h = b64url(JSON.stringify({ alg: 'RS256', kid: 'key-1', typ: 'JWT', ...header }));
  const p = b64url(JSON.stringify(claims));
  const sig = await crypto.subtle.sign('RSASSA-PKCS1-v1_5', pair.privateKey, new TextEncoder().encode(`${h}.${p}`));
  return `${h}.${p}.${b64url(sig)}`;
}

const good = {
  aud: [AUD],
  iss: TEAM,
  exp: NOW + 3600,
  nbf: NOW - 60,
  iat: NOW - 60,
  type: 'app',
  custom: { id: '100000000000000001' },
};

describe('adminApiPath', () => {
  it("maps the admin site's /api paths onto the API's admin routes, with the query", () => {
    expect(adminApiPath(new URL('https://a.example/api/me'))).toBe('/v1/admin/me');
    expect(adminApiPath(new URL('https://a.example/api/tournaments/worlds?x=1'))).toBe('/v1/admin/tournaments/worlds?x=1');
    expect(adminApiPath(new URL('https://a.example/api/replay-codes.txt?tier=top_15'))).toBe('/v1/admin/replay-codes.txt?tier=top_15');
  });

  it.each([
    ['a season label with spaces and brackets', '/api/tournaments/premier/seasons/First%20Edition%20(2023)/rated', '/v1/admin/tournaments/premier/seasons/First%20Edition%20(2023)/rated'],
    ['a name with an apostrophe', "/api/titles/O'Brien", "/v1/admin/titles/O'Brien"],
    ['a name outside ASCII', '/api/titles/J%C3%BCrgen', '/v1/admin/titles/J%C3%BCrgen'],
  ])('passes %s through still encoded', (_name, path, want) => {
    expect(adminApiPath(new URL(`https://a.example${path}`))).toBe(want);
  });

  it.each(['/api', '/api/', '/me', '/api/%2e%2e/runs', '/api/a%2Fb', '/api/a%5Cb', '/api//me', '/api/a%00b', '/api/a%zzb', '/api/me/', '/api/.hidden', '/api/a.', '/api/a..b'])(
    'refuses %s, not a plain admin path',
    (path) => {
      expect(adminApiPath(new URL(`https://a.example${path}`))).toBeNull();
    },
  );
});

describe('verifyAccessToken', () => {
  let key: Awaited<ReturnType<typeof keyPair>>;
  let other: Awaited<ReturnType<typeof keyPair>>;
  beforeAll(async () => {
    [key, other] = await Promise.all([keyPair(), keyPair()]);
  });
  const keys = async () => [key.jwk];

  it('accepts a valid token from the team for the admin app', async () => {
    expect(await verifyAccessToken(await token(key.pair, good), TEAM, AUD, NOW, keys)).toBe(true);
  });

  it.each<[string, () => Promise<string>]>([
    ['empty', async () => ''],
    ['not a token', async () => 'a.b.c'],
    ['another audience', () => token(key.pair, { ...good, aud: ['another-app'] })],
    ['another issuer', () => token(key.pair, { ...good, iss: 'https://evil.example' })],
    ['expired', () => token(key.pair, { ...good, exp: NOW - 1 })],
    ['not yet valid', () => token(key.pair, { ...good, nbf: NOW + 60 })],
    ['signed by another key', () => token(other.pair, good)],
    ['another algorithm', () => token(key.pair, good, { alg: 'HS256' })],
    ['unknown key id', () => token(key.pair, good, { kid: 'key-2' })],
    ['a service token', () => token(key.pair, { ...good, type: 'org' })],
    ['no Discord id', () => token(key.pair, { ...good, custom: {} })],
  ])('refuses a token: %s', async (_name, make) => {
    expect(await verifyAccessToken(await make(), TEAM, AUD, NOW, keys)).toBe(false);
  });

  it.each([
    ['the audience', TEAM, ''],
    ['the team', '', AUD],
  ])('refuses everything when %s is not set', async (_name, team, aud) => {
    expect(await verifyAccessToken(await token(key.pair, good), team, aud, NOW, keys)).toBe(false);
  });
});

describe('apiOriginFor', () => {
  it.each([
    { name: 'the configured admin host', host: 'ttac-admin.example', adminHost: 'ttac-admin.example', apiOrigin: 'https://api.example', want: 'https://api.example' },
    { name: 'a deployment preview', host: '3f2a9c1b.ttac-admin.example', adminHost: 'ttac-admin.example', apiOrigin: 'https://api.example', want: null },
    { name: 'a lookalike host', host: 'ttac-admin.example.evil.example', adminHost: 'ttac-admin.example', apiOrigin: 'https://api.example', want: null },
    { name: 'another host', host: 'evil.example', adminHost: 'ttac-admin.example', apiOrigin: 'https://api.example', want: null },
    { name: 'no admin host set', host: '', adminHost: undefined, apiOrigin: 'https://api.example', want: null },
    { name: 'an empty admin host', host: '', adminHost: '', apiOrigin: 'https://api.example', want: null },
    { name: 'no API set', host: 'ttac-admin.example', adminHost: 'ttac-admin.example', apiOrigin: undefined, want: null },
    { name: 'an API over plain http', host: 'ttac-admin.example', adminHost: 'ttac-admin.example', apiOrigin: 'http://api.example', want: null },
  ])('$name', ({ host, adminHost, apiOrigin, want }) => {
    expect(apiOriginFor(host, adminHost, apiOrigin)).toBe(want);
  });
});

describe('keyCache', () => {
  it.each([
    ['not again within the time kept', 1_000, 1_000 + 299_999, 1],
    ['again once the time kept is over', 1_000, 1_000 + 300_000, 2],
  ])('fetches the keys once, and %s', async (_name, first, second, want) => {
    let loads = 0;
    const keys = keyCache(async () => {
      loads++;
      return [{ kid: `k${loads}` }];
    }, 300_000);
    await keys(first);
    await keys(second);
    expect(loads).toBe(want);
  });
});
