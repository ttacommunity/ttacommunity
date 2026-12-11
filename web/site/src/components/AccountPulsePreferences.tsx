/** Account page section for saving default TTA Pulse game mode preferences (Preferred / Fallback) and fixed 2v2 partner. */
import { useEffect, useState } from 'react';
import {
  canJoinPulse,
  clearMyPulsePreferences,
  fetchMyPulsePreferences,
  saveMyPulsePreferences,
  type PulsePreferenceMode,
} from '../lib/pulse';
import { isReadySoundEnabled, setReadySoundEnabled } from '../lib/pulse-sound';
import PulseModePicker from './PulseModePicker';
import PulseSoundOption from './PulseSoundOption';

interface Props {
  apiUrl: string;
}

export default function AccountPulsePreferences({ apiUrl }: Props) {
  const [loaded, setLoaded] = useState(false);
  const [hasSaved, setHasSaved] = useState(false);
  const [modes, setModes] = useState<PulsePreferenceMode[]>(['1v1']);
  const [fallbackModes, setFallbackModes] = useState<PulsePreferenceMode[]>([]);
  const [partner, setPartner] = useState('');
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);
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

  const handleSave = async () => {
    if (!canJoinPulse(modes, fallbackModes, partner)) return;
    setBusy(true);
    setNotice(null);
    try {
      const saved = await saveMyPulsePreferences(apiUrl, modes, fallbackModes, partner);
      setModes(saved.modes);
      setFallbackModes(saved.fallback_modes);
      setPartner(saved.partner ?? '');
      setHasSaved(true);
      setNotice('Default TTA Pulse preferences saved. They will pre-fill when you join on /pulse.');
    } catch (err) {
      setNotice(err instanceof Error ? err.message : 'Could not save Pulse preferences.');
    } finally {
      setBusy(false);
    }
  };

  const handleClear = async () => {
    setBusy(true);
    setNotice(null);
    try {
      await clearMyPulsePreferences(apiUrl);
      setModes(['1v1']);
      setFallbackModes([]);
      setPartner('');
      setHasSaved(false);
      setNotice('Saved TTA Pulse preferences cleared.');
    } catch (err) {
      setNotice(err instanceof Error ? err.message : 'Could not clear Pulse preferences.');
    } finally {
      setBusy(false);
    }
  };

  if (!loaded) return null;

  return (
    <section aria-labelledby="account-pulse-heading">
      <h2 id="account-pulse-heading">TTA Pulse game preferences</h2>
      <p className="account-muted">
        Mark modes as <strong>Preferred</strong> (treated equally) or <strong>Fallback</strong> (backup if Preferred
        cannot match). Hover any mode or option for details. These pre-fill automatically on{' '}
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

      <PulseSoundOption
        enabled={readySound}
        onChange={(next) => {
          setReadySound(next);
          setReadySoundEnabled(next);
        }}
      />

      <div className="pulse-actions">
        <button
          type="button"
          className="btn-antique"
          disabled={busy || !canJoinPulse(modes, fallbackModes, partner)}
          onClick={() => void handleSave()}
        >
          {hasSaved ? 'Save Pulse preferences' : 'Save as defaults'}
        </button>
        {hasSaved && (
          <button
            type="button"
            className="btn-quiet"
            disabled={busy}
            onClick={() => void handleClear()}
          >
            Clear defaults
          </button>
        )}
      </div>

      {notice && (
        <p role="status" className="pulse-mode-detail">
          {notice}
        </p>
      )}
    </section>
  );
}
