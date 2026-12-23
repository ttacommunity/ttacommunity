import { describe, expect, it } from 'vitest';
import { checkReturned, checkSource, parseCsv, phrasesIn, phrasesUsed, renderCsv } from './translations';

describe('parseCsv', () => {
  it.each([
    ['commas', 'a,b\n1,2\n'],
    ['the semicolons Excel writes in much of Europe', 'a;b\n1;2\n'],
    ['tabs', 'a\tb\n1\t2\n'],
    ["Excel's byte order mark and line ends", '﻿a,b\r\n1,2\r\n'],
    ['no line end after the last row', 'a,b\n1,2'],
    ['blank rows', 'a,b\n1,2\n,\n\n'],
  ])('reads %s', (_, text) => {
    expect(parseCsv(text)).toEqual([{ a: '1', b: '2' }]);
  });

  it('reads back what renderCsv wrote: quotes, separators and line breaks in a cell', () => {
    const rows = [{ english: 'Say "hi", then; go\nhome', notes: '' }];
    expect(parseCsv(renderCsv(['english', 'notes'], rows))).toEqual(rows);
  });
});

describe('checkSource', () => {
  it.each([
    ['a phrase listed twice', ['Save', 'Save'], '"Save" is listed twice'],
    ['a cell a spreadsheet would read as a formula', ['+ Division'], '"+ Division" starts with "+"'],
    ['a placeholder that says nothing', ['{value} won'], '"{value} won" has a placeholder without a meaning'],
  ])('refuses %s', (_, phrases, problem) => {
    expect(checkSource(phrases.map((english) => ({ english }))).join('\n')).toContain(problem);
  });

  it('accepts distinct phrases', () => {
    expect(checkSource([{ english: 'Save' }, { english: '{player} won' }])).toEqual([]);
  });
});

describe('checkReturned', () => {
  const source = [{ english: 'Save' }, { english: '{player} won' }];
  const save = { english: 'Save', automatic: 'Speichern', correction: '', checked: 'yes' };
  const won = { english: '{player} won', automatic: '{player} hat gewonnen', correction: '', checked: '' };

  it('accepts a file with every phrase, in any order', () => {
    expect(checkReturned(source, [won, save])).toEqual([]);
  });

  it.each([
    ['changed English', [save, { ...won, english: '{player} wins' }], '"{player} wins" is not in the English list'],
    ['a phrase twice', [save, won, won], '"{player} won" is there twice'],
    ['a translated placeholder', [save, { ...won, correction: '{spieler} hat gewonnen' }], '"{player} won": the correction must keep {player}'],
    ['a lost placeholder in the automatic translation', [save, { ...won, automatic: 'hat gewonnen' }], '"{player} won": the automatic translation must keep {player}'],
    ['a checked phrase with no translation', [{ ...save, automatic: '' }, won], '"Save" is checked but has no translation'],
    ['an unclear mark', [{ ...save, checked: 'maybe' }, won], '"Save": checked says "maybe"'],
  ])('refuses %s', (_, returned, problem) => {
    expect(checkReturned(source, returned).join('\n')).toContain(problem);
  });

  it.each([
    ['a lost mark around words', 'See the <1>guide</1>', 'Siehe den Leitfaden', '</1> <1>'],
    ['a changed formula', 'It starts at $\\mu = 1500$', 'Er beginnt bei $\\mu = 1.500$', '$\\mu = 1500$'],
  ])('refuses %s', (_, english, automatic, kept) => {
    const problems = checkReturned([{ english }], [{ english, automatic, correction: '', checked: '' }]);
    expect(problems).toEqual([`"${english}": the automatic translation must keep ${kept}`]);
  });

  it('accepts formulas and marks moved within the sentence', () => {
    const row = { english: 'At $\\frac{a}{b}$, see <1>this</1>', automatic: '<1>Dies</1> bei $\\frac{a}{b}$', correction: '', checked: 'yes' };
    expect(checkReturned([{ english: row.english }], [row])).toEqual([]);
  });

  it('refuses a file whose columns were renamed or removed', () => {
    expect(checkReturned(source, [{ english: 'Save', deutsch: 'Speichern' }])).toEqual(['the columns automatic, correction, checked are missing']);
  });
});

describe('checkReturned, on a file without a newer phrase', () => {
  it('accepts it: the phrase shows in English', () => {
    const rows = [{ english: 'Save', automatic: 'Speichern', correction: '', checked: '' }];
    expect(checkReturned([{ english: 'Save' }, { english: 'Close' }], rows)).toEqual([]);
  });
});

describe('phrasesIn', () => {
  it.each([
    ["a translator's correction", 'Ferme,Fermer', 'Fermer'],
    ['the automatic translation when there is no correction', 'Fermer,', 'Fermer'],
  ])('takes %s', (_, cells, want) => {
    expect(phrasesIn([`english,automatic,correction\nClose,${cells}\n`])).toEqual({ Close: want });
  });
});

describe('phrasesUsed', () => {
  it.each([
    ['a call', "<b>{tr('Close')}</b>", ['Close']],
    ['a call with values', "tr('Page {page}', { page })", ['Page {page}']],
    ['a quote inside', `tr("a player's name") + tr('it\\'s')`, ["a player's name", "it's"]],
    ['both sides of a choice', "tr(shown ? 'Hide' : 'Reveal')", ['Hide', 'Reveal']],
    ['a choice made by comparing words', "tr(way === 'up' ? 'Up' : 'Down', { n })", ['Up', 'Down']],
    ['a sentence with marks', '<Tr\n  text="See the <1>guide</1>"\n/>', ['See the <1>guide</1>']],
    ['an & as JSX writes it', '<Tr text="Sign-in &amp; details" />', ['Sign-in & details']],
    ['title and description of a page', '<SiteLayout title="News | Ages" description="What is new.">', ['News | Ages', 'What is new.']],
    ['no title of a page kept in English', '<SiteLayout translated={false} title="Terms">', []],
    ['both sides of a choice of sentences', "<Tr\n  text={n === 1 ? 'One <1>game</1>' : 'Many <1>games</1>'}\n  parts={p}\n/>", ['One <1>game</1>', 'Many <1>games</1>']],
    ['a word counted', "counted(n, 'game')", ['{count} game', '{count} games']],
    ['a word counted, its plural given', "counted(n, 'entry', 'entries')", ['{count} entry', '{count} entries']],
    ['what is loading', '<Waiting load={load} what="the games" />', ['Loading the games…', 'Could not load the games: {reason}']],
    ['nothing in a phrase made as it runs', 'tr(name) + tr(`Loading ${what}`)', []],
    ['nothing in another function', "str('Close')", []],
  ])('finds %s', (_, source, want) => {
    expect(phrasesUsed(source)).toEqual(want);
  });
});
