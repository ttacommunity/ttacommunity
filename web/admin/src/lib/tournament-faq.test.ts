import { describe, expect, it } from 'vitest';
import { faqSavable, slugOf } from './tournament-faq';

describe('slugOf', () => {
  it.each([
    ['Swiss rounds', 'swiss-rounds'],
    ['  Byes & forfeits! ', 'byes-forfeits'],
    ['Résultats et classement', 'resultats-et-classement'],
    ['Tie-breaks: Buchholz', 'tie-breaks-buchholz'],
    ['A'.repeat(50), 'a'.repeat(40)],
    ['!!!', ''],
  ])('makes an address of %j', (title, want) => {
    expect(slugOf(title)).toBe(want);
  });
});

describe('faqSavable', () => {
  const saved = { slug: 'byes', title: 'Byes', body: 'A bye scores a win.' };
  it.each([
    ['a new section with everything', { slug: 'byes', title: 'Byes', body: 'x' }, null, true],
    ['a new section with no address', { slug: '', title: 'Byes', body: 'x' }, null, false],
    ['a new section with no title', { slug: 'byes', title: ' ', body: 'x' }, null, false],
    ['a new section with no text', { slug: 'byes', title: 'Byes', body: '\n' }, null, false],
    ['a change', { ...saved, body: 'A bye scores half.' }, saved, true],
    ['no change', { ...saved, title: 'Byes ' }, saved, false],
  ])('%s', (_name, draft, editing, want) => {
    expect(faqSavable(draft, editing)).toBe(want);
  });
});
