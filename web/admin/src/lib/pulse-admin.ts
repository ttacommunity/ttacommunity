/** Pure helpers for the TTA Pulse admin tab: season status, slugification and default 3-month drafts. */
import type { components } from '@ttac/shared/api';

export type PulseSeasonInfo = components['schemas']['PulseSeasonInfo'];
export type AdminPulseReport = components['schemas']['AdminPulseReport'];
export type AdminPulseTeam = components['schemas']['AdminPulseTeam'];
export type AdminPulseBlock = components['schemas']['AdminPulseBlock'];
export type AdminPulseSeasonCreate = components['schemas']['AdminPulseSeasonCreate'];

export type SeasonStatus = 'active' | 'scheduled' | 'ended';

export const SLOT_INTERVAL_OPTIONS: readonly { value: number; label: string }[] = [
  { value: 5, label: 'Every 5 min' },
  { value: 10, label: 'Every 10 min' },
  { value: 15, label: 'Every 15 min' },
  { value: 20, label: 'Every 20 min' },
  { value: 30, label: 'Every 30 min (:00 / :30)' },
  { value: 60, label: 'Every 60 min (:00)' },
];

export const DEFAULT_SEAL_LEAD_DAYS = 14;
export const MAX_SEAL_LEAD_DAYS = 90;

export const SEAL_LEAD_OPTIONS: readonly { value: number; label: string }[] = [
  { value: 0, label: 'At season end' },
  { value: 1, label: '1 day' },
  { value: 2, label: '2 days' },
  { value: 3, label: '3 days' },
  { value: 5, label: '5 days' },
  { value: 7, label: '7 days (1 week)' },
  { value: 14, label: '14 days (2 weeks)' },
  { value: 21, label: '21 days (3 weeks)' },
  { value: 28, label: '28 days (4 weeks)' },
];

/** formatSealLeadDays labels a season's pre-end calibration seal cutoff in days. */
export function formatSealLeadDays(days: number): string {
  if (days <= 0) return 'At season end';
  if (days === 1) return '1 day';
  if (days === 7) return '7 days (1 week)';
  if (days === 14) return '14 days (2 weeks)';
  if (days === 21) return '21 days (3 weeks)';
  if (days === 28) return '28 days (4 weeks)';
  return `${days} days`;
}

/** sealLeadOptionsFor returns the cutoff dropdown options, inserting a custom value in sorted order when needed. */
export function sealLeadOptionsFor(current: number): { value: number; label: string }[] {
  if (SEAL_LEAD_OPTIONS.some((opt) => opt.value === current)) {
    return [...SEAL_LEAD_OPTIONS];
  }
  const out = [...SEAL_LEAD_OPTIONS, { value: current, label: formatSealLeadDays(current) }];
  out.sort((a, b) => a.value - b.value);
  return out;
}

/** parseSealLeadDays validates an admin input string as a whole number of days in [0, 90], or returns null. */
export function parseSealLeadDays(raw: string): number | null {
  const trimmed = raw.trim();
  if (!/^\d+$/.test(trimmed)) return null;
  const parsed = Number.parseInt(trimmed, 10);
  if (!Number.isSafeInteger(parsed) || parsed < 0 || parsed > MAX_SEAL_LEAD_DAYS) return null;
  return parsed;
}

/** parseSeasonEndDate validates a datetime-local end value as strictly after startsAtIso and returns its UTC ISO string, or null. */
export function parseSeasonEndDate(localValue: string, startsAtIso: string): string | null {
  const trimmed = localValue.trim();
  if (!trimmed) return null;
  const end = new Date(trimmed);
  const startMs = Date.parse(startsAtIso);
  if (Number.isNaN(end.getTime()) || Number.isNaN(startMs) || end.getTime() <= startMs) return null;
  return end.toISOString();
}

/** formatPulseBlockReason turns a stored CGE refusal code into a readable admin label. */
export function formatPulseBlockReason(reason: string): string {
  if (reason === 'expansion_missing') return 'Missing New Leaders & Wonders expansion';
  if (reason === 'player_not_linked') return 'CGE account not linked / approved';
  return reason;
}

/** formatPulseBlockScope describes which Pulse seasons a block applies to. */
export function formatPulseBlockScope(cardSet: string): string {
  if (!cardSet) return 'All seasons';
  if (cardSet === 'mix' || cardSet === 'expansion') return 'Expansion / Mix seasons';
  return `${cardSet} seasons`;
}

/** seasonStatus returns whether a season is currently active, scheduled in the future, or ended. */
export function seasonStatus(season: Pick<PulseSeasonInfo, 'starts_at' | 'ends_at'>, nowMs: number): SeasonStatus {
  const start = Date.parse(season.starts_at);
  const end = Date.parse(season.ends_at);
  if (nowMs < start) return 'scheduled';
  if (nowMs >= end) return 'ended';
  return 'active';
}

/** slugifySeason turns a human season name into a valid Pulse slug ([a-z0-9][a-z0-9_-]*). */
export function slugifySeason(name: string): string {
  return name
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 64);
}

/** toDateTimeLocal formats a Date as YYYY-MM-DDTHH:MM for an <input type="datetime-local">. */
export function toDateTimeLocal(d: Date): string {
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export interface SeasonDraft {
  name: string;
  slug: string;
  startsLocal: string;
  endsLocal: string;
  speed: NonNullable<AdminPulseSeasonCreate['speed']>;
  cardSet: NonNullable<AdminPulseSeasonCreate['card_set']>;
  rules: NonNullable<AdminPulseSeasonCreate['rules']>;
  customReserve: string;
  seating2v2: NonNullable<AdminPulseSeasonCreate['seating_2v2']>;
  slotIntervalMinutes: number;
  sealLeadDays: string;
}

/** latestFutureSeasonEnd returns the season whose end time is furthest in the future after now, or null if none. */
export function latestFutureSeasonEnd(
  seasons: readonly Pick<PulseSeasonInfo, 'name' | 'ends_at'>[],
  now: Date = new Date(),
): { name: string; endsAt: Date } | null {
  let best: { name: string; endsAt: Date } | null = null;
  const nowMs = now.getTime();
  for (const s of seasons) {
    const endMs = Date.parse(s.ends_at);
    if (Number.isNaN(endMs) || endMs <= nowMs) continue;
    if (!best || endMs > best.endsAt.getTime()) {
      best = { name: s.name, endsAt: new Date(endMs) };
    }
  }
  return best;
}

/** defaultSeasonDraft returns a ready-to-launch 3-month season starting at the latest future season's end (or now). */
export function defaultSeasonDraft(
  now: Date = new Date(),
  existingSeasons: readonly Pick<PulseSeasonInfo, 'name' | 'ends_at'>[] = [],
): SeasonDraft {
  const nextAfter = latestFutureSeasonEnd(existingSeasons, now);
  const start = nextAfter ? new Date(nextAfter.endsAt.getTime()) : new Date(now.getTime());
  const end = new Date(start.getTime());
  end.setMonth(end.getMonth() + 3);
  const name = `${start.toLocaleDateString('en-GB', { month: 'long' })} ${start.getFullYear()} season`;
  return {
    name,
    slug: slugifySeason(name),
    startsLocal: toDateTimeLocal(start),
    endsLocal: toDateTimeLocal(end),
    speed: 'superBlitz',
    cardSet: 'mix',
    rules: 'digital',
    customReserve: '',
    seating2v2: 'random',
    slotIntervalMinutes: 30,
    sealLeadDays: String(DEFAULT_SEAL_LEAD_DAYS),
  };
}
