/** Per-mode seasonal TTA Pulse leaderboard with options menu (Ranked vs All, Conservative vs Raw, provisional opponent range). */
import { useEffect, useState } from 'react';
import Segmented, { type Option } from '@ttac/shared/Segmented';
import {
  defaultStandingsScope,
  fetchPulseLeaderboard,
  fetchPulseSeasons,
  type PulseLeaderboard,
  type PulseMatchMode,
  type PulseSeasonInfo,
  type StandingsScope,
} from '../lib/pulse';
import type { LoadState } from '../lib/waiting';
import Panel from './Panel';
import PlayerLink from './PlayerLink';
import Waiting from './Waiting';

const MODE_OPTIONS: Option<PulseMatchMode>[] = [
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

const SCOPE_OPTIONS: Option<StandingsScope>[] = [
  { value: 'all', label: 'All players' },
  { value: 'ranked', label: 'Ranked (5+)' },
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

function InactivityBadge({ tier, penalty }: { tier: number; penalty: number }) {
  if (tier <= 0) {
    return (
      <span className="pulse-activity-active" title="Active (Tier 0 — no inactivity penalty)">
        Active
      </span>
    );
  }
  const severity = tier >= 3 ? 'pulse-inactivity-high' : 'pulse-inactivity-mild';
  return (
    <span
      className={`pulse-inactivity-badge ${severity}`}
      title={`Inactivity Penalty Tier ${tier} (−${penalty} pts). +1 tier per idle week (max 5), −1 tier per game played. Does not affect true Glicko-2 rating or RD.`}
    >
      Tier {tier} (−{penalty})
    </span>
  );
}

export default function PulseLeaderboardPanel({ apiUrl, initialSeasonSlug, refreshKey = 0 }: Props) {
  const [seasons, setSeasons] = useState<PulseSeasonInfo[]>([]);
  const [season, setSeason] = useState(initialSeasonSlug ?? '');
  const [mode, setMode] = useState<PulseMatchMode>('1v1');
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

  const scope: StandingsScope = scopeOverride ?? defaultStandingsScope(board?.calibrated_count ?? 0);
  const showPairs = mode === '2v2' && teamView === 'pairs';
  const visiblePairs = (board?.pairs ?? []).filter((p) => scope === 'all' || !p.provisional);
  const visibleEntries = (board?.entries ?? []).filter((r) => scope === 'all' || !r.provisional);
  const hasRows = showPairs ? visiblePairs.length > 0 : visibleEntries.length > 0;
  const totalCount = showPairs ? (board?.pairs.length ?? 0) : (board?.entries.length ?? 0);

  return (
    <Panel
      id="pulse-leaderboard"
      icon="🏆"
      title="Seasonal Standings"
      subtitle="Hard-reset 3-month Glicko-2 ratings (r − 3·RD conservative ranking, 5-game calibration)."
      aside={
        <div className="pulse-board-aside">
          {board?.rating_model && <span className="tag">{board.rating_model}</span>}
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
              options={SCOPE_OPTIONS}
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
              title="Show the possible rating band for players who faced still-uncalibrated opponents (< 5 games)."
            >
              <input
                type="checkbox"
                checked={showRange}
                onChange={(e) => setShowRange(e.target.checked)}
              />
              <span>Show provisional opponent range</span>
            </label>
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
        <table className="leaderboard-table">
          <thead>
            <tr>
              <th>#</th>
              <th>{showPairs ? 'Fixed Pair' : 'Player'}</th>
              <th title={display === 'conservative' ? 'Ranking score: r − 3·RD − Inactivity Penalty' : 'Raw Glicko-2 skill estimate (r ± RD)'}>
                {display === 'conservative' ? 'Conservative' : 'Rating'}
              </th>
              <th title="Inactivity Penalty tier (0–5): +1 per idle week, −1 per game played. Affects ranking order only, never true RD.">
                Activity
              </th>
              <th>Games</th>
              <th>W–D–L</th>
            </tr>
          </thead>
          <tbody>
            {showPairs
              ? visiblePairs.map((p) => (
                  <tr key={`${p.player_a}-${p.player_b}`} className={p.provisional ? 'pulse-row-provisional' : undefined}>
                    <td>{p.provisional ? '—' : p.rank}</td>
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
                      title={
                        p.rd != null
                          ? `Raw ${p.rating.toFixed(1)} ± ${p.rd.toFixed(0)}${p.inactivity_penalty > 0 ? ` · Inactivity −${p.inactivity_penalty}` : ''} · Ranking ${p.conservative_rating.toFixed(1)}`
                          : undefined
                      }
                    >
                      {display === 'conservative' ? (
                        <>
                          <strong>{p.conservative_rating.toFixed(1)}</strong>
                          {p.rd != null && <span className="pulse-mode-detail"> ({p.rating.toFixed(0)} ±{p.rd.toFixed(0)})</span>}
                        </>
                      ) : (
                        <>
                          <strong>{p.rating.toFixed(1)}</strong>
                          {p.rd != null && <span className="pulse-mode-detail"> ±{p.rd.toFixed(0)}</span>}
                        </>
                      )}
                    </td>
                    <td>
                      <InactivityBadge tier={p.inactivity_tier} penalty={p.inactivity_penalty} />
                    </td>
                    <td>{p.games}</td>
                    <td>
                      {p.wins}–{p.draws}–{p.losses}
                    </td>
                  </tr>
                ))
              : visibleEntries.map((r) => {
                  const lo = display === 'conservative' ? r.range_low : r.raw_range_low;
                  const hi = display === 'conservative' ? r.range_high : r.raw_range_high;
                  return (
                    <tr key={r.player} className={r.provisional ? 'pulse-row-provisional' : undefined}>
                      <td>{r.provisional ? '—' : r.rank}</td>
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
                        title={
                          r.rd != null
                            ? `Raw ${r.rating.toFixed(1)} ± ${r.rd.toFixed(0)}${r.inactivity_penalty > 0 ? ` · Inactivity −${r.inactivity_penalty}` : ''} · Ranking ${r.conservative_rating.toFixed(1)}`
                            : undefined
                        }
                      >
                        {display === 'conservative' ? (
                          <>
                            <strong>{r.conservative_rating.toFixed(1)}</strong>
                            {r.rd != null && <span className="pulse-mode-detail"> ({r.rating.toFixed(0)} ±{r.rd.toFixed(0)})</span>}
                          </>
                        ) : (
                          <>
                            <strong>{r.rating.toFixed(1)}</strong>
                            {r.rd != null && <span className="pulse-mode-detail"> ±{r.rd.toFixed(0)}</span>}
                          </>
                        )}
                        {showRange && lo != null && hi != null && (
                          <span
                            className="pulse-range-tag"
                            title="Estimated range depending on how still-uncalibrated opponents finish their 5 calibration games."
                          >
                            [{lo.toFixed(0)}–{hi.toFixed(0)}]
                          </span>
                        )}
                      </td>
                      <td>
                        <InactivityBadge tier={r.inactivity_tier} penalty={r.inactivity_penalty} />
                      </td>
                      <td>{r.games}</td>
                      <td>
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
