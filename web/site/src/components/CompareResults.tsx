/** The compare page's Results tab: the players' tournament results side by side. */
import { tr } from '@ttac/shared/i18n';
import Segmented from '@ttac/shared/Segmented';
import Tr from '@ttac/shared/Tr';
import type { ReactNode } from 'react';
import { MAX_COMPARED, type CompareView } from '../lib/compare';
import { resultsHref } from '../lib/results';
import Message from './Message';
import Panels from './Panels';
import PlayerChips from './PlayerChips';
import ResultsComparison from './ResultsComparison';
import { inTournaments, TournamentChips, TournamentPick } from './TournamentFilter';
import usePlayersResults from './usePlayersResults';
import ViewBar from './ViewBar';
import Waiting from './Waiting';

export interface CompareTabProps {
  apiUrl: string;
  view: CompareView;
  go: (view: CompareView) => void;
  /** The search that adds a player. */
  picker: ReactNode;
  /** The number of each player's colour in a chart. */
  slots: Readonly<Record<string, number>>;
}

export default function CompareResults({ apiUrl, view, go, picker }: CompareTabProps) {
  const { players, tournaments } = view;
  const load = usePlayersResults(apiUrl, players);
  const loaded = players.length > 0 && load.kind === 'ready' ? load.data : [];
  const choose = (chosen: string[]) => go({ ...view, tournaments: chosen });
  return (
    <Panels>
      <ViewBar
        actions={picker}
        chosen={
          players.length + tournaments.length === 0 ? undefined : (
            <>
              <PlayerChips players={players} onChange={(left) => go({ ...view, players: left })} />
              <TournamentChips chosen={tournaments} onChange={choose} />
            </>
          )
        }
      >
        <TournamentPick results={loaded.flatMap((p) => p.results)} chosen={tournaments} onChange={choose} />
        <Segmented
          label={tr('Editions')}
          options={[
            { value: 'shared', label: tr('Played by all of them') },
            { value: 'all', label: tr('Played by any of them') },
          ]}
          value={view.everyEdition ? 'all' : 'shared'}
          onChange={(v) => go({ ...view, everyEdition: v === 'all' })}
        />
      </ViewBar>
      {players.length === 0 ? (
        <Message>{tr('Search for the players to compare, up to {count}.', { count: MAX_COMPARED })}</Message>
      ) : players.length === 1 ? (
        <Message>
          <Tr text="Add another player to compare with {name}, or <1>see their own results</1>." values={{ name: players[0] }} parts={[(words) => <a href={resultsHref(players[0], tournaments)}>{words}</a>]} />
        </Message>
      ) : load.kind !== 'ready' ? (
        <Waiting load={load} what="these players" />
      ) : (
        <ResultsComparison players={loaded.map(({ name, results }) => ({ name, results: inTournaments(results, tournaments) }))} everyEdition={view.everyEdition} />
      )}
    </Panels>
  );
}
