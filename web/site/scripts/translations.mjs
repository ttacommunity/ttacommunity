// Checks the translators' files (translations/<language>/<group>.csv) against the English lists, and says how far each is;
// and that the lists have every phrase the pages use.
// Usage: node scripts/translations.mjs [file …]   a file sent back, named as its group (default: every file here)
import { readFileSync, readdirSync } from 'node:fs';
import { basename, dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { countLabels, sections } from '../src/lib/nav.ts';
import { checkReturned, checkSource, parseCsv, phrasesUsed } from '../src/lib/translations.ts';

const DIR = fileURLToPath(new URL('../translations/', import.meta.url));
const read = (file) => parseCsv(readFileSync(file, 'utf8'));
const groups = new Map(readdirSync(join(DIR, 'en')).map((name) => [name, read(join(DIR, 'en', name))]));

let failed = false;
function report(name, problems, summary) {
  console.log(`${name}: ${problems.length === 0 ? summary : `${problems.length} problems`}`);
  for (const p of problems) console.log(`  ${p}`);
  if (problems.length > 0) failed = true;
}

for (const [name, rows] of groups) report(`en/${name}`, checkSource(rows), `${rows.length} phrases`);

const languages = readdirSync(DIR, { withFileTypes: true }).filter((d) => d.isDirectory() && d.name !== 'en');
const ours = languages.flatMap((d) => readdirSync(join(DIR, d.name)).map((name) => join(DIR, d.name, name)));
for (const file of process.argv.length > 2 ? process.argv.slice(2) : ours) {
  const source = groups.get(basename(file));
  const name = `${basename(dirname(file))}/${basename(file)}`;
  if (source === undefined) {
    report(name, [`not named as a group: ${[...groups.keys()].join(', ')}`], '');
    continue;
  }
  const rows = read(file);
  const checked = rows.filter((r) => r.checked?.trim().toLowerCase() === 'yes').length;
  const lacks = source.filter((s) => !rows.some((r) => r.english === s.english)).length;
  report(name, checkReturned(source, rows), `${checked} of ${source.length} checked${lacks === 0 ? '' : `, ${lacks} not translated yet`}`);
}

if (process.argv.length === 2) {
  // A page's islands have groups 1 to 3; what is drawn as the site is built has the documents (5 and 6) too. Nothing shows the server's messages, privacy or terms (4 and 7).
  const phrases = (names) => new Set([...groups].filter(([name]) => names.test(name)).flatMap(([, rows]) => rows.map((r) => r.english)));
  const listed = phrases(/^[1-3]-/);
  const built = phrases(/^[12356]-/);
  const used = ['../src/', '../../shared/src/'].flatMap((folder) => {
    const root = fileURLToPath(new URL(folder, import.meta.url));
    const files = readdirSync(root, { recursive: true }).filter((f) => /\.(tsx?|astro)$/.test(f) && !f.includes('.test.'));
    return files.flatMap((f) => phrasesUsed(readFileSync(join(root, f), 'utf8')).map((phrase) => [phrase, f]));
  });
  for (const text of [...sections.flatMap((s) => [s.label, ...s.pages.flatMap((p) => [p.label, p.description])]), ...Object.values(countLabels)]) used.push([text, 'lib/nav.ts']);
  const missing = new Map(used.filter(([phrase, file]) => /\p{L}/u.test(phrase) && !(file.endsWith('.astro') ? built : listed).has(phrase)));
  report('the pages', [...missing].map(([phrase, file]) => `"${phrase}" (${file}) is in no English list: add it to one in translations/en/`), `${new Set(used.map(([p]) => p)).size} phrases, all listed`);
}
process.exit(failed ? 1 : 0);
