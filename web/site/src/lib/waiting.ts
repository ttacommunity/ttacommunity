/** What a page says while its data loads, or when it cannot: the same words everywhere. */
import { tr } from '@ttac/shared/i18n';

/** A load's state as the pages keep it; message is set on an error. */
export type LoadState = { kind: string; message?: string };

/** waitingText returns "Loading {what}…", "Could not load {what}: {why}", or null once loaded. */
export function waitingText(load: LoadState, what: string): string | null {
  if (load.kind === 'loading') return tr(`Loading ${what}…`);
  if (load.kind === 'error') return tr(`Could not load ${what}: {reason}`, { reason: tr(load.message ?? 'Unknown error') });
  return null;
}
