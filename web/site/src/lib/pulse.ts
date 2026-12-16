/** Client helpers and pure logic for the TTA Pulse half-hour matchmaking lobby. */
import { clockOrUtc } from '@ttac/shared/time';
import type { components } from '@ttac/shared/api';

export type PulsePreferenceMode = components['schemas']['PulsePreferenceMode'];
export type PulseMatchMode = components['schemas']['PulseMatchMode'];
export type PulseLeaderboardMode = components['schemas']['PulseLeaderboardMode'];
export type PulseState = components['schemas']['PulseState'];
export type PulseSlotSummary = components['schemas']['PulseSlotSummary'];
export type MyPulseQueue = components['schemas']['MyPulseQueue'];
export type PulseMatch = components['schemas']['PulseMatch'];
export type PulseMatchPlayer = components['schemas']['PulseMatchPlayer'];
export type PulseSeasonInfo = components['schemas']['PulseSeasonInfo'];
export type PulseLeaderboard = components['schemas']['PulseLeaderboard'];
export type MyPulsePreferences = components['schemas']['MyPulsePreferences'];
export type MyPulseTeam = components['schemas']['MyPulseTeam'];
export type MyPulseTeamList = components['schemas']['MyPulseTeamList'];

export const MAX_PREFERRED_PARTNERS = 6;

export type PulseModeTier = 'off' | 'preferred' | 'fallback';

export interface PulseModeMeta {
  id: PulsePreferenceMode;
  label: string;
  detail: string;
  tooltip: string;
}

export const PULSE_MODES: readonly PulseModeMeta[] = [
  {
    id: '1v1',
    label: '1v1 Duel',
    detail: 'Head-to-head superblitz',
    tooltip:
      'Head-to-head Superblitz paired by closest rating. When tied as Preferred with other modes, the matchmaker picks randomly based on pool fit and ratings.',
  },
  {
    id: '3p',
    label: '3-Player',
    detail: '3-player free-for-all',
    tooltip: '3-player free-for-all table. Often chosen when 3 players remain so nobody is left out of the slot.',
  },
  {
    id: '4p',
    label: '4-Player',
    detail: '4-player free-for-all',
    tooltip: '4-player free-for-all table, balanced by rating.',
  },
  {
    id: '2v2_fixed',
    label: '2v2 (Fixed Partner)',
    detail: 'Team up with a chosen partner · no pacts',
    tooltip:
      'Requires mutual selection with your partner. Pacts are forbidden in 2v2. If both of you are ready and at least one puts 2v2 (Fixed) at the same or higher tier than 1v1, the matchmaker prefers teaming you up against another fixed or random 2v2 pair.',
  },
  {
    id: '2v2_random',
    label: '2v2 (Random Partner)',
    detail: 'Random teammate · no pacts · team culture sum wins',
    tooltip:
      "Paired with a random teammate into balanced 2v2 teams. Pacts are forbidden in 2v2. Team score is the sum of both teammates' culture (exact ties draw; a timeout forfeits the team).",
  },
];

/** modeTierOf returns whether mode is currently preferred, fallback or off. */
export function modeTierOf(
  preferred: readonly PulsePreferenceMode[],
  fallback: readonly PulsePreferenceMode[],
  mode: PulsePreferenceMode,
): PulseModeTier {
  if (preferred.includes(mode)) return 'preferred';
  if (fallback.includes(mode)) return 'fallback';
  return 'off';
}

/** setModeTier moves mode into preferred, fallback or off while keeping both lists disjoint. */
export function setModeTier(
  preferred: readonly PulsePreferenceMode[],
  fallback: readonly PulsePreferenceMode[],
  mode: PulsePreferenceMode,
  tier: PulseModeTier,
): { preferred: PulsePreferenceMode[]; fallback: PulsePreferenceMode[] } {
  const nextPref = preferred.filter((m) => m !== mode);
  const nextFall = fallback.filter((m) => m !== mode);
  if (tier === 'preferred') nextPref.push(mode);
  if (tier === 'fallback') nextFall.push(mode);
  return { preferred: nextPref, fallback: nextFall };
}

/** normalizePartners converts a string or string[] into a deduplicated trimmed partner list (max 6). */
export function normalizePartners(input: string | readonly string[] | null | undefined): string[] {
  const raw = typeof input === 'string' ? [input] : (input ?? []);
  const seen = new Set<string>();
  const out: string[] = [];
  for (const item of raw) {
    const trimmed = item.trim();
    if (!trimmed) continue;
    const key = trimmed.toLowerCase();
    if (seen.has(key)) continue;
    seen.add(key);
    out.push(trimmed);
    if (out.length >= MAX_PREFERRED_PARTNERS) break;
  }
  return out;
}

/** pulseJoinBlockReason explains why the current mode/partner selection cannot be saved or queued, or null when valid. */
export function pulseJoinBlockReason(
  preferred: readonly PulsePreferenceMode[],
  fallback: readonly PulsePreferenceMode[],
  partners: string | readonly string[],
): string | null {
  if (preferred.length + fallback.length === 0) return 'Select at least one mode as Preferred or Fallback.';
  if ((preferred.includes('2v2_fixed') || fallback.includes('2v2_fixed')) && normalizePartners(partners).length === 0) {
    return 'Add at least one Fixed 2v2 partner, or set 2v2 (Fixed Partner) to Off.';
  }
  return null;
}

/** canJoinPulse reports whether at least one mode is selected and fixed 2v2 has at least one partner. */
export function canJoinPulse(
  preferred: readonly PulsePreferenceMode[],
  fallback: readonly PulsePreferenceMode[],
  partners: string | readonly string[],
): boolean {
  return pulseJoinBlockReason(preferred, fallback, partners) === null;
}

/** formatCountdown turns a millisecond duration into MM:SS, clamped at 00:00. */
export function formatCountdown(ms: number): string {
  const totalSec = Math.max(0, Math.ceil(ms / 1000));
  const mins = Math.floor(totalSec / 60);
  const secs = totalSec % 60;
  return `${String(mins).padStart(2, '0')}:${String(secs).padStart(2, '0')}`;
}

export interface SlotCountdown {
  label: string;
  remainingMs: number;
  phase: PulseSlotSummary['phase'];
}

/** slotCountdown computes the current phase and remaining time until the next boundary. */
export function slotCountdown(slot: PulseSlotSummary, nowMs: number): SlotCountdown {
  const readyAt = Date.parse(slot.ready_check_at);
  const lockAt = Date.parse(slot.lock_at);
  const startsAt = Date.parse(slot.starts_at);
  if ([readyAt, lockAt, startsAt].some(Number.isNaN)) return { label: 'Ready-check opens in', remainingMs: 0, phase: 'open' };
  if (nowMs >= lockAt) {
    return { label: 'Launching games in', remainingMs: Math.max(0, startsAt - nowMs), phase: 'launching' };
  }
  if (nowMs >= readyAt) {
    return { label: 'Ready-check closes in', remainingMs: Math.max(0, lockAt - nowMs), phase: 'ready_check' };
  }
  return { label: 'Ready-check opens in', remainingMs: Math.max(0, readyAt - nowMs), phase: 'open' };
}

/** slotClock writes the time (HH:MM) an instant falls at on zone's clocks, or nothing for an instant it cannot read. */
export function slotClock(instant: string, zone: string): string {
  return Number.isNaN(Date.parse(instant)) ? '' : clockOrUtc(zone, instant).clock;
}

/** modeLabel returns the human-readable label for a PulsePreferenceMode. */
export function modeLabel(id: PulsePreferenceMode): string {
  return PULSE_MODES.find((m) => m.id === id)?.label ?? id;
}

/** summarizePulseOptions formats a compact one-line summary of selected modes, fixed partners and sound setting. */
export function summarizePulseOptions(
  preferred: readonly PulsePreferenceMode[],
  fallback: readonly PulsePreferenceMode[],
  partners: string | readonly string[],
  soundEnabled: boolean,
  autoRequeue = false,
): string {
  const parts: string[] = [];
  if (preferred.length > 0) parts.push(`Preferred: ${preferred.map(modeLabel).join(', ')}`);
  if (fallback.length > 0) parts.push(`Fallback: ${fallback.map(modeLabel).join(', ')}`);
  const list = normalizePartners(partners);
  if ((preferred.includes('2v2_fixed') || fallback.includes('2v2_fixed')) && list.length > 0) {
    parts.push(`${list.length === 1 ? 'Partner' : 'Partners'}: ${list.join(' → ')}`);
  }
  if (autoRequeue) parts.push('Auto-requeue: On');
  parts.push(`Sound: ${soundEnabled ? 'On' : 'Off'}`);
  return parts.join(' · ');
}

async function readError(res: Response): Promise<string> {
  try {
    const data = (await res.json()) as { error?: string };
    if (typeof data.error === 'string' && data.error !== '') return data.error;
  } catch {
    // Fall back to HTTP status text when body is not JSON.
  }
  return `Request failed (${res.status})`;
}

export async function fetchPulseState(apiUrl: string): Promise<PulseState> {
  const res = await fetch(`${apiUrl}/v1/pulse`, { cache: 'no-store' });
  if (!res.ok) throw new Error(await readError(res));
  return (await res.json()) as PulseState;
}

export type MyPulseResult =
  | { kind: 'ok'; queue: MyPulseQueue }
  | { kind: 'signed-out' }
  | { kind: 'not-linked'; message: string };

export async function fetchMyPulseQueue(apiUrl: string): Promise<MyPulseResult> {
  const res = await fetch(`${apiUrl}/v1/me/pulse`, { credentials: 'include', cache: 'no-store' });
  if (res.status === 401) return { kind: 'signed-out' };
  if (res.status === 403) return { kind: 'not-linked', message: await readError(res) };
  if (!res.ok) throw new Error(await readError(res));
  return { kind: 'ok', queue: (await res.json()) as MyPulseQueue };
}

export async function saveMyPulseQueue(
  apiUrl: string,
  modes: readonly PulsePreferenceMode[],
  fallbackModes: readonly PulsePreferenceMode[],
  partners: string | readonly string[],
  autoRequeue = false,
): Promise<MyPulseQueue> {
  const hasFixed = modes.includes('2v2_fixed') || fallbackModes.includes('2v2_fixed');
  const list = hasFixed ? normalizePartners(partners) : [];
  const res = await fetch(`${apiUrl}/v1/me/pulse/queue`, {
    method: 'PUT',
    credentials: 'include',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      modes,
      fallback_modes: fallbackModes,
      partner: list[0] ?? null,
      partners: list,
      auto_requeue: autoRequeue,
    }),
  });
  if (!res.ok) throw new Error(await readError(res));
  return (await res.json()) as MyPulseQueue;
}

export async function leaveMyPulseQueue(apiUrl: string): Promise<void> {
  const res = await fetch(`${apiUrl}/v1/me/pulse/queue`, {
    method: 'DELETE',
    credentials: 'include',
  });
  if (!res.ok && res.status !== 204) throw new Error(await readError(res));
}

export async function confirmPulseReady(apiUrl: string): Promise<MyPulseQueue> {
  const res = await fetch(`${apiUrl}/v1/me/pulse/ready`, {
    method: 'POST',
    credentials: 'include',
  });
  if (!res.ok) throw new Error(await readError(res));
  return (await res.json()) as MyPulseQueue;
}

export async function fetchMyPulsePreferences(apiUrl: string): Promise<MyPulsePreferences | null> {
  const res = await fetch(`${apiUrl}/v1/me/pulse/preferences`, { credentials: 'include', cache: 'no-store' });
  if (res.status === 401 || res.status === 403) return null;
  if (!res.ok) throw new Error(await readError(res));
  return (await res.json()) as MyPulsePreferences;
}

export async function saveMyPulsePreferences(
  apiUrl: string,
  modes: readonly PulsePreferenceMode[],
  fallbackModes: readonly PulsePreferenceMode[],
  partners: string | readonly string[],
  autoRequeue = false,
  notifyDiscord = false,
): Promise<MyPulsePreferences> {
  const hasFixed = modes.includes('2v2_fixed') || fallbackModes.includes('2v2_fixed');
  const list = hasFixed ? normalizePartners(partners) : [];
  const res = await fetch(`${apiUrl}/v1/me/pulse/preferences`, {
    method: 'PUT',
    credentials: 'include',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      modes,
      fallback_modes: fallbackModes,
      partner: list[0] ?? null,
      partners: list,
      auto_requeue: autoRequeue,
      notify_discord: notifyDiscord,
    }),
  });
  if (!res.ok) throw new Error(await readError(res));
  return (await res.json()) as MyPulsePreferences;
}

export async function fetchMyPulseTeams(apiUrl: string): Promise<MyPulseTeam[]> {
  const res = await fetch(`${apiUrl}/v1/me/pulse/teams`, { credentials: 'include', cache: 'no-store' });
  if (res.status === 401 || res.status === 403) return [];
  if (!res.ok) throw new Error(await readError(res));
  const data = (await res.json()) as MyPulseTeamList;
  return data.teams ?? [];
}

export async function proposePulseTeamName(apiUrl: string, partner: string, name: string): Promise<MyPulseTeam[]> {
  const res = await fetch(`${apiUrl}/v1/me/pulse/teams/propose-name`, {
    method: 'POST',
    credentials: 'include',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ partner, name }),
  });
  if (!res.ok) throw new Error(await readError(res));
  const data = (await res.json()) as MyPulseTeamList;
  return data.teams ?? [];
}

export async function respondPulseTeamName(apiUrl: string, partner: string, accept: boolean): Promise<MyPulseTeam[]> {
  const res = await fetch(`${apiUrl}/v1/me/pulse/teams/respond-name`, {
    method: 'POST',
    credentials: 'include',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ partner, accept }),
  });
  if (!res.ok) throw new Error(await readError(res));
  const data = (await res.json()) as MyPulseTeamList;
  return data.teams ?? [];
}

export type PulsePushKey = components['schemas']['PulsePushKey'];

export async function fetchPulsePushKey(apiUrl: string): Promise<PulsePushKey> {
  const res = await fetch(`${apiUrl}/v1/pulse/push-key`, { cache: 'no-store' });
  if (!res.ok) return { enabled: false, public_key: '' };
  return (await res.json()) as PulsePushKey;
}

function urlBase64ToUint8Array(base64String: string): Uint8Array<ArrayBuffer> {
  const padding = '='.repeat((4 - (base64String.length % 4)) % 4);
  const base64 = (base64String + padding).replace(/-/g, '+').replace(/_/g, '/');
  const raw = window.atob(base64);
  const buf = new ArrayBuffer(raw.length);
  const out = new Uint8Array(buf);
  for (let i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i);
  return out;
}

function bytesToBase64URL(buf: ArrayBuffer | null): string {
  if (buf === null) return '';
  const bytes = new Uint8Array(buf);
  let bin = '';
  for (let i = 0; i < bytes.length; i++) bin += String.fromCharCode(bytes[i]);
  return window.btoa(bin).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

/** supportsWebPush reports whether this browser supports Service Worker + PushManager Web Push subscriptions. */
export function supportsWebPush(): boolean {
  return typeof window !== 'undefined' && 'serviceWorker' in navigator && 'PushManager' in window;
}

/** hasActivePulsePushSubscription returns true when this browser already holds a PushManager subscription on /sw.js. */
export async function hasActivePulsePushSubscription(): Promise<boolean> {
  if (!supportsWebPush()) return false;
  try {
    const reg = await navigator.serviceWorker.getRegistration('/');
    if (!reg) return false;
    const sub = await reg.pushManager.getSubscription();
    return sub !== null;
  } catch {
    return false;
  }
}

/** subscribePulsePush registers /sw.js, creates a PushSubscription with vapidPublicKey, and stores it on the API. */
export async function subscribePulsePush(apiUrl: string, vapidPublicKey: string): Promise<void> {
  if (!supportsWebPush()) throw new Error('Web Push is not supported in this browser.');
  const reg = await navigator.serviceWorker.register('/sw.js', { scope: '/' });
  await navigator.serviceWorker.ready;
  let sub = await reg.pushManager.getSubscription();
  if (sub === null) {
    sub = await reg.pushManager.subscribe({
      userVisibleOnly: true,
      applicationServerKey: urlBase64ToUint8Array(vapidPublicKey),
    });
  }
  const p256dh = bytesToBase64URL(sub.getKey('p256dh'));
  const auth = bytesToBase64URL(sub.getKey('auth'));
  const res = await fetch(`${apiUrl}/v1/me/pulse/push`, {
    method: 'PUT',
    credentials: 'include',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ endpoint: sub.endpoint, p256dh, auth }),
  });
  if (!res.ok && res.status !== 204) throw new Error(await readError(res));
}

/** unsubscribePulsePush unsubscribes this browser from PushManager and deletes its endpoint on the API; a browser with no subscription has none there. */
export async function unsubscribePulsePush(apiUrl: string): Promise<void> {
  let endpoint = '';
  if (supportsWebPush()) {
    try {
      const reg = await navigator.serviceWorker.getRegistration('/');
      const sub = reg ? await reg.pushManager.getSubscription() : null;
      if (sub) {
        endpoint = sub.endpoint;
        await sub.unsubscribe();
      }
    } catch {
      // Still clean up server-side subscription.
    }
  }
  if (endpoint === '') return;
  const res = await fetch(`${apiUrl}/v1/me/pulse/push?${new URLSearchParams({ endpoint })}`, {
    method: 'DELETE',
    credentials: 'include',
  });
  if (!res.ok && res.status !== 204) throw new Error(await readError(res));
}

/** sendMyPulseTestDiscord triggers a rate-limited test ready-check DM to the player's linked Discord account. */
export async function sendMyPulseTestDiscord(apiUrl: string): Promise<void> {
  const res = await fetch(`${apiUrl}/v1/me/pulse/test-discord`, {
    method: 'POST',
    credentials: 'include',
  });
  if (!res.ok && res.status !== 204) throw new Error(await readError(res));
}

export async function clearMyPulsePreferences(apiUrl: string): Promise<void> {
  const res = await fetch(`${apiUrl}/v1/me/pulse/preferences`, {
    method: 'DELETE',
    credentials: 'include',
  });
  if (!res.ok && res.status !== 204) throw new Error(await readError(res));
}

/** How many refreshes the lobby goes before asking for the recent matches anyway: a game ends without the slot changing. */
const MATCHES_EVERY = 4;

/**
 * matchesAreStale says whether the lobby asks for the recent matches again: on its first refresh, when the
 * slot or its phase changed, and after `since` refreshes without asking reached MATCHES_EVERY.
 */
export function matchesAreStale(before: PulseState | null, now: PulseState, since: number): boolean {
  if (before === null || since >= MATCHES_EVERY) return true;
  return before.slot?.starts_at !== now.slot?.starts_at || before.slot?.phase !== now.slot?.phase;
}

export async function fetchPulseMatches(
  apiUrl: string,
  season?: string,
  mode?: PulseMatchMode | 'all',
  limit?: number,
): Promise<PulseMatch[]> {
  const params = new URLSearchParams();
  if (season) params.set('season', season);
  if (mode && mode !== 'all') params.set('mode', mode);
  if (limit != null && limit > 0) params.set('limit', String(limit));
  const qs = params.toString();
  const res = await fetch(`${apiUrl}/v1/pulse/matches${qs ? `?${qs}` : ''}`, { cache: 'no-store' });
  if (!res.ok) throw new Error(await readError(res));
  const data = (await res.json()) as { matches: PulseMatch[] };
  return data.matches;
}

export async function fetchPulseSeasons(apiUrl: string): Promise<PulseSeasonInfo[]> {
  const res = await fetch(`${apiUrl}/v1/pulse/seasons`);
  if (!res.ok) throw new Error(await readError(res));
  const data = (await res.json()) as { seasons: PulseSeasonInfo[] };
  return data.seasons;
}

export async function fetchPulseLeaderboard(
  apiUrl: string,
  mode: PulseLeaderboardMode,
  season?: string,
): Promise<PulseLeaderboard | null> {
  const params = new URLSearchParams({ mode });
  if (season) params.set('season', season);
  const res = await fetch(`${apiUrl}/v1/pulse/leaderboard?${params.toString()}`, { cache: 'no-store' });
  if (res.status === 404) return null;
  if (!res.ok) throw new Error(await readError(res));
  return (await res.json()) as PulseLeaderboard;
}

export async function reportPulsePact(
  apiUrl: string,
  matchId: number,
  accused: string,
  note: string,
): Promise<number> {
  const res = await fetch(`${apiUrl}/v1/me/pulse/matches/${matchId}/pact-report`, {
    method: 'POST',
    credentials: 'include',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      accused: accused.trim() === '' ? null : accused.trim(),
      note: note.trim(),
    }),
  });
  if (!res.ok) throw new Error(await readError(res));
  const data = (await res.json()) as { report_id: number };
  return data.report_id;
}

/** isMatchParticipant reports whether cgeLogin is seated in match. */
export function isMatchParticipant(match: PulseMatch, cgeLogin: string | null | undefined): boolean {
  if (!cgeLogin) return false;
  const target = cgeLogin.toLowerCase();
  return match.players.some((p) => p.player.toLowerCase() === target);
}

/** pactSuspects lists the players of match a report may name: everyone seated but the one reporting, by cgeLogin. */
export function pactSuspects(match: PulseMatch, cgeLogin: string): string[] {
  const me = cgeLogin.toLowerCase();
  return match.players.filter((p) => p.player.toLowerCase() !== me).map((p) => p.player);
}

/** gameAge names the Age a running game is in, such as "Age II", or null before CGE reports one and once it ends. */
export function gameAge(match: PulseMatch): string | null {
  return match.state === 'running' && match.age ? `Age ${match.age}` : null;
}

/** myFailedMatch returns cgeLogin's newest match when CGE could not start it, or null; matches come newest first. */
export function myFailedMatch(matches: readonly PulseMatch[], cgeLogin: string | null | undefined): PulseMatch | null {
  const newest = matches.find((m) => isMatchParticipant(m, cgeLogin));
  return newest?.state === 'failed' ? newest : null;
}

/** findMyCurrentMatch returns the player's newest prepared or running Pulse match, or null when idle. */
export function findMyCurrentMatch(
  matches: readonly PulseMatch[],
  cgeLogin: string | null | undefined,
): PulseMatch | null {
  if (!cgeLogin) return null;
  return (
    matches.find((m) => (m.state === 'prepared' || m.state === 'running') && isMatchParticipant(m, cgeLogin)) ?? null
  );
}

/** formatSeatScore formats a finished seat's culture score or maps CGE negative sentinel scores / outcomes to readable labels. */
export function formatSeatScore(player: Pick<PulseMatchPlayer, 'result' | 'score'>): string {
  if (player.result === 'resigned') return ' (resigned)';
  if (player.result === 'timed_out') return ' (timed out)';
  if (player.score == null) return '';
  if (player.score === -9) return ' (resigned)';
  if (player.score < 0) return ' (timed out)';
  return ` (${player.score})`;
}

/** formatMatchResult summarizes a match's outcome, hiding scores and winners when spoilerFree is true. */
export function formatMatchResult(match: PulseMatch, spoilerFree: boolean): string {
  if (match.state === 'prepared') return 'Prepared';
  if (match.state === 'running') return 'In progress';
  if (match.state === 'cancelled') return 'Cancelled';
  if (match.state === 'failed') return 'Launch failed';
  if (spoilerFree) return 'Finished (results hidden)';
  if (match.ruling_forfeit_team != null) {
    return `Pact ruling: Team ${match.ruling_forfeit_team} forfeited`;
  }
  if (match.ruling_forfeit_player != null) {
    return `Pact ruling: ${match.ruling_forfeit_player} forfeited`;
  }
  if (match.mode === '2v2') {
    const t1 = match.team1_score ?? 0;
    const t2 = match.team2_score ?? 0;
    if (match.team_outcome === 'draw') return `Draw (${t1} – ${t2})`;
    const winner = match.team_outcome === 'team1_win' ? 'Team 1' : 'Team 2';
    return `${winner} wins (${t1} – ${t2})`;
  }
  const winner = match.players.find((p) => p.standing === 1);
  if (!winner) return 'Finished';
  return winner.score != null ? `${winner.player} won (${winner.score})` : `${winner.player} won`;
}

export const AUTO_RANKED_THRESHOLD = 10;

export type StandingsScope = 'all' | 'ranked';

/** defaultStandingsScope defaults to All players early in a season, switching to Ranked once enough players calibrate. */
export function defaultStandingsScope(calibratedCount: number): StandingsScope {
  return calibratedCount >= AUTO_RANKED_THRESHOLD ? 'ranked' : 'all';
}

/** formatRatingDelta formats a signed per-match rating change (e.g. "+18.4" or "-12.0"), or null when absent. */
export function formatRatingDelta(delta: number | null | undefined): string | null {
  if (delta == null || !Number.isFinite(delta)) return null;
  const rounded = Math.round(delta * 10) / 10;
  if (rounded > 0) return `+${rounded.toFixed(1)}`;
  return rounded.toFixed(1);
}

export type SeatTone = 'win' | 'loss' | 'draw' | 'neutral';

/** seatPlace returns the place a seat finished in a free-for-all game, or null while hidden, unfinished or in 2v2. */
export function seatPlace(match: PulseMatch, player: PulseMatchPlayer, spoilerFree: boolean): number | null {
  if (spoilerFree || match.state !== 'finished' || match.mode === '2v2') return null;
  return player.standing ?? null;
}

/** seatOutcomeTone returns the visual win/loss/draw tone for one seat, always neutral when spoilerFree or unfinished. */
export function seatOutcomeTone(match: PulseMatch, player: PulseMatchPlayer, spoilerFree: boolean): SeatTone {
  if (spoilerFree || match.state !== 'finished') return 'neutral';
  if (match.mode === '2v2') {
    if (match.ruling_forfeit_team != null && player.team != null) {
      return player.team === match.ruling_forfeit_team ? 'loss' : 'win';
    }
    if (match.team_outcome === 'draw') return 'draw';
    if (match.team_outcome === 'team1_win') return player.team === 1 ? 'win' : 'loss';
    if (match.team_outcome === 'team2_win') return player.team === 2 ? 'win' : 'loss';
    return 'neutral';
  }
  if (match.ruling_forfeit_player && match.ruling_forfeit_player.toLowerCase() === player.player.toLowerCase()) {
    return 'loss';
  }
  if (player.result === 'timed_out') return 'loss';
  if (player.standing === 1) {
    const firstCount = match.players.filter((p) => p.standing === 1).length;
    return firstCount > 1 ? 'draw' : 'win';
  }
  if (player.standing != null) return 'loss';
  return 'neutral';
}

export type PulseOnboardingStep = 'sign-in' | 'connect-cge' | 'link-member' | 'ready';

export interface PulseOnboardingState {
  needsOnboarding: boolean;
  step: PulseOnboardingStep;
  signedIn: boolean;
  cgeConnected: boolean;
  memberLinked: boolean;
  prefsReady: boolean;
}

/** pulseOnboardingState derives which setup steps a player still needs before joining TTA Pulse. */
export function pulseOnboardingState(input: {
  signedIn: boolean;
  cgeReady: boolean;
  hasCGELogin: boolean;
  memberLinked: boolean;
  hasSavedPrefs: boolean;
  queued: boolean;
}): PulseOnboardingState {
  const cgeConnected = !input.cgeReady || input.hasCGELogin;
  const prefsReady = input.hasSavedPrefs || input.queued;
  if (!input.signedIn) {
    return { needsOnboarding: true, step: 'sign-in', signedIn: false, cgeConnected: false, memberLinked: false, prefsReady: false };
  }
  if (!cgeConnected) {
    return { needsOnboarding: true, step: 'connect-cge', signedIn: true, cgeConnected: false, memberLinked: input.memberLinked, prefsReady };
  }
  if (!input.memberLinked) {
    return { needsOnboarding: true, step: 'link-member', signedIn: true, cgeConnected: true, memberLinked: false, prefsReady };
  }
  return { needsOnboarding: false, step: 'ready', signedIn: true, cgeConnected: true, memberLinked: true, prefsReady };
}

/** connectCGEHref returns the CGE OAuth URL to connect a CGE account to an already signed-in profile and return to back. */
export function connectCGEHref(apiUrl: string, back: string): string {
  const params = new URLSearchParams({ add: 'true', return: back });
  return `${apiUrl.replace(/\/+$/, '')}/v1/auth/cge?${params}`;
}
