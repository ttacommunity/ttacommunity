// What the footer says about the data: from the current run, as the engine recorded it, and the site's visits.
import { tr } from '@ttac/shared/i18n';
import type { Run, SiteVisits } from '@ttac/shared/ratings';
import { count } from '@ttac/shared/numbers';
import { formatInstant } from '@ttac/shared/time';
import { runYears } from './player-view';

/** runFacts returns the footer's text about a run and the site's visits, each part only when recorded, timed in timeZone. */
export function runFacts(run: Run, timeZone: string, visits?: SiteVisits | null): string {
  const parts: string[] = [];
  const years = runYears(run.first_game, run.last_game);
  if (run.games !== null) parts.push(tr('{count} games', { count: count(run.games) }));
  if (run.players !== null) parts.push(tr('{count} players', { count: count(run.players) }));
  if (visits) parts.push(tr('{visits} visits (last {days} days)', { visits: count(visits.visits), days: visits.days }));
  if (run.finished_at !== null) parts.push(tr('updated {date}', { date: formatInstant(run.finished_at, timeZone) }));
  const span = years ? ` (${years[0]}–${years[1]})` : '';
  return parts.length === 0 && span === '' ? '' : span + parts.map((p) => ` • ${p}`).join('');
}
