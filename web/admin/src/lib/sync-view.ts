/** How admin words where a sync with CGE's API is: its step, how far through it, and how the newest one ended. */
import type { components } from '@ttac/shared/api';
import { formatInstant } from '@ttac/shared/time';

export type SyncState = components['schemas']['SyncState'];
type SyncStep = NonNullable<NonNullable<SyncState['last']>['step']>;

/** stepLine says the step a sync is on: "Step 4 of 5: Rating and publishing · 29% complete", the percentage only for a step that counts its way through. */
export function stepLine(step: SyncStep): string {
  const where = `Step ${step.number} of ${step.of}: ${step.name}`;
  return step.total > 0 ? `${where} · ${Math.floor((100 * step.done) / step.total)}% complete` : where;
}

/** syncStatus says in a line whether a sync is running, or how and when the newest one ended, in zone; before any sync, that none has run. */
export function syncStatus(state: SyncState, zone: string): string {
  if (state.running) return 'A sync is running';
  const last = state.last;
  if (last === null) return 'No sync has run yet';
  if (last.finished_at === null) return 'The last sync did not finish';
  return `The last sync ${last.status === 'complete' ? 'completed' : 'failed'} ${formatInstant(last.finished_at, zone)}`;
}
