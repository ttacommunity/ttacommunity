/** Keeps a signed-in player's language on their account: a pick made in this browser is saved to it, and a page in another language moves to the account's. */
import type { components } from '@ttac/shared/api';
import { saveDisplayPreferences } from './account';
import { LANGUAGE_KEY, LANGUAGES, localPath, type LanguagePath } from './languages';

/** LanguageCode is a language as the API and the account keep it (zh-Hans), not as the address writes it (zh-hans). */
export type LanguageCode = components['schemas']['Language'];

/** UNSAVED_KEY marks a language picked while signed in that the account does not have yet. */
export const UNSAVED_KEY = 'ttac.language.unsaved';

/** LanguageStep is what a signed-in page does: save a language to the account (null: only forget the mark), go to a page in another language, or nothing. */
export type LanguageStep = { save: LanguageCode | null } | { go: LanguagePath } | null;

const byPath = (path: string | null) => LANGUAGES.find((l) => l.path === path);
const byCode = (code: LanguageCode) => LANGUAGES.find((l) => l.code === code);

/** accountLanguageStep decides from the account's language, this browser's pick and whether it is saved yet, and the page's language: a pick not yet saved wins, then the account's, then a pick filling an empty account. */
export function accountLanguageStep(account: LanguageCode | null, picked: string | null, unsaved: boolean, page: LanguagePath): LanguageStep {
  const mine = byPath(picked);
  if (unsaved && mine !== undefined) return { save: mine.code === account ? null : mine.code };
  if (account !== null) {
    const kept = byCode(account)?.path;
    return kept === undefined || kept === page ? null : { go: kept };
  }
  return mine === undefined ? null : { save: mine.code };
}

/** markPicked notes that a language picked while signed in still has to be saved to the account. */
export function markPicked(store: Storage | null): void {
  try {
    store?.setItem(UNSAVED_KEY, '1');
  } catch {
    // Storage refused: the account keeps its language, and the pick holds in this browser.
  }
}

/** keepAccountLanguage takes a step for the signed-in player's account language on a page in language page, at here. */
export async function keepAccountLanguage(apiUrl: string, account: LanguageCode | null, page: LanguagePath, store: Storage | null, here: Location): Promise<void> {
  if (store === null) return;
  let picked: string | null = null;
  let unsaved = false;
  try {
    picked = store.getItem(LANGUAGE_KEY);
    unsaved = store.getItem(UNSAVED_KEY) === '1';
  } catch {
    return;
  }
  const step = accountLanguageStep(account, picked, unsaved, page);
  if (step !== null && 'save' in step) {
    const done = step.save === null ? { ok: true } : await saveDisplayPreferences(apiUrl, { language: step.save });
    try {
      if (done.ok) store.removeItem(UNSAVED_KEY);
    } catch {
      // The mark stays, and the next page saves the pick again.
    }
    return;
  }
  const kept = account === null ? undefined : byCode(account)?.path;
  try {
    if (kept !== undefined) store.setItem(LANGUAGE_KEY, kept);
  } catch {
    // Storage refused: the page still moves, and the next one asks again.
  }
  if (step !== null) here.replace(localPath(step.go, here.pathname + here.search + here.hash));
}

/** chooseLanguage saves code as the account's language, remembers it in this browser, and opens this view in it. */
export async function chooseLanguage(apiUrl: string, code: LanguageCode, store: Storage | null, here: Location): Promise<{ ok: true } | { ok: false; message: string }> {
  const done = await saveDisplayPreferences(apiUrl, { language: code });
  if (!done.ok) return done;
  const path = byCode(code)?.path ?? 'en';
  try {
    store?.setItem(LANGUAGE_KEY, path);
    store?.removeItem(UNSAVED_KEY);
  } catch {
    // The account has it; the next page's nav remembers it here.
  }
  here.assign(localPath(path, here.pathname + here.search + here.hash));
  return done;
}
