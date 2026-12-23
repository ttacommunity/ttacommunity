/** Turn order and starting seat advantage page: win rates and placement rates by player count and skill tier. */
import { tr } from '@ttac/shared/i18n';
import { useState } from 'react';
import { currentRun, seatAnalysis, type Format, type SeatAnalysisTier, type SeatStatsGroup, type SeatWinrateRow } from '@ttac/shared/ratings';
import Segmented from '@ttac/shared/Segmented';
import { seatDelta, seatDeltaText, seatSpread, seatTierOptions } from '../lib/analysis';
import MetricCard, { MetricGrid } from './MetricCard';
import ScrollTable from './ScrollTable';
import Waiting from './Waiting';
import { count, counted } from '@ttac/shared/numbers';
import { useKeptLoad } from './useLoad';
import Panel from './Panel';
import Panels from './Panels';
import { OptionsPanel, OptionsSection, OptionsToggle } from './SideDrawer';
import ViewBar, { FormatPick } from './ViewBar';
import { seatDeltaClass } from '../lib/player-view';
import { seatPlace } from '../lib/seat-tables';

const SEAT_NAMES: Record<number, string> = {
  1: tr('Seat 1 (Starting Player)'),
  2: tr('Seat 2 (Second Player)'),
  3: tr('Seat 3 (Third Player)'),
  4: tr('Seat 4 (Fourth Player)'),
};

/** SeatAnalysisPage displays empirical win rates and finishing placements by turn order. */
export default function SeatAnalysisPage({ apiUrl }: { apiUrl: string }) {
  const [tier, setTier] = useState<SeatAnalysisTier>('all');
  const [format, setFormat] = useState<Format>(0);
  const [optionsOpen, setOptionsOpen] = useState(false);

  const load = useKeptLoad(`${tier}/${format}`, () => currentRun(apiUrl).then((r) => seatAnalysis(apiUrl, r.run_id, tier, format)));
  const tierOptions = seatTierOptions(load.kind === 'ready' ? load.data.tiers : []);

  const bar = (
    <>
      <ViewBar actions={<OptionsToggle title={tr('Skill Tier')} active={tier !== 'all'} open={optionsOpen} onClick={() => setOptionsOpen(!optionsOpen)} />}>
        <FormatPick value={format} onChange={setFormat} what="seat win rates" />
      </ViewBar>
      {optionsOpen && (
        <OptionsPanel label={tr('Seat analysis options')} onClose={() => setOptionsOpen(false)} reset={() => setTier('all')}>
          <OptionsSection icon="⚔️" title={tr('Skill Tier')} tip={tr('Glicko-D average of the table')}>
            <Segmented label={tr('Skill Tier')} options={tierOptions} value={tier} onChange={setTier} />
          </OptionsSection>
        </OptionsPanel>
      )}
    </>
  );

  if (load.kind !== 'ready') {
    return (
      <>
        {bar}
        <Waiting load={load} what="the seat win rates" />
      </>
    );
  }

  const data = load.data;
  const totalGames = data.groups.reduce((acc: number, g: SeatStatsGroup) => acc + g.total_games, 0);

  const group4P = data.groups.find((g: SeatStatsGroup) => g.player_count === 4);
  const group3P = data.groups.find((g: SeatStatsGroup) => g.player_count === 3);
  const group2P = data.groups.find((g: SeatStatsGroup) => g.player_count === 2);

  const delta4P = seatSpread(group4P);
  const delta3P = seatSpread(group3P);
  const delta2P = seatSpread(group2P);

  return (
    <>
      {bar}
      <Panels>
        <MetricGrid>
          <MetricCard label={tr('Analyzed Matches')} value={count(totalGames)} note={tr('Full corpus sample')} tone="win" />
          <MetricCard label={tr('4-Player Seat 1 vs 4')} value={delta4P !== null ? seatDeltaText(delta4P) : '—'} note={tr('First vs fourth player spread')} />
          <MetricCard label={tr('3-Player Seat 1 vs 3')} value={delta3P !== null ? seatDeltaText(delta3P) : '—'} note={tr('First vs third player spread')} />
          <MetricCard label={tr('2-Player Seat 1 vs 2')} value={delta2P !== null ? seatDeltaText(delta2P) : '—'} note={tr('Starting duel advantage')} />
        </MetricGrid>

        {data.groups.map((group: SeatStatsGroup) => {
          const pc = group.player_count;
          const parity = (100 / pc).toFixed(2);
          return (
            <Panel
              key={pc}
              id={`seats-${pc}p`}
              title={`${tr('{count}-Player Matches', { count: pc })} • ${counted(group.total_games, 'game')}`}
              aside={<span className="tag">{tr('Expected Parity: {percent}% per seat', { percent: parity })}</span>}
            >
              <ScrollTable label={tr('Placement by seat')}>
                <table className="leaderboard-table">
                  <caption className="visually-hidden">{tr('{count}-Player Turn Order Win Rates and Placement Distribution', { count: pc })}</caption>
                  <thead>
                    <tr>
                      <th scope="col" className="seat-col-order">{tr('Turn Order')}</th>
                      <th scope="col" className="seat-col-num">{tr('Matches')}</th>
                      <th scope="col" className="seat-col-num">{tr('Wins')}</th>
                      <th scope="col" className="seat-col-num">{tr('Draws')}</th>
                      <th scope="col" className="seat-col-num">{tr('Win Rate')}</th>
                      <th scope="col" className="seat-col-num">{tr('Delta vs Parity')}</th>
                      {Array.from({ length: pc }, (_, idx) => (
                        <th key={idx + 1} scope="col" className="seat-col-num">
                          {[tr('1st Place'), tr('2nd Place'), tr('3rd Place'), tr('4th Place')][idx]}
                        </th>
                      ))}
                    </tr>
                  </thead>
                  <tbody>
                    {group.seats.map((s: SeatWinrateRow) => {
                      const delta = seatDelta(s.win_rate, pc);
                      const deltaClass = seatDeltaClass(delta);
                      return (
                        <tr key={s.seat}>
                          <td className="seat-cell-order">{SEAT_NAMES[s.seat] ?? tr('Seat {seat}', { seat: s.seat })}</td>
                          <td className="seat-col-num">{count(s.games)}</td>
                          <td className="seat-cell-wins">{count(s.wins)}</td>
                          <td className="seat-col-num">{count(s.draws)}</td>
                          <td className="seat-cell-rate">
                            {s.win_rate.toFixed(2)}%
                          </td>
                          <td className={`seat-cell-delta ${deltaClass}`}>
                            {seatDeltaText(delta)}
                          </td>
                          {Array.from({ length: pc }, (_, idx) => {
                            const placeNum = idx + 1;
                            const taken = seatPlace(s.places, placeNum);
                            return (
                              <td key={placeNum} className="seat-col-num">
                                <span>{taken.rate}%</span>{' '}
                                <span className="seat-place-count">({count(taken.count)})</span>
                              </td>
                            );
                          })}
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </ScrollTable>
            </Panel>
          );
        })}
      </Panels>
    </>
  );
}
