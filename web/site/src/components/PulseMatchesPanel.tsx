/** Recent TTA Pulse matches stream with mode filter, spoiler-free toggle and pact reporting. */
import { tr } from '@ttac/shared/i18n';
import Place from './Place';
import { SpoilerButton } from './Spoilers';
import { formatTime, viewerZone } from '@ttac/shared/time';
import { statusClass } from '@ttac/shared/status';
import Message from './Message';
import PulsePactReport from './PulsePactReport';
import { useCallback, useEffect, useState } from 'react';
import CopyCode from '@ttac/shared/CopyCode';
import Inset from '@ttac/shared/Inset';
import Segmented, { type Option } from '@ttac/shared/Segmented';
import { browserStorage } from '@ttac/shared/storage';
import {
  gameAge,
  fetchPulseMatches,
  formatMatchResult,
  formatRatingDelta,
  formatSeatScore,
  mySeatIn,
  seatOutcomeTone,
  seatPlace,
  type PulseMatch,
  type PulseMatchMode,
  type MyPulseQueue,
} from '../lib/pulse';
import type { LoadState } from '../lib/waiting';
import Panel from './Panel';
import PlayerLink from './PlayerLink';
import Waiting from './Waiting';

type ModeFilter = PulseMatchMode | 'all';

const MODE_OPTIONS: Option<ModeFilter>[] = [
  { value: 'all', label: tr('All') },
  { value: '1v1', label: '1v1' },
  { value: '3p', label: '3p' },
  { value: '4p', label: '4p' },
  { value: '2v2', label: '2v2' },
];

const SPOILER_KEY = 'ttac.pulse.spoilerFree';

interface Props {
  apiUrl: string;
  seasonSlug?: string;
  /** The signed-in member's own Pulse data, for their seats; null when signed out. */
  mine: MyPulseQueue | null;
  sharedMatches?: readonly PulseMatch[];
}

/** matchTime writes when a match finished (or was made) on zone's clocks, or nothing for a time it cannot read. */
function matchTime(instant: string, zone: string): string {
  try {
    return formatTime(instant, zone);
  } catch {
    return '';
  }
}

export default function PulseMatchesPanel({ apiUrl, seasonSlug, mine, sharedMatches }: Props) {
  const zone = viewerZone();
  const [mode, setMode] = useState<ModeFilter>('all');
  const [spoilerFree, setSpoilerFree] = useState(() => browserStorage()?.getItem(SPOILER_KEY) === '1');
  const [load, setLoad] = useState<LoadState>(() => (sharedMatches !== undefined ? { kind: 'ready' } : { kind: 'loading' }));
  const [matches, setMatches] = useState<PulseMatch[]>(() => (sharedMatches !== undefined ? [...sharedMatches] : []));


  const loadMatches = useCallback(async () => {
    try {
      const list = await fetchPulseMatches(apiUrl, seasonSlug, mode);
      setMatches(list);
      setLoad({ kind: 'ready' });
    } catch (err) {
      setLoad({ kind: 'error', message: err instanceof Error ? err.message : tr('Unknown error') });
    }
  }, [apiUrl, seasonSlug, mode]);

  useEffect(() => {
    if (sharedMatches !== undefined && mode === 'all') {
      setMatches([...sharedMatches]);
      setLoad({ kind: 'ready' });
      return;
    }
    void loadMatches();
  }, [loadMatches, sharedMatches, mode]);

  const toggleSpoiler = () => {
    setSpoilerFree((cur) => {
      const next = !cur;
      browserStorage()?.setItem(SPOILER_KEY, next ? '1' : '0');
      return next;
    });
  };



  return (
    <Panel
      id="pulse-matches"
      icon="🎮"
      title={tr('Recent Matches')}
      subtitle={tr('Live and completed TTA Pulse games, times in {zone}. Hide the spoilers to browse replay codes without seeing results.', { zone })}
      aside={
        <SpoilerButton shown={!spoilerFree} what="match scores" onToggle={toggleSpoiler} />
      }
    >
      <div className="pulse-matches-bar">
        <Segmented label={tr('Filter matches by mode')} look="filter" options={MODE_OPTIONS} value={mode} onChange={setMode} />
      </div>


      {load.kind !== 'ready' && <Waiting load={load} what="the recent Pulse matches" form="inline" />}

      {load.kind === 'ready' && matches.length === 0 && (
        <Message form="inline">{tr('No Pulse matches recorded for this filter yet.')}</Message>
      )}

      {load.kind === 'ready' && matches.length > 0 && (
        <div className="pulse-match-list">
          {matches.map((m) => {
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
                      const deltaText = !spoilerFree && m.state === 'finished' ? formatRatingDelta(p.rating_delta) : null;
                      const isProvDelta = deltaText !== null && Boolean(p.delta_provisional);
                      const deltaClass =
                        p.rating_delta != null && p.rating_delta > 0
                          ? isProvDelta
                            ? 'pulse-delta-pos-provisional'
                            : 'pulse-delta-pos'
                          : p.rating_delta != null && p.rating_delta < 0
                            ? isProvDelta
                              ? 'pulse-delta-neg-provisional'
                              : 'pulse-delta-neg'
                            : 'pulse-mode-detail';
                      return (
                        <span key={p.seat} className={`pulse-seat-chip pulse-seat-${tone}${isProvDelta ? ' pulse-seat-provisional' : ''}`}>
                          {m.mode === '2v2' && p.team != null ? (
                            `T${p.team} · `
                          ) : seatPlace(m, p, spoilerFree) !== null ? (
                            <Place n={seatPlace(m, p, spoilerFree) ?? 0} />
                          ) : (
                            `#${p.seat} `
                          )}
                          <PlayerLink name={p.player} />
                          {!spoilerFree && m.state === 'finished' && formatSeatScore(p)}
                          {deltaText !== null && <span className={`pulse-delta ${deltaClass}`}>{deltaText}</span>}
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
        </div>
      )}
    </Panel>
  );
}
