/** Account page section for saving default TTA Pulse game mode preferences, fixed 2v2 partner and ready-check sound. */
import { useEffect, useState } from 'react';
import OutcomeNotice from '@ttac/shared/OutcomeNotice';
import {
  clearMyPulsePreferences,
  fetchMyPulsePreferences,
  fetchMyPulseQueue,
  fetchMyPulseTeams,
  fetchPulsePushKey,
  hasActivePulsePushSubscription,
  normalizePartners,
  proposePulseTeamName,
  pulseJoinBlockReason,
  respondPulseTeamName,
  saveMyPulsePreferences,
  saveMyPulseQueue,
  sendMyPulseTestDiscord,
  subscribePulsePush,
  supportsWebPush,
  unsubscribePulsePush,
  type MyPulseTeam,
  type PulsePreferenceMode,
} from '../lib/pulse';
import {
  isBrowserNotifEnabled,
  isReadySoundEnabled,
  requestBrowserNotifPermission,
  sendReadyCheckBrowserNotification,
  setBrowserNotifEnabled,
  setReadySoundEnabled,
  supportsBrowserNotifications,
} from '../lib/pulse-sound';
import PulseModePicker from './PulseModePicker';
import PulseSoundOption from './PulseSoundOption';

interface Props {
  apiUrl: string;
  back?: string | null;
}

export default function AccountPulsePreferences({ apiUrl, back = null }: Props) {
  const [loaded, setLoaded] = useState(false);
  const [hasSaved, setHasSaved] = useState(false);
  const [modes, setModes] = useState<PulsePreferenceMode[]>(['1v1']);
  const [fallbackModes, setFallbackModes] = useState<PulsePreferenceMode[]>([]);
  const [partners, setPartners] = useState<string[]>([]);
  const [teams, setTeams] = useState<MyPulseTeam[]>([]);
  const [renameDrafts, setRenameDrafts] = useState<Record<string, string>>({});
  const [teamBusy, setTeamBusy] = useState<string | null>(null);
  const [autoRequeue, setAutoRequeue] = useState(false);
  const [notifyDiscord, setNotifyDiscord] = useState(false);
  const [pushKey, setPushKey] = useState('');
  const [pushSubscribed, setPushSubscribed] = useState(false);
  const [pushBusy, setPushBusy] = useState(false);
  const [busy, setBusy] = useState(false);
  const [outcome, setOutcome] = useState<{ kind: 'done' | 'refused'; text: string } | null>(null);
  const [readySound, setReadySound] = useState(() => isReadySoundEnabled());
  const [browserNotif, setBrowserNotif] = useState(() => isBrowserNotifEnabled());
  const [browserNotifCooldown, setBrowserNotifCooldown] = useState(0);
  const [discordTestCooldown, setDiscordTestCooldown] = useState(0);
  const [discordTestBusy, setDiscordTestBusy] = useState(false);
  const canNotify = supportsBrowserNotifications();
  const canWebPush = supportsWebPush();

  useEffect(() => {
    if (browserNotifCooldown <= 0 && discordTestCooldown <= 0) return;
    const id = window.setInterval(() => {
      setBrowserNotifCooldown((s) => (s > 0 ? s - 1 : 0));
      setDiscordTestCooldown((s) => (s > 0 ? s - 1 : 0));
    }, 1000);
    return () => window.clearInterval(id);
  }, [browserNotifCooldown > 0, discordTestCooldown > 0]);

  useEffect(() => {
    let active = true;
    Promise.all([
      fetchMyPulsePreferences(apiUrl),
      fetchPulsePushKey(apiUrl).catch(() => ({ enabled: false, public_key: '' })),
      hasActivePulsePushSubscription(),
      fetchMyPulseTeams(apiUrl).catch(() => [] as MyPulseTeam[]),
    ])
      .then(([prefs, pk, subbed, myTeams]) => {
        if (!active) return;
        if (prefs !== null && (prefs.modes.length > 0 || prefs.fallback_modes.length > 0)) {
          setModes(prefs.modes);
          setFallbackModes(prefs.fallback_modes);
          setPartners(normalizePartners(prefs.partners?.length ? prefs.partners : prefs.partner));
          setAutoRequeue(Boolean(prefs.auto_requeue));
          setNotifyDiscord(Boolean(prefs.notify_discord));
          setHasSaved(true);
        }
        if (pk.enabled && pk.public_key) setPushKey(pk.public_key);
        setPushSubscribed(subbed);
        setTeams(myTeams);
        setLoaded(true);
      })
      .catch(() => {
        if (active) setLoaded(true);
      });
    return () => {
      active = false;
    };
  }, [apiUrl]);

  useEffect(() => {
    if (loaded && window.location.hash === '#pulse-options') {
      document.getElementById('pulse-options')?.scrollIntoView({ behavior: 'smooth' });
    }
  }, [loaded]);

  const blockReason = pulseJoinBlockReason(modes, fallbackModes, partners);

  const handleSave = async () => {
    if (blockReason !== null) return;
    setBusy(true);
    setOutcome(null);
    try {
      setReadySoundEnabled(readySound);
      setBrowserNotifEnabled(browserNotif);
      const saved = await saveMyPulsePreferences(apiUrl, modes, fallbackModes, partners, autoRequeue, notifyDiscord);
      const savedPartners = normalizePartners(saved.partners?.length ? saved.partners : saved.partner);
      setModes(saved.modes);
      setFallbackModes(saved.fallback_modes);
      setPartners(savedPartners);
      setAutoRequeue(Boolean(saved.auto_requeue));
      setNotifyDiscord(Boolean(saved.notify_discord));
      setHasSaved(true);

      // If already queued for the upcoming slot, apply the updated options to the live queue entry too.
      const current = await fetchMyPulseQueue(apiUrl).catch(() => null);
      if (current?.kind === 'ok' && current.queue.queued) {
        await saveMyPulseQueue(apiUrl, saved.modes, saved.fallback_modes, savedPartners, Boolean(saved.auto_requeue));
        setOutcome({ kind: 'done', text: 'TTA Pulse options saved and applied to your active queue.' });
      } else {
        setOutcome({ kind: 'done', text: 'TTA Pulse options saved.' });
      }
    } catch (err) {
      setOutcome({ kind: 'refused', text: err instanceof Error ? err.message : 'Could not save Pulse options.' });
    } finally {
      setBusy(false);
    }
  };

  const handleClear = async () => {
    setBusy(true);
    setOutcome(null);
    try {
      await clearMyPulsePreferences(apiUrl);
      setModes(['1v1']);
      setFallbackModes([]);
      setPartners([]);
      setAutoRequeue(false);
      setNotifyDiscord(false);
      setHasSaved(false);
      setOutcome({ kind: 'done', text: 'Saved TTA Pulse options cleared.' });
    } catch (err) {
      setOutcome({ kind: 'refused', text: err instanceof Error ? err.message : 'Could not clear Pulse options.' });
    } finally {
      setBusy(false);
    }
  };

  if (!loaded) return null;

  return (
    <section id="pulse-options" aria-labelledby="account-pulse-heading">
      <h2 id="account-pulse-heading">TTA Pulse queue options</h2>
      <p className="account-muted">
        Mark modes as <strong>Preferred</strong> (treated equally) or <strong>Fallback</strong> (backup if Preferred
        cannot match). Hover any mode or option for details. Click <strong>Save &amp; Apply</strong> to use them on{' '}
        <a href="/pulse/">TTA Pulse</a>.
      </p>

      <PulseModePicker
        apiUrl={apiUrl}
        modes={modes}
        fallbackModes={fallbackModes}
        partners={partners}
        disabled={busy}
        onChange={({ preferred, fallback }) => {
          setModes(preferred);
          setFallbackModes(fallback);
        }}
        onPartnersChange={setPartners}
      />

      <div className="pulse-sound-option">
        <label
          className="pulse-sound-toggle"
          title="If you confirmed ready for a slot (or were the only player in the queue) and no match formed, automatically roll your queue entry into the next slot. Whenever 2+ players are queued, missing a ready-check still drops you from the queue."
        >
          <input
            type="checkbox"
            checked={autoRequeue}
            disabled={busy}
            onChange={(e) => setAutoRequeue(e.target.checked)}
          />
          <span>Stay in queue if no opponent was found</span>
        </label>
      </div>

      <div className="pulse-sound-option">
        <label
          className="pulse-sound-toggle"
          title="Receive a Discord DM from the TTA Community bot when a ready-check opens with 2+ players queued (requires Discord linked in Ways in above — triggers native mobile push on iOS & Android)."
        >
          <input
            type="checkbox"
            checked={notifyDiscord}
            disabled={busy}
            onChange={(e) => setNotifyDiscord(e.target.checked)}
          />
          <span>Discord DM ready-check ping</span>
        </label>
        {notifyDiscord && (
          <button
            type="button"
            className="btn-quiet"
            disabled={busy || discordTestBusy || discordTestCooldown > 0}
            title={
              discordTestCooldown > 0
                ? 'On a 30-second cooldown between test DMs to avoid Discord spam and rate-limit flags.'
                : 'Send a test DM from the TTA Community bot to your linked Discord account (30s cooldown to prevent spam flags).'
            }
            onClick={() => {
              setDiscordTestBusy(true);
              setOutcome(null);
              void sendMyPulseTestDiscord(apiUrl)
                .then(() => {
                  setDiscordTestCooldown(30);
                  setOutcome({ kind: 'done', text: 'Test Discord DM sent! Check your Discord messages.' });
                })
                .catch((err) => {
                  setOutcome({ kind: 'refused', text: err instanceof Error ? err.message : 'Could not send test Discord DM.' });
                })
                .finally(() => setDiscordTestBusy(false));
            }}
          >
            {discordTestBusy
              ? 'Sending…'
              : discordTestCooldown > 0
                ? `Test Discord DM (${discordTestCooldown}s)`
                : 'Test Discord DM'}
          </button>
        )}
      </div>

      {canWebPush && pushKey !== '' && (
        <div className="pulse-sound-option">
          <label
            className="pulse-sound-toggle"
            title="Receive native mobile/desktop push notifications for ready-checks even when the browser is closed. On iPhone/iPad, tap Share → Add to Home Screen first."
          >
            <input
              type="checkbox"
              checked={pushSubscribed}
              disabled={busy || pushBusy}
              onChange={(e) => {
                const next = e.target.checked;
                setPushBusy(true);
                setOutcome(null);
                const task = next
                  ? requestBrowserNotifPermission().then((granted) => {
                      if (!granted) throw new Error('Notification permission was denied in this browser.');
                      return subscribePulsePush(apiUrl, pushKey);
                    })
                  : unsubscribePulsePush(apiUrl);
                void task
                  .then(() => {
                    setPushSubscribed(next);
                    setOutcome({
                      kind: 'done',
                      text: next
                        ? 'Mobile/desktop push notifications enabled on this device.'
                        : 'Mobile/desktop push notifications disabled on this device.',
                    });
                  })
                  .catch((err) => {
                    setOutcome({
                      kind: 'refused',
                      text: err instanceof Error ? err.message : 'Could not update push subscription.',
                    });
                  })
                  .finally(() => setPushBusy(false));
              }}
            />
            <span>Mobile / desktop push notification (even when closed)</span>
          </label>
        </div>
      )}

      <PulseSoundOption enabled={readySound} onChange={setReadySound} />

      {canNotify && (
        <div className="pulse-sound-option">
          <label
            className="pulse-sound-toggle"
            title="Show a desktop/mobile browser notification when the ready-check window opens while the Pulse tab is open."
          >
            <input
              type="checkbox"
              checked={browserNotif}
              disabled={busy}
              onChange={(e) => {
                const next = e.target.checked;
                if (!next) {
                  setBrowserNotif(false);
                  return;
                }
                void requestBrowserNotifPermission().then((granted) => {
                  setBrowserNotif(granted);
                  if (!granted) {
                    setOutcome({ kind: 'refused', text: 'Browser notifications were blocked. Allow them in your browser site settings.' });
                  }
                });
              }}
            />
            <span>Browser ready-check notification</span>
          </label>
          {browserNotif && (
            <button
              type="button"
              className="btn-quiet"
              disabled={browserNotifCooldown > 0}
              title={
                browserNotifCooldown > 0
                  ? 'On a 15-second cooldown between test notifications so your browser/OS does not flag them as spam.'
                  : 'Send a test browser notification (15s cooldown to prevent mobile/browser spam warnings).'
              }
              onClick={() => {
                setBrowserNotifCooldown(15);
                void sendReadyCheckBrowserNotification('').then((ok) => {
                  setOutcome(
                    ok
                      ? {
                          kind: 'done',
                          text: "Test notification sent! If you didn't see a popup on desktop, check that notifications are enabled for your browser in Windows/OS Settings (and Do Not Disturb is off).",
                        }
                      : {
                          kind: 'refused',
                          text: 'Could not display a notification. Make sure notifications are allowed for this site in your browser settings.',
                        },
                  );
                });
              }}
            >
              {browserNotifCooldown > 0 ? `Test notification (${browserNotifCooldown}s)` : 'Test notification'}
            </button>
          )}
        </div>
      )}

      <div className="pulse-actions">
        <button
          type="button"
          className="btn-antique"
          disabled={busy || blockReason !== null}
          title={blockReason ?? undefined}
          onClick={() => void handleSave()}
        >
          {busy ? 'Saving…' : 'Save & Apply'}
        </button>
        {hasSaved && (
          <button
            type="button"
            className="btn-quiet"
            disabled={busy}
            onClick={() => void handleClear()}
          >
            Reset defaults
          </button>
        )}
        {back === '/pulse/' && (
          <a className="btn-quiet" href="/pulse/">
            Back to TTA Pulse
          </a>
        )}
      </div>

      {blockReason !== null && <p className="pulse-mode-detail">{blockReason}</p>}

      <div role="status">
        {outcome !== null && <OutcomeNotice kind={outcome.kind} text={outcome.text} onClose={() => setOutcome(null)} />}
      </div>

      {teams.length > 0 && (
        <div className="pulse-teams-section">
          <h3>My 2v2 Teams</h3>
          <p className="account-muted">
            Fixed 2v2 pairs are automatically assigned a persistent TTA-themed team name. Either teammate can propose a
            custom name — it goes live once your partner accepts.
          </p>
          <ul className="pulse-teams-list">
            {teams.map((t) => {
              const draft = renameDrafts[t.partner] ?? '';
              const isBusy = teamBusy === t.partner;
              return (
                <li key={t.partner} className="pulse-team-card">
                  <div className="pulse-team-header">
                    <strong>{t.team_name}</strong>
                    <span className="pulse-mode-detail">with {t.partner}</span>
                  </div>
                  {t.proposed_name ? (
                    <div className="pulse-team-proposal">
                      <span className="pulse-mode-detail">
                        {t.proposed_by_me
                          ? `Waiting for ${t.partner} to accept: "${t.proposed_name}"`
                          : `${t.partner} proposed renaming to "${t.proposed_name}"`}
                      </span>
                      <div className="pulse-team-actions">
                        {!t.proposed_by_me && (
                          <button
                            type="button"
                            className="btn-antique btn-compact"
                            disabled={isBusy}
                            onClick={() => {
                              setTeamBusy(t.partner);
                              setOutcome(null);
                              void respondPulseTeamName(apiUrl, t.partner, true)
                                .then((next) => {
                                  setTeams(next);
                                  setOutcome({ kind: 'done', text: `Team renamed to "${t.proposed_name}".` });
                                })
                                .catch((err) =>
                                  setOutcome({
                                    kind: 'refused',
                                    text: err instanceof Error ? err.message : 'Could not accept rename.',
                                  }),
                                )
                                .finally(() => setTeamBusy(null));
                            }}
                          >
                            Accept
                          </button>
                        )}
                        <button
                          type="button"
                          className="btn-quiet btn-compact"
                          disabled={isBusy}
                          onClick={() => {
                            setTeamBusy(t.partner);
                            setOutcome(null);
                            void respondPulseTeamName(apiUrl, t.partner, false)
                              .then((next) => {
                                setTeams(next);
                                setOutcome({
                                  kind: 'done',
                                  text: t.proposed_by_me ? 'Rename proposal cancelled.' : 'Rename proposal declined.',
                                });
                              })
                              .catch((err) =>
                                setOutcome({
                                  kind: 'refused',
                                  text: err instanceof Error ? err.message : 'Could not update proposal.',
                                }),
                              )
                              .finally(() => setTeamBusy(null));
                          }}
                        >
                          {t.proposed_by_me ? 'Cancel' : 'Decline'}
                        </button>
                      </div>
                    </div>
                  ) : t.rename_locked ? (
                    <span className="pulse-mode-detail">Custom renaming is locked by moderators for this team.</span>
                  ) : (
                    <div className="pulse-team-rename">
                      <input
                        type="text"
                        className="input-antique"
                        maxLength={32}
                        placeholder="Propose new team name (3–32 chars)"
                        value={draft}
                        onChange={(e) => setRenameDrafts((prev) => ({ ...prev, [t.partner]: e.target.value }))}
                      />
                      <button
                        type="button"
                        className="btn-quiet btn-compact"
                        disabled={isBusy || draft.trim().length < 3}
                        title="Propose a custom name — your partner must accept before it takes effect."
                        onClick={() => {
                          setTeamBusy(t.partner);
                          setOutcome(null);
                          void proposePulseTeamName(apiUrl, t.partner, draft.trim())
                            .then((next) => {
                              setTeams(next);
                              setRenameDrafts((prev) => ({ ...prev, [t.partner]: '' }));
                              setOutcome({
                                kind: 'done',
                                text: `Proposed "${draft.trim()}" — waiting for ${t.partner} to accept.`,
                              });
                            })
                            .catch((err) =>
                              setOutcome({
                                kind: 'refused',
                                text: err instanceof Error ? err.message : 'Could not propose team name.',
                              }),
                            )
                            .finally(() => setTeamBusy(null));
                        }}
                      >
                        Propose rename
                      </button>
                    </div>
                  )}
                </li>
              );
            })}
          </ul>
        </div>
      )}
    </section>
  );
}
