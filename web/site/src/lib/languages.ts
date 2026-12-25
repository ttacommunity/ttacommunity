/** The site's languages and their addresses: English at the root, each other below its own folder (/fr/ratings/). */

/** LANGUAGES are the languages in the picker's order: the folder in the address, the code for browsers, the name its readers use, its flag, and how an English page offers it. Astro's list is in astro.config.mjs. */
export const LANGUAGES = [
  { path: 'en', code: 'en', name: 'English', flag: 'gb', offer: '', decline: '' },
  { path: 'zh-hans', code: 'zh-Hans', name: '简体中文', flag: 'cn', offer: '用简体中文阅读', decline: '继续使用英文' },
  { path: 'fr', code: 'fr', name: 'Français', flag: 'fr', offer: 'Lire en français', decline: 'Rester en anglais' },
] as const;

export type LanguagePath = (typeof LANGUAGES)[number]['path'];

/** LANGUAGE_KEY is where the browser keeps the language its reader picked. */
export const LANGUAGE_KEY = 'ttac.language';

const TRANSLATED = LANGUAGES.filter((l) => l.path !== 'en').map((l) => l.path);
const PREFIX = new RegExp(`^/(${TRANSLATED.join('|')})(?=/|$)`);

/** englishPath is a page's address in English, whichever language's address it is given. */
export function englishPath(path: string): string {
  return path.replace(PREFIX, '') || '/';
}

/** localPath is a link's address in a language; a file, another site or a view of the same page keeps its own. */
export function localPath(language: LanguagePath, href: string): string {
  const [, path = '', rest = ''] = /^([^?#]*)([\s\S]*)$/.exec(href) ?? [];
  if (!path.startsWith('/') || path.startsWith('//') || path.startsWith('/cdn-cgi/') || /\.\w+$/.test(path)) return href;
  return `${language === 'en' ? '' : `/${language}`}${englishPath(path)}${rest}`;
}

/** languageOf is the language of a page, by its html lang. */
export function languageOf(code: string | undefined): (typeof LANGUAGES)[number] {
  return LANGUAGES.find((l) => l.code === code) ?? LANGUAGES[0];
}

/** offeredLanguage is the translation to offer on an English page: the first of the browser's languages we have, or null when that is English or none. */
export function offeredLanguage(browser: readonly string[]): LanguagePath | null {
  for (const wanted of browser) {
    const { language, script } = new Intl.Locale(wanted).maximize();
    const found = LANGUAGES.find((l) => {
      const ours = new Intl.Locale(l.code).maximize();
      return ours.language === language && ours.script === script;
    });
    if (found !== undefined) return found.path === 'en' ? null : found.path;
  }
  return null;
}
