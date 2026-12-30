/** The tags a Movies video can carry, grouped by kind, for the site's filters and admin's tagging. */
import type { components } from '../api/schema';

export type VideoTag = components['schemas']['VideoTag'];

/** The tags by kind, in the order both sites show them; a filter keeps any chosen tag of each kind. */
export const videoTagGroups: readonly { kind: string; tags: readonly VideoTag[] }[] = [
  { kind: 'Video', tags: ['commentary', 'review', 'guide', 'tier list', 'history', 'news'] },
  { kind: 'Game', tags: ['tournament game', 'casual game', 'pulse'] },
  { kind: 'Players', tags: ['2p', '3p', '4p'] },
  { kind: 'Extras', tags: ['live', 'series'] },
];
