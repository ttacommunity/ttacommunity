/** The Pulse games page's table: each finished Pulse match as a games-table row. */
import { tr } from '@ttac/shared/i18n';
import { clockOrUtc } from '@ttac/shared/time';
import { outcomeNote } from './catalogue-view';
import type { GameRow, GameSeat } from './games-table';
import type { PulseMatch, PulseMatchPlayer, PulseSeasonInfo } from './pulse';

/** RESIGNED_SCORE is the score CGE gives a seat that resigned; any other score below 0 is a time-out. */
const RESIGNED_SCORE = -9;

/** seatOutcome says how a seat ended as the API's outcomes do, from its result or, without one, CGE's score. */
function seatOutcome(p: PulseMatchPlayer): string | null {
  if (p.result === 'resigned' || p.result === 'timed_out') return p.result;
  if (p.score == null || p.score >= 0) return null;
  return p.score === RESIGNED_SCORE ? 'resigned' : 'timed_out';
}

/** forfeited says whether a pact ruling made a seat forfeit. */
function forfeited(m: PulseMatch, p: PulseMatchPlayer): boolean {
  return (m.ruling_forfeit_team != null && p.team === m.ruling_forfeit_team) || (m.ruling_forfeit_player != null && p.player === m.ruling_forfeit_player);
}

/** pulseSeat is one seat, linked to the player's Pulse page, its team in 2v2; its score and how it ended only when shown. */
function pulseSeat(m: PulseMatch, p: PulseMatchPlayer, shown: boolean): GameSeat {
  const outcome = seatOutcome(p);
  const team = p.team === 1 ? tr('Team 1') : p.team === 2 ? tr('Team 2') : '';
  return {
    label: p.player,
    link: p.player,
    ranking: 'pulse',
    detail: m.mode === '2v2' ? team : '',
    score: shown && outcome === null ? (p.score ?? null) : null,
    note: !shown ? '' : forfeited(m, p) ? tr('forfeited') : outcomeNote(outcome),
  };
}

/** pulseGameHref is the Pulse games page opened at one game, singled out. */
export function pulseGameHref(matchId: number): string {
  return `/pulse/games/?${new URLSearchParams({ game: String(matchId) })}`;
}

/** linkedPulseGame reads the game an address from pulseGameHref names; null for none. */
export function linkedPulseGame(search: string): number | null {
  const game = Number(new URLSearchParams(search).get('game') ?? '');
  return Number.isSafeInteger(game) && game >= 1 ? game : null;
}

/** pulseGameRow turns a finished Pulse match into a games-table row, dated by the day it finished in zone; shown is whether results may show, and chosen the game the reader was sent to. */
export function pulseGameRow(m: PulseMatch, seasons: readonly Pick<PulseSeasonInfo, 'slug' | 'name'>[], zone: string, shown: boolean, chosen: number | null = null): GameRow {
  return {
    key: String(m.match_id),
    date: clockOrUtc(zone, m.finished_at ?? m.created_at).day,
    context: seasons.find((s) => s.slug === m.season_slug)?.name ?? m.season_slug,
    where: m.mode,
    tag: '',
    unplayed: false,
    seats: m.players.map((p) => pulseSeat(m, p, shown)),
    code: m.game_code ?? null,
    video: m.videos === 0 ? undefined : { pulseMatch: m.match_id, count: m.videos },
    chosen: m.match_id === chosen ? true : undefined,
    ruling: shown && m.ruling_note !== '' ? m.ruling_note : undefined,
  };
}
