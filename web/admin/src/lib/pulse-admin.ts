/** Pure helpers for the TTA Pulse admin tab: season status, slugification and default 3-month drafts. */
import type { components } from '@ttac/shared/api';

export type PulseSeasonInfo = components['schemas']['PulseSeasonInfo'];
export type AdminPulseReport = components['schemas']['AdminPulseReport'];
export type AdminPulseTeam = components['schemas']['AdminPulseTeam'];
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
  ratingModel: NonNullable<AdminPulseSeasonCreate['rating_model']>;
  slotIntervalMinutes: number;
}

/** defaultSeasonDraft returns a ready-to-launch 3-month season starting now, named for the month it starts in. */
export function defaultSeasonDraft(now: Date = new Date()): SeasonDraft {
  const end = new Date(now.getTime());
  end.setMonth(end.getMonth() + 3);
  const name = `${now.toLocaleDateString('en-GB', { month: 'long' })} ${now.getFullYear()} season`;
  return {
    name,
    slug: slugifySeason(name),
    startsLocal: toDateTimeLocal(now),
    endsLocal: toDateTimeLocal(end),
    speed: 'superBlitz',
    cardSet: 'mix',
    rules: 'digital',
    customReserve: '',
    seating2v2: 'random',
    ratingModel: 'glicko2',
    slotIntervalMinutes: 30,
  };
}
