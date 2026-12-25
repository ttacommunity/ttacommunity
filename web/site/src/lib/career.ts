/** Upstream's career box and head-to-head popup: its year scoring and shared-game tally. */
import { tr } from '@ttac/shared/i18n';
import type { CareerYear, Format, Player, TitleCode, VersusMatch } from '@ttac/shared/ratings';
import { trackName } from '@ttac/shared/tracks';
import { formatName } from './leaderboard-display';

type Peak = Player['peak'];

/** The bonus for the best title held in a year: upstream's, with the World Championship's silver (WCS) and bronze (WCB). */
const TITLE_BONUS: Record<TitleCode, number> = { WC: 150, SGM: 100, WCS: 85, WCB: 70, GM: 60, M: 40, P: 25, G: 15, S: 5, B: 0, W: -5 };

/** The ranking of titles, best first: upstream's, with WCS and WCB after SGM. */
const TITLE_ORDER: Record<TitleCode, number> = { WC: 0, SGM: 1, WCS: 2, WCB: 3, GM: 4, M: 5, P: 6, G: 7, S: 8, B: 9, W: 10 };

/** A scored career year, with the title the box shows for it. */
export type ScoredYear = CareerYear & { score: number; title: TitleCode | null };

/**
 * scoreYears scores each year as upstream: wins·1.5 + win rate·2 + (peak rating − 1500)·0.4 + the year's title
 * bonus, plus 30 in the career peak's year, rounded to 0.1.
 */
export function scoreYears(years: readonly CareerYear[], peak: Peak): ScoredYear[] {
  return years.map((y) => ({ ...y, score: Math.round(rawScore(y, peak) * 10) / 10 }));
}

function rawScore(y: CareerYear, peak: Peak): number {
  const bonus = (y.title === null ? 0 : TITLE_BONUS[y.title]) + (peak?.year === y.year ? 30 : 0);
  return y.wins * 1.5 + y.win_rate * 2 + (y.peak_rating ? (y.peak_rating - 1500) * 0.4 : 0) + bonus;
}

/**
 * careerPeakYear picks upstream's Peak Career Season: the first year with the highest score. Without its own title
 * it shows the career peak's. It returns null without years.
 */
export function careerPeakYear(years: readonly CareerYear[], peak: Peak): ScoredYear | null {
  // Upstream compares the unrounded scores.
  const scored = scoreYears(years, peak);
  let best: ScoredYear | null = null;
  let bestRaw = -Infinity;
  for (let i = 0; i < scored.length; i++) {
    const raw = rawScore(years[i], peak);
    if (raw > bestRaw) {
      best = scored[i];
      bestRaw = raw;
    }
  }
  if (best !== null && best.title === null && peak !== null) best = { ...best, title: peak.code };
  return best;
}

/** isPeakHigher reports whether the career peak, with its year, outranks the current title, as upstream decides it. */
export function isPeakHigher(title: TitleCode | null, peak: Peak): boolean {
  if (peak === null || peak.year === null) return false;
  return title === null || TITLE_ORDER[peak.code] < TITLE_ORDER[title];
}

/** versusTally counts the shared games in a format (0 is all) and who finished ahead in each. */
export function versusTally(
  matches: readonly VersusMatch[],
  format: Format,
): { games: number; nameWins: number; otherWins: number; draws: number; rows: VersusMatch[] } {
  const rows = format === 0 ? [...matches] : matches.filter((m) => m.player_count === format);
  const nameWins = rows.filter((m) => m.name_place < m.other_place).length;
  const otherWins = rows.filter((m) => m.other_place < m.name_place).length;
  return { games: rows.length, nameWins, otherWins, draws: rows.length - nameWins - otherWins, rows };
}

/** Whether rated and unrated games are included in a panel. */
export interface GameRatingFilter {
  rated: boolean;
  unrated: boolean;
}

/** ratedFilterStatus describes which game types a GameRatingFilter selects, for screen readers. */
export function ratedFilterStatus(filter: GameRatingFilter): string {
  if (filter.rated && filter.unrated) return tr('Showing rated and unrated games');
  if (filter.rated) return tr('Showing rated games only');
  if (filter.unrated) return tr('Showing unrated games only');
  return tr('No game types selected');
}

/** versusFilterSummary names what a head-to-head shows: its format, its track and which games, in that order. */
export function versusFilterSummary(format: Format, track: string, filter: GameRatingFilter): string[] {
  const games = filter.rated && filter.unrated ? tr('Rated + Unrated') : filter.rated ? tr('Rated') : filter.unrated ? tr('Unrated') : tr('No games');
  return [formatName(format), trackName(track), games];
}
