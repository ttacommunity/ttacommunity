import { describe, expect, it } from 'vitest';
import type { CardStat } from '@ttac/shared/ratings';
import {
  buildCardDetailHref,
  buildCardsOverviewHref,
  deltaTone,
  draftFromSeats,
  eloTone,
  formatCardElo,
  formatCardEloSe,
  formatPctDelta,
  formatScore,
  formatScoreDelta,
  formatWinRate,
  logsCardsIn,
  logsCardsOf,
  payloadFromDrafts,
  sortCardStats,
  toggleWonder,
} from './card-stats';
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
      { id: 'moses', name: 'Moses', age: 'A', kind: 'leader', appearances: 2, wins: 1, avg_score: 0.75, glicko_delta: -0.05, card_elo: -4.2, card_elo_se: 8.5 },
      { id: 'aristotle', name: 'Aristotle', age: 'A', kind: 'leader', appearances: 1, wins: 1, avg_score: 1.0, glicko_delta: 0.25, card_elo: 18.4, card_elo_se: 9.1 },
    ];
    expect(sortCardStats(rows, 'avg_score', true).map((r) => r.id)).toEqual(['aristotle', 'moses', 'homer']);
    expect(sortCardStats(rows, 'avg_score', false).map((r) => r.id)).toEqual(['moses', 'aristotle', 'homer']);
    expect(sortCardStats(rows, 'glicko_delta', true).map((r) => r.id)).toEqual(['aristotle', 'moses', 'homer']);
    expect(sortCardStats(rows, 'card_elo', true).map((r) => r.id)).toEqual(['aristotle', 'moses', 'homer']);
    expect(sortCardStats(rows, 'card_elo', false).map((r) => r.id)).toEqual(['moses', 'aristotle', 'homer']);
  });

  it('formats Card Elo estimates, standard errors, and tones', () => {
    expect(formatCardElo(null)).toBe('—');
    expect(formatCardElo(18.44)).toBe('+18.4');
    expect(formatCardElo(-5.24)).toBe('-5.2');
    expect(formatCardElo(0.01)).toBe('0.0');
    expect(formatCardEloSe(null)).toBe('');
    expect(formatCardEloSe(9.16)).toBe('±9.2');
    expect(eloTone(null, 5)).toBe('');
    expect(eloTone(0.01, 5)).toBe('');
    expect(eloTone(4.0, 9.0)).toBe('');
    expect(eloTone(12.0, 9.0)).toBe('up');
    expect(eloTone(-12.0, 9.0)).toBe('down');
    expect(eloTone(3.0)).toBe('up');
  });

  it('formats signed deltas and tone classes', () => {
    expect(formatPctDelta(null)).toBe('—');
    expect(formatPctDelta(0.1234)).toBe('+12.3%');
    expect(formatPctDelta(-0.042)).toBe('-4.2%');
    expect(formatPctDelta(0.0001)).toBe('0.0%');
    expect(formatScoreDelta(null)).toBe('—');
    expect(formatScoreDelta(0.085)).toBe('+0.085');
    expect(formatScoreDelta(-0.042)).toBe('-0.042');
    expect(formatScoreDelta(0.0001)).toBe('0.000');
    expect(deltaTone(0.05)).toBe('up');
    expect(deltaTone(-0.05)).toBe('down');
    expect(deltaTone(0)).toBe('');
    expect(deltaTone(null)).toBe('');
  });

  it('inherits active filters when linking between overview and card detail pages', () => {
    const href = buildCardDetailHref('hammurabi', {
      player: 'DANeo',
      format: '4p',
      time: 'superblitz',
      rated: 'rated',
      tier: 'top_45',
      year: '2026',
    }, ['pyramids', 'silk_road']);
    expect(href).toBe(
      '/ratings/cards/hammurabi/?player=DANeo&format=4p&year=2026&tier=top_45&rated=rated&time=superblitz&with=pyramids%2Csilk_road',
    );
    expect(buildCardDetailHref('moses', { rated: 'all', time: 'all' })).toBe('/ratings/cards/moses/');
    expect(buildCardsOverviewHref({ player: 'DANeo', time: 'rest' })).toBe('/ratings/cards/?player=DANeo&time=rest');
  });
});

describe('who logs cards', () => {
  const admin = { admin_role: 'admin' as const, member: null };
  const owner = { admin_role: 'owner' as const, member: null };
  const organiser = { admin_role: 'organiser' as const, member: { player: 'Organiser' } };
  const ann = { admin_role: null, member: { player: 'Ann' } };
  const unplayed = { admin_role: null, member: { player: '' } };
  it.each([
    ['an admin, anyone\'s games', admin, 'Bob', true],
    ['an owner, anyone\'s games', owner, 'Bob', true],
    ['a player, their own games', ann, 'Ann', true],
    ['a player, their own games in other casing', ann, 'ANN', true],
    ['a player, someone else\'s games', ann, 'Bob', false],
    ['an organiser, someone else\'s games', organiser, 'Bob', false],
    ['a player with no rated games', unplayed, '', false],
    ['nobody signed in', null, 'Ann', false],
  ] as const)('logsCardsOf: %s', (_, me, player, want) => {
    expect(logsCardsOf(me, player)).toBe(want);
  });
  it.each([
    ['an admin, a game they did not play', admin, ['Bob', 'Cid'], true],
    ['an owner, a game they did not play', owner, ['Bob', 'Cid'], true],
    ['a player, a game they sat in', ann, ['Bob', 'Ann'], true],
    ['a player, a game they did not play', ann, ['Bob', 'Cid'], false],
    ['nobody signed in', null, ['Ann'], false],
  ] as const)('logsCardsIn: %s', (_, me, players, want) => {
    expect(logsCardsIn(me, [...players])).toBe(want);
  });
});
