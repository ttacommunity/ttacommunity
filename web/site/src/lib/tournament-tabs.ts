/** The tabs of a tournament's page, and which one an address opens. */
import { hashTab } from '@ttac/shared/tabs';

export const TOURNAMENT_TABS = ['champions', 'tables', 'games', 'records', 'rules'] as const;
export type TournamentTab = (typeof TOURNAMENT_TABS)[number];

/** openingTab is the tab an address opens: the one its hash names, else the groups (an address calls them tables) or the games it asks for, else the champions. */
export function openingTab(hash: string, params: URLSearchParams): TournamentTab {
  const named = hashTab(TOURNAMENT_TABS, hash);
  if (named !== null) return named;
  if (params.has('tables')) return 'tables';
  return params.has('season') || params.has('game') ? 'games' : 'champions';
}
