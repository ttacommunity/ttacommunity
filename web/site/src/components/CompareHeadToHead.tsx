/** The compare page's Head to head tab: each player's record against each other, and the games behind it. */
import { tr } from '@ttac/shared/i18n';
import { currentRun, headToHead } from '@ttac/shared/ratings';
import { useState } from 'react';
import { recordsOf } from '../lib/compare-charts';
import type { CompareTabProps } from './CompareResults';
import Message from './Message';
import Panel from './Panel';
import Panels from './Panels';
import PlayerChips from './PlayerChips';
import PlayerLink from './PlayerLink';
import ScrollTable from './ScrollTable';
import { useKeptLoad } from './useLoad';
import VersusDialog from './VersusDialog';
import ViewBar, { FormatPick } from './ViewBar';
import Waiting from './Waiting';
import WinLossDraw from './WinLossDraw';

export default function CompareHeadToHead({ apiUrl, view, go, picker }: CompareTabProps) {
  const { players, format } = view;
  const [versus, setVersus] = useState<{ name: string; other: string; opener: HTMLElement } | null>(null);
  const load = useKeptLoad(JSON.stringify([players, format]), players.length < 2 ? null : () => currentRun(apiUrl).then((run) => headToHead(apiUrl, run.run_id, players, format)));
  return (
    <Panels>
      <ViewBar actions={picker} chosen={players.length === 0 ? undefined : <PlayerChips players={players} onChange={(left) => go({ ...view, players: left })} />}>
        <FormatPick value={format} onChange={(f) => go({ ...view, format: f })} />
      </ViewBar>
      {players.length < 2 ? (
        <Message>{tr('Choose two or more players to see their games against each other.')}</Message>
      ) : load.kind !== 'ready' ? (
        <Waiting load={load} what="these players" />
      ) : (
        <Panel id="head-to-head" title={tr('Head to head')} subtitle={tr('Read across: how often the player finished ahead of, behind and level with each other one in rated games. Choose a record to see the games.')}>
          <ScrollTable label={tr('Head to head')}>
            <table className="leaderboard-table">
              <caption className="visually-hidden">{tr("Each player's record against each other")}</caption>
              <thead>
                <tr>
                  <th scope="col">{tr('Player')}</th>
                  {load.data.players.map((name) => (
                    <th key={name} scope="col">
                      {name}
                    </th>
                  ))}
                  <th scope="col">{tr('All of them')}</th>
                </tr>
              </thead>
              <tbody>
                {recordsOf(load.data).map(({ name, against, all }) => (
                  <tr key={name}>
                    <th scope="row">
                      <PlayerLink name={name} />
                    </th>
                    {against.map((r, i) => {
                      const other = load.data.players[i];
                      return (
                        <td key={other}>
                          {r === null || r.games === 0 ? (
                            '—'
                          ) : (
                            <button type="button" className="btn-text" aria-label={tr("{name} against {other}: see the games", { name, other })} onClick={(e) => setVersus({ name, other, opener: e.currentTarget })}>
                              <WinLossDraw wins={r.wins} losses={r.losses} draws={r.draws} />
                            </button>
                          )}
                        </td>
                      );
                    })}
                    <td>{all.games === 0 ? '—' : <WinLossDraw wins={all.wins} losses={all.losses} draws={all.draws} />}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </ScrollTable>
        </Panel>
      )}
      {versus !== null && load.kind === 'ready' && (
        <VersusDialog apiUrl={apiUrl} runId={load.data.run_id} name={versus.name} other={versus.other} format={format} opener={versus.opener} onClose={() => setVersus(null)} />
      )}
    </Panels>
  );
}
