import { describe, expect, it } from 'vitest';
import { gameFormOf, gameName, gameView, matchView, pairName, byeTakers, canDeleteRound, hiddenNote, nextPairing, flaggedColumns, matchColumns, canResetEdition, entrantActions, entrantState, resetsOf, partnersFor, leftUnpaired, pairCounts, reconcilePending, replaceableSide, canPair, decidedOnly, nextRound, openRound, pairAction, flaggedGames, gameChoices, reportNote, rulingChoices, rulingLabel, newestFirst, samePairs, shownAfter, undecided, unpaired, unsavedMatch, zoneGapLabel, type AdminBlitzRound } from './blitz-rounds';
import { sortRows } from '@ttac/shared/sort';

const round = (id: number, number: number, published: boolean, matches: AdminBlitzRound['matches']): AdminBlitzRound => ({
  id,
  number,
  kind: 'swiss',
  method: 'timezone',
  pairing_order: 'rating',
  published_at: published ? '2026-10-12T12:00:00Z' : null,
  deadline: null,
  matches,
  reserve: null,
  best_of: 1,
});
const knockout = (id: number, number: number, published: boolean, matches: AdminBlitzRound['matches']): AdminBlitzRound => ({ ...round(id, number, published, matches), kind: 'knockout' });
const match = (id: number, a: number, b: number | null, result: 'a' | 'b' | 'draw' | 'double_loss' | null = null): AdminBlitzRound['matches'][number] => ({
  id,
  a,
  b,
  slot: null,
  a_seed: null,
  b_seed: null,
  third_place: false,
  zone_gap_minutes: 0,
  rating_gap: null,
  repeat: false,
  result,
  ruling: result === null ? '' : 'ruled',
  decided_at: result === null ? null : '2026-10-15T09:00:00Z',
  best_of: 1,
  proposed_by: null,
  games: [],
});
const entrant = (id: number, status: 'active' | 'dropped' = 'active', skips: number[] = []) => ({
  id,
  member: 1000 + id,
  name: `p${id}`,
  player: '',
  discord_name: '',
  email: '',
  country: null,
  zone: 'UTC',
  utc_offset: '+00:00',
  rating: null,
  starting_rank: null,
  status,
  skips,
});

describe('canPair', () => {
  it.each([
    ['two active and no draft', [entrant(1), entrant(2)], [round(1, 1, true, [])], true],
    ['a draft open', [entrant(1), entrant(2)], [round(1, 1, false, [])], false],
    ['one active', [entrant(1), entrant(2, 'dropped')], [], false],
    ['nobody', [], [], false],
    ['every match decided or a bye', [entrant(1), entrant(2), entrant(3)], [round(1, 1, true, [match(1, 1, 2, 'a'), match(2, 3, null)])], true],
    ['a match without a result', [entrant(1), entrant(2)], [round(1, 1, true, [match(1, 1, 2)])], false],
  ])('says %s', (_name, entrants, rounds, want) => {
    expect(canPair(entrants, rounds)).toBe(want);
  });
});

describe('unsavedMatch and samePairs', () => {
  it('makes a match with no id, no gaps and no result', () => {
    expect(unsavedMatch(1, 2)).toEqual({ id: 0, a: 1, b: 2, slot: null, a_seed: null, b_seed: null, third_place: false, zone_gap_minutes: 0, rating_gap: null, repeat: false, result: null, ruling: '', decided_at: null, best_of: 1, proposed_by: null, games: [] });
    expect(unsavedMatch(3, null).b).toBe(null);
  });
  it.each([
    ['the same pairs in the same order', [match(1, 1, 2), match(2, 3, null)], [unsavedMatch(1, 2), unsavedMatch(3, null)], true],
    ['the same pairs in another order', [match(1, 1, 2), match(2, 3, null)], [unsavedMatch(3, null), unsavedMatch(1, 2)], true],
    ['a different pair', [match(1, 1, 2), match(2, 3, 4)], [unsavedMatch(1, 3), unsavedMatch(2, 4)], false],
    ['a pair turned into a bye', [match(1, 1, 2)], [unsavedMatch(1, null)], false],
    ['one match fewer', [match(1, 1, 2), match(2, 3, 4)], [unsavedMatch(1, 2)], false],
    ['the same two players either way round', [match(1, 1, 2)], [unsavedMatch(2, 1)], true],
  ])('sees %s', (_name, saved, pending, want) => {
    expect(samePairs(saved, pending)).toBe(want);
  });
});

describe('shownAfter', () => {
  const saved = [match(1, 1, 2), match(2, 3, 4), match(3, 5, null)];
  it.each([
    ['the saved round again for the same pairs, as Pair proposes them after an unpair', [unsavedMatch(1, 2), unsavedMatch(4, 3), unsavedMatch(5, null)], null],
    ['each pair kept as saved, the new ones unsaved', [unsavedMatch(2, 1), unsavedMatch(3, 5), unsavedMatch(4, null)], [1, 0, 0]],
    ['what is left after an unpair', [match(1, 1, 2), match(3, 5, null)], [1, 3]],
  ])('shows %s', (_name, changed, want) => {
    const got = shownAfter(saved, changed);
    expect(got === null ? null : got.map((m) => m.id)).toEqual(want);
  });
});

describe('hiddenNote', () => {
  it.each([
    ['a draft while the tournament is hidden', false, round(1, 1, false, []), 'US Open is hidden on the site: show it (Tournaments, Shown) to publish this round.'],
    ['a draft once it is shown', true, round(1, 1, false, []), null],
    ['a published round while hidden: it is updated, not published', false, round(1, 1, true, []), null],
    ['no open round', false, null, null],
  ])('says why %s cannot be published', (_name, shown, r, want) => {
    expect(hiddenNote(shown, 'US Open', r)).toBe(want);
  });
});

describe('canDeleteRound', () => {
  it.each([
    ['a draft', round(1, 1, false, [match(1, 1, 2)]), true],
    ['a published round with nothing played', round(1, 1, true, [match(1, 1, 2), match(2, 3, null)]), true],
    ['a published round with a result', round(1, 1, true, [match(1, 1, 2, 'a'), match(2, 3, 4)]), false],
  ])('says whether %s can be deleted', (_name, r, want) => {
    expect(canDeleteRound(r)).toBe(want);
  });
});

describe('undecided', () => {
  it('names the matches still without a result, byes aside, oldest round first', () => {
    const rounds = [round(2, 2, true, [match(3, 1, 3), match(4, 2, null)]), round(1, 1, true, [match(1, 1, 2, 'draw'), match(2, 3, 4)])];
    expect(undecided(rounds, (id) => `p${id}`)).toEqual(['p3 v p4', 'p1 v p3']);
  });
  it('names a knockout match without a winner, a draw or a double loss', () => {
    const rounds = [round(1, 1, true, [match(1, 1, 2, 'a')]), knockout(2, 2, true, [match(2, 1, 3, 'draw'), match(3, 2, 4, 'b'), match(4, 5, 6, 'double_loss')])];
    expect(undecided(rounds, (id) => `p${id}`)).toEqual(['p1 v p3 (no winner yet)', 'p5 v p6 (no winner yet)']);
  });
});

describe('nextPairing', () => {
  const pairing = { first: 'random', later: 'dutch', first_order: 'random', later_order: 'rating' } as const;
  it.each([
    ["round 1's method and order before any round", [], ['random', 'random']],
    ['the later ones once a Swiss round exists', [round(1, 1, true, [])], ['dutch', 'rating']],
  ])('%s', (_, rounds, want) => {
    expect(nextPairing(pairing, rounds)).toEqual(want);
  });
});

describe('nextRound', () => {
  const usOpen = { swiss_rounds: 2, knockout_size: 4 };
  it.each([
    ['round 1 before anything', [], usOpen, null, { number: 1, kind: 'swiss' }],
    ['a Swiss round while some are left', [round(1, 1, true, [])], usOpen, null, { number: 2, kind: 'swiss' }],
    ['the knockout after the last Swiss round', [round(1, 1, true, []), round(2, 2, true, [])], usOpen, null, { number: 3, kind: 'knockout' }],
    ['the knockout again after a knockout round', [round(1, 1, true, []), round(2, 2, true, []), knockout(3, 3, true, [])], usOpen, null, { number: 4, kind: 'knockout' }],
    ['nothing once there is a champion', [round(1, 1, true, []), round(2, 2, true, []), knockout(3, 3, true, []), knockout(4, 4, true, [])], usOpen, 'p1', null],
    ['nothing after the Swiss with no knockout', [round(1, 1, true, []), round(2, 2, true, [])], { swiss_rounds: 2, knockout_size: 0 }, null, null],
  ])('pairs %s', (_name, rounds, format, champion, want) => {
    expect(nextRound(rounds, format, champion)).toEqual(want);
  });
});

describe('rulingChoices', () => {
  it.each([
    ['a Swiss match', 'swiss', ['a', 'b', 'draw', 'double_loss']],
    ['a knockout match, which needs a winner', 'knockout', ['a', 'b']],
  ] as const)('offers %s', (_name, kind, want) => {
    expect(rulingChoices(kind)).toEqual(want);
  });
});

describe('rulingLabel', () => {
  it.each([
    ['a win with no game, a forfeit by the other', 'a', false, 'Cy forfeits: Ann wins'],
    ['the other win with no game', 'b', false, 'Ann forfeits: Cy wins'],
    ['a draw with no game', 'draw', false, 'Draw: neither at fault'],
    ['a double loss with no game', 'double_loss', false, 'Both lose: both at fault'],
    ['a win overruling a game', 'a', true, 'Ann wins'],
    ['a draw overruling a game', 'draw', true, 'A draw'],
    ['a double loss overruling a game', 'double_loss', true, 'Both lose'],
  ] as const)('names %s', (_name, result, played, want) => {
    expect(rulingLabel(result, 'Ann', 'Cy', played)).toBe(want);
  });
});

describe('newestFirst', () => {
  it('orders rounds newest first', () => {
    const rounds = [round(1, 1, true, []), round(2, 2, true, []), round(3, 3, false, [])];
    expect(newestFirst(rounds).map((r) => r.number)).toEqual([3, 2, 1]);
  });
});

describe('openRound', () => {
  const done = round(1, 1, true, [match(1, 1, 2, 'a'), match(2, 3, null)]);
  it.each([
    ['no round', [], null],
    ['a draft after a finished round', [done, round(2, 2, false, [match(3, 1, 3)])], 2],
    ['a published round with a match to play', [done, round(2, 2, true, [match(3, 1, 3, 'a'), match(4, 2, 4)])], 2],
    ['a finished round, byes aside', [done], null],
    ['a knockout round with a drawn match', [done, knockout(2, 2, true, [match(3, 1, 2, 'draw')])], 2],
    ['a finished knockout round', [done, knockout(2, 2, true, [match(3, 1, 2, 'b')])], null],
  ])('finds %s', (_name, rounds, want) => {
    expect(openRound(rounds)?.id ?? null).toBe(want);
  });
});

describe('pairAction', () => {
  const format = { swiss_rounds: 2, knockout_size: 2 };
  const four = [entrant(1), entrant(2), entrant(3), entrant(4)];
  const done = round(1, 1, true, [match(1, 1, 2, 'a'), match(2, 3, 4, 'b')]);
  it.each([
    ['the first round', four, [], null, null, { kind: 'next', round: { number: 1, kind: 'swiss' } }],
    ['the next round once every result is in', four, [done], null, null, { kind: 'next', round: { number: 2, kind: 'swiss' } }],
    ['the knockout after the Swiss rounds', four, [done, round(2, 2, true, [match(3, 1, 3, 'a'), match(4, 2, 4, 'a')])], null, null, { kind: 'next', round: { number: 3, kind: 'knockout' } }],
    ['the next round, not a late entrant, once every result is in', [...four, entrant(5)], [done], null, null, { kind: 'next', round: { number: 2, kind: 'swiss' } }],
    ['the players a draft leaves out', four, [round(1, 1, false, [match(1, 1, 2)])], null, null, { kind: 'fill', round: 1 }],
    ['the players unpaired by hand', four, [round(1, 1, false, [match(1, 1, 2), match(2, 3, 4)])], [unsavedMatch(1, 2)], null, { kind: 'fill', round: 1 }],
    ['a late entrant while a round is played', [...four, entrant(5)], [round(1, 1, true, [match(1, 1, 2, 'a'), match(2, 3, 4)])], null, null, { kind: 'fill', round: 1 }],
    ['nothing while a draft pairs everyone', four, [round(1, 1, false, [match(1, 1, 2), match(2, 3, 4)])], null, null, { kind: 'none' }],
    ['nothing while a knockout round is played', four, [done, round(2, 2, true, []), knockout(3, 3, true, [match(3, 1, 2)])], null, null, { kind: 'none' }],
    ['nothing once there is a champion', four, [done, round(2, 2, true, []), knockout(3, 3, true, [match(3, 1, 2, 'a')])], null, 'p1', { kind: 'none' }],
    ['nothing with one active entrant', [entrant(1), entrant(2, 'dropped')], [], null, null, { kind: 'none' }],
  ])('pairs %s', (_name, entrants, rounds, shown, champion, want) => {
    expect(pairAction({ entrants, rounds, format, champion }, shown)).toEqual(want);
  });
});

describe('unpaired', () => {
  it('lists the active entrants the round leaves out, not those skipping it', () => {
    const entrants = [entrant(1), entrant(2), entrant(3), entrant(4, 'dropped'), entrant(5), entrant(6, 'active', [1]), entrant(7, 'active', [2])];
    expect(unpaired(entrants, round(9, 1, false, [match(1, 1, 2), match(2, 5, null)])).map((e) => e.id)).toEqual([3, 7]);
  });
});

describe('zoneGapLabel', () => {
  it.each([
    [0, 'same hour'],
    [60, '1 h apart'],
    [90, '1 h 30 apart'],
    [360, '6 h apart'],
  ])('shows %d minutes as %s', (minutes, want) => {
    expect(zoneGapLabel(minutes)).toBe(want);
  });
});

describe('decidedOnly', () => {
  it.each([
    ['a fresh draft', [match(1, 1, 2), match(2, 3, 4), match(3, 5, null)], []],
    ['a round with one result', [match(1, 1, 2, 'a'), match(2, 3, 4), match(3, 5, null)], [1]],
    ['a round with every result', [match(1, 1, 2, 'draw'), match(2, 3, 4, 'b')], [1, 2]],
    ['no matches', [], []],
  ])('keeps only the matches with a result in %s', (_name, matches, want) => {
    expect(decidedOnly(matches).map((m) => m.id)).toEqual(want);
  });
});

describe('entrantActions', () => {
  const format = { swiss_rounds: 8, knockout_size: 8 };
  const draft = { rounds: [round(1, 1, true, [match(1, 1, 2, 'a'), match(2, 3, 4), match(3, 5, null)]), round(2, 2, false, [match(4, 6, null)])], format, champion: null };
  const played = { rounds: [round(1, 1, true, [match(1, 1, 2, 'a'), match(2, 3, 4, 'b')])], format, champion: null };
  const swissDone = { rounds: [round(1, 1, true, [match(1, 1, 2, 'a')])], format: { swiss_rounds: 1, knockout_size: 2 }, champion: null };
  it.each([
    ['Drop for one who played, and Skip the draft', entrant(1), draft, { action: 'drop', skip: 2 }],
    ['Reinstate alone for one who dropped', entrant(2, 'dropped'), draft, { action: 'reinstate', skip: null }],
    ['Remove for one paired who has not played', entrant(3), draft, { action: 'remove', skip: 2 }],
    ['Drop for a bye in a published round', entrant(5), draft, { action: 'drop', skip: 2 }],
    ['Remove for a bye in a draft', entrant(6), draft, { action: 'remove', skip: 2 }],
    ['Skip the round after the latest once it is published', entrant(1), played, { action: 'drop', skip: 2 }],
    ['Reinstate alone for one skipping the next round', entrant(1, 'active', [2]), played, { action: 'reinstate', skip: null }],
    ['Drop again once the round skipped is published', entrant(1, 'active', [1]), played, { action: 'drop', skip: 2 }],
    ['Remove, and Skip round 1, before any round', entrant(9), { rounds: [], format, champion: null }, { action: 'remove', skip: 1 }],
    ['no Skip when the knockout is next', entrant(1), swissDone, { action: 'drop', skip: null }],
  ])('%s', (_name, e, ed, want) => {
    expect(entrantActions(e, ed)).toEqual(want);
  });
});

describe('resetsOf', () => {
  it.each([
    ['nothing before any round', [], { round: null, matches: [] }],
    ['the latest round and its decided matches, byes aside', [round(1, 1, true, [match(1, 1, 2, 'a')]), round(2, 2, true, [match(2, 1, 3, 'b'), match(3, 2, 4), match(4, 5, null)])], { round: 2, matches: [2] }],
    ['nothing while the latest round has no result', [round(1, 1, true, [match(1, 1, 2, 'a')]), round(2, 2, false, [match(2, 1, 3)])], { round: null, matches: [] }],
  ])('offers %s', (_name, rounds, want) => {
    expect(resetsOf(rounds)).toEqual(want);
  });
});

describe('canResetEdition', () => {
  it.each([
    ['a round', [round(1, 1, false, [])], [entrant(1)], true],
    ['a dropped entrant', [], [entrant(1, 'dropped')], true],
    ['a skip', [], [entrant(1, 'active', [1])], true],
    ['entrants alone', [], [entrant(1), entrant(2)], false],
  ])('is %s worth a reset', (_name, rounds, entrants, want) => {
    expect(canResetEdition({ rounds, entrants })).toBe(want);
  });
});

describe('entrantState', () => {
  const ko = { ...match(9, 1, 3, 'b'), slot: 0, a_seed: 1, b_seed: 2 };
  const one = round(1, 1, true, [match(1, 1, 2, 'a'), match(2, 3, 4, 'draw'), match(3, 5, null), match(4, 7, 8, 'double_loss')]);
  const two = round(2, 2, true, [match(5, 1, 3), match(6, 2, 4, 'b')]);
  const draftTwo = round(2, 2, false, [match(5, 1, 3)]);
  const nameOf = (id: number) => `p${id}`;
  it.each([
    ['no round yet', entrant(1), [], 'In'],
    ['dropped', entrant(2, 'dropped'), [one], 'Dropped'],
    ['won', entrant(1), [one], 'R1: won v p2'],
    ['lost', entrant(2), [one], 'R1: lost v p1'],
    ['drew', entrant(4), [one], 'R1: drew v p3'],
    ['both lost', entrant(8), [one], 'R1: both lost v p7'],
    ['a bye', entrant(5), [one], 'R1: bye'],
    ['not paired', entrant(6), [one], 'R1: not paired'],
    ['skipped a published round', entrant(6, 'active', [1]), [one], 'R1: skipped'],
    ['paired, in the newest round', entrant(1), [one, two], 'R2: paired v p3'],
    ['a draft, marked', entrant(1), [one, draftTwo], 'R2: paired v p3 (draft)'],
    ['skipping the draft', entrant(2, 'active', [2]), [one, draftTwo], 'R2: skipping (draft)'],
    ['skipping a round not yet paired', entrant(2, 'active', [2]), [one], 'R1: lost v p1 · skips R2'],
    ['skipping round 1 before any round', entrant(1, 'active', [1]), [], 'R1: skipping'],
    ['out of the knockout', entrant(2), [one, knockout(3, 3, true, [ko])], 'R3: not in the knockout'],
    ['in the knockout', entrant(3), [one, knockout(3, 3, true, [ko])], 'R3: won v p1'],
  ])('%s', (_name, e, rounds, want) => {
    expect(entrantState(e, rounds, nameOf)).toBe(want);
  });
});

describe('replaceableSide', () => {
  const people = [entrant(1, 'dropped'), entrant(2), entrant(3), entrant(4, 'dropped')];
  it.each([
    ['side a, who dropped, in a knockout match to play', knockout(1, 2, true, [match(1, 1, 2)]), 1],
    ['side b, who dropped', knockout(1, 2, true, [match(1, 3, 4)]), 4],
    ['nobody when neither dropped', knockout(1, 2, true, [match(1, 2, 3)]), null],
    ['nobody in a Swiss round', round(1, 1, true, [match(1, 1, 2)]), null],
    ['nobody once the match has a result', knockout(1, 2, true, [match(1, 1, 2, 'b')]), null],
  ])('%s', (_name, r, want) => {
    expect(replaceableSide(r.matches[0], r, people)).toBe(want);
  });
});

describe('leftUnpaired', () => {
  const rounds = [round(1, 1, true, [match(1, 1, 2, 'a'), match(2, 3, 4), match(3, 5, null)]), round(2, 2, false, [match(4, 1, 3)])];
  it.each([
    ['the opponents of their matches still to play', 3, [4, 1]],
    ['nobody for a bye', 5, []],
    ['nobody for a match with a result', 2, []],
  ])('names %s', (_name, id, want) => {
    expect(leftUnpaired(id, rounds)).toEqual(want);
  });
});

describe('reconcilePending', () => {
  const saved = round(1, 1, true, [match(1, 1, 2), match(2, 3, 4), match(3, 5, null)]);
  const everyone = [entrant(1), entrant(2), entrant(3), entrant(4), entrant(5)];
  const without2 = everyone.filter((e) => e.id !== 2);
  const unpairedOne = { round: 1, matches: [match(2, 3, 4), match(3, 5, null)] };
  it.each([
    ['nothing for nothing unsaved', null, [saved], everyone, null],
    ['nothing once its round is gone', unpairedOne, [], everyone, null],
    ['the changes as they were while everyone is still entered', unpairedOne, [saved], everyone, [2, 3]],
    ['the changes without the matches of someone removed', { round: 1, matches: [unsavedMatch(2, 1), match(2, 3, 4), match(3, 5, null)] }, [saved], without2, [2, 3]],
  ])('keeps %s', (_name, pending, rounds, entrants, want) => {
    const got = reconcilePending(pending, rounds, entrants);
    expect(got === null ? null : got.matches.map((m) => m.id)).toEqual(want);
  });

  it('shows the saved round when what is left pairs as saved', () => {
    const afterRemoval = round(1, 1, true, [match(2, 3, 4), match(3, 5, null)]);
    expect(reconcilePending({ round: 1, matches: [unsavedMatch(1, 2), match(2, 3, 4), match(3, 5, null)] }, [afterRemoval], without2)).toBe(null);
  });
});

describe('pairCounts', () => {
  const entrants = [entrant(1), entrant(2), entrant(3), entrant(4), entrant(5, 'dropped'), entrant(7), entrant(8, 'active', [1])];
  it.each([
    ['the players in a match or with the bye, the active ones left out, and those skipping', [match(1, 1, 2), match(2, 3, null)], { paired: 3, unpaired: 2, skipping: 1 }],
    ['nobody paired', [], { paired: 0, unpaired: 5, skipping: 1 }],
    ['everyone paired', [match(1, 1, 2), match(2, 3, 4), match(3, 7, null)], { paired: 5, unpaired: 0, skipping: 1 }],
  ])('counts %s', (_name, matches, want) => {
    expect(pairCounts(entrants, { number: 1, matches })).toEqual(want);
  });
});

describe('partnersFor and byeTakers', () => {
  const free = [entrant(1), entrant(2), entrant(3), entrant(4)];
  const rounds = [
    round(1, 1, true, [match(1, 1, 2, 'a'), match(2, 3, null), match(3, 4, 5, 'b')]),
    knockout(2, 2, true, [match(4, 1, 3)]),
    round(3, 3, false, [match(5, 1, 4)]),
  ];
  it.each([
    ['everyone unpaired for nobody picked', null, [1, 2, 3, 4]],
    ['not themself, nor anyone met in another Swiss round', 1, [3, 4]],
    ['a knockout meeting is no bar', 3, [1, 2, 4]],
  ])('partners: %s', (_name, id, want) => {
    expect(partnersFor(id, free, rounds, 3).map((e) => e.id)).toEqual(want);
  });
  it('a pairing in the round being changed is no bar', () => {
    expect(partnersFor(4, free, rounds, 3).map((e) => e.id)).toEqual([1, 2, 3]);
  });
  it.each([
    ['the unpaired who have not had a bye', free, [1, 2, 4]],
    ['everyone when all have had one', [entrant(3)], [3]],
  ])('bye: %s', (_name, players, want) => {
    expect(byeTakers(players, rounds, 3).map((e) => e.id)).toEqual(want);
  });
});

/** gameOf is game number of a match, an organiser's entry won by a unless extra says otherwise. */
const gameOf = (number: number, extra: Partial<AdminBlitzRound['matches'][number]['games'][number]> = {}) => ({
  number,
  result: 'a' as const,
  game: { share_code: '', a_culture: 50, a_outcome: 'finished' as const, a_turn: 1, b_culture: 40, b_outcome: 'finished' as const, b_turn: 2, finished_at: '2026-10-14T20:00:00Z' },
  reported_by: null,
  report: null,
  flag_reason: '',
  ...extra,
});

describe('reportNote', () => {
  const nameOf = (id: number) => ({ 1: 'Ann', 2: 'Bob' })[id] ?? '?';
  it.each([
    ["an organiser's entry", {}, ''],
    ['reported', { reported_by: 1, report: 'reported' }, 'Reported by Ann'],
    ['confirmed', { reported_by: 1, report: 'confirmed' }, 'Reported by Ann, confirmed by Bob'],
    ['flagged', { reported_by: 1, report: 'flagged', flag_reason: 'I won' }, 'Reported by Ann, flagged by Bob: “I won”'],
    ['resolved from a flag', { reported_by: 1, report: 'resolved', flag_reason: 'I won' }, 'Reported by Ann, flagged by Bob: “I won”; resolved'],
    ['resolved without a flag', { reported_by: 2, report: 'resolved' }, 'Reported by Bob; resolved'],
  ] as const)('%s', (_name, extra, want) => {
    expect(reportNote(match(7, 1, 2, 'a'), gameOf(1, extra), nameOf)).toBe(want);
  });
});

describe('flaggedGames', () => {
  it('lists the flagged games, oldest round first, with their round and match', () => {
    const flagged = gameOf(1, { reported_by: 1, report: 'flagged', flag_reason: 'wrong' });
    const rounds = [
      round(12, 2, true, [{ ...match(21, 1, 2), best_of: 3, games: [gameOf(1), { ...flagged, number: 2 }] }, match(22, 3, 4, 'a')]),
      round(11, 1, true, [{ ...match(11, 1, 2, 'a'), games: [flagged] }, { ...match(12, 3, 4, 'b'), games: [gameOf(1, { reported_by: 3, report: 'resolved' })] }]),
    ];
    expect(flaggedGames(rounds).map((f) => `${f.round.number}:${f.match.id}:${f.game.number}`)).toEqual(['1:11:1', '2:21:2']);
    expect(flaggedGames([round(11, 1, true, [match(12, 3, 4, 'b')])])).toEqual([]);
  });
});

describe('gameChoices', () => {
  it.each([
    ['a one-game match not played', match(1, 1, 2), [1]],
    ['a one-game match played', { ...match(1, 1, 2, 'a'), games: [gameOf(1)] }, [1]],
    ['a best of 3 not played', { ...match(1, 1, 2), best_of: 3 }, [1]],
    ['a best of 3 at one each', { ...match(1, 1, 2), best_of: 3, games: [gameOf(1), gameOf(2, { result: 'b' })] }, [1, 2, 3]],
    ['a best of 3 decided in two', { ...match(1, 1, 2), best_of: 3, result: 'a' as const, games: [gameOf(1), gameOf(2)] }, [1, 2]],
    ['a best of 3 ruled after one', { ...match(1, 1, 2, 'b'), best_of: 3, games: [gameOf(1)] }, [1, 2]],
  ])('%s', (_name, m, want) => {
    expect(gameChoices(m)).toEqual(want);
  });
});

describe('matchColumns', () => {
  const names: Record<number, string> = { 1: 'cy', 2: 'Ann', 3: 'bo', 4: 'di' };
  const ratings: Record<number, number | null> = { 1: 1500, 2: null, 3: 1800, 4: 1600 };
  const columns = matchColumns(
    (id) => names[id],
    (id) => ratings[id],
  );
  const rows = [
    { m: { ...match(10, 1, 2, 'a'), zone_gap_minutes: 120, rating_gap: null, decided_at: '2026-10-15T09:00:00Z' }, i: 0 },
    { m: { ...match(11, 3, 4), zone_gap_minutes: 0, rating_gap: 200 }, i: 1 },
    { m: { ...match(12, 4, null), decided_at: null }, i: 2 },
  ];
  it.each([
    ['player', { col: 'player', desc: false }, [11, 10, 12]],
    ['opponent, the bye last', { col: 'opponent', desc: false }, [10, 11, 12]],
    ['the player rating, the highest first, unrated last', { col: 'rating', desc: true }, [11, 12, 10]],
    ['the opponent rating, the bye last', { col: 'opponentRating', desc: true }, [11, 10, 12]],
    ['clocks, the closest first, the bye last', { col: 'clocks', desc: false }, [11, 10, 12]],
    ['the rating gap, the widest first', { col: 'gap', desc: true }, [11, 10, 12]],
    ['the result, the latest decided first, undecided last', { col: 'result', desc: true }, [10, 11, 12]],
  ] as const)('sorts a round by %s', (_name, sort, want) => {
    expect(sortRows(rows, columns, sort).map((r) => r.m.id)).toEqual(want);
  });
});

describe('flaggedColumns', () => {
  const columns = flaggedColumns((id) => ({ 1: 'cy', 2: 'Ann', 3: 'bo', 4: 'di' })[id] ?? '?');
  const rows = [
    { round: round(2, 2, true, []), match: { ...match(20, 1, 2, 'a'), decided_at: '2026-10-20T09:00:00Z' }, game: gameOf(1) },
    { round: round(1, 1, true, []), match: { ...match(10, 3, 4, 'b'), decided_at: '2026-10-21T09:00:00Z' }, game: gameOf(1) },
  ];
  it.each([
    ['round', { col: 'round', desc: false }, [10, 20]],
    ['game, by its players', { col: 'game', desc: false }, [10, 20]],
    ['the result, the latest decided first', { col: 'result', desc: true }, [10, 20]],
  ] as const)('sorts the flagged reports by %s', (_name, sort, want) => {
    expect(sortRows(rows, columns, sort).map((r) => r.match.id)).toEqual(want);
  });
});

describe('pairName and gameName', () => {
  const nameOf = (id: number) => ({ 1: 'Ann', 2: 'Bob' })[id] ?? `entrant ${id}`;
  it.each([
    ['both players of a match', match(1, 1, 2), 'Ann v Bob'],
    ['an entrant it does not know by its id', match(1, 1, 9), 'Ann v entrant 9'],
    ['the one player of a bye', match(1, 2, null), 'Bob'],
  ])('pairName gives %s', (_name, m, want) => {
    expect(pairName(m, nameOf)).toBe(want);
  });

  it.each([
    ['the pair alone for a one-game match', match(1, 1, 2), 1, 'Ann v Bob'],
    ['the game\'s number in a best of 3', { ...match(1, 1, 2), best_of: 3 }, 2, 'Ann v Bob, game 2'],
  ])('gameName gives %s', (_name, m, number, want) => {
    expect(gameName(m, gameOf(number), nameOf)).toBe(want);
  });
});

describe('matchView and gameView', () => {
  const nameOf = (id: number) => ({ 1: 'Ann', 2: 'Bob' })[id] ?? '?';
  const played = gameOf(1);
  const lost = gameOf(2, { result: 'b' });
  it.each([
    ['a one-game match with its game', { ...match(1, 1, 2, 'a'), games: [played] }, { a: 'Ann', b: 'Bob', result: 'a', game: played.game, ruled: true }],
    ['a match not played', match(1, 1, 2), { a: 'Ann', b: 'Bob', result: null, game: null, ruled: false }],
    ['a bye', match(1, 1, null, 'a'), { a: 'Ann', b: null, result: 'a', game: null, ruled: true }],
    ['a best of 3 without one game to show', { ...match(1, 1, 2, 'a'), best_of: 3, games: [played, lost] }, { a: 'Ann', b: 'Bob', result: 'a', game: null, ruled: true }],
  ])('matchView gives %s', (_name, m, want) => {
    expect(matchView(m, nameOf)).toEqual(want);
  });

  it.each([
    ['the match\'s result and ruling in a one-game match', { ...match(1, 1, 2, 'b'), games: [played] }, played, { a: 'Ann', b: 'Bob', result: 'b', game: played.game, ruled: true }],
    ['the game\'s own result in a best of 3, never ruled', { ...match(1, 1, 2, 'a'), best_of: 3, games: [played, lost] }, lost, { a: 'Ann', b: 'Bob', result: 'b', game: lost.game, ruled: false }],
  ])('gameView gives %s', (_name, m, g, want) => {
    expect(gameView(m, g, nameOf)).toEqual(want);
  });
});

describe('gameFormOf', () => {
  const recorded = { ...match(1, 1, 2, 'a'), games: [gameOf(1)] };
  const empty = { share_code: '', a_culture: '', a_outcome: 'finished', a_turn: null, b_culture: '', b_outcome: 'finished', b_turn: null, finished_time: '' };
  it.each([
    [
      'a recorded game, its finish on the zone\'s clocks',
      recorded,
      1,
      'Asia/Tokyo',
      { share_code: '', a_culture: '50', a_outcome: 'finished', a_turn: 1, b_culture: '40', b_outcome: 'finished', b_turn: 2, finished_on: '2026-10-15', finished_time: '05:00', zone: 'Asia/Tokyo' },
    ],
    ['the empty form, today in the zone, for a game not recorded', recorded, 2, 'Asia/Tokyo', { ...empty, finished_on: '2026-11-02', zone: 'Asia/Tokyo' }],
    ['the empty form for a match with no game', match(1, 1, 2), 1, 'UTC', { ...empty, finished_on: '2026-11-01', zone: 'UTC' }],
  ])('gives %s', (_name, m, number, zone, want) => {
    expect(gameFormOf(m, number, zone, [], '2026-11-01T20:00:00Z')).toEqual(want);
  });
});
