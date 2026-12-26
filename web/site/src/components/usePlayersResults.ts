/** usePlayersResults loads the tournament results of the players named, from the current run, keeping the last while it loads. */
import type { Load } from '@ttac/shared/load';
import { currentRun, playerResults, type PlayerResult } from '@ttac/shared/ratings';
import { useKeptLoad } from './useLoad';

/** PlayerResults is a player and their results. */
export type PlayerResults = { name: string; results: readonly PlayerResult[] };

export default function usePlayersResults(apiUrl: string, players: readonly string[]): Load<PlayerResults[]> {
  return useKeptLoad(
    players.join('\n'),
    players.length === 0
      ? null
      : () => currentRun(apiUrl).then((run) => Promise.all(players.map(async (name) => ({ name, results: await playerResults(apiUrl, run.run_id, name) })))),
  );
}
