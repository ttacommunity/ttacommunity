/** Keeps a reader in their language: links lead to its pages, and the picker's choice is remembered. */
import { pageLanguage } from '@ttac/shared/i18n';
import { browserStorage } from '@ttac/shared/storage';
import { seemsSignedIn } from './account';
import { markPicked } from './account-language';
import { LANGUAGE_KEY, languageOf, localPath, offeredLanguage, type LanguagePath } from './languages';

/** herePath is a link's address in the page's language, for code that goes there itself. */
export function herePath(href: string): string {
  return localPath(languageOf(pageLanguage()).path, href);
}

/** linkAddress is where a link leads: a page in the page's language or, for the picker's link to a language, the view the reader is on in that one. */
export function linkAddress(href: string, picked: LanguagePath | undefined, here: { pathname: string; search: string; hash: string }): string {
  return picked === undefined ? herePath(href) : localPath(picked, here.pathname + here.search + here.hash);
}

/** pick remembers the language chosen, marked for the account when signed in; a browser that keeps nothing asks again next time. */
function pick(language: LanguagePath): void {
  const store = browserStorage();
  try {
    store?.setItem(LANGUAGE_KEY, language);
  } catch {
    // The page still opens in the language picked.
  }
  if (seemsSignedIn(store)) markPicked(store);
}

/** startLanguage starts the page's language links, and on an English page offers the browser's language until one is picked. */
export function startLanguage(): void {
  // Pages, documents and the API's data all write English addresses. Each is turned into the page's language as the
  // reader reaches the link, so opening it, in a new tab too, and copying it all give the right one.
  const reach = (e: Event) => {
    const link = e.target instanceof Element ? e.target.closest<HTMLAnchorElement>('a[href^="/"]') : null;
    if (link === null) return;
    const href = link.getAttribute('href') ?? '';
    const picked = link.dataset.language as LanguagePath | undefined;
    const address = linkAddress(href, picked, window.location);
    if (address !== href) link.setAttribute('href', address);
    if (picked !== undefined && e.type === 'click') pick(picked);
  };
  for (const type of ['pointerover', 'focusin', 'click']) document.addEventListener(type, reach, { capture: true });

  if (pageLanguage() !== 'en' || browserStorage()?.getItem(LANGUAGE_KEY)) return;
  const offer = document.querySelector<HTMLElement>(`[data-offer="${offeredLanguage(navigator.languages) ?? ''}"]`);
  if (offer === null) return;
  offer.hidden = false;
  offer.querySelector('[data-language-decline]')?.addEventListener('click', () => {
    pick('en');
    offer.hidden = true;
  });
}
