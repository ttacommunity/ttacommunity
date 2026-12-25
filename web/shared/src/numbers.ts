// How the sites write numbers.
import { pageLanguage, tr } from './i18n';

/** numberLocale is how a page writes numbers: as the browser does in English, else as its language does. */
export function numberLocale(): string | undefined {
  const language = pageLanguage();
  return language === 'en' ? undefined : language;
}

/** count writes a whole number with the locale's thousands separators; locale defaults to the page's. */
export function count(n: number, locale = numberLocale()): string {
  return n.toLocaleString(locale);
}

/** score writes a game score: whole without decimals, else to one place. */
export function score(n: number): string {
  return Number.isInteger(n) ? String(n) : n.toFixed(1);
}

/** signed writes value to decimals places with a sign, and zero (unsigned by default) when it rounds to zero: "+2.1", "-3.0", "0.0". */
export function signed(value: number, decimals: number, zero?: string): string {
  const size = Math.abs(value).toFixed(decimals);
  if (Number(size) === 0) return zero ?? size;
  return value > 0 ? `+${size}` : `-${size}`;
}

/** plural returns one for exactly 1, else many (one with an s by default). */
export function plural(n: number, one: string, many = `${one}s`): string {
  return n === 1 ? one : many;
}

/** counted writes n, as count does, then its word: "1 entry", "3 entries"; the English lists hold both, as "{count} entry". */
export function counted(n: number, one: string, many = `${one}s`, locale?: string): string {
  return tr(`{count} ${plural(n, one, many)}`, { count: count(n, locale) });
}

/** ordinal writes a place, in English "1st", "2nd", "3rd", "4th", "11th", "21st", else as the page's language does. */
export function ordinal(n: number): string {
  const language = pageLanguage();
  if (language === 'fr') return n === 1 ? '1er' : `${n}e`;
  if (language.startsWith('zh')) return `第 ${n}`;
  const teen = n % 100 >= 11 && n % 100 <= 13;
  const suffix = teen ? 'th' : (['th', 'st', 'nd', 'rd'][n % 10] ?? 'th');
  return `${n}${suffix}`;
}

const UNITS = ['B', 'kB', 'MB', 'GB', 'TB'];

/** sizeText writes bytes in the largest unit under a thousand ("4.0 GB"), '' for a size not known yet. */
export function sizeText(bytes: number | undefined): string {
  if (bytes === undefined) return '';
  if (bytes === 0) return '0 B';
  const unit = Math.min(Math.floor(Math.log10(bytes) / 3), UNITS.length - 1);
  return unit === 0 ? `${bytes} B` : `${(bytes / 1000 ** unit).toFixed(1)} ${UNITS[unit]}`;
}
