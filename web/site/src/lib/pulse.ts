/** Client helpers and pure logic for the TTA Pulse half-hour matchmaking lobby. */
import { dateLocale, tr } from '@ttac/shared/i18n';
import type { SortColumns } from '@ttac/shared/sort';
import { parseSearch, suggest } from './leaderboard-view';
import { clockOrUtc } from '@ttac/shared/time';
import type { components } from '@ttac/shared/api';
import type { LoadState } from './waiting';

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
export type PulseBandDependency = components['schemas']['PulseBandDependency'];
export type PulseStandingRow = components['schemas']['PulseStandingRow'];
export type PulsePairStandingRow = components['schemas']['PulsePairStandingRow'];
export type MyPulsePreferences = components['schemas']['MyPulsePreferences'];
export type PulseDiscordStatus = components['schemas']['PulseDiscordStatus'];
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
    label: tr('1v1 Duel'),
    detail: tr('Head-to-head superblitz'),
    tooltip:
      tr('Head-to-head Superblitz paired by closest rating. When tied as Preferred with other modes, the matchmaker picks randomly based on pool fit and ratings.'),
  },
  {
    id: '3p',
    label: tr('3-Player'),
    detail: tr('3-player free-for-all'),
    tooltip: tr('3-player free-for-all table. Often chosen when 3 players remain so nobody is left out of the slot.'),
  },
  {
    id: '4p',
    label: tr('4-Player'),
    detail: tr('4-player free-for-all'),
    tooltip: tr('4-player free-for-all table, balanced by rating.'),
  },
  {
    id: '2v2_fixed',
    label: tr('2v2 (Fixed Partner)'),
    detail: tr('Team up with a chosen partner · no pacts'),
    tooltip:
      tr('Requires mutual selection with your partner. Pacts are forbidden in 2v2. If both of you are ready and at least one puts 2v2 (Fixed) at the same or higher tier than 1v1, the matchmaker prefers teaming you up against another fixed or random 2v2 pair.'),
  },
  {
    id: '2v2_random',
    label: tr('2v2 (Random Partner)'),
    detail: tr('Random teammate · no pacts · team culture sum wins'),
    tooltip:
      tr("Paired with a random teammate into balanced 2v2 teams. Pacts are forbidden in 2v2. Team score is the sum of both teammates' culture (exact ties draw; a timeout forfeits the team)."),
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
  if (preferred.length + fallback.length === 0) return tr('Select at least one mode as Preferred or Fallback.');
  if ((preferred.includes('2v2_fixed') || fallback.includes('2v2_fixed')) && normalizePartners(partners).length === 0) {
    return tr('Add at least one Fixed 2v2 partner, or set 2v2 (Fixed Partner) to Off.');
  }
  return null;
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
  if ([readyAt, lockAt, startsAt].some(Number.isNaN)) return { label: tr('Ready-check opens in'), remainingMs: 0, phase: 'open' };
  if (nowMs >= lockAt) {
    return { label: tr('Launching games in'), remainingMs: Math.max(0, startsAt - nowMs), phase: 'launching' };
  }
  if (nowMs >= readyAt) {
    return { label: tr('Ready-check closes in'), remainingMs: Math.max(0, lockAt - nowMs), phase: 'ready_check' };
  }
  return { label: tr('Ready-check opens in'), remainingMs: Math.max(0, readyAt - nowMs), phase: 'open' };
}

/** slotIsOver says whether slot has started by nowMs, so a page showing its countdown asks for the next one. */
export function slotIsOver(slot: Pick<PulseSlotSummary, 'starts_at'>, nowMs: number): boolean {
  const startsAt = Date.parse(slot.starts_at);
  return !Number.isNaN(startsAt) && nowMs >= startsAt;
}

/** slotClock writes the time (HH:MM) an instant falls at on zone's clocks, or nothing for an instant it cannot read. */
export function slotClock(instant: string, zone: string): string {
  return Number.isNaN(Date.parse(instant)) ? '' : clockOrUtc(zone, instant).clock;
}

/**
 * shouldRefreshLobby says whether the lobby asks for its state now: always while it is shown, and while it is hidden only
 * for a queued player not yet ready, so their ready check's pop-up sees who else has queued.
 */
export function shouldRefreshLobby(c: { hidden: boolean; queued: boolean; ready: boolean }): boolean {
  return !c.hidden || (c.queued && !c.ready);
}

/** readyCheckTag names a slot's ready-check notification by its start, the same for the push and the open tab's pop-up, so a new slot's alerts anew where a browser ignores renotify. */
export function readyCheckTag(startsAt: string): string {
  return `pulse-ready-check-${Math.floor(Date.parse(startsAt) / 1000)}`;
}

/**
 * shouldPopUpReadyCheck says whether the lobby shows the ready check as a pop-up: once a slot, while it is open, to a
 * queued player not yet ready who asked for ready checks on their devices, on a device with notifications on, when
 * someone could be matched with them. slot is the slot's start, shown the slot last shown.
 */
export function shouldPopUpReadyCheck(c: {
  potential: boolean;
  wanted: boolean;
  tabOn: boolean;
  phase: string | undefined;
  queued: boolean;
  ready: boolean;
  slot: string | null;
  shown: string | null;
}): boolean {
  return c.potential && c.wanted && c.tabOn && c.phase === 'ready_check' && c.queued && !c.ready && c.slot !== null && c.slot !== c.shown;
}

const SPEED_NAMES: Record<string, string> = {
  superBlitz: 'Superblitz',
  liveBlitz: tr('Live Blitz'),
  liveStandard: tr('Live Standard'),
  liveRelaxed: tr('Live Relaxed'),
};
const CARD_SET_NAMES: Record<string, string> = { mix: tr('Random Mix'), expansion: tr('Expansion'), rebalanced: tr('Rebalanced'), original: tr('Original') };
const RULES_NAMES: Record<string, string> = { digital: tr('Digital rules'), boardgame: tr('Boardgame rules') };

/** speedName, cardSetName and rulesName name a season's game speed, card set and rules; a value with no name is shown as it is. */
export const speedName = (v: string): string => SPEED_NAMES[v] ?? v;
export const cardSetName = (v: string): string => CARD_SET_NAMES[v] ?? v;
export const rulesName = (v: string): string => RULES_NAMES[v] ?? v;

/** seasonTerms writes a season's speed, card set and rules as one line, such as "Superblitz · Random Mix · Digital rules". */
export function seasonTerms(season: { speed: string; card_set: string; rules: string }): string {
  return [speedName(season.speed), cardSetName(season.card_set), rulesName(season.rules)].join(' · ');
}

/** bandPlace says where score falls in the band lo to hi, as a percentage along it; a score outside it is at that end, and says which. */
export function bandPlace(score: number, lo: number, hi: number): { at: number; outside: 'below' | 'above' | null } {
  if (hi <= lo) return { at: 50, outside: null };
  if (score < lo) return { at: 0, outside: 'below' };
  if (score > hi) return { at: 100, outside: 'above' };
  return { at: Math.round(((score - lo) / (hi - lo)) * 100), outside: null };
}

/** modeLabel returns the human-readable label for a PulsePreferenceMode. */
export function modeLabel(id: PulsePreferenceMode): string {
  return PULSE_MODES.find((m) => m.id === id)?.label ?? id;
}

/** STAY_QUEUED_HELP explains the choice to stay in the queue, wherever it is offered. */
export const STAY_QUEUED_HELP =
  tr('If no game forms for you in a slot you were ready for, you are queued for the next one. Missing a ready check still takes you out of the queue.');

/** summarizePulseOptions formats a compact one-line summary of selected modes and fixed partners. */
export function summarizePulseOptions(
  preferred: readonly PulsePreferenceMode[],
  fallback: readonly PulsePreferenceMode[],
  partners: string | readonly string[],
): string {
  const parts: string[] = [];
  if (preferred.length > 0) parts.push(tr('Preferred: {modes}', { modes: preferred.map(modeLabel).join(', ') }));
  if (fallback.length > 0) parts.push(tr('Fallback: {modes}', { modes: fallback.map(modeLabel).join(', ') }));
  const list = normalizePartners(partners);
  if ((preferred.includes('2v2_fixed') || fallback.includes('2v2_fixed')) && list.length > 0) {
    parts.push(`${list.length === 1 ? tr('Partner') : tr('Partners')}: ${list.join(' → ')}`);
  }
  return parts.join(' · ');
}

/** readError returns the API's error message from a failed response, or its status. */
export async function readError(res: Response): Promise<string> {
  try {
    const data = (await res.json()) as { error?: string };
    if (typeof data.error === 'string' && data.error !== '') return data.error;
  } catch {
    // Fall back to HTTP status text when body is not JSON.
  }
  return tr('Request failed ({status})', { status: res.status });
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

/** PulseQueueError carries the HTTP status from joining the Pulse queue so the UI can handle confirmation refusals. */
export class PulseQueueError extends Error {
  readonly status: number;
  readonly oneAccountRequired: boolean;
  readonly timeoutWarningRequired: boolean;

  constructor(message: string, status: number) {
    super(message);
    this.name = 'PulseQueueError';
    this.status = status;
    this.oneAccountRequired = status === 409 && /one-account rule/i.test(message);
    this.timeoutWarningRequired = status === 409 && /timeout warning/i.test(message);
  }
}

/** isOneAccountRequiredError reports whether a queue error means the player must confirm the one-account rule. */
export function isOneAccountRequiredError(err: unknown): boolean {
  return err instanceof PulseQueueError && err.oneAccountRequired;
}

/** isTimeoutWarningRequiredError reports whether a queue error means the player must acknowledge the timeout warning. */
export function isTimeoutWarningRequiredError(err: unknown): boolean {
  return err instanceof PulseQueueError && err.timeoutWarningRequired;
}

export async function saveMyPulseQueue(
  apiUrl: string,
  modes: readonly PulsePreferenceMode[],
  fallbackModes: readonly PulsePreferenceMode[],
  partners: string | readonly string[],
  autoRequeue = false,
  confirmOneAccount = false,
  acknowledgeTimeoutWarning = false,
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
      ...(confirmOneAccount ? { confirm_one_account: true } : {}),
      ...(acknowledgeTimeoutWarning ? { acknowledge_timeout_warning: true } : {}),
    }),
  });
  if (!res.ok) throw new PulseQueueError(await readError(res), res.status);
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

/** alertsKept is what to save to change how the player hears of ready checks and blitz games by change, keeping their saved queue options (the defaults, one 1v1 mode, when none are saved). */
export function alertsKept(saved: MyPulsePreferences | null, change: { notifyDiscord?: boolean; notifyPush?: boolean }) {
  const queued = saved !== null && (saved.modes.length > 0 || saved.fallback_modes.length > 0);
  return {
    modes: queued ? saved.modes : (['1v1'] as PulsePreferenceMode[]),
    fallbackModes: queued ? saved.fallback_modes : [],
    partners: queued ? normalizePartners(saved.partners?.length ? saved.partners : saved.partner) : [],
    choices: {
      autoRequeue: Boolean(saved?.auto_requeue),
      notifyDiscord: change.notifyDiscord ?? Boolean(saved?.notify_discord),
      notifyPush: change.notifyPush ?? Boolean(saved?.notify_push),
    },
  };
}

/** saveMyPulseAlerts saves change to how the player hears of ready checks and blitz games, as alertsKept, and returns what was saved. */
export async function saveMyPulseAlerts(apiUrl: string, change: { notifyDiscord?: boolean; notifyPush?: boolean }): Promise<MyPulsePreferences> {
  const k = alertsKept(await fetchMyPulsePreferences(apiUrl), change);
  return saveMyPulsePreferences(apiUrl, k.modes, k.fallbackModes, k.partners, k.choices);
}

export async function saveMyPulsePreferences(
  apiUrl: string,
  modes: readonly PulsePreferenceMode[],
  fallbackModes: readonly PulsePreferenceMode[],
  partners: string | readonly string[],
  choices: { autoRequeue: boolean; notifyDiscord: boolean; notifyPush: boolean },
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
      auto_requeue: choices.autoRequeue,
      notify_discord: choices.notifyDiscord,
      notify_push: choices.notifyPush,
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

/** fetchMyPulseDiscord asks where the signed-in member stands with the official TTA Discord; unavailable when the API cannot say. */
export async function fetchMyPulseDiscord(apiUrl: string): Promise<PulseDiscordStatus> {
  const res = await fetch(`${apiUrl}/v1/me/pulse/discord`, { credentials: 'include', cache: 'no-store' });
  if (!res.ok) return { state: 'unavailable' };
  return (await res.json()) as PulseDiscordStatus;
}

/** DiscordChoice is what the Discord option shows: whether it can be turned on, a note, and where to go to make it so. */
export interface DiscordChoice {
  canTick: boolean;
  note: string;
  link: 'discord' | 'sign-in' | null;
}

/** discordChoice says what the Discord option shows for a member's status: only a member of the server can turn it on. */
export function discordChoice(status: PulseDiscordStatus): DiscordChoice {
  const server = status.server ?? 'the TTA Discord';
  switch (status.state) {
    case 'member':
      return { canTick: true, note: tr('You are a member of {server}.', { server }), link: null };
    case 'not-member':
      return { canTick: false, note: tr('Join {server} on Discord to get ready checks there.', { server }), link: 'discord' };
    case 'no-login':
      return { canTick: false, note: tr('Add Discord under Ways in to get ready checks there.'), link: 'sign-in' };
    case 'off':
      return { canTick: false, note: tr('Ready checks are not sent on Discord from this site.'), link: null };
  }
  return { canTick: false, note: tr('Discord is not answering just now, so we cannot check. Try again later.'), link: null };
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

export const PULSE_MATCHES_PER_PAGE = 20;

export interface ParsedPlayerFilter {
  players: string[];
  matchAll: boolean;
}

/**
 * parsePlayerFilter parses a player filter box: commas match any listed player ("Alice, Bob"),
 * while "+" or the word "and" match all listed players in the same game ("Alice + Bob", "Alice and Bob").
 */
export function parsePlayerFilter(input: string): ParsedPlayerFilter {
  const trimmed = input.trim();
  if (trimmed === '') return { players: [], matchAll: false };
  const matchAll = /\+|\s+and\s+/i.test(trimmed);
  const parts = matchAll ? trimmed.split(/\s*\+\s*|\s+and\s+/i) : trimmed.split(/,/);
  const seen = new Set<string>();
  const players: string[] = [];
  for (const part of parts) {
    const name = part.trim();
    if (!name) continue;
    const key = name.toLowerCase();
    if (seen.has(key)) continue;
    seen.add(key);
    players.push(name);
    if (players.length >= 6) break;
  }
  return { players, matchAll };
}

/** splitPulseFilterTrailing splits input into the prefix (ending at the last separator) and the active trailing player query. */
export function splitPulseFilterTrailing(input: string): { prefix: string; query: string } {
  const re = /(,|\+|\s+and\s+)/gi;
  let lastEnd = 0;
  let match: RegExpExecArray | null;
  while ((match = re.exec(input)) !== null) {
    lastEnd = match.index + match[0].length;
  }
  const prefix = input.slice(0, lastEnd);
  const rawQuery = input.slice(lastEnd);
  const leadingSpace = rawQuery.match(/^\s*/)?.[0] ?? '';
  return { prefix: prefix + leadingSpace, query: rawQuery.trim() };
}

/**
 * resolvePulsePlayerFilter parses the filter input and expands partial tokens against knownNames
 * so partial typing immediately shows matching players' games (ANY expands up to 6 matches; ALL resolves exact or unique match).
 */
export function resolvePulsePlayerFilter(
  input: string,
  knownNames: readonly string[],
): ParsedPlayerFilter {
  const parsed = parsePlayerFilter(input);
  if (parsed.players.length === 0 || knownNames.length === 0) return parsed;
  const byLower = new Map<string, string>();
  for (const name of knownNames) {
    const key = name.toLowerCase();
    if (!byLower.has(key)) byLower.set(key, name);
  }
  const seen = new Set<string>();
  const resolved: string[] = [];
  const add = (name: string) => {
    const key = name.toLowerCase();
    if (seen.has(key) || resolved.length >= 6) return;
    seen.add(key);
    resolved.push(name);
  };
  for (const token of parsed.players) {
    const exact = byLower.get(token.toLowerCase());
    if (exact !== undefined) {
      add(exact);
      continue;
    }
    const matches = suggest(
      knownNames.map((name) => ({ name })),
      token,
    );
    if (matches.length === 0) {
      add(token);
      continue;
    }
    if (parsed.matchAll) {
      add(matches.length === 1 ? matches[0].name : token);
    } else {
      for (const m of matches) add(m.name);
    }
  }
  return { players: resolved, matchAll: parsed.matchAll };
}

export interface PulseMatchPageResult {
  matches: PulseMatch[];
  total: number;
  page: number;
  pages: number;
}

export interface PulseMatchQuery {
  season?: string;
  mode?: PulseMatchMode | 'all';
  state?: PulseMatch['state'];
  withVideo?: boolean;
  /** Opens the page holding this match, over page. */
  game?: number | null;
  players?: readonly string[];
  matchAll?: boolean;
  page?: number;
  limit?: number;
}

/** nextLoadOnError keeps already-rendered data visible when a background refresh fails for the same view. */
export function nextLoadOnError(current: LoadState, message: string, hasCurrentData = current.kind === 'ready'): LoadState {
  if (hasCurrentData && current.kind === 'ready') return current;
  return { kind: 'error', message };
}

/** pulseMatchesQueryParams serializes a match query into a stable URL query string. */
export function pulseMatchesQueryParams(query: PulseMatchQuery = {}): string {
  const params = new URLSearchParams();
  if (query.season) params.set('season', query.season);
  if (query.mode && query.mode !== 'all') params.set('mode', query.mode);
  if (query.state) params.set('state', query.state);
  if (query.withVideo) params.set('with_video', 'true');
  if (query.game != null) params.set('game', String(query.game));
  if (query.players && query.players.length > 0) {
    let hasPlayer = false;
    for (const p of query.players) {
      const name = p.trim();
      if (name) {
        params.append('player', name);
        hasPlayer = true;
      }
    }
    if (hasPlayer && query.matchAll) params.set('match_all', 'true');
  }
  if (query.page != null && query.page > 1) params.set('page', String(query.page));
  if (query.limit != null && query.limit > 0) params.set('limit', String(query.limit));
  return params.toString();
}

/** fetchPulseMatchesQuery fetches a page of Pulse matches using an already-serialized query string. */
export async function fetchPulseMatchesQuery(
  apiUrl: string,
  qs: string,
  fallbackPage = 1,
): Promise<PulseMatchPageResult> {
  const res = await fetch(`${apiUrl}/v1/pulse/matches${qs ? `?${qs}` : ''}`, { cache: 'no-store' });
  if (!res.ok) throw new Error(await readError(res));
  const data = (await res.json()) as Partial<PulseMatchPageResult> & { matches: PulseMatch[] };
  return {
    matches: data.matches,
    total: data.total ?? data.matches.length,
    page: data.page ?? fallbackPage,
    pages: data.pages ?? 1,
  };
}

/** fetchPulseMatchesPage returns a filtered, paginated page of Pulse matches. */
export async function fetchPulseMatchesPage(
  apiUrl: string,
  query: PulseMatchQuery = {},
): Promise<PulseMatchPageResult> {
  return fetchPulseMatchesQuery(apiUrl, pulseMatchesQueryParams(query), query.page ?? 1);
}

export async function fetchPulseMatches(
  apiUrl: string,
  season?: string,
  mode?: PulseMatchMode | 'all',
  limit?: number,
): Promise<PulseMatch[]> {
  const res = await fetchPulseMatchesPage(apiUrl, { season, mode, limit });
  return res.matches;
}

/** PulseSeasonList is every Pulse season, newest first, and who has finished a match in any. */
export type PulseSeasonList = components['schemas']['PulseSeasonList'];

/** fetchPulseSeasons fetches the Pulse seasons, newest first. */
export async function fetchPulseSeasons(apiUrl: string): Promise<PulseSeasonInfo[]> {
  return (await fetchPulseSeasonList(apiUrl)).seasons;
}

/** defaultPulseSeasonSlug chooses the active season, else the most recently started season, else the first entry. */
export function defaultPulseSeasonSlug(
  seasons: readonly Pick<PulseSeasonInfo, 'slug' | 'starts_at' | 'ends_at'>[],
  nowMs: number = Date.now(),
): string {
  if (seasons.length === 0) return '';
  const active = seasons.find((s) => {
    const start = Date.parse(s.starts_at);
    const end = Date.parse(s.ends_at);
    return start <= nowMs && nowMs < end;
  });
  if (active) return active.slug;
  const started = seasons.find((s) => Date.parse(s.starts_at) <= nowMs);
  return started?.slug ?? seasons[0].slug;
}

/** fetchPulseSeasonList fetches the Pulse seasons and players. */
export async function fetchPulseSeasonList(apiUrl: string): Promise<PulseSeasonList> {
  const res = await fetch(`${apiUrl}/v1/pulse/seasons`);
  if (!res.ok) throw new Error(await readError(res));
  return (await res.json()) as PulseSeasonList;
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


/** pactSuspects lists the players of match a report may name: everyone but the one reporting, at seat. */
export function pactSuspects(match: PulseMatch, seat: number | null): string[] {
  return match.players.filter((p) => p.seat !== seat).map((p) => p.player);
}

/** mySeatIn returns the member's seat in the match with matchId, or null when they did not play it. */
export function mySeatIn(mine: Pick<MyPulseQueue, 'my_seats'> | null, matchId: number): number | null {
  return mine?.my_seats?.find((s) => s.match_id === matchId)?.seat ?? null;
}

/** gameAge names the Age a running game is in, such as "Age II", or null before CGE reports one and once it ends. */
export function gameAge(match: PulseMatch): string | null {
  return match.state === 'running' && match.age ? tr('Age {age}', { age: match.age }) : null;
}


/** myCurrentMatch returns the member's newest match while it is being launched or played, or null. */
export function myCurrentMatch(mine: Pick<MyPulseQueue, 'latest_match'> | null): PulseMatch | null {
  const m = mine?.latest_match;
  return m !== undefined && (m.state === 'prepared' || m.state === 'running') ? m : null;
}

/** myFailedMatch returns the member's newest match when CGE could not start it, or null. */
export function myFailedMatch(mine: Pick<MyPulseQueue, 'latest_match'> | null): PulseMatch | null {
  const m = mine?.latest_match;
  return m?.state === 'failed' ? m : null;
}

/** pulseFailureNotice returns the player-facing explanation for a failed Pulse match launch. */
export function pulseFailureNotice(match: Pick<PulseMatch, 'mode' | 'failure_code'>): string {
  if (match.failure_code === 'expansion_missing') {
    return tr('CGE could not start your {mode} game because a player is missing the New Leaders & Wonders expansion required for this season. It does not count for anyone.', { mode: match.mode });
  }
  if (match.failure_code === 'player_not_linked') {
    return tr('CGE could not start your {mode} game because a player account is not approved for managed games. It does not count for anyone.', { mode: match.mode });
  }
  if (match.failure_code === 'timeout') {
    return tr('CGE did not start your {mode} game within 5 minutes, so it was cancelled and does not count for anyone. You can join the next slot.', { mode: match.mode });
  }
  return tr('CGE could not start your {mode} game, so it does not count for anyone. You can join the next slot.', { mode: match.mode });
}

/** pulseCGEBlockMessage explains why a member's queue is paused for the active Pulse season, or null when allowed. */
export function pulseCGEBlockMessage(reason: string | null | undefined): string | null {
  if (!reason) return null;
  if (reason === 'expansion_missing') {
    return tr("This season uses the New Leaders & Wonders expansion, and CGE says your account doesn't own it. Once you have it, check again: CGE sends you straight back here.");
  }
  if (reason === 'cge_not_connected') return tr('Connect your CGE account to play: Pulse plays as your CGE account.');
  if (reason === 'expansion_unchecked') {
    return tr("This season uses the New Leaders & Wonders expansion, and CGE hasn't told us whether you own it. Check with CGE to play: it sends you straight back here.");
  }
  if (reason === 'player_not_linked') {
    return tr('Your queue is paused because CGE did not allow seating your account. Reconnect your CGE account in Account Settings, then reach out to an admin to re-enable Pulse.');
  }
  return tr('Reload this page first: it may be out of date. If you still see this, CGE could not launch a game for your account ({reason}): reach out to an admin and we will help get you back in.', { reason });
}

/** formatSeatScore formats a finished seat's culture score or maps CGE negative sentinel scores / outcomes to readable labels. */
export function formatSeatScore(player: Pick<PulseMatchPlayer, 'result' | 'score'>): string {
  if (player.result === 'resigned') return ' (resigned)';
  if (player.result === 'timed_out') return ` ${tr('(timed out)')}`;
  if (player.score == null) return '';
  if (player.score === -9) return ' (resigned)';
  if (player.score < 0) return ` ${tr('(timed out)')}`;
  return ` (${player.score})`;
}

/** formatMatchResult summarizes a match's outcome, hiding scores and winners when spoilerFree is true. */
export function formatMatchResult(match: PulseMatch, spoilerFree: boolean): string {
  if (match.state === 'prepared') return tr('Prepared');
  if (match.state === 'running') return tr('In progress');
  if (match.state === 'cancelled') return tr('Cancelled');
  if (match.state === 'failed') {
    if (match.failure_code === 'expansion_missing') return tr('Launch failed — missing expansion');
    if (match.failure_code === 'player_not_linked') return tr('Launch failed — CGE account not linked');
    if (match.failure_code === 'timeout') return tr('Launch failed — timed out');
    return tr('Launch failed');
  }
  if (spoilerFree) return tr('Finished (results hidden)');
  if (match.ruling_forfeit_team != null) {
    return tr('Pact ruling: Team {team} forfeited', { team: match.ruling_forfeit_team });
  }
  if (match.ruling_forfeit_player != null) {
    return tr('Pact ruling: {player} forfeited', { player: match.ruling_forfeit_player });
  }
  if (match.mode === '2v2') {
    const t1 = match.team1_score ?? 0;
    const t2 = match.team2_score ?? 0;
    if (match.team_outcome === 'draw') return tr('Draw ({score})', { score: `${t1} – ${t2}` });
    const winner = match.team_outcome === 'team1_win' ? tr('Team 1') : tr('Team 2');
    return tr('{winner} wins ({score})', { winner, score: `${t1} – ${t2}` });
  }
  const winners = match.players.filter((p) => p.place === 1);
  if (winners.length !== 1) return tr('Finished');
  const winner = winners[0];
  return winner.result === 'finished' && winner.score != null ? tr('{player} won ({score})', { player: winner.player, score: winner.score }) : tr('{player} won', { player: winner.player });
}

/** DEFAULT_PULSE_LEADERBOARD_MODE is the mode tab shown when the Pulse leaderboard opens. */
export const DEFAULT_PULSE_LEADERBOARD_MODE: PulseLeaderboardMode = '1v1';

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
  return player.place ?? null;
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
  if (player.place === 1) {
    const firstCount = match.players.filter((p) => p.place === 1).length;
    return firstCount > 1 ? 'draw' : 'win';
  }
  if (player.place != null) return 'loss';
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

export type PulseQueueVisualState = 'idle' | 'queued' | 'ready_check' | 'ready' | 'launching';

export interface PulseQueueStatus {
  state: PulseQueueVisualState;
  title: string;
  detail: string;
  active: boolean;
}

/** pulseQueueStatus describes the prominent queue banner state, headline and helper line for the next Pulse slot. */
export function pulseQueueStatus(input: {
  queued: boolean;
  ready: boolean;
  phase: PulseSlotSummary['phase'] | undefined;
  partnerWaiting: boolean;
  slotTime: string;
}): PulseQueueStatus {
  const slot = input.slotTime === '' ? tr('the next slot') : tr('the {time} slot', { time: input.slotTime });
  if (!input.queued) {
    return {
      state: 'idle',
      title: tr('Not in the queue'),
      detail: tr('Join below to play in {slot}', { slot }),
      active: false,
    };
  }
  if (input.phase === 'launching') {
    return {
      state: 'launching',
      title: tr('Launching games'),
      detail: tr('Watch for your table in the TTA app'),
      active: true,
    };
  }
  if (input.ready) {
    return {
      state: 'ready',
      title: tr('Locked in & ready'),
      detail: tr('Your game will launch automatically in the TTA app'),
      active: true,
    };
  }
  if (input.phase === 'ready_check') {
    return {
      state: 'ready_check',
      title: tr('Ready check open'),
      detail: tr('Confirm below before the window closes'),
      active: true,
    };
  }
  return {
    state: 'queued',
    title: tr("You're in the queue"),
    detail: input.partnerWaiting
      ? tr('Waiting for a mutual 2v2 partner for {slot}', { slot })
      : tr('Searching for players for {slot}', { slot }),
    active: true,
  };
}

export const SITOUT_NOTICE_MUTED_KEY = 'pulse.sitoutNotice.muted';
export const SITOUT_NOTICE_SEEN_KEY = 'pulse.sitoutNotice.seenAt';
export const LAUNCH_FAILURE_SEEN_KEY = 'pulse.launchFailure.seen';

export interface PulseLaunchModal {
  kind: 'blocked' | 'failed';
  key: string;
  reason: string | null;
  mode?: PulseMatchMode;
}

/** pulseBlockAction is what a member does about why they may not play: check with CGE, or reload a page that does not know the reason; null when the note says it all. */
export function pulseBlockAction(reason: string | null | undefined): 'check' | 'check-again' | 'reload' | null {
  if (!reason || reason === 'cge_not_connected' || reason === 'player_not_linked') return null;
  if (reason === 'expansion_missing') return 'check-again';
  return reason === 'expansion_unchecked' ? 'check' : 'reload';
}

/** pulseLaunchModal returns the unseen modal notice for a paused account or failed latest match, or null. */
export function pulseLaunchModal(
  mine: Pick<MyPulseQueue, 'cge_block_reason' | 'latest_match'> | null,
  storage: NoticeStorage | null,
): PulseLaunchModal | null {
  if (mine === null) return null;
  // The note above the queue is enough for a reason that has stopped no game.
  if (mine.cge_block_reason && mine.latest_match?.failure_code !== mine.cge_block_reason) return null;
  if (mine.cge_block_reason) {
    const key = `blocked:${mine.cge_block_reason}:${mine.latest_match?.match_id ?? 0}`;
    if (storage?.getItem(LAUNCH_FAILURE_SEEN_KEY) === key) return null;
    return { kind: 'blocked', key, reason: mine.cge_block_reason };
  }
  if (mine.latest_match?.state === 'failed') {
    const key = `failed:${mine.latest_match.match_id}`;
    if (storage?.getItem(LAUNCH_FAILURE_SEEN_KEY) === key) return null;
    return {
      kind: 'failed',
      key,
      reason: mine.latest_match.failure_code ?? null,
      mode: mine.latest_match.mode,
    };
  }
  return null;
}

/** dismissLaunchFailureModal records that the player has closed the given launch-failure modal. */
export function dismissLaunchFailureModal(key: string, storage: NoticeStorage | null): void {
  if (storage === null) return;
  storage.setItem(LAUNCH_FAILURE_SEEN_KEY, key);
}

/** Minimal key-value storage subset used for persisting sit-out modal dismissal. */
export interface NoticeStorage {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
}

/** needsOneAccountConfirmation reports whether a signed-in player must confirm the one-account rule before queuing. */
export function needsOneAccountConfirmation(
  mine: Pick<MyPulseQueue, 'one_account_confirmed'> | null,
): boolean {
  return mine !== null && mine.one_account_confirmed !== true;
}

/** needsTimeoutWarningConfirmation reports whether a flagged player must acknowledge the timeout warning before entering a slot. */
export function needsTimeoutWarningConfirmation(
  mine: Pick<MyPulseQueue, 'queued' | 'timeout_low_priority'> | null,
): boolean {
  return mine !== null && !mine.queued && mine.timeout_low_priority === true;
}

/** shouldShowSitoutNotice returns true when a member has recent sit-out priority not yet dismissed or muted. */
export function shouldShowSitoutNotice(
  mine: Pick<MyPulseQueue, 'sitout_priority' | 'last_sitout_at' | 'timeout_low_priority'> | null,
  storage: NoticeStorage | null,
): boolean {
  if (mine === null || mine.timeout_low_priority === true || (mine.sitout_priority ?? 0) <= 0 || !mine.last_sitout_at) return false;
  if (storage === null) return true;
  if (storage.getItem(SITOUT_NOTICE_MUTED_KEY) === '1') return false;
  return storage.getItem(SITOUT_NOTICE_SEEN_KEY) !== mine.last_sitout_at;
}

/** dismissSitoutNotice marks the sit-out timestamp seen and optionally mutes future notices. */
export function dismissSitoutNotice(lastSitoutAt: string, dontShowAgain: boolean, storage: NoticeStorage | null): void {
  if (storage === null) return;
  storage.setItem(SITOUT_NOTICE_SEEN_KEY, lastSitoutAt);
  if (dontShowAgain) {
    storage.setItem(SITOUT_NOTICE_MUTED_KEY, '1');
  }
}

export interface SitoutInlineNotice {
  title: string;
  body: string;
}

/** sitoutInlineNotice returns compact lobby-card copy while the player holds active sit-out priority, or null. */
export function sitoutInlineNotice(
  mine: Pick<MyPulseQueue, 'sitout_priority' | 'last_sitout_at' | 'timeout_low_priority'> | null,
): SitoutInlineNotice | null {
  if (mine?.timeout_low_priority === true) return null;
  const count = mine?.sitout_priority ?? 0;
  if (count <= 0 || !mine?.last_sitout_at) return null;
  return {
    title:
      count > 1
        ? tr('Missed {count} slots in a row — priority active', { count })
        : tr('Missed the last slot — priority active'),
    body: tr("We couldn't fit everyone into a game last slot, so you automatically have priority for your next slot once you confirm ready."),
  };
}

export interface PulseDayGroup {
  key: string;
  label: string;
  matches: PulseMatch[];
}

function dayKeyInZone(instant: Date, zone: string): string {
  try {
    return new Intl.DateTimeFormat('en-CA', { timeZone: zone, year: 'numeric', month: '2-digit', day: '2-digit' }).format(instant);
  } catch {
    return instant.toISOString().slice(0, 10);
  }
}

function formatDayLabel(key: string, instant: Date, zone: string, todayKey: string, yesterdayKey: string): string {
  if (key === todayKey) return 'Today';
  if (key === yesterdayKey) return 'Yesterday';
  try {
    return new Intl.DateTimeFormat(undefined, {
      timeZone: zone,
      weekday: 'short',
      month: 'short',
      day: 'numeric',
      year: 'numeric',
    }).format(instant);
  } catch {
    return key;
  }
}

/** groupMatchesByDay groups ordered matches by local calendar day in zone, labelling Today and Yesterday. */
export function groupMatchesByDay(
  matches: readonly PulseMatch[],
  zone: string,
  nowMs: number = Date.now(),
): PulseDayGroup[] {
  const todayKey = dayKeyInZone(new Date(nowMs), zone);
  const yesterdayKey = dayKeyInZone(new Date(nowMs - 86_400_000), zone);
  const groups: PulseDayGroup[] = [];
  for (const m of matches) {
    const raw = m.finished_at ?? m.created_at;
    const parsed = new Date(raw);
    const key = Number.isNaN(parsed.getTime()) ? 'unknown' : dayKeyInZone(parsed, zone);
    const last = groups[groups.length - 1];
    if (last && last.key === key) {
      last.matches.push(m);
    } else {
      const label =
        key === 'unknown' ? 'Date unknown' : formatDayLabel(key, parsed, zone, todayKey, yesterdayKey);
      groups.push({ key, label, matches: [m] });
    }
  }
  return groups;
}

/** calibrationBadge formats a provisional player's or pair's calibration badge, appending * when a per-opponent cap applies. */
export function calibrationBadge(credits: number, target: number, maxPerOpp: number): string {
  return maxPerOpp > 0 ? `${credits}/${target}*` : `${credits}/${target}`;
}

/** calibrationTooltip explains a provisional player's or opposing pair's calibration progress and opponent-variety rule. */
export function calibrationTooltip(
  credits: number,
  target: number,
  opponents: number,
  maxPerOpp: number,
  isPair = false,
): string {
  if (maxPerOpp <= 0) {
    return tr('Uncalibrated — {credits}/{target} calibration games played.', { credits, target });
  }
  const minOpp = Math.ceil(target / maxPerOpp);
  if (isPair) {
    return opponents === 1
      ? tr(
          'Uncalibrated — {credits}/{target} calibration credits across 1 opposing pair. At most {cap} games per opposing pair count (at least {minOpp} opposing pairs needed).',
          { credits, target, cap: maxPerOpp, minOpp },
        )
      : tr(
          'Uncalibrated — {credits}/{target} calibration credits across {opponents} opposing pairs. At most {cap} games per opposing pair count (at least {minOpp} opposing pairs needed).',
          { credits, target, opponents, cap: maxPerOpp, minOpp },
        );
  }
  return opponents === 1
    ? tr(
        'Uncalibrated — {credits}/{target} calibration credits across 1 opponent. At most {cap} games per opponent count (at least {minOpp} opponents needed).',
        { credits, target, cap: maxPerOpp, minOpp },
      )
    : tr(
        'Uncalibrated — {credits}/{target} calibration credits across {opponents} opponents. At most {cap} games per opponent count (at least {minOpp} opponents needed).',
        { credits, target, opponents, cap: maxPerOpp, minOpp },
      );
}

function formatSigned(v: number): string {
  const rounded = Math.round(v);
  if (rounded > 0) return `+${rounded}`;
  if (rounded < 0) return `−${Math.abs(rounded)}`;
  return '0';
}

interface OverallModeFields {
  mode_bonus: number;
  mode_primary?: '1v1' | '3p' | '4p' | null;
  mode_1v1_score?: number | null;
  mode_3p_score?: number | null;
  mode_4p_score?: number | null;
  mode_1v1_uplift?: number | null;
  mode_3p_uplift?: number | null;
  mode_4p_uplift?: number | null;
}

/** formatModeBonus formats a player's signed Overall secondary-mode adjustment, or — when only one format was played. */
export function formatModeBonus(row: OverallModeFields): string {
  const played =
    (row.mode_1v1_score != null ? 1 : 0) +
    (row.mode_3p_score != null ? 1 : 0) +
    (row.mode_4p_score != null ? 1 : 0);
  if (played <= 1) return '—';
  return formatSigned(row.mode_bonus);
}

function formatOverallPart(
  mode: '1v1' | '3p' | '4p',
  primary: '1v1' | '3p' | '4p' | null | undefined,
  score: number | null | undefined,
  uplift: number | null | undefined,
): string {
  if (score == null) return '—';
  if (primary === mode) return `${score.toFixed(0)} (base)`;
  return `${score.toFixed(0)} [${formatSigned(uplift ?? 0)}]`;
}

/** overallModesTooltip explains a player's independent-stream Overall adjustment across 1v1, 3p, and 4p. */
export function overallModesTooltip(row: OverallModeFields): string {
  return tr(
    'Overall mode adjustment: {total} (1v1: {m1} · 3p: {m3} · 4p: {m4}). Strongest format sets your base; other formats add 7% above 900 (ramped to calibration).',
    {
      total: formatSigned(row.mode_bonus),
      m1: formatOverallPart('1v1', row.mode_primary, row.mode_1v1_score, row.mode_1v1_uplift),
      m3: formatOverallPart('3p', row.mode_primary, row.mode_3p_score, row.mode_3p_uplift),
      m4: formatOverallPart('4p', row.mode_primary, row.mode_4p_score, row.mode_4p_uplift),
    },
  );
}

export interface RecordColumnHeading {
  main: string;
  sub?: string;
}

/** recordColumnHeading returns the standings record column heading parts (placements for 3p/4p, W–L with subscript d otherwise). */
export function recordColumnHeading(mode: PulseLeaderboardMode): RecordColumnHeading {
  if (mode === '3p') return { main: '1st–2nd–3rd' };
  if (mode === '4p') return { main: '1st–2nd–3rd–4th' };
  return { main: 'W–L', sub: 'd' };
}

export type StandingRecord =
  | { kind: 'placements'; counts: readonly number[] }
  | { kind: 'wld'; wins: number; losses: number; draws: number };

/** standingRecord extracts structured placements for 3p/4p when present, or W–L plus draws otherwise. */
export function standingRecord(
  mode: PulseLeaderboardMode,
  row: { wins: number; draws: number; losses: number; placements?: readonly number[] },
): StandingRecord {
  if (mode === '3p' && row.placements?.length === 3) {
    return { kind: 'placements', counts: row.placements };
  }
  if (mode === '4p' && row.placements?.length === 4) {
    return { kind: 'placements', counts: row.placements };
  }
  return { kind: 'wld', wins: row.wins, losses: row.losses, draws: row.draws };
}

/** formatStandingRecord formats finishing placements for 3p/4p when present, or W–L with optional (Nd) draws otherwise. */
export function formatStandingRecord(
  mode: PulseLeaderboardMode,
  row: { wins: number; draws: number; losses: number; placements?: readonly number[] },
): string {
  const rec = standingRecord(mode, row);
  if (rec.kind === 'placements') return rec.counts.join('–');
  return rec.draws > 0 ? `${rec.wins}–${rec.losses} (${rec.draws}d)` : `${rec.wins}–${rec.losses}`;
}

/** standingWinRateValue returns effective win percentage ((W + 0.5·D) / games * 100), or null when zero games. */
export function standingWinRateValue(row: { wins: number; draws: number; games: number }): number | null {
  if (row.games <= 0) return null;
  return ((row.wins + 0.5 * row.draws) / row.games) * 100;
}

/** formatWinRate returns effective win percentage ((W + 0.5·D) / games) to one decimal, or — when zero games. */
export function formatWinRate(row: { wins: number; draws: number; games: number }): string {
  const value = standingWinRateValue(row);
  return value === null ? '—' : `${value.toFixed(1)}%`;
}

/** decayTooltip describes how much inactivity decay is included in a player's conservative rating, or undefined if none. */
export function decayTooltip(tier: number, penalty: number): string | undefined {
  if (tier <= 0 || penalty <= 0) return undefined;
  return tr('Includes −{penalty} inactivity decay (Tier {tier}).', {
    penalty: Math.round(penalty),
    tier,
  });
}

/** shieldTooltip explains a player's or fixed pair's current Upset Shield meter. */
export function shieldTooltip(charges: number, max = 10): string {
  return tr(
    'Upset Shield {charges}/{max}: earned from heavy-favorite wins (E ≥ 90%) alongside your normal rating gain, spent up to 5 at a time to soften upset losses by 10% per charge (up to 50%). Charges add no bonus rating points.',
    { charges, max },
  );
}

/** shieldDeltaBadge formats a match's Upset Shield charge change, or null when unchanged. */
export function shieldDeltaBadge(delta: number | null | undefined): string | null {
  if (delta == null || !Number.isFinite(delta) || delta === 0) return null;
  const n = Math.round(delta);
  if (n > 0) return `+${n}🛡`;
  return `−${Math.abs(n)}🛡`;
}

/** shieldDeltaTooltip explains why a match added or spent Upset Shield charges. */
export function shieldDeltaTooltip(
  delta: number | null | undefined,
  after: number | null | undefined,
  max = 10,
): string | undefined {
  if (delta == null || !Number.isFinite(delta) || delta === 0) return undefined;
  const n = Math.round(delta);
  const remaining = after ?? 0;
  if (n > 0) {
    return tr('Heavy-favorite win: +{delta} Upset Shield ({after}/{max}).', {
      delta: n,
      after: remaining,
      max,
    });
  }
  const spent = Math.abs(n);
  return tr('Upset Shield absorbed {pct}% of this upset loss; {spent} {unit} spent ({after}/{max} left).', {
    pct: spent * 10,
    spent,
    unit: spent === 1 ? tr('charge') : tr('charges'),
    after: remaining,
    max,
  });
}

/** ratingBandTooltip summarizes current score, projected delta bounds, seal-now preview, and any uncalibrated opponents the band depends on. */
export function ratingBandTooltip(
  score: number,
  lo: number,
  hi: number,
  deps?: readonly PulseBandDependency[] | null,
  sealedNow?: number | null,
): string {
  const parts = [
    tr('Now {now} ({lo} / {hi})', {
      now: Math.round(score),
      lo: formatSigned(lo - score),
      hi: formatSigned(hi - score),
    }),
  ];
  if (sealedNow != null) {
    parts.push(
      tr('If sealed now: {score} ({delta})', {
        score: Math.round(sealedNow),
        delta: formatSigned(sealedNow - score),
      }),
    );
  }
  if (deps && deps.length > 0) {
    const players = deps
      .map((d) => `${d.player} (${calibrationBadge(d.calibration_games, d.calibration_target, d.capped ? 1 : 0)})`)
      .join(', ');
    parts.push(tr('Depends on: {players}', { players }));
  }
  return parts.join(' · ');
}

/** matchesPlayerFilter reports whether any of names matches a comma-separated search term supporting -/! exclusions. */
export function matchesPlayerFilter(names: readonly (string | null | undefined)[], term: string): boolean {
  const { positive, negative } = parseSearch(term);
  const hay = names.filter((n): n is string => typeof n === 'string' && n.length > 0).map((n) => n.toLowerCase());
  if (negative.some((neg) => hay.some((h) => h.includes(neg.toLowerCase())))) {
    return false;
  }
  if (positive.length === 0) return true;
  return positive.some((pos) => hay.some((h) => h.includes(pos.toLowerCase())));
}

export type PulseStandingSortCol =
  | 'rank'
  | 'player'
  | 'conservative'
  | 'modeBonus'
  | 'raw'
  | 'shield'
  | 'activity'
  | 'games'
  | 'record'
  | 'winRate';

export const PULSE_STANDING_SORT: SortColumns<PulseStandingRow, PulseStandingSortCol> = {
  rank: { value: (r) => (r.provisional || r.rank <= 0 ? null : r.rank), first: 'asc' },
  player: { value: (r) => r.player, first: 'asc' },
  conservative: { value: (r) => r.conservative_rating, first: 'desc' },
  modeBonus: { value: (r) => r.mode_bonus, first: 'desc' },
  raw: { value: (r) => r.rating, first: 'desc' },
  shield: { value: (r) => (r.provisional ? null : (r.upset_shield ?? null)), first: 'desc' },
  activity: { value: (r) => r.inactivity_tier, first: 'asc' },
  games: { value: (r) => r.games, first: 'desc' },
  record: { value: (r) => [r.wins, -r.losses], first: 'desc' },
  winRate: { value: (r) => standingWinRateValue(r), first: 'desc' },
};

export type PulsePairSortCol =
  | 'rank'
  | 'player'
  | 'conservative'
  | 'raw'
  | 'shield'
  | 'activity'
  | 'games'
  | 'record'
  | 'winRate';

export const PULSE_PAIR_SORT: SortColumns<PulsePairStandingRow, PulsePairSortCol> = {
  rank: { value: (p) => (p.provisional || p.rank <= 0 ? null : p.rank), first: 'asc' },
  player: { value: (p) => p.team_name ?? `${p.player_a} & ${p.player_b}`, first: 'asc' },
  conservative: { value: (p) => p.conservative_rating, first: 'desc' },
  raw: { value: (p) => p.rating, first: 'desc' },
  shield: { value: (p) => (p.provisional ? null : p.upset_shield), first: 'desc' },
  activity: { value: (p) => p.inactivity_tier, first: 'asc' },
  games: { value: (p) => p.games, first: 'desc' },
  record: { value: (p) => [p.wins, -p.losses], first: 'desc' },
  winRate: { value: (p) => standingWinRateValue(p), first: 'desc' },
};

const INACTIVITY_PENALTIES = [0, 15, 55, 120, 215, 350] as const;

/** inactivityNote explains the inactivity tier rule and rating penalty per tier up to maxTier. */
export function inactivityNote(maxTier: number): string {
  const capped = Math.max(0, Math.min(INACTIVITY_PENALTIES.length - 1, maxTier));
  const penalties = INACTIVITY_PENALTIES.slice(0, capped + 1)
    .map((p) => (p === 0 ? '0' : `−${p}`))
    .join(' / ');
  return tr('Inactivity tier (0–{count}): +1 per idle week, −1 per game. Penalty: {penalties}.', {
    count: capped,
    penalties,
  });
}

/** shieldNote explains the Upset Shield column header rule. */
export function shieldNote(maxShield: number): string {
  return tr('Upset Shield (0–{max}): +1 per heavy-favorite win (E ≥ 90%), up to 5 spent automatically to soften upset losses by 10% per charge (up to 50%).', { max: maxShield });
}

type SeasonSealFields = Pick<PulseSeasonInfo, 'starts_at' | 'ends_at' | 'seal_lead_days'>;

/** effectiveSealLeadDays returns how many days before season end the seal applies, 0 when disabled or the season is not longer than it, or null when unknown. */
export function effectiveSealLeadDays(season: SeasonSealFields | null | undefined): number | null {
  if (!season) return null;
  if (season.seal_lead_days <= 0) return 0;
  const duration = Date.parse(season.ends_at) - Date.parse(season.starts_at);
  if (!(duration > season.seal_lead_days * 86_400_000)) return 0;
  return season.seal_lead_days;
}

/** ratingBandNote describes the Rating Band column using the active season's effective seal cutoff. */
export function ratingBandNote(calTarget: number, season?: SeasonSealFields | null): string {
  const lead = effectiveSealLeadDays(season);
  if (lead === null || lead === 14) {
    return tr(
      'Projected score range once uncalibrated opponents finish {count} games (seals 2 weeks before season end). Dot = current score, tick = if sealed now.',
      { count: calTarget },
    );
  }
  if (lead === 0) {
    return tr(
      'Projected score range once uncalibrated opponents finish {count} games (seals at season end). Dot = current score, tick = if sealed now.',
      { count: calTarget },
    );
  }
  if (lead === 1) {
    return tr(
      'Projected score range once uncalibrated opponents finish {count} games (seals 1 day before season end). Dot = current score, tick = if sealed now.',
      { count: calTarget },
    );
  }
  return tr(
    'Projected score range once uncalibrated opponents finish {count} games (seals {days} days before season end). Dot = current score, tick = if sealed now.',
    { count: calTarget, days: lead },
  );
}

/** seasonSealNotice returns a note when the season's effective seal cutoff differs from the default 2-week rule, else null. */
export function seasonSealNotice(season: SeasonSealFields): string | null {
  const lead = effectiveSealLeadDays(season);
  if (lead === null || lead === 14) return null;
  if (lead === 0) {
    return tr('For this season, calibration seals when the season ends.');
  }
  if (lead === 1) {
    return tr('For this season, calibration seals 1 day before the end (everyone can still play).');
  }
  return tr('For this season, calibration seals {days} days before the end (everyone can still play).', { days: lead });
}

export type PulseSeasonStatus = 'ongoing' | 'finished' | 'upcoming';

/** pulseSeasonStatus reports whether season is upcoming, ongoing or finished at nowMs. */
export function pulseSeasonStatus(
  season: Pick<PulseSeasonInfo, 'starts_at' | 'ends_at'>,
  nowMs: number,
): PulseSeasonStatus {
  const start = Date.parse(season.starts_at);
  const end = Date.parse(season.ends_at);
  if (nowMs < start) return 'upcoming';
  if (nowMs >= end) return 'finished';
  return 'ongoing';
}

/** pulseSeasonStatusIcon returns a compact status icon for a season status. */
export function pulseSeasonStatusIcon(status: PulseSeasonStatus): string {
  if (status === 'upcoming') return '⏳';
  if (status === 'finished') return '🏁';
  return '🟢';
}

/** pulseSeasonOptionLabel formats a season option label prefixed with its status icon. */
export function pulseSeasonOptionLabel(
  season: Pick<PulseSeasonInfo, 'name' | 'starts_at' | 'ends_at'>,
  nowMs: number,
): string {
  const status = pulseSeasonStatus(season, nowMs);
  return `${pulseSeasonStatusIcon(status)} ${season.name}`;
}

/** pulseSeasonStatusBadge returns the label and semantic status tone for a season status. */
export function pulseSeasonStatusBadge(status: PulseSeasonStatus): { label: string; tone: 'good' | 'muted' | 'warn' } {
  if (status === 'upcoming') return { label: tr('Upcoming'), tone: 'warn' };
  if (status === 'finished') return { label: tr('Finished'), tone: 'muted' };
  return { label: tr('Ongoing'), tone: 'good' };
}

export interface PulseSeasonWindow {
  range: string;
  deadline: string;
  tooltip: string;
}

/** formatPulseSeasonWindow formats a season's start–end dates, deadline countdown and seal-date tooltip in zone. */
export function formatPulseSeasonWindow(
  season: Pick<PulseSeasonInfo, 'starts_at' | 'ends_at' | 'seal_lead_days'>,
  nowMs: number,
  zone: string,
): PulseSeasonWindow {
  const start = new Date(season.starts_at);
  const end = new Date(season.ends_at);
  const tz = zone || 'UTC';
  const locale = dateLocale();
  const shortFmt = new Intl.DateTimeFormat(locale, { month: 'short', day: 'numeric', timeZone: tz });
  const fullFmt = new Intl.DateTimeFormat(locale, {
    month: 'short',
    day: 'numeric',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
    timeZone: tz,
  });
  const range = `${shortFmt.format(start)} – ${shortFmt.format(end)}`;
  const untilStart = start.getTime() - nowMs;
  const remaining = end.getTime() - nowMs;
  let deadline: string;
  if (untilStart > 0) {
    if (untilStart < 60 * 60 * 1000) {
      const mins = Math.max(1, Math.ceil(untilStart / 60_000));
      deadline = tr('Starts in {minutes}m', { minutes: mins });
    } else if (untilStart < 48 * 60 * 60 * 1000) {
      const hours = Math.ceil(untilStart / 3_600_000);
      deadline = tr('Starts in {hours}h', { hours });
    } else {
      const days = Math.ceil(untilStart / 86_400_000);
      deadline = tr('Starts in {days}d', { days });
    }
  } else if (remaining <= 0) {
    deadline = tr('Season ended');
  } else if (remaining < 60 * 60 * 1000) {
    const mins = Math.max(1, Math.ceil(remaining / 60_000));
    deadline = tr('Ends in {minutes}m', { minutes: mins });
  } else if (remaining < 48 * 60 * 60 * 1000) {
    const hours = Math.ceil(remaining / 3_600_000);
    deadline = tr('Ends in {hours}h', { hours });
  } else {
    const days = Math.ceil(remaining / 86_400_000);
    deadline = tr('{days}d left', { days });
  }
  const lead = effectiveSealLeadDays(season);
  const parts = [
    tr('Starts: {time} ({zone})', { time: fullFmt.format(start), zone: tz }),
    tr('Ends: {time} ({zone})', { time: fullFmt.format(end), zone: tz }),
  ];
  if (lead !== null && lead > 0) {
    const sealAt = new Date(end.getTime() - lead * 86_400_000);
    parts.push(tr('Calibration seals: {time} ({zone})', { time: fullFmt.format(sealAt), zone: tz }));
  }
  return { range, deadline, tooltip: parts.join(' · ') };
}
