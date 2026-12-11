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

const MODE_OPTIONS: Option<PulseLeaderboardMode>[] = [
  { value: 'overall', label: 'Overall' },
  { value: '1v1', label: '1v1' },
  { value: '3p', label: '3p' },
  { value: '4p', label: '4p' },
  { value: '2v2', label: '2v2' },
];

type TeamView = 'individual' | 'pairs';

const TEAM_VIEW_OPTIONS: Option<TeamView>[] = [
  { value: 'individual', label: 'Individual' },
  { value: 'pairs', label: 'Fixed Pairs' },
];

type RatingDisplay = 'conservative' | 'raw';

const DISPLAY_OPTIONS: Option<RatingDisplay>[] = [
  { value: 'conservative', label: 'Conservative (r − 3·RD)' },
  { value: 'raw', label: 'Raw (r ± RD)' },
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
      title={`Inactivity Penalty Tier ${tier}/${maxTier} (−${penalty} pts). +1 tier per idle week (max ${maxTier}), −1 tier per game played. True Glicko-2 rating and RD are unaffected.`}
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

function CalibrationRangeBand({ lo, hi }: { lo: number; hi: number }) {
  const spread = Math.round((hi - lo) / 2);
  return (
    <div
      className="pulse-range-band"
      title={`Open calibration range: ${lo.toFixed(0)} to ${hi.toFixed(0)} (±${spread} pts) depending on how still-uncalibrated opponents finish their 5 games (or at season end).`}
    >
      <span className="pulse-range-bound">{lo.toFixed(0)}</span>
      <span className="pulse-range-track" aria-hidden="true">
        <span className="pulse-range-dot" />
      </span>
      <span className="pulse-range-bound">{hi.toFixed(0)}</span>
      <span className="pulse-range-spread">±{spread}</span>
    </div>
  );
}

export default function PulseLeaderboardPanel({ apiUrl, initialSeasonSlug, refreshKey = 0 }: Props) {
  const [seasons, setSeasons] = useState<PulseSeasonInfo[]>([]);
  const [season, setSeason] = useState(initialSeasonSlug ?? '');
  const [mode, setMode] = useState<PulseLeaderboardMode>('overall');
  const [teamView, setTeamView] = useState<TeamView>('individual');
  const [optionsOpen, setOptionsOpen] = useState(false);
  const [scopeOverride, setScopeOverride] = useState<StandingsScope | null>(null);
  const [display, setDisplay] = useState<RatingDisplay>('conservative');
  const [showRange, setShowRange] = useState(false);
  const [load, setLoad] = useState<LoadState>({ kind: 'loading' });
  const [board, setBoard] = useState<PulseLeaderboard | null>(null);

  useEffect(() => {
    let active = true;
    fetchPulseSeasons(apiUrl)
      .then((list) => {
        if (!active) return;
        setSeasons(list);
        if (!season && list.length > 0) setSeason(list[0].slug);
      })
      .catch(() => undefined);
    return () => {
      active = false;
    };
  }, [apiUrl, season]);

  useEffect(() => {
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
  }, [apiUrl, mode, season, refreshKey]);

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
  const hasAnyRange = visibleEntries.some((r) => r.range_low != null && r.range_high != null);

  const viewSummary = [
    scope === 'ranked' ? `Ranked ${calTarget}+` : 'All',
    display === 'conservative' ? 'Conservative' : 'Raw',
    ...(showRange && !showPairs ? ['Range'] : []),
  ].join(' · ');

  return (
    <Panel
      id="pulse-leaderboard"
      icon="🏆"
      title="Seasonal Standings"
      subtitle={
        mode === 'overall'
          ? 'Combined 1v1, 3p & 4p GlickoD ratings (2v2 tracked separately).'
          : 'GlickoD with 5-game recalibration, conservative ranking (r − 3·RD), and inactivity tiers.'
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
        <Segmented label="Leaderboard mode" look="tabs" options={MODE_OPTIONS} value={mode} onChange={setMode} />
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
          <div className="pulse-option-group">
            <span className="pulse-mode-detail">Rating</span>
            <Segmented
              label="Rating display mode"
              look="choice"
              options={DISPLAY_OPTIONS}
              value={display}
              onChange={setDisplay}
            />
          </div>
          {!showPairs && (
            <label
              className="pulse-sound-toggle"
              title="Show the possible low–high rating band for players who faced still-uncalibrated opponents (< 5 games)."
            >
              <input
                type="checkbox"
                checked={showRange}
                onChange={(e) => setShowRange(e.target.checked)}
              />
              <span>Show calibration range</span>
            </label>
          )}
          {showRange && !showPairs && !hasAnyRange && load.kind === 'ready' && (
            <span className="pulse-mode-detail">No open calibration ranges in this view.</span>
          )}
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
              <th>#</th>
              <th>{showPairs ? 'Fixed Pair' : 'Player'}</th>
              <th title={display === 'conservative' ? 'Ranking score: r − 3·RD − Inactivity Penalty' : 'Raw Glicko-2 skill estimate (r ± RD)'}>
                {display === 'conservative' ? 'Conservative' : 'Rating'}
              </th>
              <th title={`Inactivity Penalty tier (0–${board.max_inactivity_tier}): +1 per idle week, −1 per game played. Affects ranking order only, never true RD.`}>
                Activity
              </th>
              <th className="pulse-num-col">Games</th>
              <th className="pulse-num-col">W–D–L</th>
            </tr>
          </thead>
          <tbody>
            {showPairs
              ? visiblePairs.map((p, idx) => {
                  const firstProv = p.provisional && idx > 0 && !visiblePairs[idx - 1].provisional;
                  return (
                    <tr
                      key={`${p.player_a}-${p.player_b}`}
                      className={`${p.provisional ? 'pulse-row-provisional' : ''}${firstProv ? ' pulse-row-divider' : ''}`}
                    >
                      <td>
                        <RankBadge rank={p.rank} provisional={p.provisional} />
                      </td>
                      <td>
                        <PlayerLink name={p.player_a} /> &amp; <PlayerLink name={p.player_b} />
                        {p.provisional && (
                          <span
                            className="pulse-prov-tag"
                            title={`Provisional: ${p.calibration_games}/${p.calibration_target} calibration games`}
                          >
                            {p.calibration_games}/{p.calibration_target}
                          </span>
                        )}
                      </td>
                      <td
                        className="pulse-rating-cell"
                        title={
                          p.rd != null
                            ? `Raw ${p.rating.toFixed(1)} ± ${p.rd.toFixed(0)}${p.inactivity_penalty > 0 ? ` · Inactivity −${p.inactivity_penalty}` : ''} · Ranking ${p.conservative_rating.toFixed(1)}`
                            : undefined
                        }
                      >
                        {display === 'conservative' ? (
                          <>
                            <strong className="pulse-rating-primary">{p.conservative_rating.toFixed(1)}</strong>
                            {p.rd != null && <span className="pulse-mode-detail"> ({p.rating.toFixed(0)} ±{p.rd.toFixed(0)})</span>}
                          </>
                        ) : (
                          <>
                            <strong className="pulse-rating-primary">{p.rating.toFixed(1)}</strong>
                            {p.rd != null && <span className="pulse-mode-detail"> ±{p.rd.toFixed(0)}</span>}
                          </>
                        )}
                      </td>
                      <td>
                        <InactivityBadge tier={p.inactivity_tier} penalty={p.inactivity_penalty} maxTier={board.max_inactivity_tier} />
                      </td>
                      <td className="pulse-num-col">{p.games}</td>
                      <td className="pulse-num-col">
                        {p.wins}–{p.draws}–{p.losses}
                      </td>
                    </tr>
                  );
                })
              : visibleEntries.map((r, idx) => {
                  const lo = display === 'conservative' ? r.range_low : r.raw_range_low;
                  const hi = display === 'conservative' ? r.range_high : r.raw_range_high;
                  const firstProv = r.provisional && idx > 0 && !visibleEntries[idx - 1].provisional;
                  return (
                    <tr
                      key={r.player}
                      className={`${r.provisional ? 'pulse-row-provisional' : ''}${firstProv ? ' pulse-row-divider' : ''}`}
                    >
                      <td>
                        <RankBadge rank={r.rank} provisional={r.provisional} />
                      </td>
                      <td>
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
                        className="pulse-rating-cell"
                        title={
                          r.rd != null
                            ? `Raw ${r.rating.toFixed(1)} ± ${r.rd.toFixed(0)}${r.inactivity_penalty > 0 ? ` · Inactivity −${r.inactivity_penalty}` : ''} · Ranking ${r.conservative_rating.toFixed(1)}`
                            : undefined
                        }
                      >
                        <div>
                          {display === 'conservative' ? (
                            <>
                              <strong className="pulse-rating-primary">{r.conservative_rating.toFixed(1)}</strong>
                              {r.rd != null && <span className="pulse-mode-detail"> ({r.rating.toFixed(0)} ±{r.rd.toFixed(0)})</span>}
                            </>
                          ) : (
                            <>
                              <strong className="pulse-rating-primary">{r.rating.toFixed(1)}</strong>
                              {r.rd != null && <span className="pulse-mode-detail"> ±{r.rd.toFixed(0)}</span>}
                            </>
                          )}
                        </div>
                        {showRange && lo != null && hi != null && <CalibrationRangeBand lo={lo} hi={hi} />}
                      </td>
                      <td>
                        <InactivityBadge tier={r.inactivity_tier} penalty={r.inactivity_penalty} maxTier={board.max_inactivity_tier} />
                      </td>
                      <td className="pulse-num-col">{r.games}</td>
                      <td className="pulse-num-col">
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
