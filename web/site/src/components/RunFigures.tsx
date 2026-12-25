/** The home page's live figures from the current run: its players, its matches and when it was updated. */
import Tr from '@ttac/shared/Tr';
import { currentRun } from '@ttac/shared/ratings';
import { count } from '@ttac/shared/numbers';
import { formatInstant, viewerZone } from '@ttac/shared/time';
import { useLoad } from './useLoad';

export default function RunFigures({ apiUrl }: { apiUrl: string }) {
  const load = useLoad(apiUrl, () => currentRun(apiUrl));
  if (load.kind !== 'ready') return null;
  const run = load.data;
  return (
    <div className="home-stats-bar">
      {run.players !== null && (
        <div className="pill">
          <Tr text="Active Players: <1>{players}</1>" parts={[(c) => <strong>{c}</strong>]} values={{ players: count(run.players) }} />
        </div>
      )}
      {run.games !== null && (
        <div className="pill">
          <Tr text="Recorded Matches: <1>{games}</1>" parts={[(c) => <strong>{c}</strong>]} values={{ games: count(run.games) }} />
        </div>
      )}
      {run.finished_at && (
        <div className="pill">
          <Tr text="Updated: <1>{date}</1>" parts={[(c) => <strong>{c}</strong>]} values={{ date: formatInstant(run.finished_at, viewerZone()) }} />
        </div>
      )}
    </div>
  );
}
