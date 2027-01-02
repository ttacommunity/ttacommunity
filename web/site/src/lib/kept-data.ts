/** "Data we keep" on the account page: everything the api keeps about the signed-in player, grouped, each group saying when what it lists is removed. */
import { tr } from '@ttac/shared/i18n';
import type { components } from '@ttac/shared/api';
import { formatTime } from '@ttac/shared/time';
import { AccountApiError, failureMessage } from './account';
import { FEEDBACK_STATES } from './feedback';
import { modeLabel, type PulsePreferenceMode } from './pulse';
import { LANGUAGES } from './languages';

export type MyData = components['schemas']['MyData'];
type Provider = MyData['logins'][number]['provider'];

/** Fact is one detail kept: a key for finding it, its label, its value as shown, and a note saying what it is ('' for none). */
export type Fact = { key: string; label: string; value: string; note: string };

/** KeptList is a list of facts with an id, a title ('' for none), the rule saying when they are removed ('' when the group's says it), and whether it is this browser's session. */
export type KeptList = { id: string; title: string; rule: string; facts: Fact[]; thisBrowser: boolean };

/** KeptGroup is one group of what is kept: its id, heading, rule ('' when its lists carry their own), lists, and what to say when it has none. */
export type KeptGroup = { id: string; heading: string; rule: string; lists: KeptList[]; empty: string };

/** PROVIDERS names each way in and says what its id is; a new provider in the api's types will not compile until it is here. */
const PROVIDERS: Record<Provider, { name: string; id: string }> = {
  discord: { name: 'Discord', id: tr('The number Discord knows you by') },
  email: { name: tr('Email'), id: tr('Your email address') },
  microsoft: { name: 'Microsoft', id: tr('The id Microsoft gives you for this site alone') },
  google: { name: 'Google', id: tr("Your Google account's id") },
  cge: { name: 'CGE', id: tr('The id CGE gives you for this site alone') },
};

const fact = (key: string, label: string, value: string, note = ''): Fact => ({ key, label, value, note });
const list = (id: string, title: string, rule: string, facts: Fact[], thisBrowser = false): KeptList => ({ id, title, rule, facts, thisBrowser });

/** keptGroups arranges what is kept into the dialog's groups, with times in zone and countries named by countryName. */
export function keptGroups(data: MyData, zone: string, countryName: (code: string) => string): KeptGroup[] {
  const when = (instant: string) => formatTime(instant, zone);
  // The player record first: it is the part a player knows best.
  const groups: KeptGroup[] = data.member === null ? [] : [memberGroup(data.member, when, countryName), challengesGroup];
  const pulse = data.pulse === null ? null : pulseGroup(data.pulse, when);
  if (pulse !== null) groups.push(pulse);
  groups.push(
    { id: 'account', heading: tr('Your account'), rule: tr('Removed if you delete your account.'), lists: [list('account', '', '', accountFacts(data.account, when, countryName))], empty: '' },
    {
      id: 'logins',
      heading: tr('Ways you sign in'),
      rule: tr('Each removed when you remove it, or if you delete your account.'),
      lists: data.logins.map((l) => list(l.provider, PROVIDERS[l.provider].name, '', loginFacts(l, when))),
      empty: '',
    },
    {
      id: 'sign-ups',
      heading: tr('Sign-ups waiting for a link'),
      rule: tr('Each removed when you are entered, when you withdraw or an organiser removes it, or if you delete your account.'),
      lists: data.sign_ups.map((u, i) =>
        list(`sign-up-${i}`, u.tournament, '', [fact('name', tr('TTA username given'), u.name), fact('signed_up', tr('Signed up'), when(u.signed_up_at))]),
      ),
      empty: tr('None.'),
    },
    {
      id: 'sessions',
      heading: tr('Sessions'),
      rule: tr('Each removed when you sign out there, or 30 days after it was last used.'),
      lists: data.sessions.map((s, i) =>
        list(`session-${i}`, PROVIDERS[s.provider].name + (s.this_browser ? `, ${tr('this browser')}` : ''), '', [
          fact('started', tr('Started'), when(s.created_at)),
          fact('removed', tr('Removed'), when(s.ends_at), tr('Later each time it is used')),
        ], s.this_browser),
      ),
      empty: '',
    },
    {
      id: 'links',
      heading: tr('Sign-in links we emailed'),
      rule: tr('Each removed 48 hours after it was sent, so we can limit how many we send.'),
      lists: data.email_links.map((l, i) =>
        list(`link-${i}`, l.address, '', [
          fact('sent', tr('Sent'), when(l.created_at)),
          fact('return_path', tr('Returns to'), l.return_path),
          fact('works_until', tr('Works until'), when(l.expires_at)),
          fact('used', tr('Used'), l.used_at === null ? tr('Not used') : when(l.used_at)),
          fact('removed', tr('Removed'), when(l.kept_until)),
        ]),
      ),
      empty: tr('None in the last 48 hours.'),
    },
    {
      id: 'feedback',
      heading: tr('Feedback you sent'),
      rule: tr('Removed if you delete your account.'),
      lists: data.feedback.map((f, i) =>
        list(`feedback-${i}`, f.kind === 'problem' ? tr('A problem') : tr('Feedback'), '', [
          fact('message', tr('What you wrote'), f.message),
          fact('page', tr('Sent from'), f.page),
          fact('sent', tr('Sent'), when(f.sent_at)),
          fact('state', tr('State'), FEEDBACK_STATES[f.state]),
          ...(f.note === '' ? [] : [fact('note', tr("The team's note"), f.note)]),
          ...(f.resolved_at === null ? [] : [fact('ruled', tr('Ruled on'), when(f.resolved_at))]),
        ]),
      ),
      empty: tr('None.'),
    },
  );
  return groups;
}

/** LINKED_HOW says how an account came to be linked to its player record. */
const LINKED_HOW: Record<NonNullable<MyData['account']['linked_how']>, string> = {
  approved: tr('By an admin'),
  match: tr('By your matching Discord name or email'),
  cge: tr('By your CGE account'),
};

function accountFacts(a: MyData['account'], when: (instant: string) => string, countryName: (code: string) => string): Fact[] {
  const how = LINKED_HOW[a.linked_how ?? 'match'];
  const facts = [
    fact('created', tr('Made'), when(a.created_at)),
    fact('linked', tr('Linked to your player record'), a.linked_how === null || a.linked_at === null ? tr('Not yet') : `${how}, ${when(a.linked_at)}`),
    fact('auto_link', tr('Linking by a matching Discord name or email'), a.auto_link ? tr('On') : tr('Off: an admin unlinked this account')),
    fact('rating_decimals', tr('Rating decimals'), a.rating_decimals === 1 ? tr('1 decimal') : tr('Whole numbers')),
    fact('rating_delta', tr('Rating deltas'), a.rating_delta === 'none' ? tr('Off') : a.rating_delta),
    fact('language', tr('Language'), a.language === null ? tr('Not chosen') : (LANGUAGES.find((l) => l.code === a.language)?.name ?? a.language)),
    fact('blitz_email', tr('Blitz games by email'), a.blitz_email ? tr('On') : tr('Off')),
    fact('blitz_discord', tr('Blitz games as a Discord message'), a.blitz_discord ? tr('On') : tr('Off')),
    fact('blitz_push', tr('Blitz games to my devices'), a.blitz_push ? tr('On') : tr('Off')),
  ];
  // Once linked, the country and zone given before moved to the player record.
  if (a.linked_how === null || a.country !== null) facts.push(fact('country', tr('Country you gave'), a.country === null ? tr('None given') : countryName(a.country)));
  if (a.linked_how === null || a.zone !== null) facts.push(fact('zone', tr('Time zone you gave'), a.zone ?? tr('None given')));
  return facts;
}

function loginFacts(l: MyData['logins'][number], when: (instant: string) => string): Fact[] {
  const facts = [fact('id', tr('Id'), l.id, PROVIDERS[l.provider].id)];
  if (l.username !== l.id) facts.push(fact('name', tr('Name'), l.username));
  if (l.display_name !== '') facts.push(fact('display_name', tr('Display name'), l.display_name));
  if (l.email !== '') facts.push(fact('email', tr('Email it gave us'), l.email));
  if (l.owns_expansion !== null) facts.push(fact('owns_expansion', tr('Owns the New Leaders & Wonders expansion'), l.owns_expansion ? tr('Yes') : tr('No')));
  facts.push(fact('added', tr('Added'), when(l.created_at)), fact('last_used', tr('Last used'), when(l.signed_in_at)));
  return facts;
}

function memberGroup(m: NonNullable<MyData['member']>, when: (instant: string) => string, countryName: (code: string) => string): KeptGroup {
  const email = m.email === '' ? [] : [fact('email', tr('Email'), m.email)];
  const stays = [
    fact('tta_name', tr('TTA username'), m.name),
    fact('cge_user', tr('CGE user number'), m.cge_user === null ? tr('Not known') : String(m.cge_user)),
    fact('player', tr('Name on the ratings pages'), m.player === '' ? tr('None yet: no rated games') : m.player),
    fact('ban', tr('Ban'), !m.banned ? tr('None') : (m.banned_at === null ? tr('Since an unknown date') : tr('Since {date}', { date: when(m.banned_at) })) + (m.ban_reason === '' ? '' : `: ${m.ban_reason}`)),
    fact('created', tr('Record made'), when(m.created_at)),
  ];
  const cleared = [
    ...(m.discord_name === '' ? [] : [fact('discord_name', tr('Discord name'), m.discord_name)]),
    ...email,
    ...(m.country === null ? [] : [fact('country', tr('Country'), countryName(m.country))]),
    fact('zone', tr('Time zone'), m.zone),
  ];
  return {
    id: 'member',
    heading: tr('Your player record'),
    rule: tr('The tournaments’ record of you. To change or remove what stays, write to privacy@ttacommunity.org.'),
    lists: [list('stays', tr('Stays if you delete your account'), '', stays), list('cleared', tr('Cleared if you delete your account'), '', cleared)],
    empty: '',
  };
}

/** pulseGroup lists what TTA Pulse holds of the player, what goes with the account apart from what stays; null when it holds nothing. */
function pulseGroup(p: NonNullable<MyData['pulse']>, when: (instant: string) => string): KeptGroup | null {
  const modes = (ids: string[]) => ids.map((id) => modeLabel(id as PulsePreferenceMode)).join(', ');
  const held = (key: string, label: string, value: string, note = '') => (value === '' ? [] : [fact(key, label, value, note)]);
  const removed = [
    ...held('modes', tr('Preferred modes'), modes(p.modes)),
    ...held('fallback_modes', tr('Fallback modes'), modes(p.fallback_modes)),
    ...held('partners', tr('2v2 partners'), p.partners.join(', '), tr('You are also taken off the partner lists of others')),
    ...held('stay_queued', tr('Stay in the queue when unmatched'), p.stay_queued ? tr('Yes') : ''),
    ...held('discord_alerts', tr('Ready check by Discord message'), p.discord_alerts ? tr('Yes') : ''),
    ...held('push_alerts', tr('Ready check pushed to your devices'), p.push_alerts ? tr('Yes') : ''),
    ...held('push_devices', tr('Devices registered for push alerts'), p.push_devices.map(when).join('; '), tr('When each was registered; we hold its push address and keys')),
    ...held('queued_for', tr('Queued for'), p.queued_for.map(when).join('; ')),
  ];
  const stays = held('teams', tr('Your 2v2 teams'), p.teams.join(', '));
  if (removed.length + stays.length === 0) return null;
  return {
    id: 'pulse',
    heading: 'TTA Pulse',
    rule: tr('Your Pulse matches and seasonal ratings stay, as your games and ratings do.'),
    lists: [
      ...(removed.length === 0 ? [] : [list('removed', tr('Removed if you delete your account'), '', removed)]),
      ...(stays.length === 0 ? [] : [list('stays', tr('Stays if you delete your account'), '', stays)]),
    ],
    empty: '',
  };
}

const challengesGroup: KeptGroup = {
  id: 'challenges',
  heading: tr('Challenge dominations'),
  rule:
    tr('Each domination entered under your TTA username, with its proof link and when it was entered, public on the Challenges pages. They stay if you delete your account; to have them removed, or shown without your name, write to privacy@ttacommunity.org.'),
  lists: [],
  empty: '',
};

/** fetchMyData returns everything kept about the signed-in player, or null when nobody is signed in. */
export async function fetchMyData(base: string, fetchFn: typeof fetch = fetch): Promise<MyData | null> {
  const res = await fetchFn(`${base.replace(/\/+$/, '')}/v1/me/data`, { credentials: 'include' });
  if (res.status === 401) return null;
  if (!res.ok) throw new AccountApiError(res.status, await failureMessage(res));
  return (await res.json()) as MyData;
}
