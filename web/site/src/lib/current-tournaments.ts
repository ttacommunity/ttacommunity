/** The tournaments on CGE's website that are not over: which are listed, how full each is, and their addresses. */
import { count } from '@ttac/shared/numbers';
import { tr } from '@ttac/shared/i18n';
import type { CurrentTournament, CurrentTournamentPlayer, MyCurrentTournaments } from '@ttac/shared/ratings';
import { slugOf } from '@ttac/shared/slug';
import type { SortColumns } from '@ttac/shared/sort';
import type { StatusTone } from '@ttac/shared/status';
import { CGE } from './achievements';
import { seasonName } from './catalogue-view';
import { stateLabel } from './progress';
import { tablesHref } from './season-tables';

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

/** placesShown is how many players a tournament takes, null for no limit or between stages, when nobody can sign up. */
export function placesShown(t: CurrentTournament): number | null {
  return t.state === 'between_stages' ? null : t.places;
}

/** playersText is how many joined, out of how many places when there is a limit; a dash when nobody has read them. */
export function playersText(t: CurrentTournament): string {
  if (t.joined === null) return '—';
  const places = placesShown(t);
  return places === null ? count(t.joined) : `${count(t.joined)} / ${count(places)}`;
}

/** seasonText names the season and stage a tournament is at: "Season 11", "2026 · Round 7", or the stage alone for a tournament's only season; CGE's stage number when we hold no season for it. Between stages it says whether that is the last one or the next. */
export function seasonText(t: CurrentTournament): string {
  if (t.stage === null) return '';
  const s = t.season;
  let text = tr('Stage {stage}', { stage: t.stage });
  if (s !== null) text = s.only && s.stage !== '' ? s.stage : [seasonName(s.label, s.season_name), s.stage].filter((part) => part !== '').join(' · ');
  if (t.state !== 'between_stages') return text;
  return t.started_at === null ? tr('Next: {season}', { season: text }) : tr('Last: {season}', { season: text });
}

/** statusText says where a tournament stands: CGE's state, but between seasons for one whose stages are seasons. */
export function statusText(t: CurrentTournament): string {
  if (t.state === 'preparing') return tr('Taking players');
  return t.state === 'between_stages' && t.season?.stages_are_seasons === true ? tr('Between seasons') : stateLabel(t.state);
}

/** myPlace says how the signed-in player is in the stage a tournament is at, or which stage of a knockout they went out in, and the tone it is drawn in; null when neither or nobody is known to be signed in. */
export function myPlace(t: CurrentTournament, mine: MyCurrentTournaments | null): { text: string; tone: StatusTone } | null {
  const own = mine?.tournaments.find((m) => m.cge_tournament === t.cge_tournament);
  if (own === undefined) return null;
  if (own.eliminated_in !== null) return { text: tr('Eliminated in {stage}', { stage: own.eliminated_in }), tone: 'muted' };
  if (t.state === 'between_stages' && t.started_at !== null) return { text: tr('You played'), tone: 'muted' };
  return own.waiting ? { text: tr('Waiting for a place'), tone: 'gold' } : { text: tr('You joined'), tone: 'good' };
}

/** myGroupHref links to the signed-in player's own group in the stage a tournament is at, or in the one they went out in; null when they have none yet, or we hold no season of it. */
export function myGroupHref(t: CurrentTournament, mine: MyCurrentTournaments | null, player: string | null): string | null {
  const own = mine?.tournaments.find((m) => m.cge_tournament === t.cge_tournament);
  if (own === undefined || own.waiting || player === null || t.slug === null || t.season === null || t.started_at === null) return null;
  return tablesHref(t.slug, { season: t.season.label, stage: own.eliminated_in ?? t.season.stage, player });
}

/** currentHref is the address of a tournament's page here, or of the list of them: its name for people, then CGE's id, which alone is read back. */
export function currentHref(t?: Pick<CurrentTournament, 'cge_tournament' | 'name'>): string {
  if (t === undefined) return '/tournaments/current/';
  return `/tournaments/current/?t=${[slugOf(t.name), t.cge_tournament].filter((part) => part !== '').join('-')}`;
}

/** cgeHref is a tournament's page on CGE's tournaments website. */
export function cgeHref(cgeTournament: number): string {
  return `${CGE}${cgeTournament}`;
}

/** cgeTournamentParam reads CGE's id for the tournament from the address, whatever name is before it; null for the list. */
export function cgeTournamentParam(params: URLSearchParams): number | null {
  const id = /^(?:.*-)?([1-9]\d{0,9})$/.exec(params.get('t') ?? '')?.[1];
  return id === undefined ? null : Number(id);
}

/** playersNamed lists the players whose name holds the text searched; everyone for none. */
export function playersNamed<T extends { name: string }>(players: readonly T[], search: string): T[] {
  const text = search.trim().toLowerCase();
  return players.filter((p) => p.name.toLowerCase().includes(text));
}

/** PLAYER_COLUMNS are what a tournament's players sort by; those not in the monthly ratings sort last. */
export const PLAYER_COLUMNS: SortColumns<CurrentTournamentPlayer, 'rank' | 'player' | 'c_rating' | 'rating'> = {
  rank: { value: (p) => p.list?.rank ?? null, first: 'asc' },
  player: { value: (p) => p.name.toLowerCase(), first: 'asc' },
  c_rating: { value: (p) => p.list?.c_rating ?? null, first: 'desc' },
  rating: { value: (p) => p.list?.rating ?? null, first: 'desc' },
};
