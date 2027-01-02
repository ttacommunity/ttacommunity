/** A player's own blitz match: reading it, what its box says game by game, about best of 3, its agreed time and a stepladder's opponent choice, its row in the pairings, and the requests that answer them. */
import { tr } from '@ttac/shared/i18n';
import type { components } from '@ttac/shared/api';
import { bestOfScore, resultSummary, seededName, type BlitzPlayedGame, type BlitzResult } from '@ttac/shared/blitz';
import { clockIn, formatInstant, formatTime } from '@ttac/shared/time';
import { AccountApiError, change, failureMessage, type Done } from './account';
import type { YourRow } from './blitz';

export type MyBlitzMatch = components['schemas']['MyBlitzMatch'];
export type MyBlitz = components['schemas']['MyBlitz'];
export type MyBlitzGame = components['schemas']['MyBlitzGame'];
export type OpponentChoice = components['schemas']['BlitzOpponentChoice'];
export type BestOfAction = components['schemas']['BlitzBestOfAction'];
export type TimeAction = components['schemas']['BlitzTimeAction'];

function url(base: string, path: string): string {
  return base.replace(/\/+$/, '') + path;
}

function matchPath(slug: string, edition: string, id: number, end: string): string {
  return `/v1/me/blitz/${encodeURIComponent(slug)}/${encodeURIComponent(edition)}/matches/${id}/${end}`;
}

/** markBlitzSeen records that the signed-in player saw their blitz game, so their menu stops counting what they were told before; false when the api refused. */
export async function markBlitzSeen(base: string, fetchFn: typeof fetch = fetch): Promise<boolean> {
  const res = await fetchFn(`${base}/v1/me/blitz/seen`, { method: 'POST', credentials: 'include' });
  return res.ok;
}

/** fetchMyBlitz returns the signed-in player's match in the edition's latest round (null for none); null when nobody is signed in. */
export async function fetchMyBlitz(base: string, slug: string, edition: string, fetchFn: typeof fetch = fetch): Promise<MyBlitz | null> {
  const res = await fetchFn(url(base, `/v1/me/blitz/${encodeURIComponent(slug)}/${encodeURIComponent(edition)}`), { credentials: 'include' });
  if (res.status === 401) return null;
  if (!res.ok) throw new AccountApiError(res.status, await failureMessage(res));
  return (await res.json()) as MyBlitz;
}

/** answerBestOf proposes best of 3, accepts or declines the opponent's proposal, or withdraws the player's own. */
export function answerBestOf(base: string, slug: string, edition: string, id: number, answer: BestOfAction, fetchFn: typeof fetch = fetch): Promise<Done> {
  return change(fetchFn, base, 'POST', matchPath(slug, edition, id, 'best-of'), { answer });
}

/** chooseOpponent says whom the signed-in player, joining a stepladder next, meets: match is the bye they sat out with, opponent the entrant. */
export function chooseOpponent(base: string, slug: string, edition: string, match: number, opponent: number, fetchFn: typeof fetch = fetch): Promise<Done> {
  return change(fetchFn, base, 'POST', matchPath(slug, edition, match, 'opponent'), { opponent });
}

/** choiceText says what the choosing player may do: choose, with who they meet if they do not, or change the choice made. */
export function choiceText(c: OpponentChoice): string {
  const name = (p: OpponentChoice['by']) => seededName(p.name, p.seed);
  const chosen = c.options.find((o) => o.entrant === c.chosen);
  if (chosen !== undefined) return tr('You chose {player}. You can change it until the organisers pair the next round.', { player: name(chosen) });
  const fallback = c.options[0];
  return tr('You join the next round, and as the higher seed you choose your opponent. If you do not choose before the organisers pair it, you meet {player}, the lowest seed left.', { player: fallback === undefined ? '' : name(fallback) });
}

/** answerTime proposes a time (a UTC instant) for the player's match with a message, or accepts the opponent's proposal of that time. */
export function answerTime(base: string, slug: string, edition: string, id: number, answer: TimeAction, startsAt: string, message: string, fetchFn: typeof fetch = fetch): Promise<Done> {
  const body = answer === 'propose' ? { answer, starts_at: startsAt, message } : { answer, starts_at: startsAt };
  return change(fetchFn, base, 'POST', matchPath(slug, edition, id, 'time'), body);
}

/** whenText writes an instant on the player's clocks, labelled, and on the opponent's too when the browser reads their zone and its clocks differ. */
function whenText(instant: string, zones: { mine: string; theirs: string }, opponent: string): string {
  const mine = formatInstant(instant, zones.mine);
  const theirs = clockIn(zones.theirs, instant);
  const same = clockIn(zones.mine, instant);
  if (theirs === null || (same !== null && same.day === theirs.day && same.clock === theirs.clock)) return mine;
  return tr('{mine}, {theirs} for {opponent}', { mine, theirs: formatTime(instant, zones.theirs), opponent });
}

/** timeStatus says where the time of the player's match stands at now (ms): nothing proposed, a proposal waiting (theirs or the opponent's), one passed, or agreed; each time on the player's clocks (zones.mine) and the opponent's (zones.theirs). '' for a bye. */
export function timeStatus(m: MyBlitzMatch, zones: { mine: string; theirs: string }, now: number): string {
  if (m.b === null) return '';
  const { theirs } = sides(m);
  const t = m.time;
  if (t === null) return m.time_actions.length === 0 ? '' : tr('No time agreed yet. Propose one to {opponent}.', { opponent: theirs });
  const when = whenText(t.starts_at, zones, theirs);
  if (t.agreed) return tr('Agreed: {when}. Either of you can propose another time.', { when });
  if (t.proposed_by === m.me) return tr('You proposed {when}. {opponent} can accept it or propose another.', { when, opponent: theirs });
  if (Date.parse(t.starts_at) <= now) return tr('{opponent} proposed {when}, which has passed: propose another.', { opponent: theirs, when });
  return tr('{opponent} proposes {when}.', { opponent: theirs, when });
}

/** sides names the player and their opponent. */
function sides(m: { a: string; b: string | null; me: 'a' | 'b' }): { mine: string; theirs: string } {
  return m.me === 'a' ? { mine: m.a, theirs: m.b ?? '' } : { mine: m.b ?? '', theirs: m.a };
}

/** GameView is one game of the player's match as its line reads it: the sides, its result (the match's, for a one-game match), the game played, and whether the match is played on CGE. */
type GameView = {
  a: string;
  b: string | null;
  me: 'a' | 'b';
  result: BlitzResult | null;
  ruled: boolean;
  game: BlitzPlayedGame | null;
};

/** gameStatus says where a game stands: '' for one not yet played, whose state the box shows beside it. */
function gameStatus(m: GameView): string {
  if (m.b === null) return tr('You have the bye this round.');
  if (m.result === null) return '';
  return tr('Result: {result}.', { result: resultSummary(m) });
}

/** GameLine is one line of the player's box: the game it is about (0 for the match), its heading ('' in a one-game match), what it says, and the game played (null for none yet). */
export type GameLine = { number: number; heading: string; text: string; game: BlitzPlayedGame | null };

/** gameLines says where the player's match stands, game by game: one line for a one-game match (or a bye); for a best of 3, a line per game played (the ready bar shows the next), and the organisers' ruling if they decided it. */
export function gameLines(m: MyBlitzMatch): GameLine[] {
  const unplayed: GameView = { ...m, result: null, ruled: false, game: null };
  const ofGame = (g: MyBlitzGame): GameView => ({ ...m, ...g, ruled: false });
  const line = (number: number, heading: string, v: GameView): GameLine => ({ number, heading, text: gameStatus(v), game: v.game });
  if (m.best_of === 1) {
    const g = m.games[0];
    return [line(1, '', { ...(g === undefined ? unplayed : ofGame(g)), result: m.result, ruled: m.ruled })];
  }
  const lines = m.games.map((g) => line(g.number, tr('Game {number}', { number: g.number }), ofGame(g)));
  if (m.ruled) lines.push({ number: 0, heading: '', text: tr('An organiser decided the match: {player} goes through.', { player: (m.result === 'a' ? m.a : m.b) ?? '' }), game: null });
  return lines;
}

/** BEST_OF_LABELS name each best-of-3 answer's button. */
export const BEST_OF_LABELS: Record<BestOfAction, string> = { propose: tr('Propose best of 3'), withdraw: tr('Withdraw proposal'), accept: tr('Accept best of 3'), decline: tr('Decline') };

/** bestOfStatus says where best of 3 stands for the player's match: what they may propose or answer, or the score once agreed and who goes through; '' when it is not offered or settled as one game. */
export function bestOfStatus(m: MyBlitzMatch): string {
  const { theirs } = sides(m);
  const rule = tr('a win is 1 and a draw ½, the first to 2 goes through, and the higher seed if level after three');
  if (m.b === null) return '';
  if (m.best_of === 3) {
    const score = tr('Best of 3: {score}.', { score: bestOfScore(m) });
    return m.result !== null && !m.ruled ? `${score} ${tr('{player} goes through.', { player: m.result === 'a' ? m.a : m.b })}` : score;
  }
  if (m.best_of_actions.includes('propose')) return tr("This round's matches may be best of 3 if you and {opponent} both agree before game 1: {rule}.", { opponent: theirs, rule });
  if (m.best_of_actions.includes('withdraw')) return tr('You proposed best of 3. {opponent} can accept it until game 1 is played.', { opponent: theirs });
  if (m.best_of_actions.includes('accept')) return tr('{opponent} proposes best of 3: {rule}. Accept it before game 1, or decline to play one game.', { opponent: theirs, rule });
  return '';
}

/** yourRow marks the player's game in the pairings; null for no game. */
export function yourRow(m: MyBlitzMatch | null): YourRow | null {
  if (m === null) return null;
  return { round: m.round, sideA: m.a, label: tr('Your game') };
}
