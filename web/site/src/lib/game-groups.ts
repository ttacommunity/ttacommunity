/** The groups of a stage without a table: the cards they are shown as, and finding a player in them. */
import { tr } from '@ttac/shared/i18n';
import { count } from '@ttac/shared/numbers';
import type { GameGroup } from '@ttac/shared/ratings';
import { outcomeNote } from './catalogue-view';
import { stateLabel } from './progress';
import { tableTitle } from './season-tables';

type Game = GameGroup['games'][number];
type Seat = Game['seats'][number];
export type GroupStatus = GameGroup['status'];

/** CardRow is a player's line: in a game, their place, score and how they ended; in a match, the games they won and their score in each. */
export interface CardRow {
  name: string;
  place: number | null;
  score: number | null;
  note: string;
  won: number | null;
  scores: string[];
}

/** GameCard is one table of the page: a game, a match of several, or only the players where nothing is finished. game is its number when its group holds separate games. */
export interface GameCard {
  group: string;
  game: number | null;
  status: GroupStatus;
  kind: 'game' | 'match' | 'players';
  rows: CardRow[];
}

const row = (name: string, over: Partial<CardRow> = {}): CardRow => ({ name, place: null, score: null, note: '', won: null, scores: [], ...over });

/** cardsOf turns groups into cards, in order: one a group, or one a game where a group holds games between different players. */
export function cardsOf(groups: readonly GameGroup[]): GameCard[] {
  return groups.flatMap((g): GameCard[] => {
    if (g.match) return [matchCard(g)];
    const [only, ...others] = g.games;
    if (only === undefined) return [{ group: g.name, game: null, status: g.status, kind: 'players', rows: g.players.map((p) => row(p.name)) }];
    if (others.length === 0) return [{ ...gameCard(g.name, only), status: g.status }];
    return g.games.map((x, at) => ({ ...gameCard(g.name, x), game: x.number ?? at + 1 }));
  });
}

/** matchCard is a match, each player with a score, or how they ended, for every game played. */
function matchCard(g: GameGroup): GameCard {
  const played = g.games.filter((x) => x.state === 'played');
  const result = (s: Seat | undefined) => (s === undefined ? '—' : s.score !== null ? count(s.score) : outcomeNote(s.outcome) || '—');
  const rows = g.players.map((p, at) => row(p.name, { won: p.won, scores: played.map((x) => result(x.seats[at])) }));
  return { group: g.name, game: null, status: g.status, kind: 'match', rows };
}

/** gameCard is one game, its players alone until it is played. */
function gameCard(group: string, x: Game): GameCard {
  const rows = x.seats.map((s) => row(s.name, { place: s.place, score: s.score, note: outcomeNote(s.outcome) }));
  const status = x.state === 'played' ? 'finished' : x.state === 'running' ? 'running' : 'waiting';
  return { group, game: null, status, kind: x.state === 'played' ? 'game' : 'players', rows };
}

/** cardTitle names a card by its group, with its game when the group holds several; one with no name by its game, stage or season. */
export function cardTitle(card: GameCard, stage: string, season: string): string {
  if (card.game === null) return tableTitle(card.group, stage, season);
  const game = tr('Game {number}', { number: card.game });
  return card.group === '' ? game : `${card.group} · ${game}`;
}

/** findCards keeps the cards with a player whose name holds the text searched, or all of them for none. */
export function findCards(cards: readonly GameCard[], search: string): GameCard[] {
  const text = search.trim().toLowerCase();
  return cards.filter((c) => text === '' || c.rows.some((r) => r.name.toLowerCase().includes(text)));
}

/** homeCard is the card a player is taken to: the last they are still playing in, else the last they are in. */
export function homeCard(cards: readonly GameCard[], player: string): GameCard | undefined {
  const theirs = cards.filter((c) => c.rows.some((r) => r.name.toLowerCase() === player.toLowerCase()));
  return theirs.findLast((c) => c.status !== 'finished') ?? theirs.at(-1);
}

/** comparableIn lists a card's players who can be compared: all but deleted accounts. */
export function comparableIn(card: GameCard): string[] {
  return card.rows.map((r) => r.name).filter((name) => name !== 'Deleted player');
}

const STATUSES: readonly GroupStatus[] = ['finished', 'running', 'waiting'];

/** statusLabel names a group's status. */
export function statusLabel(status: GroupStatus): string {
  return status === 'waiting' ? tr('Not started') : stateLabel(status);
}

/** statusCounts says how many are finished, running and not started, leaving out a status none has. */
export function statusCounts(statuses: readonly GroupStatus[]): string {
  return STATUSES.map((status) => ({ status, n: statuses.filter((s) => s === status).length }))
    .filter(({ n }) => n > 0)
    .map(({ status, n }) => tr('{state}: {count}', { state: statusLabel(status), count: count(n) }))
    .join(' · ');
}
