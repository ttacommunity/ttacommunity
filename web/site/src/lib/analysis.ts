/** Upstream's model analysis in the browser: its model list, composite score, ranking and curve filters. */
import { tr } from '@ttac/shared/i18n';
import { count, signed } from '@ttac/shared/numbers';
import { titleName } from './leaderboard-display';
import type { SortColumns } from '@ttac/shared/sort';
import type { Activity, CalibrationRow, CountryRatings, Format, SeatStatsGroup, SeatTierBand, TitleCode } from '@ttac/shared/ratings';

export type { CountryRatings };

export type Family = 'glicko2_daneo' | 'glicko2_std';
export type Reset = 'continuous' | 'softer';
export type EvalMode = CalibrationRow['mode'];

export interface ModelInfo {
  key: CalibrationRow['model'];
  name: string;
  family: Family;
  reset: Reset;
  colour: string;
  verdict: string;
}

const m = (
  key: ModelInfo['key'],
  name: string,
  family: Family,
  reset: Reset,
  colour: string,
  verdict: string,
): ModelInfo => ({ key, name, family, reset, colour, verdict });

/** MODELS is upstream's MODEL_METADATA, in its order (ties in the ranking keep it). */
export const MODELS: readonly ModelInfo[] = [
  m('glicko2_daneo', 'GlickoD (Continuous)', 'glicko2_daneo', 'continuous', '--model-daneo', tr('★ The Premier Flagship — Golden ratio multiplayer information decomposition (φ^(N-2)), 15-game re-calibration, and bilateral composite variance.')),
  m('glicko2_daneo_softer', 'GlickoD (Season Reset)', 'glicko2_daneo', 'softer', '--model-daneo-reset', tr('★ Peak Statistical & Competitive Harmony — Golden Ratio decomposition with Season Reset (α ≈ 1.45, λ ≈ 0.12), 15-game re-calibration, and all-time record 0.24% ECE.')),
  m('glicko2_std', tr('Glicko-2 Standard (Continuous)'), 'glicko2_std', 'continuous', '--model-std', tr('★ High Forward Responsiveness — Standard pairwise Elo dynamics; classical odometer benchmark.')),
];

const clamp = (x: number) => Math.max(0, Math.min(1, x));
const fixed = (x: number, places: number) => Number(x.toFixed(places));

/** compositeScore is upstream's 0–100 index: Brier and ECE 35% each, log loss and accuracy 15% each. */
export function compositeScore(brier: number, ece: number, logLoss: number, accuracy: number): number {
  const b = clamp((0.25 - brier) / 0.1);
  const e = clamp((0.08 - ece) / 0.08);
  const l = clamp((0.7 - logLoss) / 0.25);
  const a = clamp((accuracy - 50) / 30);
  return fixed(100 * (0.35 * b + 0.35 * e + 0.15 * l + 0.15 * a), 1);
}

export type RankedModel = ModelInfo & {
  rank: number;
  brier: number;
  ece: number;
  ecePct: number;
  logLoss: number;
  accuracy: number;
  pIstPct: number;
  pSollPct: number;
  pDeltaPct: number;
  composite: number;
  actuals: number[];
};

/**
 * rankModels ranks every model for an evaluation mode and format by composite score, best first, with the favourite's
 * actual (Ist) and predicted (Soll) win rate averaged over the bins. A model without a row gets upstream's
 * placeholder figures.
 */
export function rankModels(rows: readonly CalibrationRow[], mode: EvalMode, format: Format): RankedModel[] {
  const ranked = MODELS.map((info): RankedModel => {
    const r = rows.find((x) => x.mode === mode && x.format === format && x.model === info.key);
    if (r === undefined) {
      const composite = compositeScore(0.214, 0.015, 0.62, 64.5);
      return { ...info, rank: 0, brier: 0.214, ece: 0.015, ecePct: 1.5, logLoss: 0.62, accuracy: 64.5, pIstPct: 65, pSollPct: 65, pDeltaPct: 0, composite, actuals: [] };
    }
    const { preds, actuals, counts } = r.bins;
    const total = counts.reduce((s, c) => s + c, 0);
    const soll = total > 0 ? preds.reduce((s, p, i) => s + p * (counts[i] ?? 0), 0) / total : 0.65;
    const ist = total > 0 ? actuals.reduce((s, a, i) => s + a * (counts[i] ?? 0), 0) / total : 0.65;
    const brier = fixed(r.brier, 4);
    const ece = fixed(r.ece, 4);
    const logLoss = r.log_loss === null ? 0.62 : fixed(r.log_loss, 4);
    const accuracy = r.accuracy === null ? 64 : fixed(r.accuracy, 1);
    return {
      ...info,
      rank: 0,
      brier,
      ece,
      ecePct: fixed(r.ece * 100, 2),
      logLoss,
      accuracy,
      pIstPct: fixed(ist * 100, 1),
      pSollPct: fixed(soll * 100, 1),
      pDeltaPct: fixed((ist - soll) * 100, 1),
      composite: compositeScore(brier, ece, logLoss, accuracy),
      actuals,
    };
  });
  return ranked.sort((a, b) => b.composite - a.composite).map((x, i) => ({ ...x, rank: i + 1 }));
}

/** The analysis selector's engine and reset filters. */
export interface AnalysisFilters {
  engines: ReadonlySet<Family>;
  resets: ReadonlySet<Reset>;
}

/** activeModels are the curves drawn: the chosen engines in the chosen reset modes. The table lists every model, drawn ones highlighted. */
export function activeModels(f: AnalysisFilters): ModelInfo['key'][] {
  return MODELS.filter((i) => f.engines.has(i.family) && f.resets.has(i.reset)).map((i) => i.key);
}

/** eceClass is upstream's colour for an ECE percentage. */
export function eceClass(pct: number): 'good' | 'fair' | 'poor' {
  return pct < 1.5 ? 'good' : pct < 2.5 ? 'fair' : 'poor';
}

export const MODE_NAMES: Record<EvalMode, string> = { standard: tr('Standard (Match-Time)'), walk_forward: tr('Walk-Forward (Out-of-Sample)') };

/** parseAnalysisParams reads the address's eval_mode and format, falling back to the remembered format, as upstream's session. */
export function parseAnalysisParams(params: URLSearchParams, remembered: { format?: Format }): { mode: EvalMode; format: Format } {
  const m = params.get('eval_mode');
  const f = Number(params.get('format') ?? NaN);
  const format = ([0, 2, 3, 4] as const).find((x) => x === f) ?? remembered.format ?? 0;
  return { mode: m === 'walk_forward' ? 'walk_forward' : 'standard', format };
}

const AGREEMENT_FAMILY: Record<Family, string> = { glicko2_daneo: 'GlickoD', glicko2_std: 'G2 Std' };

/** agreementName is a model's name on upstream's agreement cards. */
export function agreementName(key: ModelInfo['key']): string {
  const info = MODELS.find((i) => i.key === key);
  if (info === undefined) return key;
  const family = AGREEMENT_FAMILY[info.family];
  if (info.reset === 'softer') return tr('{family} (Season Reset)', { family });
  return info.family === 'glicko2_daneo' ? family : tr('{family} (Career)', { family });
}


/** formatCards returns the activity page's total games and its cards for 3-, 2- and 4-player games, from the run's counts. */
export function formatCards(formats: Activity['formats']) {
  const of = (f: Format) => formats.find((x) => x.format === f) ?? { games: 0, pairs: 0 };
  const card = (format: Format, name: string, note: (pairs: string) => string) => ({
    format,
    name,
    note: note(count(of(format).pairs)),
    games: of(format).games,
  });
  return {
    total: formats.reduce((sum, f) => sum + f.games, 0),
    cards: [
      card(3, tr('3-Player Games'), (p) => tr('Most popular tournament format ({count} pairwise duels)', { count: p })),
      card(2, tr('2-Player (Duels)'), (p) => tr('Pure 1v1 heads-up duels ({count} pairwise games)', { count: p })),
      card(4, tr('4-Player Games'), (p) => tr('Full table political strategy ({count} pairwise duels)', { count: p })),
    ],
  };
}

const FORMAT_EVENT = 'analysis-format';

/** announceFormat tells the analysis page's other parts that the reader chose format. */
export function announceFormat(target: EventTarget, format: Format): void {
  target.dispatchEvent(new CustomEvent<Format>(FORMAT_EVENT, { detail: format }));
}

/** onFormat calls listen with each format announced on target, and returns a function that stops it. */
export function onFormat(target: EventTarget, listen: (format: Format) => void): () => void {
  const handler = (e: Event) => listen((e as CustomEvent<Format>).detail);
  target.addEventListener(FORMAT_EVENT, handler);
  return () => target.removeEventListener(FORMAT_EVENT, handler);
}

/** titleLabel is a title's name on the activity page. */
export function titleLabel(code: TitleCode): string {
  return titleName(code);
}

export type CountryColumn = 'rank' | 'country' | 'players' | 'gm' | 'm_plus' | 'p_plus' | 'all';

/** COUNTRY_COLUMNS are the countries table's sortable columns, each ascending first as upstream's table sorts; a missing average sorts last. */
export const COUNTRY_COLUMNS: SortColumns<CountryRatings & { rank: number }, CountryColumn> = {
  rank: { value: (r) => r.rank, first: 'asc' },
  country: { value: (r) => r.country, first: 'asc' },
  players: { value: (r) => r.players, first: 'asc' },
  gm: { value: (r) => r.gm, first: 'asc' },
  m_plus: { value: (r) => r.m_plus, first: 'asc' },
  p_plus: { value: (r) => r.p_plus, first: 'asc' },
  all: { value: (r) => r.all, first: 'asc' },
};

export interface SeatTierOption {
  value: string;
  label: string;
  tooltip: string;
}

/** seatTierOptions is the seat analysis' tier choice: every skill level, then each of tiers in the order given, named with its icon and the table averages it holds. */
export function seatTierOptions(tiers: readonly SeatTierBand[]): SeatTierOption[] {
  return [
    { value: 'all', label: tr('All Skill Levels'), tooltip: tr('All matches regardless of rating') },
    ...tiers.map((t) => ({ value: t.tier, label: `${t.icon} ${t.name}`, tooltip: tr('{name} tables (Table Glicko-D avg {rating})', { name: t.name, rating: tierRange(t) }) })),
  ];
}

/** tierRange is the table averages a tier holds, as "≥ 1750", "1625–1749", "< 1375", or "any" for the only tier. */
function tierRange(t: SeatTierBand): string {
  if (t.min_rating === null) return t.below_rating === null ? 'any' : `< ${t.below_rating}`;
  if (t.below_rating === null) return `≥ ${t.min_rating}`;
  return `${t.min_rating}–${t.below_rating - 1}`;
}

/** seatDelta returns the seat advantage delta in percentage points relative to equal probability (100 / playerCount). */
export function seatDelta(winRate: number, playerCount: number): number {
  if (playerCount <= 0) return 0;
  const parity = 100 / playerCount;
  const rounded = Number((winRate - parity).toFixed(2));
  return Object.is(rounded, -0) ? 0 : rounded;
}


/** seatSpread returns the first seat's win rate less the last seat's, in points to two places; null without every seat. */
export function seatSpread(group: SeatStatsGroup | undefined): number | null {
  if (group === undefined || group.seats.length < group.player_count) return null;
  const spread = Number((group.seats[0].win_rate - group.seats[group.player_count - 1].win_rate).toFixed(2));
  return Object.is(spread, -0) ? 0 : spread;
}

/** seatDeltaText formats the delta with explicit sign and two decimal places (e.g. "+2.47%"). */
export function seatDeltaText(delta: number): string {
  return `${signed(delta, 2)}%`;
}

