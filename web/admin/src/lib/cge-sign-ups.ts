/** The sign-ups read from CGE's API, as admin shows them: which tournaments a filter lists, a tournament's page address, which stages its page lists, and the words for CGE's states. */
import type { components } from '@ttac/shared/api';
import type { StatusTone } from '@ttac/shared/status';
import { formatInstant } from '@ttac/shared/time';

type Schemas = components['schemas'];
export type SignUps = Schemas['AdminCgeSignUps'];
export type SignUpTournament = Schemas['AdminCgeSignUpTournament'];
export type SignUpStages = Schemas['AdminCgeSignUpStages'];
export type SignUpStage = Schemas['AdminCgeSignUpStage'];
export type SignUpPlayer = Schemas['AdminCgeSignUpPlayer'];
export type TournamentState = Schemas['CgeTournamentState'];

/** The tournaments a list shows: those CGE has not finished ('current'), or those in one of CGE's states. */
export type TournamentFilter = 'current' | TournamentState;

/** CGE's states for a tournament, in the order a tournament passes through them, with their words. */
export const TOURNAMENT_STATES: { value: TournamentState; label: string }[] = [
  { value: 'preparing', label: 'Preparing' },
  { value: 'ready', label: 'Ready' },
  { value: 'running', label: 'Running' },
  { value: 'between_stages', label: 'Between stages' },
  { value: 'finished', label: 'Finished' },
];

/** tournamentStateLabel is CGE's state for a tournament in words. */
export function tournamentStateLabel(state: TournamentState): string {
  return TOURNAMENT_STATES.find((s) => s.value === state)?.label ?? state;
}

/** CGE's states for a stage in words, each with the tone its label is drawn in. */
export const STAGE_STATES: Record<SignUpStage['state'], { label: string; tone: StatusTone }> = {
  planned: { label: 'Planned', tone: 'muted' },
  preparing: { label: 'Preparing', tone: 'gold' },
  running: { label: 'Running', tone: 'good' },
  finished: { label: 'Finished', tone: 'muted' },
};

/** CGE's words for where a player stands in a stage. */
export const STATUS_LABELS: Record<SignUpPlayer['status'], string> = {
  invited: 'Invited',
  requested: 'Asked to join',
  joined: 'Joined',
  waiting: 'Waiting',
  declined: 'Declined',
  blocked: 'Blocked',
  not_participating: 'Not taking part',
};

/** tournamentFilters are the filters a list of tournaments offers: the unfinished ones first, then each of CGE's states a tournament is in. */
export function tournamentFilters(tournaments: readonly SignUpTournament[]): { value: TournamentFilter; label: string }[] {
  const states = TOURNAMENT_STATES.filter((s) => tournaments.some((t) => t.state === s.value));
  return [{ value: 'current', label: 'Not finished' }, ...states];
}

/** tournamentsShown returns the tournaments filter lists, in the order given. */
export function tournamentsShown(tournaments: readonly SignUpTournament[], filter: TournamentFilter): SignUpTournament[] {
  return tournaments.filter((t) => (filter === 'current' ? t.state !== 'finished' : t.state === filter));
}

/** stagesShown splits a tournament's stages into those its page lists, past planning, and how many CGE only plans. */
export function stagesShown(stages: readonly SignUpStage[]): { shown: SignUpStage[]; planned: number } {
  const shown = stages.filter((s) => s.state !== 'planned');
  return { shown, planned: stages.length - shown.length };
}

/** fetchesPast says whether a stage's row offers to read its players: a stage past planning whose players were never read. */
export function fetchesPast(stage: SignUpStage): boolean {
  return stage.state !== 'planned' && stage.players_read_at === undefined;
}

/** tournamentHref is the address of the page of one of CGE's tournaments. */
export function tournamentHref(cgeTournament: number): string {
  return `/sign-ups/?t=${cgeTournament}`;
}

/** tournamentParam reads CGE's id for a tournament from a page's address; null when it names none. */
export function tournamentParam(search: URLSearchParams): number | null {
  const t = search.get('t') ?? '';
  return /^[1-9][0-9]{0,8}$/.test(t) ? Number(t) : null;
}

/** fetchLine says in a line that a read is going, or when the newest of readAt was, in zone; before any, that nothing was read. */
export function fetchLine(running: boolean, readAt: readonly string[], zone: string): string {
  if (running) return 'Reading from CGE…';
  const newest = [...readAt].sort().at(-1);
  return newest === undefined ? 'Nothing has been read from CGE yet' : `Last read ${formatInstant(newest, zone)}`;
}
