/** The rulesets' decisions in admin: a ruleset in a line, the choices of each of its rules, what an edit changes, and which ruleset a tournament or season goes by. */
import type { components } from '@ttac/shared/api';

export type Ruleset = components['schemas']['AdminRuleset'];
export type RulesetSetting = Required<components['schemas']['RulesetSetting']>;
export type PodiumFrom = components['schemas']['PodiumSource'];
type Choice<T extends string> = { value: T; label: string };

/** PODIUMS are where a podium can come from. */
export const PODIUMS: readonly Choice<PodiumFrom>[] = [
  { value: 'final_stage', label: 'The final' },
  { value: 'top_group', label: "The last stage's top group" },
  { value: 'all_stages', label: 'Points over every stage' },
  { value: 'top_divisions', label: "A league's top divisions" },
  { value: 'teams', label: "The teams' final" },
  { value: 'team_points', label: "The teams' points" },
  { value: 'recorded', label: "The organisers' recorded podium" },
  { value: 'none', label: 'No podium' },
];

/** RANKS are what a final's or a top group's players rank by. */
export const RANKS: readonly Choice<Ruleset['rank_by']>[] = [
  { value: 'points', label: 'Points' },
  { value: 'matches', label: 'Matches won (best of 3 counts once)' },
];

/** LEVELS are what becomes of players still level. */
export const LEVELS: readonly Choice<Ruleset['level_places']>[] = [
  { value: 'shared', label: 'They share the place' },
  { value: 'open', label: 'The place waits for a ruling' },
];

/** Ties is how ties are split: by CGE's settings for the stage, by nothing, or by the ruleset's own tiebreakers. */
export type Ties = 'cge' | 'none' | 'own';

export const TIES: readonly Choice<Ties>[] = [
  { value: 'cge', label: "CGE's tiebreakers for the stage" },
  { value: 'none', label: 'No tiebreakers' },
  { value: 'own', label: 'Its own tiebreakers' },
];

const BY_WINS: Choice<string> = {
  value: 'wins, winsAmongLevel, fewerTimeouts, cultureAmongLevel',
  label: 'Wins, wins against each other, fewer time-outs, then culture difference',
};

/** TWO_LEVEL and MORE_LEVEL are the tiebreakers for two level players and for more, as the API takes them. */
export const TWO_LEVEL: readonly Choice<string>[] = [
  { value: 'duelPositionsComparison, winnerScore', label: 'Head-to-head, then winner score' },
  { value: 'duelPositionsComparison', label: 'Head-to-head' },
  { value: 'winnerScore, duelPositionsComparison', label: 'Winner score, then head-to-head' },
  { value: 'winnerScore', label: 'Winner score' },
  BY_WINS,
  { value: '', label: 'Nothing' },
];
export const MORE_LEVEL: readonly Choice<string>[] = [
  { value: 'winnerScore', label: 'Winner score' },
  BY_WINS,
  { value: '', label: 'Nothing' },
];

/** TEAMS_LEVEL are the tiebreakers for teams level on points, as the API takes them. */
export const TEAMS_LEVEL: readonly Choice<string>[] = [
  { value: '', label: 'Nothing' },
  { value: 'weakerPlayer, lastBoard', label: "The weaker player's points, then the last board's four-player game" },
  { value: 'weakerPlayer, headToHead, cultureShare', label: "The weaker player's points, head-to-head, then share of culture" },
];

/** BLANK is a new ruleset before it is filled in. */
export const BLANK: RulesetSetting = {
  name: '', description: '', podium: 'top_group', rank_by: 'points', tiebreak_2p: null, tiebreak_3p_plus: null, team_tiebreaks: null, level_places: 'shared',
};

const labelIn = (choices: readonly Choice<string>[], value: string) => choices.find((c) => c.value === value)?.label ?? value;

/** ranksPlayers says whether a podium's players are ranked by the ruleset's own rules: those of a final or a top group. */
export const ranksPlayers = (podium: PodiumFrom) => podium === 'final_stage' || podium === 'top_group';

/** sharesPlaces says whether players can end level on a podium: on any the engine works out from points. */
export const sharesPlaces = (podium: PodiumFrom) => ranksPlayers(podium) || podium === 'all_stages';

/** tiesOf returns how a ruleset splits ties. */
export function tiesOf(r: Pick<RulesetSetting, 'tiebreak_2p' | 'tiebreak_3p_plus'>): Ties {
  if (r.tiebreak_2p === null) return 'cge';
  return r.tiebreak_2p === '' && r.tiebreak_3p_plus === '' ? 'none' : 'own';
}

/** withTies returns a ruleset splitting ties as asked; its own tiebreakers start as CGE's usual ones. */
export function withTies(r: RulesetSetting, ties: Ties): RulesetSetting {
  if (ties === 'cge') return { ...r, tiebreak_2p: null, tiebreak_3p_plus: null };
  if (ties === 'none') return { ...r, tiebreak_2p: '', tiebreak_3p_plus: '' };
  return { ...r, tiebreak_2p: TWO_LEVEL[0].value, tiebreak_3p_plus: MORE_LEVEL[0].value };
}

/** withPodium returns a ruleset taking its podium from podium, without the rules only a final or a top group has, or only teams. */
export function withPodium(r: RulesetSetting, podium: PodiumFrom): RulesetSetting {
  const team_tiebreaks = podium === 'team_points' ? (r.team_tiebreaks ?? '') : null;
  return ranksPlayers(podium) ? { ...r, podium, team_tiebreaks } : { ...withTies(r, 'cge'), podium, rank_by: 'points', team_tiebreaks };
}

/** settingOf returns a saved ruleset as admin edits it. */
export function settingOf({ name, description, podium, rank_by, tiebreak_2p, tiebreak_3p_plus, team_tiebreaks, level_places }: Ruleset): RulesetSetting {
  return { name, description, podium, rank_by, tiebreak_2p, tiebreak_3p_plus, team_tiebreaks, level_places };
}

/** rulesetChanged says whether an edit can be saved: it has a name and differs from saved. */
export function rulesetChanged(saved: RulesetSetting, draft: RulesetSetting): boolean {
  const same = (k: keyof RulesetSetting) => (draft[k] ?? null) === (saved[k] ?? null) || (typeof draft[k] === 'string' && draft[k].trim() === saved[k]);
  return draft.name.trim() !== '' && !(Object.keys(saved) as (keyof RulesetSetting)[]).every(same);
}

/** rulesetSummary says in a line how a ruleset ranks. */
export function rulesetSummary(r: Pick<Ruleset, 'podium' | 'rank_by' | 'tiebreak_2p' | 'tiebreak_3p_plus' | 'team_tiebreaks' | 'level_places'>): string {
  const parts = [labelIn(PODIUMS, r.podium)];
  if (ranksPlayers(r.podium)) {
    const ties = {
      cge: "CGE's tiebreakers for the stage",
      none: 'no tiebreakers',
      own:
        r.tiebreak_2p === r.tiebreak_3p_plus
          ? labelIn(TWO_LEVEL, r.tiebreak_2p ?? '').toLowerCase()
          : `two level: ${labelIn(TWO_LEVEL, r.tiebreak_2p ?? '').toLowerCase()}; more: ${labelIn(MORE_LEVEL, r.tiebreak_3p_plus ?? '').toLowerCase()}`,
    };
    parts.push(r.rank_by === 'matches' ? 'by matches won' : 'by points', ties[tiesOf(r)]);
  }
  if (r.team_tiebreaks !== null) parts.push(`level teams: ${labelIn(TEAMS_LEVEL, r.team_tiebreaks).toLowerCase()}`);
  if (sharesPlaces(r.podium)) parts.push(r.level_places === 'shared' ? 'level players share the place' : 'level players wait for a ruling');
  return parts.join(' · ');
}

/** manyUse says whether a ruleset has too many users to name in a line, so a count stands for them. */
export const manyUse = (usedBy: readonly string[]) => usedBy.length > 6;

/** usersOf names what uses a ruleset, or counts it when that is many. */
export function usersOf(usedBy: readonly string[]): string {
  if (manyUse(usedBy)) return `${usedBy.length} tournaments and seasons`;
  return usedBy.length < 2 ? usedBy.join('') : `${usedBy.slice(0, -1).join(', ')} and ${usedBy.at(-1)}`;
}

/** savedRuleset says a ruleset was saved, and what follows it from the next run. */
export function savedRuleset(name: string, usedBy: readonly string[]): string {
  if (usedBy.length === 0) return `Saved ${name}. Nothing uses it yet: choose it in a tournament’s settings.`;
  return `Saved ${name}. ${usersOf(usedBy)} ${usedBy.length === 1 ? 'follows' : 'follow'} it from the next engine run.`;
}

type Going = { ruleset_id?: number | null };

/** podiumOf returns where a tournament's podiums come from, or a season's by its own ruleset; undefined with none chosen. */
export function podiumOf(rulesets: readonly Pick<Ruleset, 'id' | 'podium'>[], t: Going, season?: Going): PodiumFrom | undefined {
  const id = season?.ruleset_id ?? t.ruleset_id;
  return rulesets.find((r) => r.id === id)?.podium;
}

/** pickable are the rulesets to choose from by id, after none, which is "0" as the API takes it. */
export function pickable(rulesets: readonly Pick<Ruleset, 'id' | 'name'>[], none: string): Choice<string>[] {
  return [{ value: '0', label: none }, ...rulesets.map((r) => ({ value: String(r.id), label: r.name }))];
}
