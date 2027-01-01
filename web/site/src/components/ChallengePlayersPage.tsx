/** The challenge players: everyone with a counted entry, searchable and sortable, by rating or total. */
import { tr } from '@ttac/shared/i18n';
import Tr from '@ttac/shared/Tr';
import { useMemo, useState } from 'react';
import SortHeader, { useSort } from '@ttac/shared/SortHeader';
import type { SortColumns } from '@ttac/shared/sort';
import { formatDate, viewerZone } from '@ttac/shared/time';
import { challengePlayers, type ChallengePlayerSummary } from '@ttac/shared/ratings';
import { byMeasure, formatMeasure, matchingPlayers, measureOf, type Measure } from '../lib/challenges';
import { ChallengePlayerLink, MeasureSwitch, useChoice, VerifiedSwitch } from './ChallengeParts';
import { useKeptLoad } from './useLoad';
import { useMyPlayer } from './FindMe';
import PlayerSearch from './PlayerSearch';
import Waiting from './Waiting';
import PageHeader from '@ttac/shared/PageHeader';
import Panel from './Panel';
import ScrollTable from './ScrollTable';

type Col = 'player' | 'overall' | 'records' | 'played' | 'verified' | 'original' | 'expansion' | 'mix' | 'last';

function columns(measure: Measure): SortColumns<ChallengePlayerSummary, Col> {
  return {
    player: { value: (p) => p.player, first: 'asc' },
    overall: { value: (p) => measureOf(p, measure), first: 'desc' },
    records: { value: (p) => p.records, first: 'desc' },
    played: { value: (p) => p.played, first: 'desc' },
    verified: { value: (p) => p.verified, first: 'desc' },
    original: { value: (p) => measureOf(p, measure, 'original'), first: 'desc' },
    expansion: { value: (p) => measureOf(p, measure, 'expansion'), first: 'desc' },
    mix: { value: (p) => measureOf(p, measure, 'mix'), first: 'desc' },
    last: { value: (p) => p.last_entry, first: 'desc' },
  };
}

/** ChallengePlayersPage loads the players for the chosen entries and lists them. */
export default function ChallengePlayersPage({ apiUrl }: { apiUrl: string }) {
  const [verified, setVerified] = useChoice('verified');
  const [measure, setMeasure] = useChoice('measure');
  const [query, setQuery] = useState('');
  const me = useMyPlayer(apiUrl);
  const load = useKeptLoad(`players-${verified}`, () => challengePlayers(apiUrl, verified === 'verified'));
  const players = load.kind === 'ready' ? matchingPlayers(byMeasure(load.data.players, measure), query) : [];
  const names = useMemo(() => (load.kind === 'ready' ? load.data.players.map((p) => ({ name: p.player })) : []), [load]);
  const [rows, sort, onSort] = useSort(players, columns(measure));
  const zone = viewerZone();

  return (
    <>
      <PageHeader
        title={tr('Players')}
        subtitle={
          <><Tr text="Switch between <1>Rating</1>: each best domination as a percentage of the record (holding the record = 100%), averaged over every challenge, so unplayed ones count as 0%; and <2>Total</2>: the plain sum of each player's best dominations. Click a column to sort." parts={[(words) => <strong>{words}</strong>, (words) => <strong>{words}</strong>]} /></>
        }
      />
      <div className="view-bar challenges-bar">
        <PlayerSearch players={names} value={query} onChange={setQuery} me={{ player: me, does: 'find' }} />
        <div className="challenges-bar-group">
          <MeasureSwitch value={measure} onChange={setMeasure} />
          <VerifiedSwitch value={verified} onChange={setVerified} />
        </div>
      </div>
      {load.kind !== 'ready' ? (
        <Waiting load={load} what="the players" />
      ) : (
        <Panel label={tr('Players')}>
          <ScrollTable label={tr('Players')}>
            <table className="leaderboard-table">
              <caption className="visually-hidden">{tr('Every player with a challenge entry, with their figures')}</caption>
              <thead>
                <tr>
                  <SortHeader col="player" sort={sort} onSort={onSort}>
                    {tr('Player')}
                  </SortHeader>
                  <SortHeader col="overall" sort={sort} onSort={onSort} align="end">
                    {measure === 'rating' ? tr('Rating') : tr('Total')}
                  </SortHeader>
                  <SortHeader col="records" sort={sort} onSort={onSort} align="end">
                    {tr('Records')}
                  </SortHeader>
                  <SortHeader col="played" sort={sort} onSort={onSort} align="end">
                    {tr('Played')}
                  </SortHeader>
                  <SortHeader col="verified" sort={sort} onSort={onSort} align="end">
                    {tr('Verified')}
                  </SortHeader>
                  <SortHeader col="original" sort={sort} onSort={onSort} align="end">
                    {tr('Original')}
                  </SortHeader>
                  <SortHeader col="expansion" sort={sort} onSort={onSort} align="end">
                    {tr('Expansion')}
                  </SortHeader>
                  <SortHeader col="mix" sort={sort} onSort={onSort} align="end">
                    {tr('Mix')}
                  </SortHeader>
                  <SortHeader col="last" sort={sort} onSort={onSort}>
                    {tr('Last entry')}
                  </SortHeader>
                </tr>
              </thead>
              <tbody>
                {rows.map((p) => (
                  <tr key={p.player}>
                    <td>
                      <ChallengePlayerLink name={p.player} />
                    </td>
                    <td className="num challenges-score">{formatMeasure(measureOf(p, measure), measure)}</td>
                    <td className="num">{p.records || ''}</td>
                    <td className="num">{p.played}</td>
                    <td className="num">{p.verified}</td>
                    <td className="num">{formatMeasure(measureOf(p, measure, 'original'), measure)}</td>
                    <td className="num">{formatMeasure(measureOf(p, measure, 'expansion'), measure)}</td>
                    <td className="num">{formatMeasure(measureOf(p, measure, 'mix'), measure)}</td>
                    <td className="muted">{formatDate(p.last_entry, zone)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </ScrollTable>
        </Panel>
      )}
    </>
  );
}
