/** How the leaderboard shows models, formats and numbers, in upstream's wording and precision. */
import { tr } from '@ttac/shared/i18n';
import { titleName, type Format, type Model, type TitleCode } from '@ttac/shared/ratings';
import type { ResetMode } from './leaderboard-view';

const formatNames: Record<Format, string> = { 0: 'All Formats', 2: '2-Player (Duel)', 3: '3-Player', 4: '4-Player' };

const engineNames: Record<string, string> = { glicko2_daneo: 'GlickoD', glicko2_std: 'Glicko-2 Standard' };

/** formatName returns upstream's name for a format. */
export function formatName(format: Format): string {
  return tr(formatNames[format]);
}

/** engineName returns upstream's name for a model's engine, without its reset mode. */
export function engineName(model: Model): string {
  const engine = model.replace(/_softer$/, '');
  return engineNames[engine] ?? engine;
}

const engineNotes: Record<string, string> = { glicko2_std: 'Standard 1v1 naive baseline' };

/** engineNote returns upstream's short description of a model's engine, or '' for GlickoD. */
export function engineNote(model: Model): string {
  return tr(engineNotes[model.replace(/_softer$/, '')] ?? '');
}

/** RESET_MODES are the season reset modes in upstream's order, with its names (a shorter one for a phone where it is long) and descriptions. */
export const RESET_MODES: readonly { value: ResetMode; name: string; short?: string; desc: string }[] = [
  { value: 'continuous', name: tr('Continuous (Career)'), short: tr('Continuous'), desc: tr('Standard uninterrupted career rating trajectory across all tournament history') },
  { value: 'softer', name: tr('Season Reset'), desc: tr('Gentle annual reset balancing career achievement with current season form') },
];

/** resetName returns upstream's name for a reset mode. */
export function resetName(mode: ResetMode): string {
  return tr(RESET_MODES.find((m) => m.value === mode)?.name ?? '');
}

/** resetModeName returns upstream's name for a model's season reset mode. */
export function resetModeName(model: Model): string {
  return resetName(model.includes('_softer') ? 'softer' : 'continuous');
}

/** modelLabel names a model by its engine, then its reset mode when it is not the default. */
export function modelLabel(model: Model): string {
  const parts = [engineName(model)];
  if (model.includes('_softer')) parts.push(tr('Season Reset'));
  return parts.join(' · ');
}

/** rank returns "#n", or a dash for an unranked player. */
export function rank(n: number | null): string {
  return n === null ? '–' : `#${n}`;
}

/** isTopThree reports whether a rank gets upstream's gold highlight. */
export function isTopThree(n: number | null): boolean {
  return n !== null && n <= 3;
}

/** Decimal places shown on ratings: whole numbers by default, or one decimal. */
export type RatingDecimals = 0 | 1;

/** cRating shows a conservative rating rounded to decimals (whole numbers by default). */
export function cRating(value: number, decimals: RatingDecimals = 0): string {
  return value.toFixed(decimals);
}

/** rating shows a rating rounded to decimals (whole numbers by default). */
export function rating(value: number, decimals: RatingDecimals = 0): string {
  return value.toFixed(decimals);
}

/** rd shows a rating deviation as "±n" or "±n.n". */
export function rd(value: number, decimals: RatingDecimals = 0): string {
  return `±${value.toFixed(decimals)}`;
}

/** winRate shows a percentage to one place. */
export function winRate(value: number): string {
  return `${value.toFixed(1)}%`;
}

export { titleName };

/** A title badge as shown: its code (its colour), the text on it and the hover text. */
export type TitleBadgeView = { code: TitleCode; text: string; hover: string };

/** titleBadge shows a run's title: a Super GM as GM in its own colour (as upstream), the reason or else the title's name on hover; null for none. */
export function titleBadge(title: { code: TitleCode; reason?: string } | null, long = false): TitleBadgeView | null {
  if (title === null) return null;
  return { code: title.code, text: titleText(title.code, long), hover: title.reason || titleName(title.code) };
}

/** titleText is a title badge's words: its code where room is short (a Super GM as GM, its crown from CSS), else its name, World Champion with 💎. */
export function titleText(code: TitleCode, long: boolean): string {
  if (!long) return code === 'SGM' ? 'GM' : code;
  return code === 'WC' ? `💎 ${titleName(code)}` : titleName(code);
}

/** badgeHover is an admin badge's hover text: its description, or its label when it has none. */
export function badgeHover(badge: { label: string; description: string }): string {
  return badge.description || badge.label;
}

/** flagSrc returns the path of a country's flag image. */
export function flagSrc(country: string): string {
  return `/flags/${country.toLowerCase()}.svg`;
}

/** delta shows a rating change as upstream: an arrow and one decimal, or a dash within ±0.05. */
export function delta(value: number): { text: string; kind: 'delta-pos' | 'delta-neg' | 'delta-zero' } {
  if (value > 0.05) return { text: `↑+${value.toFixed(1)}`, kind: 'delta-pos' };
  if (value < -0.05) return { text: `↓${value.toFixed(1)}`, kind: 'delta-neg' };
  return { text: '—0.0', kind: 'delta-zero' };
}
