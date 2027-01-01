/** Per-mode seasonal TTA Pulse leaderboard with options menu (Ranked vs All, Conservative vs Raw, calibration range, Activity tiers). */
import { tr } from '@ttac/shared/i18n';
import { statusClass } from '@ttac/shared/status';
import Message from './Message';
import ScrollTable from './ScrollTable';
import ViewBar from './ViewBar';
import CheckOption from './CheckOption';
import SortHeader, { useSort } from '@ttac/shared/SortHeader';
import Tip, { ColumnNote, useTip } from '@ttac/shared/Tip';
import { useEffect, useMemo, useState } from 'react';
import Segmented, { type Option } from '@ttac/shared/Segmented';
import {
  DEFAULT_PULSE_LEADERBOARD_MODE,
  defaultStandingsScope,
  defaultPulseSeasonSlug,
  fetchPulseLeaderboard,
  fetchPulseSeasons,
  nextLoadOnError,
  type PulseBandDependency,
  type PulseLeaderboard,
  type PulseLeaderboardMode,
  type PulseSeasonInfo,
  type StandingsScope,
  bandPlace,
  calibrationBadge,
  calibrationTooltip,
  decayTooltip,
  formatModeBonus,
  formatWinRate,
  inactivityNote,
  matchesPlayerFilter,
  overallModesTooltip,
  PULSE_PAIR_SORT,
  PULSE_STANDING_SORT,
  ratingBandNote,
  ratingBandTooltip,
  recordColumnHeading,
  shieldNote,
  shieldTooltip,
  standingRecord,
} from '../lib/pulse';
import type { LoadState } from '../lib/waiting';
import Panel from './Panel';
import { Flag } from './PlayerMarks';
import PlayerLink from './PlayerLink';
import PlayerSearch, { type SearchPlayer } from './PlayerSearch';
import Waiting from './Waiting';

const FFA_MODE_OPTIONS: Option<PulseLeaderboardMode>[] = [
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

const OVERALL_MODE_OPTIONS: Option<PulseLeaderboardMode>[] = [
  {
    value: 'overall',
    label: tr('Overall'),
    tooltip: tr('Experimental overall ranking'),
  },
];

type TeamView = 'individual' | 'pairs';

const TEAM_VIEW_OPTIONS: Option<TeamView>[] = [
  { value: 'individual', label: tr('Individual') },
  { value: 'pairs', label: tr('Fixed Pairs') },
];

interface Props {
  apiUrl: string;
  /** Controlled season slug supplied by the parent header picker. */
  seasonSlug?: string;
  /** Seasons list supplied by the parent when controlled. */
  seasons?: readonly PulseSeasonInfo[];
  initialSeasonSlug?: string;
  refreshKey?: number;
  myPlayerName?: string | null;
  onPlayersChange?: (players: SearchPlayer[]) => void;
}

function InactivityBadge({ tier, penalty }: { tier: number; penalty: number }) {
  if (tier <= 0) return <span className="pulse-active-quiet">{tr('Active')}</span>;
  return (
    <span className={statusClass(tier >= 3 ? 'bad' : 'warn')}>{tr('Tier {tier} (−{penalty})', { tier, penalty })}</span>
  );
}

function ShieldCell({ charges, maxShield, provisional }: { charges: number | null | undefined; maxShield: number; provisional: boolean }) {
  if (provisional || charges == null) return <span className="pulse-active-quiet">—</span>;
  if (charges === 0) {
    return (
      <Tip note={shieldTooltip(0, maxShield)}>
        <span className="pulse-active-quiet">0/{maxShield}</span>
      </Tip>
    );
  }
  return (
    <Tip note={shieldTooltip(charges, maxShield)}>
      <span className="pulse-shield-value">🛡 {charges}/{maxShield}</span>
    </Tip>
  );
}

function ConservativeScore({ score, tier, penalty }: { score: number; tier: number; penalty: number }) {
  const tip = decayTooltip(tier, penalty);
  if (tip === undefined) {
    return <strong className="pulse-rating-primary">{score.toFixed(0)}</strong>;
  }
  return (
    <Tip note={tip}>
      <strong className="pulse-rating-primary">
        {score.toFixed(0)}
        <span className="pulse-decay-mark" aria-hidden="true">*</span>
      </strong>
    </Tip>
  );
}

function StandingRecordCell({
  mode,
  row,
}: {
  mode: PulseLeaderboardMode;
  row: { wins: number; draws: number; losses: number; placements?: readonly number[] };
}) {
  const rec = standingRecord(mode, row);
  if (rec.kind === 'placements') return <>{rec.counts.join('–')}</>;
  return (
    <>
      {rec.wins}–{rec.losses}
      {rec.draws > 0 ? (
        <>
          <span className="visually-hidden"> ({rec.draws}D)</span>
          <sub className="pulse-record-draws" aria-hidden="true">{rec.draws}</sub>
        </>
      ) : (
        <sub className="pulse-record-draws" aria-hidden="true" />
      )}
    </>
  );
}

function CalibrationRangeBand({
  lo,
  hi,
  score,
  deps,
  sealedNow,
}: {
  lo: number;
  hi: number;
  score: number;
  deps?: readonly PulseBandDependency[] | null;
  sealedNow?: number | null;
}) {
  const place = bandPlace(score, lo, hi);
  const sealPlace = sealedNow != null ? bandPlace(sealedNow, lo, hi) : null;
  const tip = useTip(ratingBandTooltip(score, lo, hi, deps, sealedNow));
  return (
    <div className={`${statusClass('calibration')} pulse-range-band`} {...tip.props}>
      <span className="pulse-range-bound">{lo.toFixed(0)}</span>
      <svg className="pulse-range-track" viewBox="0 0 36 8" aria-hidden="true">
        <line className="pulse-range-line" x1="4" y1="4" x2="32" y2="4" />
        {sealPlace != null && (
          <line
            className="pulse-range-seal"
            x1={4 + (sealPlace.at * 28) / 100}
            y1="0.75"
            x2={4 + (sealPlace.at * 28) / 100}
            y2="7.25"
          />
        )}
        <circle className="pulse-range-dot" cx={4 + (place.at * 28) / 100} cy="4" r="3" />
      </svg>
      <span className="pulse-range-bound">{hi.toFixed(0)}</span>
      {tip.note}
    </div>
  );
}

export default function PulseLeaderboardPanel({
  apiUrl,
  seasonSlug: controlledSeason,
  seasons: controlledSeasons,
  initialSeasonSlug,
  refreshKey = 0,
  myPlayerName,
  onPlayersChange,
}: Props) {
  const isControlled = controlledSeason !== undefined;
  const [ownSeasons, setOwnSeasons] = useState<PulseSeasonInfo[]>([]);
  const [seasonsAsked, setSeasonsAsked] = useState(false);
  const [ownSeason, setOwnSeason] = useState(initialSeasonSlug ?? '');
  const [mode, setMode] = useState<PulseLeaderboardMode>(DEFAULT_PULSE_LEADERBOARD_MODE);
  const [teamView, setTeamView] = useState<TeamView>('individual');
  const [scopeOverride, setScopeOverride] = useState<StandingsScope | null>(null);
  const [showRaw, setShowRaw] = useState(false);
  const [nameFilter, setNameFilter] = useState('');
  const [load, setLoad] = useState<LoadState>({ kind: 'loading' });
  const [board, setBoard] = useState<PulseLeaderboard | null>(null);

  const seasons = controlledSeasons ?? ownSeasons;
  const season = isControlled ? controlledSeason : ownSeason;
  const seasonKnown = isControlled ? controlledSeason !== '' : ownSeason !== '' || seasonsAsked;

  useEffect(() => {
    if (isControlled) return undefined;
    let active = true;
    fetchPulseSeasons(apiUrl)
      .then((list) => {
        if (!active) return;
        setOwnSeasons(list);
        setOwnSeason((cur) => cur || defaultPulseSeasonSlug(list));
        setSeasonsAsked(true);
      })
      .catch(() => setSeasonsAsked(true));
    return () => {
      active = false;
    };
  }, [apiUrl, isControlled]);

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
  const activeSeason = seasons.find((s) => s.slug === season);
  const showPairs = mode === '2v2' && teamView === 'pairs';
  const showModes = mode === 'overall';
  const recHeading = recordColumnHeading(showPairs ? '2v2' : mode);
  const scopedPairs = useMemo(
    () => (board?.pairs ?? []).filter((p) => scope === 'all' || !p.provisional),
    [board, scope],
  );
  const scopedEntries = useMemo(
    () => (board?.entries ?? []).filter((r) => scope === 'all' || !r.provisional),
    [board, scope],
  );
  const filteredPairs = useMemo(
    () => scopedPairs.filter((p) => matchesPlayerFilter([p.player_a, p.player_b, p.team_name], nameFilter)),
    [scopedPairs, nameFilter],
  );
  const filteredEntries = useMemo(
    () => scopedEntries.filter((r) => matchesPlayerFilter([r.player], nameFilter)),
    [scopedEntries, nameFilter],
  );
  const [visiblePairs, pairSort, onPairSort] = useSort(filteredPairs, PULSE_PAIR_SORT);
  const [visibleEntries, entrySort, onEntrySort] = useSort(filteredEntries, PULSE_STANDING_SORT);
  const activeSort = showPairs ? pairSort : entrySort;
  const searchPlayers = useMemo<SearchPlayer[]>(() => {
    const byLower = new Map<string, SearchPlayer>();
    if (showPairs) {
      for (const p of scopedPairs) {
        if (p.team_name && !byLower.has(p.team_name.toLowerCase())) {
          byLower.set(p.team_name.toLowerCase(), { name: p.team_name });
        }
        if (!byLower.has(p.player_a.toLowerCase())) {
          byLower.set(p.player_a.toLowerCase(), { name: p.player_a, country: p.player_a_country ?? null });
        }
        if (!byLower.has(p.player_b.toLowerCase())) {
          byLower.set(p.player_b.toLowerCase(), { name: p.player_b, country: p.player_b_country ?? null });
        }
      }
    } else {
      for (const r of scopedEntries) {
        if (!byLower.has(r.player.toLowerCase())) {
          byLower.set(r.player.toLowerCase(), { name: r.player, country: r.country ?? null });
        }
      }
    }
    return Array.from(byLower.values());
  }, [showPairs, scopedPairs, scopedEntries]);
  const myLower = myPlayerName?.trim().toLowerCase() ?? '';
  const hasScopedRows = showPairs ? scopedPairs.length > 0 : scopedEntries.length > 0;
  const totalCount = showPairs ? (board?.pairs.length ?? 0) : (board?.entries.length ?? 0);
  const playerColHint =
    maxPerOpp > 0
      ? showPairs
        ? tr('A badge such as 2/{count}* beside a team shows calibration credits toward the {count} needed: at most {cap} games per opposing pair count (at least {minOpp} opposing pairs). Unranked until calibrated.', { count: calTarget, cap: maxPerOpp, minOpp: Math.ceil(calTarget / maxPerOpp) })
        : tr('A badge such as 2/{count}* beside a name shows calibration credits toward the {count} needed: at most {cap} games per opponent count (at least {minOpp} opponents). Unranked until calibrated.', { count: calTarget, cap: maxPerOpp, minOpp: Math.ceil(calTarget / maxPerOpp) })
      : tr('A figure such as 2/{count} beside a name is calibration games played of the {count} needed; unranked until then.', { count: calTarget });
  const consColHint = showModes
    ? tr('Ranking score: strongest format (r − 3·RD) + Mode Adjustment − Inactivity Penalty')
    : tr('Ranking score: r − 3·RD − Inactivity Penalty');
  const showShield = showRaw && mode !== 'overall';
  const colCount = 6 + (showModes ? 1 : 0) + (!showPairs ? 1 : 0) + (showRaw ? 1 : 0) + (showShield ? 1 : 0);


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
          !isControlled && seasons.length > 0 ? (
            <label className="pulse-season-pick">
              <span className="visually-hidden">{tr('Season')}</span>
              <select className="input-antique" value={season} onChange={(e) => setOwnSeason(e.target.value)}>
                {seasons.map((s) => (
                  <option key={s.slug} value={s.slug}>
                    {s.name}
                  </option>
                ))}
              </select>
            </label>
          ) : undefined
        }
      >
        <div className="pulse-mode-tabs">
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
          <span className="pulse-mode-divider" aria-hidden="true" />
          <Segmented label={tr('Overall mode')} options={OVERALL_MODE_OPTIONS} value={mode} onChange={setMode} />
        </div>
      </ViewBar>
      <ViewBar
        actions={
          <PlayerSearch
            players={searchPlayers}
            value={nameFilter}
            onChange={setNameFilter}
            onSearch={setNameFilter}
          />
        }
      >
        <Segmented
          label={tr('Players shown')}
          look="filter"
          options={scopeOptions}
          value={scope}
          onChange={setScopeOverride}
        />
        <CheckOption
          label={mode === 'overall' ? tr('Show raw rating (r ± RD)') : tr('Show raw rating & shield')}
          checked={showRaw}
          onChange={setShowRaw}
        />
      </ViewBar>

      {load.kind !== 'ready' && <Waiting load={load} what="the seasonal leaderboard" form="inline" />}

      {load.kind === 'ready' && !hasScopedRows && (
        <Message form="inline">
          {totalCount > 0 && scope === 'ranked'
            ? maxPerOpp > 0
              ? tr('No players have finished {count} calibration credits in {mode} yet. Choose "All players" to see provisional entries.', { count: calTarget, mode })
              : tr('No players have finished {count} calibration games in {mode} yet. Choose "All players" to see provisional entries.', { count: calTarget, mode })
            : tr('No finished {mode} matches in this season yet.', { mode })}
        </Message>
      )}

      {load.kind === 'ready' && board !== null && hasScopedRows && (
        <ScrollTable label={tr('Seasonal Standings')}>
        <table className="leaderboard-table pulse-standings-table">
          <caption className="visually-hidden">{tr('Seasonal standings, {mode}', { mode })}</caption>
          <thead>
            <tr>
              {showPairs ? (
                <>
                  <SortHeader col="rank" sort={pairSort} onSort={onPairSort} align="start">#</SortHeader>
                  <SortHeader col="player" sort={pairSort} onSort={onPairSort} align="start" hint={playerColHint}>
                    {tr('Fixed Pair')}
                  </SortHeader>
                  <SortHeader col="conservative" sort={pairSort} onSort={onPairSort} align="end" hint={consColHint}>
                    {tr('Conservative')}
                  </SortHeader>
                  {showRaw && (
                    <SortHeader
                      col="raw"
                      sort={pairSort}
                      onSort={onPairSort}
                      align="end"
                      hint={tr('Raw Glicko-2 skill estimate and rating deviation (r ± RD)')}
                    >
                      {tr('Raw (r ± RD)')}
                    </SortHeader>
                  )}
                  {showShield && (
                    <SortHeader
                      col="shield"
                      sort={pairSort}
                      onSort={onPairSort}
                      align="center"
                      hint={shieldNote(board.max_upset_shield)}
                    >
                      {tr('Shield')}
                    </SortHeader>
                  )}
                  <SortHeader
                    col="activity"
                    sort={pairSort}
                    onSort={onPairSort}
                    align="center"
                    hint={inactivityNote(board.max_inactivity_tier)}
                  >
                    {tr('Activity')}
                  </SortHeader>
                  <SortHeader col="games" sort={pairSort} onSort={onPairSort} align="end">
                    {tr('Games')}
                  </SortHeader>
                  <SortHeader col="record" sort={pairSort} onSort={onPairSort} align="end">
                    {recHeading.main}
                    {recHeading.sub && <sub className="pulse-record-draws">{recHeading.sub}</sub>}
                  </SortHeader>
                  <SortHeader col="winRate" sort={pairSort} onSort={onPairSort} align="end">
                    {tr('Win %')}
                  </SortHeader>
                </>
              ) : (
                <>
                  <SortHeader col="rank" sort={entrySort} onSort={onEntrySort} align="start">#</SortHeader>
                  <SortHeader col="player" sort={entrySort} onSort={onEntrySort} align="start" hint={playerColHint}>
                    {tr('Player')}
                  </SortHeader>
                  <SortHeader col="conservative" sort={entrySort} onSort={onEntrySort} align="end" hint={consColHint}>
                    {tr('Conservative')}
                  </SortHeader>
                  {showModes && (
                    <SortHeader
                      col="modeBonus"
                      sort={entrySort}
                      onSort={onEntrySort}
                      align="end"
                      hint={tr('Adjustment from your other played free-for-all formats. Hover a value for the breakdown, or see the Pulse guide for the formula.')}
                    >
                      {tr('Modes')}
                    </SortHeader>
                  )}
                  <th scope="col" className="col-center cell-nowrap">
                    {tr('Rating Band')}
                    <ColumnNote note={ratingBandNote(calTarget, activeSeason)} />
                  </th>
                  {showRaw && (
                    <SortHeader
                      col="raw"
                      sort={entrySort}
                      onSort={onEntrySort}
                      align="end"
                      hint={tr('Raw Glicko-2 skill estimate and rating deviation (r ± RD)')}
                    >
                      {tr('Raw (r ± RD)')}
                    </SortHeader>
                  )}
                  {showShield && (
                    <SortHeader
                      col="shield"
                      sort={entrySort}
                      onSort={onEntrySort}
                      align="center"
                      hint={shieldNote(board.max_upset_shield)}
                    >
                      {tr('Shield')}
                    </SortHeader>
                  )}
                  <SortHeader
                    col="activity"
                    sort={entrySort}
                    onSort={onEntrySort}
                    align="center"
                    hint={inactivityNote(board.max_inactivity_tier)}
                  >
                    {tr('Activity')}
                  </SortHeader>
                  <SortHeader col="games" sort={entrySort} onSort={onEntrySort} align="end">
                    {tr('Games')}
                  </SortHeader>
                  <SortHeader col="record" sort={entrySort} onSort={onEntrySort} align="end">
                    {recHeading.main}
                    {recHeading.sub && <sub className="pulse-record-draws">{recHeading.sub}</sub>}
                  </SortHeader>
                  <SortHeader col="winRate" sort={entrySort} onSort={onEntrySort} align="end">
                    {tr('Win %')}
                  </SortHeader>
                </>
              )}
            </tr>
          </thead>
          <tbody>
            {showPairs
              ? visiblePairs.length === 0 ? (
                  <tr>
                    <td colSpan={colCount} className="empty">{tr('No players match that filter.')}</td>
                  </tr>
                ) : visiblePairs.map((p, idx) => {
                  const firstProv = activeSort === null && p.provisional && idx > 0 && !visiblePairs[idx - 1].provisional;
                  const isMine =
                    myLower !== '' && (p.player_a.toLowerCase() === myLower || p.player_b.toLowerCase() === myLower);
                  return (
                    <tr
                      key={`${p.player_a}-${p.player_b}`}
                      className={`${p.provisional ? 'pulse-row-provisional' : ''}${firstProv ? ' pulse-row-divider' : ''}${isMine ? ' row-chosen' : ''}`}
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
                        <ConservativeScore score={p.conservative_rating} tier={p.inactivity_tier} penalty={p.inactivity_penalty} />
                      </td>
                      {showRaw && (
                        <td className="num cell-nowrap">
                          {p.rating.toFixed(0)}
                          {p.rd != null && <span className="pulse-mode-detail"> ±{p.rd.toFixed(0)}</span>}
                        </td>
                      )}
                      {showShield && (
                        <td className="col-center cell-nowrap">
                          <ShieldCell charges={p.upset_shield} maxShield={board.max_upset_shield} provisional={p.provisional} />
                        </td>
                      )}
                      <td className="col-center cell-nowrap">
                        <InactivityBadge tier={p.inactivity_tier} penalty={p.inactivity_penalty} />
                      </td>
                      <td className="num cell-nowrap">{p.games}</td>
                      <td className="num cell-nowrap">
                        <StandingRecordCell mode="2v2" row={p} />
                      </td>
                      <td className="num cell-nowrap">{formatWinRate(p)}</td>
                    </tr>
                  );
                })
              : visibleEntries.length === 0 ? (
                  <tr>
                    <td colSpan={colCount} className="empty">{tr('No players match that filter.')}</td>
                  </tr>
                ) : visibleEntries.map((r, idx) => {
                  const firstProv = activeSort === null && r.provisional && idx > 0 && !visibleEntries[idx - 1].provisional;
                  const isMine = myLower !== '' && r.player.toLowerCase() === myLower;
                  return (
                    <tr
                      key={r.player}
                      className={`${r.provisional ? 'pulse-row-provisional' : ''}${firstProv ? ' pulse-row-divider' : ''}${isMine ? ' row-chosen' : ''}`}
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
                        <ConservativeScore score={r.conservative_rating} tier={r.inactivity_tier} penalty={r.inactivity_penalty} />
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
                          <CalibrationRangeBand
                            lo={r.range_low}
                            hi={r.range_high}
                            score={r.conservative_rating}
                            deps={r.range_depends_on}
                            sealedNow={r.range_sealed_now}
                          />
                        ) : (
                          <span className="pulse-rank-unranked">—</span>
                        )}
                      </td>
                      {showRaw && (
                        <td className="num cell-nowrap">
                          {r.rating.toFixed(0)}
                          {r.rd != null && <span className="pulse-mode-detail"> ±{r.rd.toFixed(0)}</span>}
                        </td>
                      )}
                      {showShield && (
                        <td className="col-center cell-nowrap">
                          <ShieldCell charges={r.upset_shield} maxShield={board.max_upset_shield} provisional={r.provisional} />
                        </td>
                      )}
                      <td className="col-center cell-nowrap">
                        <InactivityBadge tier={r.inactivity_tier} penalty={r.inactivity_penalty} />
                      </td>
                      <td className="num cell-nowrap">{r.games}</td>
                      <td className="num cell-nowrap">
                        <StandingRecordCell mode={mode} row={r} />
                      </td>
                      <td className="num cell-nowrap">{formatWinRate(r)}</td>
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
