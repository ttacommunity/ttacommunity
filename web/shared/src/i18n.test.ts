import { afterEach, describe, expect, it, vi } from 'vitest';
import { pieces, tr, translator } from './i18n';

afterEach(() => vi.unstubAllGlobals());

describe('translator', () => {
  const say = translator({ 'Page {page} of {pages}': 'Page {page} sur {pages}', Empty: '' });
  it.each([
    ['a phrase it has, its values filled in', 'Page {page} of {pages}', { page: 2, pages: 9 }, 'Page 2 sur 9'],
    ['a phrase it lacks, in English', 'Last {day}', { day: 'Monday' }, 'Last Monday'],
    ['a phrase not translated yet, in English', 'Empty', {}, 'Empty'],
    ['a name no value was given for, left as it is', 'By {name}', {}, 'By {name}'],
    ['a value that looks like a placeholder, as text', 'By {name}', { name: '{page}', page: 1 }, 'By {page}'],
    ['a word every object has', 'constructor', {}, 'constructor'],
  ])('writes %s', (_, english, values, want) => {
    expect(say(english, values)).toBe(want);
  });
});

describe('tr', () => {
  it('writes English on a page without phrases', () => {
    expect(tr('Close')).toBe('Close');
  });
  it("writes the page's phrases", () => {
    vi.stubGlobal('ttacPhrases', { Close: 'Fermer' });
    expect(tr('Close')).toBe('Fermer');
  });
});

describe('pieces', () => {
  it.each([
    ['plain text', 'Close', ['Close']],
    ['a mark around words', 'See the <1>guide</1>.', ['See the ', { mark: 1, inside: ['guide'] }, '.']],
    ['a mark inside another', '<1>Rating <2>C</2></1>', [{ mark: 1, inside: ['Rating ', { mark: 2, inside: ['C'] }] }]],
    ['marks in another order', '<2>b</2><1>a</1>', [{ mark: 2, inside: ['b'] }, { mark: 1, inside: ['a'] }]],
    ['a mark around nothing', 'Data<1></1>.', ['Data', { mark: 1, inside: [] }, '.']],
    ['a value', 'Run {run}!', ['Run ', { value: 'run' }, '!']],
    ['a mark never closed, as text', 'a <1>b', ['a <1>b']],
  ])('reads %s', (_, text, want) => {
    expect(pieces(text)).toEqual(want);
  });
});
