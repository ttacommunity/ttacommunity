/** Account page section for saving default TTA Pulse game mode preferences, fixed 2v2 partner and ready-check sound. */
import { useEffect, useState } from 'react';
import OutcomeNotice from '@ttac/shared/OutcomeNotice';
import {
  clearMyPulsePreferences,
  fetchMyPulsePreferences,
  fetchMyPulseQueue,
  pulseJoinBlockReason,
  saveMyPulsePreferences,
  saveMyPulseQueue,
  type PulsePreferenceMode,
} from '../lib/pulse';
import { isReadySoundEnabled, setReadySoundEnabled } from '../lib/pulse-sound';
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
  const [busy, setBusy] = useState(false);
  const [outcome, setOutcome] = useState<{ kind: 'done' | 'refused'; text: string } | null>(null);
  const [readySound, setReadySound] = useState(() => isReadySoundEnabled());

  useEffect(() => {
    let active = true;
    fetchMyPulsePreferences(apiUrl)
      .then((prefs) => {
        if (!active) return;
        if (prefs !== null && (prefs.modes.length > 0 || prefs.fallback_modes.length > 0)) {
          setModes(prefs.modes);
          setFallbackModes(prefs.fallback_modes);
          setPartner(prefs.partner ?? '');
          setHasSaved(true);
        }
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
      const saved = await saveMyPulsePreferences(apiUrl, modes, fallbackModes, partner);
      setModes(saved.modes);
      setFallbackModes(saved.fallback_modes);
      setPartner(saved.partner ?? '');
      setHasSaved(true);

      // If already queued for the upcoming slot, apply the updated options to the live queue entry too.
      const current = await fetchMyPulseQueue(apiUrl).catch(() => null);
      if (current?.kind === 'ok' && current.queue.queued) {
        await saveMyPulseQueue(apiUrl, saved.modes, saved.fallback_modes, saved.partner ?? '');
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

      <PulseSoundOption enabled={readySound} onChange={setReadySound} />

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
