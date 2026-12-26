/** A player's own blitz match: reading it, what its box says game by game and about best of 3, its row in the pairings, and the request that answers best of 3. */
import { tr } from '@ttac/shared/i18n';
import type { components } from '@ttac/shared/api';
import { bestOfScore, resultSummary, type BlitzPlayedGame, type BlitzResult } from '@ttac/shared/blitz';
import { AccountApiError, change, failureMessage, type Done } from './account';
import type { YourRow } from './blitz';

export type MyBlitzMatch = components['schemas']['MyBlitzMatch'];
export type MyBlitz = components['schemas']['MyBlitz'];
export type MyBlitzGame = components['schemas']['MyBlitzGame'];
export type BestOfAction = components['schemas']['BlitzBestOfAction'];

function url(base: string, path: string): string {
  return base.replace(/\/+$/, '') + path;
}

function matchPath(slug: string, edition: string, id: number, end: string): string {
  return `/v1/me/blitz/${encodeURIComponent(slug)}/${encodeURIComponent(edition)}/matches/${id}/${end}`;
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
  cge: MyBlitzMatch['cge'];
};

/** gameStatus says where a game stands: '' for one on CGE not yet played, whose state the box shows beside it. */
function gameStatus(m: GameView): string {
  if (m.b === null) return tr('You have the bye this round.');
  if (m.result === null) return m.cge !== null ? '' : tr('An organiser records this game once it is played.');
  const result = resultSummary(m);
  return m.cge !== null ? tr('Result: {result}.', { result }) : tr('An organiser recorded this result: {result}.', { result });
}

/** GameLine is one line of the player's box: the game it is about (0 for the match), its heading ('' in a one-game match), what it says, and the game played (null for none yet). */
export type GameLine = { number: number; heading: string; text: string; game: BlitzPlayedGame | null };

/** gameLines says where the player's match stands, game by game: one line for a one-game match (or a bye); for a best of 3, a line per game played, one for the next game when an organiser records it (on CGE the ready bar shows it), and the organisers' ruling if they decided it. */
export function gameLines(m: MyBlitzMatch): GameLine[] {
  const unplayed: GameView = { ...m, result: null, ruled: false, game: null };
  const ofGame = (g: MyBlitzGame): GameView => ({ ...m, ...g, ruled: false });
  const line = (number: number, heading: string, v: GameView): GameLine => ({ number, heading, text: gameStatus(v), game: v.game });
  if (m.best_of === 1) {
    const g = m.games[0];
    return [line(1, '', { ...(g === undefined ? unplayed : ofGame(g)), result: m.result, ruled: m.ruled })];
  }
  const lines = m.games.map((g) => line(g.number, tr('Game {number}', { number: g.number }), ofGame(g)));
  if (m.result === null && !m.ruled && m.cge === null) {
    const next = m.next_game ?? m.games.length + 1;
    lines.push(line(next, tr('Game {number}', { number: next }), unplayed));
  }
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

/** yourRow marks the player's game in the pairings, asking for their answer while the opponent proposes best of 3; null for no game. */
export function yourRow(m: MyBlitzMatch | null): YourRow | null {
  if (m === null) return null;
  const label = m.cge === null && m.best_of_actions.includes('accept') ? tr('Your game: answer the best-of-3 proposal') : tr('Your game');
  return { round: m.round, sideA: m.a, label };
}
