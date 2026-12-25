import { afterEach, describe, expect, it, vi } from 'vitest';
import { busyTimes, clockLabel, clockOf, dayProfile, durationLabel, minutesUntil, playersLabel, soonestFirst, weekdayNames, weekGrid, type PulseSlotCount } from './pulse-stats';

const slot = (starts_at: string, players: number): PulseSlotCount => ({ starts_at, games: 1, players });

/** profile makes a day's hourly profile with the given hours' players and every other hour empty. */
const profile = (hours: Record<number, number>) => Array.from({ length: 24 }, (_, h) => hours[h] ?? 0);

afterEach(() => vi.unstubAllGlobals());

describe('weekdayNames', () => {
  it.each([
    ['en', ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun']],
    ['fr', ['lun.', 'mar.', 'mer.', 'jeu.', 'ven.', 'sam.', 'dim.']],
    ['zh-Hans', ['周一', '周二', '周三', '周四', '周五', '周六', '周日']],
  ])('in %s, Monday first', (lang, want) => {
    vi.stubGlobal('document', { documentElement: { lang } });
    expect(weekdayNames()).toEqual(want);
  });
});

describe('clockOf', () => {
  it.each([
    ['UTC, a Monday at 19:30', '2026-12-21T19:30:00Z', 'UTC', { day: 0, hour: 19, minute: 1170 }],
    ['Sydney is the next day', '2026-12-21T19:30:00Z', 'Australia/Sydney', { day: 1, hour: 6, minute: 390 }],
    ['Sydney in winter is an hour behind its summer', '2026-06-22T19:30:00Z', 'Australia/Sydney', { day: 1, hour: 5, minute: 330 }],
    ['Berlin in summer', '2026-06-22T19:30:00Z', 'Europe/Berlin', { day: 0, hour: 21, minute: 1290 }],
    ['India shifts by half an hour', '2026-12-21T19:00:00Z', 'Asia/Kolkata', { day: 1, hour: 0, minute: 30 }],
  ])('%s', (_, instant, zone, want) => {
    expect(clockOf(new Date(instant), zone)).toEqual(want);
  });
});

describe('weekGrid', () => {
  it('adds up an hour’s slots and averages over the weeks it came round', () => {
    const grid = weekGrid(
      [slot('2026-12-07T19:00:00Z', 2), slot('2026-12-07T19:30:00Z', 2), slot('2026-12-14T19:30:00Z', 4)],
      '2026-12-01T00:00:00Z',
      new Date('2026-12-22T00:00:00Z'),
      'UTC',
    );
    expect(grid[0][19].players).toBe(8 / 3);
  });

  it('places slots on the viewer’s clock', () => {
    const grid = weekGrid([slot('2026-12-21T19:30:00Z', 2)], '2026-12-21T00:00:00Z', new Date('2026-12-23T00:00:00Z'), 'Australia/Sydney');
    expect(grid[1][6].players).toBe(2);
    expect(grid[0][19].players).toBe(0);
  });

  it.each([
    ['the busiest cell takes the top shade', 8, 4],
    ['a cell half as busy takes half the shades', 4, 2],
    ['any player takes at least the first shade', 0.5, 1],
    ['no players take none', 0, 0],
  ])('%s', (_, players, level) => {
    const slots = [slot('2026-12-21T10:00:00Z', 8)];
    if (players > 0 && players !== 8) slots.push(slot('2026-12-21T12:00:00Z', players));
    const grid = weekGrid(slots, '2026-12-21T00:00:00Z', new Date('2026-12-22T00:00:00Z'), 'UTC');
    expect(grid[0][players === 8 ? 10 : 12].level).toBe(level);
  });
});

describe('dayProfile', () => {
  it('averages an hour over every day it came round', () => {
    const day = dayProfile([slot('2026-12-21T20:00:00Z', 4), slot('2026-12-22T20:30:00Z', 2)], '2026-12-21T00:00:00Z', new Date('2026-12-25T00:00:00Z'), 'UTC');
    expect(day[20]).toBe(6 / 4);
  });
});

describe('busyTimes', () => {
  it('finds a lone busy hour at its middle, spread at least a quarter hour', () => {
    expect(busyTimes(profile({ 20: 4 }))).toEqual([{ centre: 20 * 60 + 30, spread: 15, players: 4 }]);
  });

  it('centres a busy time on its players and spreads it over its hours', () => {
    const [evening] = busyTimes(profile({ 19: 2, 20: 4, 21: 2 }));
    expect(evening.centre).toBe(20 * 60 + 30);
    expect(evening.spread).toBe(45);
  });

  it('leans the centre towards the busier side', () => {
    const [evening] = busyTimes(profile({ 20: 4, 21: 2 }));
    expect(evening.centre).toBe(20 * 60 + 45);
  });

  it('finds two busy times, busiest first, when a quiet stretch parts them', () => {
    expect(busyTimes(profile({ 9: 3, 10: 3, 20: 4, 21: 4 })).map((b) => b.centre)).toEqual([21 * 60, 10 * 60]);
  });

  it('ends each busy time at the valley between two close peaks', () => {
    expect(busyTimes(profile({ 9: 4, 10: 4, 11: 2.5, 12: 2.5, 13: 2.5, 14: 4, 15: 4 })).map((b) => b.centre)).toEqual([10 * 60 + 45, 14 * 60 + 15]);
  });

  it('leaves out a peak under half as busy as the busiest', () => {
    expect(busyTimes(profile({ 9: 1, 20: 4, 21: 4 }))).toHaveLength(1);
  });

  it('follows a busy time over midnight', () => {
    expect(busyTimes(profile({ 23: 4, 0: 4 }))[0].centre).toBe(0);
  });

  it('finds none in an empty day', () => {
    expect(busyTimes(profile({}))).toEqual([]);
  });
});

describe('minutesUntil', () => {
  const evening = { centre: 21 * 60, spread: 60, players: 4 };
  it.each([
    ['before it, the same day', 18 * 60, 120],
    ['as it starts', 20 * 60, 0],
    ['while it is on', 21 * 60 + 30, 0],
    ['after it, until tomorrow’s', 23 * 60, 21 * 60],
  ])('%s', (_, now, want) => {
    expect(minutesUntil(now, evening)).toBe(want);
  });
});

describe('soonestFirst', () => {
  it('puts the busy time on now or starting next first', () => {
    const morning = { centre: 10 * 60, spread: 60, players: 6 };
    const evening = { centre: 21 * 60, spread: 60, players: 4 };
    expect(soonestFirst([morning, evening], 18 * 60).map((u) => u.busy.centre)).toEqual([21 * 60, 10 * 60]);
  });
});

describe('labels', () => {
  it.each([
    [0, '00:00'],
    [1290, '21:30'],
    [-30, '23:30'],
    [1470, '00:30'],
  ])('minute %i is %s', (minute, want) => {
    expect(clockLabel(minute)).toBe(want);
  });

  it.each([
    [45, '45 min'],
    [120, '2 h'],
    [75, '1 h 15 min'],
  ])('%i minutes read %s', (minutes, want) => {
    expect(durationLabel(minutes)).toBe(want);
  });

  it('a length of time follows the page’s language', () => {
    vi.stubGlobal('ttacPhrases', { '{hours} h {minutes} min': '{hours} 小时 {minutes} 分钟' });
    expect(durationLabel(75)).toBe('1 小时 15 分钟');
  });

  it.each([
    [0, ''],
    [3, '3'],
    [1.25, '1.3'],
  ])('%d players read %s', (players, want) => {
    expect(playersLabel(players)).toBe(want);
  });
});
