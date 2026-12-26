import { describe, expect, it } from 'vitest';
import type { components } from '@ttac/shared/api';
import { asksToSignIn, blitzGames, knockoutRule, editionViews, openingView, placeLabel, placingNote, standingsTitle, notPlaying, pairingNotes, ratingText, resultsUpdated, roundOptions, splitRounds } from './blitz';
import { methodText, roundLine } from '@ttac/shared/blitz';

describe('splitRounds', () => {
  it('puts every round newest first, Swiss and knockout alike, and picks out the knockout rounds in bracket order', () => {
    const rounds = [
      { number: 1, kind: 'swiss' },
      { number: 4, kind: 'knockout' },
      { number: 3, kind: 'knockout' },
      { number: 2, kind: 'swiss' },
    ] as const;
    const { newest, knockout } = splitRounds(rounds);
    expect(newest.map((r) => r.number)).toEqual([4, 3, 2, 1]);
    expect(knockout.map((r) => r.number)).toEqual([3, 4]);
  });
});

describe('ratingText', () => {
  it.each([
    [1712.4, '1712'],
    [1699.5, '1700'],
    [null, '–'],
  ])('shows %s as %s', (rating, want) => {
    expect(ratingText(rating)).toBe(want);
  });
});

describe('editionViews', () => {
  it.each([
    ['nothing published: the players only', [], ['players']],
    ['a Swiss round published: the standings first, then the pairings and the players', [{ kind: 'swiss' }], ['standings', 'pairings', 'players']],
    ['the knockout begun: the placings first, then the same three', [{ kind: 'swiss' }, { kind: 'knockout' }], ['placings', 'pairings', 'standings', 'players']],
  ] as const)('offers %s', (_name, rounds, want) => {
    expect(editionViews(rounds)).toEqual(want);
  });
});

describe('openingView', () => {
  it.each([
    ['nothing published: the players', [], null, 'players'],
    ['the Swiss rounds under way: the standings', [{ kind: 'swiss' }], null, 'standings'],
    ['the knockout under way: the pairings, on its current round', [{ kind: 'swiss' }, { kind: 'knockout' }], null, 'pairings'],
    ['the edition finished: the placings', [{ kind: 'swiss' }, { kind: 'knockout' }], 'Ann', 'placings'],
  ] as const)('opens on %s', (_name, rounds, champion, want) => {
    expect(openingView(rounds, champion)).toBe(want);
  });
});

describe('standingsTitle', () => {
  const top4 = { swiss_rounds: 6, knockout_size: 4, third_place: false };
  it.each([
    ['a Swiss-only edition', { ...top4, knockout_size: 0 }, false, { label: 'Standings', caption: 'The standings after the results recorded so far' }],
    ['the Swiss rounds before a knockout', top4, false, { label: 'Swiss standings', caption: 'The Swiss standings after the results recorded so far: the top 4 go through to the knockout' }],
    ['the Swiss rounds once the knockout has begun', top4, true, { label: 'Swiss standings', caption: 'Final Swiss standings, after 6 rounds' }],
  ] as const)('names %s', (_name, format, begun, want) => {
    expect(standingsTitle(format, begun)).toEqual(want);
  });
});

describe('placingNote', () => {
  it.each([
    ['still playing for a place', true, false, 'still playing'],
    ['dropped out', false, true, 'dropped'],
    ['placed', false, false, ''],
  ] as const)('notes a player %s', (_name, playing, dropped, want) => {
    expect(placingNote({ playing }, dropped)).toBe(want);
  });
});

describe('placeLabel', () => {
  it.each([
    ['one place', 1, 1, '1'],
    ['a shared range', 3, 4, '3–4'],
  ] as const)('writes %s', (_name, from, to, want) => {
    expect(placeLabel(from, to)).toBe(want);
  });
});

type Round = components['schemas']['BlitzRound'];
type Match = components['schemas']['BlitzPublicMatch'];

const format = { swiss_rounds: 8, knockout_size: 8, third_place: false };
type Played = Match['games'][number]['game'];
/** match is a one-game match; a game given becomes its game 1, its result the match's. */
const match = (a: string, b: string | null, { game, ...extra }: Partial<Match> & { game?: Played } = {}): Match => ({
  a, a_rating: null, a_seed: null, b, b_rating: null, b_seed: null, slot: null, third_place: false, result: null, ruled: false, best_of: 1, live: null,
  games: game === undefined ? [] : [{ number: 1, result: extra.result === 'b' ? 'b' : 'a', game }],
  ...extra,
});
const played = (code: string, finishedAt: string) => ({ share_code: code, a_culture: 250, a_outcome: 'finished' as const, a_turn: 1, b_culture: 0, b_outcome: 'timed_out' as const, b_turn: 2, finished_at: finishedAt });
const round = (number: number, matches: Match[], skipped: string[] = []): Round => ({ number, kind: 'swiss', method: 'timezone', pairing_order: 'rating', published_at: '2026-10-12T12:00:00Z', matches, skipped, best_of: 1 });
const rounds = [
  round(2, [
    match('Ann', 'Cy', { a_rating: 1712.4, result: 'a', game: played('ABCD1234', '2026-10-14T23:30:00Z') }),
    match('Dee', 'Eve', { result: 'b', ruled: true }),
    match('Fay', 'Gus'),
    match('Hal', null),
  ]),
  round(1, [match('Ann', 'Dee', { result: 'a', game: played('EFGH5678', '2026-10-07T20:00:00Z') })]),
];
const all = { round: null, player: '', coded: false, page: 1 };

describe('blitzGames sorted', () => {
  it.each([
    ['in the order given, unsorted', null, ['2-1', '2-2', '2-3', '2-4', '1-1']],
    ['by date, the latest first, unplayed last', { col: 'date', desc: true }, ['2-1', '1-1', '2-2', '2-3', '2-4']],
    ['by round, then game', { col: 'context', desc: false }, ['1-1', '2-1', '2-2', '2-3', '2-4']],
    ['by game number, then round', { col: 'game', desc: false }, ['1-1', '2-1', '2-2', '2-3', '2-4']],
    ['by players: round, then date, unplayed last', { col: 'players', desc: false }, ['1-1', '2-1', '2-2', '2-3', '2-4']],
    ['by replay code, none last', { col: 'code', desc: false }, ['2-1', '1-1', '2-2', '2-3', '2-4']],
  ] as const)('lists the games %s', (_name, sort, want) => {
    expect(blitzGames(rounds, format, all, 'UTC', null, sort).rows.map((r) => r.key)).toEqual(want);
  });
  it('breaks a tie on round and date by the highest score', () => {
    const at = '2026-10-14T23:30:00Z';
    const low = { ...played('', at), a_culture: 90, b_culture: 80 };
    const high = { ...played('', at), a_culture: 120, b_culture: 300 };
    const level = [round(1, [match('Ann', 'Cy', { result: 'a', game: low }), match('Bo', 'Di', { result: 'b', game: high })])];
    expect(blitzGames(level, format, all, 'UTC', null, { col: 'players', desc: false }).rows.map((r) => r.key)).toEqual(['1-2', '1-1']);
  });
});

describe('blitzGames of a game on CGE', () => {
  const live = (number: number, state: 'starting' | 'playing', age: string | null) => ({ number, state, age });
  it.each([
    ['starting', live(1, 'starting', null), ['Starting', null]],
    ['being played, its Age not yet known', live(1, 'playing', null), ['In progress', null]],
    ['being played', live(1, 'playing', 'II'), ['In progress · Age II', null]],
  ] as const)('tags the match %s, with no code until it is finished', (_name, game, want) => {
    const row = blitzGames([round(1, [match('Ann', 'Cy', { live: game })])], format, all, 'UTC').rows[0];
    expect([row.tag, row.code]).toEqual(want);
  });
  it("gives a best of 3's next game a row once it is on CGE", () => {
    const games = [{ number: 1, result: 'a' as const, game: played('BO3-1', '2026-10-11T20:00:00Z') }];
    const rounds = [{ ...round(4, [match('Ann', 'Cy', { best_of: 3, games, live: live(2, 'playing', 'I') })]), kind: 'knockout' as const, best_of: 3 }];
    expect(blitzGames(rounds, format, all, 'UTC').rows.map((r) => [r.where, r.tag, r.code])).toEqual([
      ['Game 1', 'Best of 3: Ann leads 1–0', 'BO3-1'],
      ['Game 2', 'In progress · Age I', null],
    ]);
  });
});

describe('blitzGames of a best of 3', () => {
  const g = (number: number, result: 'a' | 'b' | 'draw') => ({ number, result, game: played(`BO3-${number}`, `2026-10-1${number}T20:00:00Z`) });
  const bestOf = (games: ReturnType<typeof g>[], result: 'a' | 'b' | null) => [
    { ...round(4, [match('Ann', 'Cy', { a_seed: 1, b_seed: 8, best_of: 3, result, games })]), kind: 'knockout' as const, best_of: 3 },
  ];
  it('gives each game a row, numbered within the match and tagged with the match score after it', () => {
    const rows = blitzGames(bestOf([g(1, 'a'), g(2, 'b'), g(3, 'a')], 'a'), format, all, 'UTC').rows;
    expect(rows.map((r) => [r.key, r.where, r.tag, r.code])).toEqual([
      ['4-1-1', 'Game 1', 'Best of 3: Ann leads 1–0', 'BO3-1'],
      ['4-1-2', 'Game 2', 'Best of 3: level 1–1', 'BO3-2'],
      ['4-1-3', 'Game 3', 'Best of 3: Ann wins 2–1', 'BO3-3'],
    ]);
  });
  it.each([
    ['in two games', [g(1, 'b'), g(2, 'b')], 'b', false, 'Best of 3: Cy wins 2–0'],
    ['level after three, by the higher seed', [g(1, 'draw'), g(2, 'a'), g(3, 'b')], 'a', false, 'Best of 3: level 1½–1½, Ann through as the higher seed'],
    ['by ruling', [g(1, 'a')], 'b', true, 'Best of 3: Ann leads 1–0, Cy won by ruling'],
  ] as const)("tags a decided best of 3's last game with how it was won, %s", (_name, games, result, ruled, want) => {
    const decided = [{ ...bestOf([...games], result)[0], matches: [{ ...bestOf([...games], result)[0].matches[0], ruled }] }];
    expect(blitzGames(decided, format, all, 'UTC').rows.at(-1)?.tag).toBe(want);
  });
  it('tags an undecided best of 3 with the score so far', () => {
    expect(blitzGames(bestOf([g(1, 'draw')], null), format, all, 'UTC').rows.map((r) => r.tag)).toEqual(['Best of 3: level ½–½']);
  });
  it('names who reported each game', () => {
    const reports = [{ round: 4, game: 2, a: 'Ann', reported_by: 'Cy', confirmed: true }];
    expect(blitzGames(bestOf([g(1, 'a'), g(2, 'b')], null), format, all, 'UTC', null, null, reports).rows.map((r) => r.tag)).toEqual([
      'Best of 3: Ann leads 1–0',
      'Best of 3: level 1–1 · Reported by Cy, confirmed',
    ]);
  });
  it('sorts knockout games by their number in the match, then by round', () => {
    const semi = (a: string, b: string, slot: number) => match(a, b, { slot, result: 'a', game: played(`SF-${slot}`, '2026-10-09T20:00:00Z') });
    const semis = { ...round(3, [semi('Ann', 'Di', 0), semi('Bo', 'Cy', 1)]), kind: 'knockout' as const };
    const final = bestOf([g(1, 'a'), g(2, 'a')], 'a');
    expect(blitzGames([semis, ...final], format, all, 'UTC', null, { col: 'game', desc: false }).rows.map((r) => r.key)).toEqual(['3-1', '3-2', '4-1-1', '4-1-2']);
  });
  it('lists one row for a best of 3 not yet played', () => {
    expect(blitzGames(bestOf([], null), format, all, 'UTC').rows.map((r) => [r.key, r.tag])).toEqual([['4-1', 'To be played']]);
  });
});

describe('blitzGames', () => {
  it('turns a played match into a row: its date in the zone, round, its one game as game 1, rated players linked with their ratings and turns, the scores, how it ended and the code', () => {
    expect(blitzGames(rounds, format, all, 'Australia/Sydney').rows[0]).toEqual({
      key: '2-1',
      date: '2026-10-15',
      context: 'Round 2',
      where: 'Game 1',
      tag: 'Finished',
      unplayed: false,
      seats: [
        { label: 'Ann', link: 'Ann', detail: '(1712) P1', score: 250, note: '' },
        { label: 'Cy', link: null, detail: 'P2', score: 0, note: 'timed out' },
      ],
      code: 'ABCD1234',
    });
  });
  it.each([
    ['the first side first', 1, 2, ['P1', 'P2']],
    ['the second side first', 2, 1, ['P2', 'P1']],
    ['a game recorded without them', null, null, ['P?', 'P?']],
  ] as const)("marks each player's turn, %s, in the match's order", (_name, aTurn, bTurn, want) => {
    const game = { ...played('TURN-1', '2026-10-14T23:30:00Z'), a_turn: aTurn, b_turn: bTurn };
    const marked = [round(1, [match('Ann', 'Cy', { result: 'a', game })])];
    expect(blitzGames(marked, format, all, 'UTC').rows[0].seats.map((s) => s.detail)).toEqual(want);
  });
  it('marks no turns on a match with no game', () => {
    expect(blitzGames(rounds, format, all, 'UTC').rows[2].seats.map((s) => s.detail)).toEqual(['', '']);
  });
  it.each([
    ['a played game, as finished', 0, ['2026-10-14', 'Finished', false, 'ABCD1234']],
    ['a forfeit, not played', 1, ['', 'Eve won by forfeit', true, null]],
    ['a match to be played', 2, ['', 'To be played', false, null]],
    ['a bye, not played', 3, ['', 'Bye', true, null]],
  ] as const)('tags %s', (_name, i, want) => {
    const row = blitzGames(rounds, format, all, 'UTC').rows[i];
    expect([row.date, row.tag, row.unplayed, row.code]).toEqual(want);
  });
  it.each([
    ['reported by a player', [{ round: 1, game: 1, a: 'Ann', reported_by: 'Ann', confirmed: false }], 'Finished · Reported by Ann'],
    ['reported and confirmed', [{ round: 1, game: 1, a: 'Ann', reported_by: 'Cy', confirmed: true }], 'Finished · Reported by Cy, confirmed'],
    ['entered by an organiser', [], 'Finished'],
    ['reported in another round', [{ round: 2, game: 1, a: 'Ann', reported_by: 'Ann', confirmed: false }], 'Finished'],
    ['another match reported', [{ round: 1, game: 1, a: 'Dee', reported_by: 'Dee', confirmed: false }], 'Finished'],
  ] as const)('tags a game %s', (_name, reports, want) => {
    const reported = [round(1, [match('Ann', 'Cy', { result: 'a', game: played('REP-1', '2026-10-14T23:30:00Z') })])];
    expect(blitzGames(reported, format, all, 'UTC', null, null, reports).rows[0].tag).toBe(want);
  });
  it.each([
    ['every round, in the order given', all, ['2-1', '2-2', '2-3', '2-4', '1-1'], 4, 2],
    ['one round', { ...all, round: 1 }, ['1-1'], 1, 1],
    ['one player', { ...all, player: 'Dee' }, ['2-2', '1-1'], 2, 1],
    ['games with a code', { ...all, coded: true }, ['2-1', '1-1'], 2, 2],
  ] as const)('narrows to %s, counting the games (byes aside) and those with a code', (_name, filter, keys, games, coded) => {
    const got = blitzGames(rounds, format, filter, 'UTC');
    expect([got.rows.map((r) => r.key), got.games, got.coded]).toEqual([keys, games, coded]);
  });
  it('shows a game recorded without a code with none, and leaves it out of those with a code', () => {
    const uncoded = [round(1, [match('Ann', 'Dee', { result: 'a', game: played('', '2026-10-07T20:00:00Z') })])];
    const got = blitzGames(uncoded, format, all, 'UTC');
    expect([got.rows[0].code, got.coded, blitzGames(uncoded, format, { ...all, coded: true }, 'UTC').rows.length]).toEqual([null, 0, 0]);
  });
  it('pages the rows', () => {
    const many = [round(1, Array.from({ length: 60 }, (_, i) => match(`P${i}`, `Q${i}`)))];
    const got = blitzGames(many, format, { ...all, page: 2 }, 'UTC');
    expect([got.rows.length, got.page, got.pages]).toEqual([10, 2, 2]);
  });
  it('names the third-place match by its stage, beside the final', () => {
    const top4 = { swiss_rounds: 8, knockout_size: 4, third_place: true };
    const final = { number: 10, kind: 'knockout' as const, method: null, pairing_order: null, published_at: '2026-12-01T12:00:00Z', matches: [match('Ann', 'Cy', { slot: 0 }), match('Bob', 'Dee', { slot: 1, third_place: true })], skipped: [], best_of: 1 };
    expect(blitzGames([final], top4, all, 'UTC').rows.map((r) => r.context)).toEqual(['Round 10 · Final', 'Round 10 · Third-place match']);
  });
  it('names a knockout match by its place in the bracket, its one game as game 1', () => {
    const top4 = { swiss_rounds: 8, knockout_size: 4, third_place: false };
    const semis = { number: 9, kind: 'knockout' as const, method: null, pairing_order: null, published_at: '2026-12-01T12:00:00Z', matches: [match('Bob', 'Cy', { slot: 1 }), match('Ann', 'Dee', { slot: 0 })], skipped: [], best_of: 1 };
    expect(blitzGames([semis], top4, all, 'UTC').rows.map((r) => [r.context, r.where])).toEqual([
      ['Round 9 · Semi-final 2', 'Game 1'],
      ['Round 9 · Semi-final 1', 'Game 1'],
    ]);
  });
  it('names knockout players with their seeds', () => {
    const final = { number: 9, kind: 'knockout' as const, method: null, pairing_order: null, published_at: '2026-12-01T12:00:00Z', matches: [match('Ann', 'Cy', { a_seed: 1, b_seed: 2 })], skipped: [], best_of: 1 };
    expect(blitzGames([final], { swiss_rounds: 8, knockout_size: 2, third_place: false }, all, 'UTC').rows[0].seats.map((s) => s.label)).toEqual(['(1) Ann', '(2) Cy']);
  });
});

describe('asksToSignIn', () => {
  const mine = { match: null, reports: [] };
  it.each([
    ['a visitor, while it runs', null, null, true],
    ['a visitor, once it has a champion', null, 'Ann', false],
    ['a signed-in player', mine, null, false],
    ['before the page knows who is looking', undefined, null, false],
  ] as const)('%s', (_name, seen, champion, want) => {
    expect(asksToSignIn(seen, champion)).toBe(want);
  });
});

describe('notPlaying', () => {
  const sat = [round(3, [], ['Ivy']), round(2, [], []), round(1, [], ['Jo', 'Kim'])];
  it.each([
    ['one round', 1, [{ round: 'Round 1', names: ['Jo', 'Kim'] }]],
    ['a round nobody sat out', 2, []],
    ['every round, in the order given, those nobody sat out left out', null, [{ round: 'Round 3', names: ['Ivy'] }, { round: 'Round 1', names: ['Jo', 'Kim'] }]],
  ])('lists %s', (_name, filter, want) => {
    expect(notPlaying(sat, filter, format)).toEqual(want);
  });
});

describe('roundOptions', () => {
  it('names each round, in the order given', () => {
    expect(roundOptions(rounds, format)).toEqual([
      { value: 2, label: 'Round 2' },
      { value: 1, label: 'Round 1' },
    ]);
  });
});

describe('resultsUpdated', () => {
  it.each([
    ['a result recorded', '2026-10-14T19:30:00Z', 'Results last updated 14 Oct 2026, 21:30 (Europe/Berlin).'],
    ['no result yet', null, ''],
  ])('%s', (_name, at, want) => {
    expect(resultsUpdated(at, 'Europe/Berlin')).toBe(want);
  });
});

describe("blitzGames' row of the signed-in player's game", () => {
  it.each([
    ['their game in the latest round', { round: 2, sideA: 'Fay', label: 'Your game: report it' }, ['', '', 'Your game: report it', '']],
    ['no game of theirs', null, ['', '', '', '']],
  ] as const)('%s', (_name, you, want) => {
    expect(blitzGames(rounds, format, { ...all, round: 2 }, 'UTC', you).rows.map((r) => r.you ?? '')).toEqual(want);
  });
});

describe('pairingNotes', () => {
  const ed = (first: 'dutch' | 'random' | 'timezone', later: 'dutch' | 'rating', firstOrder: 'rating' | 'lot' | 'random' = 'rating', laterOrder: 'rating' | 'lot' | 'random' = 'rating', bye = 1, swiss = 8, fixedBy: 'rating' | 'lot' | null = null) => ({
    pairing: { first, later, first_order: firstOrder, later_order: laterOrder },
    ranks_fixed_by: fixedBy,
    points: { bye },
    format: { swiss_rounds: swiss, knockout_size: 8, third_place: false },
  });
  it.each([
    ['round 1 in its own words, then the later rounds', ed('dutch', 'dutch', 'lot', 'lot'), [['Round 1', 'dutch', 'first', 'lot'], ['Later rounds', 'dutch', 'later', 'lot']]],
    ['round 1 and the later rounds', ed('random', 'rating', 'random', 'rating'), [['Round 1', 'random', 'first', 'random'], ['Later rounds', 'rating', 'later', 'rating']]],
    ['round 1 alone when it is the only Swiss round', ed('timezone', 'dutch', 'rating', 'rating', 1, 1), [['Round 1', 'timezone', 'first', 'rating']]],
  ] as const)('names the methods: %s', (_, edition, want) => {
    expect(pairingNotes(edition).methods).toEqual(want.map(([when, m, round, o]) => ({ when, label: roundLine(m, o), about: methodText(m, round, o) })));
  });
  it.each([
    ['a whole point', 1, 'worth 1 point'],
    ['half a point', 0.5, 'worth ½ point'],
    ['points', 3, 'worth 3 points'],
  ])('says what the bye is worth: %s', (_, bye, want) => {
    expect(pairingNotes(ed('dutch', 'dutch', 'rating', 'rating', bye)).rules.join(' ')).toContain(want);
  });
  it.each([
    ['to come, by the first fixed order', ed('timezone', 'dutch', 'random', 'lot'), 'are fixed for everyone when round 1 is paired, by lot'],
    ['to come, by lot when both are random', ed('random', 'random' as never, 'random', 'random'), 'are fixed for everyone when round 1 is paired, by lot'],
    ['fixed already', ed('dutch', 'dutch', 'rating', 'rating', 1, 8, 'rating'), 'were fixed for everyone when round 1 was paired, by rating'],
  ])('says how the starting ranks are given: %s', (_, edition, want) => {
    expect(pairingNotes(edition).rules.find((r) => r.startsWith('Starting ranks'))).toContain(want);
  });
});

describe('knockoutRule', () => {
  it.each([
    ['one-game rounds', [1, 1], 'A drawn game sends the higher seed through.'],
    ['a round offering best of 3', [1, 3], 'A match is one game, or best of 3 where a round offers it and both players agree before game 1: a win is 1 and a draw ½, the first to 2 goes through. A drawn one-game match, or one level after three games, sends the higher seed through.'],
  ])('%s', (_name, bestOf, want) => {
    expect(knockoutRule(bestOf.map((best_of) => ({ best_of })))).toBe(want);
  });
});
