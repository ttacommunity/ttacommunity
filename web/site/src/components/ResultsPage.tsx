/** The results page: one player's result in every edition of the tournaments chosen, or of all they played in. */
import { tr } from '@ttac/shared/i18n';
import Chip from '@ttac/shared/Chip';
import { counted } from '@ttac/shared/numbers';
import PageHeader from '@ttac/shared/PageHeader';
import type { PlayerResult } from '@ttac/shared/ratings';
import { browserStorage } from '@ttac/shared/storage';
import { useEffect, useState } from 'react';
import { achievementsHref } from '../lib/achievements';
import { compareHref } from '../lib/compare';
import { DEFAULT_VIEW } from '../lib/leaderboard-view';
import { recall } from '../lib/remembered';
import { beatenText, parseResultsView, resultsParams, resultTotals, type ResultsView } from '../lib/results';
import { useMyPlayer } from './FindMe';
import Message from './Message';
import Panel from './Panel';
import Panels from './Panels';
import Placings from './Placings';
import PlayerPicker from './PlayerPicker';
import ResultsTable from './ResultsTable';
import { inTournaments, TournamentChips, TournamentPick } from './TournamentFilter';
import { useAddressView, type Address } from './useAddressView';
import usePlayerSearch from './usePlayerSearch';
import usePlayersResults from './usePlayersResults';
import ViewBar from './ViewBar';
import Waiting from './Waiting';

const ADDRESS: Address<ResultsView> = {
  parse: parseResultsView,
  params: resultsParams,
  remembers: () => ({ ...DEFAULT_VIEW, ...recall(browserStorage()) }),
};

/** ResultsPage lists the results of the player in the address, narrowed to its tournaments. */
export default function ResultsPage({ apiUrl }: { apiUrl: string }) {
  const { view, go } = useAddressView(ADDRESS);
  const { player, tournaments } = view;
  const me = useMyPlayer(apiUrl);
  const [searching, setSearching] = useState(false);
  const everyone = usePlayerSearch(apiUrl, searching || player === '').map((p) => p.name);
  const load = usePlayersResults(apiUrl, player === '' ? [] : [player]);
  const results = player !== '' && load.kind === 'ready' ? load.data[0].results : [];
  const choose = (chosen: string[]) => go({ ...view, tournaments: chosen });

  useEffect(() => {
    if (player !== '') document.title = tr('{name} - Tournament Results | Through the Ages', { name: player });
  }, [player]);

  return (
    <>
      <PageHeader
        centred
        title={player === '' ? tr('Tournament Results') : player}
        subtitle={player === '' ? undefined : tr('Tournament Results')}
        back={player === '' ? undefined : { href: achievementsHref(player), label: tr('Tournament Achievements') }}
      />
      <Panels>
        <ViewBar
          actions={
            <>
              {me !== null && me !== player && (
                <button type="button" className="btn-antique" onClick={() => go({ ...view, player: me })}>
                  {tr('My results')}
                </button>
              )}
              {player === '' ? (
                <PlayerPicker inline clearOnSearch players={everyone} value="" onFocus={() => setSearching(true)} onPick={(name) => name !== '' && go({ ...view, player: name })} />
              ) : (
                <>
                  <a href={compareHref({ players: [player], tournaments, tab: 'over-time' })} className="btn-antique">
                    <span aria-hidden="true">📈</span> {tr('Chart over time')} »
                  </a>
                  <a href={compareHref({ players: [player], tournaments })} className="btn-antique">
                    <span aria-hidden="true">⚖️</span> {tr('Compare with others')} »
                  </a>
                </>
              )}
            </>
          }
          chosen={
            player === '' && tournaments.length === 0 ? undefined : (
              <>
                {player !== '' && (
                  <Chip removeLabel={tr('Remove {name}', { name: player })} onRemove={() => go({ ...view, player: '' })}>
                    👤 {player}
                  </Chip>
                )}
                <TournamentChips chosen={tournaments} onChange={choose} />
              </>
            )
          }
        >
          <TournamentPick results={results} chosen={tournaments} onChange={choose} />
        </ViewBar>
        {player === '' ? (
          <Message>{tr('Search for a player to see their tournament results.')}</Message>
        ) : load.kind !== 'ready' ? (
          <Waiting load={load} what="this player" />
        ) : (
          <Results player={player} results={inTournaments(results, tournaments)} />
        )}
      </Panels>
    </>
  );
}

/** Results is the list, with its games added up in its title row. */
function Results({ player, results }: { player: string; results: readonly PlayerResult[] }) {
  const sum = resultTotals(results);
  return (
    <Panel
      id="results"
      title={tr('Results ({count})', { count: results.length })}
      aside={
        sum.games > 0 && (
          <span className="tag">
            {counted(sum.games, 'game')} · <Placings totals={sum} /> · {tr('{share} beaten', { share: beatenText(sum) })}
          </span>
        )
      }
    >
      <ResultsTable ranks player={player} results={results} caption={tr("The player's tournament results")} empty={tr('No results in these tournaments.')} />
    </Panel>
  );
}
