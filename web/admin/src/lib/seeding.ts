/** The seeding tool's decisions: its settings, the stages whose sign-ups it offers, the request they make, what to say of the players, and the groups as text to paste on CGE. */
import type { components } from '@ttac/shared/api';
import { counted } from '@ttac/shared/numbers';
import type { SortColumns } from '@ttac/shared/sort';
import type { StatusTone } from '@ttac/shared/status';

type SignUpTournament = components['schemas']['AdminCgeSignUpTournament'];
export type Seeding = components['schemas']['Seeding'];
export type SeededPlayer = components['schemas']['SeededPlayer'];
export type Timeouts = components['schemas']['SeededTimeouts'];
type SeedingRequest = components['schemas']['SeedingRequest'];

/** MAX_PLAYERS is the most players the tool takes. */
export const MAX_PLAYERS = 4096;

/** ORDERINGS are what can order the seeds, each with what it does. */
export const ORDERINGS: readonly { value: SeedingRequest['ordering']; label: string; note: string }[] = [
  { value: 'ratings', label: 'Ratings', note: 'The official ratings, best first. Players with no rank come after, in a random order.' },
  { value: 'random', label: 'Random', note: 'A random order.' },
  { value: 'pasted', label: 'As pasted', note: 'The order you paste the names in.' },
];

/** orderings are ORDERINGS as a form offers them: for a stage's sign-ups the third is CGE's order, in which they joined. */
export function orderings(signUps: boolean): typeof ORDERINGS {
  if (!signUps) return ORDERINGS;
  return ORDERINGS.map((o) => (o.value === 'pasted' ? { ...o, label: 'As joined', note: 'The order they joined in on CGE.' } : o));
}

/** DEALS are the ways to deal the seeds into groups, each with what it does. */
export const DEALS: readonly { value: SeedingRequest['deal']; label: string; note: string }[] = [
  { value: 'snake', label: 'Snake', note: 'One seed to each group in turn, then back the other way.' },
  { value: 'pots', label: 'Pots', note: 'The seeds are split, best first, into pots of as many players as there are groups. Each group takes one from each pot at random.' },
  { value: 'together', label: 'Best together', note: 'The best seeds are together in group 1, the next in group 2, and so on.' },
  { value: 'random', label: 'Random', note: 'Dealt into groups at random.' },
];

/** SignUpStage is a stage of one of CGE's tournaments whose joined players the tool seeds. */
export type SignUpStage = { cge_tournament: number; stage: number };

/** StageTakingPlayers is a stage the tool offers: its tournament's name, how many joined it and when its players were read. */
export type StageTakingPlayers = SignUpStage & { name: string; joined: number; read_at: string };

/** stagesTakingPlayers are the stages the tool offers, by their tournament's name: a tournament's latest stage when CGE has it as preparing and its players were read. */
export function stagesTakingPlayers(tournaments: readonly SignUpTournament[]): StageTakingPlayers[] {
  const stages = tournaments.flatMap((t) => {
    const s = t.latest;
    if (s === undefined || s.state !== 'preparing' || s.players_read_at === undefined) return [];
    return [{ cge_tournament: t.cge_tournament, stage: s.stage, name: t.name, joined: s.players.joined, read_at: s.players_read_at }];
  });
  return stages.sort((a, b) => a.name.localeCompare(b.name, 'en'));
}

/** stageOf is the stage offered of CGE's tournament, the one an address names; null when it names none or the tool does not offer it. */
export function stageOf(offered: readonly StageTakingPlayers[], cgeTournament: number | null): SignUpStage | null {
  const found = offered.find((s) => s.cge_tournament === cgeTournament);
  return found === undefined ? null : { cge_tournament: found.cge_tournament, stage: found.stage };
}

/** SeedingForm is the tool's settings and names as typed; stage is the one whose sign-ups it seeds in place of the names, null for none; tournament is a slug, empty for none. */
export type SeedingForm = { names: string; stage: SignUpStage | null; groups: string; size: string; ordering: SeedingRequest['ordering']; deal: SeedingRequest['deal']; tournament: string };

/** BLANK is the form as it opens: names to paste, groups of 4, a snake by the ratings. */
export const BLANK: SeedingForm = { names: '', stage: null, groups: '', size: '4', ordering: 'ratings', deal: 'snake', tournament: '' };

/** groupsAsked is how many groups the form asks for, 0 when left blank, or null when they are not groups the tool can deal. */
export function groupsAsked(f: Pick<SeedingForm, 'groups' | 'size'>): number | null {
  const groups = f.groups.trim() === '' ? 0 : Number(f.groups);
  const size = Number(f.size);
  const ok = Number.isInteger(size) && size >= 2 && size <= 64 && Number.isInteger(groups) && groups * size <= MAX_PLAYERS && (groups >= 1 || f.groups.trim() === '');
  return ok ? groups : null;
}

/** seedingBody is the request a form makes, of its stage's sign-ups or else its names, or null while it has neither or groups the tool cannot deal. */
export function seedingBody(f: SeedingForm): SeedingRequest | null {
  const groups = groupsAsked(f);
  if ((f.stage === null && f.names.trim() === '') || groups === null) return null;
  const players = f.stage === null ? { names: f.names } : { cge_tournament: f.stage.cge_tournament, stage: f.stage.stage };
  return { ...players, groups, group_size: Number(f.size), ordering: f.ordering, deal: f.deal, ...(f.tournament === '' ? {} : { tournament: f.tournament }) };
}

/** sizeText says how many players the form's groups take. */
export function sizeText(f: Pick<SeedingForm, 'groups' | 'size'>): string {
  const groups = groupsAsked(f);
  if (groups === null) return `Groups hold 2 to 64 players, for at most ${MAX_PLAYERS} in all.`;
  return groups === 0 ? 'Leave the number of groups empty to only seed the players.' : `${counted(groups, 'group')} of ${f.size}: ${groups * Number(f.size)} players.`;
}

/** groupsBlocker says why a seeding has no groups, '' when it has them. */
export function groupsBlocker(asked: Pick<SeedingRequest, 'groups' | 'group_size'>, players: number): string {
  if (asked.groups === 0) return 'Give the number of groups to deal the players into.';
  const short = asked.groups * asked.group_size - players;
  if (short === 0) return '';
  const takes = `${counted(asked.groups, 'group')} of ${asked.group_size} take ${asked.groups * asked.group_size}`;
  return short > 0 ? `${counted(short, 'more player')} needed: ${takes}.` : `${counted(-short, 'player')} too many: ${takes}.`;
}

/** ratingsName names the official ratings of a month ("December 2026 ratings"). */
export function ratingsName(month: string): string {
  return `${new Date(`${month}T00:00:00Z`).toLocaleDateString('en-GB', { month: 'long', year: 'numeric', timeZone: 'UTC' })} ratings`;
}

/** toCheck lists what to look at before using a seeding, of names or of a stage's sign-ups, each a heading and the names it is about; none it has nothing to say of. */
export function toCheck(s: Pick<Seeding, 'players' | 'repeated'>, signUps = false): { label: string; names: string[] }[] {
  return [
    { label: signUps ? 'New to the site, so with no rank' : 'Not players here, so check the spelling', names: s.players.filter((p) => !p.known).map((p) => p.name) },
    { label: signUps ? 'Joined with a second CGE account, and counted once' : 'Named twice, and counted once', names: [...s.repeated] },
    { label: 'Timed out in the tournament’s last two seasons', names: s.players.filter(timedOutLast).map((p) => p.name) },
  ].filter((c) => c.names.length > 0);
}

/** timedOutLast says whether a player timed out in the last two seasons played of the tournament asked for. */
function timedOutLast(p: Pick<SeededPlayer, 'timeouts'>): boolean {
  return p.timeouts.some((t) => t.last);
}

/** MANY_TIMEOUTS is the most timeouts in 12 months a player has with no tag for them. */
const MANY_TIMEOUTS = 3;

/** playerTags are the warnings beside a player's name: the season, of the tournament's last two, they timed out in, and many timeouts in 12 months. */
export function playerTags(p: Pick<SeededPlayer, 'timed_out' | 'timeouts'>): { label: string; tone: StatusTone }[] {
  return [
    ...p.timeouts.filter((t) => t.last).map((t) => ({ label: `Timed out in ${t.season === '1' ? t.tournament : t.season}`, tone: 'bad' as const })),
    ...(p.timed_out > MANY_TIMEOUTS ? [{ label: `${p.timed_out} timeouts`, tone: 'warn' as const }] : []),
  ];
}

/** timeoutsNote names the tournaments a player timed out in, with the games in each; undefined for none. A one-off's season, "1", is left out. */
export function timeoutsNote(timeouts: readonly Timeouts[]): string | undefined {
  if (timeouts.length === 0) return undefined;
  return `Timed out in ${timeouts.map((t) => `${t.tournament}${t.season === '1' ? '' : ` ${t.season}`} (${counted(t.games, 'game')})`).join(', ')}`;
}

/** SeedRow is a player with their seed. */
export type SeedRow = SeededPlayer & { seed: number };

/** SEED_COLUMNS are what the seeding table sorts by. */
export const SEED_COLUMNS: SortColumns<SeedRow, 'seed' | 'player' | 'rank' | 'group' | 'timeouts' | 'tournament'> = {
  seed: { value: (r) => r.seed, first: 'asc' },
  player: { value: (r) => r.name, first: 'asc' },
  rank: { value: (r) => r.rank, first: 'asc' },
  group: { value: (r) => r.group, first: 'asc' },
  timeouts: { value: (r) => (r.games === 0 ? null : r.timed_out), first: 'desc' },
  tournament: { value: (r) => (r.tournament_games === 0 ? null : r.tournament_timed_out), first: 'desc' },
};

/** timeoutText is a player's timeouts out of their games ("2 of 40"), or a dash for no game. */
export function timeoutText(timedOut: number, games: number): string {
  return games === 0 ? '–' : `${timedOut} of ${games}`;
}

/** playerNotes says what to know of a player: a name that is nobody's here or a former one; of a stage's sign-ups, one new to the site or whose CGE login is not our name for them. */
export function playerNotes(p: Pick<SeededPlayer, 'known' | 'name' | 'given'>, signUps = false): string[] {
  const other = p.given.toLowerCase() === p.name.toLowerCase() ? '' : signUps ? `${p.given} on CGE` : `Given as ${p.given}`;
  const name = !p.known ? (signUps ? 'New to the site' : 'Not a player here') : other;
  return name === '' ? [] : [name];
}

/** Placed is a player in a group with their seed. */
export type Placed = { seed: number; name: string };

/** groupsOf is a seeding's groups in order, each its players by seed; none when they were not dealt. */
export function groupsOf(players: readonly Pick<SeededPlayer, 'name' | 'group'>[]): Placed[][] {
  const groups: Placed[][] = [];
  players.forEach((p, i) => {
    if (p.group !== null) (groups[p.group - 1] ??= []).push({ seed: i + 1, name: p.name });
  });
  return groups;
}

/** groupText is a group's players by commas. */
export function groupText(group: readonly Placed[]): string {
  return group.map((p) => p.name).join(', ');
}

/** timeoutTournaments are the tournaments a seeding may look through for timeouts: those the site shows, groups left out. */
export function timeoutTournaments<T extends { visible: boolean; is_group: boolean }>(rows: readonly T[]): T[] {
  return rows.filter((t) => t.visible && !t.is_group);
}
