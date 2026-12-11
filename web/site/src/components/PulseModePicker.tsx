/** Reusable tiered TTA Pulse mode selector (Off / Preferred / Fallback) with hover tooltips and fixed 2v2 partner search. */
import { useId, useState } from 'react';
import Inset from '@ttac/shared/Inset';
import Segmented, { type Option } from '@ttac/shared/Segmented';
import {
  PULSE_MODES,
  modeTierOf,
  setModeTier,
  type PulseModeTier,
  type PulsePreferenceMode,
} from '../lib/pulse';
import PlayerSearch from './PlayerSearch';
import usePlayerSearch from './usePlayerSearch';
import './PulsePage.css';

const TIER_OPTIONS: Option<PulseModeTier>[] = [
  {
    value: 'off',
    label: 'Off',
    tooltip: 'Do not match me into this mode.',
  },
  {
    value: 'preferred',
    label: 'Preferred',
    tooltip:
      'Top-choice mode. Multiple Preferred modes are treated equally — the matchmaker chooses randomly among them based on pool fit and ratings.',
  },
  {
    value: 'fallback',
    label: 'Fallback',
    tooltip: 'Backup mode used only when none of your Preferred modes can form a good match.',
  },
];

interface Props {
  apiUrl: string;
  modes: readonly PulsePreferenceMode[];
  fallbackModes: readonly PulsePreferenceMode[];
  partner: string;
  disabled?: boolean;
  partnerHint?: string | null;
  onChange: (next: { preferred: PulsePreferenceMode[]; fallback: PulsePreferenceMode[] }) => void;
  onPartnerChange: (next: string) => void;
}

export default function PulseModePicker({
  apiUrl,
  modes,
  fallbackModes,
  partner,
  disabled = false,
  partnerHint,
  onChange,
  onPartnerChange,
}: Props) {
  const baseId = useId();
  const [partnerFocus, setPartnerFocus] = useState(false);
  const knownPlayers = usePlayerSearch(apiUrl, partnerFocus || partner.length > 0);
  const hasFixed = modes.includes('2v2_fixed') || fallbackModes.includes('2v2_fixed');

  return (
    <>
      <div className="pulse-mode-list">
        {PULSE_MODES.map((m) => {
          const tier = modeTierOf(modes, fallbackModes, m.id);
          return (
            <Inset key={m.id}>
              <div className="pulse-mode-row">
                <div className="pulse-mode-text" data-tooltip={m.tooltip}>
                  <strong>{m.label}</strong>
                  <span className="pulse-mode-detail">{m.detail}</span>
                </div>
                <Segmented
                  label={`${m.label} preference`}
                  look="choice"
                  options={TIER_OPTIONS}
                  value={tier}
                  onChange={(nextTier) => {
                    if (disabled) return;
                    onChange(setModeTier(modes, fallbackModes, m.id, nextTier));
                  }}
                />
              </div>
            </Inset>
          );
        })}
      </div>

      {hasFixed && (
        <div className="pulse-partner-field">
          <label
            htmlFor={`${baseId}-partner`}
            data-tooltip="Both players must select each other. When both are in the slot and at least one puts 2v2 (Fixed) at the same or higher tier than 1v1, the matchmaker prefers teaming you up in 2v2."
          >
            Fixed 2v2 partner (must also select you)
          </label>
          <PlayerSearch
            id={`${baseId}-partner`}
            players={knownPlayers}
            value={partner}
            onChange={onPartnerChange}
            onFocus={() => setPartnerFocus(true)}
          />
          {partnerHint && <span className="pulse-mode-detail">{partnerHint}</span>}
        </div>
      )}
    </>
  );
}
