import { describe, expect, it } from 'vitest';
import type { CardStat } from '@ttac/shared/ratings';
import { draftFromSeats, formatScore, formatWinRate, payloadFromDrafts, sortCardStats, toggleWonder } from './card-stats';
import { TTA_CARDS } from './tta-cards';

describe('TTA_CARDS', () => {
  it('holds 80 unique cards across ages A-III', () => {
    expect(TTA_CARDS).toHaveLength(80);
    expect(new Set(TTA_CARDS.map((c) => c.id)).size).toBe(80);
  });
});

describe('seat drafts', () => {
  it('round-trips leaders by age and wonders', () => {
    const drafts = draftFromSeats([
      { seat: 1, player: 'Ann', placement: 1, culture: 200, leaders: ['moses', 'nelson_mandela'], wonders: ['pyramids'] },
    ]);
    expect(drafts[0].leadersByAge).toEqual({ A: 'moses', I: '', II: '', III: 'nelson_mandela' });
    const nextWonders = toggleWonder(toggleWonder(drafts[0].wonders, 'eiffel_tower'), 'pyramids');
    expect(payloadFromDrafts([{ ...drafts[0], wonders: nextWonders }])).toEqual([
      { seat: 1, leaders: ['moses', 'nelson_mandela'], wonders: ['eiffel_tower'] },
    ]);
  });
});

describe('card stats formatting and sorting', () => {
  it('formats scores and win rates with dashes for unlogged cards', () => {
    expect(formatScore({ appearances: 0, avg_score: 0 })).toBe('—');
    expect(formatScore({ appearances: 3, avg_score: 2 / 3 })).toBe('0.667');
    expect(formatWinRate({ appearances: 0, wins: 0 })).toBe('—');
    expect(formatWinRate({ appearances: 4, wins: 3 })).toBe('75.0%');
  });

  it('keeps unlogged cards below logged ones on numeric sorts', () => {
    const rows: CardStat[] = [
      { id: 'homer', name: 'Homer', age: 'A', kind: 'leader', appearances: 0, wins: 0, avg_score: 0 },
      { id: 'moses', name: 'Moses', age: 'A', kind: 'leader', appearances: 2, wins: 1, avg_score: 0.75 },
      { id: 'aristotle', name: 'Aristotle', age: 'A', kind: 'leader', appearances: 1, wins: 1, avg_score: 1.0 },
    ];
    expect(sortCardStats(rows, 'avg_score', true).map((r) => r.id)).toEqual(['aristotle', 'moses', 'homer']);
    expect(sortCardStats(rows, 'avg_score', false).map((r) => r.id)).toEqual(['moses', 'aristotle', 'homer']);
  });
});
