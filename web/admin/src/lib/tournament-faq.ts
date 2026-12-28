/** The tournaments FAQ's own sections, as admin writes them: an address made from a title, and whether a section can be saved. */
import type { components } from '@ttac/shared/api';

export type FaqSection = components['schemas']['FaqSection'];

/** slugOf makes a section's address from its title: lower-case letters and digits, accents dropped, in words joined by -, at most 40 characters. */
export function slugOf(title: string): string {
  return title
    .normalize('NFD')
    .replace(/\p{M}/gu, '')
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .slice(0, 40)
    .replace(/^-+|-+$/g, '');
}

/** faqSavable says whether a section can be saved: an address, a title and a text, and for a saved one, a change to its title or text. */
export function faqSavable(draft: FaqSection, editing: FaqSection | null): boolean {
  const title = draft.title.trim();
  const body = draft.body.trim();
  if (title === '' || body === '' || draft.slug.trim() === '') return false;
  return editing === null || title !== editing.title || body !== editing.body.trim();
}
