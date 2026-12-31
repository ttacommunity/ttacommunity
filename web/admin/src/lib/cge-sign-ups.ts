/** The sign-ups read from CGE's API, as admin shows them: which tournaments a filter lists and in what order, a tournament's page address, which stages its page lists, and the words for CGE's states. */
import type { components } from '@ttac/shared/api';
import type { SortColumns } from '@ttac/shared/sort';
import type { StatusTone } from '@ttac/shared/status';
import { formatInstant } from '@ttac/shared/time';
import { playerNotes } from './seeding';

type Schemas = components['schemas'];
export type SignUps = Schemas['AdminCgeSignUps'];
export type SignUpTournament = Schemas['AdminCgeSignUpTournament'];
export type SignUpStages = Schemas['AdminCgeSignUpStages'];
export type SignUpStage = Schemas['AdminCgeSignUpStage'];
export type SignUpPlayer = Schemas['AdminCgeSignUpPlayer'];
export type StagePlayers = Schemas['AdminCgeSignUpPlayers'];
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

/** finishedAt is when the last of a tournament's stages to finish did, as a number to order by; null when none has. */
function finishedAt(t: SignUpTournament): number | null {
  return t.last_finished_at === undefined ? null : Date.parse(t.last_finished_at);
}

/** inOrder is the list's own order: by CGE's state, those taking players first, then the latest to finish a stage first, then by name. */
export function inOrder(tournaments: readonly SignUpTournament[]): SignUpTournament[] {
  const rank = (t: SignUpTournament) => TOURNAMENT_STATES.findIndex((s) => s.value === t.state);
  return [...tournaments].sort((a, b) => rank(a) - rank(b) || (finishedAt(b) ?? -Infinity) - (finishedAt(a) ?? -Infinity) || a.name.localeCompare(b.name, 'en'));
}

/** TOURNAMENT_COLUMNS are what the list of tournaments sorts by. */
export const TOURNAMENT_COLUMNS: SortColumns<SignUpTournament, 'name' | 'finished'> = {
  name: { value: (t) => t.name, first: 'asc' },
  finished: { value: finishedAt, first: 'desc' },
};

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

/** stageHref is the address of the page of a stage's players. */
export function stageHref(cgeTournament: number, stage: number): string {
  return `/sign-ups/stage/?t=${cgeTournament}&stage=${stage}`;
}

/** seedsFrom says whether a stage's row links to its seeding: one taking players whose players were read, which the Seeding tab offers. */
export function seedsFrom(stage: SignUpStage): boolean {
  return stage.state === 'preparing' && stage.players_read_at !== undefined;
}

/** seedingHref is the address of the Seeding tab with the stage taking players of one of CGE's tournaments chosen. */
export function seedingHref(cgeTournament: number): string {
  return `/?t=${cgeTournament}#seeding`;
}

/** numberParam reads a number from 1 from a page's address; null when it holds none. */
function numberParam(search: URLSearchParams, name: string): number | null {
  const value = search.get(name) ?? '';
  return /^[1-9][0-9]{0,8}$/.test(value) ? Number(value) : null;
}

/** tournamentParam reads CGE's id for a tournament from a page's address; null when it names none. */
export function tournamentParam(search: URLSearchParams): number | null {
  return numberParam(search, 't');
}

/** stageParam reads a stage's number from a page's address; null when it names none. */
export function stageParam(search: URLSearchParams): number | null {
  return numberParam(search, 'stage');
}

/** fetchOfStage is the read that brings a stage's players up to date: of its tournament while it takes players, which reads it once more should it have started, else of the stage alone. */
export function fetchOfStage(cgeTournament: number, stage: SignUpStage): Schemas['CgeSignUpsFetch'] {
  return stage.state === 'preparing' ? { cge_tournament: cgeTournament } : { cge_tournament: cgeTournament, stage: stage.stage };
}

/** PlayerRow is a player as a stage's page lists them: the name to show, what to say under it and their place in their tab, in CGE's order. */
export type PlayerRow = SignUpPlayer & { name: string; notes: string[]; place: number };

/** playerRow is the row of the player at index i of their tab. */
export function playerRow(p: SignUpPlayer, i: number): PlayerRow {
  const login = p.login === '' ? 'Deleted account' : p.login;
  const name = p.player ?? login;
  return { ...p, name, notes: playerNotes({ known: p.player !== undefined, name, given: login }, true), place: i + 1 };
}

/** The tabs of a stage's page, each with the places players stand in that it lists. */
const PLAYER_TABS = [
  { value: 'joined', label: 'Joined', holds: ['joined'] },
  { value: 'waiting', label: 'Waiting', holds: ['waiting'] },
  { value: 'unanswered', label: 'Not answered', holds: ['invited', 'requested'] },
  { value: 'out', label: 'Not playing', holds: ['declined', 'blocked', 'not_participating'] },
] as const satisfies readonly { value: string; label: string; holds: readonly SignUpPlayer['status'][] }[];

export type PlayerTab = (typeof PLAYER_TABS)[number]['value'];

/** playerTabs are the tabs of a stage's page with the players each lists, in CGE's order. */
export function playerTabs(players: readonly SignUpPlayer[]): { value: PlayerTab; label: string; rows: PlayerRow[] }[] {
  return PLAYER_TABS.map(({ value, label, holds }) => ({ value, label, rows: players.filter((p) => (holds as readonly string[]).includes(p.status)).map(playerRow) }));
}

/** share is what a column of timeouts sorts by: the part of the games timed out of, then how many; null for no games. */
function share(timedOut: number, games: number): [number | null, number] {
  return [games === 0 ? null : timedOut / games, timedOut];
}

/** PLAYER_COLUMNS are what a stage's players sort by. */
export const PLAYER_COLUMNS: SortColumns<PlayerRow, 'place' | 'player' | 'stands' | 'since' | 'timeouts' | 'tournament'> = {
  place: { value: (p) => p.place, first: 'asc' },
  player: { value: (p) => p.name, first: 'asc' },
  stands: { value: (p) => STATUS_LABELS[p.status], first: 'asc' },
  since: { value: (p) => Date.parse(p.changed_at), first: 'desc' },
  timeouts: { value: (p) => share(p.timed_out, p.games), first: 'desc' },
  tournament: { value: (p) => share(p.tournament_timed_out, p.tournament_games), first: 'desc' },
};

/** timeoutShare is a player's timeouts out of their games, with the share of them ("10 of 23 (43%)"). */
export function timeoutShare(timedOut: number, games: number): string {
  if (games === 0) return 'No games';
  const percent = (100 * timedOut) / games;
  return `${timedOut} of ${games}${timedOut === 0 ? '' : ` (${percent < 1 ? percent.toFixed(1) : Math.round(percent)}%)`}`;
}

/** unknownRecord says whether a player's record says nothing: they have no games here in 12 months. */
export function unknownRecord(p: Pick<SignUpPlayer, 'games'>): boolean {
  return p.games === 0;
}

/** unknownPlayers names those of rows whose record says nothing. */
export function unknownPlayers(rows: readonly PlayerRow[]): string[] {
  return rows.filter(unknownRecord).map((p) => p.name);
}

/** fetchLine says in a line that a read is going, or when CGE was last asked, the newest of askedAt, in zone; before any, that nothing was read. */
export function fetchLine(running: boolean, askedAt: readonly string[], zone: string): string {
  if (running) return 'Reading from CGE…';
  const newest = askedAt.reduce<string | undefined>((a, b) => (a === undefined || Date.parse(b) > Date.parse(a) ? b : a), undefined);
  return newest === undefined ? 'Nothing has been read from CGE yet' : `CGE was last asked ${formatInstant(newest, zone)}`;
}
