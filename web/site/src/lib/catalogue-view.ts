/** The Tournaments page: which tournament the address asks for, its links, how its figures are written, and its games as table rows. */
import { tr } from '@ttac/shared/i18n';
import { count, ordinal } from '@ttac/shared/numbers';
import { stageAt } from './progress';
import type { CatalogueGame, CatalogueSeason, CGETournament, GamesFilter } from '@ttac/shared/ratings';
import { majorName } from './tournament-series';
import type { SortColumns } from '@ttac/shared/sort';
import type { GameRow } from './games-table';

/** catalogueHref returns the address of the Tournaments list, or of one tournament. */
export function catalogueHref(slug?: string): string {
  return slug === undefined ? '/tournaments/' : `/tournaments/?t=${encodeURIComponent(slug)}`;
}

/** cgeButtons are a tournament's header buttons to CGE's website: the pages of its latest season that has any, seasons given oldest first, numbered when there are several. */
export function cgeButtons(seasons: readonly Pick<CatalogueSeason, 'cge_pages'>[]): { href: string; label: string }[] {
  const pages = seasons.findLast((s) => s.cge_pages.length > 0)?.cge_pages ?? [];
  return pages.map((href, i) => ({ href, label: pages.length > 1 ? `CGE ${i + 1}` : 'CGE' }));
}

/** tournamentGameHref returns the address of a tournament's page with its games narrowed to where one game sits, that game singled out. */
export function tournamentGameHref(g: { tournament: string; season: string; stage: string; group: string; match_id: number }): string {
  const q = new URLSearchParams({ t: g.tournament, season: g.season, stage: g.stage, group: g.group, game: String(g.match_id) });
  return `/tournaments/?${q}`;
}

/** linkedGames reads the games filter and the game an address from tournamentGameHref names; every game on page 1, and no game, otherwise. */
export function linkedGames(search: URLSearchParams): { filter: GamesFilter; game: number | null } {
  const game = Number(search.get('game') ?? '');
  if (!Number.isSafeInteger(game) || game < 1) return { filter: { page: 1 }, game: null };
  const text = (key: string) => search.get(key) ?? '';
  return { filter: { season: text('season'), stage: text('stage'), group: text('group'), page: 1, game }, game };
}

/** spanYears writes the years between two YYYY-MM-DD days: "2024", or "2019 – 2026". */
export function spanYears(first: string, last: string): string {
  const [a, b] = [first.slice(0, 4), last.slice(0, 4)];
  return a === b ? a : `${a} – ${b}`;
}

type Dated = { first_game: string | null; last_game: string | null };

/** seasonDates shows a season's first and last game, or that it has none (a season added for its note). */
export function seasonDates(s: Dated): string {
  return s.first_game === null || s.last_game === null ? tr('No games recorded') : `${s.first_game} – ${s.last_game}`;
}

/** activeYears gives the years from the first to the last game of the seasons that have games, or a dash. */
export function activeYears(seasons: readonly Dated[]): string {
  const firsts = seasons.flatMap((s) => (s.first_game === null ? [] : [s.first_game])).sort();
  const lasts = seasons.flatMap((s) => (s.last_game === null ? [] : [s.last_game])).sort();
  const first = firsts[0];
  const last = lasts[lasts.length - 1];
  return first === undefined || last === undefined ? '—' : spanYears(first, last);
}

/** latestPodium is the label of the latest season with a podium, of seasons oldest first; null without one. */
export function latestPodium(seasons: readonly Pick<CatalogueSeason, 'label' | 'podium'>[]): string | null {
  return seasons.filter((s) => s.podium.length > 0).at(-1)?.label ?? null;
}

/** stageName names a stage; "" is a season's only or main stage. */
export function stageName(label: string): string {
  return label === '' ? tr('Main stage') : label;
}

/** seasonName names a season in the tournament's word: "Season 24", "Edition 1 (2024)"; a year ("2026") or a named one ("Grand Prix 2023") as it is. */
export function seasonName(label: string, word = tr('Season')): string {
  return /^\d/.test(label) && !/^\d{4}\b/.test(label) ? `${tr(word)} ${label}` : label;
}

/** placeLabel names a podium place as the Hall of Fame's cup honours do. */
export function placeLabel(place: number): string {
  return [`🥇 ${tr('Champion')}`, `🥈 ${tr('Runner-Up')}`, `🥉 ${tr('3rd Place')}`][place - 1] ?? ordinal(place);
}

/** cgeYears writes the years a CGE tournament ran: "2024 – 2025", "2023", "2026 –" while running, or "". */
export function cgeYears(started: string | null, finished: string | null): string {
  if (started !== null && finished !== null) return spanYears(started, finished);
  if (finished !== null) return finished.slice(0, 4);
  return started === null ? '' : `${started.slice(0, 4)} –`;
}

/** cardName names a tournament as its card does: a major by the Hall of Fame's name, marked (Not Rated) when it is
 * shown without being rated. */
export function cardName(t: { slug: string; name: string; rankings: readonly string[] }): string {
  return shownName(majorName(t.slug) ?? t.name, t.rankings.length > 0);
}

/** A row of the Tournaments on CGE table: one of ours, linked as its card, or a CGE tournament we do not list, linked
 * to CGE. */
export type CgeRow = {
  key: string;
  name: string;
  href: string;
  organiser: string;
  years: string;
  /** The day its first CGE tournament started, which Years sorts by. */
  started: string | null;
  /** CGE's state for its newest CGE tournament; null when no sync has read it. */
  state: string | null;
  /** Its CGE tournaments, newest first. */
  parts: CgePart[];
};

/** One CGE tournament of a row: its name and page on CGE, its years ("since 2026" for one still open), CGE's state for
 * it (null when no sync has read it), and the stage it is at until it finishes ('' otherwise). */
export type CgePart = { name: string; url: string; years: string; state: string | null; stage: string };

const cgePart = (c: CGETournament): CgePart => ({
  name: c.name,
  url: c.url,
  years: c.finished === null && c.started !== null ? tr('since {year}', { year: c.started.slice(0, 4) }) : cgeYears(c.started, c.finished),
  state: c.state,
  stage: c.state === null ? '' : stageAt(c.state, c.current_stage, c.stages_total),
});

/** CGE_COLUMNS are the Tournaments on CGE table's sortable columns: names and words A to Z first, years the latest first. */
export const CGE_COLUMNS: SortColumns<CgeRow, 'name' | 'organiser' | 'years'> = {
  name: { value: (r) => r.name, first: 'asc' },
  organiser: { value: (r) => r.organiser, first: 'asc' },
  years: { value: (r) => r.started, first: 'desc' },
};

/** cgeRows lists CGE's tournaments (newest first) as the table shows them: each tournament we list (listed, the cards)
 * once, where its newest stands, named and linked as its card; any other on its own, linked to CGE. A row of ours runs
 * from its first start, and shows its newest one's organiser. */
export function cgeRows(listed: readonly { slug: string; name: string; rankings: readonly string[] }[], cge: readonly CGETournament[]): CgeRow[] {
  const ours = new Map(listed.map((t) => [t.slug, t]));
  const held = new Map<string, CGETournament[]>();
  const order: (string | CGETournament)[] = [];
  for (const c of cge) {
    if (!ours.has(c.tournament)) {
      order.push(c);
      continue;
    }
    if (!held.has(c.tournament)) order.push(c.tournament);
    held.set(c.tournament, [...(held.get(c.tournament) ?? []), c]);
  }
  return order.map((o) => {
    if (typeof o !== 'string') {
      return {
        key: `cge ${o.cge_tournament}`,
        name: shownName(o.name, o.rated),
        href: o.url,
        organiser: o.organiser,
        years: cgeYears(o.started, o.finished),
        started: o.started,
        state: o.state,
        parts: [cgePart(o)],
      };
    }
    const all = held.get(o) ?? [];
    const starts = all.flatMap((c) => (c.started === null ? [] : [c.started])).sort();
    const finishes = all.flatMap((c) => (c.finished === null ? [] : [c.finished])).sort();
    const running = all.some((c) => c.finished === null);
    return {
      key: o,
      name: cardName(ours.get(o) ?? { slug: o, name: o, rankings: [] }),
      href: catalogueHref(o),
      organiser: all[0].organiser,
      years: cgeYears(starts[0] ?? null, running ? null : (finishes[finishes.length - 1] ?? null)),
      started: starts[0] ?? null,
      state: all[0].state,
      parts: all.map(cgePart),
    };
  });
}

/** shownName writes a tournament's name, marked "(Not Rated)" when it is shown without being rated. */
export function shownName(name: string, rated: boolean): string {
  return rated ? name : tr('{name} (Not Rated)', { name });
}

/** gameWhere writes where a game sits in its season: "Stage 2 · Lower 17 · game 5", leaving out what the game's name lacks, or CGE's name for it where its number here is not CGE's. */
export function gameWhere(g: { stage: string; group: string; game: number | null; cge_name: string | null }): string {
  if (g.cge_name !== null) return g.cge_name;
  return [g.stage, g.group, g.game === null ? '' : `game ${g.game}`].filter((part) => part !== '').join(' · ');
}

/** catalogueGameRow turns a tournament's game into a games-table row: its season, where it was played, each seat linked with its score and how it ended, its state, a link to its videos, whether it is the chosen game, and the organisers' ruling with the points it gave each seat. */
export function catalogueGameRow(g: CatalogueGame, seasonWord: string, chosen: number | null = null): GameRow {
  return {
    key: String(g.match_id),
    date: g.date,
    context: seasonName(g.season, seasonWord),
    where: gameWhere(g),
    tag: gameStateLabel(g.state, g.rated),
    unplayed: g.state !== 'played',
    seats: g.seats.map((s, i) => ({ label: s.name, link: s.name, detail: '', score: s.score, note: seatNote(outcomeNote(s.outcome), g.ruling?.points[i]) })),
    code: g.replay_code,
    video: g.videos === 0 ? undefined : { game: g.match_id, count: g.videos },
    chosen: g.match_id === chosen ? true : undefined,
    ruling: g.ruling?.reason,
  };
}

/** seatNote joins how a seat ended with the points a ruling gave it: "resigned, 5 pts", either alone, or "". */
function seatNote(outcome: string, points: number | undefined): string {
  return [outcome, points === undefined ? '' : tr('{points} pts', { points: count(points) })].filter((x) => x !== '').join(', ');
}

/** OUTCOME_NOTES mark a seat that did not finish, or whose game recorded only the order of finish. */
const OUTCOME_NOTES: Record<string, string> = { resigned: tr('resigned'), timed_out: tr('timed out'), placing_only: tr('placing only') };

/** outcomeNote marks a seat that did not finish ("resigned", "timed out") or has no culture recorded ("placing only"); "" otherwise. */
export function outcomeNote(outcome: string | null): string {
  return (outcome !== null && OUTCOME_NOTES[outcome]) || '';
}

/** placeNames gives who took a podium place, each with its final named only when the season has several finals. */
export function placeNames(podium: { place: number; name: string; final: string }[], place: number): { name: string; final: string }[] {
  const several = new Set(podium.map((p) => p.final)).size > 1;
  return podium.filter((p) => p.place === place).map((p) => ({ name: p.name, final: several ? p.final : '' }));
}

/** placeShared says whether nobody holds place because players above share theirs in the same final: with two second, nobody is third. */
export function placeShared(podium: readonly { place: number; final: string }[], place: number): boolean {
  const level = (p: { place: number; final: string }) => podium.filter((q) => q.place === p.place && q.final === p.final).length;
  return podium.every((p) => p.place !== place) && podium.some((p) => p.place < place && p.place + level(p) > place);
}

/** A recent podium as the home page shows it: its tournament, season and the first name at each place. */
export interface PodiumCard {
  slug: string;
  name: string;
  seasonLabel: string;
  seasonWord: string;
  finished: string;
  champion: string | null;
  runnerUp: string | null;
  third: string | null;
}

/** podiumCard gives a recent podium's card for the home page. */
export function podiumCard(p: {
  slug: string;
  name: string;
  season: string;
  season_name: string;
  finished: string;
  podium: { place: number; name: string; final: string }[];
}): PodiumCard {
  const first = (place: number) => placeNames(p.podium, place)[0]?.name ?? null;
  return {
    slug: p.slug,
    name: p.name,
    seasonLabel: p.season,
    seasonWord: p.season_name,
    finished: p.finished,
    champion: first(1),
    runnerUp: first(2),
    third: first(3),
  };
}

/** entryRows gives a tournament card's figures: its years, seasons, games and players. */
export function entryRows(t: Dated & { seasons: number; games: number; players: number }): [string, string][] {
  return [
    [tr('Active History'), activeYears([t])],
    [tr('Seasons'), count(t.seasons)],
    [tr('Recorded Database Matches'), count(t.games)],
    [tr('Players'), count(t.players)],
  ];
}

/** gameStateLabel marks a game left out of the ratings: never played, an unconfirmed result, replaced, removed, or a
 * played game its tournament, season or player count leaves out (not rated); "" for a rated game. */
export function gameStateLabel(state: string, rated: boolean): string {
  if (state === 'never_played') return tr('Never played');
  if (state === 'unconfirmed') return tr('Unconfirmed result, not rated');
  if (state === 'replaced') return tr('Replaced, not rated');
  if (state === 'removed') return tr('Removed, not rated');
  return rated ? '' : tr('Not rated');
}

/** hasPodiums says whether any season has a podium, so the champions table shows its 1st–3rd columns. */
export function hasPodiums(seasons: readonly { podium: readonly unknown[] }[]): boolean {
  return seasons.some((s) => s.podium.length > 0);
}

/** A tournament's Format & Regulations box: admin's markdown, or one bullet a line and the CGE edition the text is from, when it is CGE's. */
export type RegulationsBox = { markdown: string } | { lines: string[]; source: { name: string; url: string } | null };

/** regulationLines splits a text into its non-empty lines, trimmed: the box's bullets. */
export function regulationLines(text: string): string[] {
  return text
    .split('\n')
    .map((l) => l.trim())
    .filter((l) => l !== '');
}

/** regulationsBox gives the markdown admin wrote, else the latest CGE edition's description (naming it) as bullets; null for neither. */
export function regulationsBox(t: {
  rules: readonly { name: string; description: string; url: string }[];
  regulations?: string | null;
}): RegulationsBox | null {
  const mine = (t.regulations ?? '').trim();
  if (mine !== '') return { markdown: mine };
  const latest = t.rules[0];
  const lines = regulationLines(latest?.description ?? '');
  return lines.length === 0 ? null : { lines, source: { name: latest.name, url: latest.url } };
}
