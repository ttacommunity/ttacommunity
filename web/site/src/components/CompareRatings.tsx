/** The compare page's Ratings tab: the players' GlickoD ratings over time on one chart, with each one's latest and highest. */
import { tr } from '@ttac/shared/i18n';
import { currentRun, playerHistory, type PlayerHistory } from '@ttac/shared/ratings';
import Segmented from '@ttac/shared/Segmented';
import { useMemo } from 'react';
import { ratingChart, ratingSummaries, type ChartPoint } from '../lib/compare-charts';
import { rating } from '../lib/leaderboard-display';
import CompareChart from './CompareChart';
import type { CompareTabProps } from './CompareResults';
import Message from './Message';
import Panel from './Panel';
import Panels from './Panels';
import PlayerChips from './PlayerChips';
import PlayerLink from './PlayerLink';
import ScrollTable from './ScrollTable';
import { useKeptLoad } from './useLoad';
import ViewBar, { FormatPick } from './ViewBar';
import Waiting from './Waiting';

const NONE: PlayerHistory[] = [];
const titleOf = (p: ChartPoint) => p.note;
const textOf = (p: ChartPoint) => p.y.toFixed(1);

/** yearTicks marks each new year from the first date to the last. */
function yearTicks(dates: readonly number[]): { value: number; label: string }[] {
  if (dates.length === 0) return [];
  const [first, last] = [Math.min(...dates), Math.max(...dates)];
  const years = Array.from({ length: new Date(last).getUTCFullYear() - new Date(first).getUTCFullYear() }, (_, i) => new Date(first).getUTCFullYear() + 1 + i);
  return years.map((year) => ({ value: Date.UTC(year, 0, 1), label: String(year) }));
}

export default function CompareRatings({ apiUrl, view, go, picker, slots }: CompareTabProps) {
  const { players, format, conservative } = view;
  const load = useKeptLoad<PlayerHistory[]>(
    JSON.stringify([players, format]),
    players.length === 0 ? null : () => currentRun(apiUrl).then((run) => Promise.all(players.map((name) => playerHistory(apiUrl, run.run_id, name, format).then((h) => ({ ...h, name }))))),
  );
  const histories = players.length > 0 && load.kind === 'ready' ? load.data : NONE;
  const lines = useMemo(() => ratingChart(histories, conservative), [histories, conservative]);
  const ticks = useMemo(() => yearTicks(lines.flatMap((l) => l.points.map((p) => p.x))), [lines]);
  const axis = conservative ? tr('Conservative rating') : tr('Rating');
  const written = (n: number | null) => (n === null ? '—' : rating(n));
  return (
    <Panels>
      <ViewBar actions={picker} chosen={players.length === 0 ? undefined : <PlayerChips players={players} onChange={(left) => go({ ...view, players: left })} />}>
        <FormatPick value={format} onChange={(f) => go({ ...view, format: f })} />
        <Segmented
          label={tr('Which rating')}
          options={[
            { value: 'rating', label: tr('Rating') },
            { value: 'conservative', label: tr('Conservative rating') },
          ]}
          value={conservative ? 'conservative' : 'rating'}
          onChange={(v) => go({ ...view, conservative: v === 'conservative' })}
        />
      </ViewBar>
      {players.length === 0 ? (
        <Message>{tr('Search for a player to chart their rating.')}</Message>
      ) : load.kind !== 'ready' ? (
        <Waiting load={load} what="these players" />
      ) : lines.every((l) => l.points.length === 0) ? (
        <Message>{tr('None of them has a rating in this format.')}</Message>
      ) : (
        <Panel id="ratings-over-time" title={tr('Ratings over time')} subtitle={tr('GlickoD after each rating period. Choose a name in the legend to hide or show its line.')}>
          <CompareChart label={tr('{measure} over time of {players}', { measure: axis, players: players.join(', ') })} lines={lines} slots={slots} axis={axis} ticks={ticks} titleOf={titleOf} textOf={textOf} />
          <ScrollTable label={tr('Latest and highest ratings')}>
            <table className="leaderboard-table">
              <caption className="visually-hidden">{tr('Latest and highest ratings')}</caption>
              <thead>
                <tr>
                  <th scope="col">{tr('Player')}</th>
                  <th scope="col" className="num">{tr('Latest')}</th>
                  <th scope="col" className="num">{tr('Highest')}</th>
                  <th scope="col">{tr('Reached on')}</th>
                </tr>
              </thead>
              <tbody>
                {ratingSummaries(histories, conservative).map((s) => (
                  <tr key={s.name}>
                    <td>
                      <PlayerLink name={s.name} />
                    </td>
                    <td className="num">{written(s.latest)}</td>
                    <td className="num">{written(s.highest)}</td>
                    <td>{s.when ?? '—'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </ScrollTable>
        </Panel>
      )}
    </Panels>
  );
}
