import { describe, expect, it } from 'vitest';
import type { LeaderboardRow, TitleCode, YearLeaderboard } from '@ttac/shared/ratings';
import {
  DEFAULT_VIEW,
  csvUrl,
  inactiveCutoff,
  deltas,
  PER_PAGE,
  hasOptions,
  hasFilters,
  chosenFilters,
  withoutFilters,
  modelOf,
  nextSort,
  sortWay,
  page,
  parseView,
  rankPool,
  search,
  sortRows,
  suggest,
  pickPlayer,
  hiddenMatches,
  hiddenNote,
  findPlayer,
  viewAtPage,
  titleOptions,
  titlesInOrder,
  viewParams,
  withRanking,
  defaultMinOpps,
  yearDeltas,
  boardOfYear,
  yearRows,
  shownChanges,
  parseSearch,
  excludePlayer,
  includePlayer,
  type RankedRow,
  type View, rankChange, rankNow, boardRows, listLine, ratingNote, ratedInLists } from './leaderboard-view';

function row(name: string, c_rating: number, opponents = 40, last_played: string | null = '2026-01-01', extra: Partial<LeaderboardRow> = {}): LeaderboardRow {
  return {
    rank: 1, rank_delta: 0, name, rating: c_rating + 100, rd: 30, c_rating, games: opponents, opponents,
    wins: 0, losses: 0, draws: 0, win_rate: 50, last_played, country: null, title: null, has_videos: false, list: null, ...extra,
  };
}

const titled = (code: TitleCode) => ({ title: { code, count: 1, reason: '' } });
const view = (v: Partial<View> = {}): View => ({ ...DEFAULT_VIEW, ...v });

describe('defaults', () => {
  it('are upstream defaults', () => {
    expect(PER_PAGE).toBe(50);
    expect(DEFAULT_VIEW).toEqual({
      ranking: 'community',
      engine: 'glicko2_daneo', reset: 'continuous', format: 0, status: 'active', title: null,
      minOpps: 30, delta: 'none', decimals: 0, search: '', sort: 'rank', order: 'asc', page: 1, year: null, stats: 'season', live: false,
    });
  });
});

describe('parseView and viewParams', () => {
  it('reads upstream parameter names', () => {
    const got = parseView(
      new URLSearchParams('model=glicko2_std&reset_mode=softer&format=3&status=all&title=GM&min_opps=5&delta=month&decimals=1&search=ann&sort=opps&order=desc&page=4'),
      {},
    );
    expect(got).toEqual({
      ranking: 'community',
      engine: 'glicko2_std', reset: 'softer', format: 3, status: 'all', title: 'GM',
      minOpps: 5, delta: 'month', decimals: 1, search: 'ann', sort: 'opps', order: 'desc', page: 4, year: null, stats: 'season', live: false,
    });
  });

  it('falls back to remembered choices, then defaults, for missing or unknown values', () => {
    const got = parseView(new URLSearchParams('model=elo&format=7&status=x&title=Q&min_opps=-3&delta=baseline&decimals=2&sort=x&order=x&page=0'), {
      engine: 'glicko2_std', reset: 'softer', format: 2, delta: 'quarter', decimals: 1,
    });
    expect(got).toEqual({ ...DEFAULT_VIEW, engine: 'glicko2_std', reset: 'softer', format: 2, delta: 'quarter', decimals: 1 });
  });

  it('lets the URL win over remembered choices', () => {
    expect(parseView(new URLSearchParams('model=glicko2_std&format=0'), { engine: 'glicko2_daneo', format: 2 })).toMatchObject({
      engine: 'glicko2_std',
      format: 0,
    });
  });

  it('writes only what differs from the defaults, and reads back the same view', () => {
    expect(viewParams(DEFAULT_VIEW).toString()).toBe('');
    const v = view({ engine: 'glicko2_std', status: 'inactive', minOpps: 0, delta: 'year', decimals: 1, search: 'a, b', page: 2 });
    expect(viewParams(v).toString()).toBe('model=glicko2_std&status=inactive&min_opps=0&delta=year&decimals=1&search=a%2C+b&page=2');
    expect(parseView(viewParams(v), {})).toEqual(v);
  });

  it('always names the engine, reset mode and format in an explicit link, so memory cannot change it', () => {
    expect(viewParams(DEFAULT_VIEW, true).toString()).toBe('model=glicko2_daneo&reset_mode=continuous&format=0');
    expect(parseView(viewParams(DEFAULT_VIEW, true), { engine: 'glicko2_std', reset: 'softer', format: 2 })).toEqual(DEFAULT_VIEW);
  });
});

describe('modelOf', () => {
  it.each([
    [{}, 'glicko2_daneo'],
    [{ reset: 'softer' }, 'glicko2_daneo_softer'],
    [{ engine: 'glicko2_std' }, 'glicko2_std'],
    [{ engine: 'glicko2_std', reset: 'softer' }, 'glicko2_std'],
  ] as const)('composes %o into %s: engine, then the season reset GlickoD alone has', (v, model) => {
    expect(modelOf(view(v as Partial<View>))).toBe(model);
  });
});

describe('rankPool', () => {
  const rows = [
    row('active', 1800),
    row('few', 1990, 29),
    row('retired', 1900, 50, '2025-05-31'),
    row('never', 1950, 50, null),
    row('gm', 1700, 40, '2026-01-01', titled('GM')),
  ];

  it('keeps active players with enough opponents by default, ranked by conservative rating', () => {
    expect(rankPool(rows, view()).map((p) => [p.displayRank, p.name])).toEqual([
      [1, 'active'],
      [2, 'gm'],
    ]);
  });

  it('shows inactive players only, or everyone', () => {
    expect(rankPool(rows, view({ status: 'inactive' })).map((p) => p.name)).toEqual(['never', 'retired']);
    expect(rankPool(rows, view({ status: 'all', minOpps: 0 })).map((p) => p.name)).toEqual(['few', 'never', 'retired', 'active', 'gm']);
  });

  it('filters by title', () => {
    expect(rankPool(rows, view({ title: 'GM' })).map((p) => [p.displayRank, p.name])).toEqual([[1, 'gm']]);
  });

  it('marks retired and provisional players', () => {
    const rows = [row('new', 1500, 42, '2026-01-01', { games: 14 }), row('settled', 1450, 42, '2026-01-01', { games: 15 }), row('old', 1400, 9, '2020-01-01')];
    const got = rankPool(rows, view({ status: 'all', minOpps: 0 }));
    expect(got.map((p) => [p.name, p.active, p.provisional])).toEqual([
      ['new', true, true],
      ['settled', true, false],
      ['old', false, false],
    ]);
  });
});

describe('search', () => {
  const pool = rankPool(
    [
      row('Annika', 1900, 40, '2026-01-01', { country: 'PL' }),
      row('ann', 1800),
      row('Bob', 1700, 40, '2026-01-01', { country: 'DE' }),
      row('Hannah', 1600),
    ],
    view(),
  );
  const names = (r: { rows: { name: string }[] }) => r.rows.map((p) => p.name);

  it('keeps everyone when there is no search', () => {
    expect(search(pool, '')).toEqual({ rows: pool, jumpTo: null });
  });

  it('jumps to an exact name, ignoring case, keeping the whole table', () => {
    expect(search(pool, 'ANN')).toEqual({ rows: pool, jumpTo: 'ann' });
  });

  it('jumps to an exact name that starts like an exclusion', () => {
    const odd = rankPool([row('-Wren-', 1900), row('Finch', 1800)], view());
    expect(search(odd, '-Wren-')).toEqual({ rows: odd, jumpTo: '-Wren-' });
  });

  it('jumps to the only match', () => {
    expect(search(pool, 'hann')).toEqual({ rows: pool, jumpTo: 'Hannah' });
  });

  it('shows only the matches of a partial name, with their own ranks', () => {
    const got = search(pool, 'nn');
    expect(names(got)).toEqual(['Annika', 'ann', 'Hannah']);
    expect(got.rows.map((p) => p.displayRank)).toEqual([1, 2, 4]);
    expect(got.jumpTo).toBeNull();
  });

  it('matches a country code exactly', () => {
    expect(search(pool, 'de')).toEqual({ rows: pool, jumpTo: 'Bob' });
  });

  it('shows the players of a comma-separated list', () => {
    expect(names(search(pool, 'bob, hann ,'))).toEqual(['Bob', 'Hannah']);
  });

  it('excludes unintended matches when negative terms are present in comma-separated list', () => {
    // "ann" matches "Annika", "ann", and "Hannah". With -Hannah, Hannah is excluded.
    expect(names(search(pool, 'ann, -Hannah'))).toEqual(['Annika', 'ann']);
    // With exclamation prefix !Hannah
    expect(names(search(pool, 'ann, !Hannah'))).toEqual(['Annika', 'ann']);
  });

  it('filters by negative terms alone', () => {
    expect(names(search(pool, '-Bob'))).toEqual(['Annika', 'ann', 'Hannah']);
  });

  it('shows nobody when nothing matches', () => {
    expect(search(pool, 'zzz').rows).toEqual([]);
  });
});

describe('parseSearch', () => {
  it('splits positive and negative terms', () => {
    expect(parseSearch('')).toEqual({ positive: [], negative: [] });
    expect(parseSearch('ivy, jon, Kai, -lee, !other')).toEqual({
      positive: ['ivy', 'jon', 'Kai'],
      negative: ['lee', 'other'],
    });
  });
});

describe('excludePlayer and includePlayer', () => {
  it('appends negative exclusion if not already present', () => {
    expect(excludePlayer('Kai', 'lee')).toBe('Kai, -lee');
    expect(excludePlayer('Kai, -lee', 'lee')).toBe('Kai, -lee');
    expect(excludePlayer('ivy, Kai', 'lee')).toBe('ivy, Kai, -lee');
  });

  it('removes matching positive term and adds exclusion when unselecting an explicit positive term', () => {
    expect(excludePlayer('Kai, lee', 'lee')).toBe('Kai, -lee');
  });

  it('removes negative exclusion when re-including a player', () => {
    expect(includePlayer('Kai, -lee', 'lee')).toBe('Kai');
    expect(includePlayer('Kai, !lee', 'lee')).toBe('Kai');
    expect(includePlayer('-lee', 'lee')).toBe('');
    expect(includePlayer('Kai, -lee, -mo', 'lee')).toBe('Kai, -mo');
  });
});

describe('sortRows and nextSort', () => {
  const pool = rankPool([row('b', 1800, 60), row('a', 1900, 40), row('c', 1700, 50)], view());

  it.each([
    ['rank', 'asc', ['a', 'b', 'c']],
    ['rank', 'desc', ['c', 'b', 'a']],
    ['name', 'asc', ['a', 'b', 'c']],
    ['opps', 'desc', ['b', 'c', 'a']],
  ] as const)('sorts by %s, %s', (sort, order, want) => {
    expect(sortRows(pool, sort, order).map((p) => p.name)).toEqual(want);
  });

  // As upstream: rank and name start ascending, numbers descending; the same column again turns it round.
  it.each([
    ['rank, first', view(), 'rank', { sort: 'rank', order: 'desc' }],
    ['rank, again', view({ sort: 'rank', order: 'desc' }), 'rank', { sort: 'rank', order: 'asc' }],
    ['name, first', view(), 'name', { sort: 'name', order: 'asc' }],
    ['a number, first', view(), 'c_rating', { sort: 'c_rating', order: 'desc' }],
    ['a number, again', view({ sort: 'c_rating', order: 'desc' }), 'c_rating', { sort: 'c_rating', order: 'asc' }],
  ] as const)('toggles %s', (_name, current, column, want) => {
    expect(nextSort(current, column)).toEqual(want);
  });

  it.each([
    ['the column sorted by, ascending', view({ sort: 'rank', order: 'asc' }), 'rank', 'ascending'],
    ['the column sorted by, descending', view({ sort: 'c_rating', order: 'desc' }), 'c_rating', 'descending'],
    ['another column', view({ sort: 'rank', order: 'asc' }), 'name', undefined],
  ] as const)('says which way %s sorts', (_name, current, column, want) => {
    expect(sortWay(current, column)).toBe(want);
  });
});

describe('page', () => {
  const pool = rankPool(Array.from({ length: 120 }, (_, i) => row(`p${i}`, 2000 - i)), view());

  it('shows 50 rows a page, clamping the page asked for', () => {
    expect(page(pool, 2, null)).toMatchObject({ page: 2, pages: 3, total: 120 });
    expect(page(pool, 2, null).rows[0].name).toBe('p50');
    expect(page(pool, 9, null).page).toBe(3);
    expect(page([], 1, null)).toMatchObject({ page: 1, pages: 1, total: 0, rows: [] });
  });

  it('opens the page of the player jumped to', () => {
    expect(page(pool, 1, 'p105')).toMatchObject({ page: 3 });
  });
});

describe('hasOptions and hasFilters', () => {
  it('flags the options and filters that differ from upstream defaults', () => {
    expect(hasOptions(view())).toBe(false);
    expect(hasOptions(view({ reset: 'softer' }))).toBe(true);
    expect(hasOptions(view({ minOpps: 10 }))).toBe(true);
    expect(hasFilters(view({ engine: 'glicko2_std' }))).toBe(false);
    expect(hasFilters(view({ search: 'a' }))).toBe(true);
    expect(hasOptions(view({ delta: 'month' }))).toBe(true);
    expect(hasOptions(view({ decimals: 1 }))).toBe(true);
    expect(hasFilters(view({ delta: 'month' }))).toBe(true);
  });
});

describe('chosenFilters', () => {
  it('is empty for the default view', () => {
    expect(chosenFilters(view())).toEqual([]);
  });

  it.each<[string, Partial<View>, string, Partial<View>]>([
    ['one name searched', { search: 'Ann, Bob, -Cid' }, 'search:Ann', { search: 'Bob, -Cid' }],
    ['the last name searched', { search: 'Ann, -Cid' }, 'search:Ann', { search: '-Cid' }],
    ['a name left out', { search: 'Ann, -Cid' }, 'out:Cid', { search: 'Ann' }],
    ['a title', { title: 'GM' }, 'title', { title: null }],
    ['a status', { status: 'all' }, 'status', { status: 'active' }],
    ['a delta window', { delta: 'month' }, 'delta', { delta: 'none' }],
    ['a rating track', { ranking: 'superblitz', minOpps: 0 }, 'track', { ranking: 'community', minOpps: 30 }],
    ['a minimum of opponents', { minOpps: 5 }, 'minOpps', { minOpps: 30 }],
  ])('removing %s goes back to the first page without it', (_name, chosen, key, without) => {
    const filter = chosenFilters(view({ ...chosen, page: 4 })).find((c) => c.key === key);
    expect(filter?.next).toEqual(view({ ...chosen, ...without, page: 1 }));
  });

  it('shows a name typed twice once', () => {
    expect(chosenFilters(view({ search: 'Ann, Ann, -Cid, -Cid' })).map((c) => c.key)).toEqual(['search:Ann', 'out:Cid']);
  });

  it('marks only a name left out as excluding', () => {
    expect(chosenFilters(view({ search: 'Ann, -Cid', title: 'GM' })).map((c) => [c.key, c.out])).toEqual([
      ['search:Ann', false],
      ['out:Cid', true],
      ['title', false],
    ]);
  });
});

describe('withoutFilters', () => {
  it('clears every filter, keeping the board chosen, from the first page sorted as by default', () => {
    const chosen = view({ ranking: 'superblitz', engine: 'glicko2_std', reset: 'softer', format: 2, year: 2024, stats: 'career', search: 'Ann', title: 'GM', status: 'all', delta: 'month', minOpps: 5, sort: 'name', order: 'desc', page: 3 });
    expect(withoutFilters(chosen)).toEqual(view({ ranking: 'superblitz', engine: 'glicko2_std', reset: 'softer', format: 2, year: 2024, stats: 'career', minOpps: 0 }));
  });
});

describe('pickPlayer', () => {
  const names = ['Ember_Wolf', 'LarchQueen', 'remember', 'December'];

  it('picks a name typed in full, in any case', () => {
    expect(pickPlayer(names, ' ember_wolf ')).toBe('Ember_Wolf');
  });

  it('picks the top suggestion for part of a name', () => {
    expect(pickPlayer(names, 'embe')).toBe('Ember_Wolf');
    expect(pickPlayer(names, 'LARCH')).toBe('LarchQueen');
  });

  it.each([
    ['a name nobody has', 'Ember_Wulf'],
    ['one character', 'e'],
    ['nothing', ''],
  ])('picks nobody for %s', (_name, typed) => {
    expect(pickPlayer(names, typed)).toBeNull();
  });
});

describe('suggest', () => {
  const rows = ['Hannah', 'ann', 'Annika', 'Bob', 'Joanna'].map((n) => row(n, 1500));

  it('needs two characters, then ranks exact, then prefix, then substring matches', () => {
    expect(suggest(rows, 'a')).toEqual([]);
    expect(suggest(rows, 'AN').map((p) => p.name)).toEqual(['Annika', 'ann', 'Hannah', 'Joanna']);
    expect(suggest(rows, 'ann').map((p) => p.name)).toEqual(['ann', 'Annika', 'Hannah', 'Joanna']);
  });

  it('suggests for the last name of a comma-separated list, at most 12', () => {
    expect(suggest(rows, 'bob, jo').map((p) => p.name)).toEqual(['Joanna']);
    expect(suggest(rows, 'bob, -jo').map((p) => p.name)).toEqual(['Joanna']);
    expect(suggest(Array.from({ length: 20 }, (_, i) => row(`xx${i}`, 1)), 'xx')).toHaveLength(12);
  });
});

describe('titleOptions', () => {
  const rows = [row('a', 1, 40, null, titled('M')), row('b', 1, 40, null, titled('WC')), row('c', 1), row('d', 1, 40, null, titled('GM'))];

  it.each([
    ['GM, M, P and G first', rows, ['GM', 'M', 'WC']],
    ['another title among them', [...rows, row('e', 1, 40, null, titled('SGM'))], ['GM', 'M', 'SGM', 'WC']],
    ['only those present', [row('f', 1, 40, null, titled('B')), row('g', 1, 40, null, titled('W'))], ['W', 'B']],
  ])('lists the titles present, as upstream: %s', (_name, present, want) => {
    expect(titleOptions(present)).toEqual(want);
  });
});

describe('titlesInOrder', () => {
  it('orders title codes as upstream, dropping repeats', () => {
    expect(titlesInOrder(['WC', 'M', 'B', 'GM', 'M'])).toEqual(['GM', 'M', 'WC', 'B']);
  });
});

describe('shownChanges', () => {
  const shown = { board: { players: [row('ann', 1600)] }, year: null };
  const past = [{ name: 'ann', rating: 1650, rd: 30, c_rating: 1550, rank: 7 }];
  it.each([
    ['nothing while the column is off', 'none', { kind: 'ready' as const, data: { players: past } }, null],
    ['nothing while the past board loads', 'month', { kind: 'loading' as const }, null],
    ['no changes when it could not load', 'month', { kind: 'error' as const, message: 'down' }, new Map()],
    ['each change against the past board', 'month', { kind: 'ready' as const, data: { players: past } }, new Map([['ann', { c_rating: 50, rating: 50, pastRank: 7 }]])],
  ] as const)('shows %s', (_, delta, load, want) => {
    expect(shownChanges(shown, delta, load)).toEqual(want);
  });

  it('shows nothing before the board is here', () => {
    expect(shownChanges(null, 'month', { kind: 'loading' })).toBeNull();
  });
});

describe('deltas', () => {
  it('is each shown player now minus their rating on the past board, and 0 for a player not on it', () => {
    const got = deltas([row('ann', 1600), row('bob', 1500)], [{ name: 'ann', rating: 1650, rd: 30, c_rating: 1550, rank: 7 }]);
    expect(got.get('ann')).toEqual({ c_rating: 50, rating: 50, pastRank: 7 });
    expect(got.get('bob')).toEqual({ c_rating: 0, rating: 0, pastRank: null });
  });

  it("takes each player's past rank from the past board, where every player then is ranked", () => {
    const past = [
      { name: 'ann', rating: 1700, rd: 30, c_rating: 1600, rank: 12 },
      { name: 'bob', rating: 1800, rd: 30, c_rating: 1700, rank: 3 },
    ];
    const got = deltas([row('ann', 1600), row('bob', 1500)], past);
    expect([got.get('ann')?.pastRank, got.get('bob')?.pastRank]).toEqual([12, 3]);
  });
});

describe('rankNow', () => {
  const ranked = (rank: number | null, displayRank: number): RankedRow => ({ ...row('ann', 1500), rank, displayRank, active: true, provisional: false });
  it.each([
    ["the run's rank on the live board, every player counted", view(), ranked(40, 3), 40],
    ['none on the live board for an unranked player', view(), ranked(null, 3), null],
    ["the rank shown in a year's archive", view({ year: 2024 }), ranked(null, 3), 3],
  ])('is what a past rank is compared with: %s', (_name, v, p, want) => {
    expect(rankNow(p, v)).toBe(want);
  });
});

describe('rankChange', () => {
  it.each([
    ['a rise', { c_rating: 0, rating: 0, pastRank: 9 }, 4, 5],
    ['a fall', { c_rating: 0, rating: 0, pastRank: 2 }, 6, -4],
    ['no past rank', { c_rating: 0, rating: 0, pastRank: null }, 6, 0],
    ['no past rating at all', undefined, 6, 0],
    ['no rank shown', { c_rating: 0, rating: 0, pastRank: 3 }, null, 0],
  ])('is the past rank minus the rank shown, or 0 when either is missing: %s', (_name, past, shown, want) => {
    expect(rankChange(past, shown)).toBe(want);
  });
});

describe('csvUrl', () => {
  it('asks the API for the table as shown', () => {
    const v = view({ engine: 'glicko2_daneo', reset: 'softer', format: 2, title: 'GM', search: 'a, b', sort: 'opps', order: 'desc', page: 3 });
    expect(csvUrl('https://api.example/', 7, v, false)).toBe(
      'https://api.example/v1/runs/7/leaderboard.csv?model=glicko2_daneo_softer&format=2&status=active&min_opps=30&title=GM&search=a%2C+b&sort=opps&order=desc',
    );
  });

  it('asks for everyone, inactive players too, when told to', () => {
    expect(csvUrl('https://api.example', 7, view({ minOpps: 50 }), true)).toBe(
      'https://api.example/v1/runs/7/leaderboard.csv?model=glicko2_daneo&format=0&status=all&min_opps=0&sort=rank&order=asc',
    );
  });

  it("asks for a year's archive in the record view shown", () => {
    expect(csvUrl('https://api.example', 7, view({ year: 2024, stats: 'career', minOpps: 0 }), false)).toBe(
      'https://api.example/v1/runs/7/leaderboard.csv?model=glicko2_daneo&format=0&status=active&min_opps=0&sort=rank&order=asc&year=2024&stats_view=career',
    );
  });
});

describe('year view', () => {
  it('reads the year and stats view, with 0 minimum opponents by default', () => {
    const got = parseView(new URLSearchParams('year=2024&stats_view=career'), {});
    expect(got).toMatchObject({ year: 2024, stats: 'career', minOpps: 0 });
    expect(parseView(new URLSearchParams('year=2024&min_opps=5'), {}).minOpps).toBe(5);
    for (const bad of ['1999', '2101', 'x']) expect(parseView(new URLSearchParams(`year=${bad}`), {}).year).toBeNull();
    expect(parseView(new URLSearchParams('year=2024&stats_view=x'), {}).stats).toBe('season');
  });

  it("writes the year, the career view, and a minimum other than the year view's 0", () => {
    const v = view({ year: 2024, minOpps: 0 });
    expect(viewParams(v).toString()).toBe('year=2024');
    expect(viewParams({ ...v, stats: 'career', minOpps: 30 }).toString()).toBe('min_opps=30&year=2024&stats_view=career');
  });

  it("counts the year view's own default as no filter", () => {
    expect(hasFilters(view({ year: 2024, minOpps: 0 }))).toBe(false);
    expect(hasFilters(view({ year: 2024, minOpps: 30 }))).toBe(true);
    expect(hasOptions(view({ year: 2024, minOpps: 0 }))).toBe(false);
  });

  const board: YearLeaderboard = {
    run_id: 2, year: 2024, model: 'glicko2_daneo', format: 0, snapshot: '2024-12-31', previous: '2023-12-31', games: 9,
    champions: [],
    players: [
      {
        name: 'ann', rating: 1690, rd: 30, c_rating: 1600, country: 'PL', title: null, last_played: '2024-12-20',
        season: { opponents: 3, wins: 0, losses: 2, draws: 1, win_rate: 16.7 },
        career: { opponents: 6, wins: 3, losses: 2, draws: 1, win_rate: 58.3 },
        previous: { rating: 1590, rd: 30, c_rating: 1500 },
        has_videos: true,
      },
      {
        name: 'bob', rating: 1740, rd: 30, c_rating: 1650, country: null, title: null, last_played: null,
        season: { opponents: 0, wins: 0, losses: 0, draws: 0, win_rate: 0 },
        career: { opponents: 4, wins: 1, losses: 3, draws: 0, win_rate: 25 },
        previous: null,
        has_videos: false,
      },
    ],
  };

  it('turns the board into rows with the season or career record, and marks who played that year', () => {
    const season = yearRows(board, 'season');
    expect(season.rows.map((r) => [r.name, r.opponents, r.wins, r.losses, r.draws, r.win_rate])).toEqual([
      ['ann', 3, 0, 2, 1, 16.7],
      ['bob', 0, 0, 0, 0, 0],
    ]);
    expect(yearRows(board, 'career').rows[0]).toMatchObject({ opponents: 6, wins: 3, win_rate: 58.3, last_played: '2024-12-20' });
    expect([...season.played]).toEqual(['ann']);
    expect(season.rows.map((r) => r.has_videos)).toEqual([true, false]);
  });

  it('ranks the year view by who played that year, not by the live cutoff date, with nobody provisional', () => {
    const { rows, played } = yearRows(board, 'career');
    const active = rankPool(rows, view({ year: 2024, minOpps: 0 }), played);
    expect(active.map((p) => [p.name, p.displayRank, p.active, p.provisional])).toEqual([['ann', 1, true, false]]);
    const all = rankPool(rows, view({ year: 2024, minOpps: 0, status: 'all' }), played);
    expect(all.map((p) => [p.name, p.active])).toEqual([
      ['bob', false],
      ['ann', true],
    ]);
  });

  it("shows a year's own changes, without asking for a past board", () => {
    expect(shownChanges({ board: { players: [] }, year: board }, 'year', { kind: 'loading' })).toEqual(yearDeltas(board));
  });

  it("compares with the previous year's end, 0 for a player without one", () => {
    const got = yearDeltas(board);
    expect(got.get('ann')).toEqual({ c_rating: 100, rating: 100, pastRank: 1 });
    expect(got.get('bob')).toEqual({ c_rating: 0, rating: 0, pastRank: null });
  });
});

describe('inactiveCutoff', () => {
  it("is 12 months before the run's last game, as the API computes it", () => {
    expect(inactiveCutoff('2026-08-31')).toBe('2025-08-31');
    expect(inactiveCutoff('2024-02-29')).toBe('2023-03-01');
  });

  it("is upstream's fixed date for a run that recorded no last game", () => {
    expect(inactiveCutoff(null)).toBe('2025-05-31');
  });

  it('decides who rankPool counts as active', () => {
    const rows = [row('summer', 1500, 40, '2025-07-01')];
    expect(rankPool(rows, view(), undefined, '2025-05-31').map((p) => p.name)).toEqual(['summer']);
    expect(rankPool(rows, view(), undefined, '2025-08-31')).toEqual([]);
  });
});

describe('hiddenMatches and hiddenNote', () => {
  const found = (r: LeaderboardRow[], v: View, term: string) => {
    const h = hiddenMatches(r, v, term);
    if (h === null) throw new Error(`nobody hidden for ${term}`);
    return h;
  };
  const rows = [row('Grebe', 1900), row('Umber_Owl', 1250, 23), row('OldTimer', 1500, 40, '2020-01-01'), row('Willow_Tree', 1890, 40, '2026-01-01', titled('GM'))];

  it('finds a player the minimum opponents hides, and how to show them', () => {
    const h = hiddenMatches(rows, view({ search: 'umber', page: 3 }), 'umber');
    expect(h?.names).toEqual(['Umber_Owl']);
    expect(h?.show).toMatchObject({ minOpps: 23, status: 'active', title: null, search: 'umber', page: 1 });
    expect(hiddenNote(found(rows, view({ search: 'umber' }), 'umber'), view(), 'umber')).toBe('Umber_Owl is hidden by the minimum of 30 opponents (23 played).');
  });

  it('finds a player the activity or title filter hides', () => {
    expect(hiddenMatches(rows, view(), 'oldtimer')?.show).toMatchObject({ status: 'all', minOpps: 30 });
    expect(hiddenNote(found(rows, view(), 'oldtimer'), view(), 'oldtimer')).toBe('OldTimer is hidden by the Active only filter.');
    const gm = view({ title: 'GM' });
    expect(hiddenMatches(rows, gm, 'grebe')?.show).toMatchObject({ title: null });
    expect(hiddenNote(found(rows, gm, 'grebe'), gm, 'grebe')).toBe('Grebe is hidden by the GM title filter.');
  });

  it('counts several hidden players, naming every filter that hides them', () => {
    const both = found([...rows, row('Umber2', 1200, 5, '2020-01-01')], view(), 'umber');
    expect(both.names).toEqual(['Umber_Owl', 'Umber2']);
    expect(both.show).toMatchObject({ minOpps: 5, status: 'all' });
    expect(hiddenNote(both, view(), 'umber')).toBe('2 players matching "umber" are hidden by the minimum of 30 opponents and the Active only filter.');
  });

  it('says nothing when the search finds someone shown, nobody at all, or there is no search', () => {
    expect(hiddenMatches(rows, view(), 'grebe')).toBeNull();
    expect(hiddenMatches(rows, view(), 'nobody')).toBeNull();
    expect(hiddenMatches(rows, view(), '')).toBeNull();
  });
});

describe('findPlayer', () => {
  const rows = [row('Finch', 1900), row('Wren', 1800, 12), row('Wrenna', 1700)];

  it.each([
    ['one the filters show', 'finch', 'shown'],
    ['one a filter hides, whoever else the name matches', 'Wren', 'hidden'],
    ['one with no rating here', 'Robin', 'absent'],
  ])('finds %s', (_, name, want) => {
    expect(findPlayer(rows, view(), name).kind).toBe(want);
  });

  it('gives the view that shows a hidden player, searched for, and why they are hidden', () => {
    const got = findPlayer(rows, view({ search: 'finch', page: 3 }), 'Wren');
    if (got.kind !== 'hidden') throw new Error(`got ${got.kind}, want hidden`);
    expect(got.show).toMatchObject({ search: 'Wren', minOpps: 12, page: 1 });
    expect(search(rankPool(rows, got.show), got.show.search).jumpTo).toBe('Wren');
    expect(got.note).toBe('Wren is hidden by the minimum of 30 opponents (12 played).');
  });
});

describe('viewAtPage', () => {
  it.each([
    ['drops a search that jumped to a player, which would hold the page', 'Finch', ''],
    ['keeps a search that narrows the table', null, 'finch'],
  ])('%s', (_, jumpTo, want) => {
    expect(viewAtPage(view({ search: 'finch', page: 1 }), 3, jumpTo)).toMatchObject({ page: 3, search: want });
  });
});

describe('ranking tracks', () => {
  it('defaults to community and parses/writes ranking param', () => {
    expect(DEFAULT_VIEW.ranking).toBe('community');
    const sb = parseView(new URLSearchParams('ranking=superblitz'), {});
    expect(sb.ranking).toBe('superblitz');
    expect(sb.minOpps).toBe(0);
    expect(viewParams(sb).get('ranking')).toBe('superblitz');
    expect(viewParams(sb).has('min_opps')).toBe(false);
  });

  it('sets minOpps to 0 for superblitz/pulse and restores 30 when returning to community or combined', () => {
    expect(defaultMinOpps(null, 'superblitz')).toBe(0);
    expect(defaultMinOpps(null, 'pulse')).toBe(0);
    expect(defaultMinOpps(null, 'community')).toBe(30);
    expect(defaultMinOpps(null, 'community_superblitz')).toBe(30);

    const sb = withRanking(DEFAULT_VIEW, 'superblitz');
    expect(sb).toMatchObject({ ranking: 'superblitz', minOpps: 0, page: 1 });
    const back = withRanking(sb, 'community');
    expect(back).toMatchObject({ ranking: 'community', minOpps: 30, page: 1 });
    const combined = withRanking(sb, 'community_superblitz');
    expect(combined).toMatchObject({ ranking: 'community_superblitz', minOpps: 30, page: 1 });
  });
});

describe('boardOfYear', () => {
  it.each([
    ['Glicko-D, all formats', 'glicko2_daneo' as const, 0 as const],
    ['the Season Reset model, three players', 'glicko2_daneo_softer' as const, 3 as const],
  ])('names the year\'s run with the chosen model and format, and no live players: %s', (_name, model, format) => {
    const year = { run_id: 7, year: 2024, snapshot: '2024-12-31', rows: [{ name: 'ann' }] } as unknown as YearLeaderboard;
    expect(boardOfYear(year, model, format)).toEqual({ run_id: 7, model, format, list: null, players: [] });
  });
});

const DECEMBER = { month: '2026-12', through: '2026-11-30', published_at: null, corrected_at: null };
const onList = (c_rating: number, rank = 1) => ({ list: { rating: c_rating + 100, rd: 40, c_rating, rank } });

describe('boardRows', () => {
  const rows = [
    row('played since', 1700, 40, '2026-12-05', onList(1800, 2)),
    row('idle since', 1640, 40, '2026-11-20', onList(1650, 3)),
    row('first rated since', 1900, 40, '2026-12-07'),
  ];

  it('rates and ranks by the list, leaving out who is not on it', () => {
    const got = boardRows(rows, DECEMBER, false);
    expect(got.map((p) => [p.name, p.c_rating, p.rating, p.rd, p.rank])).toEqual([
      ['played since', 1800, 1900, 40, 2],
      ['idle since', 1650, 1750, 40, 3],
    ]);
  });

  it('gives Live figures only to a player who has played since the list closed', () => {
    const got = boardRows(rows, DECEMBER, false);
    expect(got.map((p) => p.liveNow)).toEqual([{ rating: 1800, c_rating: 1700 }, null]);
  });

  it.each([
    ['Live asked for', DECEMBER, true],
    ['a run that kept no list', null, false],
  ])('keeps every player and the figures so far with %s', (_, list, live) => {
    const got = boardRows(rows, list, live);
    expect(got.map((p) => [p.name, p.c_rating, p.liveNow])).toEqual([
      ['played since', 1700, null],
      ['idle since', 1640, null],
      ['first rated since', 1900, null],
    ]);
  });
});

describe('listLine', () => {
  it.each([
    ['the list by its month and last day', DECEMBER, false, 'December 2026 ratings · games to 30 Nov 2026'],
    ['Live as unofficial, and the list it becomes', DECEMBER, true, 'Live · unofficial until the January 2027 ratings'],
    ['a year end', { month: '2027-01', through: '2026-12-31', published_at: null, corrected_at: null }, false, 'January 2027 ratings · games to 31 Dec 2026'],
    ['nothing for a run with no list', null, false, ''],
  ])('names %s', (_, list, live, want) => {
    expect(listLine(list, live)).toBe(want);
  });
});

describe('listLine with its dates', () => {
  const dated = { ...DECEMBER, published_at: '2026-12-01T01:20:00Z', corrected_at: '2026-12-09T01:15:00Z' };

  it('says when the list was published and last corrected', () => {
    expect(listLine(dated, false)).toBe('December 2026 ratings · games to 30 Nov 2026 · published 1 Dec · corrected 9 Dec');
  });

  it('leaves out a correction that never happened', () => {
    expect(listLine({ ...dated, corrected_at: null }, false)).toBe('December 2026 ratings · games to 30 Nov 2026 · published 1 Dec');
  });

  it('gives the days in the reader\u2019s zone', () => {
    expect(listLine({ ...dated, corrected_at: null }, false, 'America/Los_Angeles')).toContain('published 30 Nov');
  });
});

describe('ratingNote', () => {
  it('adds what the bracketed Live figure is to a column on the list', () => {
    expect(ratingNote('What it is.', DECEMBER, false)).toBe(
      'What it is. Official: the December 2026 ratings, games to 30 Nov 2026. In brackets, Live: with this month\u2019s games so far, official in the January 2027 ratings.',
    );
  });

  it.each([
    ['under Live', DECEMBER, true],
    ['for a run with no list', null, false],
  ])('leaves the note as it is %s', (_, list, live) => {
    expect(ratingNote('What it is.', list, live)).toBe('What it is.');
  });
});

describe('the Live choice', () => {
  it('is read from and written to the address', () => {
    const v = parseView(new URLSearchParams('live=1'), {});
    expect(v.live).toBe(true);
    expect(viewParams(v).toString()).toBe('live=1');
    expect(viewParams(view()).has('live')).toBe(false);
  });

  it('is a filter chip that Clear filters removes', () => {
    expect(chosenFilters(view({ live: true })).map((c) => c.label)).toEqual(['Ranked by: Live (unofficial)']);
    expect(hasFilters(view({ live: true }))).toBe(true);
    expect(withoutFilters(view({ live: true })).live).toBe(false);
  });

  it('asks the CSV for Live, but never in a year\u2019s archive', () => {
    expect(new URL(csvUrl('http://api', 7, view({ live: true }), false)).searchParams.get('live')).toBe('true');
    expect(new URL(csvUrl('http://api', 7, view(), false)).searchParams.has('live')).toBe(false);
    expect(new URL(csvUrl('http://api', 7, view({ live: true, year: 2024 }), false)).searchParams.has('live')).toBe(false);
  });

  it('compares with the last update only under Live, where figures change daily', () => {
    expect(parseView(new URLSearchParams('delta=last_update'), {}).delta).toBe('none');
    expect(parseView(new URLSearchParams('delta=last_update&live=1'), {}).delta).toBe('last_update');
  });
});

describe('ratedInLists', () => {
  it.each([
    ['games across months count in a run of lists', '2025-11-04', '2026-12-12', 'count in the ratings of December 2025 to January 2027'],
    ['games within one month count in one list', '2026-12-02', '2026-12-28', 'count in the January 2027 ratings'],
    ['a game on the last day of a month counts in the next month\u2019s list', '2026-11-30', '2026-12-01', 'count in the ratings of December 2026 to January 2027'],
    ['nothing without games', null, null, ''],
  ])('%s', (_, first, last, want) => {
    expect(ratedInLists(first, last)).toBe(want);
  });
});
