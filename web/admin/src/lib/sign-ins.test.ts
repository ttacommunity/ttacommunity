import { describe, expect, it } from 'vitest';
import type { AdminAccount } from './admin-api';
import { howLinked, signInGroups, standing, who } from './sign-ins';

const way = (provider: 'discord' | 'email' | 'microsoft' | 'google' | 'cge', username: string, display_name = '', email = provider === 'email' ? username : '') => ({
  provider,
  username,
  display_name,
  email,
  signed_in_at: '2026-10-18T12:00:00Z',
});
const login = (id: number, extra: Partial<AdminAccount> = {}): AdminAccount => ({
  id,
  logins: [way('discord', `player_${id}`)],
  member_id: null,
  member: '',
  linked_how: null,
  signed_in_at: '2026-10-18T12:00:00Z',
  auto_link: true,
  ...extra,
});
describe('who', () => {
  it.each([
    ['a Discord name alone', login(1), 'player_1'],
    ['with its display name', login(1, { logins: [way('discord', 'player_1', 'Player One')] }), 'player_1 (Player One)'],
    ['Discord and email', login(1, { logins: [way('discord', 'player_1'), way('email', 'player@example.test')] }), 'player_1 · player@example.test'],
    ['Microsoft, named as such', login(1, { logins: [way('microsoft', 'Player One', '', 'player@example.test')] }), 'Player One (Microsoft)'],
    ['Microsoft with no name', login(1, { logins: [way('microsoft', 'Microsoft account')] }), 'Microsoft account'],
    ['Google, named as such', login(1, { logins: [way('google', 'Player One', '', 'player@example.test')] }), 'Player One (Google)'],
    ['Google with no name', login(1, { logins: [way('google', 'Google account')] }), 'Google account'],
    ['Discord and a CGE account, named as such', login(1, { logins: [way('discord', 'player_1'), way('cge', 'Player_One')] }), 'player_1 · Player_One (CGE)'],
  ])('%s', (_name, account, want) => {
    expect(who(account)).toBe(want);
  });
});

describe('signInGroups', () => {
  const rows = [login(4), login(1, { member_id: 3, member: 'ann', linked_how: 'match' }), login(5)];
  const { byMember, unlinked } = signInGroups(rows);
  it('finds a linked sign-in by its member', () => {
    expect(byMember.get(3)?.id).toBe(1);
    expect(byMember.size).toBe(1);
  });
  it('keeps the rest apart, in order', () => {
    expect(unlinked.map((l) => l.id)).toEqual([4, 5]);
  });
});

describe('standing', () => {
  it.each([
    ['not linked yet', login(4), { text: 'has not connected a CGE account', detail: '' }],
    ['unlinked by an admin', login(6, { auto_link: false }), { text: 'unlinked by an admin', detail: 'not linked by Discord name or email again' }],
  ])('%s', (_name, l, want) => {
    expect(standing(l)).toEqual(want);
  });
});

describe('howLinked', () => {
  it.each([
    ['by a recorded name or email', 'match', 'linked by Discord name or email'],
    ['by approval', 'approved', 'approved'],
    ['by a CGE account', 'cge', 'linked by CGE account'],
    ['not linked', null, ''],
  ] as const)('%s', (_name, how, want) => {
    expect(howLinked(login(1, { linked_how: how }))).toBe(want);
  });
});
