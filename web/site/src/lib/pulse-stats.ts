/** TTA Pulse stats: the API's figures, its slots laid out as a week of hours on the viewer's clock, and the day's busy times. */
import type { components } from '@ttac/shared/api';
import { dateLocale, tr } from '@ttac/shared/i18n';
import { readError } from './pulse';

export type PulseStats = components['schemas']['PulseStats'];
export type PulseSlotCount = components['schemas']['PulseSlotCount'];

/** fetchPulseStats asks for Pulse's figures, players per season and recent slots. */
export async function fetchPulseStats(apiUrl: string): Promise<PulseStats> {
  const res = await fetch(`${apiUrl}/v1/pulse/stats`);
  if (!res.ok) throw new Error(await readError(res));
  return (await res.json()) as PulseStats;
}

/** The days of a week, Monday first, as clockOf reads them. */
const WEEKDAYS = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'] as const;

/** weekdayNames writes the days of a week, Monday first, in the page's language. */
export function weekdayNames(): string[] {
  const format = new Intl.DateTimeFormat(dateLocale(), { weekday: 'short', timeZone: 'UTC' });
  return WEEKDAYS.map((_, day) => format.format(Date.UTC(2024, 0, 1 + day)));
}

/** Hours in a day: the grid's slots. */
export const HOURS = 24;

/** The shades a busy cell can take: 0 for none, BUSY_LEVELS for the busiest. */
export const BUSY_LEVELS = 4;

/** One hour of the week: how many players started a game in it on average, and its shade. */
export interface WeekCell {
  players: number;
  level: number;
}

/** A week of hours, by day (Monday first) and hour of the viewer's day. */
export type WeekGrid = WeekCell[][];

const HOUR_MS = 60 * 60 * 1000;
const DAY_MINUTES = HOURS * 60;
const formats = new Map<string, Intl.DateTimeFormat>();

/** clockOf returns an instant's weekday (Monday 0), hour (0 to 23) and minute of the day on a zone's clocks. */
export function clockOf(instant: Date, zone: string): { day: number; hour: number; minute: number } {
  let format = formats.get(zone);
  if (!format) {
    format = new Intl.DateTimeFormat('en-GB', { timeZone: zone, weekday: 'short', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' });
    formats.set(zone, format);
  }
  const parts = Object.fromEntries(format.formatToParts(instant).map((p) => [p.type, p.value]));
  const hour = Number(parts.hour);
  return { day: WEEKDAYS.indexOf(parts.weekday as (typeof WEEKDAYS)[number]), hour, minute: hour * 60 + Number(parts.minute) };
}

/** hourCounts adds up, by weekday and hour on zone's clocks, the slots' players and the times each hour came round from `from` to `to`. */
function hourCounts(slots: PulseSlotCount[], from: string, to: Date, zone: string): { players: number[][]; times: number[][] } {
  const players = WEEKDAYS.map(() => new Array<number>(HOURS).fill(0));
  const times = WEEKDAYS.map(() => new Array<number>(HOURS).fill(0));
  for (let t = Math.ceil(new Date(from).getTime() / HOUR_MS) * HOUR_MS; t < to.getTime(); t += HOUR_MS) {
    const { day, hour } = clockOf(new Date(t), zone);
    times[day][hour] += 1;
  }
  for (const slot of slots) {
    const { day, hour } = clockOf(new Date(slot.starts_at), zone);
    players[day][hour] += slot.players;
  }
  return { players, times };
}

/**
 * weekGrid averages each hour of the week on zone's clocks: the players of the games that started in it from `from`
 * to `to`, over the times that hour came round. An hour that never came round is 0. Shades run from 1 to BUSY_LEVELS
 * against the busiest cell.
 */
export function weekGrid(slots: PulseSlotCount[], from: string, to: Date, zone: string): WeekGrid {
  const { players, times } = hourCounts(slots, from, to, zone);
  const averages = players.map((row, d) => row.map((n, h) => (times[d][h] > 0 ? n / times[d][h] : 0)));
  const busiest = Math.max(0, ...averages.flat());
  return averages.map((row) =>
    row.map((avg) => ({ players: avg, level: avg > 0 ? Math.max(1, Math.ceil((avg / busiest) * BUSY_LEVELS)) : 0 })),
  );
}

/** dayProfile averages each hour of the day on zone's clocks over every day: the players starting a game in it, over the times it came round. */
export function dayProfile(slots: PulseSlotCount[], from: string, to: Date, zone: string): number[] {
  const { players, times } = hourCounts(slots, from, to, zone);
  return Array.from({ length: HOURS }, (_, h) => {
    const seen = times.reduce((n, row) => n + row[h], 0);
    return seen > 0 ? players.reduce((n, row) => n + row[h], 0) / seen : 0;
  });
}

/** A busy time of the day: its centre and spread in minutes, and the players of its busiest hour. */
export interface BusyTime {
  centre: number;
  spread: number;
  players: number;
}

/** How busy a peak must be against the day's busiest, about half (my choice), to count as a busy time of its own. */
const PEAK_SHARE = 0.5;

/** The most busy times shown. */
const MOST_PEAKS = 3;

const wrapHour = (h: number) => ((h % HOURS) + HOURS) % HOURS;
const wrapMinute = (m: number) => ((m % DAY_MINUTES) + DAY_MINUTES) % DAY_MINUTES;
const quarter = (m: number) => Math.round(m / 15) * 15;

/**
 * busyTimes finds the day's busy times in an hourly profile, busiest first: each peak of the lightly smoothed profile
 * at least PEAK_SHARE as busy as the busiest, over the hours around it down to the valleys on each side or half its
 * height. Its centre is those hours' mean weighted by players and its spread their standard deviation, each rounded to
 * a quarter hour, the spread at least one.
 */
export function busyTimes(profile: number[]): BusyTime[] {
  const smooth = profile.map((_, h) => (profile[wrapHour(h - 1)] + 2 * profile[h] + profile[wrapHour(h + 1)]) / 4);
  const top = Math.max(0, ...smooth);
  if (top === 0) return [];
  return smooth
    .map((v, h) => ({ v, h }))
    .filter(({ v, h }) => v >= top * PEAK_SHARE && v > smooth[wrapHour(h - 1)] && v >= smooth[wrapHour(h + 1)])
    .map(({ v, h }) => {
      const hours = [h];
      for (const step of [-1, 1]) {
        for (let at = h, next = wrapHour(h + step); hours.length < HOURS; at = next, next = wrapHour(next + step)) {
          if (smooth[next] > smooth[at] || smooth[next] < v / 2) break;
          hours.push(next);
        }
      }
      const weights = hours.map((x) => profile[x]);
      const total = weights.reduce((a, b) => a + b, 0);
      const offsets = hours.map((x) => wrapHour(x - h + HOURS / 2) - HOURS / 2);
      const mean = offsets.reduce((a, o, i) => a + o * weights[i], 0) / total;
      const variance = offsets.reduce((a, o, i) => a + (o - mean) ** 2 * weights[i], 0) / total;
      return {
        centre: wrapMinute(quarter((h + mean + 0.5) * 60)),
        spread: Math.max(15, quarter(Math.sqrt(variance) * 60)),
        players: Math.max(...weights),
      };
    })
    .sort((a, b) => b.players - a.players)
    .slice(0, MOST_PEAKS);
}

/** minutesUntil returns the minutes from a minute of the day until a busy time starts (its centre less its spread), 0 while it is on. */
export function minutesUntil(now: number, busy: BusyTime): number {
  const since = wrapMinute(now - (busy.centre - busy.spread));
  return since <= 2 * busy.spread ? 0 : DAY_MINUTES - since;
}

/** soonestFirst pairs each busy time with the minutes until it starts from a minute of the day, the one on now or starting next first. */
export function soonestFirst(busy: BusyTime[], now: number): { busy: BusyTime; wait: number }[] {
  return busy.map((b) => ({ busy: b, wait: minutesUntil(now, b) })).sort((a, b) => a.wait - b.wait);
}

/** hourLabel writes an hour of the day as its clock time, such as "19:00". */
export function hourLabel(hour: number): string {
  return `${String(hour).padStart(2, '0')}:00`;
}

/** clockLabel writes a minute of the day as a clock time, such as "21:30"; one past either midnight wraps round. */
export function clockLabel(minute: number): string {
  minute = wrapMinute(minute);
  return `${String(Math.floor(minute / 60)).padStart(2, '0')}:${String(minute % 60).padStart(2, '0')}`;
}

/** durationLabel writes minutes briefly, such as "45 min", "2 h" or "1 h 15 min". */
export function durationLabel(minutes: number): string {
  const h = Math.floor(minutes / 60);
  const m = minutes % 60;
  if (h === 0) return tr('{minutes} min', { minutes: m });
  return m === 0 ? tr('{hours} h', { hours: h }) : tr('{hours} h {minutes} min', { hours: h, minutes: m });
}

/** playersLabel writes an average number of players briefly: blank for none, whole numbers bare, else one decimal. */
export function playersLabel(players: number): string {
  if (players === 0) return '';
  return Number.isInteger(players) ? String(players) : players.toFixed(1);
}
