/** Feedback from a signed-in player: sending it to the api, or writing it to support by email instead. */
import { tr } from '@ttac/shared/i18n';
import type { components } from '@ttac/shared/api';
import type { StatusTone } from '@ttac/shared/status';
import { englishPath } from './languages';
import { readError } from './pulse';

/** FeedbackKind is what is sent: a problem with the site, or feedback. */
export type FeedbackKind = 'problem' | 'feedback';

/** SUPPORT is the address players write to. */
export const SUPPORT = 'support@ttacommunity.org';

/** sendFeedback sends message of kind from page (a path on the site) for the signed-in player; it throws the api's reason when refused. */
export async function sendFeedback(apiUrl: string, kind: FeedbackKind, message: string, page: string): Promise<void> {
  const res = await fetch(`${apiUrl}/v1/me/feedback`, {
    method: 'POST',
    credentials: 'include',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ kind, message, page }),
  });
  if (!res.ok) throw new Error(await readError(res));
}

/** feedbackMailto is an email to support of kind from page, holding message when one is typed, for the player's own email app. */
export function feedbackMailto(kind: FeedbackKind, message: string, page: string): string {
  // The subject is for us, who read English, as the translation reports' is.
  const subject = `${kind === 'problem' ? 'Problem' : 'Feedback'} on ${page}`;
  const body = message === '' ? '' : `&body=${encodeURIComponent(message.replace(/\r?\n/g, '\r\n'))}`;
  return `mailto:${SUPPORT}?subject=${encodeURIComponent(subject)}${body}`;
}

/** MyFeedback is feedback the player sent, as the api gives it back. */
export type MyFeedback = components['schemas']['MyDataFeedback'];

/** FEEDBACK_STATES names how feedback stands, as the player reads it; a new state in the api's types will not compile until it is here. */
export const FEEDBACK_STATES: Record<MyFeedback['state'], string> = {
  open: tr('Open'),
  backlogged: tr('Backlogged'),
  actioned: tr('Actioned'),
  denied: tr('Denied'),
};

/** FEEDBACK_TONES is the tone each state is shown in: open waits, backlogged is kept for later, actioned is done. */
export const FEEDBACK_TONES: Record<MyFeedback['state'], StatusTone> = { open: 'warn', backlogged: 'gold', actioned: 'good', denied: 'muted' };

/** fetchMyFeedback is the feedback the signed-in player sent, newest first; it throws the api's reason when refused. */
export async function fetchMyFeedback(apiUrl: string): Promise<MyFeedback[]> {
  const res = await fetch(`${apiUrl}/v1/me/feedback`, { credentials: 'include' });
  if (!res.ok) throw new Error(await readError(res));
  return ((await res.json()) as { items: MyFeedback[] }).items;
}

/** followUpMailto is an email to support following up feedback, named by its number, the day it was sent (UTC) and its page. */
export function followUpMailto(f: Pick<MyFeedback, 'id' | 'kind' | 'page' | 'sent_at'>): string {
  const subject = `Follow-up on ${f.kind} #${f.id} sent ${f.sent_at.slice(0, 10)}${f.page === '' ? '' : ` from ${f.page}`}`;
  return `mailto:${SUPPORT}?subject=${encodeURIComponent(subject)}`;
}

/** pageCameFrom is the page feedback is sent with: back, the page the account page was opened from (already checked by backPath), in English; '' for none. */
export function pageCameFrom(back: string | null): string {
  return back === null ? '' : englishPath(back);
}
