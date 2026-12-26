/** The blitz edition page's decisions: advice on its format, its points summed up and changed, its settings summed up, and how its tables sort. */
import type { components } from '@ttac/shared/api';
import { EDITION_COLUMNS, ENTRANT_COLUMNS, formatLabel, pairingSummary, pointsList, type BlitzPoints, type EditionRow, type EntrantRow, type PairingMethods, ORDERS, needsOrder, type PairingOrder } from '@ttac/shared/blitz';
import type { SortColumns } from '@ttac/shared/sort';
import { plural } from '@ttac/shared/numbers';
import { organisersSummary, threadTextSummary } from './blitz-deadlines';

type Schemas = components['schemas'];
export type AdminBlitzEntrant = Schemas['AdminBlitzEntrant'];

/** formatAdvice is the most Swiss rounds the active entrants can always be paired for without a repeat (half of them,
 * rounded down, at least one), and warnings for a format past it or a knockout larger than the field. A warning only:
 * late entrants and wildcards raise the limit. */
export function formatAdvice(format: { swiss_rounds: number; knockout_size: number }, active: number): { limit: number; warnings: string[] } {
  const limit = Math.max(1, Math.floor(active / 2));
  const warnings: string[] = [];
  if (format.swiss_rounds > limit) {
    warnings.push(
      `${format.swiss_rounds} Swiss rounds is more than ${active} active entrants can always be paired for: past ${limit}, someone may have to meet an opponent again, and Pair refuses that. Late entrants or wildcards raise the limit.`,
    );
  }
  if (format.knockout_size > active) warnings.push(`The knockout takes the top ${format.knockout_size}, and ${active} entrants are active.`);
  return { limit, warnings };
}

/** formatLocks says which of an edition's format is fixed: its rounds once the knockout has a round, its third-place match once the final round is paired. */
export function formatLocks(ed: { format: { swiss_rounds: number; knockout_size: number }; rounds: readonly { number: number; kind: string }[] }): { rounds: boolean; thirdPlace: boolean } {
  const final = ed.format.swiss_rounds + Math.log2(Math.max(1, ed.format.knockout_size));
  const knockout = ed.rounds.filter((r) => r.kind === 'knockout');
  return { rounds: knockout.length > 0, thirdPlace: knockout.some((r) => r.number >= final) };
}

/** editionFormatWarnings are formatAdvice's warnings for an edition's saved format and active entrants, shown with its settings summed up: none once the knockout has started, when the format no longer changes. */
export function editionFormatWarnings(ed: { format: { swiss_rounds: number; knockout_size: number }; entrants: readonly { status: string }[]; rounds: readonly { kind: string }[] }): string[] {
  if (ed.rounds.some((r) => r.kind === 'knockout')) return [];
  return formatAdvice(ed.format, ed.entrants.filter((e) => e.status === 'active').length).warnings;
}

/** pointsSummary sums up an edition's points among its settings: FIDE's or its own, with every outcome. */
export function pointsSummary(points: BlitzPoints, fide: boolean): string {
  return `${fide ? "FIDE's" : "This edition's"}: ${pointsList(points)}`;
}

/** pointsChanged says whether the points form differs from the saved points, so Save has something to do. */
export function pointsChanged(form: BlitzPoints, saved: BlitzPoints): boolean {
  return (Object.keys(saved) as (keyof BlitzPoints)[]).some((k) => form[k] !== saved[k]);
}

/** PointsForm is the points form's fields, as typed. */
export type PointsForm = Record<keyof BlitzPoints, string>;

/** pointsForm fills the points form with an edition's points. */
export function pointsForm(p: BlitzPoints): PointsForm {
  return { win: String(p.win), draw: String(p.draw), loss: String(p.loss), forfeit_win: String(p.forfeit_win), forfeit_loss: String(p.forfeit_loss), bye: String(p.bye), skip: String(p.skip) };
}

/** pointsFrom reads the points form as the points to save; the API refuses what is out of range. */
export function pointsFrom(f: PointsForm): BlitzPoints {
  return { win: Number(f.win), draw: Number(f.draw), loss: Number(f.loss), forfeit_win: Number(f.forfeit_win), forfeit_loss: Number(f.forfeit_loss), bye: Number(f.bye), skip: Number(f.skip) };
}

/** settingsRows sums up an edition's settings while they are not being edited: format, points, pairing, organisers and thread text, in that order. */
export function settingsRows(ed: {
  format: { swiss_rounds: number; knockout_size: number; third_place: boolean };
  points: BlitzPoints;
  fide_points: boolean;
  pairing: PairingMethods;
  games: GameSettings;
  organisers: readonly { name: string }[];
  thread_text: { edited: boolean };
}): { key: string; value: string }[] {
  return [
    { key: 'Format', value: formatLabel(ed.format) },
    { key: 'Points', value: pointsSummary(ed.points, ed.fide_points) },
    { key: 'Pairing', value: pairingSummary(ed.pairing) },
    { key: 'Games', value: gamesSummary(ed.games) },
    { key: 'Organisers', value: organisersSummary(ed.organisers) },
    { key: 'Thread text', value: threadTextSummary(ed.thread_text) },
  ];
}

/** GameSettings is how an edition's games are made on CGE. */
export type GameSettings = components['schemas']['BlitzGameSettings'];

/** GAME_SPEEDS, CARD_SETS and GAME_RULES are what CGE may make an edition's games at. */
export const GAME_SPEEDS = ['superBlitz', 'liveBlitz', 'liveStandard', 'liveRelaxed'] as const satisfies readonly NonNullable<GameSettings['speed']>[];
export const CARD_SETS = ['mix', 'expansion', 'rebalanced', 'original'] as const satisfies readonly GameSettings['card_set'][];
export const GAME_RULES = ['digital', 'boardgame'] as const satisfies readonly GameSettings['rules'][];

/** gamesSummary says in a line how an edition's games are made: by its players, or on CGE with its settings and how long a ready lasts. */
export function gamesSummary(g: GameSettings): string {
  if (g.speed === null) {
    return 'Players make their games; an organiser records each result';
  }
  const reserve = g.reserve_seconds === null ? '' : `, ${g.reserve_seconds} s reserve`;
  return `Made on CGE: ${g.speed}, ${g.card_set}, ${g.rules}${reserve}; a ready lasts ${g.ready_minutes} ${plural(g.ready_minutes, 'minute')}`;
}

/** ADMIN_ENTRANT_COLUMNS are the entrants table's sortable columns: the site's, then starting rank, Discord name, email, country, status and skips, an empty value last. */
export const ADMIN_ENTRANT_COLUMNS: SortColumns<EntrantRow & { discord_name: string; email: string; country: string | null; status: string; skips: readonly number[]; starting_rank: number | null }, 'player' | 'zone' | 'rating' | 'rank' | 'discord' | 'email' | 'country' | 'status' | 'skips'> = {
  ...ENTRANT_COLUMNS,
  rank: { value: (e) => e.starting_rank, first: 'asc' },
  discord: { value: (e) => (e.discord_name === '' ? null : e.discord_name), first: 'asc' },
  email: { value: (e) => (e.email === '' ? null : e.email), first: 'asc' },
  country: { value: (e) => e.country, first: 'asc' },
  status: { value: (e) => e.status, first: 'asc' },
  skips: { value: (e) => e.skips.length, first: 'desc' },
};

/** ADMIN_EDITION_COLUMNS are admin's editions list's sortable columns: the site's, and how many dropped out. */
export const ADMIN_EDITION_COLUMNS: SortColumns<EditionRow & { dropped: number }, 'tournament' | 'edition' | 'format' | 'reached' | 'players' | 'dropped'> = {
  ...EDITION_COLUMNS,
  dropped: { value: (e) => e.dropped, first: 'desc' },
};

/** PairingFields says which pairing settings apply: whether Later rounds shows (more than one Swiss round), whether each row's order shows (its method is not Random), and the orders on offer: every order until round 1 fixes the ranks, then what fixed them and random. */
export type PairingFields = { later: boolean; firstOrder: boolean; laterOrder: boolean; orders: readonly PairingOrder[] };

/** pairingFields decides the pairing settings shown for the pairing chosen, the format's Swiss rounds, and what fixed the starting ranks (null before round 1). */
export function pairingFields(pairing: PairingMethods, swissRounds: number, fixedBy: 'rating' | 'lot' | null): PairingFields {
  const later = swissRounds > 1;
  const all = ORDERS.map((o) => o.value);
  return {
    later,
    firstOrder: needsOrder(pairing.first),
    laterOrder: later && needsOrder(pairing.later),
    orders: fixedBy === null ? all : all.filter((o) => o === fixedBy || o === 'random'),
  };
}
