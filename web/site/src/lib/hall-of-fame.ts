/** The Hall of Fame's tournament panels: which podiums show first, how each is titled, and the figures in the headers. */
import { tr } from '@ttac/shared/i18n';
import { counted } from '@ttac/shared/numbers';
import type { HallPodium, HallTournament } from '@ttac/shared/ratings';
import { spanYears } from './catalogue-view';

/** latestPodiums returns the podiums finished in the year up to the latest one, latest first: always the latest, and an ended tournament's final year. */
export function latestPodiums(podiums: readonly HallPodium[]): HallPodium[] {
  const sorted = [...podiums].sort((a, b) => b.finished.localeCompare(a.finished));
  const latest = sorted[0];
  if (latest === undefined) return [];
  const from = `${Number(latest.finished.slice(0, 4)) - 1}${latest.finished.slice(4)}`;
  return sorted.filter((p) => p.finished > from);
}

/** podiumTitle names a podium: its season after its tournament's name; an edition played by teams, or a season in a group's panel, is named in full already. */
export function podiumTitle(t: { name: string; teams: boolean; group: boolean }, p: { season: string }): string {
  return t.teams || t.group ? p.season : `${t.name} ${p.season}`;
}

/** placeHolders returns who holds a place on a podium: one entry a player or team, several when it is shared. */
export function placeHolders(p: HallPodium, place: number): HallPodium['places'] {
  return p.places.filter((x) => x.place === place);
}

/** teamTitle names a team before its players: its name with any earlier names in brackets, or "Team" when none is recorded. */
export function teamTitle(team: string, earlier: string[] = []): string {
  if (team === '') return tr('Team');
  return earlier.length > 0 ? `${team} (${earlier.join(', ')})` : team;
}

/** panelFigures gives a tournament's header figures: its years (once it has games), its seasons in its own word, its games and its players. */
export function panelFigures(t: HallTournament): string[] {
  const years = t.first_game !== null && t.last_game !== null ? [spanYears(t.first_game, t.last_game)] : [];
  return [...years, counted(t.seasons, t.season_name.toLowerCase()), counted(t.games, 'game'), counted(t.players, 'player')];
}

/** The page header's figures, counted over the rated tournaments. */
export interface HallFigures {
  rated: number;
  podiums: number;
  champions: number;
  games: number;
  /** The year of their first game; "—" before any. */
  since: string;
}

/** hallFigures counts the rated tournaments, their podiums, season champions and games, and finds the year of their first game. */
export function hallFigures(tournaments: readonly HallTournament[]): HallFigures {
  const rated = tournaments.filter((t) => t.rated);
  const firsts = rated.flatMap((t) => (t.first_game === null ? [] : [t.first_game])).sort();
  return {
    rated: rated.length,
    podiums: rated.reduce((n, t) => n + t.podiums.length, 0),
    champions: rated.reduce((n, t) => n + t.champions.length, 0),
    games: rated.reduce((n, t) => n + t.games, 0),
    since: firsts[0]?.slice(0, 4) ?? '—',
  };
}

/** winsText writes seasons won, a shared season's part as a fraction: "11", "13 1/2", "2 2/3". */
export function winsText(wins: number): string {
  for (let parts = 1; parts <= 60; parts++) {
    const won = Math.round(wins * parts);
    if (Math.abs(wins * parts - won) > 1e-6) continue;
    const whole = Math.floor(won / parts);
    const rest = won % parts;
    if (rest === 0) return String(whole);
    return whole === 0 ? `${rest}/${parts}` : `${whole} ${rest}/${parts}`;
  }
  return String(Math.round(wins * 100) / 100);
}
