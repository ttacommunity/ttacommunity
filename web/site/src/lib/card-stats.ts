/** Pure formatting, sorting, and seat-editing helpers for Leaders & Wonders stats and logging. */
import type { CardStat, GameSeatCards, SeatCardsInput } from '@ttac/shared/ratings';
import { AGES, cardById, type CardAge } from './tta-cards';

export type SeatDraft = {
  seat: number;
  leadersByAge: Record<CardAge, string>;
  wonders: string[];
};

/** draftFromSeats converts API GameSeatCards into editable per-seat drafts. */
export function draftFromSeats(seats: readonly GameSeatCards[]): SeatDraft[] {
  return seats.map((s) => {
    const leadersByAge: Record<CardAge, string> = { A: '', I: '', II: '', III: '' };
    for (const id of s.leaders) {
      const card = cardById(id);
      if (card && card.kind === 'leader') leadersByAge[card.age] = card.id;
    }
    return { seat: s.seat, leadersByAge, wonders: [...s.wonders] };
  });
}

/** payloadFromDrafts converts editable seat drafts back to the PUT request shape. */
export function payloadFromDrafts(drafts: readonly SeatDraft[]): SeatCardsInput[] {
  return drafts.map((d) => ({
    seat: d.seat,
    leaders: AGES.map((age) => d.leadersByAge[age]).filter((id) => id !== ''),
    wonders: [...d.wonders],
  }));
}

/** toggleWonder adds or removes a wonder id on a seat draft. */
export function toggleWonder(wonders: readonly string[], id: string): string[] {
  return wonders.includes(id) ? wonders.filter((w) => w !== id) : [...wonders, id];
}

/** formatScore formats a normalized (N - p) / (N - 1) score to 3 decimal places, or a dash without appearances. */
export function formatScore(stat: Pick<CardStat, 'appearances' | 'avg_score'>): string {
  return stat.appearances > 0 ? stat.avg_score.toFixed(3) : '—';
}

/** formatWinRate formats wins / appearances as a percentage, or a dash without appearances. */
export function formatWinRate(stat: Pick<CardStat, 'appearances' | 'wins'>): string {
  if (stat.appearances <= 0) return '—';
  return `${((stat.wins / stat.appearances) * 100).toFixed(1)}%`;
}

/** formatPctDelta formats a percentage-point delta in [-1, 1] with a leading sign. */
export function formatPctDelta(v: number | null | undefined): string {
  if (v === null || v === undefined || Number.isNaN(v)) return '—';
  const pct = v * 100;
  if (Math.abs(pct) < 0.05) return '0.0%';
  return `${pct > 0 ? '+' : ''}${pct.toFixed(1)}%`;
}

/** formatScoreDelta formats a normalized score delta in [-1, 1] with a leading sign. */
export function formatScoreDelta(v: number | null | undefined): string {
  if (v === null || v === undefined || Number.isNaN(v)) return '—';
  if (Math.abs(v) < 0.0005) return '0.000';
  return `${v > 0 ? '+' : ''}${v.toFixed(3)}`;
}

/** deltaTone returns the CSS tone class for a signed delta value. */
export function deltaTone(v: number | null | undefined): '' | 'up' | 'down' {
  if (v === null || v === undefined || Number.isNaN(v) || Math.abs(v) < 0.0005) return '';
  return v > 0 ? 'up' : 'down';
}

export type CardSortKey =
  | 'appearances'
  | 'wins'
  | 'win_rate'
  | 'win_rate_delta'
  | 'avg_score'
  | 'avg_score_delta'
  | 'glicko_delta'
  | 'name'
  | 'age';

const AGE_RANK: Record<CardAge, number> = { A: 0, I: 1, II: 2, III: 3 };

function numericValue(c: CardStat, key: CardSortKey): number | null {
  switch (key) {
    case 'appearances':
      return c.appearances > 0 ? c.appearances : null;
    case 'wins':
      return c.appearances > 0 ? c.wins : null;
    case 'win_rate':
      return c.appearances > 0 ? c.wins / c.appearances : null;
    case 'win_rate_delta':
      return c.win_rate_delta ?? null;
    case 'avg_score':
      return c.appearances > 0 ? c.avg_score : null;
    case 'avg_score_delta':
      return c.avg_score_delta ?? null;
    case 'glicko_delta':
      return c.glicko_delta ?? null;
    default:
      return null;
  }
}

/** sortCardStats sorts cards by key and direction, pushing missing or 0-appearance cards to the bottom. */
export function sortCardStats(cards: readonly CardStat[], key: CardSortKey, desc: boolean): CardStat[] {
  const copy = [...cards];
  copy.sort((a, b) => {
    let cmp = 0;
    if (key === 'name') {
      cmp = a.name.localeCompare(b.name);
    } else if (key === 'age') {
      cmp = AGE_RANK[a.age] - AGE_RANK[b.age] || a.name.localeCompare(b.name);
    } else {
      const av = numericValue(a, key);
      const bv = numericValue(b, key);
      if ((av !== null) !== (bv !== null)) return av !== null ? -1 : 1;
      if (av !== null && bv !== null) cmp = av - bv;
      if (cmp === 0) cmp = b.appearances - a.appearances || a.name.localeCompare(b.name);
    }
    return desc ? -cmp : cmp;
  });
  return copy;
}
