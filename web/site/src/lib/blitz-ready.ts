/** A blitz match whose games are made on CGE: what its player's panel says about the next game (who is ready, the countdown, the game once made) and the request that says the player is ready. */
import { tr } from '@ttac/shared/i18n';
import type { components } from '@ttac/shared/api';
import { change, type Done } from './account';
import type { MyBlitzMatch } from './blitz-report';
import { formatCountdown } from './pulse';

export type MyBlitzCGEGame = components['schemas']['MyBlitzCGEGame'];

/** Seat is one seat of a game made on CGE, in turn order. */
export type Seat = { seat: number; player: string; mine: boolean; first: boolean };

/** Ready is what the panel shows: its pill (null for none), a line, whether the player may say they are ready, and once the game is made, its seats and age. */
export type Ready = { pill: string | null; text: string; canReady: boolean; seats: Seat[]; age: string | null };

/** readyFor reads at now (ms) where the match's next game on CGE stands, for its panel; null when its games are not made on CGE, or it needs none. */
export function readyFor(m: MyBlitzMatch, now: number): Ready | null {
  if (m.cge === null || m.b === null) return null;
  const g = m.cge.game;
  const theirs = m.me === 'a' ? m.b : m.a;
  const mine = m.me === 'a' ? m.a : m.b;
  const live = g !== null && (g.state === 'prepared' || g.state === 'running');
  if (m.next_game === null && !live) return null;
  const named = (pill: string, number: number) => (m.best_of === 3 ? tr('Game {number} · {state}', { number, state: pill }) : pill);
  const left = (until: string | null) => (until === null ? null : Date.parse(until) - now);
  const base = { seats: [], age: null };
  if (live) {
    const meFirst = g.first === 'me';
    const order = meFirst ? [mine, theirs] : [theirs, mine];
    return {
      pill: named(g.state === 'prepared' ? tr('Launching') : tr('In progress'), g.number),
      text: '',
      canReady: false,
      seats: order.map((player, i) => ({ seat: i + 1, player, mine: player === mine && (i === 0) === meFirst, first: i === 0 })),
      age: g.age === null ? null : tr('Age {age}', { age: g.age }),
    };
  }
  if (g !== null && g.state === 'counting' && g.starts_at !== null) {
    return { ...base, pill: named(tr('Starting in {time}', { time: formatCountdown(Date.parse(g.starts_at) - now) }), g.number), text: tr('You are both ready. The game starts in the TTA app when the countdown ends.'), canReady: false };
  }
  const myLeft = g?.state === 'ready' ? left(g.my_ready_until) : null;
  const theirLeft = g?.state === 'ready' ? left(g.their_ready_until) : null;
  if (g !== null && myLeft !== null && myLeft > 0) {
    return { ...base, pill: named(tr('Ready · {time} left', { time: formatCountdown(myLeft) }), g.number), text: tr('Waiting for {player}.', { player: theirs }), canReady: false };
  }
  if (g !== null && theirLeft !== null && theirLeft > 0) {
    return { ...base, pill: named(tr('{player} is ready · {time} left', { player: theirs, time: formatCountdown(theirLeft) }), g.number), text: tr('{player} is ready and waiting for you.', { player: theirs }), canReady: true };
  }
  return { ...base, pill: null, text: tr('Mark ready and your opponent will be notified.'), canReady: true };
}

/** sayReady says the signed-in player is ready for their match's next game on CGE. */
export function sayReady(base: string, slug: string, edition: string, id: number, fetchFn: typeof fetch = fetch): Promise<Done> {
  return change(fetchFn, base, 'POST', `/v1/me/blitz/${encodeURIComponent(slug)}/${encodeURIComponent(edition)}/matches/${id}/ready`);
}
