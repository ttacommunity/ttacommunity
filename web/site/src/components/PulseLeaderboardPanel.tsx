/** Per-mode seasonal TTA Pulse leaderboard with options menu (Ranked vs All, Conservative vs Raw, calibration range, Activity tiers). */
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

function InactivityBadge({ tier, penalty, maxTier }: { tier: number; penalty: number; maxTier: number }) {
  if (tier <= 0) {
    return (
      <span className="pulse-activity-active" title={`Active (Tier 0 of ${maxTier} — no inactivity penalty)`}>
        Active
      </span>
    );
  }
  const severity = tier >= 3 ? 'pulse-inactivity-high' : 'pulse-inactivity-mild';
  return (
    <span
      className={`pulse-inactivity-badge ${severity}`}
      title={`Inactivity Penalty Tier ${tier}/${maxTier} (−${penalty} pts). +1 tier per idle week (max ${maxTier}), −1 tier per game played.`}
    >
      Tier {tier} (−{penalty})
    </span>
  );
}

function RankBadge({ rank, provisional }: { rank: number; provisional: boolean }) {
  if (provisional || rank <= 0) {
    return <span className="pulse-rank-unranked">—</span>;
  }
  const medal = rank === 1 ? ' pulse-rank-1' : rank === 2 ? ' pulse-rank-2' : rank === 3 ? ' pulse-rank-3' : '';
  return <span className={`pulse-rank-num${medal}`}>{rank}</span>;
}

function CalibrationRangeBand({ lo, hi, calTarget }: { lo: number; hi: number; calTarget: number }) {
  return (
    <div
      className="pulse-range-band"
      title={`Estimated rating band (${lo.toFixed(0)}–${hi.toFixed(0)}): how far this rating can shift once past opponents finish their ${calTarget}-game calibration (or at the 2-week pre-end cutoff).`}
    >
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
          <span className="tag" title="Current leaderboard view settings">
            {viewSummary}
          </span>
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
        <div id="pulse-board-options" className="pulse-board-options">
          <div className="pulse-option-group">
            <span className="pulse-mode-detail">Players</span>
            <Segmented
              label="Player calibration filter"
              look="choice"
              options={scopeOptions}
              value={scope}
              onChange={setScopeOverride}
            />
          </div>
          <label
            className="pulse-sound-toggle"
            title="Add an extra column showing each player's raw Glicko-2 skill estimate (r ± RD) alongside Conservative."
          >
            <input
              type="checkbox"
              checked={showRaw}
              onChange={(e) => setShowRaw(e.target.checked)}
            />
            <span>Show raw rating (r ± RD)</span>
          </label>
        </div>
      )}

      {load.kind !== 'ready' && <Waiting load={load} what="the seasonal leaderboard" form="inline" />}

      {load.kind === 'ready' && !hasRows && (
        <p className="pulse-mode-detail">
          {totalCount > 0 && scope === 'ranked'
            ? `No players have finished ${board?.calibration_target ?? 5} calibration games in ${mode} yet. Switch Options to "All players" to view provisional entries.`
            : `No finished ${mode} matches in this season yet.`}
        </p>
      )}

      {load.kind === 'ready' && board !== null && hasRows && (
        <table className="leaderboard-table pulse-standings-table">
          <thead>
            <tr>
              <th className="rank-col">#</th>
              <th className="col-start">{showPairs ? 'Fixed Pair' : 'Player'}</th>
              <th className="num cell-nowrap" title="Ranking score: r − 3·RD − Inactivity Penalty">
                Conservative
              </th>
              {!showPairs && (
                <th
                  className="col-center cell-nowrap"
                  title={`Estimated range the current rating can shift once past opponents finish their ${calTarget}-game calibration (or at the 2-week pre-end cutoff).`}
                >
                  Rating Band
                </th>
              )}
              {showRaw && (
                <th className="num cell-nowrap" title="Raw Glicko-2 skill estimate and rating deviation (r ± RD)">
                  Raw (r ± RD)
                </th>
              )}
              <th
                className="col-center cell-nowrap"
                title={`Inactivity Penalty tier (0–${board.max_inactivity_tier}): +1 per idle week, −1 per game played.`}
              >
                Activity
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
                      <td className="rank-col">
                        <RankBadge rank={p.rank} provisional={p.provisional} />
                      </td>
                      <td className="col-start">
                        {p.team_name ? (
                          <div className="pulse-pair-cell">
                            <span className="pulse-pair-team-name">
                              <strong>{p.team_name}</strong>
                              {p.provisional && (
                                <span
                                  className="pulse-prov-tag"
                                  title={`Provisional: ${p.calibration_games}/${p.calibration_target} calibration games`}
                                >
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
                              <span
                                className="pulse-prov-tag"
                                title={`Provisional: ${p.calibration_games}/${p.calibration_target} calibration games`}
                              >
                                {p.calibration_games}/{p.calibration_target}
                              </span>
                            )}
                          </>
                        )}
                      </td>
                      <td
                        className="num cell-nowrap"
                        title={
                          p.rd != null
                            ? `Conservative ${p.conservative_rating.toFixed(1)} · Raw ${p.rating.toFixed(1)} ± ${p.rd.toFixed(0)}${p.inactivity_penalty > 0 ? ` · Inactivity Tier ${p.inactivity_tier} (−${p.inactivity_penalty})` : ''}`
                            : undefined
                        }
                      >
                        <strong className={ratingClass}>{p.conservative_rating.toFixed(1)}</strong>
                      </td>
                      {showRaw && (
                        <td className="num cell-nowrap">
                          {p.rating.toFixed(1)}
                          {p.rd != null && <span className="pulse-mode-detail"> ±{p.rd.toFixed(0)}</span>}
                        </td>
                      )}
                      <td className="col-center cell-nowrap">
                        <InactivityBadge tier={p.inactivity_tier} penalty={p.inactivity_penalty} maxTier={board.max_inactivity_tier} />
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
                      <td className="rank-col">
                        <RankBadge rank={r.rank} provisional={r.provisional} />
                      </td>
                      <td className="col-start">
                        <PlayerLink name={r.player} />
                        {r.provisional && (
                          <span
                            className="pulse-prov-tag"
                            title={`Provisional: ${r.calibration_games}/${r.calibration_target} calibration games`}
                          >
                            {r.calibration_games}/{r.calibration_target}
                          </span>
                        )}
                      </td>
                      <td
                        className="num cell-nowrap"
                        title={
                          r.rd != null
                            ? `Conservative ${r.conservative_rating.toFixed(1)} · Raw ${r.rating.toFixed(1)} ± ${r.rd.toFixed(0)}${r.inactivity_penalty > 0 ? ` · Inactivity Tier ${r.inactivity_tier} (−${r.inactivity_penalty})` : ''}`
                            : undefined
                        }
                      >
                        <strong className={ratingClass}>{r.conservative_rating.toFixed(1)}</strong>
                      </td>
                      <td className="col-center cell-nowrap">
                        {r.range_low != null && r.range_high != null ? (
                          <CalibrationRangeBand lo={r.range_low} hi={r.range_high} calTarget={calTarget} />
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
                        <InactivityBadge tier={r.inactivity_tier} penalty={r.inactivity_penalty} maxTier={board.max_inactivity_tier} />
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
      )}
    </Panel>
  );
}
