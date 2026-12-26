/** The medals on a player's rating chart: where each goes on the drawn line and what it says. */
import { tr } from '@ttac/shared/i18n';
import type { PlayerResult } from '@ttac/shared/ratings';
import { editionName, resultText } from './results';

/** MedalMark is a medal's place on the chart, in the chart's units, and its words. */
export interface MedalMark {
  x: number;
  y: number;
  date: string;
  medal: NonNullable<PlayerResult['medal']>;
  /** The tournament and its edition, then the medal and the rank then. */
  lines: [string, string];
}

type Won = PlayerResult & { medal: NonNullable<PlayerResult['medal']>; finished: string };
type Point = { x: number; y: number };

/** medalsWon are the podiums of the leagues and cups the site shows, the first first; a ladder's round is not one. */
function medalsWon(results: readonly PlayerResult[]): Won[] {
  return results
    .filter((r): r is Won => r.medal !== null && r.finished !== null && r.shown && r.kind !== 'ladder')
    .sort((a, b) => a.finished.localeCompare(b.finished));
}

/** medalLines names the tournament's edition, then the medal and the rank then. */
function medalLines(r: Won): [string, string] {
  const won = resultText(r);
  return [`${r.tournament} ${editionName(r)}`, r.rank === null ? won : `${won} · ${tr('Rank #{rank}', { rank: r.rank })}`];
}

/** onLine is the point of a line at x, or its nearer end beyond it. The line has a point or more, from the left. */
function onLine(line: readonly Point[], x: number): Point {
  const next = line.findIndex((p) => p.x >= x);
  if (next === -1) return line[line.length - 1];
  if (next === 0) return line[0];
  const [a, b] = [line[next - 1], line[next]];
  return { x, y: a.y + ((b.y - a.y) * (x - a.x)) / (b.x - a.x) };
}

/** medalMarks places each medal on a drawn line, on the day its tournament finished; xOf places a day. */
export function medalMarks(results: readonly PlayerResult[], line: readonly Point[], xOf: (date: string) => number): MedalMark[] {
  if (line.length === 0) return [];
  return medalsWon(results).map((r) => ({ ...onLine(line, xOf(r.finished)), date: r.finished, medal: r.medal, lines: medalLines(r) }));
}

/** medalsSummary lists the medals for a reader who cannot see the chart; empty without any. */
export function medalsSummary(results: readonly PlayerResult[]): string {
  const won = medalsWon(results);
  return won.length === 0 ? '' : `${tr('Medals')}: ${won.map((r) => medalLines(r).join(': ')).join('; ')}`;
}
