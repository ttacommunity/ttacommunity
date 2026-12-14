/** Account page section for saving default TTA Pulse game mode preferences, fixed 2v2 partner and ready-check sound. */
import { useEffect, useState } from 'react';
import OutcomeNotice from '@ttac/shared/OutcomeNotice';
import {
  clearMyPulsePreferences,
  fetchMyPulsePreferences,
  fetchMyPulseQueue,
  fetchPulsePushKey,
  hasActivePulsePushSubscription,
  pulseJoinBlockReason,
  saveMyPulsePreferences,
  saveMyPulseQueue,
  subscribePulsePush,
  supportsWebPush,
  unsubscribePulsePush,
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
  const [partner, setPartner] = useState('');
  const [autoRequeue, setAutoRequeue] = useState(false);
  const [notifyDiscord, setNotifyDiscord] = useState(false);
  const [pushKey, setPushKey] = useState('');
  const [pushSubscribed, setPushSubscribed] = useState(false);
  const [pushBusy, setPushBusy] = useState(false);
  const [busy, setBusy] = useState(false);
  const [outcome, setOutcome] = useState<{ kind: 'done' | 'refused'; text: string } | null>(null);
  const [readySound, setReadySound] = useState(() => isReadySoundEnabled());
  const [browserNotif, setBrowserNotif] = useState(() => isBrowserNotifEnabled());
  const canNotify = supportsBrowserNotifications();
  const canWebPush = supportsWebPush();

  useEffect(() => {
    let active = true;
    Promise.all([
      fetchMyPulsePreferences(apiUrl),
      fetchPulsePushKey(apiUrl).catch(() => ({ enabled: false, public_key: '' })),
      hasActivePulsePushSubscription(),
    ])
      .then(([prefs, pk, subbed]) => {
        if (!active) return;
        if (prefs !== null && (prefs.modes.length > 0 || prefs.fallback_modes.length > 0)) {
          setModes(prefs.modes);
          setFallbackModes(prefs.fallback_modes);
          setPartner(prefs.partner ?? '');
          setAutoRequeue(Boolean(prefs.auto_requeue));
          setNotifyDiscord(Boolean(prefs.notify_discord));
          setHasSaved(true);
        }
        if (pk.enabled && pk.public_key) setPushKey(pk.public_key);
        setPushSubscribed(subbed);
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

  const blockReason = pulseJoinBlockReason(modes, fallbackModes, partner);

  const handleSave = async () => {
    if (blockReason !== null) return;
    setBusy(true);
    setOutcome(null);
    try {
      setReadySoundEnabled(readySound);
      setBrowserNotifEnabled(browserNotif);
      const saved = await saveMyPulsePreferences(apiUrl, modes, fallbackModes, partner, autoRequeue, notifyDiscord);
      setModes(saved.modes);
      setFallbackModes(saved.fallback_modes);
      setPartner(saved.partner ?? '');
      setAutoRequeue(Boolean(saved.auto_requeue));
      setNotifyDiscord(Boolean(saved.notify_discord));
      setHasSaved(true);

      // If already queued for the upcoming slot, apply the updated options to the live queue entry too.
      const current = await fetchMyPulseQueue(apiUrl).catch(() => null);
      if (current?.kind === 'ok' && current.queue.queued) {
        await saveMyPulseQueue(apiUrl, saved.modes, saved.fallback_modes, saved.partner ?? '', Boolean(saved.auto_requeue));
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
      setPartner('');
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
        partner={partner}
        disabled={busy}
        onChange={({ preferred, fallback }) => {
          setModes(preferred);
          setFallbackModes(fallback);
        }}
        onPartnerChange={setPartner}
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
              onClick={() => {
                void sendReadyCheckBrowserNotification('').then((ok) => {
                  setOutcome(
                    ok
                      ? {
                          kind: 'done',
                          text: "Test notification sent! If you didn't see a popup, check that notifications are enabled for your browser in your OS settings (and Do Not Disturb is off).",
                        }
                      : {
                          kind: 'refused',
                          text: 'Could not display a notification. Make sure notifications are allowed for this site in your browser settings.',
                        },
                  );
                });
              }}
            >
              Test notification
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
    </section>
  );
}
