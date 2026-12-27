/** Admin's Feedback tab: how players' feedback is named and shown in its table. */
import type { components } from '@ttac/shared/api';
import type { StatusTone } from '@ttac/shared/status';

export type AdminFeedback = components['schemas']['AdminFeedback'];

/** FEEDBACK_KINDS names each kind of feedback. */
export const FEEDBACK_KINDS: Record<AdminFeedback['kind'], string> = { problem: 'Problem', feedback: 'Feedback' };

/** FEEDBACK_STATES names each state and the tone it is shown in: open wants attention, backlogged is kept for later. */
export const FEEDBACK_STATES: Record<AdminFeedback['state'], { label: string; tone: StatusTone }> = {
  open: { label: 'Open', tone: 'warn' },
  backlogged: { label: 'Backlogged', tone: 'gold' },
  actioned: { label: 'Actioned', tone: 'good' },
  denied: { label: 'Denied', tone: 'muted' },
};

// About a table row's worth of text.
const PREVIEW = 115;

/** feedbackPage is the address on the site at siteUrl of the page feedback came from, or null for none. */
export function feedbackPage(siteUrl: string, page: string): string | null {
  return page === '' ? null : `${siteUrl.replace(/\/+$/, '')}${page}`;
}

/** feedbackSection is the root page of the page feedback came from, as the table shows it (/ratings/ for /ratings/player/?name=x), or '' for none. */
export function feedbackSection(page: string): string {
  if (page === '') return '';
  const first = page.split(/[?#]/)[0].split('/').find((part) => part !== '');
  return first === undefined ? '/' : `/${first}/`;
}

/** feedbackPreview is a message as the table shows it: its first line, cut at a word to about a row's length, with … when something is left out. */
export function feedbackPreview(message: string): string {
  const [first, ...rest] = message.trim().split('\n');
  let line = first.trim();
  let cut = rest.length > 0;
  if (line.length > PREVIEW) {
    const at = line.lastIndexOf(' ', PREVIEW);
    line = line.slice(0, at > 0 ? at : PREVIEW);
    cut = true;
  }
  return cut ? `${line}…` : line;
}
