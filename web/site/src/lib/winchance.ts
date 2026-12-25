/** Pure helpers for the Win Chance page: URL state, seat reordering, the predicted order, recent form, and probability/uncertainty formatting. */
import { tr } from '@ttac/shared/i18n';
import type { components } from '@ttac/shared/api';

export type WinChanceResponse = components['schemas']['WinChance'];
export type WinChancePlayer = components['schemas']['WinChancePlayer'];
export type WinChancePlace = components['schemas']['WinChancePlace'];
export type WinChanceRatingSource = components['schemas']['WinChanceRatingSource'];

/** parsePlayersParam reads up to 4 distinct non-empty player names from a query string. */
export function parsePlayersParam(search: string): string[] {
  const params = new URLSearchParams(search);
  const out: string[] = [];
  const seen = new Set<string>();
  for (const raw of params.getAll('player')) {
    const name = raw.trim();
    if (name === '') continue;
    const key = name.toLowerCase();
    if (seen.has(key)) continue;
    seen.add(key);
    out.push(name);
    if (out.length === 4) break;
  }
  return out;
}

/** parseRecentFormParam returns true unless the query string turns recent form off (form=0). */
export function parseRecentFormParam(search: string): boolean {
  return new URLSearchParams(search).get('form') !== '0';
}

/** parseSeatedParam returns true when the query string asks for the players' seats in the order given (seated=1). */
export function parseSeatedParam(search: string): boolean {
  return new URLSearchParams(search).get('seated') === '1';
}

/** parseH2HParam returns true when the query string enables pairwise head-to-head adjustments (h2h=1). */
export function parseH2HParam(search: string): boolean {
  return new URLSearchParams(search).get('h2h') === '1';
}

/** winChanceHref builds a shareable /ratings/winchance/ URL for the selected players, recent-form toggle, seating, and H2H toggle. */
export function winChanceHref(players: readonly string[], recentForm = true, seated = false, h2h = false): string {
  const params = new URLSearchParams();
  for (const p of players) {
    const name = p.trim();
    if (name !== '') params.append('player', name);
  }
  if (!recentForm) params.set('form', '0');
  if (seated) params.set('seated', '1');
  if (h2h) params.set('h2h', '1');
  const qs = params.toString();
  return qs === '' ? '/ratings/winchance/' : `/ratings/winchance/?${qs}`;
}

/** formNote returns the recent form shown under the indexth player's rating, in rating points ("form +3.2"), or null
 * when form is not weighted or the player has none. */
export function formNote(data: Pick<WinChanceResponse, 'form' | 'form_offsets'>, index: number): string | null {
  const offset = data.form_offsets[index] ?? 0;
  if (!data.form || offset === 0) return null;
  return `${tr('form')} ${offset >= 0 ? '+' : ''}${offset.toFixed(1)}`;
}

/** addPlayer appends name if under 4 players and not already present (case-insensitive). */
export function addPlayer(players: readonly string[], raw: string): string[] {
  const name = raw.trim();
  if (name === '' || players.length >= 4) return [...players];
  if (players.some((p) => p.toLowerCase() === name.toLowerCase())) return [...players];
  return [...players, name];
}

/** movePlayer swaps a player from index `from` to index `to` when both are in bounds. */
export function movePlayer(players: readonly string[], from: number, to: number): string[] {
  if (from === to || from < 0 || to < 0 || from >= players.length || to >= players.length) return [...players];
  const next = [...players];
  const [item] = next.splice(from, 1);
  next.splice(to, 0, item);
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
