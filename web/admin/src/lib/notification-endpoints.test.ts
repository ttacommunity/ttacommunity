import { describe, expect, it } from 'vitest';
import { EVENTS, endpointChanged, eventChoices, endpointSetting, endpointStatus, ofKind, subscriptions, toggled, toggledFeed, withReminders } from './notification-endpoints';

const SAVED = { name: 'Admins', kind: 'webhook' as const, channel_id: '', url: '', webhook_id: '100000000000000001', events: ['sign_up' as const], feeds: [2, 5], feed_options: [{ feed: 5, categories: [], keywords: ['tta'], was_live: true }], prefix: '', paused: false, forum: false, username: '', avatar_url: '', role_id: '', thread_id: '', blitz_reminder_hours: 24, colour: '#ff4500', text: 'full' as const, image: true };

describe('notification endpoints', () => {
  it('offers every event the API knows', () => {
    expect(EVENTS.map((e) => e.key)).toEqual(['sign_up', 'feedback', 'pulse_pact_report', 'blitz_report', 'blitz_game_failed', 'blitz_round', 'blitz_finished', 'blitz_reminder', 'blitz_sign_ups', 'ratings_run', 'ratings_top10', 'ratings_list', 'feed_failing']);
  });

  it.each([
    ['unchanged', SAVED, false],
    ['renamed', { ...SAVED, name: 'Admin channel' }, true],
    ['given a new URL', { ...SAVED, url: 'https://discord.com/api/webhooks/100000000000000002/other' }, true],
    ['given a prefix', { ...SAVED, prefix: '[dev]' }, true],
    ['taking another event', { ...SAVED, events: ['sign_up' as const, 'blitz_report' as const] }, true],
    ['taking the same events in another order', { ...SAVED, events: [...SAVED.events] }, false],
    ['taking another feed', { ...SAVED, feeds: [2] }, true],
    ['paused', { ...SAVED, paused: true }, true],
    ['made a forum channel\'s', { ...SAVED, forum: true }, true],
    ['given a display name', { ...SAVED, username: 'TTA News' }, true],
    ['given a picture', { ...SAVED, avatar_url: 'https://example.com/a.png' }, true],
    ['given a role to ping', { ...SAVED, role_id: '100000000000000002' }, true],
    ['given a thread to post into', { ...SAVED, thread_id: '100000000000000021' }, true],
    ['reminding at other hours', { ...SAVED, blitz_reminder_hours: 6 }, true],
    ['given only spaces as a display name', { ...SAVED, username: '  ' }, false],
    ['given a colour', { ...SAVED, colour: '#123abc' }, true],
    ['showing less text', { ...SAVED, text: 'short' as const }, true],
    ['hiding the image', { ...SAVED, image: false }, true],
    ['taking the same feeds in another order', { ...SAVED, feeds: [5, 2] }, false],
    ['given another keyword', { ...SAVED, feed_options: [{ feed: 5, categories: [], keywords: ['tta', 'tournament'], was_live: true }] }, true],
    ['turning "was live" off', { ...SAVED, feed_options: [{ feed: 5, categories: [], keywords: ['tta'], was_live: false }] }, true],
    ['given the same options, written another way', { ...SAVED, feed_options: [{ was_live: true, match: 'all' as const, keywords: ['tta'], categories: [], feed: 5 }] }, false],
    ['given options for a feed it does not take', { ...SAVED, feed_options: [...SAVED.feed_options, { feed: 9, categories: ['Chess'], keywords: [], was_live: false }] }, false],
    ['left without a name', { ...SAVED, name: '  ' }, false],
  ])('can be saved when %s: %s', (_, draft, want) => {
    expect(endpointChanged(SAVED, draft)).toBe(want);
  });

  const NEW = { ...SAVED, name: '', webhook_id: '' };
  it.each([
    ['named, without a URL', { ...NEW, name: 'Admins' }, false],
    ['named, with a URL', { ...NEW, name: 'Admins', url: 'https://discord.com/api/webhooks/100000000000000002/token' }, true],
  ])('can be added when %s', (_, draft, want) => {
    expect(endpointChanged(NEW, draft)).toBe(want);
  });

  it.each([
    ['keeps the saved URL when none is given', { ...SAVED, url: '  ' }, undefined],
    ['sends a new URL', { ...SAVED, url: ' https://discord.com/api/webhooks/100000000000000002/token ' }, 'https://discord.com/api/webhooks/100000000000000002/token'],
  ])('a setting %s', (_, draft, want) => {
    const setting = endpointSetting(draft);
    expect(setting.url).toBe(want);
    expect('webhook_id' in setting).toBe(false);
  });

  it('sends the hours a reminder goes out before a deadline', () => {
    expect(endpointSetting({ ...SAVED, blitz_reminder_hours: 6 }).blitz_reminder_hours).toBe(6);
  });

  it('sends the thread it posts into, trimmed', () => {
    expect(endpointSetting({ ...SAVED, thread_id: ' 100000000000000021 ' }).thread_id).toBe('100000000000000021');
  });

  it('sends the options only of the feeds it takes', () => {
    const draft = { ...SAVED, feeds: [2], feed_options: [{ feed: 2, categories: ['Through the Ages'], keywords: [], was_live: false }, ...SAVED.feed_options] };
    expect(endpointSetting(draft).feed_options).toEqual([{ feed: 2, categories: ['Through the Ages'], keywords: [], match: 'all', was_live: false }]);
  });

  it.each([
    ['adding an event', ['blitz_report' as const], 'sign_up' as const, true, ['sign_up', 'blitz_report']],
    ['adding one already there', ['blitz_report' as const], 'blitz_report' as const, true, ['blitz_report']],
    ['taking an event out', ['sign_up' as const, 'blitz_report' as const], 'sign_up' as const, false, ['blitz_report']],
  ])('toggles events: %s', (_, events, event, on, want) => {
    expect(toggled(events, event, on)).toEqual(want);
  });

  const FEEDS = [
    { kind: 'rss' as const, id: 2, name: 'Example news' },
    { kind: 'rss' as const, id: 5, name: 'Other news' },
    { kind: 'twitch' as const, id: 7, name: 'some_streamer' },
  ];

  it.each([
    ['nothing', [], [], 'Nothing: no posts reach it'],
    ['every event', ['sign_up', 'feedback', 'pulse_pact_report', 'blitz_report', 'blitz_game_failed', 'feed_failing', 'ratings_run', 'ratings_top10', 'ratings_list', 'blitz_round', 'blitz_finished', 'blitz_reminder', 'blitz_sign_ups'] as const, [], 'every site event'],
    ['some events, in the tab\'s order', ['blitz_report', 'sign_up'] as const, [], 'New players, Blitz results'],
    ['an RSS feed', [], [5], 'Other news on RSS'],
    ['events and feeds', ['sign_up'] as const, [2, 5], 'New players; Example news on RSS; Other news on RSS'],
    ['a Twitch streamer', [], [7], 'some_streamer on Twitch'],
    ['a feed since removed', [], [9], 'Nothing: no posts reach it'],
  ])('says what an endpoint takes: %s', (_, events, feeds, want) => {
    expect(subscriptions(events, feeds, FEEDS)).toBe(want);
  });

  it.each([
    ['adding a feed', [5], 2, true, [2, 5]],
    ['adding one already there', [2], 2, true, [2]],
    ['taking one out', [2, 5], 2, false, [5]],
  ])('toggles feeds: %s', (_, feeds, feed, on, want) => {
    expect(toggledFeed(feeds, feed, on)).toEqual(want);
  });

  const when = (iso: string) => `[${iso}]`;
  const DELIVERY = { paused: false, last_sent_at: null, last_error: null, last_error_at: null };

  it.each([
    ['new', DELIVERY, 'Nothing sent yet'],
    ['sent', { ...DELIVERY, last_sent_at: '2026-11-17T01:00:00Z' }, 'Sent [2026-11-17T01:00:00Z]'],
    ['failing', { ...DELIVERY, last_sent_at: '2026-11-17T01:00:00Z', last_error: 'Discord answered 404', last_error_at: '2026-11-17T02:00:00Z' }, 'Failed [2026-11-17T02:00:00Z]: Discord answered 404'],
    ['paused', { ...DELIVERY, paused: true, last_sent_at: '2026-11-17T01:00:00Z' }, 'Paused: sent nothing'],
  ])('says how an endpoint is doing: %s', (_, e, want) => {
    expect(endpointStatus(e, when)).toBe(want);
  });

  const BOT = { ...SAVED, kind: 'bot_channel' as const, webhook_id: '', channel_id: '200000000000000001', events: ['blitz_threads' as const], feeds: [], feed_options: [] };
  it.each([
    ['unchanged', BOT, false],
    ['moved to another channel', { ...BOT, channel_id: '200000000000000002' }, true],
    ['left without a channel', { ...BOT, channel_id: ' ' }, false],
    ['paused', { ...BOT, paused: true }, true],
  ])('a bot channel can be saved when %s', (_, draft, want) => {
    expect(endpointChanged(BOT, draft)).toBe(want);
  });

  it('adds a bot channel with its channel, taking only threads', () => {
    const draft = ofKind({ ...SAVED, name: 'Threads', webhook_id: '', url: 'https://discord.com/api/webhooks/1/x', channel_id: ' 200000000000000001 ' }, 'bot_channel');
    expect(endpointChanged({ ...SAVED, name: '', webhook_id: '' }, draft)).toBe(true);
    const setting = endpointSetting(draft);
    expect(setting).toMatchObject({ kind: 'bot_channel', channel_id: '200000000000000001', events: ['blitz_threads'], feeds: [] });
    expect(setting.url).toBeUndefined();
  });

  it('turns a new bot channel back into a webhook taking nothing yet', () => {
    expect(ofKind(BOT, 'webhook')).toMatchObject({ kind: 'webhook', events: [], channel_id: '' });
  });

  it('says a bot channel takes the threads', () => {
    expect(subscriptions(['blitz_threads'], [], [])).toBe('A private thread for each blitz game');
  });

  it.each([
    ['on', true, ['blitz_threads', 'blitz_reminder']],
    ['off', false, ['blitz_threads']],
  ])('a bot channel\'s reminders %s', (_, on, want) => {
    expect(withReminders(on)).toEqual(want);
  });

  it('sends a bot channel\'s reminders and their hours', () => {
    const draft = { ...BOT, events: withReminders(true), blitz_reminder_hours: 6 };
    expect(endpointChanged(BOT, draft)).toBe(true);
    expect(endpointSetting(draft)).toMatchObject({ events: ['blitz_threads', 'blitz_reminder'], blitz_reminder_hours: 6 });
  });

  it('says a bot channel reminds the threads', () => {
    expect(subscriptions(['blitz_threads', 'blitz_reminder'], [], [])).toBe('A private thread for each blitz game, with deadline reminders');
  });
});

describe('eventChoices', () => {
  it.each([
    ['none taken: every group', [], ['Players 3', 'Blitz 6', 'Ratings 3', 'Feeds 1']],
    ['every player event taken: that group goes', ['sign_up', 'feedback', 'pulse_pact_report'] as const, ['Blitz 6', 'Ratings 3', 'Feeds 1']],
    ['one taken: it leaves its group', ['blitz_report'] as const, ['Players 3', 'Blitz 5', 'Ratings 3', 'Feeds 1']],
    ['every event taken: nothing left to add', EVENTS.map((e) => e.key), []],
  ])('offers the events not taken, by group: %s', (_, events, want) => {
    expect(eventChoices([...events]).map((g) => `${g.group} ${g.events.length}`)).toEqual(want);
  });

  it('leaves out the events taken', () => {
    expect(eventChoices(['blitz_report'])[1].events.map((e) => e.key)).not.toContain('blitz_report');
  });
});
