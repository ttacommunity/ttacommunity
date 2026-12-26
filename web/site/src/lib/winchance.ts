/** Pure helpers for the odds of a table: seat reordering, the predicted order, recent form, and probability/uncertainty formatting. */
import { tr } from '@ttac/shared/i18n';
import type { components } from '@ttac/shared/api';

export type WinChanceResponse = components['schemas']['WinChance'];
export type WinChancePlayer = components['schemas']['WinChancePlayer'];
export type WinChancePlace = components['schemas']['WinChancePlace'];
export type WinChanceRatingSource = components['schemas']['WinChanceRatingSource'];

/** formNote returns the recent form shown under the indexth player's rating, in rating points ("form +3.2"), or null
 * when form is not weighted or the player has none. */
export function formNote(data: Pick<WinChanceResponse, 'form' | 'form_offsets'>, index: number): string | null {
  const offset = data.form_offsets[index] ?? 0;
  if (!data.form || offset === 0) return null;
  return `${tr('form')} ${offset >= 0 ? '+' : ''}${offset.toFixed(1)}`;
}

/** movePlayer swaps a player from index `from` to index `to` when both are in bounds. */
export function movePlayer(players: readonly string[], from: number, to: number): string[] {
  if (from === to || from < 0 || to < 0 || from >= players.length || to >= players.length) return [...players];
  const next = [...players];
  const [item] = next.splice(from, 1);
  next.splice(to, 0, item);
  return next;
}

/** seatLast swaps the player at index, whom a table of that many seats leaves out, with the one in its last seat. */
export function seatLast(players: readonly string[], index: number, seats: number): string[] {
  const next = [...players];
  if (index < seats || index >= players.length) return next;
  [next[seats - 1], next[index]] = [next[index], next[seats - 1]];
  return next;
}

/** formatChance renders a 0..1 probability as a percentage with one decimal place. */
export function formatChance(chance: number): string {
  return `${(chance * 100).toFixed(1)}%`;
}

/** formatBand renders the ±1 SD probability interval clamped to 0..100%, or null when negligible. */
export function formatBand(chance: number, sd: number): string | null {
  if (sd < 0.005) return null;
  const lo = Math.max(0, Math.round((chance - sd) * 100));
  const hi = Math.min(100, Math.round((chance + sd) * 100));
  return `${lo}–${hi}%`;
}

/** placeLabel formats 1..4 as ordinal labels. */
export function placeLabel(place: number): string {
  return ['1st', '2nd', '3rd', '4th'][place - 1] ?? `${place}th`;
}

/** playerNote summarizes fallback rating sources or small sample sizes for a player row. */
export function playerNote(p: Pick<WinChancePlayer, 'source' | 'games' | 'few_games'>, format: number): string | null {
  if (p.source === 'default') return tr('Unrated (default 1500 ± 350)');
  if (p.source === 'all_formats') return tr('No {format}P rating — using all-formats', { format });
  if (p.few_games) return tr('Few {format}P games ({games})', { format, games: p.games });
  return null;
}

/** PredictedRow is a player in the table: who, and the seat they were named in (1 first). */
export interface PredictedRow {
  player: WinChancePlayer;
  seat: number;
}

/** predictedRows lists the players in their most likely finishing order for the seating mode, each with their seat. */
export function predictedRows(data: Pick<WinChanceResponse, 'players' | 'most_likely_order'>, mode: 'unknown' | 'ordered'): PredictedRow[] {
  const order = mode === 'ordered' ? data.most_likely_order.seats_ordered : data.most_likely_order.seats_unknown;
  return order.players.map((i) => ({ player: data.players[i], seat: i + 1 }));
}
