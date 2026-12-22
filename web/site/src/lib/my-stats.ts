/** The account page's stats: the signed-in player's own figures from their games, as figure boxes. */
import type { components } from '@ttac/shared/api';
import { count, score, signed } from '@ttac/shared/numbers';
import type { Format, Player, PlayerCareer, PlayerRating } from '@ttac/shared/ratings';
import { AccountApiError, failureMessage } from './account';
import { tournamentGameHref } from './catalogue-view';
import { monthName } from './leaderboard-view';
import { shownRating, unrankedReason } from './player-view';

export type MyStats = components['schemas']['MyStats'];
export type MyFormatStats = components['schemas']['MyFormatStats'];
export type MyRatingYear = components['schemas']['MyRatingYear'];

/** A figure box: what it counts, the figure, the note under it, a link for the note (the game it names), and whether it is a win. */
export type StatCard = { label: string; value: string; note: string; href?: string; win?: boolean };

type NamedGame = MyFormatStats['biggest_win'] | MyFormatStats['highest'];

/** gameHref returns the address of a named game on its tournament's page, or undefined for a game in no tournament. */
function gameHref(g: NonNullable<NamedGame>): string | undefined {
  return g.place === null ? undefined : tournamentGameHref({ ...g.place, match_id: g.match_id });
}

/** fetchMyStats returns the signed-in player's figures from every game, or from one year's, or null when the account has no player with games. */
export async function fetchMyStats(base: string, fetchFn: typeof fetch = fetch, year: number | null = null): Promise<MyStats | null> {
  const query = year === null ? '' : `?year=${year}`;
  const res = await fetchFn(base.replace(/\/+$/, '') + '/v1/me/stats' + query, { credentials: 'include' });
  if (res.status === 404) return null;
  if (!res.ok) throw new AccountApiError(res.status, await failureMessage(res));
  return (await res.json()) as MyStats;
}

/** figuresFor returns the figures in a format, of every game or of rated games only. */
export function figuresFor(stats: MyStats, ratedOnly: boolean, format: Format): MyFormatStats | undefined {
  return (ratedOnly ? stats.rated : stats.formats).find((f) => f.format === format);
}

/** ratingCards are the Rating section's boxes for a rating: the month's rating, the Live one and the month's rank; a player first rated since the month closed, or a run with no list, has one rating. */
function ratingCards(rating: PlayerRating | undefined, list: Player['list']): StatCard[] {
  const shown = shownRating(rating, list);
  if (shown === undefined) return [];
  const rank = shown.rank === null ? 'Unranked' : `#${shown.rank}`;
  const spread = `±${shown.rd.toFixed(1)}`;
  if (list === null) return [{ label: 'Rating', value: shown.rating.toFixed(1), note: spread }, { label: 'Rank', value: rank, note: unrankedReason(shown) ?? '' }];
  if (shown.unlisted) {
    return [
      { label: 'Rating', value: shown.rating.toFixed(1), note: 'Live · first rated this month' },
      { label: 'Rank', value: rank, note: 'ranked from next month\u2019s ratings' },
    ];
  }
  const month = monthName(list.month);
  return [
    { label: 'Rating', value: shown.rating.toFixed(1), note: `${month} · ${spread}` },
    { label: 'Live rating', value: (shown.liveNow?.rating ?? shown.rating).toFixed(1), note: shown.liveNow === null ? 'unchanged this month' : 'with this month\u2019s games so far' },
    { label: 'Rank', value: rank, note: unrankedReason(shown) ?? month },
  ];
}

/** A titled group of figure boxes, and a line under them saying what they leave out. */
export type StatSection = { title: string; cards: StatCard[]; note?: string };

/** The ratings by year a Rating section shows: one year's (none when the player was not rated in it), or, under all time, every year's. */
export type RatingByYear = { year: MyRatingYear | undefined } | { years: readonly MyRatingYear[] };

/** ratingByYear returns what the Rating section shows by year: the format's rating in the year chosen, or every year's under all time (year null). */
export function ratingByYear(stats: MyStats, format: Format, year: number | null): RatingByYear {
  if (year === null) return { years: stats.rating_years };
  return { year: stats.rating_years.find((y) => y.format === format && y.year === year) };
}

/** Years singled out under all time: the biggest rise and fall, and a first year that is the only one. */
export type BestAndWorst = { best?: MyRatingYear; worst?: MyRatingYear; onlyFirst?: MyRatingYear };

/**
 * bestAndWorstYears returns a format's year with the biggest rise and the one with the biggest fall, leaving out the
 * first year, whose change is mostly the climb from the starting rating, and the earlier of equal changes; a first
 * year that is the format's only year is onlyFirst.
 */
export function bestAndWorstYears(years: readonly MyRatingYear[], format: Format): BestAndWorst {
  const mine = years.filter((y) => y.format === format);
  if (mine.length === 1 && mine[0]?.first) return { onlyFirst: mine[0] };
  const out: BestAndWorst = {};
  for (const y of mine.filter((m) => !m.first)) {
    if (y.change > 0 && (out.best === undefined || y.change > out.best.change)) out.best = y;
    if (y.change < 0 && (out.worst === undefined || y.change < out.worst.change)) out.worst = y;
  }
  return out;
}

/** yearCards returns one year's rating, with its change, and its highest. */
function yearCards(y: MyRatingYear): StatCard[] {
  const change = y.first ? `${signed(y.change, 1)} from 1500` : `${signed(y.change, 1)} over the year`;
  return [
    { label: 'Rating', value: y.rating.toFixed(1), note: `±${y.rd.toFixed(1)} · ${change}` },
    { label: 'Highest', value: y.highest.toFixed(1), note: month(y.highest_on) },
  ];
}

/** extremeCards returns the boxes for the best and worst years. */
function extremeCards(b: BestAndWorst): StatCard[] {
  return [
    ...(b.best === undefined ? [] : [{ label: 'Best year', value: signed(b.best.change, 1), note: `in ${b.best.year}` }]),
    ...(b.worst === undefined ? [] : [{ label: 'Worst year', value: signed(b.worst.change, 1), note: `in ${b.worst.year}` }]),
  ];
}

/** loneFirstCard returns the box for a first year that is the player's only one. */
function loneFirstCard(y: MyRatingYear): StatCard {
  return { label: 'First year', value: signed(y.change, 1), note: `from 1500 in ${y.year}` };
}

const PLACES = ['2nd', '3rd', '4th'] as const;

/**
 * statSections returns one format's figures in sections, none with no games: Rating (under a year, that year's rating,
 * change and highest; under all time, the rating and rank in the format, when there is one: the run's monthly ones,
 * named by list's month, with the Live rating beside them, or the only ones of a run with no list; the highest with
 * its rank then and month, once known; and a first year that is the only one), Best and worst years (under all
 * time), Results (games, wins, ties, and each lower place the format has; every format together shows none), Culture,
 * Margins (those games everyone finished gave), Streaks, and Other (resignations and time-outs, the player's and opponents').
 */
export function statSections(
  f: MyFormatStats,
  rating?: PlayerRating,
  peak: PlayerCareer['peak'] = null,
  byYear: RatingByYear = { years: [] },
  list: Player['list'] = null,
): StatSection[] {
  if (f.games === 0) return [];
  const share = (n: number) => {
    const percent = Math.round((n / f.games) * 100);
    return percent === 0 && n > 0 ? 'under 1%' : `${percent}%`;
  };
  const places = [f.second, f.third, f.fourth].slice(0, f.format === 0 ? 0 : f.format - 1);
  const results: StatCard[] = [
    { label: 'Games', value: count(f.games), note: period(f.first_played, f.last_played) },
    { label: 'Won', value: count(f.won), note: share(f.won), win: true },
    { label: 'Tied', value: count(f.tied), note: share(f.tied) },
    ...places.map((n, i) => ({ label: PLACES[i], value: count(n), note: share(n) })),
  ];
  const culture: StatCard[] = [];
  if (f.highest !== null) culture.push({ label: 'Highest', value: score(f.highest.culture), note: f.highest.tournament, href: gameHref(f.highest) });
  if (f.lowest_finished !== null) {
    culture.push({ label: 'Lowest, finished', value: score(f.lowest_finished.culture), note: f.lowest_finished.tournament, href: gameHref(f.lowest_finished) });
  }
  if (f.average_finished !== null) culture.push({ label: 'Average, finished', value: score(f.average_finished), note: '' });
  const other: StatCard[] = [
    { label: 'Resigned', value: count(f.resigned), note: share(f.resigned) },
    { label: 'Timed out', value: count(f.timed_out), note: f.last_timed_out === null ? 'Never' : `Last ${month(f.last_timed_out)}` },
    { label: 'Opponent resigned', value: count(f.opponent_resigned), note: share(f.opponent_resigned) },
    { label: 'Opponent timed out', value: count(f.opponent_timed_out), note: share(f.opponent_timed_out) },
  ];
  const margins = (
    [
      ['Biggest win', f.biggest_win],
      ['Closest win', f.closest_win],
      ['Closest loss', f.closest_loss],
      ['Biggest loss', f.heaviest_loss],
    ] as const
  ).flatMap(([label, m]) => (m === null ? [] : [{ label, value: score(m.by), note: m.tournament, href: gameHref(m) }]));
  const streaks: StatCard[] = [
    { label: 'Most wins in a row', value: count(f.longest_wins), note: '' },
    { label: 'Most games without a win', value: count(f.longest_winless), note: '' },
    { label: 'Current run', value: count(f.current_run), note: f.current_run_won ? 'wins in a row' : 'without a win' },
  ];
  const rated = ratingCards(rating, list);
  if (rating !== undefined && peak !== null) rated.push({ label: 'Highest', value: peak.rating.toFixed(1), note: `Rank ${peak.rank} · ${month(peak.date)}` });
  const extremes = 'years' in byYear ? bestAndWorstYears(byYear.years, f.format) : {};
  const shown = 'year' in byYear ? (byYear.year === undefined ? [] : yearCards(byYear.year)) : rated;
  const lone = extremes.onlyFirst === undefined ? [] : [loneFirstCard(extremes.onlyFirst)];
  return [
    { title: 'Rating', cards: [...shown, ...lone] },
    {
      title: 'Best and worst years',
      cards: extremeCards(extremes),
      note: 'Best and worst years leave out your first year, which starts from 1500.',
    },
    { title: 'Results', cards: results },
    { title: 'Culture', cards: culture },
    { title: 'Margins', cards: margins },
    { title: 'Streaks', cards: streaks },
    { title: 'Other', cards: other },
  ].filter((s) => s.cards.length > 0);
}

/** period writes the months of the first and last games, one month once. */
function period(first: string | null, last: string | null): string {
  if (first === null || last === null) return '';
  const [from, to] = [month(first), month(last)];
  return from === to ? from : `${from} to ${to}`;
}

/** month writes a calendar date's month as "May 2019", the same in every time zone. */
function month(day: string): string {
  return new Date(`${day}T00:00:00Z`).toLocaleDateString('en-GB', { month: 'short', year: 'numeric', timeZone: 'UTC' });
}
