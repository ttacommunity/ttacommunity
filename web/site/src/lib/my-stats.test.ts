import { describe, expect, it } from 'vitest';
import type { PlayerCareer, PlayerRating } from '@ttac/shared/ratings';
import { bestAndWorstRankYears, bestAndWorstYears, fetchMyStats, ratingByYear, figuresFor, statSections, type MyFormatStats, type MyRatingYear, type MyStats, type RatingByYear } from './my-stats';

const none: MyFormatStats = {
  format: 0,
  games: 0,
  first_played: null,
  last_played: null,
  won: 0,
  tied: 0,
  second: 0,
  third: 0,
  fourth: 0,
  resigned: 0,
  last_resigned: null,
  timed_out: 0,
  last_timed_out: null,
  opponent_resigned: 0,
  opponent_timed_out: 0,
  highest: null,
  lowest_finished: null,
  average_finished: null,
  biggest_win: null,
  closest_win: null,
  closest_loss: null,
  heaviest_loss: null,
  longest_wins: 0,
  longest_winless: 0,
  current_run: 0,
  current_run_won: false,
};

const ratingYear = (year: number, change: number, more: Partial<MyRatingYear> = {}): MyRatingYear => ({
  format: 0,
  year,
  rating: 1700 + change,
  rd: 20,
  change,
  first: false,
  highest: 1750,
  highest_on: `${year}-11-30`,
  rank: null,
  rank_change: null,
  ...more,
});

const played: MyFormatStats = {
  ...none,
  games: 200,
  first_played: '2019-05-04',
  last_played: '2027-01-12',
  won: 76,
  second: 58,
  third: 40,
  fourth: 26,
  resigned: 4,
  last_resigned: '2025-02-01',
  timed_out: 2,
  last_timed_out: '2025-10-20',
  highest: {
    culture: 312,
    tournament: 'World Championship 2026',
    date: '2026-03-01',
    match_id: 77,
    place: { tournament: 'world_championship', tournament_name: 'World Championship', season: '2026', stage: 'Final', group: 'A', game: 2, name: '' },
  },
  lowest_finished: { culture: 61.5, tournament: 'Survivors Cup 3', date: '2020-01-01', match_id: 9, place: null },
  average_finished: 187.42,
  tied: 3,
  opponent_resigned: 9,
  opponent_timed_out: 5,
  biggest_win: { by: 142, tournament: 'Survivors Cup 2', date: '2021-01-01', match_id: 9, place: null },
  closest_win: { by: 0.5, tournament: 'Slow Burn 1', date: '2022-01-01', match_id: 9, place: null },
  closest_loss: { by: 1, tournament: 'Slow Burn 2', date: '2023-01-01', match_id: 9, place: null },
  heaviest_loss: { by: 120, tournament: 'Slow Burn 3', date: '2024-01-01', match_id: 9, place: null },
  longest_wins: 7,
  longest_winless: 11,
  current_run: 2,
  current_run_won: true,
};

/** card returns the box with label in the section titled section, or fails. */
function card(f: MyFormatStats, section: string, label: string) {
  const cards = statSections(f).find((s) => s.title === section)?.cards ?? [];
  const c = cards.find((s) => s.label === label);
  if (c === undefined) throw new Error(`no ${label} box in ${section}: ${cards.map((s) => s.label).join(', ')}`);
  return c;
}

/** shown lists each section's title and its boxes' labels. */
function shown(f: MyFormatStats) {
  return statSections(f).map((s) => [s.title, s.cards.map((c) => c.label)]);
}

describe('statSections', () => {
  it.each([
    ['games and over what period', 'Results', 'Games', '200', 'May 2019 to Jan 2027'],
    ['wins as a share of games', 'Results', 'Won', '76', '38%'],
    ['the highest culture and its tournament', 'Culture', 'Highest', '312', 'World Championship 2026'],
    ['the lowest finished culture and its tournament', 'Culture', 'Lowest, finished', '61.5', 'Survivors Cup 3'],
    ['the average finished culture', 'Culture', 'Average, finished', '187.4', ''],
    ['ties', 'Results', 'Tied', '3', '2%'],
    ['the biggest win and its tournament', 'Margins', 'Biggest win', '142', 'Survivors Cup 2'],
    ['the closest win', 'Margins', 'Closest win', '0.5', 'Slow Burn 1'],
    ['the closest loss', 'Margins', 'Closest loss', '1', 'Slow Burn 2'],
    ['the biggest loss', 'Margins', 'Biggest loss', '120', 'Slow Burn 3'],
    ['the longest winning run', 'Streaks', 'Most wins in a row', '7', ''],
    ['the longest run without a win', 'Streaks', 'Most games without a win', '11', ''],
    ['the current run of wins', 'Streaks', 'Current run', '2', 'wins in a row'],
    ['resignations', 'Other', 'Resigned', '4', '2%'],
    ['opponents who resigned', 'Other', 'Opponent resigned', '9', '5%'],
    ['opponents who timed out', 'Other', 'Opponent timed out', '5', '3%'],
    ['time-outs and the latest', 'Other', 'Timed out', '2', 'Last Oct 2025'],
  ])('shows %s', (_, section, label, value, note) => {
    const c = card({ ...played, format: 4 }, section, label);
    expect([c.value, c.note]).toEqual([value, note]);
  });

  it.each([
    ['second places', '2nd', '58', '29%'],
    ['third places', '3rd', '40', '20%'],
    ['fourth places', '4th', '26', '13%'],
  ])('shows %s in 4-player games', (_, label, value, note) => {
    const c = card({ ...played, format: 4 }, 'Results', label);
    expect([c.value, c.note]).toEqual([value, note]);
  });

  it.each([
    ['every format together: games, wins and ties alone', 0, ['Games', 'Won', 'Tied']],
    ['duels: up to second', 2, ['Games', 'Won', 'Tied', '2nd']],
    ['3-player games: up to third', 3, ['Games', 'Won', 'Tied', '2nd', '3rd']],
    ['4-player games: every place', 4, ['Games', 'Won', 'Tied', '2nd', '3rd', '4th']],
  ])('shows the places of %s', (_, format, labels) => {
    expect(shown({ ...played, format: format as MyFormatStats['format'] })[0]).toEqual(['Results', labels]);
  });

  it('shows results, culture, margins, streaks and other in that order', () => {
    expect(shown(played).map(([title]) => title)).toEqual(['Results', 'Culture', 'Margins', 'Streaks', 'Other']);
  });

  it.each([
    ['a single month', { ...played, last_played: '2019-05-30' }, 'Results', 'Games', 'May 2019'],
    ['no time-outs', { ...played, timed_out: 0, last_timed_out: null }, 'Other', 'Timed out', 'Never'],
    ['a share that rounds to nothing', { ...played, games: 400, resigned: 1 }, 'Other', 'Resigned', 'under 1%'],
    ['none at all', { ...played, resigned: 0 }, 'Other', 'Resigned', '0%'],
    ['a current run without a win', { ...played, current_run: 1, current_run_won: false }, 'Streaks', 'Current run', 'without a win'],
  ])('writes %s', (_, f, section, label, note) => {
    expect(card(f, section, label).note).toBe(note);
  });

  it('links a game in a tournament to it on the tournament page', () => {
    expect(card(played, 'Culture', 'Highest').href).toBe('/ratings/tournaments/?t=world_championship&season=2026&stage=Final&group=A&game=77');
  });

  it('links no game in no tournament', () => {
    expect(card(played, 'Margins', 'Biggest win').href).toBeUndefined();
  });

  it('shows no sections with no games', () => {
    expect(statSections(none)).toEqual([]);
  });

  it('leaves out the finished figures when no game was finished', () => {
    expect(shown({ ...played, lowest_finished: null, average_finished: null })[1]).toEqual(['Culture', ['Highest']]);
  });

  it('leaves out the margins no game everyone finished gave', () => {
    const f = { ...played, biggest_win: null, closest_win: null, heaviest_loss: null };
    expect(shown(f).find(([title]) => title === 'Margins')).toEqual(['Margins', ['Closest loss']]);
    expect(shown({ ...f, closest_loss: null }).map(([title]) => title)).not.toContain('Margins');
  });
});

describe('figuresFor', () => {
  const stats: MyStats = {
    player: 'Ann',
    years: [2026],
    rating_years: [],
    month_games: [],
    formats: [0, 2, 3, 4].map((format) => ({ ...played, format, games: 10 + format }) as MyFormatStats),
    rated: [0, 2, 3, 4].map((format) => ({ ...played, format, games: format }) as MyFormatStats),
  };
  it.each([
    ['every game, every format', false, 0, 10],
    ['every game, a format', false, 3, 13],
    ['rated games only, a format', true, 4, 4],
  ])('picks %s', (_, rated, format, games) => {
    expect(figuresFor(stats, rated, format as MyFormatStats['format'])?.games).toBe(games);
  });
});

describe('statSections with the current rating', () => {
  const rating: PlayerRating = { model: 'glicko2_daneo', format: 0, rank: 92, rating: 1731.24, rd: 61.7, c_rating: 1600, opponents: 120, win_rate: 51, list: null };
  const ratingCards = (r: PlayerRating, peak: PlayerCareer['peak'] = null) =>
    statSections(played, r, peak).find((s) => s.title === 'Rating')?.cards.map((c) => [c.label, c.value, c.note]);

  it('puts the rating first', () => {
    expect(statSections(played, rating).map((s) => s.title)).toEqual(['Rating', 'Results', 'Culture', 'Margins', 'Streaks', 'Other']);
  });

  it.each([
    ['ranked', rating, [['Rating', '1731.2', '±61.7'], ['Rank', '#92', '']]],
    ['unranked, with why', { ...rating, rank: null, opponents: 12 }, [['Rating', '1731.2', '±61.7'], ['Rank', 'Unranked', 'fewer than 30 opponents']]],
  ])('shows the rating and rank: %s', (_, r, want) => {
    expect(ratingCards(r)).toEqual(want);
  });

  const december = { month: '2026-12', through: '2026-11-30', published_at: null, corrected_at: null };
  const listed = { rating: 1740.52, rd: 60.2, c_rating: 1620, rank: 88 };
  it.each([
    [
      'the month\u2019s rating and rank, with Live beside them',
      { ...rating, list: listed },
      [['Rating', '1740.5', 'December 2026 · ±60.2'], ['Live rating', '1731.2', '-9.3 from 5 games this month'], ['Rank', '#88', 'December 2026']],
    ],
    [
      'the same Live rating when nothing moved it',
      { ...rating, list: { ...listed, rating: rating.rating } },
      [['Rating', '1731.2', 'December 2026 · ±60.2'], ['Live rating', '1731.2', 'unchanged this month'], ['Rank', '#88', 'December 2026']],
    ],
    [
      'why the month has no rank',
      { ...rating, opponents: 12, list: { ...listed, rank: null } },
      [['Rating', '1740.5', 'December 2026 · ±60.2'], ['Live rating', '1731.2', '-9.3 from 5 games this month'], ['Rank', 'Unranked', 'fewer than 30 opponents']],
    ],
    [
      'a player first rated this month by their rating so far',
      { ...rating, list: null },
      [['Rating', '1731.2', 'Live · first rated this month'], ['Rank', 'Unranked', 'ranked from next month\u2019s ratings']],
    ],
  ])('shows, in a run with monthly ratings, %s', (_, r, want) => {
    expect(statSections(played, r, null, undefined, december, 5).find((s) => s.title === 'Rating')?.cards.map((c) => [c.label, c.value, c.note])).toEqual(want);
  });

  it.each([
    ['one game', 1740.52, 1752.9, 1, '+12.4 from 1 game this month'],
    ['the difference of the ratings as shown, so the boxes add up', 1740.54, 1752.95, 2, '+12.5 from 2 games this month'],
    ['a rating moved by no game of theirs', 1740.52, 1740.9, 0, '+0.4 this month'],
  ])('says how far Live moved and the games behind it: %s', (_, month, live, games, want) => {
    const r = { ...rating, rating: live, list: { ...listed, rating: month } };
    const cards = statSections(played, r, null, undefined, december, games).find((s) => s.title === 'Rating')?.cards;
    expect(cards?.find((c) => c.label === 'Live rating')?.note).toBe(want);
  });

  describe('the year so far, under all time', () => {
    const now = { ...rating, rating: 1811.4, list: { ...listed, rating: 1799.02, rank: 98 } };
    const lastYear = ratingYear(2025, 33.4, { rating: 1845.21, rank: 45 });
    const thisYear = ratingYear(2026, -46.2, { rank: 100, rank_change: -53 });
    const thisYearCard = (r: PlayerRating, years: MyRatingYear[]) => {
      const c = statSections(played, r, null, { years }, december).find((s) => s.title === 'Rating')?.cards.find((x) => x.label === 'This year');
      return c && [c.value, c.note];
    };
    it.each([
      ['the month\u2019s rating against last year\u2019s, with the rank then and now', now, [lastYear, thisYear], ['-46.2', '#45 at the end of 2025, #98 now']],
      ['the latest year rated in, after years away', now, [ratingYear(2023, 5, { rating: 1700, rank: 210 }), { ...thisYear, change: 99.02 }], ['+99.0', '#210 at the end of 2023, #98 now']],
      ['no rank now', { ...now, opponents: 12, list: { ...now.list, rank: null } }, [lastYear, thisYear], ['-46.2', '#45 at the end of 2025, unranked now']],
      ['a run that kept no yearly ranks', now, [{ ...lastYear, rank: null }, thisYear], ['-46.2', 'since the end of 2025']],
      ['nothing in a first year, which has its own box', now, [ratingYear(2026, 299, { first: true })], undefined],
      ['nothing in a year without games', now, [lastYear], undefined],
      ['only the format asked about', now, [{ ...lastYear, format: 2 as const }, { ...thisYear, format: 2 as const }], undefined],
    ])('shows %s', (_, r, years, want) => {
      expect(thisYearCard(r, years)).toEqual(want);
    });

    it('agrees with the best year when that is this one', () => {
      const rise = { ...thisYear, change: 44.6 };
      const cards = statSections(played, now, null, { years: [lastYear, rise] }, december).flatMap((s) => s.cards);
      expect(['This year', 'Best year'].map((label) => cards.find((c) => c.label === label)?.value)).toEqual(['+44.6', '+44.6']);
    });
  });

  it('adds the highest rating, its rank then and its month', () => {
    expect(ratingCards(rating, { rating: 1802.34, rank: 70, date: '2026-04-01' })?.at(-1)).toEqual(['Highest', '1802.3', 'Rank 70 · Apr 2026']);
  });

  it('shows no rating section without a rating in the format', () => {
    expect(statSections(played, undefined).map((s) => s.title)).not.toContain('Rating');
  });
});

describe('fetchMyStats', () => {
  const stats = { player: 'Ann', years: [2026], rating_years: [], month_games: [], formats: [none], rated: [none] };
  const answer = (status: number, body: unknown) => {
    const calls: { url: string; init: RequestInit | undefined }[] = [];
    const fetchFn = (async (url: string, init?: RequestInit) => {
      calls.push({ url, init });
      return new Response(JSON.stringify(body), { status });
    }) as typeof fetch;
    return { calls, fetchFn };
  };

  it('asks with credentials and returns the figures', async () => {
    const { calls, fetchFn } = answer(200, stats);
    expect(await fetchMyStats('https://api.example/', fetchFn)).toEqual(stats);
    expect(calls[0]).toEqual({ url: 'https://api.example/v1/me/stats', init: { credentials: 'include' } });
  });

  it.each([
    ['all time', null, 'https://api.example/v1/me/stats'],
    ['one year', 2025, 'https://api.example/v1/me/stats?year=2025'],
  ])('asks for %s', async (_, year, url) => {
    const { calls, fetchFn } = answer(200, stats);
    await fetchMyStats('https://api.example', fetchFn, year);
    expect(calls[0]?.url).toBe(url);
  });

  it('returns null for an account with no games', async () => {
    expect(await fetchMyStats('https://api.example', answer(404, { error: 'not linked to a player with games' }).fetchFn)).toBeNull();
  });

  it('fails on any other answer', async () => {
    await expect(fetchMyStats('https://api.example', answer(500, { error: 'boom' }).fetchFn)).rejects.toThrow('boom');
  });
});

describe('bestAndWorstYears', () => {
  const first = ratingYear(2017, 228.9, { first: true });
  it.each([
    ['the biggest rise and fall, leaving out the first year', [first, ratingYear(2020, -32.4), ratingYear(2023, 20.9), ratingYear(2026, 40)], 2026, 2020, null],
    ['only a first year, shown as it', [first], null, null, 2017],
    ['no fall, so no worst year', [first, ratingYear(2023, 20.9), ratingYear(2024, 4.6)], 2023, null, null],
    ['no rise, so no best year', [first, ratingYear(2020, -32.4)], null, 2020, null],
    ['a year that neither rose nor fell is neither', [first, ratingYear(2020, 0)], null, null, null],
    ['of equal changes, the earlier year', [first, ratingYear(2020, 12), ratingYear(2022, 12)], 2020, null, null],
    ['only the format asked about', [first, ratingYear(2020, 50, { format: 2 }), ratingYear(2021, 10)], 2021, null, null],
  ])('%s', (_, years, best, worst, onlyFirst) => {
    const got = bestAndWorstYears(years, 0);
    expect([got.best?.year ?? null, got.worst?.year ?? null, got.onlyFirst?.year ?? null]).toEqual([best, worst, onlyFirst]);
  });
});

describe('bestAndWorstRankYears', () => {
  const ranked = (year: number, rank_change: number | null, more: Partial<MyRatingYear> = {}) => ratingYear(year, 0, { rank: 100, rank_change, ...more });
  const first = ranked(2017, null, { first: true });
  it.each([
    ['the years with most places gained and lost', [first, ranked(2020, -18), ranked(2021, -30), ranked(2025, 5), ranked(2026, 28)], 2026, 2021],
    ['neither with no year compared', [first, ranked(2020, null)], null, null],
    ['no year that rose, so no best year', [first, ranked(2020, -18)], null, 2020],
    ['a year that moved nowhere is neither', [first, ranked(2020, 0)], null, null],
    ['of equal changes, the earlier year', [first, ranked(2020, 12), ranked(2022, 12)], 2020, null],
    ['only the format asked about', [first, ranked(2020, 50, { format: 2 }), ranked(2021, 10)], 2021, null],
  ])('%s', (_, years, best, worst) => {
    const got = bestAndWorstRankYears(years, 0);
    expect([got.best?.year ?? null, got.worst?.year ?? null]).toEqual([best, worst]);
  });
});

describe('statSections with ratings by year', () => {
  const rating: PlayerRating = { model: 'glicko2_daneo', format: 0, rank: 93, rating: 1791.84, rd: 20.6, c_rating: 1730, opponents: 300, win_rate: 51, list: null };
  const section = (r: PlayerRating | undefined, byYear: RatingByYear) => statSections(played, r, null, byYear).find((s) => s.title === 'Rating');
  const cards = (r: PlayerRating | undefined, byYear: RatingByYear) => section(r, byYear)?.cards.map((c) => [c.label, c.value, c.note]);

  it.each([
    ['a year', ratingYear(2023, 20.9, { rating: 1744.42, highest: 1747.62 }), [['Rating', '1744.4', '±20.0 · +20.9 over the year'], ['Highest', '1747.6', 'Nov 2023']]],
    ['a first year, from the starting rating', ratingYear(2017, 228.88, { first: true, rating: 1728.88, highest: 1728.88, highest_on: '2017-10-27' }),
      [['Rating', '1728.9', '±20.0 · +228.9 from 1500'], ['Highest', '1728.9', 'Oct 2017']]],
  ])('shows %s: its rating, change and highest, not today\'s', (_, year, want) => {
    expect(cards(rating, { year })).toEqual(want);
  });

  it.each([
    ['a rise', { rank: 93, rank_change: 28 }, ['Rank', '#93', 'up 28 among players in both years']],
    ['a fall', { rank: 110, rank_change: -30 }, ['Rank', '#110', 'down 30 among players in both years']],
    ['no change', { rank: 110, rank_change: 0 }, ['Rank', '#110', 'unchanged among players in both years']],
    ['a first year', { rank: 60, first: true }, ['Rank', '#60', 'new on the board']],
    ['a year after one away', { rank: 60 }, ['Rank', '#60', 'welcome back to the board']],
    ['a run that kept no ranks', {}, undefined],
  ])("shows a year's rank after %s", (_, more, want) => {
    expect(cards(undefined, { year: ratingYear(2023, 20.9, more) })?.find(([label]) => label === 'Rank')).toEqual(want);
  });

  describe("ranks the current year as the month's ratings do", () => {
    const list = { month: '2026-12', through: '2026-11-30', published_at: null, corrected_at: null };
    const onList = { rating: 1799, rd: 23.5, c_rating: 1728.6, rank: 98 };
    const now: PlayerRating = { ...rating, rank: 100, list: onList };
    const thisYear = ratingYear(2026, -46.2, { rank: 101, rank_change: -53 });
    const rankIn = (r: PlayerRating, byYear: RatingByYear, title = 'Rating') =>
      statSections(played, r, null, byYear, list).find((s) => s.title === title)?.cards.filter((c) => /rank/i.test(c.label)).map((c) => [c.label, c.value, c.note]);

    it.each([
      ['the rank All time shows, for the current year', now, thisYear, ['Rank', '#98', 'down 53 among players in both years']],
      ['the finishing rank, for a year before', now, ratingYear(2025, 10, { rank: 45, rank_change: 13 }), ['Rank', '#45', 'up 13 among players in both years']],
      ['no rank this month, and why', { ...now, opponents: 12, list: { ...onList, rank: null } }, thisYear, ['Rank', 'Unranked', 'fewer than 30 opponents']],
    ])('%s', (_, r, year, want) => {
      expect(rankIn(r, { year })).toEqual([want]);
    });

    it.each([
      ['the current year, as All time shows it', thisYear, '±23.5 · -46.2 over the year'],
      ['a year before, as it ended', ratingYear(2025, 10), '±20.0 · +10.0 over the year'],
    ])('with the spread of %s', (_, year, want) => {
      expect(statSections(played, now, null, { year }, list)[0]?.cards[0]?.note).toBe(want);
    });

    it('in the worst year too', () => {
      expect(rankIn(now, { years: [thisYear] }, 'Best and worst years')).toEqual([['Worst year, rank', 'Down 53', 'to #98 in 2026']]);
    });

    it('naming only the year when the player has no rank this month', () => {
      expect(rankIn({ ...now, opponents: 12, list: { ...onList, rank: null } }, { years: [thisYear] }, 'Best and worst years')).toEqual([['Worst year, rank', 'Down 53', 'in 2026']]);
    });
  });

  it('shows the best and worst years for rank under all time, with a note on who counts', () => {
    const years = [ratingYear(2017, 228.9, { first: true, rank: 20 }), ratingYear(2021, -32.4, { rank: 110, rank_change: -30 }), ratingYear(2026, 40, { rank: 93, rank_change: 28 })];
    const extremes = statSections(played, rating, null, { years }).find((s) => s.title === 'Best and worst years');
    expect(extremes?.cards.slice(2).map((c) => [c.label, c.value, c.note])).toEqual([
      ['Best year, rank', 'Up 28', 'to #93 in 2026'],
      ['Worst year, rank', 'Down 30', 'to #110 in 2021'],
    ]);
    expect(extremes?.note).toContain('Rank changes count only players who played both years');
  });

  it('leaves the section out for a year with no rating', () => {
    expect(section(undefined, { year: undefined })).toBeUndefined();
  });

  it('shows the best and worst years under all time in a section after the rating, with a note on what they leave out', () => {
    const years = [ratingYear(2017, 228.9, { first: true }), ratingYear(2020, -32.4), ratingYear(2026, 40)];
    const sections = statSections(played, rating, null, { years });
    const extremes = sections[1];
    expect(sections[0]?.title).toBe('Rating');
    expect(extremes?.title).toBe('Best and worst years');
    expect(extremes?.cards.map((c) => [c.label, c.value, c.note])).toEqual([['Best year', '+40.0', 'in 2026'], ['Worst year', '-32.4', 'in 2020']]);
    expect(extremes?.note).toBe('Best and worst years leave out your first year, which starts from 1500.');
  });

  it('shows a lone first year as it, with no note', () => {
    const sections = statSections(played, rating, null, { years: [ratingYear(2026, 291.8, { first: true })] });
    expect(sections[0]?.cards.slice(2).map((c) => [c.label, c.value, c.note])).toEqual([['First year', '+291.8', 'from 1500 in 2026']]);
    expect(sections.map((x) => x.title)).not.toContain('Best and worst years');
  });
});

describe('ratingByYear', () => {
  const years = [ratingYear(2023, 20.9), ratingYear(2023, 5, { format: 2 }), ratingYear(2024, 4.6)];
  const stats: MyStats = { player: 'Ann', years: [2024, 2023], rating_years: years, month_games: [], formats: [], rated: [] };
  it.each([
    ['every year under all time', 0, null, { years }],
    ['the year in the format chosen', 2, 2023, { year: years[1] }],
    ['nothing for a year without a rating', 3, 2023, { year: undefined }],
  ])('gives %s', (_, format, year, want) => {
    expect(ratingByYear(stats, format as MyFormatStats['format'], year)).toEqual(want);
  });
});
