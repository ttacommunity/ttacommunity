/** The sites' text in the reader's language. A phrase is named by its English, which is shown where it has no translation. */

/** Phrases are a language's translations, by their English. */
export type Phrases = Readonly<Record<string, string>>;
/** Values fill a phrase's {names}. */
export type Values = Readonly<Record<string, string | number>>;
/** Translate writes a phrase, given in English, with its values. */
export type Translate = (english: string, values?: Values) => string;

/** pagePhrases are the page's translations: a translated page loads them before its islands; none on an English page. */
function pagePhrases(): Phrases {
  return (globalThis as { ttacPhrases?: Phrases }).ttacPhrases ?? {};
}

/** translator returns a Translate that reads phrases. */
export function translator(phrases: Phrases): Translate {
  return (english, values = {}) => {
    const text = (Object.hasOwn(phrases, english) && phrases[english]) || english;
    return text.replace(/\{(\w+)\}/g, (all, name: string) => (Object.hasOwn(values, name) ? String(values[name]) : all));
  };
}

/** tr writes a phrase in the page's language, in the browser. An Astro file has no page yet: it uses its language's translator. */
export const tr: Translate = (english, values) => translator(pagePhrases())(english, values);

/** pageLanguage is the page's language, such as "fr"; English where there is no page. */
export function pageLanguage(): string {
  return (typeof document === 'undefined' ? '' : document.documentElement.lang) || 'en';
}

/** dateLocale is how the page writes dates: day first in English. */
export function dateLocale(): string {
  const language = pageLanguage();
  return language === 'en' ? 'en-GB' : language;
}

/** Piece is a part of a phrase: text, a {value}, or what a mark such as <1>…</1> is around. */
export type Piece = string | { value: string } | { mark: number; inside: Piece[] };

/** pieces reads a phrase's marks and {values}; a mark that is never closed stays as text. */
export function pieces(text: string): Piece[] {
  return text
    .split(/(<(\d+)>[\s\S]*?<\/\2>|\{\w+\})/)
    .filter((_, i) => i % 3 !== 2)
    .filter((part) => part !== undefined && part !== '')
    .map((part) => {
      const marked = /^<(\d+)>([\s\S]*)<\/\1>$/.exec(part);
      if (marked !== null) return { mark: Number(marked[1]), inside: pieces(marked[2] ?? '') };
      const value = /^\{(\w+)\}$/.exec(part);
      return value === null ? part : { value: value[1] ?? '' };
    });
}
