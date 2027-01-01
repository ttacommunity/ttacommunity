/** The Notifications tab's decisions: a webhook or a bot channel, the events and feeds an endpoint may take, what it takes in a line, whether an edit can be saved, and what is sent. */
import type { components } from '@ttac/shared/api';
import { KIND_LABELS, type FeedChoice } from './feeds';

type Event = components['schemas']['NotificationEvent'];
type Kind = components['schemas']['NotificationEndpointKind'];
type Feed = Pick<FeedChoice, 'kind' | 'id' | 'name'>;
type FeedOption = components['schemas']['FeedOption'];
type Setting = Pick<
  components['schemas']['NotificationEndpoint'],
  'name' | 'kind' | 'webhook_id' | 'channel_id' | 'prefix' | 'paused' | 'forum' | 'username' | 'avatar_url' | 'role_id' | 'thread_id' | 'blitz_reminder_hours' | 'colour' | 'text' | 'image'
> & {
  /** A new webhook URL, or '' to keep the saved one: the API never sends it back. */
  url: string;
  events: readonly Event[];
  feeds: readonly number[];
  feed_options: readonly FeedOption[];
};
type Delivery = Pick<components['schemas']['NotificationEndpoint'], 'paused' | 'last_sent_at' | 'last_error' | 'last_error_at'>;

/** TEXTS are how much of a feed item's text an endpoint may show. */
export const TEXTS: { key: components['schemas']['FeedItemText']; label: string }[] = [
  { key: 'full', label: 'All of it' },
  { key: 'short', label: 'The first few lines' },
  { key: 'none', label: 'None: title only' },
];

/** EventGroup is what an event is about, as the tab groups them. */
export type EventGroup = 'Players' | 'Blitz' | 'Ratings' | 'Feeds';

/** EVENTS are the events an endpoint may take, by group, in the order the tab lists them. */
export const EVENTS: { key: Event; label: string; group: EventGroup }[] = [
  { key: 'sign_up', label: 'New players', group: 'Players' },
  { key: 'feedback', label: 'Player feedback', group: 'Players' },
  { key: 'pulse_pact_report', label: 'Pulse pact reports', group: 'Players' },
  { key: 'blitz_report', label: 'Blitz results', group: 'Blitz' },
  { key: 'blitz_game_failed', label: 'Blitz games that failed', group: 'Blitz' },
  { key: 'blitz_round', label: 'Blitz rounds', group: 'Blitz' },
  { key: 'blitz_finished', label: 'Blitz podiums', group: 'Blitz' },
  { key: 'blitz_reminder', label: 'Blitz deadline reminders', group: 'Blitz' },
  { key: 'blitz_sign_ups', label: 'Blitz sign-ups', group: 'Blitz' },
  { key: 'blitz_withdrawal', label: 'Blitz withdrawals on the site', group: 'Blitz' },
  { key: 'ratings_run', label: 'New ratings', group: 'Ratings' },
  { key: 'ratings_top10', label: 'Top 10 changes', group: 'Ratings' },
  { key: 'ratings_list', label: 'Monthly ratings', group: 'Ratings' },
  { key: 'feed_failing', label: 'Feeds failing', group: 'Feeds' },
];

/** eventChoices are the events an endpoint taking events could still add, by group in EVENTS's order; a group with none left is left out. */
export function eventChoices(events: Event[]): { group: EventGroup; events: (typeof EVENTS)[number][] }[] {
  const groups: { group: EventGroup; events: (typeof EVENTS)[number][] }[] = [];
  for (const e of EVENTS) {
    if (events.includes(e.key)) continue;
    const last = groups.at(-1);
    if (last?.group === e.group) last.events.push(e);
    else groups.push({ group: e.group, events: [e] });
  }
  return groups;
}

/** THREADS is what a bot channel takes, as the tab says it. */
const THREADS = 'A private thread for each blitz game';

/** ofKind is a new endpoint's draft made kind: a bot channel takes only blitz games' threads, a webhook starts taking nothing. */
export function ofKind<T extends Setting>(draft: T, kind: Kind): T {
  return kind === 'bot_channel'
    ? { ...draft, kind, url: '', events: ['blitz_threads'], feeds: [], feed_options: [] }
    : { ...draft, kind, channel_id: '', events: [] };
}

/** endpointChanged says whether an endpoint's edit can be saved: it has a name, a URL given or saved (a bot channel: a channel), and differs from what is saved. */
export function endpointChanged(saved: Setting, draft: Setting): boolean {
  if (draft.name.trim() === '') return false;
  if (draft.kind === 'bot_channel' ? draft.channel_id.trim() === '' : draft.url.trim() === '' && saved.webhook_id === '') return false;
  const texts = ['name', 'url', 'channel_id', 'prefix', 'username', 'avatar_url', 'role_id', 'thread_id'] as const;
  const choices = ['paused', 'forum', 'colour', 'text', 'image', 'blitz_reminder_hours'] as const;
  return texts.some((k) => draft[k].trim() !== saved[k]) || choices.some((k) => draft[k] !== saved[k]) ||
    !sameSet(saved.events, draft.events) || !sameSet(saved.feeds, draft.feeds) ||
    JSON.stringify(takenOptions(saved)) !== JSON.stringify(takenOptions(draft));
}

/** takenOptions is s's feed options for the feeds it takes, by feed, each in one shape so two can be compared. */
function takenOptions(s: Pick<Setting, 'feeds' | 'feed_options'>): FeedOption[] {
  return s.feed_options
    .filter((o) => s.feeds.includes(o.feed))
    .map((o) => ({ feed: o.feed, categories: o.categories, keywords: o.keywords, match: o.match ?? 'all', was_live: o.was_live }))
    .sort((a, b) => a.feed - b.feed);
}

/** endpointSetting is what saving draft sends: its kind and channel, without the webhook's id, and without a URL when none was given, keeping the saved one. */
export function endpointSetting(draft: Setting): Omit<components['schemas']['NotificationEndpointSetting'], 'format'> {
  if (draft.kind === 'bot_channel') {
    return { name: draft.name, kind: draft.kind, channel_id: draft.channel_id.trim(), paused: draft.paused,
      events: withReminders(draft.events.includes('blitz_reminder')), blitz_reminder_hours: draft.blitz_reminder_hours, feeds: [], feed_options: [] };
  }
  const { name, kind, prefix, paused, forum, username, avatar_url, role_id, blitz_reminder_hours, colour, text, image } = draft;
  const setting = { name, kind, prefix, paused, forum, username, avatar_url, role_id, thread_id: draft.thread_id.trim(), blitz_reminder_hours, colour, text, image, events: [...draft.events], feeds: [...draft.feeds],
    feed_options: takenOptions(draft) };
  return draft.url.trim() === '' ? setting : { ...setting, url: draft.url.trim() };
}

/** endpointStatus says how an endpoint's posts are going, its times written with when: paused, failing and why, sent, or nothing yet. */
export function endpointStatus(e: Delivery, when: (iso: string) => string): string {
  if (e.paused) return 'Paused: sent nothing';
  if (e.last_error && e.last_error_at) return `Failed ${when(e.last_error_at)}: ${e.last_error}`;
  if (e.last_sent_at) return `Sent ${when(e.last_sent_at)}`;
  return 'Nothing sent yet';
}

/** sameSet says whether a and b hold the same items, in any order. */
function sameSet<T>(a: readonly T[], b: readonly T[]): boolean {
  return a.length === b.length && a.every((x) => b.includes(x));
}

/** subscriptions says in a line what an endpoint takes, from the feeds there are: its site events, then its feeds by name. */
export function subscriptions(events: readonly Event[], feeds: readonly number[], all: readonly Feed[]): string {
  const parts: string[] = [];
  if (events.includes('blitz_threads')) return events.includes('blitz_reminder') ? `${THREADS}, with deadline reminders` : THREADS;
  if (events.length === EVENTS.length) parts.push('every site event');
  else if (events.length > 0) parts.push(EVENTS.filter((e) => events.includes(e.key)).map((e) => e.label).join(', '));
  parts.push(...all.filter((f) => feeds.includes(f.id)).map((f) => `${f.name} on ${KIND_LABELS[f.kind]}`));
  return parts.length === 0 ? 'Nothing: no posts reach it' : parts.join('; ');
}

/** toggledFeed returns feeds with feed taken (on) or not, by id. */
export function toggledFeed(feeds: readonly number[], feed: number, on: boolean): number[] {
  const rest = feeds.filter((f) => f !== feed);
  return (on ? [...rest, feed] : rest).sort((a, b) => a - b);
}

/** toggled returns events with event taken (on) or not, in EVENTS's order. */
export function toggled(events: readonly Event[], event: Event, on: boolean): Event[] {
  return EVENTS.map((e) => e.key).filter((k) => (k === event ? on : events.includes(k)));
}

/** withReminders is a bot channel's events: its threads, and their deadline reminders when on. */
export function withReminders(on: boolean): Event[] {
  return on ? ['blitz_threads', 'blitz_reminder'] : ['blitz_threads'];
}
