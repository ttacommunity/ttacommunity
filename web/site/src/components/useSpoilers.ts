/** The site's one spoiler choice, shared by everything on the page that can give a result away, and the items turned one at a time. */
import { useState, useSyncExternalStore } from 'react';
import { browserStorage } from '@ttac/shared/storage';
import { flipItem, itemShown, keepSpoilersShown, spoilersShown, type Flips } from '../lib/spoilers';

const listeners = new Set<() => void>();
let choice: boolean | null = null; // null until read

const current = () => (choice ??= spoilersShown(browserStorage()));

const tell = () => listeners.forEach((listener) => listener());

/** reread takes up a choice made in another tab, or on a page the reader came back from. */
const reread = () => {
  choice = null;
  tell();
};

function subscribe(listener: () => void) {
  if (listeners.size === 0) {
    window.addEventListener('storage', reread);
    window.addEventListener('pageshow', reread);
  }
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
    if (listeners.size > 0) return;
    window.removeEventListener('storage', reread);
    window.removeEventListener('pageshow', reread);
  };
}

/** toggleSpoilers shows or hides results on the whole site, and remembers it. */
export function toggleSpoilers() {
  choice = !current();
  keepSpoilersShown(browserStorage(), choice);
  tell();
}

/** useSpoilers reports whether results show. */
export function useSpoilers(): boolean {
  return useSyncExternalStore(subscribe, current, () => false);
}

/** useRevealed reports whether each item of a list shows, and turns one; the site's choice, made again, resets them. */
export function useRevealed<K>(): { isShown: (key: K) => boolean; toggle: (key: K) => void } {
  const shown = useSpoilers();
  const [flips, setFlips] = useState<Flips<K>>({ from: false, keys: new Set() });
  return { isShown: (key) => itemShown(shown, flips, key), toggle: (key) => setFlips((was) => flipItem(shown, was, key)) };
}
