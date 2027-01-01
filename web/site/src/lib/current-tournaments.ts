/** The tournaments on CGE's website that are not over: which are listed, how full each is, and their addresses. */
import { count } from '@ttac/shared/numbers';
import { tr } from '@ttac/shared/i18n';
import type { CurrentTournament, CurrentTournamentPlayer, MyCurrentTournaments } from '@ttac/shared/ratings';
import type { SortColumns } from '@ttac/shared/sort';
import { CGE } from './achievements';

/** FEATURE is the key admin shows or hides these pages by. */
export const FEATURE = 'current-tournaments';

/** ACTIVE_DAYS is how recent the last game of a tournament between stages is for it to be listed unasked. */
export const ACTIVE_DAYS = 30;

/** isActive says whether a tournament is listed unasked at now: any but one between stages whose last stage finished, with its last game, more than ACTIVE_DAYS ago. */
function isActive(t: CurrentTournament, now: Date): boolean {
  if (t.state !== 'between_stages') return true;
  return t.last_finished_at !== null && now.getTime() - Date.parse(t.last_finished_at) <= ACTIVE_DAYS * 24 * 60 * 60 * 1000;
}

/** currentParts splits the tournaments, in their order, into those taking players and those under way; quiet is how many between stages are left out until all are asked for. */
export function currentParts(list: readonly CurrentTournament[], all: boolean, now: Date): { taking: CurrentTournament[]; underWay: CurrentTournament[]; quiet: number } {
  const isTaking = (t: CurrentTournament) => t.state === 'preparing' || t.state === 'ready';
  const started = list.filter((t) => !isTaking(t));
  const active = started.filter((t) => isActive(t, now));
  return { taking: list.filter(isTaking), underWay: all ? started : active, quiet: started.length - active.length };
}

/** playersText is how many joined, out of how many places when there is a limit; a dash when nobody has read them. */
export function playersText(t: CurrentTournament): string {
  if (t.joined === null) return '—';
  return t.places === null ? count(t.joined) : `${count(t.joined)} / ${count(t.places)}`;
}

/** myPlaceText says how the signed-in player is in a tournament's latest stage, null when they are not or nobody is known to be signed in. */
export function myPlaceText(t: CurrentTournament, mine: MyCurrentTournaments | null): string | null {
  const own = mine?.tournaments.find((m) => m.cge_tournament === t.cge_tournament);
  if (own === undefined || t.stage === null) return null;
  return own.waiting ? tr('You are waiting for stage {stage}', { stage: t.stage }) : tr('You joined stage {stage}', { stage: t.stage });
}

/** currentHref is the address of a tournament's page here, or of the list of them. */
export function currentHref(cgeTournament?: number): string {
  return cgeTournament === undefined ? '/tournaments/current/' : `/tournaments/current/?t=${cgeTournament}`;
}

/** cgeHref is a tournament's page on CGE's tournaments website. */
export function cgeHref(cgeTournament: number): string {
  return `${CGE}${cgeTournament}`;
}

/** cgeTournamentParam reads CGE's id for the tournament from the address, null for the list. */
export function cgeTournamentParam(params: URLSearchParams): number | null {
  const t = params.get('t') ?? '';
  return /^[1-9]\d{0,9}$/.test(t) ? Number(t) : null;
}

/** PLAYER_COLUMNS are what a tournament's players sort by; those not in the monthly ratings sort last. */
export const PLAYER_COLUMNS: SortColumns<CurrentTournamentPlayer, 'rank' | 'player' | 'c_rating' | 'rating'> = {
  rank: { value: (p) => p.list?.rank ?? null, first: 'asc' },
  player: { value: (p) => p.name.toLowerCase(), first: 'asc' },
  c_rating: { value: (p) => p.list?.c_rating ?? null, first: 'desc' },
  rating: { value: (p) => p.list?.rating ?? null, first: 'desc' },
};
