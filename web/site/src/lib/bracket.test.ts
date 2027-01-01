import { describe, expect, it } from 'vitest';
import type { BlitzEditionRow, BracketGroup, BracketSeat, SeasonBracket } from '@ttac/shared/ratings';
import {
  bracketCard,
  bracketHref,
  anchoredScroll,
  fitZoom,
  pinchZoom,
  stepZoom,
  tapRound,
  shownRounds,
  bracketGrid,
  treeReach,
  defaultView,
  bracketParams,
  defaultRound,
  groupLabel,
  groupName,
  openingSeason,
  entrantNamed,
  bracketRounds,
  groupsMatching,
  bracketPlayers,
  roadsKept,
  compactTree,
  allView,
  road,
  seatView,
  seedLabel,
  thirdPlaceSeat,
  thirdInTree,
  type BracketView,
  type ViewRound,
} from './bracket';

/** at returns xs[i], failing the test when there is none. */
function at<T>(xs: readonly T[], i: number): T {
  const x = xs[i];
  if (x === undefined) throw new Error(`no item ${i}`);
  return x;
}

const seat = (entrant: number, name: string, place = 0, next = 0, points?: number): BracketSeat => ({ entrant, name, place, next, points });
const played = (number: number, seats: BracketSeat[]): BracketGroup => ({ name: `group ${number}`, number, state: 'played', seats });
const bracket = (...rounds: BracketGroup[][]): SeasonBracket => ({
  run_id: 1,
  slug: 'grand_open',
  season: '2026',
  rounds: rounds.map((groups, i) => ({ stage: `Stage ${i + 1}`, qualifiers: false, groups })),
});

// Four groups, then two, then the final: a whole bracket of 16 players, as the API gives it.
const whole = bracket(
  [
    played(1, [seat(1, 'Aster', 1, 1, 6), seat(2, 'Brook', 2, 2, 3), seat(3, 'Cove', 3, 0, 1), seat(4, 'Dune', 4, 0, 0)]),
    played(2, [seat(5, 'Ember', 1, 1, 6), seat(6, 'Fern', 2, 2, 3), seat(7, 'Gale', 3, 0, 1), seat(8, 'Heath', 4, 0, -1)]),
    played(3, [seat(9, 'Iris', 1, 2, 6), seat(10, 'Jade', 2, 1, 3), seat(11, 'Kestrel', 3, 0, 1), seat(12, 'Lark', 4, 0, 0)]),
    played(4, [seat(13, 'Moss', 1, 2, 6), seat(14, 'Nettle', 2, 1, 3), seat(15, 'Oak', 3, 0, 1), seat(16, 'Pine', 4, 0, 0)]),
  ],
  [
    played(1, [seat(1, 'Aster', 1, 1, 6), seat(5, 'Ember', 2, 1, 3), seat(10, 'Jade', 3, 0, 1), seat(14, 'Nettle', 4, 0, 0)]),
    played(2, [seat(9, 'Iris', 1, 1, 6), seat(13, 'Moss', 2, 1, 3), seat(2, 'Brook', 3, 0, 1), seat(6, 'Fern', 4, 0, 0)]),
  ],
  [played(1, [seat(9, 'Iris', 1, 0, 6), seat(1, 'Aster', 2, 0, 3), seat(13, 'Moss', 3, 0, 1), seat(5, 'Ember', 4, 0, 0)])],
);

// The same bracket with its second round being played and no final yet.
const semi = at(whole.rounds, 1).groups;
const inPlay = bracket(at(whole.rounds, 0).groups, [{ ...at(semi, 0), state: 'running', seats: at(semi, 0).seats.map((s) => seat(s.entrant, s.name)) }, at(semi, 1)]);

describe('bracketRounds', () => {
  it("names a CGE cup's rounds by their stages", () => {
    const sizes: [string, number][] = [['Qualification', 5], ['Round 1', 4], ['Semifinals', 2], ['Final 5', 1]];
    const cup = { ...bracket(), rounds: sizes.map(([stage, n]) => ({ stage, qualifiers: false, groups: Array.from({ length: n }, (_, i) => played(i + 1, [])) })) };
    expect(bracketRounds(cup).map((r) => `${r.name} (${r.short})`)).toEqual(['Qualification (Qualification)', 'Round 1 (R1)', 'Semifinals (Semifinals)', 'Final 5 (Final 5)']);
  });

  it('adds the rounds still to come, down to the final, as empty groups', () => {
    const got = bracketRounds(inPlay);
    expect(got.map((r) => [r.name, r.state, r.groups.length])).toEqual([
      ['Stage 1', 'finished', 4],
      ['Stage 2', 'in_play', 2],
      ['Final', 'to_come', 1],
    ]);
    expect(at(at(got, 2).groups, 0).seats).toEqual([]);
  });

  it('counts the rounds still to come on from the last stage', () => {
    const eight = { ...bracket(), rounds: [{ stage: 'Round 8', qualifiers: false, groups: Array.from({ length: 8 }, (_, i) => played(i + 1, [])) }] };
    expect(bracketRounds(eight).map((r) => r.name)).toEqual(['Round 8', 'Round 9', 'Round 10', 'Final']);
  });
});

// A bracket of rounds of the sizes given, each group's winner going on to group ⌈n/2⌉, except the groups strays names.
const sized = (groups: number[], strays: Record<number, number> = {}) =>
  bracketRounds(
    bracket(
      ...groups.map((n, r) =>
        Array.from({ length: n }, (_, i) => played(i + 1, [seat(i * 4 + 1, `P${i}`, 1, r === groups.length - 1 ? 0 : i < (strays[r] ?? 0) ? Math.ceil((i + 1) / 2) + 1 : Math.ceil((i + 1) / 2))])),
      ),
    ),
  );

describe('treeReach', () => {
  it.each([
    ['a whole bracket whose winners follow the lines', sized([4, 2, 1]), 0],
    ['a single group', sized([1]), 1],
    ['a bracket with one winner astray in its first round', sized([4, 2, 1], { 0: 1 }), 1],
    ['a round that does not halve', sized([3, 2, 1]), 1],
  ])('reaches back to the first round it can draw for %s', (_name, rounds, want) => {
    expect(treeReach(rounds)).toBe(want);
  });

  it('draws no round whose runners-up go to the neighbouring group', () => {
    expect(treeReach(bracketRounds(whole))).toBe(1);
  });
});

describe('defaultView', () => {
  it.each([
    ['a big bracket, from its round of eight groups', sized([64, 32, 16, 8, 4, 2, 1]), { first: 3, last: 6 }],
    ['a bracket redrawn up to its quarter-finals, from them', sized([64, 32, 16, 8, 4, 2, 1], { 0: 40, 1: 20, 2: 10, 3: 5 }), { first: 4, last: 6 }],
    ['a small bracket, whole', sized([4, 2, 1]), { first: 0, last: 2 }],
    ['a bracket without a tree, on its latest round', sized([3, 1]), { first: 1, last: 1 }],
  ])('opens %s', (_name, rounds, want) => {
    expect(defaultView(rounds)).toMatchObject({ ...want, anchor: null });
  });

  it('opens a blitz knockout whole', () => {
    expect(defaultView(bracketRounds(blitz))).toMatchObject({ first: 0, last: 2 });
  });
});

describe('tapRound', () => {
  const opened: BracketView = { first: 3, last: 6, anchor: null };
  it.each([
    ['one round, which it shows alone', [4], { first: 4, last: 4 }],
    ['a second round, which shows the two and those between', [3, 6], { first: 3, last: 6 }],
    ['a second round before the first', [6, 3], { first: 3, last: 6 }],
    ['a third round, which starts again', [3, 6, 4], { first: 4, last: 4 }],
    ['the same round twice', [4, 4], { first: 4, last: 4 }],
  ])('chooses %s, the tree from round 3', (_name, taps, want) => {
    expect(taps.reduce((v, i) => tapRound(v, i), opened)).toMatchObject(want);
  });
});

describe('shownRounds', () => {
  const rounds = sized([64, 32, 16, 8, 4, 2, 1]);
  it.each([
    ['several rounds as a tree, joined up to the final', { first: 3, last: 6 }, 0, { start: 3, end: 6, joined: [true, true, true, false] }],
    ['rounds across the start of the tree, joined from it', { first: 1, last: 6 }, 3, { start: 1, end: 6, joined: [false, false, true, true, true, false] }],
    ['the round before the tree beside its first, unjoined', { first: 2, last: 2 }, 3, { start: 2, end: 3, joined: [false, false] }],
    ['one round of the tree beside the next, joined', { first: 5, last: 5 }, 5, { start: 5, end: 6, joined: [true, false] }],
    ['the final alone', { first: 6, last: 6 }, 0, null],
  ])('shows %s', (_name, view, reach, want) => {
    expect(shownRounds(rounds, { ...view, anchor: null }, reach, 'tree')).toEqual(want);
  });

  it.each([
    ['a round shown as a grid, alone', { first: 5, last: 5 }, null],
    ['several rounds, as a tree whatever one round shows', { first: 5, last: 6 }, { start: 5, end: 6, joined: [true, false] }],
  ])('shows %s', (_name, view, want) => {
    expect(shownRounds(rounds, { ...view, anchor: null }, 0, 'grid')).toEqual(want);
  });

  it('shows a round alone while the next is to come', () => {
    expect(shownRounds(bracketRounds(inPlay), { first: 1, last: 1, anchor: null }, 0, 'tree')).toBeNull();
  });
});

describe('bracketGrid', () => {
  const groups = (n: number) => Array.from({ length: n }, (_, i) => played(i + 1, []));
  it.each([
    ['a tree, its pairs joined', [4, 2, 1], [true, true, false], [[2, 2, 2], [4, 1, 2], [4, 1, 1]], 4],
    ['rounds that halve without lines, still between pairs of the one before', [4, 2], [false, false], [[1, 4, 1], [2, 2, 1]], 4],
    ['a round that does not halve, still between pairs, past the end of the one before', [83, 56], [false, false], [[1, 83, 1], [2, 56, 1]], 112],
    ['rounds before a tree that does not halve from them, then the tree', [6, 4, 2, 1], [false, true, true, false], [[1, 6, 1], [4, 2, 2], [8, 1, 2], [8, 1, 1]], 8],
  ])('lays out %s: each column [rows per item, items, groups per item], and the rows', (_name, sizes, joined, want, rows) => {
    const grid = bracketGrid(sizes.map(groups), joined);
    expect(grid.columns.map((c) => [c.span, c.items.length, c.items[0]?.length])).toEqual(want);
    expect(grid.rows).toBe(rows);
  });
});

describe('seatView', () => {
  const rounds = bracketRounds(whole);
  it.each([
    ['a winner going through', 0, 0, 0, { through: true, out: false, to: '→ S2 1', points: '6' }],
    ['a player knocked out', 0, 1, 3, { through: false, out: true, to: '', points: '−1' }],
    ['the champion', 2, 0, 0, { through: true, out: false, to: 'Champion', points: '6' }],
    ['the runner-up of the final', 2, 0, 1, { through: false, out: false, to: '', points: '3' }],
  ] as const)('shows %s', (_name, r, g, s, want) => {
    const group = at(at(rounds, r).groups, g);
    expect(seatView(rounds, r, group, at(group.seats, s))).toEqual(want);
  });

  it.each([
    ['its winner through', 0, { through: true, out: false, to: '', points: '6' }],
    ['its runner-up through', 1, { through: true, out: false, to: '', points: '3' }],
    ['its third out', 2, { through: false, out: true, to: '', points: '1' }],
  ])('shows a finished group whose next round is still to come with %s', (_name, s, want) => {
    const first = bracket(at(whole.rounds, 0).groups.map((g) => ({ ...g, seats: g.seats.map((x) => ({ ...x, next: 0 })) })));
    const waiting = bracketRounds(first);
    const group = at(at(waiting, 0).groups, 0);
    expect(seatView(waiting, 0, group, at(group.seats, s))).toEqual(want);
  });

  it.each([
    ['its winner through', 0, { through: true, out: false, to: '', points: '1' }],
    ['its loser out', 1, { through: false, out: true, to: '', points: '0' }],
  ])('shows a finished two-player match whose next round is still to come with %s', (_name, s, want) => {
    const matches = bracketRounds(bracket([played(1, [seat(1, 'Aster', 1, 0, 1), seat(2, 'Brook', 2, 0, 0)]), played(2, [seat(3, 'Cove', 1, 0, 1), seat(4, 'Dune', 2, 0, 0)])]));
    const group = at(at(matches, 0).groups, 0);
    expect(seatView(matches, 0, group, at(group.seats, s))).toEqual(want);
  });

  it.each([
    ['its best on points the champion', 0, { through: true, to: 'Champion' }],
    ['the other, who also won a game, not', 1, { through: false, to: '' }],
  ])('shows a final of several games with %s', (_name, s, want) => {
    const final = bracketRounds(bracket([played(1, [seat(1, 'Aster', 1, 0, 3), seat(2, 'Brook', 1, 0, 2)])]));
    const group = at(at(final, 0).groups, 0);
    expect(seatView(final, 0, group, at(group.seats, s))).toMatchObject(want);
  });

  describe('a match played as several games, each player winning one', () => {
    const match = (next: number) => [played(1, [seat(1, 'Aster', 1, next, 3), seat(2, 'Brook', 1, 0, 1)]), played(2, [seat(3, 'Cove', 1, next, 3), seat(4, 'Dune', 2, 0, 0)])];
    it.each([
      ['its loser out, once the next round has them', bracket(match(1), [played(1, [seat(1, 'Aster', 1), seat(3, 'Cove', 2)])])],
      ['its loser out, while the next round is to come', bracket(match(0))],
    ])('shows %s', (_name, d) => {
      const rounds = bracketRounds(d);
      const group = at(at(rounds, 0).groups, 0);
      expect(seatView(rounds, 0, group, at(group.seats, 1))).toMatchObject({ through: false, out: true });
      expect(seatView(rounds, 0, group, at(group.seats, 0))).toMatchObject({ through: true, out: false });
    });

    it('gives its loser second place on their road', () => {
      expect(road(bracketRounds(bracket(match(0))), 2).map((s) => s.result)).toEqual(['2nd · 1 pts']);
    });
  });

  it('shows a group still being played without results', () => {
    const live = bracketRounds(inPlay);
    const group = at(at(live, 1).groups, 0);
    expect(seatView(live, 1, group, at(group.seats, 0))).toEqual({ through: false, out: false, to: '', points: '' });
  });
});

describe('groupName', () => {
  it.each([
    ['a numbered group', 'group 20', 'Group 20'],
    ['a group CGE names otherwise', 'Lower QF 3', 'Lower QF 3'],
    ['a group without a name by its number', '', 'Group 7'],
  ])('gives %s', (_name, name, want) => {
    expect(groupName(name, 7)).toBe(want);
  });
});

describe('road', () => {
  it('names the group a player goes to as CGE does', () => {
    const upper = { ...played(1, [seat(1, 'Aster', 1, 2, 1), seat(2, 'Brook', 2, 1, 0)]), name: 'group 1' };
    const next = [{ ...played(1, [seat(2, 'Brook', 1)]), name: 'Lower 23' }, { ...played(2, [seat(1, 'Aster', 1)]), name: 'Upper 4' }];
    const rounds = bracketRounds(bracket([upper, played(2, []), played(3, [])], next));
    const group = at(at(rounds, 0).groups, 0);
    expect(group.seats.map((s) => seatView(rounds, 0, group, s).to)).toEqual(['→ Upper 4', '→ Lower 23']);
    expect(road(rounds, 2).map((s) => s.label)).toEqual(['Group 1', 'Lower 23']);
  });

  it("follows a player's groups to the end, with each result", () => {
    expect(road(bracketRounds(whole), 9).map((s) => [s.round, s.label, s.result])).toEqual([
      ['Stage 1', 'Group 3', '1st · 6 pts'],
      ['Stage 2', 'Group 2', '1st · 6 pts'],
      ['Stage 3', 'The final group', 'Champion · 6 pts'],
    ]);
  });

  it('stops where a player went out, and says when a group is still being played', () => {
    expect(road(bracketRounds(whole), 16).map((s) => s.result)).toEqual(['4th · 0 pts']);
    expect(road(bracketRounds(inPlay), 1).map((s) => s.result)).toEqual(['1st · 6 pts', 'Being played']);
  });
});

describe('entrantNamed', () => {
  const rounds = bracketRounds(whole);
  const seat = at(at(at(rounds, 0).groups, 0).seats, 0);
  it.each([
    ['a player in the bracket, in any case', seat.name.toUpperCase(), seat.entrant],
    ['part of a name', seat.name.slice(0, -1), null],
    ['no name', '', null],
  ])('finds %s', (_name, player, want) => {
    expect(entrantNamed(rounds, player)).toBe(want);
  });
});

describe('defaultRound', () => {
  it.each([
    ['a finished bracket', whole, 2],
    ['a bracket being played', inPlay, 1],
  ])('opens %s on its latest round with players', (_name, d, want) => {
    expect(defaultRound(bracketRounds(d))).toBe(want);
  });
});

// A knockout of eight in matches: Aster beats Brook, then Cove, then Ember in the final.
const match = (number: number, a: [number, string], b: [number, string], next: number): BracketGroup => ({
  name: `match ${number}`,
  number,
  state: 'played',
  seats: [seat(a[0], a[1], 1, next), seat(b[0], b[1], 2)],
});
const knockout = bracketRounds(
  bracket(
    [match(1, [1, 'Aster'], [2, 'Brook'], 1), match(2, [3, 'Cove'], [4, 'Dune'], 1), match(3, [5, 'Ember'], [6, 'Fern'], 2), match(4, [7, 'Gale'], [8, 'Heath'], 2)],
    [match(1, [1, 'Aster'], [3, 'Cove'], 1), match(2, [5, 'Ember'], [7, 'Gale'], 1)],
    [match(1, [1, 'Aster'], [5, 'Ember'], 0)],
  ),
);

describe('roadsKept', () => {
  it.each([
    ["a champion: their road and their opponents'", 'Aster', ['0/1', '0/2', '0/3', '1/1', '1/2', '2/1']],
    ['a name in any case, with the road of the opponent who beat them', 'brook', ['0/1', '1/1', '2/1']],
  ])('keeps %s', (_name, q, want) => {
    expect([...(roadsKept(knockout, q) ?? [])].sort()).toEqual(want);
  });

  it.each([
    ['nothing typed', ''],
    ['part of a name', 'Ast'],
  ])('keeps every group for %s', (_name, q) => {
    expect(roadsKept(knockout, q)).toBeNull();
  });
});

describe('compactTree', () => {
  const layout = (q: string, start: number, joined: boolean[]) => {
    const t = compactTree(knockout, start, 2, roadsKept(knockout, q) ?? new Set(), joined);
    return { rows: t.rows, columns: t.columns.map((c) => c.items.map((x) => [x.group.number, x.start, x.end, x.bar, x.out])) };
  };
  it.each([
    [
      "a champion's road, each match spanning those that fed it",
      'Aster',
      0,
      [true, true, false],
      { rows: 6, columns: [[[1, 0, 2, null, true], [2, 2, 4, null, true], [3, 4, 6, null, true]], [[1, 0, 4, [1, 3], true], [2, 4, 6, [5, 5], true]], [[1, 0, 6, [2, 5], false]]] },
    ],
    [
      'the same rounds without lines, each stacked from the top',
      'Aster',
      0,
      [false, false, false],
      { rows: 6, columns: [[[1, 0, 2, null, false], [2, 2, 4, null, false], [3, 4, 6, null, false]], [[1, 0, 2, null, false], [2, 2, 4, null, false]], [[1, 0, 2, null, false]]] },
    ],
    ['a player out at once', 'Dune', 0, [true, true, false], { rows: 2, columns: [[[2, 0, 2, null, true]], [[1, 0, 2, [1, 1], false]], []] }],
    ['a range from the second round', 'Aster', 1, [true, false], { rows: 4, columns: [[[1, 0, 2, null, true], [2, 2, 4, null, true]], [[1, 0, 4, [1, 3], false]]] }],
  ])('lays out %s', (_name, q, start, joined, want) => {
    expect(layout(q, start, joined)).toEqual(want);
  });
});

describe('bracketPlayers', () => {
  it('lists each player once, by name', () => {
    expect(bracketPlayers(knockout).map((p) => p.name)).toEqual(['Aster', 'Brook', 'Cove', 'Dune', 'Ember', 'Fern', 'Gale', 'Heath']);
  });
});

describe('allView', () => {
  it('shows every round', () => {
    expect(allView(knockout)).toEqual({ first: 0, last: 2, anchor: null });
  });
});

describe('groupsMatching', () => {
  const groups: ViewRound['groups'] = at(whole.rounds, 0).groups;
  it.each([
    ['nothing typed', '', [1, 2, 3, 4]],
    ['part of a name, in any case', 'EST', [3]],
    ['a name in no group', 'zinnia', []],
  ])('keeps the groups for %s', (_name, q, want) => {
    expect(groupsMatching(groups, q).map((g) => g.number)).toEqual(want);
  });
});

describe('bracketHref and bracketParams', () => {
  it.each([
    ['every bracket', undefined, undefined, '/tournaments/brackets/'],
    ["a tournament's latest season", 'australian_open', undefined, '/tournaments/brackets/?t=australian_open'],
    ['a season with a space', 'australian_open', '2020 Play Off', '/tournaments/brackets/?t=australian_open&s=2020+Play+Off'],
  ])('link to %s', (_name, slug, season, want) => {
    expect(bracketHref(slug, season)).toBe(want);
  });

  it("carry the player whose road is open", () => {
    const href = bracketHref('wimbledon', '2025', 'St-Ann & Co');
    expect(bracketParams(new URL(href, 'https://site.test').searchParams)).toEqual({ slug: 'wimbledon', season: '2025', player: 'St-Ann & Co' });
  });

  it('read a tournament and season back from the address', () => {
    expect(bracketParams(new URLSearchParams('t=australian_open&s=2020+Play+Off'))).toEqual({ slug: 'australian_open', season: '2020 Play Off', player: '' });
    expect(bracketParams(new URLSearchParams('t=australian_open'))).toEqual({ slug: 'australian_open', season: null, player: '' });
  });

  it.each([
    ['nothing', '', [null, null]],
    ['a tournament the API would refuse', 't=Australian+Open&s=2025', [null, '2025']],
    ['a season too long for the API', `t=australian_open&s=${'x'.repeat(65)}`, ['australian_open', null]],
  ])('read no tournament, or no season, from %s', (_name, q, want) => {
    const got = bracketParams(new URLSearchParams(q));
    expect([got.slug, got.season]).toEqual(want);
  });
});

describe('openingSeason', () => {
  const seasons = [
    { label: '2024', bracket: true },
    { label: '2025', bracket: true },
    { label: '2026', bracket: false },
  ];
  it.each([
    ['the season asked for', '2024', '2024'],
    ['the latest with a bracket when none is asked for', null, '2025'],
    ['the latest with a bracket for a season without one', '2026', '2025'],
    ['the latest with a bracket for a season it does not have', '1999', '2025'],
  ])('opens %s', (_name, asked, want) => {
    expect(openingSeason(seasons, asked)).toBe(want);
  });

  it('opens nothing for a tournament without a bracket to draw', () => {
    expect(openingSeason([{ label: '2026', bracket: false }], null)).toBeNull();
  });
});

// A blitz knockout of four: its qualifiers by their place in the draw, then the semi-finals, the first decided.
const seeded = (entrant: number, name: string, seed: number, place = 0, next = 0): BracketSeat => ({ entrant, name, seed, place, next });
const blitz: SeasonBracket = {
  run_id: 1,
  slug: 'grand_blitz',
  season: '2026',
  rounds: [
    {
      stage: 'Qualifiers',
      qualifiers: true,
      groups: [
        played(1, [seeded(1, 'Aster', 1, 1, 1)]),
        played(2, [seeded(2, 'Brook', 4, 1, 1)]),
        played(3, [seeded(3, 'Cove', 2, 1, 2)]),
        played(4, [seeded(4, 'Dune', 3, 1, 2)]),
      ],
    },
    {
      stage: 'Round 2',
      qualifiers: false,
      groups: [played(1, [seeded(2, 'Brook', 4, 1), seeded(1, 'Aster', 1, 2)]), { name: 'match 2', number: 2, state: 'prepared', seats: [seeded(3, 'Cove', 2), seeded(4, 'Dune', 3)] }],
    },
  ],
};

describe('a blitz knockout', () => {
  const rounds = bracketRounds(blitz);

  it('opens with its qualifiers, then numbers its rounds from the first match', () => {
    expect(rounds.map((r) => [r.name, r.short, r.state])).toEqual([
      ['Qualifiers', 'Q', 'finished'],
      ['Semi-finals', 'SF', 'in_play'],
      ['Final', 'F', 'to_come'],
    ]);
    const big = bracketRounds({ ...blitz, rounds: [{ stage: 'Qualifiers', qualifiers: true, groups: Array.from({ length: 32 }, (_, i) => played(i + 1, [])) }] });
    expect(big.map((r) => r.short)).toEqual(['Q', 'R1', 'R2', 'QF', 'SF', 'F']);
  });

  it('is a tree from its qualifiers', () => {
    expect(treeReach(rounds)).toBe(0);
  });

  it.each([
    ['a qualifier by their seed', 0, 1, false, 'Seed 4'],
    ['a match', 1, 1, false, 'Match 2'],
    ['a match in the tree', 1, 0, true, 'SF · Match 1'],
    ['the final', 2, 0, true, 'Final'],
  ])('labels %s', (_name, r, g, titled, want) => {
    expect(groupLabel(rounds, r, at(at(rounds, r).groups, g), titled)).toBe(want);
  });

  it("follows a player's road from their seed", () => {
    expect(road(rounds, 1).map((s) => [s.round, s.label, s.result])).toEqual([
      ['Qualifiers', 'Seed 1', 'Seed 1'],
      ['Semi-finals', 'Match 1', '2nd'],
    ]);
  });

  it('shows a qualifier through to their match', () => {
    const group = at(at(rounds, 0).groups, 2);
    expect(seatView(rounds, 0, group, at(group.seats, 0))).toMatchObject({ through: true, out: false, to: '→ SF 2' });
  });
});

describe('a stepladder', () => {
  const alone = (number: number, s: BracketSeat): BracketGroup => ({ name: 'bye', number, state: 'played', seats: [s] });
  const names = ['Aster', 'Brook', 'Cove', 'Dune', 'Ember', 'Fern', 'Gale', 'Heath'];
  const seed = (n: number, place = 0, next = 0) => seeded(n, at(names, n - 1), n, place, next);
  const first = [played(1, [seed(8, 1), seed(5, 2)]), { name: 'match 2', number: 2, state: 'prepared' as const, seats: [seed(6), seed(7)] }, alone(3, seed(1, 1)), alone(4, seed(2, 1)), alone(5, seed(3, 1)), alone(6, seed(4, 1))];
  const ladder: SeasonBracket = {
    ...blitz,
    stepladder: true,
    rounds: [
      { stage: 'Qualifiers', qualifiers: true, groups: names.map((_, i) => played(i + 1, [seed(i + 1, 1)])) },
      { stage: 'Round 9', qualifiers: false, groups: first },
    ],
  };
  const rounds = bracketRounds(ladder);

  it('has two rounds before its semi-finals, then the final', () => {
    expect(rounds.map((r) => [r.name, r.short, r.state, r.groups.length])).toEqual([
      ['Qualifiers', 'Q', 'finished', 8],
      ['Round 1', 'R1', 'in_play', 6],
      ['Round 2', 'R2', 'to_come', 2],
      ['Semi-finals', 'SF', 'to_come', 2],
      ['Final', 'F', 'to_come', 1],
    ]);
  });

  it('opens on its rounds, with lines only from the semi-finals, where nobody sits out', () => {
    expect(defaultView(rounds)).toEqual({ first: 1, last: 4, anchor: null });
    const second = [played(1, [seed(3, 1, 2), seed(8, 2)]), played(2, [seed(4, 1, 1), seed(6, 2)]), alone(3, seed(1, 1, 1)), alone(4, seed(2, 1, 2))];
    const semis = [1, 2].map((n) => ({ name: `match ${n}`, number: n, state: 'prepared' as const, seats: [seed(n), seed(5 - n)] }));
    const later = bracketRounds({ ...ladder, rounds: [...ladder.rounds, { stage: 'Round 10', qualifiers: false, groups: second }, { stage: 'Round 11', qualifiers: false, groups: semis }] });
    expect(treeReach(later)).toBe(3);
  });

  it('shows a seed sitting a round out as through, never out', () => {
    const bye = at(first, 2);
    expect(seatView(rounds, 1, bye, at(bye.seats, 0))).toMatchObject({ through: true, out: false });
    expect(groupLabel(rounds, 1, bye, true)).toBe('R1 · Bye');
    expect(road(rounds, 1).map((s) => [s.round, s.label, s.result])).toEqual([
      ['Qualifiers', 'Seed 1', 'Seed 1'],
      ['Round 1', 'Bye', 'Qualified'],
    ]);
  });
});

describe('a third-place match', () => {
  const third = (state: BracketGroup['state']): BracketGroup => ({ name: 'third-place match', number: 1, state, seats: [seat(2, 'Bob', state === 'played' ? 1 : 0), seat(4, 'Dee', state === 'played' ? 2 : 0)] });

  it.each([
    ['its winner, third', 'played' as const, 0, { through: true, out: false, to: '3rd place' }],
    ['its loser, out', 'played' as const, 1, { through: false, out: true, to: '' }],
    ['a player before it is played', 'prepared' as const, 0, { through: false, out: false, to: '' }],
  ])('shows %s', (_name, state, i, want) => {
    const group = third(state);
    expect(thirdPlaceSeat(group, at(group.seats, i))).toMatchObject(want);
  });

  it.each([
    ['ends with its result', 'played' as const, 4, 'Fourth place'],
    ['ends with it still to play', 'prepared' as const, 2, 'To play'],
  ])("a player's road %s", (_name, state, entrant, want) => {
    const steps = road(bracketRounds(blitz), entrant, third(state));
    expect(steps.map((s) => [s.label, s.result]).at(-1)).toEqual(['Third-place match', want]);
  });

  it.each([
    ['a tree from the semi-finals to the final', { start: 1, end: 2, joined: [true, false] }, null, true],
    ['a tree of every round', { start: 0, end: 2, joined: [false, true, false] }, null, true],
    ['a tree that stops before the final', { start: 0, end: 1, joined: [false, false] }, null, false],
    ['a tree whose semi-finals are not joined to the final', { start: 1, end: 2, joined: [false, false] }, null, false],
    ['a tree squashed by a search', { start: 1, end: 2, joined: [true, false] }, new Set(['1/1']), false],
    ['no tree', null, null, false],
  ])('is drawn under the final in %s', (_name, tree, kept, want) => {
    expect(thirdInTree(bracketRounds(blitz), tree, kept)).toBe(want);
  });

  it("leaves it out of a road it is not on", () => {
    expect(road(bracketRounds(blitz), 1, third('played')).map((s) => s.label)).not.toContain('Third-place match');
  });
});

describe('labels elsewhere', () => {
  const rounds = bracketRounds(whole);
  it.each([
    ['a group', 0, 2, false, 'Group 3'],
    ['a group in the tree', 1, 1, true, 'S2 · Group 2'],
  ])('labels %s of a bracket of groups', (_name, r, g, titled, want) => {
    expect(groupLabel(rounds, r, at(at(rounds, r).groups, g), titled)).toBe(want);
  });

  it.each([
    ['a seeded seat', seeded(1, 'Aster', 3), '(3)'],
    ['an unseeded seat', seat(1, 'Aster'), ''],
  ])('writes the seed of %s', (_name, s, want) => {
    expect(seedLabel(s)).toBe(want);
  });
});

describe('bracketCard', () => {
  const row = (edition: string, knockout: boolean): BlitzEditionRow => ({
    tournament: 'grand_blitz',
    name: 'Grand Blitz',
    edition,
    format: { swiss_rounds: 8, knockout_size: 8, third_place: false, stepladder: false },
    entrants: 20,
    round: 3,
    champion: null,
    knockout,
    bracket: true,
  });
  it.each([
    ['a tournament that is not blitz', 'wimbledon', [row('2026', false)], '/tournaments/brackets/?t=wimbledon', 'View the bracket'],
    ['a blitz edition whose knockout is drawn', 'grand_blitz', [row('2026', true)], '/tournaments/brackets/?t=grand_blitz', 'View the bracket'],
    ['a blitz edition in its Swiss rounds', 'grand_blitz', [row('2026', false), row('2025', true)], '/blitz/?t=grand_blitz&e=2026', 'Swiss rounds: see the standings'],
  ])('links %s', (_name, slug, editions, href, cta) => {
    expect(bracketCard(slug, editions)).toEqual({ href, cta });
  });
});

describe('fitZoom and stepZoom', () => {
  it.each([
    ['a tree that fits', 1300, 1160, 1],
    ['a tree twice the width', 580, 1160, 0.5],
    ['a tree too wide to shrink further', 200, 1160, 0.4],
    ['a box not measured yet', 0, 1160, 1],
  ])('fits %s', (_name, box, tree, want) => {
    expect(fitZoom(box, tree, 0.4)).toBeCloseTo(want);
  });

  it.each([
    ['in from fit', 0.62, 1, 0.7],
    ['out from fit', 0.62, -1, 0.6],
    ['in at the largest', 1.5, 1, 1.5],
    ['out at the smallest', 0.4, -1, 0.4],
  ])('zooms %s', (_name, z, dir, want) => {
    expect(stepZoom(z, dir as 1 | -1, 0.4)).toBe(want);
  });
});

describe('pinchZoom', () => {
  it.each([
    ['fingers spread to twice as far apart', 0.6, 100, 200, 1.2],
    ['spread past the largest size', 1, 100, 400, 1.5],
    ['drawn past the smallest size', 0.5, 400, 100, 0.4],
    ['a pinch that starts with the fingers together', 0.8, 0, 100, 0.8],
  ])('sizes the tree for %s', (_name, from, start, now, want) => {
    expect(pinchZoom(from, start, now, 0.4)).toBeCloseTo(want);
  });
});

describe('anchoredScroll', () => {
  it.each([
    ['doubling, the point 100 px into the tree', 0, 100, 1, 2, 100],
    ['halving, the point 300 px into the tree', 400, 300, 1, 0.5, 250],
    ['not changing size', 120, 300, 0.8, 0.8, 120],
  ])('keeps a point still when %s', (_name, scroll, offset, from, to, want) => {
    expect(anchoredScroll(scroll, offset, from, to)).toBeCloseTo(want);
  });
});
