/** The account page's stats: the signed-in player's own figures from their games, as figure boxes. */
import type { components } from '@ttac/shared/api';
import { count, score } from '@ttac/shared/numbers';
import type { Format, PlayerCareer, PlayerRating } from '@ttac/shared/ratings';
import { AccountApiError, failureMessage } from './account';
import { tournamentGameHref } from './catalogue-view';
import { unrankedReason } from './player-view';

export type MyStats = components['schemas']['MyStats'];
export type MyFormatStats = components['schemas']['MyFormatStats'];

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

/** A titled group of figure boxes. */
export type StatSection = { title: string; cards: StatCard[] };

const PLACES = ['2nd', '3rd', '4th'] as const;

/**
 * statSections returns one format's figures in sections, none with no games: Rating (the current rating and rank in
 * the format, when there is one, and the highest with its rank then and month, once known), Results (games, wins,
 * ties, and each lower place the format has; every format together shows no lower places), Culture, Margins (those
 * games everyone finished gave), Streaks, and Other (resignations and time-outs, the player's and opponents').
 */
export function statSections(f: MyFormatStats, rating?: PlayerRating, peak: PlayerCareer['peak'] = null): StatSection[] {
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
  const rated: StatCard[] =
    rating === undefined
      ? []
      : [
          { label: 'Rating', value: rating.rating.toFixed(1), note: `±${rating.rd.toFixed(1)}` },
          { label: 'Rank', value: rating.rank === null ? 'Unranked' : `#${rating.rank}`, note: unrankedReason(rating) ?? '' },
        ];
  if (rating !== undefined && peak !== null) rated.push({ label: 'Highest', value: peak.rating.toFixed(1), note: `Rank ${peak.rank} · ${month(peak.date)}` });
  return [
    { title: 'Rating', cards: rated },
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
