/** What the compare page's tabs show: players' results in one tournament edition by edition, their ratings over time, and their records against each other. */
import type { HeadToHead, PlayerHistory, PlayerResult } from '@ttac/shared/ratings';
import { bestText, compareEditions, editionName, isOf, tournamentsPlayed } from './results';

/** What a results chart can show of each edition: the group they reached, the share of opponents beaten, or their rank then. */
export type Measure = 'group' | 'beaten' | 'rank';

/** ChartPoint is one mark; note is what its tooltip says. */
export interface ChartPoint {
  x: number;
  y: number;
  note: string;
  medal?: boolean;
}

/** ChartLine is one player's marks, from the left. */
export interface ChartLine {
  name: string;
  points: ChartPoint[];
}

type Results = { name: string; results: readonly PlayerResult[] };

const tenth = (n: number) => Math.round(n * 10) / 10;

/** keepSlots gives each player a colour's number: the one they had, or for a newcomer the first free, so nobody changes colour when another leaves. */
export function keepSlots(before: Readonly<Record<string, number>>, names: readonly string[]): Record<string, number> {
  const slots = Object.fromEntries(names.filter((n) => Object.hasOwn(before, n)).map((n) => [n, before[n]]));
  const used = new Set(Object.values(slots));
  for (const name of names) {
    if (Object.hasOwn(slots, name)) continue;
    let slot = 0;
    while (used.has(slot)) slot++;
    used.add(slot);
    slots[name] = slot;
  }
  return slots;
}

/** chartedTournament is the tournament charted: the first chosen, else the one most of the players played, then with the most results; null without any. */
export function chartedTournament(players: readonly Results[], chosen: readonly string[]): string | null {
  if (chosen.length > 0) return chosen[0];
  const weight = (name: string) => {
    const counts = players.map((p) => p.results.filter((r) => isOf(r, name)).length);
    return counts.filter((n) => n > 0).length * 1e6 + counts.reduce((a, b) => a + b, 0);
  };
  const names = tournamentsPlayed(players.flatMap((p) => p.results)).map((name) => ({ name, weight: weight(name) }));
  return names.sort((a, b) => b.weight - a.weight)[0]?.name ?? null;
}

/** measuresOf are the measures a tournament's results can be charted by, the best first. */
export function measuresOf(results: readonly PlayerResult[]): Measure[] {
  return results.some((r) => r.level !== null) ? ['group', 'beaten', 'rank'] : ['beaten', 'rank'];
}

/** heightOf is a result's value in a measure, or null where it has none. In a group, a better place is nearer the group above. */
function heightOf(r: PlayerResult, measure: Measure): number | null {
  if (measure === 'rank') return r.rank;
  if (measure === 'beaten') return r.opponents === 0 ? null : tenth((r.beaten / r.opponents) * 100);
  if (r.level === null) return null;
  return r.level + (r.place === null || r.field === null ? 0 : (r.place - 1) / r.field);
}

/** resultsChart lays out players' results in one tournament: its editions, the first first, and each player's line across them. */
export function resultsChart(players: readonly Results[], measure: Measure): { editions: string[]; names: string[]; lines: ChartLine[] } {
  const rows = compareEditions(players.map((p) => p.results), true).reverse();
  return {
    editions: rows.map(({ edition }) => edition.edition),
    names: rows.map(({ edition }) => editionName(edition)),
    lines: players.map(({ name }, i) => ({
      name,
      points: rows.flatMap(({ results }, x) => {
        const r = results[i];
        const y = r === null ? null : heightOf(r, measure);
        return r === null || y === null ? [] : [{ x, y, note: bestText(r), medal: r.medal !== null }];
      }),
    })),
  };
}

/** glickoD is a history's GlickoD ratings, or its conservative ones, to a tenth. */
function glickoD(history: PlayerHistory, conservative: boolean): { date: string; value: number }[] {
  const points = history.series.find((s) => s.model === 'glicko2_daneo')?.points ?? [];
  return points.map((p) => ({ date: p.date, value: tenth(conservative ? p.c_rating : p.rating) }));
}

/** ratingChart draws each player's GlickoD rating over time, by date. */
export function ratingChart(histories: readonly PlayerHistory[], conservative: boolean): ChartLine[] {
  return histories.map((h) => ({ name: h.name, points: glickoD(h, conservative).map(({ date, value }) => ({ x: Date.parse(date), y: value, note: date })) }));
}

/** RatingSummary is a player's latest and highest rating, and when they first had the highest. */
export interface RatingSummary {
  name: string;
  latest: number | null;
  highest: number | null;
  when: string | null;
}

/** ratingSummaries sums up each player's line. */
export function ratingSummaries(histories: readonly PlayerHistory[], conservative: boolean): RatingSummary[] {
  return histories.map((h) => {
    const points = glickoD(h, conservative);
    const top = points.reduce<{ date: string; value: number } | null>((best, p) => (best === null || p.value > best.value ? p : best), null);
    return { name: h.name, latest: points.at(-1)?.value ?? null, highest: top?.value ?? null, when: top?.date ?? null };
  });
}

/** GamesRecord is how often a player finished ahead, behind and level. */
export type GamesRecord = { games: number; wins: number; losses: number; draws: number };

/** recordsOf gives each player's record against each, in the players' order (null against themselves), and against all of them together. */
export function recordsOf({ players, pairs }: Pick<HeadToHead, 'players' | 'pairs'>): { name: string; against: (GamesRecord | null)[]; all: GamesRecord }[] {
  const between = (name: string, other: string): GamesRecord | null => {
    for (const { games, wins, losses, draws, ...p } of pairs) {
      if (p.name === name && p.other === other) return { games, wins, losses, draws };
      if (p.name === other && p.other === name) return { games, wins: losses, losses: wins, draws };
    }
    return null;
  };
  return players.map((name) => {
    const against = players.map((other) => between(name, other));
    const all = against.reduce<GamesRecord>(
      (sum, r) => (r === null ? sum : { games: sum.games + r.games, wins: sum.wins + r.wins, losses: sum.losses + r.losses, draws: sum.draws + r.draws }),
      { games: 0, wins: 0, losses: 0, draws: 0 },
    );
    return { name, against, all };
  });
}
