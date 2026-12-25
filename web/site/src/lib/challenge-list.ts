/** The committed challenge list as the pages built from it read it: each challenge's text, rules and opponents. */
import { tr } from '@ttac/shared/i18n';
import raw from '../data/challenges.json';
import type { SetId } from './challenges';

export interface Opponent {
  level: 'easy' | 'medium' | 'hard';
  name: string | null;
}

export interface ChallengeInfo {
  id: string;
  set: SetId;
  group: string;
  slot: number;
  difficulty: number;
  players: number;
  name: string;
  description: string[];
  rules: string[];
  opponents: Opponent[];
}

/** CHALLENGE_LIST is every challenge in the game's order. */
export const CHALLENGE_LIST = raw as ChallengeInfo[];

const LEVELS: Record<Opponent['level'], string> = { easy: tr('Easy AI'), medium: tr('Medium AI'), hard: tr('Top AI') };

/** opponentLabel is an opponent's name, or its level for an unnamed AI. */
export function opponentLabel(o: Opponent): string {
  return o.name ?? LEVELS[o.level];
}

/** previewText is what a link preview says of a challenge: its story, or else its rules. */
export function previewText(c: ChallengeInfo): string {
  return [...(c.description.length > 0 ? c.description : c.rules)].join(' ');
}

/** ChallengeTile is what a page's islands need of a challenge to lay it out and link it. */
export type ChallengeTile = Pick<ChallengeInfo, 'id' | 'set' | 'group' | 'name' | 'players'>;

/** challengeTiles is every challenge as a ChallengeTile, small enough to hand to an island. */
export function challengeTiles(): ChallengeTile[] {
  return CHALLENGE_LIST.map(({ id, set, group, name, players }) => ({ id, set, group, name, players }));
}
