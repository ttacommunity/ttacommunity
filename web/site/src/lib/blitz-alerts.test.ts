import { describe, expect, it } from 'vitest';
import { blitzRoutes, unsubscribeToken, type BlitzRoute } from './blitz-alerts';
import type { Me } from './account';
import type { PulseDiscordStatus } from './pulse';

/** signedInWith is a signed-in player whose ways in are providers. */
function signedInWith(...providers: Me['logins'][number]['provider'][]): Pick<Me, 'logins'> {
  return { logins: providers.map((provider) => ({ provider, username: 'ann', display_name: '', email: '', owns_expansion: null })) as Me['logins'] };
}

const member: PulseDiscordStatus = { state: 'member', server: 'Through the Ages' };
const allOff = { email: false, discord: false, push: false };

describe('blitzRoutes', () => {
  it.each<[string, Pick<Me, 'logins'>, { email: boolean; discord: boolean; push: boolean }, PulseDiscordStatus, number | undefined, BlitzRoute['todo'][]]>([
    ['all set up and on', signedInWith('discord', 'email'), { email: true, discord: true, push: true }, member, 1, [null, null, null]],
    ['devices on, but none set up', signedInWith('discord', 'email'), { email: true, discord: true, push: true }, member, 0, [null, null, 'add-device']],
    ['devices not counted', signedInWith('discord', 'email'), { email: true, discord: true, push: true }, member, undefined, [null, null, null]],
    ['no email way in', signedInWith('discord'), { email: true, discord: true, push: true }, member, 1, ['add-email', null, null]],
    ['no Discord way in', signedInWith('email'), { email: true, discord: false, push: true }, { state: 'no-login' }, 1, [null, 'add-discord', null]],
    ['not in the official Discord', signedInWith('discord', 'email'), { email: true, discord: true, push: true }, { state: 'not-member' }, 1, [null, 'join-discord', null]],
    ['everything off', signedInWith('discord', 'email'), allOff, member, 1, ['turn-on', 'turn-on', 'turn-on']],
    ['Discord cannot be checked', signedInWith('discord', 'email'), allOff, { state: 'unavailable' }, 1, ['turn-on', null, 'turn-on']],
  ])('%s', (_, me, saved, discord, devices, todo) => {
    expect(blitzRoutes(me, saved, discord, devices).map((r) => r.todo)).toEqual(todo);
  });

  it.each<[string, Pick<Me, 'logins'>, PulseDiscordStatus, boolean[]]>([
    ['every way ready', signedInWith('discord', 'email'), member, [true, true, true]],
    ['no email, not in the Discord', signedInWith('discord'), { state: 'not-member' }, [false, false, true]],
  ])('%s: which can be turned on', (_, me, discord, canTick) => {
    expect(blitzRoutes(me, allOff, discord).map((r) => r.canTick)).toEqual(canTick);
  });

  it('a switch left on that cannot reach the player shows as off', () => {
    const routes = blitzRoutes(signedInWith('email'), { email: true, discord: true, push: false }, { state: 'no-login' });
    expect(routes.find((r) => r.route === 'discord')?.on).toBe(false);
  });
});

describe('unsubscribeToken', () => {
  it.each([
    ['an email link', '#00000000-0000-4000-8000-000000000001', '00000000-0000-4000-8000-000000000001'],
    ['in capitals', '#00000000-0000-4000-8000-00000000000A', '00000000-0000-4000-8000-00000000000a'],
    ['none', '', null],
    ['a sign-in token', '#ABCDEFGHIJKLMNOPQRSTUVWXYZ234567ABCDEFGHIJKLMNOPQRST', null],
  ])('%s', (_, hash, want) => {
    expect(unsubscribeToken(hash)).toBe(want);
  });
});
