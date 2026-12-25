import { describe, expect, it } from 'vitest';
import { GET, getStaticPaths } from '../pages/i18n/[file]';
import { LANGUAGES } from './languages';
import { phrasesFile, phrasesOf, phrasesScript, translatorFor } from './phrases';

const translated = LANGUAGES.filter((l) => l.path !== 'en').map((l) => l.code);

describe('phrasesOf', () => {
  it.each(translated)('has phrases for %s', (code) => {
    expect(Object.keys(phrasesOf(code)).length).toBeGreaterThan(0);
  });
  it('has none for English, which is written as it is', () => {
    expect(translatorFor('en')('Close')).toBe('Close');
  });
});

describe('phrasesScript', () => {
  it.each(translated)("gives the page %s's phrases", (code) => {
    const page: { ttacPhrases?: unknown } = {};
    new Function('globalThis', phrasesScript(code))(page);
    expect(page.ttacPhrases).toEqual(phrasesOf(code));
  });
});

describe('the phrase files', () => {
  it('are built one a translated language, at the name its pages ask for', async () => {
    const files = (await getStaticPaths()).map((p) => p.params.file);
    expect(files).toEqual(await Promise.all(translated.map(phrasesFile)));
    expect(new Set(files).size).toBe(translated.length);
  });
  it('hold the script', async () => {
    const answer = await GET({ props: { code: 'fr' } } as Parameters<typeof GET>[0]);
    expect(await answer.text()).toBe(phrasesScript('fr'));
  });
});
