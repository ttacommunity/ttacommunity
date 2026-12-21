/** Upstream's player page in the browser: its address, options, chart series and rivals table. */
import { pageLanguage, tr } from '@ttac/shared/i18n';
import { signed } from '@ttac/shared/numbers';
import type { Format, Model, Player, PlayerHistory, PlayerRating, Rival } from '@ttac/shared/ratings';
import { ENGINES, parseView, resetApplies, type Engine, type Remembered, type ResetMode, type Track } from './leaderboard-view';
import { sortRows, type Sort, type SortColumns } from '@ttac/shared/sort';
import { shownRows } from './show-all';

/** Below this many games in a format an active player is provisional. */
const PROVISIONAL_BELOW = 15;


/** What the reader has chosen on a player's page, as upstream's query parameters carry it. */
export interface PlayerView {
  name: string;
  ranking?: Track;
  engine: Engine;
  reset: ResetMode;
  format: Format;
  matchPage: number;
  card?: string;
}

/** playerHref returns the address of a player's page. */
export function playerHref(name: string, ranking?: Track): string {
  const p = new URLSearchParams({ name });
  if (ranking && ranking !== 'community') p.set('ranking', ranking);
  return `/ratings/player/?${p}`;
}

/** searchHref returns where the header's search leads: a rated name typed in full (any case) to its page, anything else to the leaderboard's search. */
export function searchHref(names: readonly string[], term: string): string {
  const t = term.trim();
  const exact = names.find((n) => n.toLowerCase() === t.toLowerCase());
  return exact !== undefined ? playerHref(exact) : `/ratings/?${new URLSearchParams({ search: t })}`;
}

/** renamedView returns view under the name the API answered with, when the address asked by another (an old name, or another case); else null. */
export function renamedView<V extends { name: string }>(view: V, answered: string): V | null {
  return answered === view.name ? null : { ...view, name: answered };
}

/** hasPlayerPage is false for the name the API gives a player with no page: a deleted or banned player. */
export function hasPlayerPage(name: string): boolean {
  return name !== 'Deleted player';
}

/** parsePlayerView reads the page's choices from its address, then remembered choices, then the defaults. */
export function parsePlayerView(params: URLSearchParams, remembered: Remembered): PlayerView {
  const { ranking, engine, reset, format } = parseView(params, remembered);
  const page = params.get('match_page') ?? '';
  const card = params.get('card')?.trim() ?? '';
  return {
    name: params.get('name') ?? '',
    ranking,
    engine,
    reset,
    format,
    matchPage: /^\d+$/.test(page) && Number(page) >= 1 ? Number(page) : 1,
    ...(card ? { card } : {}),
  };
}

/** playerParams writes the page's choices as upstream's links do, always naming the options. */
export function playerParams(view: PlayerView): URLSearchParams {
  const p = new URLSearchParams({ name: view.name, model: view.engine, format: String(view.format), reset_mode: view.reset });
  if (view.ranking && view.ranking !== 'community') p.set('ranking', view.ranking);
  if (view.matchPage > 1) p.set('match_page', String(view.matchPage));
  if (view.card) p.set('card', view.card);
  return p;
}

/** pageModel returns the stored model for an engine and reset mode: the season reset is GlickoD's alone. */
export function pageModel(engine: Engine, reset: ResetMode): Model {
  return `${engine}${reset === 'softer' && resetApplies(engine) ? '_softer' : ''}` as Model;
}

/** ratingIn returns the player's rating in a model and format, if they have one. */
export function ratingIn(player: Player, model: Model, format: Format): PlayerRating | undefined {
  return player.ratings.find((r) => r.model === model && r.format === format);
}

/** unrankedReason says why a rating has no rank ("fewer than 30 opponents"), or null when it has one. */
export function unrankedReason(rating: PlayerRating): string | null {
  if (rating.rank !== null) return null;
  return rating.opponents < 30 ? tr('fewer than 30 opponents') : tr('inactive in the last 12 months');
}

/** A rating as a card shows it: the list's figures, the Live ones beside them when the rating has moved since, and whether the player is not on the list yet. */
export type ShownRating = PlayerRating & { liveNow: { rating: number; c_rating: number } | null; unlisted: boolean };

/**
 * shownRating is a rating as the run's monthly list has it, the official figures and rank; a player first rated since
 * the list closed keeps their figures so far, unranked; a run that kept no list (list null) shows its only figures.
 */
export function shownRating(r: PlayerRating | undefined, list: Player['list']): ShownRating | undefined {
  if (r === undefined) return undefined;
  if (list === null) return { ...r, liveNow: null, unlisted: false };
  if (r.list === null) return { ...r, rank: null, liveNow: null, unlisted: true };
  const moved = r.list.rating !== r.rating;
  return { ...r, ...r.list, liveNow: moved ? { rating: r.rating, c_rating: r.c_rating } : null, unlisted: false };
}

/** FormatCard is one of upstream's GlickoD cards on a player's page: a format, how it is labelled, and the rating if any. */
export interface FormatCard {
  format: Format;
  label: string;
  icon: string;
  description: string;
  rating: ShownRating | undefined;
}

const FORMAT_CARDS: Omit<FormatCard, 'rating'>[] = [
  { format: 0, label: tr('Overall (All Formats)'), icon: '👑', description: tr('Combined competitive rating across all multiplayer and duel tables') },
  { format: 2, label: tr('2-Player (Duels)'), icon: '⚔️', description: tr('Direct head-to-head duel mastery and tactical tempo') },
  { format: 3, label: tr('3-Player Tables'), icon: '👥', description: tr('3-player dynamic pacing and opportunistic scoring') },
  { format: 4, label: tr('4-Player Tables'), icon: '🏰', description: tr('Full 4-player diplomatic resilience and multi-threat navigation') },
];

/** formatCards returns the player's GlickoD rating in each format for the reset mode, as upstream's four cards show them. */
export function formatCards(player: Player, reset: ResetMode): FormatCard[] {
  const model = pageModel('glicko2_daneo', reset);
  return FORMAT_CARDS.map((c) => ({ ...c, rating: shownRating(ratingIn(player, model, c.format), player.list) }));
}

const DAY = 86_400_000;
const day = (d: string | null) => Date.parse(`${d ?? '1900-01-01'}T00:00:00Z`);

/**
 * isProvisional applies upstream's rule: fewer than 15 games in the format, unless the player's last game is more
 * than a year before the newest game anyone played. A missing date counts as 1900, as upstream's does.
 */
export function isProvisional(player: Player, format: Format): boolean {
  const games = player.games.find((g) => g.format === format)?.games ?? 0;
  const idle = (day(player.newest_game) - day(player.last_played)) / DAY > 365;
  return games < PROVISIONAL_BELOW && !idle;
}

export type ChartMode = 'continuous' | 'softer' | 'all';
export type ChartCurve = 'expected' | 'conservative' | 'all';
export type ChartScale = 'perspective' | 'linear';
export type ChartTiers = 'on' | 'off';
export type ChartMedals = 'on' | 'off';

export interface ChartSeriesLine {
  key: string;
  label: string;
  /** The role tokens of the line's colour and of the fill under it. */
  color: string;
  fill?: string;
  borderDash?: number[];
  curve: 'expected' | 'conservative';
  data: (number | null)[];
  points?: ChartPoint[];
}

/** isLivePoint reports whether a history point is Live: dated after the run's list closed (liveAfter, null for a run that kept none). */
export function isLivePoint(date: string | undefined, liveAfter: string | null): boolean {
  return date !== undefined && liveAfter !== null && date > liveAfter;
}

/** pointTitle names a history point in the chart's tooltip: its date, marked when it is Live. */
export function pointTitle(date: string | undefined, liveAfter: string | null): string {
  if (date === undefined) return '';
  return isLivePoint(date, liveAfter) ? tr('{date} · Live: this month so far', { date }) : date;
}

/** The chart's lines: one value per label and engine, null where the engine has none. */
export interface ChartData {
  labels: string[];
  series: Record<Engine, (number | null)[]>;
  lines: ChartSeriesLine[];
  minDate?: string;
  maxDate?: string;
}

/** Single coordinate point for scaled time charts. */
export interface ChartPoint {
  x: number;
  y: number | null;
  date: string;
}

/** Golden Ratio phi used for perspective time compression. */
export const PHI = 1.618033988749895;

/** Golden Ratio phi squared (~2.618) used for perspective recency acceleration. */
export const PHI_SQUARED = PHI * PHI;

/**
 * goldenTimeWarp maps an ISO date string to a percentage [0, 100] along the X axis
 * using a power-law recency lens x(tau) = 100 * ((1 - alpha) * tau^phi^2 + alpha * tau).
 * This gives the current year a large share of the space (~40%), with every earlier year
 * smoothly and progressively smaller while ensuring all year markers fit without collision.
 */
export function goldenTimeWarp(date: string, minDate: string, maxDate: string): number {
  const t = new Date(date).getTime();
  const tMin = new Date(minDate).getTime();
  const tMax = new Date(maxDate).getTime();
  if (tMax <= tMin) return 50;
  if (t <= tMin) return 0;
  if (t >= tMax) return 100;

  const tau = (t - tMin) / (tMax - tMin);
  const alpha = 0.12;
  const warped = (1 - alpha) * Math.pow(tau, PHI_SQUARED) + alpha * tau;
  return Math.round(warped * 1000) / 10;
}

export function linearTimeWarp(date: string, minDate: string, maxDate: string): number {
  const t = new Date(date).getTime();
  const tMin = new Date(minDate).getTime();
  const tMax = new Date(maxDate).getTime();
  if (tMax <= tMin) return 50;
  if (t <= tMin) return 0;
  if (t >= tMax) return 100;
  return Math.round(((t - tMin) / (tMax - tMin)) * 1000) / 10;
}

export interface ChartTick {
  x: number;
  label: string;
  isYear?: boolean;
}

/** chartTicks produces horizontal ticks for the chosen scale, labels at least gap percent apart: every year has a tick, labelled where it fits. */
export function chartTicks(minDate: string, maxDate: string, scale: ChartScale, gap = 2.5): ChartTick[] {
  const tMin = new Date(minDate).getTime();
  const tMax = new Date(maxDate).getTime();
  if (tMax <= tMin) return [{ x: 50, label: maxDate, isYear: true }];

  const warp = (d: string) => (scale === 'perspective' ? goldenTimeWarp(d, minDate, maxDate) : linearTimeWarp(d, minDate, maxDate));

  const startYear = new Date(minDate).getUTCFullYear();
  const endYear = new Date(maxDate).getUTCFullYear();

  const yearTicks: ChartTick[] = [];
  for (let y = startYear; y <= endYear; y++) {
    const iso = `${y}-01-01`;
    const t = new Date(iso).getTime();
    if (t >= tMin && t <= tMax) {
      yearTicks.push({ x: warp(iso), label: String(y), isYear: true });
    }
  }

  const monthNames = Array.from({ length: 12 }, (_, m) => new Date(Date.UTC(2026, m, 1)).toLocaleDateString(pageLanguage(), { month: 'short', timeZone: 'UTC' }));
  const startMonth = new Date(minDate).getUTCMonth();
  const startLabel =
    startMonth === 0 && new Date(minDate).getUTCDate() <= 15
      ? String(startYear)
      : `${monthNames[startMonth]} '${String(startYear).slice(2)}`;
  const startTick: ChartTick = {
    x: 0,
    label: startLabel,
    isYear: startMonth === 0 && new Date(minDate).getUTCDate() <= 15,
  };

  const monthTicks: ChartTick[] = [];
  const msYear = 365.25 * 24 * 3600 * 1000;
  const totalSpan = tMax - tMin;
  const recentCutoff = totalSpan <= 2.5 * msYear ? tMin : tMax - 1.5 * msYear;
  const recentStart = new Date(Math.max(tMin, recentCutoff));

  const cur = new Date(Date.UTC(recentStart.getUTCFullYear(), recentStart.getUTCMonth(), 1));
  while (cur.getTime() <= tMax) {
    if (cur.getTime() >= tMin) {
      const month = cur.getUTCMonth();
      if (month % 2 === 0 && month !== 0) {
        const label = `${monthNames[month]} '${String(cur.getUTCFullYear()).slice(2)}`;
        const iso = cur.toISOString().slice(0, 10);
        monthTicks.push({ x: warp(iso), label, isYear: false });
      }
    }
    cur.setUTCMonth(cur.getUTCMonth() + 1);
  }

  const endTick: ChartTick = { x: 100, label: maxDate.slice(0, 7), isYear: false };

  // Year ticks are guaranteed and never skipped so the user sees every year on the grid.
  const allTicks: ChartTick[] = [...yearTicks];
  // An edge label is aligned inwards, so it needs half a label more room than a centred one.
  const room = (a: ChartTick, b: ChartTick) => (a.x === 0 || a.x === 100 || b.x === 0 || b.x === 100 ? 1.5 * gap : gap);
  for (const candidate of [startTick, ...monthTicks, endTick]) {
    const collides = allTicks.some((t) => Math.abs(t.x - candidate.x) < room(t, candidate));
    if (!collides) {
      allTicks.push(candidate);
    }
  }

  allTicks.sort((a, b) => a.x - b.x);
  // A year too close to the label before it keeps its grid line but shows no label.
  let shown: ChartTick | undefined;
  return allTicks.map((t) => {
    if (shown !== undefined && t.x - shown.x < room(shown, t)) return { ...t, label: '' };
    shown = t;
    return t;
  });
}

/** labelGap is the room an x-axis label needs on a chart widthPx wide, in percent of the axis, never under 2.5. */
export function labelGap(widthPx: number): number {
  return Math.max(2.5, (100 * 60) / widthPx);
}

export interface ChartYTick {
  y: number;
  rating: number;
  label: string;
  isTier: boolean;
  isBreak?: boolean;
}

export interface ChartYScale {
  axisMin: number;
  axisMax: number;
  fMin: number;
  fMax: number;
  hasLowerTail: boolean;
  hasUpperTail: boolean;
  warpY: (rating: number) => number;
  ticks: ChartYTick[];
}

/**
 * chartYScale determines the vertical scaling transformation and tick placements.
 * In perspective mode, the active recent rating band occupies ~75% of the vertical canvas,
 * while historical tails (e.g. low starting ratings or ancient peaks) are strongly compressed
 * into compact margins, ensuring the entire career trajectory remains 100% visible and unclipped
 * with sharp, unmistakable visual scaling contrast.
 */
export function chartYScale(
  history: PlayerHistory | null,
  scale: ChartScale = 'perspective',
  mode: ChartMode = 'continuous',
  curve: ChartCurve = 'expected',
  engines?: ReadonlySet<string>,
): ChartYScale | null {
  if (!history || history.series.length === 0) return null;
  const allDates = [...new Set(history.series.flatMap((s) => s.points.map((p) => p.date)))].sort();
  if (allDates.length === 0) return null;

  const maxDate = allDates[allDates.length - 1];
  const maxTime = new Date(maxDate).getTime();
  const ms18Months = 1.5 * 365.25 * 24 * 3600 * 1000;
  const recentThreshold = maxTime - ms18Months;

  const visiblePoints: number[] = [];
  const recentPoints: number[] = [];

  for (const s of history.series) {
    if (mode === 'continuous' && s.model.includes('_softer')) continue;
    if (mode === 'softer' && !s.model.includes('_softer')) continue;
    if (engines && !engines.has(s.model.replace('_softer', ''))) continue;
    for (const p of s.points) {
      const isRecent = new Date(p.date).getTime() >= recentThreshold;
      if (curve === 'expected' || curve === 'all') {
        visiblePoints.push(p.rating);
        if (isRecent) recentPoints.push(p.rating);
      }
      if (curve === 'conservative' || curve === 'all') {
        visiblePoints.push(p.c_rating);
        if (isRecent) recentPoints.push(p.c_rating);
      }
    }
  }

  if (visiblePoints.length === 0) return null;

  const allMax = Math.max(...visiblePoints);
  const allMin = Math.min(...visiblePoints);
  const recentMax = recentPoints.length > 0 ? Math.max(...recentPoints) : allMax;
  const recentMin = recentPoints.length > 0 ? Math.min(...recentPoints) : allMin;

  const tiers = [1400, 1600, 1800, 2000, 2200];

  if (scale === 'linear') {
    let axisMin = Math.floor((allMin - 15) / 50) * 50;
    const axisMax = Math.ceil((allMax + 15) / 50) * 50;
    if (axisMax - axisMin < 100) axisMin = axisMax - 100;
    const span = axisMax - axisMin;
    const warpY = (r: number) => 5 + ((r - axisMin) / span) * 90;
    const ticks: ChartYTick[] = [];
    const step = span > 400 ? 100 : 50;
    for (let r = axisMin; r <= axisMax; r += step) {
      ticks.push({ y: Math.round(warpY(r) * 10) / 10, rating: r, label: String(r), isTier: tiers.includes(r) });
    }
    return { axisMin, axisMax, fMin: axisMin, fMax: axisMax, hasLowerTail: false, hasUpperTail: false, warpY, ticks };
  }

  // Perspective mode: active recent band receives primary space, historical tails compressed into margins
  const fMax = Math.ceil((recentMax + 15) / 50) * 50;
  let fMin = Math.floor((recentMin - 25) / 50) * 50;
  if (fMax - fMin < 100) fMin = fMax - 100;

  const allMinAxis = Math.min(fMin, Math.floor((allMin - 15) / 50) * 50);
  const allMaxAxis = Math.max(fMax, Math.ceil((allMax + 15) / 50) * 50);

  const focalSpan = fMax - fMin;
  const lowerSpan = fMin - allMinAxis;
  const upperSpan = allMaxAxis - fMax;

  let hFocal = 90;
  let hLower = 0;
  let hUpper = 0;

  // Maximum compressed slope is ~0.35 of the focal slope to guarantee clear visual contrast
  if (lowerSpan > 0 && upperSpan > 0) {
    hFocal = 66;
    const maxTailSlope = 0.35 * (hFocal / focalSpan);
    hLower = Math.max(5, Math.min(14, lowerSpan * maxTailSlope));
    hUpper = Math.max(5, Math.min(14, upperSpan * maxTailSlope));
  } else if (lowerSpan > 0) {
    hFocal = 76;
    const maxTailSlope = 0.35 * (hFocal / focalSpan);
    hLower = Math.max(6, Math.min(16, lowerSpan * maxTailSlope));
  } else if (upperSpan > 0) {
    hFocal = 76;
    const maxTailSlope = 0.35 * (hFocal / focalSpan);
    hUpper = Math.max(6, Math.min(16, upperSpan * maxTailSlope));
  }

  const yBottom = 5;
  const yLowerEnd = yBottom + hLower;
  const yFocalEnd = yLowerEnd + hFocal;

  function warpY(r: number): number {
    if (r <= fMin) {
      if (lowerSpan <= 0) return yLowerEnd;
      const u = Math.max(0, (r - allMinAxis) / lowerSpan);
      return yBottom + u * hLower;
    }
    if (r >= fMax) {
      if (upperSpan <= 0) return yFocalEnd;
      const u = Math.min(1, (r - fMax) / upperSpan);
      return yFocalEnd + u * hUpper;
    }
    const u = (r - fMin) / focalSpan;
    return yLowerEnd + u * hFocal;
  }

  const ticks: ChartYTick[] = [];
  const added = new Set<number>();

  function addTick(r: number, isTier = false, isBreak = false) {
    if (r < allMinAxis || r > allMaxAxis) return;
    if (added.has(r)) return;
    const yVal = Math.round(warpY(r) * 10) / 10;
    const tooClose = ticks.find((t) => Math.abs(t.y - yVal) < 4.0);
    if (tooClose) {
      if ((isTier || isBreak) && !tooClose.isTier) {
        tooClose.rating = r;
        tooClose.label = String(r);
        tooClose.y = yVal;
        tooClose.isTier = isTier || tooClose.isTier;
        tooClose.isBreak = isBreak || tooClose.isBreak;
      }
      return;
    }
    added.add(r);
    ticks.push({ y: yVal, rating: r, label: String(r), isTier, isBreak });
  }

  // 1. Focal zone
  const focalStep = focalSpan > 250 ? 100 : 50;
  for (let r = fMin; r <= fMax; r += focalStep) {
    const isBreak = (r === fMin && lowerSpan > 0) || (r === fMax && upperSpan > 0);
    addTick(r, tiers.includes(r), isBreak);
  }

  // 2. Lower tail
  if (lowerSpan > 0) {
    for (const t of tiers) {
      if (t >= allMinAxis && t < fMin) addTick(t, true);
    }
    const lowest = Math.min(...Array.from(added));
    if (lowest - allMinAxis >= 100) {
      addTick(allMinAxis);
    }
  }

  // 3. Upper tail
  if (upperSpan > 0) {
    for (const t of tiers) {
      if (t > fMax && t <= allMaxAxis) addTick(t, true);
    }
    const highest = Math.max(...Array.from(added));
    if (allMaxAxis - highest >= 100) {
      addTick(allMaxAxis);
    }
  }

  ticks.sort((a, b) => a.y - b.y);

  return {
    axisMin: allMinAxis,
    axisMax: allMaxAxis,
    fMin,
    fMax,
    hasLowerTail: lowerSpan > 0,
    hasUpperTail: upperSpan > 0,
    warpY,
    ticks,
  };
}

/** chartYBounds determines vertical min/max bounds, encompassing the full career without clipping. */
export function chartYBounds(
  history: PlayerHistory | null,
  scale: ChartScale = 'perspective',
  mode: ChartMode = 'continuous',
  curve: ChartCurve = 'expected',
  engines?: ReadonlySet<string>,
): { min: number; max: number } | null {
  const s = chartYScale(history, scale, mode, curve, engines);
  return s ? { min: s.axisMin, max: s.axisMax } : null;
}

/** A rating tier: its range, name and code, and the role tokens its band and top edge are drawn in. */
export interface RatingTier {
  min: number;
  max: number;
  name: string;
  code: string;
  band: string;
  edge?: string;
}

export const RATING_TIERS: readonly RatingTier[] = [
  { min: 0, max: 1399, name: tr('Bronze'), code: 'BRZ', band: '--band-bronze' },
  { min: 1400, max: 1599, name: tr('Silver'), code: 'SLV', band: '--band-silver' },
  { min: 1600, max: 1799, name: tr('Gold'), code: 'GLD', band: '--band-gold' },
  { min: 1800, max: 1999, name: tr('Master'), code: 'MST', band: '--band-master', edge: '--band-master-edge' },
  { min: 2000, max: 2199, name: tr('Grandmaster'), code: 'GM', band: '--band-gm', edge: '--band-gm-edge' },
  { min: 2200, max: 3000, name: tr('Supreme Grandmaster'), code: 'SGM', band: '--band-sgm', edge: '--band-sgm-edge' },
];


const tenth = (x: number) => Math.round(x * 10) / 10;

/**
 * chartData lines each engine's history up on every date any model has, in the continuous
 * or season-reset models and on the expected or conservative curve, or all selections at once.
 */
export function chartData(history: PlayerHistory, mode: ChartMode, curve: ChartCurve, scale: ChartScale = 'perspective'): ChartData {
  const labels = [...new Set(history.series.flatMap((s) => s.points.map((p) => p.date)))].sort();
  const minDate = labels[0];
  const maxDate = labels[labels.length - 1];
  const warp = (d: string) =>
    minDate && maxDate ? (scale === 'perspective' ? goldenTimeWarp(d, minDate, maxDate) : linearTimeWarp(d, minDate, maxDate)) : 50;
  const suffix = mode === 'softer' ? '_softer' : '';
  const series = {} as ChartData['series'];
  for (const engine of ENGINES) {
    const points = history.series.find((s) => s.model === engine + suffix)?.points ?? [];
    const at = new Map(points.map((p) => [p.date, tenth(curve === 'conservative' ? p.c_rating : p.rating)]));
    series[engine] = labels.map((d) => at.get(d) ?? null);
  }

  const lines: ChartSeriesLine[] = [];
  const modes: ('continuous' | 'softer')[] = mode === 'all' ? ['continuous', 'softer'] : [mode];
  const curves: ('expected' | 'conservative')[] = curve === 'all' ? ['expected', 'conservative'] : [curve];

  for (const m of modes) {
    for (const engine of ENGINES) {
      if (engine === 'glicko2_std' && m === 'softer') continue;
      const mSuffix = m === 'softer' ? '_softer' : '';
      const modelSeries = history.series.find((s) => s.model === engine + mSuffix);
      if (!modelSeries || modelSeries.points.length === 0) continue;

      const points = modelSeries.points;
      const atRating = new Map(points.map((p) => [p.date, tenth(p.rating)]));
      const atCRating = new Map(points.map((p) => [p.date, tenth(p.c_rating)]));

      const engineName = engine === 'glicko2_daneo' ? '👑 GlickoD' : 'Glicko-2 Standard';
      const modeLabel = modes.length > 1 ? (m === 'softer' ? ' (Season Reset)' : ' (Continuous)') : '';
      const role = engine === 'glicko2_daneo' ? (m === 'softer' ? '--model-daneo-reset' : '--model-daneo') : '--model-std';

      for (const c of curves) {
        const curveLabel = curves.length > 1 ? (c === 'conservative' ? ' (C)' : ' (E)') : '';
        const isDashed = c === 'conservative';
        lines.push({
          key: engine + '-' + m + '-' + c,
          label: engineName + modeLabel + curveLabel,
          color: role,
          fill: isDashed ? undefined : `${role}-wash`,
          borderDash: isDashed ? [5, 5] : undefined,
          curve: c,
          data: labels.map((d) => (c === 'conservative' ? atCRating.get(d) ?? null : atRating.get(d) ?? null)),
          points: labels.map((d) => {
            const y = c === 'conservative' ? atCRating.get(d) ?? null : atRating.get(d) ?? null;
            return { x: warp(d), y, date: d };
          }),
        });
      }
    }
  }

  return { labels, series, lines, minDate, maxDate };
}
/** signedDelta writes a change as upstream writes ΔR: one decimal, a sign unless it rounds to zero, a dash for none. */
export function signedDelta(delta: number | null): string {
  return delta === null ? '—' : signed(delta, 1);
}

export type RivalKey = 'name' | 'games' | 'wins' | 'losses' | 'draws' | 'win_rate';

/** The rivals table's filter, minimum, expansion and sort. */
export interface RivalsView {
  filter: string;
  minGames: number;
  expanded: boolean;
  sort: Sort<RivalKey>;
}

/**
 * visibleRivals applies upstream's rivals table: sorted by the chosen column, a long table's first rows unless expanded; a name
 * filter or a minimum shows every match.
 */
export function visibleRivals(rivals: readonly Rival[], view: RivalsView): Rival[] {
  const sorted = sortRows(rivals, RIVAL_COLUMNS, view.sort);
  const filter = view.filter.trim().toLowerCase();
  if (filter === '' && view.minGames <= 1) return shownRows(sorted, view.expanded);
  return sorted.filter((r) => r.games >= view.minGames && r.name.toLowerCase().includes(filter));
}

/** RIVAL_COLUMNS are the rivals table's sortable columns: names ascending first, numbers descending. */
export const RIVAL_COLUMNS: SortColumns<Rival, RivalKey> = {
  name: { value: (r) => r.name, first: 'asc' },
  games: { value: (r) => r.games, first: 'desc' },
  wins: { value: (r) => r.wins, first: 'desc' },
  losses: { value: (r) => r.losses, first: 'desc' },
  draws: { value: (r) => r.draws, first: 'desc' },
  win_rate: { value: (r) => r.win_rate, first: 'desc' },
};

/** What the reader has chosen on a player's matrix page; the engine comes from the player page. */
export interface MatrixView {
  name: string;
  engine: Engine;
  reset: ResetMode;
  format: Format;
  year: number | null;
}

/** parseMatrixView reads the matrix page's choices, falling back to the remembered ones. */
export function parseMatrixView(params: URLSearchParams, remembered: Remembered): MatrixView {
  const { engine, reset, format } = parseView(params, remembered);
  const y = params.get('year') ?? '';
  const year = /^\d{4}$/.test(y) && Number(y) >= 2000 && Number(y) <= 2100 ? Number(y) : null;
  return { name: params.get('name') ?? '', engine, reset, format, year };
}

/** matrixParams writes the matrix page's choices, the year only when one is chosen. */
export function matrixParams(view: MatrixView): URLSearchParams {
  const p = new URLSearchParams({ name: view.name, model: view.engine, format: String(view.format), reset_mode: view.reset });
  if (view.year !== null) p.set('year', String(view.year));
  return p;
}

/** matrixHref returns the address of a player's matrix page in the player page's model, reset mode and format, or by name alone (the remembered choices) from a page with none. */
export function matrixHref(name: string, view?: Pick<PlayerView, 'engine' | 'reset' | 'format'>): string {
  if (view === undefined) return `/ratings/player/matrix/?${new URLSearchParams({ name })}`;
  return `/ratings/player/matrix/?${matrixParams({ name, engine: view.engine, reset: view.reset, format: view.format, year: null })}`;
}

/** profileHref returns the address of a player's page in the matrix page's model, reset mode and format. */
export function profileHref(name: string, view: Pick<MatrixView, 'engine' | 'reset' | 'format'>): string {
  return `/ratings/player/?${playerParams({ name, engine: view.engine, reset: view.reset, format: view.format, matchPage: 1 })}`;
}

/** runYears returns the years of a run's first and last games, or null when either is missing. */
export function runYears(first: string | null, last: string | null): [number, number] | null {
  if (first === null || last === null) return null;
  return [Number(first.slice(0, 4)), Number(last.slice(0, 4))];
}

/** seatName returns a readable turn order label for seat number. */
export function seatName(seat: number): string {
  switch (seat) {
    case 1:
      return tr('Seat 1 (Starting)');
    case 2:
      return tr('Seat 2');
    case 3:
      return tr('Seat 3');
    case 4:
      return tr('Seat 4');
    default:
      return tr('Seat {seat}', { seat });
  }
}

/** seatDeltaClass returns the CSS class for a winrate delta: positive (green), negative (red), or neutral. */
export function seatDeltaClass(delta: number): 'delta-pos' | 'delta-neg' | 'delta-zero' {
  if (delta > 0) return 'delta-pos';
  if (delta < 0) return 'delta-neg';
  return 'delta-zero';
}

export interface ChartOptionsState {
  scale: ChartScale;
  tiers: ChartTiers;
  medals: ChartMedals;
  mode: ChartMode;
  curve: ChartCurve;
  engines: ReadonlySet<string>;
}

/** hasProfileOptions reports whether any profile-wide or chart option differs from its default. */
export function hasProfileOptions(view: PlayerView, chart: ChartOptionsState): boolean {
  const pageActive = (view.ranking !== undefined && view.ranking !== 'community') || view.reset !== 'continuous' || view.engine !== 'glicko2_daneo';
  const chartActive =
    chart.scale !== 'perspective' ||
    chart.tiers !== 'on' ||
    chart.medals !== 'on' ||
    chart.mode !== 'continuous' ||
    chart.curve !== 'expected' ||
    chart.engines.size !== 1 ||
    !chart.engines.has('glicko2_daneo');
  return pageActive || chartActive;
}


/** averageCulture writes an average culture to a tenth, or a dash where no game recorded culture (placings only). */
export function averageCulture(avg: number | null): string {
  return avg === null ? '—' : avg.toFixed(1);
}
