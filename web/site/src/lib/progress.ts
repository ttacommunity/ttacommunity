/** How far CGE says a season, a stage or a group has got: CGE's own state and its games by state, in a line. */
import { tr } from '@ttac/shared/i18n';
import type { CGEProgress } from '@ttac/shared/ratings';
import { count, counted } from '@ttac/shared/numbers';
import type { StatusTone } from '@ttac/shared/status';

type Progress = CGEProgress;

/** stateLabel returns CGE's state as a label: its own word, with a capital. */
export function stateLabel(state: string): string {
  const words = state.replaceAll('_', ' ');
  return tr(words.charAt(0).toUpperCase() + words.slice(1));
}

/** stateTone returns the tone a state is drawn in: only one running stands out. */
export function stateTone(state: string): StatusTone {
  return state === 'running' ? 'good' : 'muted';
}

/** statusLine says a state (label) with p's games: how many, and by CGE's state when they are in more than one. */
export function statusLine(label: string, p: Progress): string {
  const by = [
    [p.finished, tr('{count} finished', { count: count(p.finished) })],
    [p.running, tr('{count} running', { count: count(p.running) })],
    [p.prepared, tr('{count} prepared', { count: count(p.prepared) })],
    [p.cancelled, tr('{count} cancelled', { count: count(p.cancelled) })],
  ] as const;
  const some = by.filter(([n]) => n > 0);
  const total = some.reduce((sum, [n]) => sum + n, 0);
  if (total === 0) return tr('{state}: no games yet.', { state: label });
  const games = counted(total, 'game');
  return some.length === 1 ? tr('{state}: {games}.', { state: label, games }) : tr('{state}: {games}: {parts}.', { state: label, games, parts: some.map(([, text]) => text).join(' · ') });
}

/** hasGroups says whether a stage has groups to show: somebody played in it, or its games are made. */
export function hasGroups({ players, progress: p }: { players: number; progress: Progress | null }): boolean {
  return players > 0 || (p !== null && p.finished + p.running + p.prepared > 0);
}

/** stageDetail returns what a stage's sheet says: how far CGE has got, what we hold of it, and its note. */
export function stageDetail(stage: { progress: Progress | null; first_game: string | null; last_game: string | null; games: number; players: number; note: string | null }): string[] {
  const lines: string[] = [];
  if (stage.progress !== null) lines.push(statusLine(stateLabel(stage.progress.state), stage.progress));
  if (stage.first_game !== null && stage.last_game !== null) {
    lines.push(tr('Played {dates} · {games} · {players}.', { dates: `${stage.first_game} – ${stage.last_game}`, games: counted(stage.games, 'game'), players: counted(stage.players, 'player') }));
  }
  if (stage.note !== null) lines.push(stage.note);
  return lines;
}

/** stageAt returns the stage (in word, the tournament's for one) something not finished is at, as "stage 3 of 8"; '' when finished or not numbered. */
export function stageAt(state: string | null, current: number | null, total: number | null, word = 'Stage'): string {
  return state === 'finished' || current === null || total === null ? '' : tr(`${word.toLowerCase()} {number} of {total}`, { number: current, total });
}

/** seasonStatus returns a season's state, with the stage (in the tournament's word) it is at until it finishes; '' when no sync has read it. */
export function seasonStatus(season: { progress: Progress | null; current_stage: number | null; stages_total: number | null }, stageWord: string): string {
  if (season.progress === null) return '';
  const at = stageAt(season.progress.state, season.current_stage, season.stages_total, stageWord);
  return at === '' ? stateLabel(season.progress.state) : `${stateLabel(season.progress.state)} · ${at}`;
}
