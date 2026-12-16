import { describe, expect, it } from 'vitest';
import { stepLine, syncStatus, type SyncState } from './sync-view';

const last = { started_at: '2026-12-15T01:00:00Z', finished_at: '2026-12-15T01:07:00Z', status: 'complete', step: null, log: '' } as const;

describe('stepLine', () => {
  it.each([
    ['a step that counts its way through shows how far', { number: 4, of: 5, name: 'Rating and publishing', done: 9, total: 31 }, 'Step 4 of 5: Rating and publishing · 29% complete'],
    ['a counted step not yet begun is at 0%', { number: 1, of: 5, name: 'Fetching from CGE', done: 0, total: 30 }, 'Step 1 of 5: Fetching from CGE · 0% complete'],
    ['a step that is one action shows no percentage', { number: 2, of: 5, name: 'Loading games', done: 0, total: 0 }, 'Step 2 of 5: Loading games'],
  ])('%s', (_, step, want) => {
    expect(stepLine(step)).toBe(want);
  });
});

describe('syncStatus', () => {
  it.each<[string, SyncState, string]>([
    ['a sync running', { running: true, last: { ...last, finished_at: null, status: 'running' } }, 'A sync is running'],
    ['the newest one completed', { running: false, last }, 'The last sync completed 15 Dec 2026, 01:07 (UTC)'],
    ['the newest one failed', { running: false, last: { ...last, status: 'failed' } }, 'The last sync failed 15 Dec 2026, 01:07 (UTC)'],
    ['one that was cut off', { running: false, last: { ...last, finished_at: null, status: 'running' } }, 'The last sync did not finish'],
    ['none yet', { running: false, last: null }, 'No sync has run yet'],
  ])('%s', (_, state, want) => {
    expect(syncStatus(state, 'UTC')).toBe(want);
  });
});
