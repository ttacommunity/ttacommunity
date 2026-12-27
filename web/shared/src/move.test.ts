import { describe, expect, it } from 'vitest';
import { moveArrows, moved, placeTyped } from './move';

describe('moveArrows', () => {
  it.each([
    ['the first of several moves only down', 0, 3, { up: false, down: true }],
    ['one in the middle moves both ways', 1, 3, { up: true, down: true }],
    ['the last moves only up', 2, 3, { up: true, down: false }],
    ['the only one cannot move', 0, 1, { up: false, down: false }],
  ])('%s', (_, index, count, want) => {
    expect(moveArrows(index, count)).toEqual(want);
  });
});

describe('moved', () => {
  it.each([
    ['the last to the top', 2, 0, ['C', 'A', 'B']],
    ['one up a place', 1, 0, ['B', 'A', 'C']],
    ['one down a place', 1, 2, ['A', 'C', 'B']],
    ['past the top, nowhere', 0, -1, ['A', 'B', 'C']],
    ['past the bottom, nowhere', 2, 3, ['A', 'B', 'C']],
  ])('moves %s', (_, from, to, want) => {
    expect(moved(['A', 'B', 'C'], from, to)).toEqual(want);
  });
});

describe('placeTyped', () => {
  it.each([
    ['a place in the list', '3', 5, 2],
    ['the first', '1', 5, 0],
    ['the last', '5', 5, 4],
    ['spaces around it', ' 2 ', 5, 1],
    ['past the end, the last', '9', 5, 4],
    ['before the start, the first', '0', 5, 0],
    ['nothing', '', 5, null],
    ['not a whole number', '2.5', 5, null],
    ['not a number', 'two', 5, null],
  ])('reads %s', (_, text, count, want) => {
    expect(placeTyped(text, count)).toBe(want);
  });
});
