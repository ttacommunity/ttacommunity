import { describe, expect, it } from 'vitest';
import type { Player, PlayerHistory, Rival } from '@ttac/shared/ratings';
import { ROWS_SHOWN } from './show-all';
import {
  averageCulture,
  chartData,
  chartTicks,
  labelGap,
  chartYBounds,
  chartYScale,
  goldenTimeWarp,
  linearTimeWarp,
  RATING_TIERS,
  formatCards,
  shownRating,
  pointTitle,
  isLivePoint,
  hasPlayerPage,
  hasProfileOptions,
  isProvisional,
  matrixHref,
  matrixParams,
  parseMatrixView,
  pageModel,
  parsePlayerView,
  playerHref,
  playerParams,
  profileHref,
  ratingIn,
  renamedView,
  searchHref,
  signedDelta,
  unrankedReason,
  runYears,
  seatName,
  seatDeltaClass,
  visibleRivals,
  RIVAL_COLUMNS,
} from './player-view';


describe('playerHref', () => {
  it.each([
    ['a plain name', 'alder440', '/ratings/player/?name=alder440'],
    ['a space', 'gila loomer', '/ratings/player/?name=gila+loomer'],
    ['query characters', 'a&b=c', '/ratings/player/?name=a%26b%3Dc'],
  ])('puts the name in the query, encoded: %s', (_name, name, want) => {
    expect(playerHref(name)).toBe(want);
  });

  it.each([
    ['names another ranking', 'superblitz', '/ratings/player/?name=alder440&ranking=superblitz'],
    ['leaves out the community ranking', 'community', '/ratings/player/?name=alder440'],
  ] as const)('%s', (_name, ranking, want) => {
    expect(playerHref('alder440', ranking)).toBe(want);
  });

  it('reads and writes a ranking other than community in the page address', () => {
    const v = parsePlayerView(new URLSearchParams('name=alder440&ranking=superblitz'), {});
    expect(v.ranking).toBe('superblitz');
    expect(playerParams(v).get('ranking')).toBe('superblitz');
  });
});

describe('searchHref', () => {
  const names = ['alder440', 'gila loomer'];
  it.each([
    ['a name in full', 'alder440', '/ratings/player/?name=alder440'],
    ['a name in another case', 'Gila Loomer', '/ratings/player/?name=gila+loomer'],
    ['a name with spaces around it', '  alder440 ', '/ratings/player/?name=alder440'],
    ['part of a name', 'alder', '/ratings/?search=alder'],
    ['a list of names', 'alder440, gila loomer', '/ratings/?search=alder440%2C+gila+loomer'],
    ['a name not rated', 'nobody', '/ratings/?search=nobody'],
  ])('leads %s to its page', (_name, term, want) => {
    expect(searchHref(names, term)).toBe(want);
  });
});

describe('renamedView', () => {
  const view = { name: 'Annie', engine: 'glicko2_daneo', format: 0 };
  it.each([
    ['the name asked for', 'Annie', null],
    ['an old name', 'ann', { ...view, name: 'ann' }],
    ['another case', 'ANNIE', { ...view, name: 'ANNIE' }],
  ])('takes the name the player has now when the address asked by another: %s', (_name, answered, want) => {
    expect(renamedView(view, answered)).toEqual(want);
  });
});

describe('hasPlayerPage', () => {
  it.each([
    ['a player', 'alder440', true],
    ['a deleted or banned player', 'Deleted player', false],
    ['a player whatever their name', 'Unknown player', true],
  ])('%s', (_name, name, want) => {
    expect(hasPlayerPage(name)).toBe(want);
  });
});

describe('parsePlayerView', () => {
  it('reads the name, upstream options and the games page', () => {
    const p = new URLSearchParams('name=Ann&model=glicko2_std&reset_mode=softer&format=3&match_page=4');
    expect(parsePlayerView(p, {})).toEqual({ name: 'Ann', ranking: 'community', engine: 'glicko2_std', reset: 'softer', format: 3, matchPage: 4 });
  });

  it('falls back to remembered choices, then the defaults', () => {
    expect(parsePlayerView(new URLSearchParams('name=Ann'), { engine: 'glicko2_std', format: 2 })).toEqual({
      name: 'Ann',
      ranking: 'community',
      engine: 'glicko2_std',
      reset: 'continuous',
      format: 2,
      matchPage: 1,
    });
  });

  it.each(['0', '-2', 'x', '1.5'])('ignores games page %s, not a whole number from 1', (bad) => {
    expect(parsePlayerView(new URLSearchParams(`name=a&match_page=${bad}`), {}).matchPage).toBe(1);
  });

  it('gives an empty name when none is asked for', () => {
    expect(parsePlayerView(new URLSearchParams(''), {}).name).toBe('');
  });
});

describe('playerParams', () => {
  const view = { name: 'Ann B', ranking: 'community', engine: 'glicko2_std', reset: 'softer', format: 4, matchPage: 1 } as const;

  it('always names the options, as upstream links do, and leaves out page 1', () => {
    expect(playerParams(view).toString()).toBe('name=Ann+B&model=glicko2_std&format=4&reset_mode=softer');
  });

  it('names a later games page', () => {
    expect(playerParams({ ...view, matchPage: 3 }).get('match_page')).toBe('3');
  });
});

describe('pageModel', () => {
  it('adds the season reset to GlickoD, which Standard does not have', () => {
    expect(pageModel('glicko2_daneo', 'continuous')).toBe('glicko2_daneo');
    expect(pageModel('glicko2_daneo', 'softer')).toBe('glicko2_daneo_softer');
    expect(pageModel('glicko2_std', 'softer')).toBe('glicko2_std');
  });
});

const player = (games: number, last: string | null, newest: string | null): Player => ({
  run_id: 1,
  list: null,
  name: 'Ann',
  country: null,
  title: null,
  peak: null,
  has_videos: false,
  last_played: last,
  newest_game: newest,
  games: [
    { format: 0, games },
    { format: 2, games: 20 },
    { format: 3, games: 0 },
    { format: 4, games: 0 },
  ],
  ratings: [
    { model: 'glicko2_daneo_softer', format: 2, rank: 5, rating: 1700, rd: 60, c_rating: 1520, opponents: 20, win_rate: 50, list: null },
  ],
});

describe('averageCulture', () => {
  it.each([
    [182.25, '182.3'],
    [0, '0.0'],
    [null, '—'],
  ])('writes an average culture of %s as %s, a dash where no game recorded culture', (avg, want) => {
    expect(averageCulture(avg)).toBe(want);
  });
});

describe('unrankedReason', () => {
  const rated = { model: 'glicko2_daneo', format: 0, rank: 12, rating: 1700, rd: 60, c_rating: 1580, opponents: 40, win_rate: 50, list: null } as const;
  it.each([
    ['ranked', rated, null],
    ['fewer than 30 opponents', { ...rated, rank: null, opponents: 29 }, 'fewer than 30 opponents'],
    ['inactive', { ...rated, rank: null, opponents: 30 }, 'inactive in the last 12 months'],
  ])('%s', (_, rating, want) => {
    expect(unrankedReason(rating)).toBe(want);
  });
});

describe('isProvisional', () => {
  // Provisional means under 15 games in the format while active; a missing date counts as 1900, as upstream.
  it.each([
    { name: '14 games, active', games: 14, last: '2026-01-01', newest: '2026-08-31', format: 0, want: true },
    { name: '15 games, active', games: 15, last: '2026-01-01', newest: '2026-08-31', format: 0, want: false },
    { name: '3 games in another format', games: 3, last: '2026-01-01', newest: '2026-08-31', format: 2, want: false },
    { name: 'a year to the day before the newest game', games: 3, last: '2025-08-31', newest: '2026-08-31', format: 0, want: true },
    { name: 'more than a year before the newest game', games: 3, last: '2025-08-30', newest: '2026-08-31', format: 0, want: false },
    { name: 'no dates at all', games: 3, last: null, newest: null, format: 0, want: true },
    { name: 'no last game, a newest game', games: 3, last: null, newest: '2026-08-31', format: 0, want: false },
  ] as const)('$name: provisional is $want', ({ games, last, newest, format, want }) => {
    expect(isProvisional(player(games, last, newest), format)).toBe(want);
  });
});

describe('ratingIn', () => {
  it('finds the rating for a model and format, or none', () => {
    const p = player(3, null, null);
    expect(ratingIn(p, 'glicko2_daneo_softer', 2)?.rank).toBe(5);
    expect(ratingIn(p, 'glicko2_std', 2)).toBeUndefined();
  });
});

describe('formatCards', () => {
  it("gives GlickoD's rating in every format, in upstream's order, for the reset mode chosen", () => {
    const p = player(3, null, null);
    p.ratings.push(
      { model: 'glicko2_daneo', format: 0, rank: 9, rating: 1800, rd: 50, c_rating: 1650, opponents: 40, win_rate: 55, list: null },
      { model: 'glicko2_daneo_softer', format: 0, rank: 7, rating: 1810, rd: 51, c_rating: 1657, opponents: 40, win_rate: 55, list: null },
      { model: 'glicko2_daneo', format: 3, rank: 2, rating: 1900, rd: 70, c_rating: 1690, opponents: 12, win_rate: 60, list: null },
    );

    const cards = formatCards(p, 'continuous');

    expect(cards.map((c) => [c.format, c.label, c.rating?.rank ?? null])).toEqual([
      [0, 'Overall (All Formats)', 9],
      [2, '2-Player (Duels)', null],
      [3, '3-Player Tables', 2],
      [4, '4-Player Tables', null],
    ]);
    expect(formatCards(p, 'softer')[0].rating?.rank).toBe(7);
  });
});

describe('chartData', () => {
  const history: PlayerHistory = {
    run_id: 1,
    name: 'Ann',
    format: 0,
    series: [
      {
        model: 'glicko2_daneo',
        points: [
          { date: '2025-02-28', rating: 1810.04, c_rating: 1700.06 },
          { date: '2025-01-31', rating: 1800, c_rating: 1690 },
        ],
      },
      { model: 'glicko2_daneo_softer', points: [{ date: '2024-12-31', rating: 1500.55, c_rating: 1400 }] },
    ],
  };

  it('lines every engine up on every date any model has, rounded to 0.1', () => {
    const got = chartData(history, 'continuous', 'expected');
    expect(got.labels).toEqual(['2024-12-31', '2025-01-31', '2025-02-28']);
    expect(got.series.glicko2_daneo).toEqual([null, 1800, 1810]);
    expect(got.series.glicko2_std).toEqual([null, null, null]);
  });

  it('reads the season-reset models and the conservative curve; Standard has no season reset', () => {
    const got = chartData(history, 'softer', 'conservative');
    expect(got.series.glicko2_daneo).toEqual([1400, null, null]);
    expect(got.series.glicko2_std).toEqual([null, null, null]);
  });

  it('supports selecting all modes and all curves simultaneously', () => {
    const got = chartData(history, 'all', 'all');
    expect(got.lines.map((l) => l.label)).toEqual([
      '👑 GlickoD (Continuous) (E)',
      '👑 GlickoD (Continuous) (C)',
      '👑 GlickoD (Season Reset) (E)',
      '👑 GlickoD (Season Reset) (C)',
    ]);
    expect(got.lines[0].data).toEqual([null, 1800, 1810]);
    expect(got.lines[1].data).toEqual([null, 1690, 1700.1]);
    expect(got.lines[2].data).toEqual([1500.6, null, null]);
    expect(got.lines[3].data).toEqual([1400, null, null]);
  });

  it('draws each model and mode in its role colour, filled under the expected curve only', () => {
    const all: PlayerHistory = { ...history, series: [...history.series, { model: 'glicko2_std', points: [{ date: '2025-01-31', rating: 1600, c_rating: 1500 }] }] };
    const got = chartData(all, 'all', 'all').lines.map((l) => [l.label, l.color, l.fill]);
    expect(got).toEqual([
      ['👑 GlickoD (Continuous) (E)', '--model-daneo', '--model-daneo-wash'],
      ['👑 GlickoD (Continuous) (C)', '--model-daneo', undefined],
      ['Glicko-2 Standard (Continuous) (E)', '--model-std', '--model-std-wash'],
      ['Glicko-2 Standard (Continuous) (C)', '--model-std', undefined],
      ['👑 GlickoD (Season Reset) (E)', '--model-daneo-reset', '--model-daneo-reset-wash'],
      ['👑 GlickoD (Season Reset) (C)', '--model-daneo-reset', undefined],
    ]);
  });

  it('anchors minDate to first data point and places first point at x=0', () => {
    const got = chartData(history, 'continuous', 'expected');
    expect(got.minDate).toBe('2024-12-31');
    const firstLinePoint = got.lines[0].points?.[0];
    expect(firstLinePoint?.x).toBe(0);
  });
});

describe('goldenTimeWarp and linearTimeWarp', () => {
  const minDate = '2021-11-30';
  const maxDate = '2026-09-30';

  it('pins start date to 0 and latest date to 100 in both modes', () => {
    expect(goldenTimeWarp(minDate, minDate, maxDate)).toBe(0);
    expect(goldenTimeWarp(maxDate, minDate, maxDate)).toBe(100);
    expect(linearTimeWarp(minDate, minDate, maxDate)).toBe(0);
    expect(linearTimeWarp(maxDate, minDate, maxDate)).toBe(100);
  });

  it('progressively expands each successive year: current > last year > 2 ago > 3 ago', () => {
    const w2022 = goldenTimeWarp('2022-01-01', minDate, maxDate);
    const w2023 = goldenTimeWarp('2023-01-01', minDate, maxDate);
    const w2024 = goldenTimeWarp('2024-01-01', minDate, maxDate);
    const w2025 = goldenTimeWarp('2025-01-01', minDate, maxDate);
    const w2026 = goldenTimeWarp('2026-01-01', minDate, maxDate);

    const span2022 = w2023 - w2022;
    const span2023 = w2024 - w2023;
    const span2024 = w2025 - w2024;
    const span2025 = w2026 - w2025;

    expect(span2023).toBeGreaterThan(span2022);
    expect(span2024).toBeGreaterThan(span2023);
    expect(span2025).toBeGreaterThan(span2024);
  });

  it('maintains strict monotonicity over multi-year timeline', () => {
    const dates = ['2021-11-30', '2022-06-01', '2023-01-01', '2024-01-01', '2025-01-01', '2025-09-30', '2026-03-31', '2026-09-30'];
    const warps = dates.map((d) => goldenTimeWarp(d, minDate, maxDate));
    for (let i = 1; i < warps.length; i++) {
      expect(warps[i]).toBeGreaterThan(warps[i - 1]);
    }
  });

  it('scales sub-year timelines continuously with recency acceleration', () => {
    const d0 = '2026-01-01';
    const dMid = '2026-04-01';
    const dEnd = '2026-07-01';
    const gVal = goldenTimeWarp(dMid, d0, dEnd);
    expect(gVal).toBeLessThan(30);
    expect(gVal).toBeGreaterThan(15);
  });
});

describe('chartTicks', () => {
  const minDate = '2021-11-30';
  const maxDate = '2026-09-30';

  it('returns sorted ticks on [0, 100] for perspective scale', () => {
    const ticks = chartTicks(minDate, maxDate, 'perspective');
    expect(ticks.length).toBeGreaterThan(5);
    for (let i = 1; i < ticks.length; i++) {
      expect(ticks[i].x).toBeGreaterThan(ticks[i - 1].x);
    }
    // Recent year has bi-monthly ticks with dates
    expect(ticks.some((t) => t.label.includes('26'))).toBe(true);
    // Older era has year markers
    expect(ticks.some((t) => t.label === '2023')).toBe(true);
  });

  it('returns ticks for linear scale', () => {
    const ticks = chartTicks(minDate, maxDate, 'linear');
    expect(ticks.length).toBeGreaterThan(3);
    for (let i = 1; i < ticks.length; i++) {
      expect(ticks[i].x).toBeGreaterThan(ticks[i - 1].x);
    }
  });

  it('includes every full year transition on the x axis without skipping in both perspective and linear scales', () => {
    for (const scale of ['perspective', 'linear'] as const) {
      const ticks = chartTicks(minDate, maxDate, scale);
      const labels = ticks.map((t) => t.label);
      expect(labels).toContain('2022');
      expect(labels).toContain('2023');
      expect(labels).toContain('2024');
      expect(labels).toContain('2025');
      expect(labels).toContain('2026');
    }
  });

  it('includes starting year when career begins in January', () => {
    for (const scale of ['perspective', 'linear'] as const) {
      const ticks = chartTicks('2021-01-01', maxDate, scale);
      expect(ticks[0]).toMatchObject({ x: 0, label: '2021', isYear: true });
      expect(ticks.filter((t) => t.isYear)).toHaveLength(6);
    }
  });

  it('labels year at x=0 when career starts in January', () => {
    const ticks = chartTicks('2022-01-01', maxDate, 'perspective');
    expect(ticks[0].x).toBe(0);
    expect(ticks[0].label).toBe('2022');
  });

  it('flags year ticks with isYear true and sub-year month ticks with isYear false', () => {
    const ticks = chartTicks(minDate, maxDate, 'perspective');
    const yearTick = ticks.find((t) => t.label === '2023');
    expect(yearTick).toBeDefined();
    expect(yearTick?.isYear).toBe(true);

    const monthTick = ticks.find((t) => t.label.includes(" '26"));
    expect(monthTick).toBeDefined();
    expect(monthTick?.isYear).toBe(false);
  });
});

describe('chartTicks spacing', () => {
  const cases = (['perspective', 'linear'] as const).flatMap((scale) => [2.5, 6, 12].map((gap) => [scale, gap] as const));

  it.each(cases)('%s scale, gap %s: no two labels closer than the gap, and an edge label 1.5 gaps clear', (scale, gap) => {
    const ticks = chartTicks('2020-01-20', '2025-02-15', scale, gap).filter((t) => t.label !== '');
    for (let i = 1; i < ticks.length; i++) {
      const [a, b] = [ticks[i - 1], ticks[i]];
      const edge = a.x === 0 || b.x === 100;
      expect(b.x - a.x, `${a.label} to ${b.label}`).toBeGreaterThanOrEqual(edge ? 1.5 * gap : gap);
    }
  });

  it.each(cases)('%s scale, gap %s: keeps a tick for every year', (scale, gap) => {
    const years = chartTicks('2020-01-20', '2025-02-15', scale, gap).filter((t) => t.isYear);
    expect(years).toHaveLength(5);
  });
});

describe('labelGap', () => {
  it.each([
    ['a wide chart keeps the smallest gap', 4000, 2.5],
    ['a narrow chart spaces labels by their width', 600, 10],
  ])('%s', (_, width, want) => {
    expect(labelGap(width)).toBe(want);
  });
});

describe('chartYBounds', () => {
  const multiYearHistory: PlayerHistory = {
    run_id: 10,
    name: 'eepogi',
    format: 0,
    series: [
      {
        model: 'glicko2_daneo',
        points: [
          { date: '2022-01-01', rating: 1520, c_rating: 1050 }, // early placement dip
          { date: '2023-01-01', rating: 1650, c_rating: 1400 },
          { date: '2025-06-01', rating: 1760, c_rating: 1680 }, // recent
          { date: '2025-12-01', rating: 1830, c_rating: 1750 }, // recent
          { date: '2026-05-01', rating: 1900, c_rating: 1820 }, // recent
        ],
      },
    ],
  };

  it('preserves full historical range without clipping in perspective mode while keeping peak near top', () => {
    const bounds = chartYBounds(multiYearHistory, 'perspective', 'continuous', 'expected');
    expect(bounds).not.toBeNull();
    if (!bounds) return;
    expect(bounds.min).toBe(1500);
    expect(bounds.max).toBe(1950);
  });

  it('allocates dominant vertical space to recent focal range and compresses lower tail in perspective mode', () => {
    const s = chartYScale(multiYearHistory, 'perspective', 'continuous', 'expected');
    expect(s).not.toBeNull();
    if (!s) return;
    expect(s.axisMin).toBe(1500);
    expect(s.axisMax).toBe(1950);
    expect(s.fMin).toBe(1700);
    expect(s.fMax).toBe(1950);

    const y1520 = s.warpY(1520);
    const y1700 = s.warpY(1700);
    const y1800 = s.warpY(1800);
    const y1900 = s.warpY(1900);

    expect(y1520).toBeGreaterThanOrEqual(5);
    expect(y1700).toBeGreaterThan(y1520);
    expect(y1800).toBeGreaterThan(y1700);
    expect(y1900).toBeGreaterThan(y1800);

    const focalSlope = (s.warpY(1900) - s.warpY(1800)) / 100;
    const lowerSlope = (s.warpY(1700) - s.warpY(1500)) / 200;
    expect(focalSlope).toBeGreaterThan(lowerSlope * 2);
  });

  it('spans all-time range in linear mode', () => {
    const bounds = chartYBounds(multiYearHistory, 'linear', 'continuous', 'expected');
    expect(bounds).not.toBeNull();
    if (!bounds) return;
    expect(bounds.min).toBeLessThanOrEqual(1500);
    expect(bounds.max).toBeGreaterThanOrEqual(1900);
  });

  it('excludes conservative low values when curve is expected', () => {
    const bounds = chartYBounds(multiYearHistory, 'linear', 'continuous', 'expected');
    if (!bounds) return;
    expect(bounds.min).toBeGreaterThan(1050); // should not be anchored to c_rating 1050
  });

  it('filters bounds to active engines when specified', () => {
    const multiEngineHistory: PlayerHistory = {
      run_id: 10,
      name: 'eepogi',
      format: 0,
      series: [
        {
          model: 'glicko2_daneo',
          points: [{ date: '2026-01-01', rating: 1800, c_rating: 1700 }],
        },
        {
          model: 'glicko2_std',
          points: [{ date: '2026-01-01', rating: 2200, c_rating: 2100 }],
        },
      ],
    };
    const daneoOnly = chartYBounds(multiEngineHistory, 'perspective', 'continuous', 'expected', new Set(['glicko2_daneo']));
    expect(daneoOnly).not.toBeNull();
    expect(daneoOnly?.max).toBeLessThan(2000);

    const withStd = chartYBounds(multiEngineHistory, 'perspective', 'continuous', 'expected', new Set(['glicko2_daneo', 'glicko2_std']));
    expect(withStd).not.toBeNull();
    expect(withStd?.max).toBeGreaterThanOrEqual(2200);
  });
});

describe('RATING_TIERS', () => {
  it('defines the standard competitive rating tiers with distinct styling', () => {
    expect(RATING_TIERS.length).toBeGreaterThanOrEqual(5);
    expect(RATING_TIERS[0].min).toBe(0);
    expect(RATING_TIERS[RATING_TIERS.length - 1]?.max).toBe(3000);
    for (const tier of RATING_TIERS) {
      expect(tier.name).toBeTruthy();
    }
  });

  it.each(RATING_TIERS.map((t) => [t.name, t] as const))('shades %s in its band role', (_, tier) => {
    expect(tier.band).toMatch(/^--band-[a-z]+$/);
    if (tier.edge !== undefined) expect(tier.edge).toBe(`${tier.band}-edge`);
  });
});


describe('signedDelta', () => {
  it.each([
    [2.1, '+2.1'],
    [-3, '-3.0'],
    [0, '0.0'],
    [-0, '0.0'],
    [0.04, '0.0'],
    [-0.04, '0.0'],
    [0.05, '+0.1'],
    [null, '—'],
  ])('writes upstream ΔR: %s as %s', (delta, want) => {
    expect(signedDelta(delta)).toBe(want);
  });
});

const rival = (name: string, games: number, wins = 0, draws = 0): Rival => ({
  name,
  games,
  wins,
  losses: games - wins - draws,
  draws,
  win_rate: Math.round(((wins + draws / 2) / games) * 1000) / 10,
});

describe('visibleRivals', () => {
  const many = Array.from({ length: 35 }, (_, i) => rival(`p${String(i).padStart(2, '0')}`, 40 - i, i % 3));

  it('shows the first rows a long table shows until expanded', () => {
    expect(visibleRivals(many, { filter: '', minGames: 1, expanded: false, sort: null }).map((r) => r.name)).toHaveLength(ROWS_SHOWN);
    expect(visibleRivals(many, { filter: '', minGames: 1, expanded: true, sort: null })).toHaveLength(35);
  });

  it('shows every match of a name filter or a minimum, past the first 30', () => {
    expect(visibleRivals(many, { filter: 'P3', minGames: 1, expanded: false, sort: null }).map((r) => r.name)).toEqual([
      'p30',
      'p31',
      'p32',
      'p33',
      'p34',
    ]);
    expect(visibleRivals(many, { filter: '', minGames: 38, expanded: false, sort: null })).toHaveLength(3);
  });

  it('sorts by a column, the first rows of the new order shown', () => {
    const got = visibleRivals(many, { filter: '', minGames: 1, expanded: false, sort: { col: 'games', desc: false } });
    expect(got).toHaveLength(ROWS_SHOWN);
    expect(got[0].name).toBe('p34');
    const byName = visibleRivals([rival('b', 1), rival('a', 1)], {
      filter: '',
      minGames: 1,
      expanded: false,
      sort: { col: 'name', desc: false },
    });
    expect(byName.map((r) => r.name)).toEqual(['a', 'b']);
  });

  it.each([
    ['names ascending', 'name', 'asc'],
    ['games descending', 'games', 'desc'],
    ['win rates descending', 'win_rate', 'desc'],
  ] as const)('sorts %s first', (_name, col, first) => {
    expect(RIVAL_COLUMNS[col].first).toBe(first);
  });
});

describe('matrix page address', () => {
  it.each([
    [
      'reads the name, model, reset mode, format and year',
      'name=Ann&model=glicko2_std&format=3&reset_mode=softer&year=2024',
      {},
      { name: 'Ann', engine: 'glicko2_std', reset: 'softer', format: 3, year: 2024 },
    ],
    [
      'falls back to the remembered choices',
      'name=Ann',
      { format: 2, reset: 'softer' },
      { name: 'Ann', engine: 'glicko2_daneo', reset: 'softer', format: 2, year: null },
    ],
  ] as const)('%s', (_name, query, remembered, want) => {
    expect(parseMatrixView(new URLSearchParams(query), remembered)).toEqual(want);
  });

  it.each(['1999', '2101', 'x', '2024.5'])('ignores year %s, not a whole number from 2000 to 2100', (bad) => {
    expect(parseMatrixView(new URLSearchParams(`name=a&year=${bad}`), {}).year).toBeNull();
  });

  it.each([
    [
      'writes the model, format and reset mode always',
      { name: 'Ann B', engine: 'glicko2_daneo', reset: 'continuous', format: 0, year: null },
      'name=Ann+B&model=glicko2_daneo&format=0&reset_mode=continuous',
    ],
    [
      'writes the year when chosen',
      { name: 'Ann', engine: 'glicko2_daneo', reset: 'continuous', format: 4, year: 2019 },
      'name=Ann&model=glicko2_daneo&format=4&reset_mode=continuous&year=2019',
    ],
  ] as const)('%s', (_name, view, want) => {
    expect(matrixParams(view).toString()).toBe(want);
  });

  it("links to the matrix in the player page's model, reset mode and format", () => {
    expect(matrixHref('Ann', { engine: 'glicko2_std', reset: 'softer', format: 2 })).toBe(
      '/ratings/player/matrix/?name=Ann&model=glicko2_std&format=2&reset_mode=softer',
    );
  });

  it('links to the matrix by name alone from a page with no choices, so it opens in the remembered ones', () => {
    expect(matrixHref('Ann B')).toBe('/ratings/player/matrix/?name=Ann+B');
  });

  it("links back to the player page in the matrix's model, reset mode and format", () => {
    expect(profileHref('Ann', { engine: 'glicko2_std', reset: 'softer', format: 2 })).toBe(
      '/ratings/player/?name=Ann&model=glicko2_std&format=2&reset_mode=softer',
    );
  });
});

describe('runYears', () => {
  it.each([
    ['the years of the first and last games', '2017-03-04', '2026-08-31', [2017, 2026]],
    ['nothing when the first date is missing', null, '2026-08-31', null],
    ['nothing when the last date is missing', '2017-03-04', null, null],
  ])('gives %s', (_name, first, last, want) => {
    expect(runYears(first, last)).toEqual(want);
  });
});

describe('seat helpers', () => {
  it.each([
    [1, 'Seat 1 (Starting)'],
    [2, 'Seat 2'],
    [3, 'Seat 3'],
    [4, 'Seat 4'],
    [5, 'Seat 5'],
  ])('names seat %i %s', (seat, want) => {
    expect(seatName(seat)).toBe(want);
  });

  it.each([
    [3.5, 'delta-pos'],
    [-2.1, 'delta-neg'],
    [0, 'delta-zero'],
  ])('classes a seat delta of %d as %s', (delta, want) => {
    expect(seatDeltaClass(delta)).toBe(want);
  });
});

describe('hasProfileOptions', () => {
  const baseView = { name: 'Ann', engine: 'glicko2_daneo' as const, reset: 'continuous' as const, format: 0 as const, matchPage: 1 };
  const baseChart = { scale: 'perspective' as const, tiers: 'on' as const, medals: 'on' as const, mode: 'continuous' as const, curve: 'expected' as const, engines: new Set(['glicko2_daneo']) };
  it.each([
    ['defaults', baseView, baseChart, false],
    ['non-default track', { ...baseView, ranking: 'superblitz' as const }, baseChart, true],
    ['season reset', { ...baseView, reset: 'softer' as const }, baseChart, true],
    ['standard engine', { ...baseView, engine: 'glicko2_std' as const }, baseChart, true],
    ['linear chart scale', baseView, { ...baseChart, scale: 'linear' as const }, true],
    ['medals off', baseView, { ...baseChart, medals: 'off' as const }, true],
    ['extra chart engine', baseView, { ...baseChart, engines: new Set(['glicko2_daneo', 'glicko2_std']) }, true],
  ])('reports active options for %s', (_name, view, chart, want) => {
    expect(hasProfileOptions(view, chart)).toBe(want);
  });
});


describe('shownRating', () => {
  const live = { model: 'glicko2_daneo', format: 0, rank: 3, rating: 1810, rd: 50, c_rating: 1660, opponents: 40, win_rate: 55 } as const;
  const DECEMBER = { month: '2026-12', through: '2026-11-30', published_at: null, corrected_at: null };

  it('shows the list\u2019s figures and rank, with the Live ones beside them when the rating has moved', () => {
    const got = shownRating({ ...live, list: { rating: 1800, rd: 52, c_rating: 1644, rank: 5 } }, DECEMBER);
    expect([got?.rating, got?.rd, got?.c_rating, got?.rank]).toEqual([1800, 52, 1644, 5]);
    expect(got?.liveNow).toEqual({ rating: 1810, c_rating: 1660 });
  });

  it('shows no Live figures for a rating that has not moved since the list', () => {
    expect(shownRating({ ...live, list: { rating: 1810, rd: 49, c_rating: 1663, rank: 3 } }, DECEMBER)?.liveNow).toBeNull();
  });

  it('marks a player first rated since the list as not on it, unranked, with their figures so far', () => {
    const got = shownRating({ ...live, list: null }, DECEMBER);
    expect([got?.unlisted, got?.rank, got?.rating]).toEqual([true, null, 1810]);
  });

  it('shows a run that kept no list by its only figures', () => {
    const got = shownRating({ ...live, list: null }, null);
    expect([got?.unlisted, got?.rank, got?.liveNow]).toEqual([false, 3, null]);
  });
});

describe('a history point after the list closed', () => {
  it.each([
    ['the list\u2019s last day is official', '2026-11-30', '2026-11-30', false, '2026-11-30'],
    ['a later day is Live', '2026-12-09', '2026-11-30', true, '2026-12-09 · Live: this month so far'],
    ['a run that kept no list has no Live point', '2026-12-09', null, false, '2026-12-09'],
  ])('%s', (_, date, liveAfter, live, title) => {
    expect(isLivePoint(date, liveAfter)).toBe(live);
    expect(pointTitle(date, liveAfter)).toBe(title);
  });
});
