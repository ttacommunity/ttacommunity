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

export type CardSortKey = 'appearances' | 'wins' | 'avg_score' | 'name' | 'age';

const AGE_RANK: Record<CardAge, number> = { A: 0, I: 1, II: 2, III: 3 };

/** sortCardStats sorts cards by key and direction, pushing 0-appearance cards below logged ones for numeric sorts. */
export function sortCardStats(cards: readonly CardStat[], key: CardSortKey, desc: boolean): CardStat[] {
  const copy = [...cards];
  copy.sort((a, b) => {
    let cmp = 0;
    if (key === 'name') {
      cmp = a.name.localeCompare(b.name);
    } else if (key === 'age') {
      cmp = AGE_RANK[a.age] - AGE_RANK[b.age] || a.name.localeCompare(b.name);
    } else {
      if ((a.appearances > 0) !== (b.appearances > 0)) return a.appearances > 0 ? -1 : 1;
      cmp = a[key] - b[key];
      if (cmp === 0) cmp = b.appearances - a.appearances || a.name.localeCompare(b.name);
    }
    return desc ? -cmp : cmp;
  });
  return copy;
}
