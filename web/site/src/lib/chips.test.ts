import type { ChipPlayer, CurrentTournamentPlayer, SeasonChips } from '@ttac/shared/ratings';
import { describe, expect, it } from 'vitest';
import { cashbackDue, earlierStages, inHand, stillIn, withChips } from './chips';

const counted = (name: string, p: Partial<ChipPlayer>): ChipPlayer => ({
  name, stage: 2, place: 1, chips: 2500, in_play: null, pot: null, cashback: 0, out: null, chips_after: [2500, null], list: null, ...p,
});
const joined = (name: string, p: Partial<CurrentTournamentPlayer> = {}): CurrentTournamentPlayer => ({ name, known: true, waiting: false, eliminated_in: null, list: null, ...p });
const cup = (...players: ChipPlayer[]): SeasonChips => ({ stages: [{ number: 1, label: 'Stage 1', finished: true }, { number: 2, label: 'Stage 2', finished: false }], players });
const names = (rows: { name: string }[]) => rows.map((r) => r.name);

describe('withChips', () => {
  const chips = cup(
    counted('Ann', { chips: 3900 }),
    counted('Bob', { out: 'timed_out', chips: 1100 }),
    counted('Cat', { stage: 1, out: 'too_few_chips', chips: 800 }),
  );

  it('gives those playing their chips, and none to a player nobody counted or known by a login alone', () => {
    const { playing } = withChips([joined('Ann'), joined('Dan'), joined('Cat', { known: false })], chips, 2);

    expect(playing.map((p) => [p.name, p.counted?.chips ?? null])).toEqual([['Ann', 3900], ['Dan', null], ['Cat', null]]);
  });

  it('puts who timed out in the stage being played among those out, each once with their stage', () => {
    const { playing, out } = withChips([joined('Ann'), joined('Bob')], chips, 2);

    expect(names(playing)).toEqual(['Ann']);
    expect(out.map((p) => [p.name, p.eliminated_in, p.counted?.out])).toEqual([['Bob', 'Stage 2', 'timed_out'], ['Cat', 'Stage 1', 'too_few_chips']]);
  });

  it('keeps a player brought back to a later stage than they went out in playing', () => {
    const { playing, out } = withChips([joined('Ann'), joined('Cat')], chips, 2);

    expect(names(playing)).toEqual(['Ann', 'Cat']);
    expect(names(out)).toEqual(['Bob']);
  });

  it('leaves those waiting for a place out of both', () => {
    expect(names(withChips([joined('Ann', { waiting: true })], chips, 2).playing)).toEqual([]);
  });
});

describe('inHand', () => {
  it.each([
    ['a game going', { chips: 2190, in_play: 1200 }, 990],
    ['a game over', { chips: 2190, in_play: null }, null],
    ['chips not known', { chips: null, in_play: 1200 }, null],
  ])('%s', (_, p, want) => {
    expect(inHand(counted('Ann', p))).toBe(want);
  });
});

describe('cashbackDue', () => {
  it.each([
    ['still in', { cashback: 151.8, out: null }, 151.8],
    ['still in, with none yet', { cashback: 0, out: null }, 0],
    ['out, who will not be paid it', { cashback: 151.8, out: 'too_few_chips' as const }, null],
  ])('%s', (_, p, want) => {
    expect(cashbackDue(counted('Ann', p))).toBe(want);
  });
});

describe('earlierStages', () => {
  it('is every stage but the one the chips are of', () => {
    expect(earlierStages(cup()).map((s) => s.label)).toEqual(['Stage 1']);
  });
});

it('counts those still in', () => {
  expect(stillIn(cup(counted('Ann', {}), counted('Bob', { out: 'timed_out' }), counted('Cat', { stage: 1, out: 'not_seated' })))).toBe(1);
});
