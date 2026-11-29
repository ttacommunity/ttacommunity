// Moving an item of a list a place up or down: which way each item can go.

/** moveArrows says whether the item at index, of count, can move up (not the first) and down (not the last). */
export function moveArrows(index: number, count: number): { up: boolean; down: boolean } {
  return { up: index > 0, down: index < count - 1 };
}
