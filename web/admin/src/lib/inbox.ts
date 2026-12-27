/** Admin's inbox: what waits for an admin or organiser, each kind named and leading to the tab where it is dealt with. */
import type { components } from '@ttac/shared/api';
import type { WaitingEntry } from '@ttac/shared/AccountMenu';
import type { TabKey } from './admin-tabs';

export type AdminInbox = components['schemas']['AdminInbox'];
type Kind = components['schemas']['AdminInboxItem']['kind'];

/** INBOX_CHANGED is the window event a page sends once it has dealt with something waiting, so the inbox is asked again. */
export const INBOX_CHANGED = 'ttac:inbox-changed';

const KINDS: Record<Kind, { label: string; tab: TabKey }> = {
  feedback: { label: 'Feedback', tab: 'feedback' },
  pulse_pact_reports: { label: 'Pulse pact reports', tab: 'pulse' },
};

/** inboxWaiting is what the inbox shows: each kind with something open, named, with its count and its tab's address, and how many wait in all. */
export function inboxWaiting(inbox: AdminInbox): { entries: WaitingEntry[]; total: number } {
  const entries = inbox.items.map((i) => ({ label: KINDS[i.kind].label, href: `/#${KINDS[i.kind].tab}`, count: i.count }));
  return { entries, total: entries.reduce((n, e) => n + e.count, 0) };
}
