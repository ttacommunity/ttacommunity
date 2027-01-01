// The Gemini API key a player keeps in this browser for reading game screenshots; it is never stored by the site.

const STORAGE_KEY = 'ttac_gemini_api_key';

/** savedGeminiKey returns the key kept in this browser, or '' when there is none or storage is blocked. */
export function savedGeminiKey(storage: Pick<Storage, 'getItem'> | undefined = globalThis.localStorage): string {
  try {
    return storage?.getItem(STORAGE_KEY)?.trim() ?? '';
  } catch {
    return '';
  }
}

/** saveGeminiKey keeps key in this browser, trimmed, or forgets it when blank; it returns whether storage took it. */
export function saveGeminiKey(key: string, storage: Pick<Storage, 'setItem' | 'removeItem'> | undefined = globalThis.localStorage): boolean {
  try {
    if (storage === undefined) return false;
    if (key.trim() === '') storage.removeItem(STORAGE_KEY);
    else storage.setItem(STORAGE_KEY, key.trim());
    return true;
  } catch {
    return false;
  }
}
