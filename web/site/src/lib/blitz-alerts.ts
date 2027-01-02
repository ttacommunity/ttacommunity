/** How a player hears of their blitz games: by email, Discord message and their devices, what each still needs, and the email's link that turns them off. */
import type { components } from '@ttac/shared/api';
import { tr } from '@ttac/shared/i18n';
import { change, type Done, type Me } from './account';
import { readError, type PulseDiscordStatus } from './pulse';

export type BlitzNotifications = components['schemas']['BlitzNotifications'];

/** BlitzRoute is one way to hear: whether it is on and reaches the player, whether it can be turned on now, and what to do first ('add-email' or 'add-discord' under Ways in, 'join-discord' for the official server, 'add-device' for a phone or computer, 'turn-on' in the settings), or null when nothing is. */
export interface BlitzRoute {
  route: 'email' | 'discord' | 'push';
  on: boolean;
  canTick: boolean;
  todo: 'add-email' | 'add-discord' | 'join-discord' | 'add-device' | 'turn-on' | null;
}

/** blitzRoutes says where each way stands for a player with me's ways in, the saved switches, their standing with the official Discord and, when known, how many devices they have. */
export function blitzRoutes(me: Pick<Me, 'logins'>, saved: BlitzNotifications, discord: PulseDiscordStatus, devices?: number): BlitzRoute[] {
  const hasEmail = me.logins.some((l) => l.provider === 'email');
  const inServer = discord.state === 'member';
  const discordTodo = discord.state === 'no-login' ? 'add-discord' : discord.state === 'not-member' ? 'join-discord' : null;
  const route = (r: BlitzRoute['route'], on: boolean, canTick: boolean, missing: BlitzRoute['todo']): BlitzRoute => ({
    route: r,
    on: on && canTick,
    canTick,
    todo: missing ?? (canTick && !on ? 'turn-on' : null),
  });
  return [
    route('email', saved.email, hasEmail, hasEmail ? null : 'add-email'),
    route('discord', saved.discord, inServer, discordTodo),
    route('push', saved.push, true, devices === 0 ? 'add-device' : null),
  ];
}

/** BLITZ_ALERTS_COVER says what the blitz alerts are about. */
export const BLITZ_ALERTS_COVER = () =>
  tr('When your opponent proposes or accepts a time for your game, when they are ready and when the game starts, and when it is your turn to choose an opponent.');

/** routeLabel names a way to hear. */
export function routeLabel(route: BlitzRoute['route']): string {
  switch (route) {
    case 'email':
      return tr('Blitz games by email');
    case 'discord':
      return tr('Blitz games as a Discord message');
    case 'push':
      return tr('Blitz games to my devices');
  }
}

/** Todo is a thing to do before a way can be turned on. */
export type Todo = Exclude<BlitzRoute['todo'], 'turn-on' | null>;

/** todoLink is where a thing to do is done: the account's Ways in or Notifications, or the official Discord's invite. */
export function todoLink(todo: Todo, invite: string): string {
  return todo === 'join-discord' ? invite : todo === 'add-device' ? '/account/#notifications' : '/account/#sign-in';
}

/** fetchMyBlitzNotifications reads the signed-in player's switches. */
export async function fetchMyBlitzNotifications(apiUrl: string): Promise<BlitzNotifications> {
  const res = await fetch(`${apiUrl}/v1/me/blitz/notifications`, { credentials: 'include', cache: 'no-store' });
  if (!res.ok) throw new Error(await readError(res));
  return (await res.json()) as BlitzNotifications;
}

/** saveMyBlitzNotifications changes the switches given and answers them as saved. */
export async function saveMyBlitzNotifications(apiUrl: string, changed: Partial<BlitzNotifications>): Promise<BlitzNotifications> {
  const res = await fetch(`${apiUrl}/v1/me/blitz/notifications`, {
    method: 'PATCH',
    credentials: 'include',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(changed),
  });
  if (!res.ok) throw new Error(await readError(res));
  return (await res.json()) as BlitzNotifications;
}

/** unsubscribeToken reads an email's unsubscribe token from the page's fragment, or null when it holds none. */
export function unsubscribeToken(hash: string): string | null {
  const token = hash.replace(/^#/, '').toLowerCase();
  return /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/.test(token) ? token : null;
}

/** unsubscribeBlitzEmails turns off the blitz emails of the account an email's token is for. */
export function unsubscribeBlitzEmails(apiUrl: string, token: string): Promise<Done> {
  return change(fetch, apiUrl, 'POST', '/v1/auth/email/unsubscribe', { token });
}
