/** How the admin page reads a rating run's progress line from the engine. */
import type { StatusTone } from '@ttac/shared/status';
import { count, sizeText } from '@ttac/shared/numbers';
import type { components } from '@ttac/shared/api';

/** Progress is one engine step line, "[done/total] label | elapsed 2m00s | eta 1h03m00s". */
export type Progress = { done: number; total: number; label: string; elapsed: string; eta: string };

const STEP = /^\[(\d+)\/(\d+)\] (.*?) \| elapsed (\S+) \| eta (\S+)$/;

/** parseProgress reads a step line, with eta '' while unknown, or returns null for any other line. */
export function parseProgress(line: string): Progress | null {
  const m = STEP.exec(line.trim());
  if (m === null) return null;
  const [done, total] = [Number(m[1]), Number(m[2])];
  if (total < 1 || done > total) return null;
  return { done, total, label: m[3], elapsed: m[4], eta: m[5] === '?' ? '' : m[5] };
}

type RunState = { status: string; current: boolean; protected: boolean; deleting: boolean };

/** canDelete says whether a run offers Delete: not protected, not on the site, not going, not already being deleted. */
export function canDelete(run: RunState): boolean {
  return !run.protected && !run.current && !run.deleting && run.status !== 'running';
}

/** runSize writes one of a run's sizes (its rows, or what it takes on disk), or '' while it is going, as they
 * are recorded only when it ends. */
export function runSize(status: string, bytes: number): string {
  return sizeText(status === 'running' ? undefined : bytes);
}

/** keepPolling says whether the runs may change without the admin: one is going or being deleted, or a run
 * just started is awaited until waitingUntil (ms since the epoch, as now). */
export function keepPolling(runs: { status: string; deleting: boolean }[], waitingUntil: number, now: number): boolean {
  return now < waitingUntil || runs.some((r) => r.status === 'running' || r.deleting);
}

/** awaitStartedRun gives when to stop waiting for a run started at now to appear: its engine takes a while to connect. */
export function awaitStartedRun(now: number): number {
  return now + 3 * 60 * 1000;
}

type Run = { id: number; ranking?: string; status: 'running' | 'complete' | 'failed'; current: boolean; deleting: boolean };
const STATES: Record<Run['status'], string> = { running: 'Running', complete: 'Complete', failed: 'Failed' };

/** runLabel names a run's state: on the site, being deleted, else running, complete or failed. */
export function runLabel(run: Run): string {
  if (run.current) return 'On the site';
  return run.deleting ? 'Deleting…' : STATES[run.status];
}

/** runTone is the tone of a run's state: the one on the site gold, running warn, complete good, failed bad, and muted while it is deleted. */
export function runTone(run: Run): StatusTone {
  if (run.current) return 'gold';
  if (run.deleting) return 'muted';
  return run.status === 'running' ? 'warn' : run.status === 'complete' ? 'good' : 'bad';
}

/** publishVerb says what publishing run does: roll back to an earlier run than the one shown, else publish. */
export function publishVerb(runs: readonly Run[], run: Run): 'Publish' | 'Roll back to' {
  const current = runs.find((r) => r.current && r.ranking === run.ranking);
  return current !== undefined && current.id > run.id ? 'Roll back to' : 'Publish';
}

/** shownRuns returns the latest n runs, or all of them when asked. */
export function shownRuns<T>(runs: readonly T[], all: boolean, n: number): T[] {
  return all ? [...runs] : runs.slice(0, n);
}

/** runGoing says whether a run is going. */
export function runGoing(runs: readonly { status: string }[]): boolean {
  return runs.some((r) => r.status === 'running');
}

type Changes = { run: number; against: number; new: number; gone: number; moved_1: number; moved_10: number; moved_50: number; moved_100: number; biggest: { change: number }[] };

/** A threshold someone's rating moved past, and how many did. */
export type Threshold = { points: number; count: number };

/** changesSummary says what a comparison shows: one line when no rating or player changed, else the move
 * thresholds someone crossed, each with how many did. */
export function changesSummary(c: Changes): { same: true; line: string } | { same: false; thresholds: Threshold[] } {
  if (c.new === 0 && c.gone === 0 && c.moved_1 === 0 && c.biggest.length === 0) {
    return { same: true, line: `Run ${c.run} rates everyone as run ${c.against} did` };
  }
  const counts: Threshold[] = [
    { points: 1, count: c.moved_1 },
    { points: 10, count: c.moved_10 },
    { points: 50, count: c.moved_50 },
    { points: 100, count: c.moved_100 },
  ];
  return { same: false, thresholds: counts.filter((t) => t.count > 0) };
}

type Section = components['schemas']['RunChangeSection'];
type Row = components['schemas']['RunChange'];
type Compared = Changes & { sections: Section[] };

/** A tab of the changes sheet: the summary, ratings, or a section. */
export type ChangesTab = 'summary' | 'ratings' | Section['section'];

const SECTION_NAMES: Record<Section['section'], string> = { counts: 'Counts', results: 'Tournament results', titles: 'Titles', community_leaderboard: 'Community leaderboard', records: 'Records' };

function changes(n: number): string {
  return `${count(n)} change${n === 1 ? '' : 's'}`;
}

/** changesTabs names the sheet's tabs: the summary, ratings, then each section, with its count when it has changes. */
export function changesTabs(c: Compared): { value: ChangesTab; label: string }[] {
  return [
    { value: 'summary', label: 'Summary' },
    { value: 'ratings', label: 'Ratings' },
    ...c.sections.map((s) => ({ value: s.section, label: s.total === 0 ? SECTION_NAMES[s.section] : `${SECTION_NAMES[s.section]} (${count(s.total)})` })),
  ];
}

/** ratingsLine says in a few words how ratings moved, or that they did not. */
function ratingsLine(c: Changes): { changed: boolean; line: string } {
  if (changesSummary(c).same) return { changed: false, line: 'No changes' };
  const parts = [
    c.moved_1 > 0 ? `${count(c.moved_1)} moved more than 1 point` : '',
    c.new > 0 ? `${count(c.new)} new` : '',
    c.gone > 0 ? `${count(c.gone)} gone` : '',
  ].filter((p) => p !== '');
  return { changed: true, line: parts.length === 0 ? 'Moved less than 1 point' : parts.join(', ') };
}

/** summaryLines gives the summary one line for each tab after it: its name, whether it has changes to open, and how many. */
export function summaryLines(c: Compared): { tab: ChangesTab; name: string; changed: boolean; line: string }[] {
  return [
    { tab: 'ratings', name: 'Ratings', ...ratingsLine(c) },
    ...c.sections.map((s) => ({ tab: s.section, name: SECTION_NAMES[s.section], changed: s.total > 0, line: s.total === 0 ? 'No changes' : changes(s.total) })),
  ];
}

/** sectionView is a section's tab: one line when it has no changes, else its rows, how many more there are, and
 * whether any row is a player's. */
export function sectionView(s: Section): { none: true; line: string } | { none: false; caption: string; rows: Row[]; more: number; players: boolean } {
  if (s.total === 0) return { none: true, line: 'No changes.' };
  return {
    none: false,
    caption: `${SECTION_NAMES[s.section]}: ${changes(s.total)}`,
    rows: s.rows,
    more: s.total - s.rows.length,
    players: s.rows.some((r) => r.player !== undefined),
  };
}
