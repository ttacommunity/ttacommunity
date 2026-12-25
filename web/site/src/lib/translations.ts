/** The translators' files: a CSV per language and group of text, with the English beside its translation. */

export type Row = Record<string, string>;

/** SOURCE_COLUMNS are an English list's columns; `where` and `note` are for the translator. */
export const SOURCE_COLUMNS = ['where', 'english', 'note'];
/** TRANSLATION_COLUMNS are a language file's columns. */
export const TRANSLATION_COLUMNS = [...SOURCE_COLUMNS, 'automatic', 'correction', 'checked', 'comments'];

const READ = ['english', 'automatic', 'correction', 'checked'];
const MARKS = ['', 'yes', 'no'];

/** parseCsv reads a CSV with a header row, as saved by Excel, Google Sheets or LibreOffice; blank rows are left out. */
export function parseCsv(text: string): Row[] {
  const body = text.replace(/^﻿/, '');
  const firstLine = body.split(/\r?\n/, 1)[0] ?? '';
  const separator = [',', ';', '\t'].reduce((best, s) => (firstLine.split(s).length > firstLine.split(best).length ? s : best));
  const rows: string[][] = [[]];
  let cell = '';
  let quoted = false;
  const endCell = () => {
    rows[rows.length - 1]?.push(cell);
    cell = '';
  };
  for (let i = 0; i < body.length; i++) {
    const c = body.charAt(i);
    if (quoted) {
      if (c !== '"') cell += c;
      else if (body[i + 1] === '"') cell += body.charAt(i++);
      else quoted = false;
    } else if (c === '"' && cell === '') quoted = true;
    else if (c === separator) endCell();
    else if (c === '\n') {
      endCell();
      rows.push([]);
    } else if (c !== '\r') cell += c;
  }
  endCell();
  const [header = [], ...cells] = rows;
  const names = header.map((name) => name.trim().toLowerCase());
  return cells.filter((r) => r.some((v) => v.trim() !== '')).map((r) => Object.fromEntries(names.map((name, i) => [name, r[i] ?? ''])));
}

/** renderCsv writes rows under the columns given, every cell quoted, with the mark Excel needs to read UTF-8. */
export function renderCsv(columns: readonly string[], rows: readonly Row[]): string {
  const line = (cells: readonly string[]) => cells.map((c) => `"${c.replaceAll('"', '""')}"`).join(',');
  return `﻿${[line(columns), ...rows.map((r) => line(columns.map((c) => r[c] ?? '')))].join('\n')}\n`;
}

/** phrasesIn are a language's translations by their English, from its files: a translator's correction, else the automatic one. */
export function phrasesIn(files: readonly string[]): Record<string, string> {
  return Object.fromEntries(files.flatMap(parseCsv).map((r) => [r.english ?? '', r.correction?.trim() || (r.automatic ?? '')]));
}

/** checkSource lists what is wrong with an English list: a phrase twice, a cell a spreadsheet would calculate, an unnamed placeholder. */
export function checkSource(rows: readonly Row[]): string[] {
  const seen = new Set<string>();
  return rows.flatMap(({ english = '' }) => {
    const problems: string[] = [];
    if (seen.has(english)) problems.push(`"${english}" is listed twice`);
    seen.add(english);
    if (/^[=+\-@]/.test(english)) problems.push(`"${english}" starts with "${english.charAt(0)}", which a spreadsheet reads as a formula`);
    if (placeholders(english).includes('{value}')) problems.push(`"${english}" has a placeholder without a meaning`);
    return problems;
  });
}

/** phrasesUsed lists the phrases a source file writes out: in tr('…'), either side of a choice in it, in a Tr's text, and the ones counted(n, 'game') and Waiting's what make. */
export function phrasesUsed(source: string): string[] {
  const string = String.raw`'(?:[^'\\\n]|\\.)*'|"(?:[^"\\\n]|\\.)*"`;
  const calls = new RegExp(String.raw`\btr\(\s*(?:[^'"\`;]*?(?:'[^'\n]*'\s*)?\?\s*)?(${string})(?:\s*:\s*(${string}))?\s*[,)]`, 'g');
  const texts = /<(?:Tr|SignInNote)\s+(?:lead=\{[^}]*\}\s+)?text="([^"]*)"/g;
  const choices = /<Tr\s+text=\{([\s\S]*?)\}\s+parts=/g;
  const sides = new RegExp(String.raw`[?:]\s*(${string})`, 'g');
  const words = new RegExp(String.raw`\bcounted\((?:[^(),]|\([^()]*\))+,\s*(${string})(?:,\s*(${string}))?\)`, 'g');
  const loading = /<Waiting\b[^>]*?\bwhat="([^"]*)"/g;
  const pages = /<SiteLayout\b[^>]*>/g;
  const plain = (s: string) => s.slice(1, -1).replace(/\\(.)/g, '$1');
  return [
    ...[...source.matchAll(calls)].flatMap((m) => [m[1], m[2]].flatMap((s) => (s === undefined ? [] : [plain(s)]))),
    ...[...source.matchAll(texts)].map((m) => (m[1] ?? '').replaceAll('&amp;', '&')),
    ...[...source.matchAll(choices)].flatMap((m) => [...(m[1] ?? '').matchAll(sides)].map((side) => plain(side[1] ?? ''))),
    ...[...source.matchAll(words)].flatMap((m) => {
      const one = plain(m[1] ?? '');
      return [`{count} ${one}`, `{count} ${m[2] === undefined ? `${one}s` : plain(m[2])}`];
    }),
    ...[...source.matchAll(pages)].filter((m) => !m[0].includes('translated={false}')).flatMap((m) => [...m[0].matchAll(/\b(?:title|description)="([^"]*)"/g)].map((a) => (a[1] ?? '').replaceAll('&amp;', '&'))),
    ...[...source.matchAll(loading)].flatMap((m) => [`Loading ${m[1]}…`, `Could not load ${m[1]}: {reason}`]),
  ];
}

/** checkReturned lists what stops a translator's file being used: phrases changed, broken placeholders, unclear marks. One it lacks is no problem: it shows in English. */
export function checkReturned(source: readonly Row[], returned: readonly Row[]): string[] {
  const lost = READ.filter((column) => !(column in (returned[0] ?? {})));
  if (lost.length > 0) return [`the columns ${lost.join(', ')} are missing`];
  const wanted = new Set(source.map((r) => r.english ?? ''));
  const seen = new Set<string>();
  const problems = returned.flatMap(({ english = '', automatic = '', correction = '', checked = '' }) => {
    if (!wanted.has(english)) return [`"${english}" is not in the English list: was the English changed?`];
    if (seen.has(english)) return [`"${english}" is there twice`];
    seen.add(english);
    const found: string[] = [];
    const keep = placeholders(english);
    for (const [name, text] of [['automatic translation', automatic], ['correction', correction]] as const) {
      if (text.trim() !== '' && placeholders(text).join() !== keep.join()) {
        found.push(`"${english}": the ${name} must keep ${keep.join(' ') || 'to words, with no {…}, <1> or $…$'}`);
      }
    }
    const mark = checked.trim().toLowerCase();
    if (!MARKS.includes(mark)) found.push(`"${english}": checked says "${checked}", not yes or no`);
    if (mark === 'yes' && automatic.trim() === '' && correction.trim() === '') found.push(`"${english}" is checked but has no translation`);
    return found;
  });
  return problems;
}

/** placeholders lists what a translation keeps as it is: formulas in $…$, marks around words (<1>…</1>) and {names}. */
function placeholders(text: string): string[] {
  return (text.match(/\$[^$]+\$|<\/?\d+>|\{[^}]*\}/g) ?? []).sort();
}
