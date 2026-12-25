// The remark plugin that has the documents (the FAQ, TTA Pulse's guide and FAQ, the methodology) in the page's language. A text
// with no translation yet shows in English, and the build names it. Privacy and terms stay in English.
import { readFileSync, readdirSync } from 'node:fs';
import { translateMdx } from '../src/lib/translate-mdx.ts';
import { phrasesIn } from '../src/lib/translations.ts';

const DIR = new URL('../translations/', import.meta.url);
const DOCUMENTS = /\/content\/((?:faq|pulse)\/.*|methodology\.mdx)$/;

/** phrasesOf reads a language's phrases for the documents (groups 5 and 6) and the pages' words they share (1 to 3). */
function phrasesOf(language) {
  const folder = new URL(`${language}/`, DIR);
  const files = readdirSync(folder).filter((name) => /^[12356]-/.test(name));
  return phrasesIn(files.map((name) => readFileSync(new URL(name, folder), 'utf8')));
}

const languages = Object.fromEntries(
  readdirSync(DIR, { withFileTypes: true })
    .filter((d) => d.isDirectory() && d.name !== 'en')
    .map((d) => [d.name, phrasesOf(d.name)]),
);

/** @type {() => (tree: any, file: any) => void} */
const translateDocuments = () => (tree, file) => {
  const document = DOCUMENTS.exec(String(file.path))?.[1];
  if (document !== undefined) translateMdx(languages, (phrase) => console.warn(`${document}: not translated: "${phrase}"`))(tree);
};

export default translateDocuments;
