/** Each language's phrases, read from the translators' files when the site is built. */
import { translator, type Phrases, type Translate } from '@ttac/shared/i18n';
import { phrasesIn } from './translations';

/** The groups the pages' own text is in; the server's messages, privacy and terms are not here. */
const pageFiles = import.meta.glob<string>('../../translations/*/[1-3]-*.csv', { query: '?raw', import: 'default', eager: true });
/** The documents: the FAQ, TTA Pulse's guide and FAQ, and the methodology. They are translated as the site is built, so no browser loads them. */
const documentFiles = import.meta.glob<string>('../../translations/*/[56]-*.csv', { query: '?raw', import: 'default', eager: true });

const read = new Map<string, Phrases>();

/** phrasesFrom returns a language's phrases in files, read once for each name. */
function phrasesFrom(name: string, files: Record<string, string>, code: string): Phrases {
  if (code === 'en') return {};
  const known = read.get(`${name}/${code}`);
  if (known !== undefined) return known;
  const phrases = phrasesIn(Object.entries(files).flatMap(([path, text]) => (path.includes(`/translations/${code}/`) ? [text] : [])));
  read.set(`${name}/${code}`, phrases);
  return phrases;
}

/** phrasesOf returns the pages' phrases in a language, by its code; none for English. */
export function phrasesOf(code: string): Phrases {
  return phrasesFrom('pages', pageFiles, code);
}

/** translatorFor returns the Translate an Astro file writes a language's page with: the documents' phrases and the pages'. */
export function translatorFor(code: string): Translate {
  return translator({ ...phrasesFrom('documents', documentFiles, code), ...phrasesOf(code) });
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
