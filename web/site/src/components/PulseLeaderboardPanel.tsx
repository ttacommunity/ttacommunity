/** Per-mode seasonal TTA Pulse leaderboard with options menu (Ranked vs All, Conservative vs Raw, calibration range, Activity tiers). */
import { statusClass } from '@ttac/shared/status';
import Message from './Message';
import ScrollTable from './ScrollTable';
import ViewBar from './ViewBar';
import CheckOption from './CheckOption';
import { ColumnNote } from '@ttac/shared/Tip';
import { useEffect, useState } from 'react';
import Segmented, { type Option } from '@ttac/shared/Segmented';
import {
  defaultStandingsScope,
  fetchPulseLeaderboard,
  fetchPulseSeasons,
  type PulseLeaderboard,
  type PulseLeaderboardMode,
  type PulseSeasonInfo,
  type StandingsScope,
} from '../lib/pulse';
import type { LoadState } from '../lib/waiting';
import Panel from './Panel';
import PlayerLink from './PlayerLink';
import Waiting from './Waiting';

const FFA_MODE_OPTIONS: Option<PulseLeaderboardMode>[] = [
  { value: 'overall', label: 'Overall' },
  { value: '1v1', label: '1v1' },
  { value: '3p', label: '3p' },
  { value: '4p', label: '4p' },
];

const TEAM_MODE_OPTIONS: Option<PulseLeaderboardMode>[] = [
  { value: '2v2', label: '2v2 (Separate)' },
];

type TeamView = 'individual' | 'pairs';

const TEAM_VIEW_OPTIONS: Option<TeamView>[] = [
  { value: 'individual', label: 'Individual' },
  { value: 'pairs', label: 'Fixed Pairs' },
];

interface Props {
  apiUrl: string;
  initialSeasonSlug?: string;
  refreshKey?: number;
}

function InactivityBadge({ tier, penalty }: { tier: number; penalty: number }) {
  if (tier <= 0) return <span className={statusClass('good')}>Active</span>;
  return (
    <span className={statusClass(tier >= 3 ? 'bad' : 'warn')}>
      Tier {tier} (−{penalty})
    </span>
  );
}

function CalibrationRangeBand({ lo, hi }: { lo: number; hi: number }) {
  return (
    <div className={`${statusClass('calibration')} pulse-range-band`}>
      <span className="pulse-range-bound">{lo.toFixed(0)}</span>
      <span className="pulse-range-track" aria-hidden="true">
        <span className="pulse-range-dot" />
      </span>
      <span className="pulse-range-bound">{hi.toFixed(0)}</span>
    </div>
  );
}

export default function PulseLeaderboardPanel({ apiUrl, initialSeasonSlug, refreshKey = 0 }: Props) {
  const [seasons, setSeasons] = useState<PulseSeasonInfo[]>([]);
  const [seasonsAsked, setSeasonsAsked] = useState(false);
  const [season, setSeason] = useState(initialSeasonSlug ?? '');
  const [mode, setMode] = useState<PulseLeaderboardMode>('overall');
  const [teamView, setTeamView] = useState<TeamView>('individual');
  const [optionsOpen, setOptionsOpen] = useState(false);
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
    if (!seasonKnown) return undefined;
    let active = true;
    fetchPulseLeaderboard(apiUrl, mode, season || undefined)
      .then((data) => {
        if (!active) return;
        setBoard(data);
        setLoad({ kind: 'ready' });
      })
      .catch((err) => {
        if (!active) return;
        setLoad({ kind: 'error', message: err instanceof Error ? err.message : 'unknown error' });
      });
    return () => {
      active = false;
    };
  }, [apiUrl, mode, season, seasonKnown, refreshKey]);

  const calTarget = board?.calibration_target ?? 5;
  const scopeOptions: Option<StandingsScope>[] = [
    { value: 'all', label: 'All players' },
    { value: 'ranked', label: `Ranked (${calTarget}+)` },
  ];

  const scope: StandingsScope = scopeOverride ?? defaultStandingsScope(board?.calibrated_count ?? 0);
  const showPairs = mode === '2v2' && teamView === 'pairs';
  const visiblePairs = (board?.pairs ?? []).filter((p) => scope === 'all' || !p.provisional);
  const visibleEntries = (board?.entries ?? []).filter((r) => scope === 'all' || !r.provisional);
  const hasRows = showPairs ? visiblePairs.length > 0 : visibleEntries.length > 0;
  const totalCount = showPairs ? (board?.pairs.length ?? 0) : (board?.entries.length ?? 0);

  const viewSummary = [
    scope === 'ranked' ? `Ranked ${calTarget}+` : 'All',
    ...(showRaw ? ['+ Raw'] : []),
  ].join(' · ');

  return (
    <Panel
      id="pulse-leaderboard"
      icon="🏆"
      title="Seasonal Standings"
      subtitle={
        mode === 'overall'
          ? 'Combined 1v1, 3p & 4p GlickoD ratings (2v2 tracked separately).'
          : `GlickoD with ${calTarget}-game calibration, conservative ranking (r − 3·RD), and inactivity tiers.`
      }
      aside={
        <div className="pulse-board-aside">
          <span className="tag">{viewSummary}</span>
          <button
            type="button"
            className="btn-quiet btn-compact"
            aria-expanded={optionsOpen}
            aria-controls="pulse-board-options"
            onClick={() => setOptionsOpen((o) => !o)}
          >
            Options
          </button>
          {seasons.length > 0 && (
            <select
              aria-label="Select Pulse season"
              className="input-antique"
              value={season}
              onChange={(e) => setSeason(e.target.value)}
            >
              {seasons.map((s) => (
                <option key={s.slug} value={s.slug}>
                  {s.name}
                </option>
              ))}
            </select>
          )}
        </div>
      }
    >
      <div className="pulse-board-controls">
        <div className="pulse-mode-group">
          <Segmented
            label="Free-for-all leaderboard mode"
            look="tabs"
            options={FFA_MODE_OPTIONS}
            value={mode}
            onChange={setMode}
          />
          <span className="pulse-mode-sep" aria-hidden="true" />
          <Segmented
            label="2v2 separate leaderboard mode"
            look="tabs"
            options={TEAM_MODE_OPTIONS}
            value={mode}
            onChange={setMode}
          />
        </div>
        {mode === '2v2' && (
          <Segmented
            label="2v2 ranking view"
            look="choice"
            options={TEAM_VIEW_OPTIONS}
            value={teamView}
            onChange={setTeamView}
          />
        )}
      </div>

      {optionsOpen && (
        <div id="pulse-board-options">
          <ViewBar
            actions={          <CheckOption
            label="Show raw rating (r ± RD)"
            checked={showRaw}
            onChange={setShowRaw}
          />
            }
          >
            <Segmented
              label="Players shown"
              look="filter"
              options={scopeOptions}
              value={scope}
              onChange={setScopeOverride}
            />
          </ViewBar>
        </div>
      )}

      {load.kind !== 'ready' && <Waiting load={load} what="the seasonal leaderboard" form="inline" />}

      {load.kind === 'ready' && !hasRows && (
        <Message form="inline">
          {totalCount > 0 && scope === 'ranked'
            ? `No players have finished ${board?.calibration_target ?? 5} calibration games in ${mode} yet. Switch Options to "All players" to view provisional entries.`
            : `No finished ${mode} matches in this season yet.`}
        </Message>
      )}

      {load.kind === 'ready' && board !== null && hasRows && (
        <ScrollTable label="Seasonal standings">
        <table className="leaderboard-table pulse-standings-table">
          <caption className="visually-hidden">Seasonal standings, {mode}</caption>
          <thead>
            <tr>
              <th className="rank-col">#</th>
              <th className="col-start">
                {showPairs ? 'Fixed Pair' : 'Player'}
                <ColumnNote
                  note={`A figure such as 2/${calTarget} beside a name is calibration games played of the ${calTarget} needed; unranked until then.`}
                />
              </th>
              <th className="num cell-nowrap">
                Conservative
                <ColumnNote note="Ranking score: r − 3·RD − Inactivity Penalty" />
              </th>
              {!showPairs && (
                <th className="col-center cell-nowrap">
                  Rating Band
                  <ColumnNote
                    note={`Estimated range the current rating can shift once past opponents finish their ${calTarget}-game calibration (or at the 2-week pre-end cutoff).`}
                  />
                </th>
              )}
              {showRaw && (
                <th className="num cell-nowrap">
                  Raw (r ± RD)
                  <ColumnNote note="Raw Glicko-2 skill estimate and rating deviation (r ± RD)" />
                </th>
              )}
              <th className="col-center cell-nowrap">
                Activity
                <ColumnNote note={`Inactivity Penalty tier (0–${board.max_inactivity_tier}): +1 per idle week, −1 per game played.`} />
              </th>
              <th className="num cell-nowrap">Games</th>
              <th className="num cell-nowrap">W–D–L</th>
            </tr>
          </thead>
          <tbody>
            {showPairs
              ? visiblePairs.map((p, idx) => {
                  const firstProv = p.provisional && idx > 0 && !visiblePairs[idx - 1].provisional;
                  const ratingClass =
                    p.inactivity_tier >= 3
                      ? 'pulse-rating-primary pulse-rating-penalized-high'
                      : p.inactivity_tier > 0
                        ? 'pulse-rating-primary pulse-rating-penalized'
                        : 'pulse-rating-primary';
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
                                <span className={`${statusClass('calibration')} pulse-prov-tag`}>
                                  {p.calibration_games}/{p.calibration_target}
                                </span>
                              )}
                            </span>
                            <span className="pulse-mode-detail">
                              <PlayerLink name={p.player_a} /> &amp; <PlayerLink name={p.player_b} />
                            </span>
                          </div>
                        ) : (
                          <>
                            <PlayerLink name={p.player_a} /> &amp; <PlayerLink name={p.player_b} />
                            {p.provisional && (
                              <span className={`${statusClass('calibration')} pulse-prov-tag`}>
                                {p.calibration_games}/{p.calibration_target}
                              </span>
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
                  const ratingClass =
                    r.inactivity_tier >= 3
                      ? 'pulse-rating-primary pulse-rating-penalized-high'
                      : r.inactivity_tier > 0
                        ? 'pulse-rating-primary pulse-rating-penalized'
                        : 'pulse-rating-primary';
                  return (
                    <tr
                      key={r.player}
                      className={`${r.provisional ? 'pulse-row-provisional' : ''}${firstProv ? ' pulse-row-divider' : ''}`}
                    >
                      <td className={!r.provisional && r.rank >= 1 && r.rank <= 3 ? 'rank-col top-3-rank' : 'rank-col'}>
                        {r.provisional || r.rank <= 0 ? '—' : r.rank}
                      </td>
                      <td className="col-start">
                        <PlayerLink name={r.player} />
                        {r.provisional && (
                          <span className={`${statusClass('calibration')} pulse-prov-tag`}>
                            {r.calibration_games}/{r.calibration_target}
                          </span>
                        )}
                      </td>
                      <td className="num cell-nowrap">
                        <strong className={ratingClass}>{r.conservative_rating.toFixed(1)}</strong>
                      </td>
                      <td className="col-center cell-nowrap">
                        {r.range_low != null && r.range_high != null ? (
                          <CalibrationRangeBand lo={r.range_low} hi={r.range_high} />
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
                        {r.wins}–{r.draws}–{r.losses}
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
