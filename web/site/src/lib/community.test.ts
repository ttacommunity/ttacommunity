import { describe, expect, it } from 'vitest';
import { count } from '@ttac/shared/numbers';
import type { CommunityLeaderboard, CommunityRow } from '@ttac/shared/ratings';
import { columnTitle, countingColumns, editionFacts, editionLabel, editionToShow, pageHolding, parseCommunityView, summaryTitle, titleMark, tournamentSums } from './community';

const row = (r: Partial<CommunityRow>): CommunityRow => ({
  rank: 1, name: 'ann', country: null, title: null, points: 0, events: 0, scores: {}, ...r,
});

const sampleSummary: CommunityLeaderboard['summary'] = [
  { id: 'ic', name: 'International Championship', short: 'IC', cols: ['ic_24', 'ic_25'], max_pts: 1000, badge_class: 'badge-gold', desc: 'IC' },
  { id: 'wrld', name: 'World Championship', short: 'WC', cols: ['wrld'], max_pts: 2500, badge_class: 'badge-gold', desc: 'WC' },
  { id: 'qd', name: 'Quick Draw', short: 'QD', cols: ['qd'], max_pts: 600, badge_class: 'badge-silver', desc: 'QD' },
];

const sampleLayout: Pick<CommunityLeaderboard, 'categories' | 'summary' | 'counting_events'> = {
  counting_events: 8,
  summary: sampleSummary,
  categories: [
    { category: 'World Championship', badge_class: 'badge-gold', columns: [{ id: 'wrld', name: 'World Championship', short: 'WC', max_pts: 2500 }] },
    { category: 'International Championship', badge_class: 'badge-gold', columns: [
      { id: 'ic_24', name: 'IC 24', short: 'IC24', max_pts: 1000 },
      { id: 'ic_25', name: 'IC 25', short: 'IC25', max_pts: 1000 },
      { id: 'ic_26', name: 'IC 26', short: 'IC26', max_pts: 1000 },
      { id: 'ic_27', name: 'IC 27', short: 'IC27', max_pts: 1000 },
    ]},
    { category: 'Invitational Cups', badge_class: 'badge-silver', columns: [
      { id: 'eif', name: 'Eiffel', short: 'EIF', max_pts: 1000 },
      { id: 'qd', name: 'Quick Draw', short: 'QD', max_pts: 600 },
    ]},
  ],
};

describe('parseCommunityView', () => {
  it.each([
    ['y2024', '2024'],
    ['race', 'race26'],
    ['1999', '1999'],
  ])("reads edition name %s as %s", (edition, want) => {
    expect(parseCommunityView(new URLSearchParams({ edition })).edition).toBe(want);
  });

  it.each([
    ['no edition', ''],
    ['the current one', 'edition=current'],
  ])('leaves the edition to admin with %s', (_, query) => {
    expect(parseCommunityView(new URLSearchParams(query)).edition).toBe('');
  });

  it('keeps 10 to 200 rows a page, all as 2000, and the standard view unless expanded', () => {
    expect(parseCommunityView(new URLSearchParams('per_page=5')).perPage).toBe(10);
    expect(parseCommunityView(new URLSearchParams('per_page=all&view=EXPANDED')).perPage).toBe(2000);
    expect(parseCommunityView(new URLSearchParams('per_page=all&view=EXPANDED')).view).toBe('expanded');
    expect(parseCommunityView(new URLSearchParams('page=x&view=grid'))).toMatchObject({ page: 1, perPage: 50, view: 'standard' });
  });
});

describe('pageHolding', () => {
  const rows = ['ann', 'bob', 'cat'].map((name) => row({ name }));

  it.each([
    ['the last row of a page', 'Bob', 1],
    ['the first row of the next', 'cat', 2],
    ['a player who is not ranked', 'dan', null],
  ])('finds %s', (_, name, want) => {
    expect(pageHolding(rows, name, 2)).toBe(want);
  });
});

describe('countingColumns', () => {
  const scores = { a: 10, b: 50, c: 50, d: 1, e: 2, f: 3, g: 4, h: 5, i: 6, j: 0 };
  const sheet = ['a', 'b', 'c', 'd', 'e', 'f', 'g', 'h', 'i', 'j'];

  it.each([
    ["a player's 8 best", scores, sheet, 8, ['b', 'c', 'a', 'i', 'h', 'g', 'f', 'e']],
    ["a player's 6 best, for an edition counting 6", scores, sheet, 6, ['b', 'c', 'a', 'i', 'h', 'g']],
    ["equal scores in the sheet's column order", { x: 500, y: 500 }, ['y', 'x'], 8, ['y', 'x']],
  ])('keeps %s', (_name, s, order, count, want) => {
    expect(countingColumns(s, order, count)).toEqual(want);
  });
});

describe('tournamentSums', () => {
  it("sums each tournament's positive events and says whether one counts", () => {
    const got = tournamentSums({ ic_24: 1000, ic_25: 510, wrld: 0, qd: 20 }, sampleSummary, ['ic_25']);
    expect(got).toEqual({ wrld: null, ic: { sum: 1510, counting: true }, qd: { sum: 20, counting: false } });
  });
});

describe('titleMark', () => {
  it.each([
    ["WC for the edition's champion, over their title", { name: 'champion', title: 'GM' }, 'WC'],
    ['a Master', { title: 'M' }, 'M'],
    ['a Super GM', { title: 'SGM' }, 'SGM'],
    ['a Silver', { title: 'S' }, 'S'],
    ['a Wood', { title: 'W' }, 'W'],
    ['nothing for no title', { title: null }, null],
  ] as const)('shows %s', (_name, fields, want) => {
    expect(titleMark(row(fields), 'champion')).toBe(want);
  });
});

describe('editionFacts', () => {
  it("counts event slots, tiers and tournaments", () => {
    expect(editionFacts(sampleLayout)).toMatchObject({ slots: 7, tiers: 3, tournaments: 3 });
  });

  it('counts the events the edition counts', () => {
    expect(editionFacts({ ...sampleLayout, counting_events: 6 }).counting).toBe(6);
  });

  it("lists each tier with its own columns and points", () => {
    const tiers = editionFacts(sampleLayout).lines;
    expect(tiers[0]).toEqual({ name: 'World Championship', events: '', maxPts: count(2500), each: false });
    expect(tiers[1]).toEqual({ name: 'International Championship', events: 'seasons 24–27', maxPts: count(1000), each: true });
    expect(tiers[2]).toEqual({ name: 'Invitational Cups', events: 'Eiffel, Quick Draw', maxPts: `600–${count(1000)}`, each: true });
  });

  it.each([
    ['nothing for one event named as its tier', 'Royal League', [['rl', 'Royal League']], ''],
    ['one season', 'Royal League', [['rl_05', 'Royal League Season 5']], 'season 5'],
    ['a run of seasons', 'Royal League', [['rl_05', 'R5'], ['rl_06', 'R6'], ['rl_08', 'R8']], 'seasons 5–8'],
    ['named events by name', 'Ladders', [['sl', 'Sodium Ladder'], ['ml', 'Mercurial Ladder']], 'Sodium Ladder, Mercurial Ladder'],
  ] as const)('names a tier’s events: %s', (_name, category, cols, want) => {
    const columns = cols.map(([id, name]) => ({ id, name, short: id, max_pts: 1000 }));
    const layout = { ...sampleLayout, categories: [{ category, badge_class: 'b', columns }] };
    expect(editionFacts(layout).lines[0]?.events).toBe(want);
  });

  it('gives no maximum for a tier with a column whose maximum is unknown', () => {
    const unknown = {
      ...sampleLayout,
      categories: [{ category: 'Cups', badge_class: 'b', columns: [{ id: 'eif', name: 'E', short: 'E', max_pts: 1000 }, { id: 'qd', name: 'Q', short: 'Q', max_pts: null }] }],
    };
    expect(editionFacts(unknown).lines[0]?.maxPts).toBeNull();
  });
});

describe('columnTitle', () => {
  it.each([
    ['a known maximum', 2500, 'World Championship (Max: 2500 pts)'],
    ['an unknown one', null, 'World Championship'],
  ] as const)('names the column with %s', (_, max, want) => {
    expect(columnTitle({ id: 'wrld', name: 'World Championship', short: 'WC', max_pts: max })).toBe(want);
  });
});

describe('summaryTitle', () => {
  it.each([
    ['its description after its name', 'Royal League', 'Sum of 4 seasons, 5–8', 'Royal League: Sum of 4 seasons, 5–8'],
    ['a description that starts with its name alone', 'World Championship', 'World Championship (won by ann)', 'World Championship (won by ann)'],
    ['its name alone without a description', 'Royal League', '', 'Royal League'],
  ] as const)('gives %s', (_, name, desc, want) => {
    expect(summaryTitle({ name, desc })).toBe(want);
  });
});

describe('editionLabel', () => {
  it.each([
    ['its short name', { name: '2025 Final Archive', short_name: '2025 Final', badge: '🏆 2025 Final' }, '2025 Final'],
    ['its name without a short one', { name: '2025 Final Archive', short_name: '', badge: '🏆 2025 Final' }, '2025 Final Archive'],
  ] as const)('labels an edition with %s, once', (_, edition, want) => {
    expect(editionLabel(edition)).toBe(want);
  });
});

describe('editionToShow', () => {
  const editions = [{ slug: 'first' }, { slug: 'second' }];
  it.each([
    ['the edition asked for', 'second', editions, 'second'],
    ["admin's first edition when none is asked for", '', editions, 'first'],
    ['none when admin shows none', '', [], null],
  ] as const)('shows %s', (_, asked, list, want) => {
    expect(editionToShow(asked, list)).toBe(want);
  });
});
