/** The account page's stats: the signed-in player's own figures from their games, as figure boxes. */
import { dateLocale, tr } from '@ttac/shared/i18n';
import type { components } from '@ttac/shared/api';
import { count, counted, score, signed, ordinal } from '@ttac/shared/numbers';
import type { Format, Player, PlayerCareer, PlayerRating } from '@ttac/shared/ratings';
import { AccountApiError, failureMessage } from './account';
import { tournamentGameHref } from './catalogue-view';
import { monthName } from './leaderboard-view';
import { shownRating, unrankedReason, type ShownRating } from './player-view';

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

/** movedAsShown is how far a rating moved between two as the boxes write them, to 0.1, so the figures beside each other add up. */
function movedAsShown(from: number, to: number): string {
  return signed(Number(to.toFixed(1)) - Number(from.toFixed(1)), 1);
}

/** liveNote says how far the Live rating has moved from the month's, and the rated games behind it. */
function liveNote(shown: ShownRating, games: number): string {
  if (shown.liveNow === null) return tr('unchanged this month');
  const change = movedAsShown(shown.rating, shown.liveNow.rating);
  return games === 0 ? tr('{change} this month', { change }) : tr('{change} from {games} this month', { change, games: counted(games, 'game') });
}

/** ratingCards are the Rating section's boxes for a rating: the month's rating, the Live one, moved by monthGames games, and the month's rank; a player first rated since the month closed, or a run with no list, has one rating. */
function ratingCards(rating: PlayerRating | undefined, list: Player['list'], monthGames: number): StatCard[] {
  const shown = shownRating(rating, list);
  if (shown === undefined) return [];
  const rank = shown.rank === null ? tr('Unranked') : `#${shown.rank}`;
  const spread = `±${shown.rd.toFixed(1)}`;
  if (list === null) return [{ label: tr('Rating'), value: shown.rating.toFixed(1), note: spread }, { label: tr('Rank'), value: rank, note: unrankedReason(shown) ?? '' }];
  if (shown.unlisted) {
    return [
      { label: tr('Rating'), value: shown.rating.toFixed(1), note: tr('Live · first rated this month') },
      { label: tr('Rank'), value: rank, note: tr('ranked from next month’s ratings') },
    ];
  }
  const month = monthName(list.month);
  return [
    { label: tr('Rating'), value: shown.rating.toFixed(1), note: `${month} · ${spread}` },
    { label: tr('Live rating'), value: (shown.liveNow?.rating ?? shown.rating).toFixed(1), note: liveNote(shown, monthGames) },
    { label: tr('Rank'), value: rank, note: unrankedReason(shown) ?? month },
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
  return furthestMoved(mine, (y) => (y.first ? 0 : y.change));
}

/** bestAndWorstRankYears returns a format's years with the most places gained and lost among the players of both years, the earlier of equal ones; a year not compared with the one before is neither. */
export function bestAndWorstRankYears(years: readonly MyRatingYear[], format: Format): BestAndWorst {
  return furthestMoved(years.filter((y) => y.format === format), (y) => y.rank_change ?? 0);
}

/** furthestMoved returns the years that moved furthest up and down by moved, the earlier of equal ones; 0 is neither. */
function furthestMoved(years: readonly MyRatingYear[], moved: (y: MyRatingYear) => number): BestAndWorst {
  const out: BestAndWorst = {};
  for (const y of years) {
    if (moved(y) > 0 && (out.best === undefined || moved(y) > moved(out.best))) out.best = y;
    if (moved(y) < 0 && (out.worst === undefined || moved(y) < moved(out.worst))) out.worst = y;
  }
  return out;
}

/** YearRank is a year's rank as shown: its place, null when unranked, and the reason for that. */
type YearRank = { place: number | null; reason: string };

/** inYearOf says whether y is the year the month's ratings (list) are of, its rating then the month's. */
function inYearOf(y: MyRatingYear, list: Player['list']): boolean {
  return list !== null && Number(list.month.slice(0, 4)) === y.year;
}

/**
 * yearRank returns a year's rank: the finishing one, or, in the year of the month's ratings (list), the rank those give
 * the player now, as All time and the ratings page show it. A year the run kept no rank for has none.
 */
function yearRank(y: MyRatingYear, now: ShownRating | undefined, list: Player['list']): YearRank | null {
  if (y.rank === null) return null;
  if (now === undefined || !inYearOf(y, list)) return { place: y.rank, reason: '' };
  return { place: now.rank, reason: unrankedReason(now) ?? '' };
}

/**
 * thisYearCards returns the box for the year of the month's ratings: how far the player's rating has moved since the
 * end of the latest earlier year they were rated in, with their rank then and now. None in a first year, or in a year
 * without a monthly rating yet.
 */
function thisYearCards(years: readonly MyRatingYear[], format: Format, now: ShownRating | undefined, list: Player['list']): StatCard[] {
  const mine = years.filter((y) => y.format === format);
  const at = mine.findIndex((y) => inYearOf(y, list));
  const [current, before] = [mine[at], mine[at - 1]];
  if (now === undefined || current === undefined || before === undefined) return [];
  return [{ label: tr('This year'), value: signed(current.change, 1), note: thenAndNow(before, now.rank) }];
}

/** thenAndNow says a player's rank at the end of a year and now, or only the year for a run that kept no yearly ranks. */
function thenAndNow({ year, rank: then }: MyRatingYear, now: number | null): string {
  if (then === null) return tr('since the end of {year}', { year });
  if (now === null) return tr('#{then} at the end of {year}, unranked now', { then, year });
  return tr('#{then} at the end of {year}, #{now} now', { then, year, now });
}

/** rankNote says how a year moved the player's rank among those who played both years, or greets one the year before's board did not hold. */
function rankNote(y: MyRatingYear): string {
  if (y.rank_change === null) return y.first ? tr('new on the board') : tr('welcome back to the board');
  if (y.rank_change === 0) return tr('unchanged among players in both years');
  const places = count(Math.abs(y.rank_change));
  return y.rank_change > 0 ? tr('up {places} among players in both years', { places }) : tr('down {places} among players in both years', { places });
}

/** yearCards returns one year's rating, with its spread (rd) and change, its highest, and its rank when it has one. */
function yearCards(y: MyRatingYear, rd: number, rank: YearRank | null): StatCard[] {
  const change = y.first ? tr('{change} from 1500', { change: signed(y.change, 1) }) : tr('{change} over the year', { change: signed(y.change, 1) });
  return [
    { label: tr('Rating'), value: y.rating.toFixed(1), note: `±${rd.toFixed(1)} · ${change}` },
    { label: tr('Highest'), value: y.highest.toFixed(1), note: month(y.highest_on) },
    ...(rank === null ? [] : [{ label: tr('Rank'), value: rank.place === null ? tr('Unranked') : `#${rank.place}`, note: rank.place === null ? rank.reason : rankNote(y) }]),
  ];
}

/** extremeCards returns the boxes for the best and worst years. */
function extremeCards(b: BestAndWorst): StatCard[] {
  return [
    ...(b.best === undefined ? [] : [{ label: tr('Best year'), value: signed(b.best.change, 1), note: tr('in {year}', { year: b.best.year }) }]),
    ...(b.worst === undefined ? [] : [{ label: tr('Worst year'), value: signed(b.worst.change, 1), note: tr('in {year}', { year: b.worst.year }) }]),
  ];
}

/** rankExtremeCards returns the boxes for the years with most places gained and lost, each with the rank it reached (rankOf), when it has one. */
function rankExtremeCards(b: BestAndWorst, rankOf: (y: MyRatingYear) => YearRank | null): StatCard[] {
  const card = (label: string, value: string, y: MyRatingYear) => {
    const place = rankOf(y)?.place ?? null;
    return { label, value, note: place === null ? tr('in {year}', { year: y.year }) : tr('to #{rank} in {year}', { rank: place, year: y.year }) };
  };
  const places = (y: MyRatingYear) => count(Math.abs(y.rank_change ?? 0));
  return [
    ...(b.best === undefined ? [] : [card(tr('Best year, rank'), tr('Up {places}', { places: places(b.best) }), b.best)]),
    ...(b.worst === undefined ? [] : [card(tr('Worst year, rank'), tr('Down {places}', { places: places(b.worst) }), b.worst)]),
  ];
}

/** loneFirstCard returns the box for a first year that is the player's only one. */
function loneFirstCard(y: MyRatingYear): StatCard {
  return { label: tr('First year'), value: signed(y.change, 1), note: tr('from 1500 in {year}', { year: y.year }) };
}

/**
 * statSections returns one format's figures in sections, none with no games: Rating (under a year, that year's, the
 * current one ranked as the month's ratings rank it; under all time, the month's rating and rank, the Live rating moved
 * by monthGames games, the year so far, the highest, and a first year that is the only one), Best and worst years
 * (under all time, for rating and for rank), Results (every format together shows no lower places), Culture, Margins (of the games everyone
 * finished), Streaks, and Other (resignations and time-outs, the player's and opponents').
 */
export function statSections(
  f: MyFormatStats,
  rating?: PlayerRating,
  peak: PlayerCareer['peak'] = null,
  byYear: RatingByYear = { years: [] },
  list: Player['list'] = null,
  monthGames = 0,
): StatSection[] {
  if (f.games === 0) return [];
  const share = (n: number) => {
    const percent = Math.round((n / f.games) * 100);
    return percent === 0 && n > 0 ? tr('under 1%') : `${percent}%`;
  };
  const places = [f.second, f.third, f.fourth].slice(0, f.format === 0 ? 0 : f.format - 1);
  const results: StatCard[] = [
    { label: tr('Games'), value: count(f.games), note: period(f.first_played, f.last_played) },
    { label: tr('Won'), value: count(f.won), note: share(f.won), win: true },
    { label: tr('Tied'), value: count(f.tied), note: share(f.tied) },
    ...places.map((n, i) => ({ label: ordinal(i + 2), value: count(n), note: share(n) })),
  ];
  const culture: StatCard[] = [];
  if (f.highest !== null) culture.push({ label: tr('Highest'), value: score(f.highest.culture), note: f.highest.tournament, href: gameHref(f.highest) });
  if (f.lowest_finished !== null) {
    culture.push({ label: tr('Lowest, finished'), value: score(f.lowest_finished.culture), note: f.lowest_finished.tournament, href: gameHref(f.lowest_finished) });
  }
  if (f.average_finished !== null) culture.push({ label: tr('Average, finished'), value: score(f.average_finished), note: '' });
  const other: StatCard[] = [
    { label: tr('Resigned'), value: count(f.resigned), note: share(f.resigned) },
    { label: tr('Timed out'), value: count(f.timed_out), note: f.last_timed_out === null ? tr('Never') : tr('Last {date}', { date: month(f.last_timed_out) }) },
    { label: tr('Opponent resigned'), value: count(f.opponent_resigned), note: share(f.opponent_resigned) },
    { label: tr('Opponent timed out'), value: count(f.opponent_timed_out), note: share(f.opponent_timed_out) },
  ];
  const margins = (
    [
      [tr('Biggest win'), f.biggest_win],
      [tr('Closest win'), f.closest_win],
      [tr('Closest loss'), f.closest_loss],
      [tr('Biggest loss'), f.heaviest_loss],
    ] as const
  ).flatMap(([label, m]) => (m === null ? [] : [{ label, value: score(m.by), note: m.tournament, href: gameHref(m) }]));
  const streaks: StatCard[] = [
    { label: tr('Most wins in a row'), value: count(f.longest_wins), note: '' },
    { label: tr('Most games without a win'), value: count(f.longest_winless), note: '' },
    { label: tr('Current run'), value: count(f.current_run), note: f.current_run_won ? tr('wins in a row') : tr('without a win') },
  ];
  const now = shownRating(rating, list);
  const rated = ratingCards(rating, list, monthGames);
  if ('years' in byYear) rated.push(...thisYearCards(byYear.years, f.format, now, list));
  if (rating !== undefined && peak !== null) rated.push({ label: tr('Highest'), value: peak.rating.toFixed(1), note: tr('Rank {rank} · {date}', { rank: peak.rank, date: month(peak.date) }) });
  const rankOf = (y: MyRatingYear) => yearRank(y, now, list);
  const extremes = 'years' in byYear ? bestAndWorstYears(byYear.years, f.format) : {};
  const rankExtremes = 'years' in byYear ? rankExtremeCards(bestAndWorstRankYears(byYear.years, f.format), rankOf) : [];
  const firstYearNote = tr('Best and worst years leave out your first year, which starts from 1500.');
  // A spread grows while a player is idle, so the current year's is the month's.
  const spreadOf = (y: MyRatingYear) => (now !== undefined && inYearOf(y, list) ? now.rd : y.rd);
  const shown = 'year' in byYear ? (byYear.year === undefined ? [] : yearCards(byYear.year, spreadOf(byYear.year), rankOf(byYear.year))) : rated;
  const lone = extremes.onlyFirst === undefined ? [] : [loneFirstCard(extremes.onlyFirst)];
  return [
    { title: tr('Rating'), cards: [...shown, ...lone] },
    {
      title: tr('Best and worst years'),
      cards: [...extremeCards(extremes), ...rankExtremes],
      note: rankExtremes.length === 0 ? firstYearNote : `${firstYearNote} ${tr("Rank changes count only players who played both years, so players joining or leaving don't move you.")}`,
    },
    { title: tr('Results'), cards: results },
    { title: tr('Culture'), cards: culture },
    { title: tr('Margins'), cards: margins },
    { title: tr('Streaks'), cards: streaks },
    { title: tr('Other'), cards: other },
  ].filter((s) => s.cards.length > 0);
}

/** period writes the months of the first and last games, one month once. */
function period(first: string | null, last: string | null): string {
  if (first === null || last === null) return '';
  const [from, to] = [month(first), month(last)];
  return from === to ? from : tr('{first} to {last}', { first: from, last: to });
}

/** month writes a calendar date's month as "May 2019", the same in every time zone. */
function month(day: string): string {
  return new Date(`${day}T00:00:00Z`).toLocaleDateString(dateLocale(), { month: 'short', year: 'numeric', timeZone: 'UTC' });
}
