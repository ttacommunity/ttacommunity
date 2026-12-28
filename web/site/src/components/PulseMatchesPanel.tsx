/** Recent TTA Pulse matches stream with mode filter, multi-player filter, day separators, paging and spoiler-free toggle. */
import { tr } from '@ttac/shared/i18n';
import { useEffect, useMemo, useRef, useState } from 'react';
import CopyCode from '@ttac/shared/CopyCode';
import Inset from '@ttac/shared/Inset';
import Segmented, { type Option } from '@ttac/shared/Segmented';
import { statusClass } from '@ttac/shared/status';
import { formatTime, viewerZone } from '@ttac/shared/time';
import Tip, { ColumnNote } from '@ttac/shared/Tip';
import {
  PULSE_MATCHES_PER_PAGE,
  fetchPulseMatchesQuery,
  formatMatchResult,
  formatRatingDelta,
  formatSeatScore,
  gameAge,
  groupMatchesByDay,
  mySeatIn,
  nextLoadOnError,
  pulseMatchesQueryParams,
  resolvePulsePlayerFilter,
  seatOutcomeTone,
  seatPlace,
  splitPulseFilterTrailing,
  type MyPulseQueue,
  type PulseMatch,
  type PulseMatchMode,
} from '../lib/pulse';
import type { LoadState } from '../lib/waiting';
import Message from './Message';
import Pager from './Pager';
import Panel from './Panel';
import Place from './Place';
import PlayerLink from './PlayerLink';
import PlayerSearch, { type SearchPlayer } from './PlayerSearch';
import PulsePactReport from './PulsePactReport';
import { SpoilerButton } from './Spoilers';
import { useSpoilers } from './useSpoilers';
import Waiting from './Waiting';

type ModeFilter = PulseMatchMode | 'all';

const MODE_OPTIONS: Option<ModeFilter>[] = [
  { value: 'all', label: tr('All') },
  { value: '1v1', label: '1v1' },
  { value: '3p', label: '3p' },
  { value: '4p', label: '4p' },
  { value: '2v2', label: '2v2' },
];

const FILTER_HELP =
  'Filter by player name. Separate multiple names with commas (Alice, Bob) to show games with any of them. Use "and" or "+" (Alice and Bob, Alice + Bob) to show games where all of them played together.';

const EMPTY_PLAYERS: readonly SearchPlayer[] = [];

interface Props {
  apiUrl: string;
  seasonSlug?: string;
  /** The signed-in member's own Pulse data, for their seats; null when signed out. */
  mine: MyPulseQueue | null;
  /** The signed-in member's player name for the "My games" toggle; null when signed out or unlinked. */
  myPlayerName?: string | null;
  sharedMatches?: readonly PulseMatch[];
  /** Known Pulse players used for live filter autocomplete and partial-name resolution. */
  players?: readonly SearchPlayer[];
  /** Defers the initial fetch while the parent is still discovering the active season. */
  waitForSeason?: boolean;
}

/** matchTime writes when a match finished (or was made) on zone's clocks, or nothing for a time it cannot read. */
function matchTime(instant: string, zone: string): string {
  try {
    return formatTime(instant, zone);
  } catch {
    return '';
  }
}

/** PulseMatchListView renders Pulse matches grouped by local day with spoiler-free support and Pulse-tab player links. */
export function PulseMatchListView({
  apiUrl,
  matches,
  zone,
  spoilerFree,
  mine,
}: {
  apiUrl: string;
  matches: readonly PulseMatch[];
  zone: string;
  spoilerFree: boolean;
  mine: MyPulseQueue | null;
}) {
  const groups = useMemo(() => groupMatchesByDay(matches, zone), [matches, zone]);

  return (
    <div className="pulse-match-list">
      {groups.map((group) => (
        <section key={group.key} className="pulse-day-group" aria-label={`Matches from ${group.label}`}>
          <h4 className="pulse-day-heading">
            <span>{group.label}</span>
            <span className="pulse-mode-detail">
              {group.matches.length} {group.matches.length === 1 ? 'game' : 'games'}
            </span>
          </h4>
          {group.matches.map((m) => {
            const mySeat = mySeatIn(mine, m.match_id);
            return (
              <Inset key={m.match_id}>
                <div className="pulse-match-row">
                  <div className="pulse-match-head">
                    <span className="pill">{m.mode}</span>
                    {gameAge(m) !== null && <span className="tag">{gameAge(m)}</span>}
                    <strong>{formatMatchResult(m, spoilerFree)}</strong>
                    <CopyCode code={m.game_code ?? null} what="game code" />
                    <span className="pulse-mode-detail">
                      {matchTime(m.finished_at ?? m.created_at, zone)}
                    </span>
                  </div>

                  <div className="pulse-match-players">
                    {m.players.map((p) => {
                      const tone = seatOutcomeTone(m, p, spoilerFree);
                      const rawDeltaText = !spoilerFree && m.state === 'finished' ? formatRatingDelta(p.rating_delta) : null;
                      const consDeltaText = !spoilerFree && m.state === 'finished' ? formatRatingDelta(p.conservative_delta) : null;
                      const isProvDelta = (rawDeltaText !== null || consDeltaText !== null) && Boolean(p.delta_provisional);
                      const deltaClass = (value: number | null | undefined) =>
                        value != null && value > 0
                          ? isProvDelta
                            ? 'pulse-delta-pos-provisional'
                            : 'pulse-delta-pos'
                          : value != null && value < 0
                            ? isProvDelta
                              ? 'pulse-delta-neg-provisional'
                              : 'pulse-delta-neg'
                            : 'pulse-mode-detail';
                      const tipNote =
                        consDeltaText !== null && rawDeltaText !== null
                          ? `Conservative rating (leaderboard score, r − 3·RD): ${consDeltaText} · Raw rating (r): ${rawDeltaText}`
                          : rawDeltaText !== null
                            ? `Raw rating change (r): ${rawDeltaText}`
                            : undefined;
                      return (
                        <span key={p.seat} className={`pulse-seat-chip pulse-seat-${tone}${isProvDelta ? ' pulse-seat-provisional' : ''}`}>
                          {m.mode === '2v2' && p.team != null ? (
                            `T${p.team} · `
                          ) : seatPlace(m, p, spoilerFree) !== null ? (
                            <Place n={seatPlace(m, p, spoilerFree) ?? 0} />
                          ) : (
                            `#${p.seat} `
                          )}
                          <PlayerLink name={p.player} ranking="pulse" outcome={tone === 'neutral' ? undefined : tone} />
                          {!spoilerFree && m.state === 'finished' && formatSeatScore(p)}
                          {consDeltaText !== null && rawDeltaText !== null ? (
                            <Tip note={tipNote}>
                              <span className="pulse-delta-pair">
                                <span className={`pulse-delta-main ${deltaClass(p.conservative_delta)}`}>C {consDeltaText}</span>
                                <span className="pulse-delta-sep" aria-hidden="true">·</span>
                                <span className={`pulse-delta-sub ${deltaClass(p.rating_delta)}`}>r {rawDeltaText}</span>
                              </span>
                            </Tip>
                          ) : (
                            rawDeltaText !== null && <span className={`pulse-delta ${deltaClass(p.rating_delta)}`}>{rawDeltaText}</span>
                          )}
                          {isProvDelta && (
                            <span className={`${statusClass('calibration')} pulse-prov-tag`}>{tr('provisional')}</span>
                          )}
                        </span>
                      );
                    })}
                  </div>

                  {mySeat !== null && m.mode === '2v2' && (
                    <div className="pulse-match-actions">
                      <PulsePactReport apiUrl={apiUrl} match={m} mySeat={mySeat} />
                    </div>
                  )}
                </div>
              </Inset>
            );
          })}
        </section>
      ))}
    </div>
  );
}

export default function PulseMatchesPanel({ apiUrl, seasonSlug, mine, myPlayerName = null, sharedMatches, players = EMPTY_PLAYERS, waitForSeason = false }: Props) {
  const zone = viewerZone();
  const [mode, setMode] = useState<ModeFilter>('all');
  const [playerInput, setPlayerInput] = useState('');
  const [appliedFilter, setAppliedFilter] = useState('');
  const [myGamesOnly, setMyGamesOnly] = useState(false);
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);
  const [pages, setPages] = useState(1);
  const spoilerFree = !useSpoilers();
  const [load, setLoad] = useState<LoadState>({ kind: 'loading' });
  const [matches, setMatches] = useState<PulseMatch[]>([]);
  const lastLoadedQuery = useRef<string | null>(null);

  // Debounce typed player filter so typing doesn't spam the API.
  useEffect(() => {
    if (appliedFilter === playerInput) return;
    const id = window.setTimeout(() => {
      setAppliedFilter(playerInput);
      setPage(1);
    }, 300);
    return () => window.clearTimeout(id);
  }, [playerInput, appliedFilter]);

  const candidatePlayers = useMemo(() => {
    const byLower = new Map<string, SearchPlayer>();
    for (const p of players) {
      if (p.name) byLower.set(p.name.toLowerCase(), p);
    }
    for (const m of matches) {
      for (const p of m.players) {
        const key = p.player.toLowerCase();
        if (key && !byLower.has(key)) byLower.set(key, { name: p.player });
      }
    }
    return Array.from(byLower.values());
  }, [players, matches]);

  const knownNames = useMemo(() => players.map((p) => p.name).filter(Boolean), [players]);

  const effectiveFilter = useMemo(() => {
    if (myGamesOnly && myPlayerName) {
      return { players: [myPlayerName], matchAll: false };
    }
    return resolvePulsePlayerFilter(appliedFilter, knownNames);
  }, [myGamesOnly, myPlayerName, appliedFilter, knownNames]);

  const queryParams = pulseMatchesQueryParams({
    season: seasonSlug,
    mode,
    players: effectiveFilter.players,
    matchAll: effectiveFilter.matchAll,
    page,
    limit: PULSE_MATCHES_PER_PAGE,
  });

  const refreshKey = sharedMatches?.[0]?.match_id ?? 0;

  useEffect(() => {
    if (waitForSeason) return undefined;
    let active = true;
    fetchPulseMatchesQuery(apiUrl, queryParams, page)
      .then((res) => {
        if (!active) return;
        lastLoadedQuery.current = queryParams;
        setMatches(res.matches);
        setTotal(res.total);
        setPages(res.pages);
        setLoad({ kind: 'ready' });
      })
      .catch((err) => {
        if (!active) return;
        const msg = err instanceof Error ? err.message : tr('Unknown error');
        setLoad((cur) => nextLoadOnError(cur, msg, lastLoadedQuery.current === queryParams));
      });
    return () => {
      active = false;
    };
  }, [apiUrl, queryParams, page, refreshKey, waitForSeason]);

  const changeMode = (next: ModeFilter) => {
    setMode(next);
    setPage(1);
  };

  const toggleMyGames = () => {
    if (!myPlayerName) return;
    setMyGamesOnly((cur) => !cur);
    setPage(1);
  };

  const pageLink = (target: number) => ({
    href: '#pulse-matches',
    onClick: (e: React.MouseEvent<HTMLAnchorElement>) => {
      e.preventDefault();
      setPage(target);
    },
  });

  const activeFilterSummary =
    effectiveFilter.players.length > 0
      ? effectiveFilter.players.length === 1
        ? effectiveFilter.players[0]
        : effectiveFilter.matchAll
          ? effectiveFilter.players.join(' + ')
          : effectiveFilter.players.join(', ')
      : null;

  return (
    <Panel
      id="pulse-matches"
      icon="🎮"
      title="Recent Matches"
      subtitle={`Live and completed TTA Pulse games, times in ${zone}. Hide the spoilers to browse replay codes without seeing results.`}
      aside={
        <SpoilerButton />
      }
    >
      <div className="pulse-matches-bar">
        <Segmented label="Filter matches by mode" look="filter" options={MODE_OPTIONS} value={mode} onChange={changeMode} />

        <div className="pulse-matches-filters">
          <div className="pulse-player-filter" title={FILTER_HELP}>
            <PlayerSearch
              players={candidatePlayers}
              value={myGamesOnly ? (myPlayerName ?? '') : playerInput}
              disabled={myGamesOnly}
              splitTrailing={splitPulseFilterTrailing}
              onChange={(next) => setPlayerInput(next)}
              onSearch={(term) => {
                setPlayerInput(term);
                setAppliedFilter(term);
                setPage(1);
              }}
            />
            <ColumnNote note={FILTER_HELP} />
          </div>

          <button
            type="button"
            className={myGamesOnly ? 'btn-antique' : 'btn-quiet'}
            aria-pressed={myGamesOnly}
            disabled={!myPlayerName}
            title={
              myPlayerName
                ? `Show only matches played by ${myPlayerName}`
                : 'Sign in and link your TTA account to filter to your own games'
            }
            onClick={toggleMyGames}
          >
            My games
          </button>
        </div>
      </div>

      {activeFilterSummary !== null && load.kind === 'ready' && (
        <p className="pulse-mode-detail pulse-filter-status">
          Showing {total} {total === 1 ? 'game' : 'games'} for{' '}
          <strong>{activeFilterSummary}</strong>
          {effectiveFilter.players.length > 1 && (effectiveFilter.matchAll ? ' (all together)' : ' (any of them)')}.
        </p>
      )}

      {load.kind !== 'ready' && <Waiting load={load} what="the recent Pulse matches" form="inline" />}

      {load.kind === 'ready' && matches.length === 0 && (
        <Message form="inline">No Pulse matches recorded for this filter yet.</Message>
      )}

      {load.kind === 'ready' && matches.length > 0 && (
        <>
          <PulseMatchListView
            apiUrl={apiUrl}
            matches={matches}
            zone={zone}
            spoilerFree={spoilerFree}
            mine={mine}
          />
          <Pager
            page={page}
            pages={pages}
            total={{ count: total, noun: total === 1 ? 'game' : 'games' }}
            link={pageLink}
            go={setPage}
          />
        </>
      )}
    </Panel>
  );
}
