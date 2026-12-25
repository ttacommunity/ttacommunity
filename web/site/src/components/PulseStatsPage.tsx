/** TTA Pulse stats: games played, the busiest moments, when people play through the week, and players per season. */
import { useEffect, useMemo, useState } from 'react';
import { tr } from '@ttac/shared/i18n';
import PageHeader from '@ttac/shared/PageHeader';
import { browserStorage } from '@ttac/shared/storage';
import { formatDate, formatTime, shownZone, viewerZone } from '@ttac/shared/time';
import { seemsSignedIn, sharedMe } from '../lib/account';
import { clockOf, dayProfile, fetchPulseStats, weekGrid, type PulseStats } from '../lib/pulse-stats';
import type { LoadState } from '../lib/waiting';
import MetricCard, { MetricGrid } from './MetricCard';
import Panel from './Panel';
import Panels from './Panels';
import PulseBusyTimes from './PulseBusyTimes';
import PulseWeek from './PulseWeek';
import ScrollTable from './ScrollTable';
import Waiting from './Waiting';
import './PulseStatsPage.css';

interface Props {
  apiUrl: string;
}

export default function PulseStatsPage({ apiUrl }: Props) {
  const [load, setLoad] = useState<LoadState>({ kind: 'loading' });
  const [stats, setStats] = useState<PulseStats | null>(null);
  const [loadedAt, setLoadedAt] = useState(() => new Date());
  const [zone, setZone] = useState(viewerZone);
  const [now, setNow] = useState(() => new Date());

  useEffect(() => {
    const tick = setInterval(() => setNow(new Date()), 60_000);
    return () => clearInterval(tick);
  }, []);

  useEffect(() => {
    let active = true;
    fetchPulseStats(apiUrl)
      .then((s) => {
        if (!active) return;
        setStats(s);
        setLoadedAt(new Date());
        setLoad({ kind: 'ready' });
      })
      .catch((e: unknown) => active && setLoad({ kind: 'error', message: e instanceof Error ? e.message : String(e) }));
    if (seemsSignedIn(browserStorage())) {
      sharedMe(apiUrl)
        .then((me) => active && me !== null && setZone(shownZone(me.zone, viewerZone())))
        .catch(() => undefined);
    }
    return () => {
      active = false;
    };
  }, [apiUrl]);

  const grid = useMemo(() => (stats === null ? null : weekGrid(stats.slots, stats.slots_from, loadedAt, zone)), [stats, loadedAt, zone]);
  const profile = useMemo(() => (stats === null ? null : dayProfile(stats.slots, stats.slots_from, loadedAt, zone)), [stats, loadedAt, zone]);
  const firstSeason = stats?.seasons.at(-1);

  return (
    <>
      <PageHeader icon="📊" title={tr('TTA Pulse: Stats')} subtitle={tr('How much Pulse is played, and when people are around to play.')} />
      <Waiting load={load} what="Pulse's stats" />
      {stats !== null && grid !== null && profile !== null && (
        <Panels>
          <MetricGrid>
            <MetricCard label={tr('Games played')} value={stats.games} note={firstSeason ? tr('since {date}', { date: formatDate(firstSeason.starts_at, zone) }) : undefined} />
            <MetricCard label={tr('Games a day')} value={stats.games_per_day.toFixed(1)} note={tr('on average')} />
            <MetricCard label={tr('Most games at once')} value={stats.peak_games.count} note={peakNote(stats.peak_games.at, zone)} />
            <MetricCard label={tr('Most players at once')} value={stats.peak_players.count} note={peakNote(stats.peak_players.at, zone)} />
          </MetricGrid>

          <Panel
            icon="⏰"
            title={tr('Busiest times')}
            subtitle={tr('When most players start a game, any day of the week, ± the spread around each peak. Times in {zone}.', { zone })}
          >
            <PulseBusyTimes profile={profile} now={clockOf(now, zone).minute} />
          </Panel>

          <Panel
            icon="🗓️"
            title={tr('When people play')}
            subtitle={tr('Average players starting a game in each hour, since {date} (at most the last 8 weeks). Times in {zone}.', { date: formatDate(stats.slots_from, zone), zone })}
          >
            <PulseWeek grid={grid} />
          </Panel>

          <Panel icon="👥" title={tr('Players per season')}>
            <ScrollTable label={tr('Players per season')}>
              <table className="leaderboard-table">
                <caption className="visually-hidden">{tr('Players and games in each Pulse season')}</caption>
                <thead>
                  <tr>
                    <th scope="col">{tr('Season')}</th>
                    <th scope="col">{tr('Dates')}</th>
                    <th scope="col" className="pulse-stats-figure">{tr('Players')}</th>
                    <th scope="col" className="pulse-stats-figure">{tr('Games')}</th>
                  </tr>
                </thead>
                <tbody>
                  {stats.seasons.map((s) => (
                    <tr key={s.slug}>
                      <td>{s.name}</td>
                      <td>
                        {formatDate(s.starts_at, zone)} – {formatDate(s.ends_at, zone)}
                      </td>
                      <td className="pulse-stats-figure">{s.players}</td>
                      <td className="pulse-stats-figure">{s.games}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </ScrollTable>
          </Panel>
        </Panels>
      )}
    </>
  );
}

/** peakNote says when a peak first happened, on the viewer's clock, or nothing before any game. */
function peakNote(at: string | null | undefined, zone: string): string | undefined {
  return at ? formatTime(at, zone) : undefined;
}
