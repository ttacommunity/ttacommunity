/** News for players as the site shows it: which banner shows, the account page's items, and the banner this browser closed. */
import type { components } from '@ttac/shared/api';

export type NewsItem = components['schemas']['NewsItem'];
export type MyNewsItem = components['schemas']['MyNewsItem'];

const DISMISSED = 'ttac:news-dismissed';

/** bannerToShow is the banner, unless it is the one the player dismissed on any device (server) or in this browser (here). */
export function bannerToShow(banner: NewsItem | null, server: number | null | undefined, here: number | null): NewsItem | null {
  if (banner === null || banner.id === server || banner.id === here) return null;
  return banner;
}

/** accountNews is what the account page lists: the items for signed-in players and the whole-site ones the player has not dismissed, in order. */
export function accountNews(items: readonly MyNewsItem[]): MyNewsItem[] {
  return items.filter((n) => n.audience !== 'news_page' && !n.dismissed);
}

/** unreadCount is how many of the items the account page lists are unread. */
export function unreadCount(items: readonly MyNewsItem[]): number {
  return accountNews(items).filter((n) => n.unread).length;
}

/** dismissedHere is the banner this browser last dismissed, or null when none or storage is blocked. */
export function dismissedHere(store: Storage | null): number | null {
  try {
    const v = Number(store?.getItem(DISMISSED) ?? '');
    return Number.isInteger(v) && v > 0 ? v : null;
  } catch {
    return null;
  }
}

/** rememberDismissed keeps id as the banner this browser dismissed, where storage allows. */
export function rememberDismissed(store: Storage | null, id: number): void {
  try {
    store?.setItem(DISMISSED, String(id));
  } catch {
    // Blocked storage: the banner shows again on the next page.
  }
}

/** externalLink reports whether an item's link leaves the site (an https address, not a path). */
export function externalLink(link: string): boolean {
  return !link.startsWith('/');
}

/** linkWords is what an item's link shows: its link text, or with none the link itself. */
export function linkWords(n: { link: string; link_text: string | null }): string {
  return n.link_text ?? n.link;
}

/** dismissesBanner reports whether opening path puts the banner's news in front of the reader, so it is dismissed: the news page, or the account page signed in. */
export function dismissesBanner(path: string, signedIn: boolean): boolean {
  return /^\/news(\/|$|#)/.test(path) || (signedIn && /^\/account(\/|$|#)/.test(path));
}
