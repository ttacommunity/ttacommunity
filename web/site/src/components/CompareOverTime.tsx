/** The compare page's Over time tab: how the players did in one tournament, edition by edition, on one chart. */
import { tr } from '@ttac/shared/i18n';
import Segmented from '@ttac/shared/Segmented';
import Tr from '@ttac/shared/Tr';
import { useMemo } from 'react';
import { compareHref } from '../lib/compare';
import { chartedTournament, measuresOf, resultsChart, type ChartPoint, type Measure } from '../lib/compare-charts';
import { tournamentsPlayed } from '../lib/results';
import CompareChart from './CompareChart';
import type { CompareTabProps } from './CompareResults';
import Message from './Message';
import Panel from './Panel';
import Panels from './Panels';
import PlayerChips from './PlayerChips';
import { inTournaments } from './TournamentFilter';
import usePlayersResults from './usePlayersResults';
import ViewBar from './ViewBar';
import Waiting from './Waiting';

const MEASURES: Record<Measure, { label: string; axis: string; about: string }> = {
  group: { label: tr('Group reached'), axis: tr('Groups from the top'), about: tr('1 is the top division or rung of its season. Within a group, a better place is drawn higher. Larger marks are medals.') },
  beaten: { label: tr('% beaten'), axis: tr('% of opponents beaten'), about: tr('The share of their opponents who finished below them. 50% is average. Larger marks are medals.') },
  rank: { label: tr('Rank'), axis: tr('Rank at the time'), about: tr('Their rank among every rated player when the tournament finished. Larger marks are medals.') },
};

/** textFor writes a mark's value in a measure, after how far the player got. */
function textFor(measure: Measure): (point: ChartPoint) => string {
  if (measure === 'beaten') return ({ note, y }) => `${note} · ${tr('{share} beaten', { share: `${y}%` })}`;
  if (measure === 'rank') return ({ note, y }) => `${note} · ${tr('Rank #{rank}', { rank: y })}`;
  return ({ note }) => note;
}

export default function CompareOverTime({ apiUrl, view, go, picker, slots }: CompareTabProps) {
  const { players } = view;
  const load = usePlayersResults(apiUrl, players);
  const loaded = useMemo(() => (players.length > 0 && load.kind === 'ready' ? load.data : []), [players.length, load]);
  const tournament = chartedTournament(loaded, view.tournaments);
  const shown = useMemo(() => loaded.map(({ name, results }) => ({ name, results: tournament === null ? [] : inTournaments(results, [tournament]) })), [loaded, tournament]);
  const measures = measuresOf(shown.flatMap((p) => p.results));
  const measure = view.measure !== null && measures.includes(view.measure) ? view.measure : measures[0];
  const chart = useMemo(() => resultsChart(shown, measure), [shown, measure]);
  const ticks = useMemo(() => chart.editions.map((label, value) => ({ value, label })), [chart]);
  const titleOf = useMemo(() => (p: ChartPoint) => chart.names[p.x], [chart]);
  const textOf = useMemo(() => textFor(measure), [measure]);
  const names = tournamentsPlayed(loaded.flatMap((p) => p.results));
  const { axis, about } = MEASURES[measure];
  const label = tr('{measure} in each {tournament} of {players}', { measure: axis, tournament: tournament ?? '', players: players.join(', ') });
  return (
    <Panels>
      <ViewBar actions={picker} chosen={players.length === 0 ? undefined : <PlayerChips players={players} onChange={(left) => go({ ...view, players: left })} />}>
        <label>
          <span className="view-bar-label">{tr('Tournament:')}</span>
          <select className="input-antique" value={tournament ?? ''} disabled={names.length === 0} onChange={(e) => go({ ...view, tournaments: [e.target.value], measure: null })}>
            {tournament !== null && !names.includes(tournament) && <option value={tournament}>{tournament}</option>}
            {names.map((name) => (
              <option key={name} value={name}>
                {name}
              </option>
            ))}
          </select>
        </label>
        <Segmented label={tr('What to chart')} options={measures.map((value) => ({ value, label: MEASURES[value].label }))} value={measure} onChange={(m) => go({ ...view, measure: m })} />
      </ViewBar>
      {players.length === 0 ? (
        <Message>{tr('Search for a player to chart their results over time.')}</Message>
      ) : load.kind !== 'ready' ? (
        <Waiting load={load} what="these players" />
      ) : chart.lines.every((l) => l.points.length === 0) ? (
        <Message>{tr('None of them has a result to chart here.')}</Message>
      ) : (
        <Panel id="over-time" title={tournament} subtitle={about}>
          <CompareChart
            label={label}
            lines={chart.lines}
            slots={slots}
            axis={axis}
            reversed={measure !== 'beaten'}
            whole={measure !== 'beaten'}
            min={measure === 'beaten' ? 0 : 1}
            max={measure === 'beaten' ? 100 : undefined}
            ticks={ticks}
            titleOf={titleOf}
            textOf={textOf}
          />
          <p className="muted">
            <Tr
              text="The same results are in a table on <1>Tournament Results</1>."
              parts={[(words) => <a href={compareHref({ ...view, tab: 'results', tournaments: tournament === null ? [] : [tournament], everyEdition: true })}>{words}</a>]}
            />
          </p>
        </Panel>
      )}
    </Panels>
  );
}
