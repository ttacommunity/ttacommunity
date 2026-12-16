/** Recent TTA Pulse matches stream with mode filter, spoiler-free toggle and pact reporting. */
import { formatTime, viewerZone } from '@ttac/shared/time';
import { statusClass } from '@ttac/shared/status';
import OutcomeNotice from '@ttac/shared/OutcomeNotice';
import type { OutcomeKind } from '@ttac/shared/outcome';
import Message from './Message';
import { useCallback, useEffect, useState } from 'react';
import CopyCode from '@ttac/shared/CopyCode';
import Inset from '@ttac/shared/Inset';
import Segmented, { type Option } from '@ttac/shared/Segmented';
import { browserStorage } from '@ttac/shared/storage';
import {
  fetchPulseMatches,
  formatMatchResult,
  formatRatingDelta,
  formatSeatScore,
  isMatchParticipant,
  reportPulsePact,
  seatOutcomeTone,
  type PulseMatch,
  type PulseMatchMode,
} from '../lib/pulse';
import type { LoadState } from '../lib/waiting';
import Panel from './Panel';
import PlayerLink from './PlayerLink';
import Waiting from './Waiting';

type ModeFilter = PulseMatchMode | 'all';

const MODE_OPTIONS: Option<ModeFilter>[] = [
  { value: 'all', label: 'All' },
  { value: '1v1', label: '1v1' },
  { value: '3p', label: '3p' },
  { value: '4p', label: '4p' },
  { value: '2v2', label: '2v2' },
];

const SPOILER_KEY = 'ttac.pulse.spoilerFree';

interface Props {
  apiUrl: string;
  seasonSlug?: string;
  myCGELogin?: string | null;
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

export default function PulseMatchesPanel({ apiUrl, seasonSlug, myCGELogin, sharedMatches }: Props) {
  const zone = viewerZone();
  const [mode, setMode] = useState<ModeFilter>('all');
  const [spoilerFree, setSpoilerFree] = useState(() => browserStorage()?.getItem(SPOILER_KEY) === '1');
  const [load, setLoad] = useState<LoadState>(() => (sharedMatches !== undefined ? { kind: 'ready' } : { kind: 'loading' }));
  const [matches, setMatches] = useState<PulseMatch[]>(() => (sharedMatches !== undefined ? [...sharedMatches] : []));

  const [reportingId, setReportingId] = useState<number | null>(null);
  const [accused, setAccused] = useState('');
  const [note, setNote] = useState('');
  const [reportBusy, setReportBusy] = useState(false);
  const [reportNotice, setReportNotice] = useState<{ kind: OutcomeKind; text: string } | null>(null);

  const loadMatches = useCallback(async () => {
    try {
      const list = await fetchPulseMatches(apiUrl, seasonSlug, mode);
      setMatches(list);
      setLoad({ kind: 'ready' });
    } catch (err) {
      setLoad({ kind: 'error', message: err instanceof Error ? err.message : 'unknown error' });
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

  const openReport = (m: PulseMatch) => {
    setReportingId(m.match_id);
    setAccused('');
    setNote('');
    setReportNotice(null);
  };

  const submitReport = async (matchId: number) => {
    setReportBusy(true);
    setReportNotice(null);
    try {
      await reportPulsePact(apiUrl, matchId, accused, note);
      setReportingId(null);
      setReportNotice({ kind: 'done', text: 'Pact report submitted for moderator review.' });
    } catch (err) {
      setReportNotice({ kind: 'refused', text: err instanceof Error ? err.message : 'Could not submit pact report.' });
    } finally {
      setReportBusy(false);
    }
  };

  return (
    <Panel
      id="pulse-matches"
      icon="🎮"
      title="Recent Matches"
      subtitle={`Live and completed TTA Pulse games, times in ${zone}. Toggle spoiler-free mode to hide scores while browsing replay codes.`}
      aside={
        <button
          type="button"
          className="btn-quiet btn-compact"
          aria-pressed={spoilerFree}
          onClick={toggleSpoiler}
        >
          {spoilerFree ? 'Spoiler-free: On' : 'Spoiler-free: Off'}
        </button>
      }
    >
      <div className="pulse-matches-bar">
        <Segmented label="Filter matches by mode" look="filter" options={MODE_OPTIONS} value={mode} onChange={setMode} />
      </div>

      <div role="status">
        {reportNotice !== null && (
          <OutcomeNotice kind={reportNotice.kind} text={reportNotice.text} onClose={() => setReportNotice(null)} />
        )}
      </div>

      {load.kind !== 'ready' && <Waiting load={load} what="recent Pulse matches" form="inline" />}

      {load.kind === 'ready' && matches.length === 0 && (
        <Message form="inline">No Pulse matches recorded for this filter yet.</Message>
      )}

      {load.kind === 'ready' && matches.length > 0 && (
        <div className="pulse-match-list">
          {matches.map((m) => {
            const canParticipate = isMatchParticipant(m, myCGELogin);
            const others = m.players.filter(
              (p) => !myCGELogin || p.player.toLowerCase() !== myCGELogin.toLowerCase(),
            );
            return (
              <Inset key={m.match_id}>
                <div className="pulse-match-row">
                  <div className="pulse-match-head">
                    <span className="pill">{m.mode}</span>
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
                          {m.mode === '2v2' && p.team != null ? `T${p.team} · ` : `#${p.seat} `}
                          <PlayerLink name={p.player} />
                          {!spoilerFree && m.state === 'finished' && formatSeatScore(p)}
                          {deltaText !== null && <span className={`pulse-delta ${deltaClass}`}>{deltaText}</span>}
                          {isProvDelta && (
                            <span className={`${statusClass('calibration')} pulse-prov-tag`}>provisional</span>
                          )}
                        </span>
                      );
                    })}
                  </div>

                  {canParticipate && m.mode === '2v2' && reportingId !== m.match_id && (
                    <div className="pulse-match-actions">
                      <button type="button" className="btn-text btn-compact" onClick={() => openReport(m)}>
                        Report accepted pact
                      </button>
                    </div>
                  )}

                  {reportingId === m.match_id && (
                    <div className="pulse-report-form">
                      <label htmlFor={`pulse-accused-${m.match_id}`}>Player who accepted a pact (optional)</label>
                      <select
                        id={`pulse-accused-${m.match_id}`}
                        className="input-antique"
                        value={accused}
                        onChange={(e) => setAccused(e.target.value)}
                      >
                        <option value="">Select participant…</option>
                        {others.map((o) => (
                          <option key={o.seat} value={o.player}>
                            {o.player}
                          </option>
                        ))}
                      </select>
                      <label htmlFor={`pulse-note-${m.match_id}`}>
                        Turn / details (replay code {m.game_code ?? 'n/a'} is attached automatically)
                      </label>
                      <input
                        id={`pulse-note-${m.match_id}`}
                        type="text"
                        className="input-antique"
                        maxLength={1000}
                        placeholder="e.g. Accepted military pact in Age II, turn 14"
                        value={note}
                        onChange={(e) => setNote(e.target.value)}
                      />
                      <div className="pulse-actions">
                        <button
                          type="button"
                          className="btn-antique btn-compact"
                          disabled={reportBusy}
                          onClick={() => void submitReport(m.match_id)}
                        >
                          Submit report
                        </button>
                        <button
                          type="button"
                          className="btn-quiet btn-compact"
                          disabled={reportBusy}
                          onClick={() => setReportingId(null)}
                        >
                          Cancel
                        </button>
                      </div>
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
