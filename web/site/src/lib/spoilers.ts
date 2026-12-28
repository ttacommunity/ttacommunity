/** Spoiler covers: one choice for the whole site, remembered in the browser, and the items a reader turned the other way, which are not. */

export const SPOILERS_KEY = 'ttac.spoilers.shown';

/** spoilersShown reports whether the reader chose to see results; until they do, they are covered. */
export function spoilersShown(storage: Pick<Storage, 'getItem'> | null): boolean {
  return storage?.getItem(SPOILERS_KEY) === '1';
}

/** keepSpoilersShown remembers that choice. */
export function keepSpoilersShown(storage: Pick<Storage, 'setItem'> | null, shown: boolean): void {
  storage?.setItem(SPOILERS_KEY, shown ? '1' : '0');
}

/** Flips are the items turned the other way from the site's choice as it was then. */
export type Flips<K> = { from: boolean; keys: ReadonlySet<K> };

/** itemShown reports whether an item shows: as the site's choice, unless it was turned since that was made. */
export function itemShown<K>(shown: boolean, flips: Flips<K>, key: K): boolean {
  return flips.from === shown && flips.keys.has(key) ? !shown : shown;
}

/** flipItem turns one item, forgetting those turned before the site's choice changed. */
export function flipItem<K>(shown: boolean, flips: Flips<K>, key: K): Flips<K> {
  const keys = new Set(flips.from === shown ? flips.keys : []);
  if (!keys.delete(key)) keys.add(key);
  return { from: shown, keys };
}
