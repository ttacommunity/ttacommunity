import { test, beforeEach, afterEach } from 'node:test'
import assert from 'node:assert/strict'
import * as jose from 'jose'
import app from '../worker.js'

const env = {
	CLIENT_ID: '1234',
	REDIRECT_URL: 'https://team.cloudflareaccess.com/cdn-cgi/access/callback',
	DISCORD_CLIENT_SECRET: 'discord-secret',
}

function memoryKV() {
	const store = new Map()
	return {
		get: async (key, opts) => (store.has(key) ? (opts?.type === 'json' ? JSON.parse(store.get(key)) : store.get(key)) : null),
		put: async (key, value) => { store.set(key, value) },
	}
}

const realFetch = globalThis.fetch
let discordCalls
let memberAuth

// fakeDiscord stands in for Discord. member answers a look-up of the user in a server, as a function of the
// server's id returning a Response; without it a look-up is an unexpected fetch.
function fakeDiscord({ token = { access_token: 'discord-access', token_type: 'Bearer' }, user = { id: '100000000000000001', username: 'someone', global_name: 'Someone', verified: true, email: 'someone@example.com' }, member } = {}) {
	globalThis.fetch = async (url, init) => {
		discordCalls.push(String(url))
		if (String(url).endsWith('/oauth2/token')) return Response.json(token)
		if (String(url).endsWith('/users/@me')) return Response.json(user)
		if (String(url).endsWith('/users/@me/guilds')) return new Response('', { status: 401 })
		const m = String(url).match(/\/guilds\/(\d+)\/members\/100000000000000001$/)
		if (m && member) {
			memberAuth.push(init?.headers?.Authorization)
			return member(m[1])
		}
		throw new Error(`unexpected fetch ${url}`)
	}
}

beforeEach(() => { discordCalls = []; memberAuth = [] })
afterEach(() => { globalThis.fetch = realFetch })

function tokenRequest({ auth, body = {} } = {}) {
	const headers = { 'Content-Type': 'application/x-www-form-urlencoded' }
	if (auth) headers.Authorization = 'Basic ' + btoa(auth)
	return app.request('/token', {
		method: 'POST', headers,
		body: new URLSearchParams({ grant_type: 'authorization_code', code: 'abc', ...body }).toString(),
	}, { ...env, KV: memoryKV() })
}

test('authorize refuses an unknown client id', async () => {
	const res = await app.request(`/authorize/email?client_id=999&redirect_uri=${encodeURIComponent(env.REDIRECT_URL)}&state=s`, {}, { ...env, KV: memoryKV() })
	assert.equal(res.status, 400)
})

test('authorize redirects the right client to Discord, keeping its state', async () => {
	const res = await app.request(`/authorize/email?client_id=1234&redirect_uri=${encodeURIComponent(env.REDIRECT_URL)}&state=s1`, {}, { ...env, KV: memoryKV() })
	assert.equal(res.status, 302)
	const to = new URL(res.headers.get('Location'))
	assert.equal(to.origin + to.pathname, 'https://discord.com/oauth2/authorize')
	assert.equal(to.searchParams.get('state'), 's1')
	assert.equal(to.searchParams.get('client_id'), '1234')
})

test('token refuses a caller without client credentials', async () => {
	fakeDiscord()
	const res = await tokenRequest()
	assert.equal(res.status, 401)
	assert.deepEqual(discordCalls, [])
})

test('token refuses a wrong client secret, by Basic auth or in the body', async () => {
	fakeDiscord()
	for (const req of [{ auth: '1234:wrong' }, { body: { client_id: '1234', client_secret: 'wrong' } }]) {
		const res = await tokenRequest(req)
		assert.equal(res.status, 401)
	}
	assert.deepEqual(discordCalls, [])
})

test('token refuses a malformed Basic header', async () => {
	fakeDiscord()
	for (const header of ['Basic !!!not-base64', 'Basic ' + btoa('no-colon')]) {
		const res = await app.request('/token', { method: 'POST', headers: { Authorization: header } }, { ...env, KV: memoryKV() })
		assert.equal(res.status, 401, header)
	}
	assert.deepEqual(discordCalls, [])
})

test('token refuses when Discord returns no access token', async () => {
	fakeDiscord({ token: { error: 'invalid_grant' } })
	const res = await tokenRequest({ auth: '1234:discord-secret' })
	assert.equal(res.status, 400)
	assert.ok(!discordCalls.some((u) => u.endsWith('/users/@me')), 'must not call Discord with no token')
})

test('token refuses an unverified Discord account', async () => {
	fakeDiscord({ user: { id: '1', username: 'x', verified: false, email: 'x@example.com' } })
	const res = await tokenRequest({ auth: '1234:discord-secret' })
	assert.equal(res.status, 400)
})

test('token returns an ID token signed by the published key, for this client, carrying the Discord id', async () => {
	fakeDiscord()
	const kv = memoryKV()
	const res = await app.request('/token', {
		method: 'POST',
		headers: { 'Content-Type': 'application/x-www-form-urlencoded', Authorization: 'Basic ' + btoa('1234:discord-secret') },
		body: new URLSearchParams({ grant_type: 'authorization_code', code: 'abc' }).toString(),
	}, { ...env, KV: kv })
	assert.equal(res.status, 200)
	const { id_token } = await res.json()

	const jwks = await (await app.request('/jwks.json', {}, { ...env, KV: kv })).json()
	const { payload } = await jose.jwtVerify(id_token, jose.createLocalJWKSet(jwks), { audience: '1234' })
	assert.equal(payload.id, '100000000000000001')
	assert.equal(payload.email, 'someone@example.com')
	assert.ok(payload.exp > Date.now() / 1000)
})

test('every route refuses to work without its settings', async () => {
	fakeDiscord()
	const bare = { KV: memoryKV() }
	const authorize = await app.request(`/authorize/email?client_id=1234&redirect_uri=x&state=s`, {}, bare)
	const token = await app.request('/token', { method: 'POST', headers: { Authorization: 'Basic ' + btoa(':') } }, bare)
	assert.equal(authorize.status, 500)
	assert.equal(token.status, 500)
	assert.deepEqual(discordCalls, [])
})

// idClaims signs in with env added to the settings and returns the ID token's claims.
async function idClaims(extra) {
	const kv = memoryKV()
	const res = await app.request('/token', {
		method: 'POST',
		headers: { 'Content-Type': 'application/x-www-form-urlencoded', Authorization: 'Basic ' + btoa('1234:discord-secret') },
		body: new URLSearchParams({ grant_type: 'authorization_code', code: 'abc' }).toString(),
	}, { ...env, ...extra, KV: kv })
	assert.equal(res.status, 200)
	return jose.decodeJwt((await res.json()).id_token)
}

const roleSettings = { DISCORD_TOKEN: 'bot-token', ROLE_SERVERS: '200000000000000001' }

for (const c of [
	{ name: 'a member with roles', member: () => Response.json({ roles: ['300000000000000001', '300000000000000002'] }), want: ['300000000000000001', '300000000000000002'] },
	{ name: 'a member with no roles', member: () => Response.json({ roles: [] }), want: [] },
	{ name: 'someone who is not in the server', member: () => Response.json({ message: 'Unknown Member' }, { status: 404 }), want: undefined },
	{ name: 'an error from Discord', member: () => Response.json({ roles: ['300000000000000001'] }, { status: 500 }), want: undefined },
	{ name: 'a reply that is not JSON', member: () => new Response('<html>', { status: 200 }), want: undefined },
	{ name: 'roles that are not a list of ids', member: () => Response.json({ roles: 'admin' }), want: undefined },
	{ name: 'a role that is not an id', member: () => Response.json({ roles: ['300000000000000001', { id: 1 }] }), want: undefined },
	{ name: 'Discord not answering', member: () => { throw new Error('connection reset') }, want: undefined },
]) {
	test(`token gives the roles claim of ${c.name} as ${JSON.stringify(c.want)}`, async () => {
		fakeDiscord({ member: c.member })
		const claims = await idClaims(roleSettings)
		assert.deepEqual(claims['roles:200000000000000001'], c.want)
		assert.equal(claims.id, '100000000000000001', 'sign-in itself must still work')
	})
}

test('token reads roles as the bot, in every server named, without the list of the person\'s servers', async () => {
	fakeDiscord({ member: (server) => Response.json({ roles: [server === '200000000000000001' ? '300000000000000001' : '300000000000000009'] }) })
	const claims = await idClaims({ DISCORD_TOKEN: 'bot-token', ROLE_SERVERS: '200000000000000001,200000000000000002' })
	assert.deepEqual(claims['roles:200000000000000001'], ['300000000000000001'])
	assert.deepEqual(claims['roles:200000000000000002'], ['300000000000000009'])
	assert.deepEqual(memberAuth, ['Bot bot-token', 'Bot bot-token'])
})

for (const c of [
	{ name: 'without the bot\'s token', settings: { ROLE_SERVERS: '200000000000000001' } },
	{ name: 'without a server to read', settings: { DISCORD_TOKEN: 'bot-token' } },
	{ name: 'in a server whose id is not a number', settings: { DISCORD_TOKEN: 'bot-token', ROLE_SERVERS: '../users/@me' } },
]) {
	test(`token looks no roles up ${c.name}`, async () => {
		fakeDiscord({ member: () => Response.json({ roles: ['300000000000000001'] }) })
		const claims = await idClaims(c.settings)
		assert.deepEqual(Object.keys(claims).filter((k) => k.startsWith('roles:')), [])
		assert.deepEqual(discordCalls.filter((u) => u.includes('/members/')), [])
	})
}
