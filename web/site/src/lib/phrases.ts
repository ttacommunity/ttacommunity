/** Each language's phrases, read from the translators' files when the site is built. */
import { translator, type Phrases, type Translate } from '@ttac/shared/i18n';
import { phrasesIn } from './translations';

/** The groups the pages' own text is in; the server's messages and the documents (FAQ, methodology, privacy and terms) are not here. */
const files = import.meta.glob<string>('../../translations/*/[1-3]-*.csv', { query: '?raw', import: 'default', eager: true });

const read = new Map<string, Phrases>();

/** phrasesOf returns a language's phrases, by its code; none for English. */
export function phrasesOf(code: string): Phrases {
  if (code === 'en') return {};
  const known = read.get(code);
  if (known !== undefined) return known;
  const phrases = phrasesIn(Object.entries(files).flatMap(([path, text]) => (path.includes(`/translations/${code}/`) ? [text] : [])));
  read.set(code, phrases);
  return phrases;
}

/** translatorFor returns the Translate an Astro file writes a language's page with. */
export function translatorFor(code: string): Translate {
  return translator(phrasesOf(code));
}

/** phrasesScript is the script that gives a page's islands their phrases. */
export function phrasesScript(code: string): string {
  return `globalThis.ttacPhrases=${JSON.stringify(phrasesOf(code))};`;
}

/** phrasesFile names that script by its content, so a browser can keep it until the phrases change. */
export async function phrasesFile(code: string): Promise<string> {
  const digest = new Uint8Array(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(phrasesScript(code))));
  return `${code}.${[...digest.slice(0, 6)].map((b) => b.toString(16).padStart(2, '0')).join('')}.js`;
}
