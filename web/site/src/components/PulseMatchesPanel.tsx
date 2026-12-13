/** Recent TTA Pulse matches stream with mode filter, spoiler-free toggle, manual result reporting and pact reporting. */
import { useCallback, useEffect, useState } from 'react';
import CopyCode from '@ttac/shared/CopyCode';
import Inset from '@ttac/shared/Inset';
import Note from '@ttac/shared/Note';
import Segmented, { type Option } from '@ttac/shared/Segmented';
import { browserStorage } from '@ttac/shared/storage';
import {
  fetchPulseMatches,
  formatMatchResult,
  formatRatingDelta,
  isAssignedCreator,
  isMatchParticipant,
  reportPulseManualResult,
  reportPulsePact,
  seatOutcomeTone,
  type PulseManualSeatResult,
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

interface SeatDraft {
  seat: number;
  player: string;
  team?: number | null;
  result: PulseManualSeatResult['result'];
  score: string;
}

interface Props {
  apiUrl: string;
  seasonSlug?: string;
  myCGELogin?: string | null;
  sharedMatches?: readonly PulseMatch[];
  onMatchUpdated?: () => Promise<void> | void;
}

export default function PulseMatchesPanel({ apiUrl, seasonSlug, myCGELogin, sharedMatches, onMatchUpdated }: Props) {
  const [mode, setMode] = useState<ModeFilter>('all');
  const [spoilerFree, setSpoilerFree] = useState(() => browserStorage()?.getItem(SPOILER_KEY) === '1');
  const [load, setLoad] = useState<LoadState>(() => (sharedMatches !== undefined ? { kind: 'ready' } : { kind: 'loading' }));
  const [matches, setMatches] = useState<PulseMatch[]>(() => (sharedMatches !== undefined ? [...sharedMatches] : []));

  const [reportingId, setReportingId] = useState<number | null>(null);
  const [accused, setAccused] = useState('');
  const [note, setNote] = useState('');
  const [reportBusy, setReportBusy] = useState(false);
  const [reportNotice, setReportNotice] = useState<string | null>(null);

  const [resultMatchId, setResultMatchId] = useState<number | null>(null);
  const [resultCode, setResultCode] = useState('');
  const [seatDrafts, setSeatDrafts] = useState<SeatDraft[]>([]);
  const [resultBusy, setResultBusy] = useState(false);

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
    setResultMatchId(null);
    setReportingId(m.match_id);
    setAccused('');
    setNote('');
    setReportNotice(null);
  };

  const openManualResult = (m: PulseMatch) => {
    setReportingId(null);
    setResultMatchId(m.match_id);
    setResultCode(m.game_code ?? '');
    setSeatDrafts(
      m.players.map((p) => ({
        seat: p.seat,
        player: p.player,
        team: p.team,
        result: 'finished',
        score: '',
      })),
    );
    setReportNotice(null);
  };

  const submitReport = async (matchId: number) => {
    setReportBusy(true);
    setReportNotice(null);
    try {
      await reportPulsePact(apiUrl, matchId, accused, note);
      setReportingId(null);
      setReportNotice('Pact report submitted for moderator review.');
    } catch (err) {
      setReportNotice(err instanceof Error ? err.message : 'Could not submit pact report.');
    } finally {
      setReportBusy(false);
    }
  };

  const submitManualResult = async (matchId: number) => {
    const parsed: PulseManualSeatResult[] = [];
    for (const d of seatDrafts) {
      if (d.result === 'timed_out') {
        parsed.push({ seat: d.seat, result: 'timed_out', score: null });
        continue;
      }
      const num = Number.parseInt(d.score.trim(), 10);
      if (!Number.isFinite(num)) {
        setReportNotice(`Enter a numeric culture score for ${d.player} (negative if resigned).`);
        return;
      }
      parsed.push({ seat: d.seat, result: d.result, score: num });
    }

    setResultBusy(true);
    setReportNotice(null);
    try {
      await reportPulseManualResult(apiUrl, matchId, resultCode, parsed);
      setResultMatchId(null);
      setReportNotice('Match result recorded! Standings will reflect it right away.');
      await loadMatches();
      await onMatchUpdated?.();
    } catch (err) {
      setReportNotice(err instanceof Error ? err.message : 'Could not record match result.');
    } finally {
      setResultBusy(false);
    }
  };

  return (
    <Panel
      id="pulse-matches"
      icon="🎮"
      title="Recent Matches"
      subtitle="Live and completed TTA Pulse games. Toggle spoiler-free mode to hide scores while browsing replay codes."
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

      {reportNotice && (
        <p role="status" className="pulse-mode-detail">
          {reportNotice}
        </p>
      )}

      {load.kind !== 'ready' && <Waiting load={load} what="recent Pulse matches" form="inline" />}

      {load.kind === 'ready' && matches.length === 0 && (
        <p className="pulse-mode-detail">No Pulse matches recorded for this filter yet.</p>
      )}

      {load.kind === 'ready' && matches.length > 0 && (
        <div className="pulse-match-list">
          {matches.map((m) => {
            const canParticipate = isMatchParticipant(m, myCGELogin);
            const isCreator = isAssignedCreator(m, myCGELogin);
            const canSubmitManual = canParticipate && m.manual && (m.state === 'running' || m.state === 'prepared');
            const others = m.players.filter(
              (p) => !myCGELogin || p.cge_login.toLowerCase() !== myCGELogin.toLowerCase(),
            );
            return (
              <Inset key={m.match_id}>
                <div className="pulse-match-row">
                  <div className="pulse-match-head">
                    <span className="pill">{m.mode}</span>
                    {m.manual && <span className="tag">Manual</span>}
                    <strong>{formatMatchResult(m, spoilerFree)}</strong>
                    <CopyCode code={m.game_code ?? null} what="game code" />
                    <span className="pulse-mode-detail">
                      {new Date(m.created_at).toLocaleString([], {
                        month: 'short',
                        day: 'numeric',
                        hour: '2-digit',
                        minute: '2-digit',
                      })}
                    </span>
                  </div>

                  {m.manual && m.state === 'running' && m.creator && (
                    isCreator ? (
                      <Note title="You are assigned to create this game">
                        Create a <strong>Superblitz · Random Mix · Digital</strong> game named{' '}
                        <code>{m.game_name}</code> in the Through the Ages app and invite the players below.
                      </Note>
                    ) : (
                      <span className="pulse-mode-detail">
                        Assigned game creator: <strong><PlayerLink name={m.creator} /></strong>
                      </span>
                    )
                  )}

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
                          {m.manual && m.creator && m.creator.toLowerCase() === p.player.toLowerCase() && ' (creator)'}
                          {!spoilerFree && m.state === 'finished' && p.score != null && ` (${p.score})`}
                          {!spoilerFree && p.result === 'timed_out' && ' [timeout]'}
                          {deltaText !== null && <span className={`pulse-delta ${deltaClass}`}>{deltaText}</span>}
                          {isProvDelta && (
                            <span
                              className="pulse-prov-tag"
                              title="Provisional delta: at least one participant is still in calibration in this mode."
                            >
                              provisional
                            </span>
                          )}
                        </span>
                      );
                    })}
                  </div>

                  {canParticipate && (canSubmitManual || m.mode === '2v2') && reportingId !== m.match_id && resultMatchId !== m.match_id && (
                    <div className="pulse-match-actions">
                      {canSubmitManual && (
                        <button
                          type="button"
                          className="btn-antique btn-compact"
                          onClick={() => openManualResult(m)}
                        >
                          Report result
                        </button>
                      )}
                      {m.mode === '2v2' && (
                        <button
                          type="button"
                          className="btn-text btn-compact"
                          onClick={() => openReport(m)}
                        >
                          Report accepted pact
                        </button>
                      )}
                    </div>
                  )}

                  {resultMatchId === m.match_id && (
                    <div className="pulse-report-form">
                      <label htmlFor={`pulse-code-${m.match_id}`}>TTA game / replay code (optional)</label>
                      <input
                        id={`pulse-code-${m.match_id}`}
                        type="text"
                        className="input-antique"
                        maxLength={16}
                        placeholder="e.g. KALOBE"
                        value={resultCode}
                        onChange={(e) => setResultCode(e.target.value)}
                      />
                      {seatDrafts.map((d, idx) => (
                        <div key={d.seat} className="pulse-seat-result-row">
                          <strong>
                            {m.mode === '2v2' && d.team != null ? `T${d.team} · ` : `#${d.seat} `}
                            {d.player}
                          </strong>
                          <select
                            aria-label={`Result for ${d.player}`}
                            className="input-antique"
                            value={d.result}
                            onChange={(e) =>
                              setSeatDrafts((cur) =>
                                cur.map((x, i) =>
                                  i === idx ? { ...x, result: e.target.value as PulseManualSeatResult['result'] } : x,
                                ),
                              )
                            }
                          >
                            <option value="finished">Finished</option>
                            <option value="resigned">Resigned</option>
                            <option value="timed_out">Timed out</option>
                          </select>
                          {d.result !== 'timed_out' && (
                            <input
                              type="number"
                              aria-label={`Culture score for ${d.player}`}
                              className="input-antique pulse-score-input"
                              placeholder="Score"
                              value={d.score}
                              onChange={(e) =>
                                setSeatDrafts((cur) =>
                                  cur.map((x, i) => (i === idx ? { ...x, score: e.target.value } : x)),
                                )
                              }
                            />
                          )}
                        </div>
                      ))}
                      <div className="pulse-actions">
                        <button
                          type="button"
                          className="btn-antique btn-compact"
                          disabled={resultBusy}
                          onClick={() => void submitManualResult(m.match_id)}
                        >
                          Save result
                        </button>
                        <button
                          type="button"
                          className="btn-quiet btn-compact"
                          disabled={resultBusy}
                          onClick={() => setResultMatchId(null)}
                        >
                          Cancel
                        </button>
                      </div>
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
