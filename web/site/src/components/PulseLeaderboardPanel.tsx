/** Per-mode seasonal TTA Pulse leaderboard with options menu (Ranked vs All, Conservative vs Raw, calibration range, Activity tiers). */
import { tr } from '@ttac/shared/i18n';
import { statusClass } from '@ttac/shared/status';
import Message from './Message';
import ScrollTable from './ScrollTable';
import ViewBar from './ViewBar';
import CheckOption from './CheckOption';
import Tip, { ColumnNote } from '@ttac/shared/Tip';
import { useEffect, useState } from 'react';
import Segmented, { type Option } from '@ttac/shared/Segmented';
import {
  defaultStandingsScope,
  fetchPulseLeaderboard,
  fetchPulseSeasons,
  nextLoadOnError,
  type PulseLeaderboard,
  type PulseLeaderboardMode,
  type PulseSeasonInfo,
  type StandingsScope,
  bandPlace,
  calibrationBadge,
  calibrationTooltip,
  formatModeBonus,
  formatStandingRecord,
  overallModesTooltip,
  recordColumnLabel,
} from '../lib/pulse';
import type { LoadState } from '../lib/waiting';
import Panel from './Panel';
import { Flag } from './PlayerMarks';
import PlayerLink from './PlayerLink';
import type { SearchPlayer } from './PlayerSearch';
import Waiting from './Waiting';

const FFA_MODE_OPTIONS: Option<PulseLeaderboardMode>[] = [
  { value: 'overall', label: tr('Overall') },
  { value: '1v1', label: '1v1' },
  { value: '3p', label: '3p' },
  { value: '4p', label: '4p' },
];

const TEAM_MODE_OPTIONS: Option<PulseLeaderboardMode>[] = [
  {
    value: '2v2',
    label: '2v2',
    tooltip: tr('2v2 is tracked separately and is not included in Overall standings.'),
  },
];

type TeamView = 'individual' | 'pairs';

const TEAM_VIEW_OPTIONS: Option<TeamView>[] = [
  { value: 'individual', label: tr('Individual') },
  { value: 'pairs', label: tr('Fixed Pairs') },
];

interface Props {
  apiUrl: string;
  initialSeasonSlug?: string;
  refreshKey?: number;
  onPlayersChange?: (players: SearchPlayer[]) => void;
}

function InactivityBadge({ tier, penalty }: { tier: number; penalty: number }) {
  if (tier <= 0) return <span className={statusClass('good')}>{tr('Active')}</span>;
  return (
    <span className={statusClass(tier >= 3 ? 'bad' : 'warn')}>{tr('Tier {tier} (−{penalty})', { tier, penalty })}</span>
  );
}

function CalibrationRangeBand({ lo, hi, score }: { lo: number; hi: number; score: number }) {
  const place = bandPlace(score, lo, hi);
  const said =
    place.outside === 'below'
      ? tr('The ranking score is below this band.')
      : place.outside === 'above'
        ? tr('The ranking score is above this band.')
        : tr('The ranking score is {percent}% of the way along it.', { percent: place.at });
  return (
    <div className={`${statusClass('calibration')} pulse-range-band`}>
      <span className="pulse-range-bound">{lo.toFixed(0)}</span>
      <svg className="pulse-range-track" viewBox="0 0 36 8" aria-hidden="true">
        <line className="pulse-range-line" x1="4" y1="4" x2="32" y2="4" />
        <circle className="pulse-range-dot" cx={4 + (place.at * 28) / 100} cy="4" r="3" />
      </svg>
      <span className="pulse-range-bound">{hi.toFixed(0)}</span>
      <span className="visually-hidden">{said}</span>
    </div>
  );
}

export default function PulseLeaderboardPanel({ apiUrl, initialSeasonSlug, refreshKey = 0, onPlayersChange }: Props) {
  const [seasons, setSeasons] = useState<PulseSeasonInfo[]>([]);
  const [seasonsAsked, setSeasonsAsked] = useState(false);
  const [season, setSeason] = useState(initialSeasonSlug ?? '');
  const [mode, setMode] = useState<PulseLeaderboardMode>('overall');
  const [teamView, setTeamView] = useState<TeamView>('individual');
  const [scopeOverride, setScopeOverride] = useState<StandingsScope | null>(null);
  const [showRaw, setShowRaw] = useState(false);
  const [load, setLoad] = useState<LoadState>({ kind: 'loading' });
  const [board, setBoard] = useState<PulseLeaderboard | null>(null);

  const seasonKnown = season !== '' || seasonsAsked;

  useEffect(() => {
    let active = true;
    fetchPulseSeasons(apiUrl)
      .then((list) => {
        if (!active) return;
        setSeasons(list);
        setSeason((cur) => cur || list[0]?.slug || '');
        setSeasonsAsked(true);
      })
      .catch(() => setSeasonsAsked(true));
    return () => {
      active = false;
    };
  }, [apiUrl]);

  useEffect(() => {
    setLoad({ kind: 'loading' });
  }, [mode, season]);

  useEffect(() => {
    if (!seasonKnown) return undefined;
    let active = true;
    fetchPulseLeaderboard(apiUrl, mode, season || undefined)
      .then((data) => {
        if (!active) return;
        setBoard(data);
        if (data !== null) {
          onPlayersChange?.(data.entries.map((e) => ({ name: e.player, country: e.country ?? null })));
        }
        setLoad({ kind: 'ready' });
      })
      .catch((err) => {
        if (!active) return;
        const msg = err instanceof Error ? err.message : tr('Unknown error');
        setLoad((cur) => nextLoadOnError(cur, msg));
      });
    return () => {
      active = false;
    };
  }, [apiUrl, mode, season, seasonKnown, refreshKey, onPlayersChange]);

  const calTarget = board?.calibration_target ?? 5;
  const maxPerOpp = board?.calibration_max_per_opponent ?? (mode === '3p' || mode === '4p' ? 0 : 2);
  const scopeOptions: Option<StandingsScope>[] = [
    { value: 'all', label: tr('All players') },
    {
      value: 'ranked',
      label:
        mode === 'overall'
          ? tr('Ranked')
          : maxPerOpp > 0
            ? tr('Ranked ({count}*)', { count: calTarget })
            : tr('Ranked ({count}+)', { count: calTarget }),
    },
  ];

  const scope: StandingsScope = scopeOverride ?? defaultStandingsScope(board?.calibrated_count ?? 0);
  const showPairs = mode === '2v2' && teamView === 'pairs';
  const showModes = mode === 'overall';
  const visiblePairs = (board?.pairs ?? []).filter((p) => scope === 'all' || !p.provisional);
  const visibleEntries = (board?.entries ?? []).filter((r) => scope === 'all' || !r.provisional);
  const hasRows = showPairs ? visiblePairs.length > 0 : visibleEntries.length > 0;
  const totalCount = showPairs ? (board?.pairs.length ?? 0) : (board?.entries.length ?? 0);


  return (
    <Panel
      id="pulse-leaderboard"
      icon="🏆"
      title={tr('Seasonal Standings')}
      subtitle={
        mode === 'overall'
          ? tr('Independent 1v1, 3p & 4p GlickoD ratings combined from your strongest format (2v2 tracked separately).')
          : maxPerOpp > 0
            ? tr('GlickoD with {count}-credit calibration (max {cap} per opponent), conservative ranking (r − 3·RD), and inactivity tiers.', { count: calTarget, cap: maxPerOpp })
            : tr('GlickoD with {count}-game calibration, conservative ranking (r − 3·RD), and inactivity tiers.', { count: calTarget })
      }
    >
      <ViewBar
        actions={
          seasons.length > 0 && (
            <label className="pulse-season-pick">
              <span className="visually-hidden">{tr('Season')}</span>
              <select className="input-antique" value={season} onChange={(e) => setSeason(e.target.value)}>
                {seasons.map((s) => (
                  <option key={s.slug} value={s.slug}>
                    {s.name}
                  </option>
                ))}
              </select>
            </label>
          )
        }
      >
        <Segmented
          label={tr('Mode')}
          prefix={<span className="view-bar-label pulse-mode-word">{tr('Mode:')}</span>}
          options={FFA_MODE_OPTIONS}
          value={mode}
          onChange={setMode}
        />
        <span className="pulse-mode-divider" aria-hidden="true" />
        <Segmented label={tr('2v2 mode')} options={TEAM_MODE_OPTIONS} value={mode} onChange={setMode} />
        {mode === '2v2' && (
          <Segmented label={tr('2v2 standings')} options={TEAM_VIEW_OPTIONS} value={teamView} onChange={setTeamView} />
        )}
      </ViewBar>
      <ViewBar>
        <Segmented
          label={tr('Players shown')}
          look="filter"
          options={scopeOptions}
          value={scope}
          onChange={setScopeOverride}
        />
        <CheckOption label={tr('Show raw rating (r ± RD)')} checked={showRaw} onChange={setShowRaw} />
      </ViewBar>

      {load.kind !== 'ready' && <Waiting load={load} what="the seasonal leaderboard" form="inline" />}

      {load.kind === 'ready' && !hasRows && (
        <Message form="inline">
          {totalCount > 0 && scope === 'ranked'
            ? maxPerOpp > 0
              ? tr('No players have finished {count} calibration credits in {mode} yet. Choose "All players" to see provisional entries.', { count: calTarget, mode })
              : tr('No players have finished {count} calibration games in {mode} yet. Choose "All players" to see provisional entries.', { count: calTarget, mode })
            : tr('No finished {mode} matches in this season yet.', { mode })}
        </Message>
      )}

      {load.kind === 'ready' && board !== null && hasRows && (
        <ScrollTable label={tr('Seasonal Standings')}>
        <table className="leaderboard-table pulse-standings-table">
          <caption className="visually-hidden">{tr('Seasonal standings, {mode}', { mode })}</caption>
          <thead>
            <tr>
              <th className="rank-col">#</th>
              <th className="col-start">
                {showPairs ? tr('Fixed Pair') : tr('Player')}
                <ColumnNote
                  note={
                    maxPerOpp > 0
                      ? showPairs
                        ? tr('A badge such as 2/{count}* beside a team shows calibration credits toward the {count} needed: at most {cap} games per opposing pair count (at least {minOpp} opposing pairs). Unranked until calibrated.', { count: calTarget, cap: maxPerOpp, minOpp: Math.ceil(calTarget / maxPerOpp) })
                        : tr('A badge such as 2/{count}* beside a name shows calibration credits toward the {count} needed: at most {cap} games per opponent count (at least {minOpp} opponents). Unranked until calibrated.', { count: calTarget, cap: maxPerOpp, minOpp: Math.ceil(calTarget / maxPerOpp) })
                      : tr('A figure such as 2/{count} beside a name is calibration games played of the {count} needed; unranked until then.', { count: calTarget })
                  }
                />
              </th>
              <th className="num cell-nowrap">
                {tr('Conservative')}
                <ColumnNote
                  note={
                    showModes
                      ? tr('Ranking score: strongest format (r − 3·RD) + Mode Adjustment − Inactivity Penalty')
                      : tr('Ranking score: r − 3·RD − Inactivity Penalty')
                  }
                />
              </th>
              {showModes && (
                <th className="num cell-nowrap">
                  {tr('Modes')}
                  <ColumnNote
                    note={tr('Adjustment from your other played free-for-all formats. Hover a value for the breakdown, or see the Pulse guide for the formula.')}
                  />
                </th>
              )}
              {!showPairs && (
                <th className="col-center cell-nowrap">
                  {tr('Rating Band')}
                  <ColumnNote
                    note={tr("Estimated range the score can move to once past opponents finish their {count}-game calibration (or at the 2-week pre-end cutoff). It is where the score is headed, so today's score can sit outside it; the dot marks today's score.", { count: calTarget })}
                  />
                </th>
              )}
              {showRaw && (
                <th className="num cell-nowrap">
                  {tr('Raw (r ± RD)')}
                  <ColumnNote note={tr('Raw Glicko-2 skill estimate and rating deviation (r ± RD)')} />
                </th>
              )}
              <th className="col-center cell-nowrap">
                {tr('Activity')}
                <ColumnNote note={tr('Inactivity Penalty tier (0–{count}): +1 per idle week, −1 per game played.', { count: board.max_inactivity_tier })} />
              </th>
              <th className="num cell-nowrap">{tr('Games')}</th>
              <th className="num cell-nowrap">{showPairs ? 'W–D–L' : recordColumnLabel(mode)}</th>
            </tr>
          </thead>
          <tbody>
            {showPairs
              ? visiblePairs.map((p, idx) => {
                  const firstProv = p.provisional && idx > 0 && !visiblePairs[idx - 1].provisional;
                  const ratingClass = 'pulse-rating-primary';
                  return (
                    <tr
                      key={`${p.player_a}-${p.player_b}`}
                      className={`${p.provisional ? 'pulse-row-provisional' : ''}${firstProv ? ' pulse-row-divider' : ''}`}
                    >
                      <td className={!p.provisional && p.rank >= 1 && p.rank <= 3 ? 'rank-col top-3-rank' : 'rank-col'}>
                        {p.provisional || p.rank <= 0 ? '—' : p.rank}
                      </td>
                      <td className="col-start">
                        {p.team_name ? (
                          <div className="pulse-pair-cell">
                            <span className="pulse-pair-team-name">
                              <strong>{p.team_name}</strong>
                              {p.provisional && (
                                <Tip note={calibrationTooltip(p.calibration_games, p.calibration_target, p.calibration_opponents, maxPerOpp, true)}>
                                  <span className={`${statusClass('calibration')} pulse-prov-tag`}>
                                    {calibrationBadge(p.calibration_games, p.calibration_target, maxPerOpp)}
                                  </span>
                                </Tip>
                              )}
                            </span>
                            <span className="pulse-mode-detail">
                              <Flag country={p.player_a_country ?? null} /> <PlayerLink name={p.player_a} ranking="pulse" /> &amp;{' '}
                              <Flag country={p.player_b_country ?? null} /> <PlayerLink name={p.player_b} ranking="pulse" />
                            </span>
                          </div>
                        ) : (
                          <>
                            <Flag country={p.player_a_country ?? null} /> <PlayerLink name={p.player_a} ranking="pulse" /> &amp;{' '}
                            <Flag country={p.player_b_country ?? null} /> <PlayerLink name={p.player_b} ranking="pulse" />
                            {p.provisional && (
                              <Tip note={calibrationTooltip(p.calibration_games, p.calibration_target, p.calibration_opponents, maxPerOpp, true)}>
                                <span className={`${statusClass('calibration')} pulse-prov-tag`}>
                                  {calibrationBadge(p.calibration_games, p.calibration_target, maxPerOpp)}
                                </span>
                              </Tip>
                            )}
                          </>
                        )}
                      </td>
                      <td className="num cell-nowrap">
                        <strong className={ratingClass}>{p.conservative_rating.toFixed(1)}</strong>
                      </td>
                      {showRaw && (
                        <td className="num cell-nowrap">
                          {p.rating.toFixed(1)}
                          {p.rd != null && <span className="pulse-mode-detail"> ±{p.rd.toFixed(0)}</span>}
                        </td>
                      )}
                      <td className="col-center cell-nowrap">
                        <InactivityBadge tier={p.inactivity_tier} penalty={p.inactivity_penalty} />
                      </td>
                      <td className="num cell-nowrap">{p.games}</td>
                      <td className="num cell-nowrap">
                        {p.wins}–{p.draws}–{p.losses}
                      </td>
                    </tr>
                  );
                })
              : visibleEntries.map((r, idx) => {
                  const firstProv = r.provisional && idx > 0 && !visibleEntries[idx - 1].provisional;
                  const ratingClass = 'pulse-rating-primary';
                  return (
                    <tr
                      key={r.player}
                      className={`${r.provisional ? 'pulse-row-provisional' : ''}${firstProv ? ' pulse-row-divider' : ''}`}
                    >
                      <td className={!r.provisional && r.rank >= 1 && r.rank <= 3 ? 'rank-col top-3-rank' : 'rank-col'}>
                        {r.provisional || r.rank <= 0 ? '—' : r.rank}
                      </td>
                      <td className="col-start">
                        <Flag country={r.country ?? null} /> <PlayerLink name={r.player} ranking="pulse" />
                        {r.provisional && (
                          <Tip
                            note={calibrationTooltip(
                              r.calibration_games,
                              r.calibration_target,
                              r.calibration_opponents,
                              mode === 'overall' ? (r.calibration_target === 5 ? 2 : 0) : maxPerOpp,
                            )}
                          >
                            <span className={`${statusClass('calibration')} pulse-prov-tag`}>
                              {calibrationBadge(
                                r.calibration_games,
                                r.calibration_target,
                                mode === 'overall' ? (r.calibration_target === 5 ? 2 : 0) : maxPerOpp,
                              )}
                            </span>
                          </Tip>
                        )}
                      </td>
                      <td className="num cell-nowrap">
                        <strong className={ratingClass}>{r.conservative_rating.toFixed(1)}</strong>
                      </td>
                      {showModes && (
                        <td className="num cell-nowrap">
                          <Tip note={overallModesTooltip(r)}>
                            {formatModeBonus(r)}
                          </Tip>
                        </td>
                      )}
                      <td className="col-center cell-nowrap">
                        {r.range_low != null && r.range_high != null ? (
                          <CalibrationRangeBand lo={r.range_low} hi={r.range_high} score={r.conservative_rating} />
                        ) : (
                          <span className="pulse-rank-unranked">—</span>
                        )}
                      </td>
                      {showRaw && (
                        <td className="num cell-nowrap">
                          {r.rating.toFixed(1)}
                          {r.rd != null && <span className="pulse-mode-detail"> ±{r.rd.toFixed(0)}</span>}
                        </td>
                      )}
                      <td className="col-center cell-nowrap">
                        <InactivityBadge tier={r.inactivity_tier} penalty={r.inactivity_penalty} />
                      </td>
                      <td className="num cell-nowrap">{r.games}</td>
                      <td className="num cell-nowrap">
                        {formatStandingRecord(mode, r)}
                      </td>
                    </tr>
                  );
                })}
          </tbody>
        </table>
        </ScrollTable>
      )}
    </Panel>
  );
}
