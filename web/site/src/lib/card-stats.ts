/** Pure formatting, sorting, and seat-editing helpers for Leaders & Wonders stats and logging. */
import type { CardStat, GameSeatCards, SeatCardsInput } from '@ttac/shared/ratings';
import { atLeast, type Role } from '@ttac/shared/roles';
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

/** formatCardElo formats a Card Elo estimate in Elo points with a leading sign. */
export function formatCardElo(v: number | null | undefined): string {
  if (v === null || v === undefined || Number.isNaN(v)) return '—';
  if (Math.abs(v) < 0.05) return '0.0';
  return `${v > 0 ? '+' : ''}${v.toFixed(1)}`;
}

/** formatCardEloSe formats a Card Elo standard error as "±9.2", or empty string when absent. */
export function formatCardEloSe(v: number | null | undefined): string {
  if (v === null || v === undefined || Number.isNaN(v)) return '';
  return `±${v.toFixed(1)}`;
}

/** eloTone returns 'up' or 'down' when Card Elo exceeds its 1-SE uncertainty band (or 0.05 without SE). */
export function eloTone(elo: number | null | undefined, se?: number | null): '' | 'up' | 'down' {
  if (elo === null || elo === undefined || Number.isNaN(elo) || Math.abs(elo) < 0.05) return '';
  if (se !== null && se !== undefined && !Number.isNaN(se) && Math.abs(elo) < se) return '';
  return elo > 0 ? 'up' : 'down';
}

export type CardSortKey =
  | 'appearances'
  | 'wins'
  | 'win_rate'
  | 'win_rate_delta'
  | 'avg_score'
  | 'avg_score_delta'
  | 'glicko_delta'
  | 'card_elo'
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
    case 'card_elo':
      return c.card_elo ?? null;
    default:
      return null;
  }
}

/** cardFilterParams lists the query params inherited between the Leaders & Wonders overview and card detail pages. */
export type CardFilterParams = {
  player?: string;
  format?: string;
  series?: string;
  year?: string;
  tier?: string;
  matchup?: string;
  seat?: string;
  rated?: string;
  time?: string;
};

function appendCardFilters(params: URLSearchParams, f: CardFilterParams) {
  if (f.player) params.set('player', f.player);
  if (f.format) params.set('format', f.format);
  if (f.series) params.set('series', f.series);
  if (f.year) params.set('year', f.year);
  if (f.tier) params.set('tier', f.tier);
  if (f.matchup) params.set('matchup', f.matchup);
  if (f.seat) params.set('seat', f.seat);
  if (f.rated && f.rated !== 'all') params.set('rated', f.rated);
  if (f.time && f.time !== 'all') params.set('time', f.time);
}

/** buildCardDetailHref builds the link to a card's detail page, inheriting active filters and optional combo cards. */
export function buildCardDetailHref(cardId: string, filters: CardFilterParams, withIds?: readonly string[]): string {
  const params = new URLSearchParams();
  appendCardFilters(params, filters);
  if (withIds && withIds.length > 0) params.set('with', withIds.join(','));
  const qs = params.toString();
  const base = `/ratings/cards/${encodeURIComponent(cardId)}/`;
  return qs ? `${base}?${qs}` : base;
}

/** buildCardsOverviewHref builds the link back to the Leaders & Wonders overview, preserving active filters. */
export function buildCardsOverviewHref(filters: CardFilterParams): string {
  const params = new URLSearchParams();
  appendCardFilters(params, filters);
  const qs = params.toString();
  return qs ? `/ratings/cards/?${qs}` : '/ratings/cards/';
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

/** The part of a signed-in player's account that says whose games they may log cards for. */
export type CardLogger = { admin_role?: Role | null; member?: { player: string } | null } | null;

/** logsCardsOf says whether me may log the cards of the games of the player named player: an admin's for anyone, a player's for their own. */
export function logsCardsOf(me: CardLogger, player: string): boolean {
  if (me === null) return false;
  if (atLeast(me.admin_role, 'admin')) return true;
  const own = me.member?.player ?? '';
  return own !== '' && own.toLowerCase() === player.toLowerCase();
}

/** logsCardsIn says whether me may log the cards of a game seating players: an admin's for any game, a player's for one they sat in. */
export function logsCardsIn(me: CardLogger, players: string[]): boolean {
  return atLeast(me?.admin_role, 'admin') || players.some((p) => logsCardsOf(me, p));
}
