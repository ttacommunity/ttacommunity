// Checks the translators' files (translations/<language>/<group>.csv) against the English lists, and says how far each is.
// Usage: node scripts/translations.mjs [file …]   a file sent back, named as its group (default: every file here)
import { readFileSync, readdirSync } from 'node:fs';
import { basename, dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { checkReturned, checkSource, parseCsv } from '../src/lib/translations.ts';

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
  report(name, checkReturned(source, rows), `${checked} of ${source.length} checked`);
}
process.exit(failed ? 1 : 0);
