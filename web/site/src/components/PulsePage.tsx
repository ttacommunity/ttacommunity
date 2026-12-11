/** The TTA Pulse half-hour superblitz lobby: countdown, pool counts, preference-ordered queue and ready-check. */
import { useCallback, useEffect, useMemo, useState } from 'react';
import PageHeader from '@ttac/shared/PageHeader';
import Note from '@ttac/shared/Note';
import Inset from '@ttac/shared/Inset';
import MoveButtons from '@ttac/shared/MoveButtons';
import {
  PULSE_MODES,
  canJoinPulse,
  confirmPulseReady,
  fetchMyPulseQueue,
  fetchPulseState,
  formatCountdown,
  leaveMyPulseQueue,
  modeLabel,
  moveMode,
  saveMyPulseQueue,
  slotCountdown,
  toggleMode,
  type MyPulseResult,
  type PulsePreferenceMode,
  type PulseState,
} from '../lib/pulse';
import type { LoadState } from '../lib/waiting';
import Panel from './Panel';
import Panels from './Panels';
import PlayerSearch from './PlayerSearch';
import PulseLeaderboardPanel from './PulseLeaderboardPanel';
import PulseMatchesPanel from './PulseMatchesPanel';
import usePlayerSearch from './usePlayerSearch';
import Waiting from './Waiting';
import './PulsePage.css';

interface Props {
  apiUrl: string;
}

export default function PulsePage({ apiUrl }: Props) {
  const [load, setLoad] = useState<LoadState>({ kind: 'loading' });
  const [state, setState] = useState<PulseState | null>(null);
  const [myPulse, setMyPulse] = useState<MyPulseResult | null>(null);
  const [clockOffsetMs, setClockOffsetMs] = useState(0);
  const [nowMs, setNowMs] = useState(() => Date.now());

  const [modes, setModes] = useState<PulsePreferenceMode[]>(['1v1']);
  const [partner, setPartner] = useState('');
  const [partnerFocus, setPartnerFocus] = useState(false);
  const [busy, setBusy] = useState(false);
  const [feedback, setFeedback] = useState<string | null>(null);

  const knownPlayers = usePlayerSearch(apiUrl, partnerFocus || partner.length > 0);

  const refresh = useCallback(async () => {
    try {
      const [pub, mine] = await Promise.all([fetchPulseState(apiUrl), fetchMyPulseQueue(apiUrl)]);
      setState(pub);
      setClockOffsetMs(Date.parse(pub.server_time) - Date.now());
      setMyPulse(mine);
      if (mine.kind === 'ok' && mine.queue.queued) {
        setModes(mine.queue.modes);
        setPartner(mine.queue.partner ?? '');
      }
      setLoad({ kind: 'ready' });
    } catch (err) {
      setLoad({ kind: 'error', message: err instanceof Error ? err.message : 'unknown error' });
    }
  }, [apiUrl]);

  useEffect(() => {
    void refresh();
    const poll = window.setInterval(() => void refresh(), 15_000);
    const tick = window.setInterval(() => setNowMs(Date.now()), 1_000);
    return () => {
      window.clearInterval(poll);
      window.clearInterval(tick);
    };
  }, [refresh]);

  const countdown = useMemo(() => {
    if (state?.slot === undefined) return null;
    return slotCountdown(state.slot, nowMs + clockOffsetMs);
  }, [state, nowMs, clockOffsetMs]);

  const handleSave = async () => {
    if (!canJoinPulse(modes, partner)) return;
    setBusy(true);
    setFeedback(null);
    try {
      const saved = await saveMyPulseQueue(apiUrl, modes, partner);
      setMyPulse({ kind: 'ok', queue: saved });
      setFeedback('Queue preferences saved for the next slot.');
      void refresh();
    } catch (err) {
      setFeedback(err instanceof Error ? err.message : 'Could not save queue preferences.');
    } finally {
      setBusy(false);
    }
  };

  const handleLeave = async () => {
    setBusy(true);
    setFeedback(null);
    try {
      await leaveMyPulseQueue(apiUrl);
      setFeedback('Left the upcoming slot.');
      await refresh();
    } catch (err) {
      setFeedback(err instanceof Error ? err.message : 'Could not leave the queue.');
    } finally {
      setBusy(false);
    }
  };

  const handleReady = async () => {
    setBusy(true);
    setFeedback(null);
    try {
      const saved = await confirmPulseReady(apiUrl);
      setMyPulse({ kind: 'ok', queue: saved });
      setFeedback('Ready confirmed! Stay tuned for your game to launch in the TTA app.');
      void refresh();
    } catch (err) {
      setFeedback(err instanceof Error ? err.message : 'Could not confirm ready.');
    } finally {
      setBusy(false);
    }
  };

  const slotTime = state?.slot ? new Date(state.slot.starts_at).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }) : '';
  const isQueued = myPulse?.kind === 'ok' && myPulse.queue.queued;
  const isReady = isQueued && myPulse.queue.ready_at != null;

  return (
    <>
      <PageHeader
        icon="⚡"
        title="TTA Pulse"
        subtitle="Half-hour Superblitz matchmaking — pick your preferred modes, ready up, and launch straight into Through the Ages."
        tag={state?.season ? state.season.name : undefined}
      />

      <Panels>
        {load.kind !== 'ready' && <Waiting load={load} what="the TTA Pulse lobby" />}

        {load.kind === 'ready' && state !== null && !state.active && (
          <Panel id="pulse-offseason" title="No active Pulse season" size="reading">
            <Note title="Off-season">
              TTA Pulse is currently between seasons. Check back when the next 3-month season opens.
            </Note>
          </Panel>
        )}

        {load.kind === 'ready' && state !== null && state.active && state.slot !== undefined && state.season !== undefined && (
          <>
            <Panel
              id="pulse-next-slot"
              icon="⏱"
              title={`Next launch: ${slotTime}`}
              subtitle={`${state.season.speed} · ${state.season.card_set} · ${state.season.rules} · Pacts forbidden`}
              aside={
                countdown && (
                  <span className="pill">
                    {countdown.label} {formatCountdown(countdown.remainingMs)}
                  </span>
                )
              }
            >
              <div className="pulse-grid">
                <Inset>
                  <strong>{state.slot.queued_total}</strong> queued
                </Inset>
                <Inset>
                  <strong>{state.slot.ready_total}</strong> ready
                </Inset>
                <Inset>
                  <strong>{state.slot.mode_counts['1v1']}</strong> 1v1
                </Inset>
                <Inset>
                  <strong>{state.slot.mode_counts['3p']}</strong> 3p
                </Inset>
                <Inset>
                  <strong>{state.slot.mode_counts['4p']}</strong> 4p
                </Inset>
                <Inset>
                  <strong>{state.slot.mode_counts['2v2_fixed']}</strong> 2v2 fixed
                </Inset>
                <Inset>
                  <strong>{state.slot.mode_counts['2v2_random']}</strong> 2v2 random
                </Inset>
              </div>
            </Panel>

            {countdown?.phase === 'ready_check' && isQueued && (
              <Panel id="pulse-ready" icon="✅" title="Ready-Check Open" size="reading">
                <div className="pulse-ready-bar">
                  <span>
                    {isReady
                      ? 'You are locked in for this slot. Your game will start automatically in the TTA app.'
                      : 'Confirm you are at your keyboard before the window closes.'}
                  </span>
                  {!isReady && (
                    <button type="button" className="btn-antique" disabled={busy} onClick={handleReady}>
                      I&apos;m Ready
                    </button>
                  )}
                </div>
              </Panel>
            )}

            <Panel
              id="pulse-queue"
              icon="🎯"
              title={isQueued ? 'Your Queue Preferences' : 'Join the Next Slot'}
              subtitle="Select every mode you are willing to play and order them from highest to lowest preference."
              size="reading"
            >
              {myPulse?.kind === 'signed-out' && (
                <Note title="Sign in to play">
                  <a href="/account/?back=/pulse/">Sign in</a> and link your TTA username to join TTA Pulse.
                </Note>
              )}

              {myPulse?.kind === 'not-linked' && (
                <Note title="Link your TTA account" tone="warning">
                  {myPulse.message}. Visit your <a href="/account/?back=/pulse/">account page</a> to finish linking.
                </Note>
              )}

              {myPulse?.kind === 'ok' && (
                <>
                  <Note title="Fair play rule">
                    Pacts are strictly forbidden in TTA Pulse. 2v2 uses sum of both teammates&apos; culture (ties draw; a
                    timeout forfeits the team).
                  </Note>

                  <div className="pulse-mode-list">
                    {PULSE_MODES.map((m) => {
                      const checked = modes.includes(m.id);
                      return (
                        <Inset key={m.id}>
                          <div className="pulse-mode-row">
                            <div className="pulse-mode-label">
                              <input
                                id={`pulse-mode-${m.id}`}
                                type="checkbox"
                                checked={checked}
                                disabled={busy || countdown?.phase === 'launching'}
                                onChange={() => setModes((cur) => toggleMode(cur, m.id))}
                              />
                              <span className="pulse-mode-text">
                                <label htmlFor={`pulse-mode-${m.id}`}>
                                  <strong>{m.label}</strong>
                                </label>
                                <span className="pulse-mode-detail">{m.detail}</span>
                              </span>
                            </div>
                          </div>
                        </Inset>
                      );
                    })}
                  </div>

                  {modes.length > 0 && (
                    <>
                      <h3>Preference order</h3>
                      <ol className="pulse-priority-list">
                        {modes.map((m, idx) => (
                          <li key={m}>
                            <Inset>
                              <div className="pulse-priority-row">
                                <span className="pulse-priority-left">
                                  <span className="pill">#{idx + 1}</span>
                                  <strong>{modeLabel(m)}</strong>
                                </span>
                                <MoveButtons
                                  index={idx}
                                  count={modes.length}
                                  what={modeLabel(m)}
                                  onMove={(step) => setModes((cur) => moveMode(cur, idx, step))}
                                />
                              </div>
                            </Inset>
                          </li>
                        ))}
                      </ol>
                    </>
                  )}

                  {modes.includes('2v2_fixed') && (
                    <div className="pulse-partner-field">
                      <label htmlFor="pulse-partner">Fixed 2v2 partner (must also select you)</label>
                      <PlayerSearch
                        id="pulse-partner"
                        players={knownPlayers}
                        value={partner}
                        onChange={setPartner}
                        onFocus={() => setPartnerFocus(true)}
                      />
                      {isQueued && myPulse.queue.partner && (
                        <span className="pulse-mode-detail">
                          {myPulse.queue.partner_mutual
                            ? `Mutual partner confirmed with ${myPulse.queue.partner}.`
                            : `Waiting for ${myPulse.queue.partner} to select you in 2v2 (Fixed Partner).`}
                        </span>
                      )}
                    </div>
                  )}

                  <div className="pulse-actions">
                    <button
                      type="button"
                      className="btn-antique"
                      disabled={busy || !canJoinPulse(modes, partner) || countdown?.phase === 'launching'}
                      onClick={handleSave}
                    >
                      {isQueued ? 'Update Preferences' : 'Join Next Slot'}
                    </button>
                    {isQueued && (
                      <button
                        type="button"
                        className="btn-quiet"
                        disabled={busy || countdown?.phase === 'launching'}
                        onClick={handleLeave}
                      >
                        Leave Queue
                      </button>
                    )}
                  </div>

                  {feedback && (
                    <p role="status" className="pulse-mode-detail">
                      {feedback}
                    </p>
                  )}
                </>
              )}
            </Panel>
          </>
        )}

        <PulseLeaderboardPanel apiUrl={apiUrl} initialSeasonSlug={state?.season?.slug} />

        <PulseMatchesPanel
          apiUrl={apiUrl}
          seasonSlug={state?.season?.slug}
          myCGELogin={myPulse?.kind === 'ok' ? myPulse.queue.cge_login : null}
        />
      </Panels>
    </>
  );
}
