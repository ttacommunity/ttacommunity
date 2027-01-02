/** Live TTA Pulse overview (standings including 2v2 fixed pairs, plus day-grouped matches) for a player profile. */
import { useCallback, useEffect, useState } from 'react';
import { tr } from '@ttac/shared/i18n';
import Inset from '@ttac/shared/Inset';
import Segmented, { type Option } from '@ttac/shared/Segmented';
import { statusClass } from '@ttac/shared/status';
import { viewerZone } from '@ttac/shared/time';
import Tip from '@ttac/shared/Tip';
import {
  PULSE_MATCHES_PER_PAGE,
  calibrationBadge,
  calibrationTooltip,
  decayTooltip,
  shieldTooltip,
  fetchPulseMatchesPage,
  standingRecord,
  type PulseLeaderboard,
  type PulseLeaderboardMode,
  type PulseMatch,
  type PulseMatchMode,
  type PulseSeasonInfo,
} from '../lib/pulse';
import { pulseModeRecord } from '../lib/pulse-profile';
import type { LoadState } from '../lib/waiting';
import Message from './Message';
import Pager from './Pager';
import Panel from './Panel';
import PlayerLink from './PlayerLink';
import { PulseMatchListView } from './PulseMatchesPanel';
import { SpoilerButton } from './Spoilers';
import { useSpoilers } from './useSpoilers';
import Waiting from './Waiting';

type ModeFilter = PulseMatchMode | 'all';

const MODE_OPTIONS: Option<ModeFilter>[] = [
  { value: 'all', label: 'All' },
  { value: '1v1', label: '1v1' },
  { value: '3p', label: '3p' },
  { value: '4p', label: '4p' },
  { value: '2v2', label: '2v2' },
];

const STANDING_MODES: readonly { mode: PulseLeaderboardMode; label: string }[] = [
  { mode: 'overall', label: 'Overall' },
  { mode: '1v1', label: '1v1' },
  { mode: '3p', label: '3p' },
  { mode: '4p', label: '4p' },
  { mode: '2v2', label: '2v2' },
];

interface Props {
  apiUrl: string;
  playerName: string;
  season: string;
  seasons: readonly PulseSeasonInfo[];
  boards: Partial<Record<PulseLeaderboardMode, PulseLeaderboard | null>>;
  allMatches: readonly PulseMatch[];
}

function RecordText({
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
      {rec.draws > 0 && (
        <>
          <span className="visually-hidden"> ({rec.draws}D)</span>
          <sub className="pulse-record-draws" aria-hidden="true">{rec.draws}</sub>
        </>
      )}
    </>
  );
}

/** PlayerPulsePanel shows a player's Pulse standings (all-time or for a chosen season) and match history. */
export default function PlayerPulsePanel({ apiUrl, playerName, season, seasons, boards, allMatches }: Props) {
  const zone = viewerZone();
  const [mode, setMode] = useState<ModeFilter>('all');
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);
  const [pages, setPages] = useState(1);
  const [matches, setMatches] = useState<PulseMatch[]>([]);
  const [matchesLoad, setMatchesLoad] = useState<LoadState>({ kind: 'loading' });
  const spoilerFree = !useSpoilers();
  const isAllSeasons = season === 'all';
  const seasonName = !isAllSeasons ? seasons.find((s) => s.slug === season)?.name : undefined;

  useEffect(() => {
    setPage(1);
  }, [season, playerName]);

  const loadMatches = useCallback(async () => {
    setMatchesLoad({ kind: 'loading' });
    try {
      const res = await fetchPulseMatchesPage(apiUrl, {
        season: isAllSeasons ? undefined : season || undefined,
        mode,
        players: [playerName],
        matchAll: false,
        page,
        limit: PULSE_MATCHES_PER_PAGE,
      });
      setMatches(res.matches);
      setTotal(res.total);
      setPages(res.pages);
      setMatchesLoad({ kind: 'ready' });
    } catch (err) {
      setMatchesLoad({ kind: 'error', message: err instanceof Error ? err.message : 'unknown error' });
    }
  }, [apiUrl, isAllSeasons, season, mode, playerName, page]);

  useEffect(() => {
    void loadMatches();
  }, [loadMatches]);

  const lower = playerName.toLowerCase();
  const standingFor = (m: PulseLeaderboardMode) =>
    boards[m]?.entries.find((e) => e.player.toLowerCase() === lower) ?? null;
  const pairStandings = (boards['2v2']?.pairs ?? []).filter(
    (p) => p.player_a.toLowerCase() === lower || p.player_b.toLowerCase() === lower,
  );

  const pageLink = (target: number) => ({
    href: '#player-pulse',
    onClick: (e: React.MouseEvent<HTMLAnchorElement>) => {
      e.preventDefault();
      setPage(target);
    },
  });

  return (
    <Panel
      id="player-pulse"
      icon="⚡"
      title={isAllSeasons ? tr('TTA Pulse') : tr('TTA Pulse Season')}
      subtitle={
        isAllSeasons
          ? tr('All-time Pulse standings and games for {name}, times in {zone}.', { name: playerName, zone })
          : seasonName
            ? tr('{season} standings and games for {name}, times in {zone}.', { season: seasonName, name: playerName, zone })
            : tr('Live seasonal standings and games for {name}, times in {zone}.', { name: playerName, zone })
      }
      aside={<SpoilerButton />}
    >
      <div className="cards-grid">
        {STANDING_MODES.map(({ mode: m, label }) => {
          const board = boards[m];
          const row = standingFor(m);
          const allRec = isAllSeasons ? pulseModeRecord(allMatches, playerName, m) : null;
          const displayGames = allRec ? allRec.games : (row?.games ?? 0);
          const displayRecord = allRec ?? row;
          const maxPerOpp = board?.calibration_max_per_opponent ?? (m === '3p' || m === '4p' ? 0 : 2);
          return (
            <Inset key={m}>
              <div className="pulse-profile-card">
                <div className="pulse-match-head">
                  <strong>{label}</strong>
                  {row !== null && (
                    <span className="badge badge-rank">
                      {row.provisional || row.rank <= 0 ? 'Unranked' : `#${row.rank}`}
                    </span>
                  )}
                </div>
                {row === null && displayGames === 0 ? (
                  <span className="pulse-mode-detail">No games yet</span>
                ) : (
                  <>
                    {row !== null && (
                      <div className="rating-number">
                        {decayTooltip(row.inactivity_tier, row.inactivity_penalty) ? (
                          <Tip note={decayTooltip(row.inactivity_tier, row.inactivity_penalty)}>
                            <>
                              {row.conservative_rating.toFixed(0)}
                              <span className="pulse-decay-mark" aria-hidden="true">*</span>
                            </>
                          </Tip>
                        ) : (
                          row.conservative_rating.toFixed(0)
                        )}{' '}
                        <span className="pulse-mode-detail">
                          ({row.rating.toFixed(0)} ± {(row.rd ?? 0).toFixed(0)})
                        </span>
                      </div>
                    )}
                    <div className="pulse-mode-detail">
                      {displayGames} {displayGames === 1 ? 'game' : 'games'}
                      {displayRecord && (
                        <>
                          {' '}· <RecordText mode={m} row={displayRecord} />
                        </>
                      )}
                      {row?.provisional && (
                        <>
                          {' '}
                          <Tip note={calibrationTooltip(row.calibration_games, row.calibration_target, row.calibration_opponents, maxPerOpp)}>
                            <span className={`${statusClass('calibration')} pulse-prov-tag`}>
                              {calibrationBadge(row.calibration_games, row.calibration_target, maxPerOpp)}
                            </span>
                          </Tip>
                        </>
                      )}
                    </div>
                    {row !== null && !row.provisional && row.upset_shield != null && (
                      <div className="pulse-mode-detail">
                        <Tip note={shieldTooltip(row.upset_shield, board?.max_upset_shield ?? 10)}>
                          <span>🛡 Upset Shield {row.upset_shield}/{board?.max_upset_shield ?? 10}</span>
                        </Tip>
                      </div>
                    )}
                  </>
                )}
              </div>
            </Inset>
          );
        })}
      </div>

      {pairStandings.length > 0 && (
        <div className="pulse-profile-pairs">
          <h4>2v2 Fixed Pairs</h4>
          <div className="cards-grid">
            {pairStandings.map((pair) => {
              const partner = pair.player_a.toLowerCase() === lower ? pair.player_b : pair.player_a;
              return (
                <Inset key={`${pair.player_a}-${pair.player_b}`}>
                  <div className="pulse-profile-card">
                    <div className="pulse-match-head">
                      <strong>{pair.team_name ?? `${pair.player_a} & ${pair.player_b}`}</strong>
                      <span className="badge badge-rank">
                        {pair.provisional || pair.rank <= 0 ? 'Unranked' : `#${pair.rank}`}
                      </span>
                    </div>
                    <div className="pulse-mode-detail">
                      Partner: <PlayerLink name={partner} ranking="pulse" />
                    </div>
                    <div className="rating-number">
                      {decayTooltip(pair.inactivity_tier, pair.inactivity_penalty) ? (
                        <Tip note={decayTooltip(pair.inactivity_tier, pair.inactivity_penalty)}>
                          <>
                            {pair.conservative_rating.toFixed(0)}
                            <span className="pulse-decay-mark" aria-hidden="true">*</span>
                          </>
                        </Tip>
                      ) : (
                        pair.conservative_rating.toFixed(0)
                      )}
                    </div>
                    <div className="pulse-mode-detail">
                      {pair.games} {pair.games === 1 ? 'game' : 'games'} · <RecordText mode="2v2" row={pair} />
                    </div>
                    {!pair.provisional && (
                      <div className="pulse-mode-detail">
                        <Tip note={shieldTooltip(pair.upset_shield, boards['2v2']?.max_upset_shield ?? 10)}>
                          <span>🛡 Upset Shield {pair.upset_shield}/{boards['2v2']?.max_upset_shield ?? 10}</span>
                        </Tip>
                      </div>
                    )}
                  </div>
                </Inset>
              );
            })}
          </div>
        </div>
      )}

      <div className="pulse-matches-bar">
        <Segmented
          label="Filter Pulse matches by mode"
          look="filter"
          options={MODE_OPTIONS}
          value={mode}
          onChange={(next) => {
            setMode(next);
            setPage(1);
          }}
        />
      </div>

      {matchesLoad.kind !== 'ready' && <Waiting load={matchesLoad} what="the recent Pulse matches" form="inline" />}

      {matchesLoad.kind === 'ready' && matches.length === 0 && (
        <Message form="inline">
          {mode === '2v2'
            ? isAllSeasons
              ? tr('No 2v2 Pulse games played yet.')
              : tr('No 2v2 Pulse games played in this season yet.')
            : tr('No Pulse matches recorded for this filter yet.')}
        </Message>
      )}

      {matchesLoad.kind === 'ready' && matches.length > 0 && (
        <>
          <PulseMatchListView
            apiUrl={apiUrl}
            matches={matches}
            zone={zone}
            spoilerFree={spoilerFree}
            mine={null}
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
