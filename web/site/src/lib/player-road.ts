/** A player's road page: the tournaments they entered, the one shown and its address, their games in it in order, and a ladder's climb. */
import type { CatalogueGame, CatalogueGames, PlayerResult } from '@ttac/shared/ratings';
import { outcomeNote } from './catalogue-view';
import { whereIn } from './results';

/** Entered is a tournament a player was in, with the seasons they played, oldest first. */
export interface Entered {
  slug: string;
  name: string;
  /** A ladder is one climb through all its seasons. */
  ladder: boolean;
  /** What it calls its seasons, empty for the default. */
  word: string;
  seasons: { label: string }[];
}

/** roadHref is the address of a player's road page, open on one season of a tournament when at names it. */
export function roadHref(player: string, at?: { slug: string; season: string }): string {
  return `/ratings/player/road/?${new URLSearchParams({ name: player, ...(at && { t: at.slug, s: at.season }) })}`;
}

/** tournamentsEntered lists the tournaments in a player's results that the site has a page for, the latest played first. */
export function tournamentsEntered(results: readonly PlayerResult[]): Entered[] {
  const found = new Map<string, Entered>();
  for (const r of results.filter((x) => x.shown).sort((a, b) => b.last_played.localeCompare(a.last_played))) {
    const t = found.get(r.slug) ?? { slug: r.slug, name: r.tournament, ladder: r.kind === 'ladder', word: r.season_name, seasons: [] };
    if (!t.seasons.some((s) => s.label === r.season)) t.seasons.unshift({ label: r.season });
    found.set(r.slug, t);
  }
  return [...found.values()];
}

/** roadShown is the tournament and season asked for where the player was in it, else the latest they were in; null with none. */
export function roadShown(all: readonly Entered[], slug: string | null, season: string | null): { entered: Entered; season: string } | null {
  const entered = all.find((t) => t.slug === slug) ?? all[0];
  const label = (entered?.seasons.find((s) => s.label === season) ?? entered?.seasons.at(-1))?.label;
  return entered === undefined || label === undefined ? null : { entered, season: label };
}

/** allPages gathers a list of games the API gives in pages. */
export async function allPages(load: (page: number) => Promise<Pick<CatalogueGames, 'pages' | 'games'>>): Promise<CatalogueGame[]> {
  const first = await load(1);
  const rest = await Promise.all(Array.from({ length: Math.max(0, first.pages - 1) }, (_, i) => load(i + 2)));
  return [first, ...rest].flatMap((p) => p.games);
}

/** RoadGame is one game on a player's road. */
export interface RoadGame {
  id: number;
  date: string;
  season: string;
  stage: string;
  group: string;
  /** The rung it was on, counted from 1, the highest; null where it is not known. */
  level: number | null;
  /** The player's place at the table, null until it is played. */
  place: number | null;
  seats: { name: string; score: number; note: string; me: boolean }[];
}

const SHOWN = new Set<CatalogueGame['state']>(['played', 'unconfirmed', 'running']);

/** roadGames turns a player's games, newest first as the API gives them, into their road, each with its rung from their results. */
export function roadGames(games: readonly CatalogueGame[], player: string, results: readonly PlayerResult[]): RoadGame[] {
  const isMe = (name: string) => name.toLowerCase() === player.toLowerCase();
  const levelOf = (g: CatalogueGame) => results.find((r) => r.season === g.season && r.group === g.group && (r.edition === g.season || r.edition === g.stage))?.level ?? null;
  return games
    .filter((g) => SHOWN.has(g.state))
    .map((g) => {
      const mine = g.seats.find((s) => isMe(s.name));
      return {
        id: g.match_id,
        date: g.date,
        season: g.season,
        stage: g.stage,
        group: g.group,
        level: levelOf(g),
        place: g.state === 'running' || mine === undefined ? null : 1 + g.seats.filter((s) => s.score > mine.score).length,
        seats: g.seats.map((s) => ({ name: s.name, score: s.score, note: outcomeNote(s.outcome), me: s === mine })),
      };
    })
    .reverse();
}

/** gamesByStage puts a season's games under the stage and group they were in, in the order those began. */
export function gamesByStage(games: readonly RoadGame[]): { name: string; games: RoadGame[] }[] {
  const stages = new Map<string, RoadGame[]>();
  for (const g of games) {
    const name = whereIn(g.stage, g.group);
    stages.set(name, [...(stages.get(name) ?? []), g]);
  }
  return [...stages].map(([name, inIt]) => ({ name, games: inIt }));
}

/** climbPoints places a ladder's games: a column each from the first, and rows down from the highest rung reached; a game with no known rung keeps the row before it. */
export function climbPoints(games: readonly { level: number | null }[]): { column: number; row: number }[] {
  const known = games.flatMap((g) => (g.level === null ? [] : [g.level]));
  const top = Math.min(...known);
  let level = known[0] ?? 0;
  return games.map((g, column) => {
    level = g.level ?? level;
    return { column, row: known.length === 0 ? 0 : level - top };
  });
}
