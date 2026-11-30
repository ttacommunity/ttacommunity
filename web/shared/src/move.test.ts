import { describe, expect, it } from 'vitest';
import { moveArrows } from './move';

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
