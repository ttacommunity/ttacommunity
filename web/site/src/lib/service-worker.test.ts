// What a click on a push notification opens, checked on the worker file the site serves.
import { describe, expect, it } from 'vitest';
import source from '../../public/sw.js?raw';

/** clicked runs the worker, clicks a notification carrying url with windows open at each of open, in a browser that opens new tabs when opens, and says what it opened, focused and moved. */
async function clicked(url: unknown, open: string[], opens = true): Promise<{ opened: string[]; focused: string[]; moved: string[] }> {
  const handlers: Record<string, (event: unknown) => void> = {};
  const opened: string[] = [];
  const focused: string[] = [];
  const moved: string[] = [];
  const self = {
    location: { origin: 'https://site.example' },
    addEventListener: (name: string, handler: (event: unknown) => void) => (handlers[name] = handler),
    clients: {
      matchAll: async () => open.map((at) => ({ url: at, focus: async () => focused.push(at), navigate: async (to: string) => moved.push(to) })),
      // A browser that cannot open the tab answers null, as Firefox for Android does.
      openWindow: async (at: string) => (opens ? opened.push(at) : null),
    },
  };
  new Function('self', source)(self);
  let done: Promise<unknown> = Promise.resolve();
  handlers.notificationclick?.({
    notification: { close: () => undefined, data: url === undefined ? undefined : { url } },
    waitUntil: (work: Promise<unknown>) => (done = work),
  });
  await done;
  return { opened, focused, moved };
}

describe('a click on a notification', () => {
  it.each([
    { name: 'opens the page the notification is about', url: '/pulse/', open: [], opened: ['https://site.example/pulse/'], focused: [], moved: [] },
    { name: 'opens another section when that is what it is about', url: '/news/', open: ['https://site.example/pulse/'], opened: ['https://site.example/news/'], focused: [], moved: [] },
    { name: 'goes to a window already on that page', url: '/pulse/', open: ['https://site.example/', 'https://site.example/pulse/'], opened: [], focused: ['https://site.example/pulse/'], moved: [] },
    { name: 'opens the front page when it carries no address', url: undefined, open: [], opened: ['https://site.example/'], focused: [], moved: [] },
    { name: 'never opens another site', url: 'https://elsewhere.example/pulse/', open: [], opened: ['https://site.example/'], focused: [], moved: [] },
    { name: 'never opens a script address', url: 'javascript:alert(1)', open: [], opened: ['https://site.example/'], focused: [], moved: [] },
    { name: 'opens a game when a window shows the same page for another query', url: '/blitz/?t=cup&e=2027#your-game', open: ['https://site.example/blitz/'], opened: ['https://site.example/blitz/?t=cup&e=2027#your-game'], focused: [], moved: [] },
    { name: 'brings a window on that game to its part of the page', url: '/blitz/?t=cup&e=2027#your-game', open: ['https://site.example/blitz/?t=cup&e=2027'], opened: [], focused: ['https://site.example/blitz/?t=cup&e=2027'], moved: ['https://site.example/blitz/?t=cup&e=2027#your-game'] },
  ])('$name', async ({ url, open, opened, focused, moved }) => {
    expect(await clicked(url, open)).toEqual({ opened, focused, moved });
  });

  it.each([
    { name: 'moves a tab of the site to the game when the browser cannot open one', open: ['https://site.example/fr/blitz/'], focused: ['https://site.example/fr/blitz/'], moved: ['https://site.example/fr/blitz/?t=cup&e=2027#your-game'] },
    { name: 'does nothing more when no tab of the site is open either', open: [], focused: [], moved: [] },
  ])('$name', async ({ open, focused, moved }) => {
    expect(await clicked('/fr/blitz/?t=cup&e=2027#your-game', open, false)).toEqual({ opened: [], focused, moved });
  });
});

/** pushed runs the worker, delivers a push carrying payload (none when undefined), and returns the notification it shows. */
async function pushed(payload: unknown): Promise<{ title: string; options: Record<string, unknown> }> {
  const handlers: Record<string, (event: unknown) => void> = {};
  let shown: { title: string; options: Record<string, unknown> } | null = null;
  const self = {
    location: { origin: 'https://site.example' },
    addEventListener: (name: string, handler: (event: unknown) => void) => (handlers[name] = handler),
    registration: {
      showNotification: async (title: string, options: Record<string, unknown>) => {
        shown = { title, options };
      },
    },
  };
  new Function('self', source)(self);
  let done: Promise<unknown> = Promise.resolve();
  handlers.push?.({
    data: payload === undefined ? null : { json: () => payload },
    waitUntil: (work: Promise<unknown>) => (done = work),
  });
  await done;
  if (shown === null) throw new Error('no notification shown');
  return shown;
}

describe('a push', () => {
  it.each([
    {
      name: 'is shown with the title, text, tag and page it carries',
      payload: { title: 'Ready check', body: 'Confirm now', tag: 'pulse-ready-check', url: '/pulse/', urgent: true },
      want: { title: 'Ready check', body: 'Confirm now', tag: 'pulse-ready-check', url: '/pulse/', urgent: true },
    },
    {
      name: 'of another kind keeps its own tag, so it does not replace a ready check',
      payload: { title: 'News', body: 'Ratings are out', tag: 'news', url: '/news/' },
      want: { title: 'News', body: 'Ratings are out', tag: 'news', url: '/news/', urgent: false },
    },
    {
      name: 'that carries nothing names the site and opens its front page',
      payload: undefined,
      want: { title: 'Through the Ages Community', body: '', tag: 'ttac', url: '/', urgent: false },
    },
  ])('$name', async ({ payload, want }) => {
    const { title, options } = await pushed(payload);
    expect({
      title,
      body: options.body,
      tag: options.tag,
      url: (options.data as { url: string }).url,
      urgent: options.requireInteraction,
    }).toEqual(want);
  });

  it.each([
    { name: 'opens the page it is about on a click, where the browser opens it itself', url: '/pulse/', want: 'https://site.example/pulse/' },
    { name: 'never opens another site that way', url: 'https://elsewhere.example/pulse/', want: 'https://site.example/' },
    { name: 'never opens a script address that way', url: 'javascript:alert(1)', want: 'https://site.example/' },
  ])('$name', async ({ url, want }) => {
    const { options } = await pushed({ title: 'Ready check', url });
    expect(options.navigate).toBe(want);
  });
});

describe('a new version of the worker', () => {
  it('takes over at once, open tabs included, so a fix reaches players without closing every tab', async () => {
    const handlers: Record<string, (event: unknown) => void> = {};
    const did: string[] = [];
    const self = {
      location: { origin: 'https://site.example' },
      addEventListener: (name: string, handler: (event: unknown) => void) => (handlers[name] = handler),
      skipWaiting: async () => did.push('skip waiting'),
      clients: { claim: async () => did.push('claim tabs') },
    };
    new Function('self', source)(self);
    for (const name of ['install', 'activate']) {
      let done: Promise<unknown> = Promise.resolve();
      handlers[name]?.({ waitUntil: (work: Promise<unknown>) => (done = work) });
      await done;
    }
    expect(did).toEqual(['skip waiting', 'claim tabs']);
  });
});
