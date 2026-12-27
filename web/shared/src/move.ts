// Moving an item of a list a place up or down: which way each item can go.

/** moveArrows says whether the item at index, of count, can move up (not the first) and down (not the last). */
export function moveArrows(index: number, count: number): { up: boolean; down: boolean } {
  return { up: index > 0, down: index < count - 1 };
}

/** moved returns list with the item at from moved to index to, the others closing up; unchanged when either is out of bounds. */
export function moved<T>(list: readonly T[], from: number, to: number): T[] {
  const next = [...list];
  if (from === to || from < 0 || to < 0 || from >= list.length || to >= list.length) return next;
  const [item] = next.splice(from, 1);
  next.splice(to, 0, item);
  return next;
}

/** placeTyped reads a place typed into a list of count, from 1, as an index from 0: a number past either end is the nearest end; anything but a whole number is null. */
export function placeTyped(text: string, count: number): number | null {
  const t = text.trim();
  if (!/^\d+$/.test(t)) return null;
  return Math.min(Math.max(Number(t), 1), count) - 1;
}
