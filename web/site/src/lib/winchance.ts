/** Pure helpers for the Win Chance page: URL state, API URLs, seat reordering, and probability/uncertainty formatting. */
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

/** parseRecentFormParam returns true when the query string selects the Season Reset model. */
export function parseRecentFormParam(search: string): boolean {
  const params = new URLSearchParams(search);
  const m = params.get('model');
  return m === 'glicko2_daneo_softer' || params.get('recent') === '1';
}

/** winChanceHref builds a shareable /ratings/winchance/ URL for the selected players and model toggle. */
export function winChanceHref(players: readonly string[], recentForm = false): string {
  const params = new URLSearchParams();
  for (const p of players) {
    const name = p.trim();
    if (name !== '') params.append('player', name);
  }
  if (recentForm) params.set('model', 'glicko2_daneo_softer');
  const qs = params.toString();
  return qs === '' ? '/ratings/winchance/' : `/ratings/winchance/?${qs}`;
}

/** winChanceApiUrl builds the API endpoint URL for a published run's win-chance calculation. */
export function winChanceApiUrl(apiUrl: string, runId: number, players: readonly string[], recentForm: boolean): string {
  const params = new URLSearchParams();
  for (const p of players) params.append('player', p);
  params.set('model', recentForm ? 'glicko2_daneo_softer' : 'glicko2_daneo');
  return `${apiUrl}/v1/runs/${runId}/winchance?${params.toString()}`;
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
  if (p.source === 'default') return 'Unrated (default 1500 ± 350)';
  if (p.source === 'all_formats') return `No ${format}P rating — using all-formats`;
  if (p.few_games) return `Few ${format}P games (${p.games})`;
  return null;
}
