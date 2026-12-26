/** The results page: one player's result in every edition of the tournaments chosen, or of all they played in, or several players' side by side. */
import { tr } from '@ttac/shared/i18n';
import Chip from '@ttac/shared/Chip';
import { counted } from '@ttac/shared/numbers';
import PageHeader from '@ttac/shared/PageHeader';
import { currentRun, playerResults, type PlayerResult } from '@ttac/shared/ratings';
import Segmented from '@ttac/shared/Segmented';
import { browserStorage } from '@ttac/shared/storage';
import { useEffect, useState } from 'react';
import { achievementsHref } from '../lib/achievements';
import { DEFAULT_VIEW } from '../lib/leaderboard-view';
import { recall } from '../lib/remembered';
import { beatenText, isOf, MAX_COMPARED, parseResultsView, resultsParams, resultTotals, tournamentsPlayed, withName, type ResultsView } from '../lib/results';
import Message from './Message';
import Panel from './Panel';
import Panels from './Panels';
import Placings from './Placings';
import PlayerPicker from './PlayerPicker';
import ResultsComparison, { type Compared } from './ResultsComparison';
import ResultsTable from './ResultsTable';
import { useAddressView, type Address } from './useAddressView';
import { useKeptLoad } from './useLoad';
import usePlayerSearch from './usePlayerSearch';
import ViewBar from './ViewBar';
import Waiting from './Waiting';

const ADDRESS: Address<ResultsView> = {
  parse: parseResultsView,
  params: resultsParams,
  remembers: () => ({ ...DEFAULT_VIEW, ...recall(browserStorage()) }),
};

/** ResultsPage shows the results of the players in the address, narrowed to its tournaments: one player's in a list, several side by side. */
export default function ResultsPage({ apiUrl }: { apiUrl: string }) {
  const { view, go } = useAddressView(ADDRESS);
  const { players, tournaments } = view;
  const [searching, setSearching] = useState(false);
  const everyone = usePlayerSearch(apiUrl, searching || players.length === 0).map((p) => p.name);
  const load = useKeptLoad<Compared[]>(
    players.join('\n'),
    players.length === 0
      ? null
      : () => currentRun(apiUrl).then((run) => Promise.all(players.map(async (name) => ({ name, results: await playerResults(apiUrl, run.run_id, name) })))),
  );
  const names = players.join(' · ');

  useEffect(() => {
    if (names !== '') document.title = tr('{name} - Tournament Results | Through the Ages', { name: names });
  }, [names]);

  const loaded = players.length > 0 && load.kind === 'ready' ? load.data : [];
  const chosen = loaded.map(({ name, results }) => ({ name, results: tournaments.length === 0 ? results : results.filter((r) => tournaments.some((t) => isOf(r, t))) }));
  const offered = tournamentsPlayed(loaded.flatMap((p) => p.results)).filter((name) => !tournaments.some((t) => t.toLowerCase() === name.toLowerCase()));
  const one = players.length === 1;
  return (
    <>
      <PageHeader
        centred
        title={names === '' ? tr('Tournament Results') : names}
        subtitle={one ? tr('Tournament Results. Add another player to compare them.') : names === '' ? undefined : tr('Tournament Results')}
        back={one ? { href: achievementsHref(players[0]), label: tr('Tournament Achievements') } : undefined}
      />
      <Panels>
        <ViewBar
          actions={
            players.length < MAX_COMPARED && (
              <PlayerPicker inline clearOnSearch players={everyone} value="" onFocus={() => setSearching(true)} onPick={(name) => name !== '' && go({ ...view, players: withName(players, name) })} />
            )
          }
          chosen={
            players.length + tournaments.length === 0 ? undefined : (
              <>
                {players.map((name) => (
                  <Chip key={`player ${name}`} removeLabel={tr('Remove {name}', { name })} onRemove={() => go({ ...view, players: players.filter((p) => p !== name) })}>
                    👤 {name}
                  </Chip>
                ))}
                {tournaments.map((name) => (
                  <Chip key={`tournament ${name}`} removeLabel={tr('Remove {name}', { name })} onRemove={() => go({ ...view, tournaments: tournaments.filter((t) => t !== name) })}>
                    🏆 {name}
                  </Chip>
                ))}
              </>
            )
          }
        >
          <label>
            <span className="view-bar-label">{tr('Tournament:')}</span>
            <select className="input-antique" value="" onChange={(e) => go({ ...view, tournaments: withName(tournaments, e.target.value) })}>
              <option value="">{tournaments.length === 0 ? tr('All Tournaments') : tr('Add a tournament')}</option>
              {offered.map((name) => (
                <option key={name} value={name}>
                  {name}
                </option>
              ))}
            </select>
          </label>
          {players.length > 1 && (
            <Segmented
              label={tr('Editions')}
              options={[
                { value: 'shared', label: tr('Played by all of them') },
                { value: 'all', label: tr('Played by any of them') },
              ]}
              value={view.everyEdition ? 'all' : 'shared'}
              onChange={(v) => go({ ...view, everyEdition: v === 'all' })}
            />
          )}
        </ViewBar>
        {players.length === 0 ? (
          <Message>{tr('Search for a player to see their tournament results.')}</Message>
        ) : load.kind !== 'ready' ? (
          <Waiting load={load} what="this player" />
        ) : chosen.length === 1 ? (
          <Results results={chosen[0].results} />
        ) : (
          <ResultsComparison players={chosen} everyEdition={view.everyEdition} />
        )}
      </Panels>
    </>
  );
}

/** Results is the list, with its games added up in its title row. */
function Results({ results }: { results: readonly PlayerResult[] }) {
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
      <ResultsTable ranks results={results} caption={tr("The player's tournament results")} empty={tr('No results in these tournaments.')} />
    </Panel>
  );
}
