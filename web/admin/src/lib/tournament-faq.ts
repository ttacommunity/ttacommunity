/** The tournaments FAQ's own sections, as admin writes them: whether a section can be saved. */
import type { components } from '@ttac/shared/api';

export type FaqSection = components['schemas']['FaqSection'];

/** faqSavable says whether a section can be saved: an address, a title and a text, and for a saved one, a change to its title or text. */
export function faqSavable(draft: FaqSection, editing: FaqSection | null): boolean {
  const title = draft.title.trim();
  const body = draft.body.trim();
  if (title === '' || body === '' || draft.slug.trim() === '') return false;
  return editing === null || title !== editing.title || body !== editing.body.trim();
}
