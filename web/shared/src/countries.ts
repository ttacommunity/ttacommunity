/** Naming countries: each two-letter code in the page's language, for pickers and for showing a country kept. */
import { pageLanguage } from './i18n';

/** Country is a country by its two-letter code, with its name. */
export type Country = { code: string; name: string };

/** regionNames names regions in the page's language, or is null where the browser cannot. */
export function regionNames(): Intl.DisplayNames | null {
  try {
    return new Intl.DisplayNames([pageLanguage()], { type: 'region' });
  } catch {
    return null;
  }
}

/** countryName is code's name, or the code itself where there is none. */
export function countryName(code: string, names: Intl.DisplayNames | null = regionNames()): string {
  try {
    return names?.of(code) ?? code;
  } catch {
    return code;
  }
}

/** countryNames names each code (the code itself where there is no name), sorted by name. */
export function countryNames(codes: readonly string[], names: Intl.DisplayNames | null = regionNames()): Country[] {
  return codes.map((code) => ({ code, name: countryName(code, names) })).sort((a, b) => a.name.localeCompare(b.name, pageLanguage()));
}
