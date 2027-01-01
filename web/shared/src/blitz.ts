/** What both sites say about a blitz tournament: an edition's address, a zone's offset, a format, its points, how a match's result and turn order read, how a folded round is summed up, how a round and a seeded player are named, how the standings share places, and how rounds are paired. */
import { tr } from './i18n';
import type { components } from '../api/schema';
import { isSlug } from './ratings';
import type { SortColumns } from './sort';
import { counted } from './numbers';

/** editionParams returns the tournament slug (?t=) and edition label (?e=) the address names, or null for none. */
export function editionParams(search: URLSearchParams): { slug: string; edition: string } | null {
  const slug = search.get('t') ?? '';
  const edition = search.get('e') ?? '';
  return isSlug(slug) && edition !== '' ? { slug, edition } : null;
}

/** editionHref is the address of an edition's page. */
export function editionHref(slug: string, edition: string): string {
  return `/blitz/?t=${encodeURIComponent(slug)}&e=${encodeURIComponent(edition)}`;
}

export type BlitzFormat = components['schemas']['BlitzFormat'];
export type BlitzResult = components['schemas']['BlitzResult'];
export type BlitzPlayedGame = components['schemas']['BlitzPlayedGame'];
export type BlitzPoints = components['schemas']['BlitzPoints'];

/** MatchResultView is what a match's result line needs: both names (b null for the bye), the result, the game played and whether it was ruled. */
export type MatchResultView = { a: string; b: string | null; result: BlitzResult | null; game: BlitzPlayedGame | null; ruled: boolean };

/** endings names a player who resigned or timed out (", Cy resigned"), '' when both finished. */
function endings(m: MatchResultView, game: BlitzPlayedGame): string {
  const ended = (name: string | null, outcome: BlitzPlayedGame['a_outcome']) =>
    outcome === 'finished' ? '' : `, ${outcome === 'resigned' ? tr('{player} resigned', { player: name ?? '?' }) : tr('{player} timed out', { player: name ?? '?' })}`;
  return ended(m.a, game.a_outcome) + ended(m.b, game.b_outcome);
}

/** scoreText writes a game's cultures as "250–200", the winner's first when b won, with how it ended. */
function scoreText(m: MatchResultView, game: BlitzPlayedGame): string {
  const score = m.result === 'b' ? `${game.b_culture}–${game.a_culture}` : `${game.a_culture}–${game.b_culture}`;
  return score + endings(m, game);
}

/** namedScores writes each player's culture by name ("Ann 250, Cy 200"), for a game whose result a ruling replaced. */
function namedScores(m: MatchResultView, game: BlitzPlayedGame): string {
  return `${m.a} ${game.a_culture}, ${m.b ?? '?'} ${game.b_culture}` + endings(m, game);
}

/** drawnGame says whether a game ended level: both players finished on the same culture. */
function drawnGame(g: BlitzPlayedGame): boolean {
  return g.a_outcome === 'finished' && g.b_outcome === 'finished' && g.a_culture === g.b_culture;
}

/** resultSummary says how a match ended: "bye", "" while undecided, else who won (or a draw, or a double loss), the score with the winner's first, "by ruling" when the organisers overruled a game, "by forfeit" when they decided it with no game played, and who went through as the higher seed when a knockout game was drawn. */
export function resultSummary(m: MatchResultView): string {
  if (m.b === null) return tr('bye');
  if (m.result === null) return '';
  const who = { a: tr('{player} won', { player: m.a }), b: tr('{player} won', { player: m.b }), draw: tr('Draw'), double_loss: tr('Double loss') }[m.result];
  if (!m.ruled && m.game !== null && drawnGame(m.game) && (m.result === 'a' || m.result === 'b')) {
    return tr('Draw {score}: {player} through as the higher seed', { score: scoreText(m, m.game), player: m.result === 'a' ? m.a : m.b });
  }
  if (!m.ruled) return m.game === null ? who : `${who} ${scoreText(m, m.game)}`;
  if (m.game !== null) return tr('{player} by ruling (game: {result})', { player: who, result: namedScores(m, m.game) });
  return { a: tr('{player} won by forfeit', { player: m.a }), b: tr('{player} won by forfeit', { player: m.b }), draw: tr('Draw by ruling'), double_loss: tr('Both forfeited') }[m.result];
}

/** resultTag tags a match in a games table, where the scores tell a played game's result: "Bye", "To be played", who went through a drawn knockout game as the higher seed, a ruling over a game, or a forfeit (no game played); '' otherwise. */
export function resultTag(m: MatchResultView): string {
  if (m.b === null) return tr('Bye');
  if (m.result === null) return tr('To be played');
  const winner = m.result === 'a' ? m.a : m.result === 'b' ? m.b : null;
  if (!m.ruled) return m.game !== null && drawnGame(m.game) && winner !== null ? tr('{winner} through as the higher seed', { winner }) : '';
  if (m.game !== null) {
    const result = { a: tr('{player} won', { player: m.a }), b: tr('{player} won', { player: m.b }), draw: tr('Draw'), double_loss: tr('Double loss') }[m.result];
    return tr('{result} by ruling', { result });
  }
  return { a: tr('{player} won by forfeit', { player: m.a }), b: tr('{player} won by forfeit', { player: m.b }), draw: tr('Draw by ruling'), double_loss: tr('Both forfeited') }[m.result];
}

/** turnMark marks a player's turn: P1 for who went first, P? when it was not recorded. */
export function turnMark(turn: number | null): string {
  return turn === null ? 'P?' : `P${turn}`;
}

/** turnOrder says who played in which turn ("Turn order: P1 Cy, P2 Ann"), that it is unknown, or '' with no game. */
export function turnOrder(m: MatchResultView): string {
  const g = m.game;
  if (g === null || m.b === null) return '';
  if (g.a_turn === null || g.b_turn === null) return tr('Turn order unknown');
  const players = [
    { name: m.a, turn: g.a_turn },
    { name: m.b, turn: g.b_turn },
  ].sort((x, y) => x.turn - y.turn);
  return tr('Turn order: {players}', { players: players.map((p) => `${turnMark(p.turn)} ${p.name}`).join(', ') });
}

/** offsetLabel shows an offset the API sends (+02:00) as UTC+2, UTC-4 or UTC+5:30; UTC for none, '' for unknown. */
export function offsetLabel(offset: string): string {
  const m = /^([+-])(\d\d):(\d\d)$/.exec(offset);
  if (m === null) return '';
  const [, sign, hours, minutes] = m;
  const h = Number(hours);
  if (h === 0 && minutes === '00') return 'UTC';
  return `UTC${sign}${h}${minutes === '00' ? '' : `:${minutes}`}`;
}

/** zoneLabel shows a player's zone with its offset now, as "UTC+2 · Europe/Berlin", or the zone alone. */
export function zoneLabel(zone: string, offset: string): string {
  const o = offsetLabel(offset);
  return o === '' ? zone : `${o} · ${zone}`;
}

/** roundSummary sums a round up for when it is folded away: its games, how many have a result, and its byes. */
export function roundSummary(matches: readonly { b: unknown; result: unknown }[]): string {
  const games = matches.filter((m) => m.b !== null);
  if (matches.length === 0) return 'no matches';
  const played = games.filter((m) => m.result !== null).length;
  const done = played === games.length ? 'all played' : played === 0 ? 'none played' : `${played} played`;
  const byes = matches.length - games.length;
  const bye = byes === 0 ? '' : byes === 1 ? ', and a bye' : `, and ${byes} byes`;
  return `${counted(games.length, 'game')}, ${done}${bye}`;
}

/** roundShown says whether a round's matches show: the newest round's unless its button hid them, an earlier one's only once its button showed them. toggled holds the round numbers whose button was pressed. */
export function roundShown(round: number, newest: number, toggled: ReadonlySet<number>): boolean {
  return (round === newest) !== toggled.has(round);
}

/** formatLabel describes an edition's format in words, its third-place match only where the knockout has semi-finals. */
export function formatLabel(f: BlitzFormat): string {
  const rounds = counted(f.swiss_rounds, 'Swiss round');
  if (f.knockout_size === 0) return tr('{rounds}, no knockout', { rounds });
  if (f.stepladder) {
    return hasThirdPlace(f)
      ? tr('{rounds}, then stepladder finals for the top {players} with a third-place match', { rounds, players: f.knockout_size })
      : tr('{rounds}, then stepladder finals for the top {players}', { rounds, players: f.knockout_size });
  }
  return hasThirdPlace(f)
    ? tr('{rounds}, then a top-{players} knockout with a third-place match', { rounds, players: f.knockout_size })
    : tr('{rounds}, then a top-{players} knockout', { rounds, players: f.knockout_size });
}

/** hasThirdPlace says whether a format's knockout ends with a third-place match: set, and of 4 players or more. */
export function hasThirdPlace(f: BlitzFormat): boolean {
  return f.third_place && f.knockout_size >= 4;
}

export type PairingMethod = components['schemas']['BlitzPairingMethod'];
export type PairingMethods = components['schemas']['BlitzPairingMethods'];

/** FIRST_METHODS are the methods round 1 may be paired by, in the order offered. */
export const FIRST_METHODS: readonly PairingMethod[] = ['dutch', 'timezone', 'dutch-timezone', 'random'];
/** LATER_METHODS are the methods the rounds after round 1 may be paired by, in the order offered. */
export const LATER_METHODS: readonly PairingMethod[] = ['dutch', 'timezone', 'dutch-timezone', 'random'];

export type PairingOrder = PairingMethods['first_order'];

/** ORDERS are what a method pairs by where it leaves a choice, in the order offered: the Dutch system's starting ranks, the tiebreak among equally close time zones. */
export const ORDERS: readonly { value: PairingOrder; label: string }[] = [
  { value: 'rating', label: tr('By rating') },
  { value: 'lot', label: tr('By lot') },
  { value: 'random', label: tr('Random') },
];

/** orderLabel names an order in a sentence: "by rating", "by lot", "random". */
export function orderLabel(o: PairingOrder): string {
  return { rating: tr('by rating'), lot: tr('by lot'), random: tr('random') }[o];
}

/** needsOrder says whether a method pairs by an order at all: every method but Random. */
export function needsOrder(m: PairingMethod): boolean {
  return m !== 'random';
}

/** ranksFixedBy says what fixes the starting ranks when round 1 is paired: the first of the two orders that is rating or lot, else a lot. */
export function ranksFixedBy(p: PairingMethods): 'rating' | 'lot' {
  for (const o of [p.first_order, p.later_order]) if (o === 'rating' || o === 'lot') return o;
  return 'lot';
}

/** PAIRING_METHODS names each pairing method; methodText says how it pairs a round. */
export const PAIRING_METHODS: Record<PairingMethod, { label: string }> = {
  dutch: { label: tr("FIDE's Dutch system") },
  'dutch-timezone': { label: tr('Dutch, time zones as tiebreak') },
  timezone: { label: tr('Closest time zones') },
  rating: { label: tr('Closest ratings') },
  random: { label: tr('Random') },
};

/** roundLine names a method with its order, as a round's one-line label: "Closest time zones, by lot"; Random alone. */
export function roundLine(m: PairingMethod, o: PairingOrder): string {
  return needsOrder(m) ? `${PAIRING_METHODS[m].label}, ${orderLabel(o)}` : PAIRING_METHODS[m].label;
}

/** methodText says in plain words how a method pairs round 1 (first: nobody has points yet) or a later round (later: within each score group) by the order. */
export function methodText(m: PairingMethod, when: 'first' | 'later', o: PairingOrder): string {
  const first = when === 'first';
  const ranks = { rating: tr('by rating'), lot: tr('drawn by lot'), random: tr('drawn afresh for this round') }[o];
  const tie = { rating: tr('the closest in rating'), lot: tr('the closest in the lot'), random: tr('chance') }[o];
  switch (m) {
    case 'dutch':
      return first
        ? tr('The players are ordered by starting rank, {ranks}, and split in two, and the top half plays the bottom half: the first against the first of the bottom half, the second against the second, and so on. Pairs change only to avoid a rematch.', { ranks })
        : tr('Players on the same points meet. Each score group is ordered by starting rank, {ranks}, and split in two, and the top half plays the bottom half: the first against the first of the bottom half, the second against the second, and so on. Pairs change only to avoid a rematch, and a player left over moves down to the next group.', { ranks });
    case 'dutch-timezone':
      return first
        ? tr('The players are ordered by starting rank, {ranks}, and the top half plays the bottom half; within that, each player meets the opponent in the bottom half closest to their time zone.', { ranks })
        : tr('Players on the same points meet. Each score group is ordered by starting rank, {ranks}, and the top half plays the bottom half; within that, each player meets the opponent in the bottom half closest to their time zone.', { ranks });
    case 'timezone':
      return first
        ? tr('Everyone meets the opponent closest to their time zone; among equally close ones, {tie} decides.', { tie })
        : tr('Players on the same points meet the opponent closest to their time zone; among equally close ones, {tie} decides.', { tie });
    case 'rating':
      return first ? tr('Everyone meets the opponent closest in rating.') : tr('Players on the same points meet the opponent closest in rating.');
    case 'random':
      return tr('Opponents are drawn by chance.');
  }
}

/** pairingSummary says in one line how an edition's rounds are paired: one method and order for every round, or round 1's and the later rounds'. */
export function pairingSummary(p: PairingMethods): string {
  const first = roundLine(p.first, p.first_order);
  const later = roundLine(p.later, p.later_order);
  return first === later ? tr('{pairing}, every round', { pairing: first }) : tr('Round 1: {first}; later rounds: {later}', { first, later });
}

/** fixedByLabel says what fixed the starting ranks: "by lot" or "by rating"; null before round 1. */
export function fixedByLabel(fixedBy: 'rating' | 'lot' | null): string | null {
  return fixedBy === null ? null : orderLabel(fixedBy);
}

/** startLabel is the starting-rank column's heading: "Lot" when lots fixed the ranks, "Seed" when ratings did; null before round 1. */
export function startLabel(fixedBy: 'rating' | 'lot' | null): string | null {
  return fixedBy === null ? null : fixedBy === 'lot' ? tr('Lot') : tr('Seed');
}

/** pointsText writes points in halves as a player reads them: 0, ½, 1, 2½. */
export function pointsText(n: number): string {
  const whole = Math.floor(n);
  if (n === whole) return String(n);
  return whole === 0 ? '½' : `${whole}½`;
}

/** bestOfScore writes a best-of-3 match's score by its games, a win 1 and a draw ½: "Ann 1½, Bob ½". */
export function bestOfScore(m: { a: string; b: string | null; games: readonly { result: 'a' | 'b' | 'draw' }[] }): string {
  const points = (side: 'a' | 'b') => m.games.reduce((sum, g) => sum + (g.result === side ? 1 : g.result === 'draw' ? 0.5 : 0), 0);
  return `${m.a} ${pointsText(points('a'))}, ${m.b ?? '?'} ${pointsText(points('b'))}`;
}

/** pointsList lists what each outcome is worth: "win 3, draw 1, loss 0, forfeit win 3, forfeit loss 0, bye 3, skip 0". */
export function pointsList(p: BlitzPoints): string {
  const outcomes: [string, number][] = [
    [tr('win'), p.win],
    [tr('draw'), p.draw],
    [tr('loss'), p.loss],
    [tr('forfeit win'), p.forfeit_win],
    [tr('forfeit loss'), p.forfeit_loss],
    [tr('bye'), p.bye],
    [tr('skip'), p.skip],
  ];
  return outcomes.map(([name, n]) => `${name} ${pointsText(n)}`).join(', ');
}

/** scoringSentence says how the standings score: FIDE's in the words the site has always used, an edition's own with every outcome. */
export function scoringSentence(p: BlitzPoints, fide: boolean): string {
  return fide ? tr('A win is 1 point, a draw a half, a bye 1.') : tr("This edition's points: {points}.", { points: pointsList(p) });
}

/** scoringLine is the scoring in a glance: "Win 1 · Draw ½ · Bye 1" for FIDE's, every outcome for an edition's own. */
export function scoringLine(p: BlitzPoints, fide: boolean): string {
  if (fide) return tr('Win {win} · Draw {draw} · Bye {bye}', { win: pointsText(p.win), draw: pointsText(p.draw), bye: pointsText(p.bye) });
  return tr('Win {win} · Draw {draw} · Loss {loss} · Forfeit win {forfeit_win} · Forfeit loss {forfeit_loss} · Bye {bye} · Skip {skip}', { win: pointsText(p.win), draw: pointsText(p.draw), loss: pointsText(p.loss), forfeit_win: pointsText(p.forfeit_win), forfeit_loss: pointsText(p.forfeit_loss), bye: pointsText(p.bye), skip: pointsText(p.skip) });
}

/** STEPLADDER_IN is how many players are still in at each round of stepladder finals, those sitting it out included. */
const STEPLADDER_IN = [8, 6, 4, 2];

/** knockoutPlayers is how many players are still in at a round of the knockout, or null for a round outside it. */
export function knockoutPlayers(round: number, f: { swiss_rounds: number; knockout_size: number; stepladder?: boolean }): number | null {
  const k = round - f.swiss_rounds;
  if (k < 1 || f.knockout_size === 0) return null;
  if (f.stepladder === true) return STEPLADDER_IN[k - 1] ?? null;
  const players = f.knockout_size / 2 ** (k - 1);
  return players < 2 ? null : players;
}

/** knockoutStage names a knockout round by how many still play in it (Final, Semi-finals, Quarter-finals, Round of 16), a stepladder's rounds before its semi-finals by their number (Knockout round 1), or null for a round outside the knockout. */
export function knockoutStage(round: number, f: BlitzFormat): string | null {
  const players = knockoutPlayers(round, f);
  if (players === null) return null;
  if (f.stepladder && players > 4) return tr('Knockout round {round}', { round: round - f.swiss_rounds });
  return { 2: tr('Final'), 4: tr('Semi-finals'), 8: tr('Quarter-finals') }[players] ?? tr('Round of {players}', { players });
}

/** roundTitle names a round: "Round 3", or "Round 9 · Quarter-finals" in the knockout. */
export function roundTitle(round: number, f: BlitzFormat): string {
  const stage = knockoutStage(round, f);
  return stage === null ? tr('Round {round}', { round }) : tr('Round {round} · {stage}', { round, stage });
}

/** matchTitle names a match by its round and, in the knockout, by its place in the bracket (slot, from 0): "Round 3", "Round 7 · Semi-final 2", "Round 7 · Round of 16, match 3", "Round 8 · Third-place match"; a knockout match without a place, or a stepladder's seed sitting the round out, by its round's stage. */
export function matchTitle(round: number, f: BlitzFormat, m: { slot: number | null; third_place: boolean }): string {
  if (m.third_place) return tr('Round {round} · Third-place match', { round });
  const stage = knockoutStage(round, f);
  const players = knockoutPlayers(round, f);
  if (stage === null || players === null || players === 2 || m.slot === null || (f.stepladder && m.slot > 1)) return roundTitle(round, f);
  const n = m.slot + 1;
  const single = f.stepladder && players > 4 ? undefined : { 4: tr('Semi-final'), 8: tr('Quarter-final') }[players];
  return single === undefined ? tr('Round {round} · {stage}, match {number}', { round, stage, number: n }) : tr('Round {round} · {stage} {number}', { round, stage: single, number: n });
}

/** seededName writes a knockout player with their seed, as "(1) Ann", or the name alone without one. */
export function seededName(name: string, seed: number | null): string {
  return seed === null ? name : `(${seed}) ${name}`;
}

/** reachedLabel says how far an edition has got: "Pairing not started", the latest published round's title, or "Finished: champion Ann". */
export function reachedLabel(round: number | null, f: BlitzFormat, champion: string | null): string {
  if (champion !== null) return tr('Finished: champion {champion}', { champion });
  return round === null ? tr('Pairing not started') : roundTitle(round, f);
}

/** lastTieBreak names what orders the players every tie-break leaves level, by what fixed the starting ranks: "the lot" or "the seed". */
export function lastTieBreak(fixedBy: 'rating' | 'lot'): string {
  return fixedBy === 'lot' ? tr('the lot') : tr('the seed');
}

/** drawLabel says which ranks the lot or the seed ordered, for a standing in a shared place: "Ranks 8–9 were ordered by the lot"; null for a rank held alone, and before round 1 fixed the ranks (fixedBy null), when nothing orders them. */
export function drawLabel(s: { place_from: number; place_to: number }, fixedBy: 'rating' | 'lot' | null): string | null {
  return s.place_from === s.place_to || fixedBy === null ? null : tr('Ranks {first}–{last} were ordered by {tie}', { first: s.place_from, last: s.place_to, tie: lastTieBreak(fixedBy) });
}

/** TIE_BREAKS are the steps that separate players on the same points, in the order they apply, each said in plain words. */
export const TIE_BREAKS: readonly { label: string; about: string }[] = [
  { label: tr('Direct Encounter'), about: tr('The games among the tied players, when they have all met each other.') },
  { label: 'Buchholz Cut 1', about: tr("The sum of the opponents' scores, the lowest left out.") },
  { label: 'Buchholz', about: tr("The sum of all the opponents' scores.") },
  { label: 'Sonneborn-Berger', about: tr('The scores of the opponents beaten, plus half the scores of those drawn.') },
  { label: tr("Opponents' Buchholz"), about: tr("The sum of the opponents' Buchholz.") },
  { label: tr("Opponents' Sonneborn-Berger"), about: tr("The sum of the opponents' Sonneborn-Berger.") },
  { label: tr('The lot'), about: tr('The starting ranks fixed when round 1 is paired, the lower first: lots drawn for everyone, or the seed when they follow the ratings.') },
];

/** UNPLAYED_NOTE says how a bye, a forfeit or a missed round counts in the tie-breaks. */
export const UNPLAYED_NOTE = tr("A bye, a forfeit or a missed round counts as a game against an opponent on the player's own score.");

export type BlitzStanding = components['schemas']['BlitzStanding'];

/** roundsPlayed counts the rounds a player played: games plus forfeit outcomes. */
export function roundsPlayed(s: Pick<BlitzStanding, 'games' | 'forfeit_wins' | 'forfeit_losses'>): number {
  return s.games + s.forfeit_wins + s.forfeit_losses;
}

/** roundsNote explains forfeit outcomes included in the Rounds column, or null when none. */
export function roundsNote(s: Pick<BlitzStanding, 'forfeit_wins' | 'forfeit_losses'>): string | null {
  const parts: string[] = [];
  if (s.forfeit_wins > 0) parts.push(counted(s.forfeit_wins, "round won by opponent's forfeit", "rounds won by opponents' forfeit"));
  if (s.forfeit_losses > 0) parts.push(counted(s.forfeit_losses, 'round lost by forfeit', 'rounds lost by forfeit'));
  return parts.length > 0 ? tr('Includes {parts}', { parts: parts.join(', ') }) : null;
}

/** STANDING_COLUMNS are the standings tables' sortable columns, on the site and in admin. */
/** resultsLabel formats a standing's non-forfeit record as Win-Loss-Tie. */
export function resultsLabel(s: Pick<BlitzStanding, 'wins' | 'losses' | 'draws'>): string {
  return `${s.wins}-${s.losses}-${s.draws}`;
}

/** pointsNote explains points scored outside played games (forfeits and byes), or null when none. */
export function pointsNote(s: Pick<BlitzStanding, 'forfeit_points' | 'bye_points'>): string | null {
  const parts: string[] = [];
  if (s.forfeit_points > 0) parts.push(counted(s.forfeit_points, "point by opponent's forfeit", "points by opponents' forfeit"));
  if (s.bye_points > 0) parts.push(counted(s.bye_points, 'point by bye', 'points by bye'));
  return parts.length > 0 ? parts.join(', ') : null;
}

export const STANDING_COLUMNS: SortColumns<BlitzStanding, 'rank' | 'player' | 'start' | 'points' | 'played' | 'results' | 'byes' | 'cut1' | 'buchholz' | 'sb'> = {
  rank: { value: (s) => s.rank, first: 'asc' },
  start: { value: (s) => s.starting_rank, first: 'asc' },
  player: { value: (s) => s.name, first: 'asc' },
  points: { value: (s) => s.points, first: 'desc' },
  played: { value: (s) => roundsPlayed(s), first: 'desc' },
  results: { value: (s) => [s.wins, s.draws, s.games], first: 'desc' },
  byes: { value: (s) => s.byes, first: 'desc' },
  cut1: { value: (s) => s.buchholz_cut1, first: 'desc' },
  buchholz: { value: (s) => s.buchholz, first: 'desc' },
  sb: { value: (s) => s.sonneborn_berger, first: 'desc' },
};

/** EditionRow is what an editions list shows of an edition, on the site and in admin. */
export type EditionRow = { name: string; edition: string; format: BlitzFormat; round: number | null; champion: string | null; entrants: number };

/** EDITION_COLUMNS are an editions list's sortable columns; reached puts a champion first, then the latest round. */
export const EDITION_COLUMNS: SortColumns<EditionRow, 'tournament' | 'edition' | 'format' | 'reached' | 'players'> = {
  tournament: { value: (e) => e.name, first: 'asc' },
  edition: { value: (e) => e.edition, first: 'desc' },
  format: { value: (e) => [e.format.swiss_rounds, e.format.knockout_size], first: 'desc' },
  reached: { value: (e) => [e.champion === null ? 0 : 1, e.round], first: 'desc' },
  players: { value: (e) => e.entrants, first: 'desc' },
};

/** offsetMinutes reads a UTC offset ("+05:30") as minutes east of UTC; null for none (''). */
export function offsetMinutes(offset: string): number | null {
  const m = /^([+-])(\d{2}):(\d{2})$/.exec(offset);
  if (m === null) return null;
  return (m[1] === '-' ? -1 : 1) * (Number(m[2]) * 60 + Number(m[3]));
}

/** EntrantRow is what an entrants table shows of every entrant, on the site and in admin. */
export type EntrantRow = { name: string; zone: string; utc_offset: string; rating: number | null; starting_rank: number | null };

/** ENTRANT_COLUMNS are an entrants table's sortable columns; zone sorts west to east, then by the zone's name. */
export const ENTRANT_COLUMNS: SortColumns<EntrantRow, 'player' | 'zone' | 'rating' | 'start'> = {
  player: { value: (e) => e.name, first: 'asc' },
  zone: { value: (e) => [offsetMinutes(e.utc_offset), e.zone], first: 'asc' },
  rating: { value: (e) => e.rating, first: 'desc' },
  start: { value: (e) => e.starting_rank, first: 'asc' },
};
