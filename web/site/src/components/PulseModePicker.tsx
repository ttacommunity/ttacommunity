/** Reusable tiered TTA Pulse mode selector (Off / Preferred / Fallback) with hover tooltips and fixed 2v2 partner search. */
import { useId, useState } from 'react';
import Inset from '@ttac/shared/Inset';
import Segmented, { type Option } from '@ttac/shared/Segmented';
import {
  MAX_PREFERRED_PARTNERS,
  PULSE_MODES,
  modeTierOf,
  normalizePartners,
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
  partners: readonly string[];
  disabled?: boolean;
  partnerHint?: string | null;
  onChange: (next: { preferred: PulsePreferenceMode[]; fallback: PulsePreferenceMode[] }) => void;
  onPartnersChange: (next: string[]) => void;
}

export default function PulseModePicker({
  apiUrl,
  modes,
  fallbackModes,
  partners,
  disabled = false,
  partnerHint,
  onChange,
  onPartnersChange,
}: Props) {
  const baseId = useId();
  const [partnerFocus, setPartnerFocus] = useState(false);
  const [draftPartner, setDraftPartner] = useState('');
  const knownPlayers = usePlayerSearch(apiUrl, partnerFocus || draftPartner.length > 0);
  const hasFixed = modes.includes('2v2_fixed') || fallbackModes.includes('2v2_fixed');

  const addPartner = (raw: string) => {
    const cleaned = raw.trim();
    if (!cleaned || partners.length >= MAX_PREFERRED_PARTNERS) return;
    const next = normalizePartners([...partners, cleaned]);
    onPartnersChange(next);
    setDraftPartner('');
  };

  const movePartner = (index: number, delta: -1 | 1) => {
    const target = index + delta;
    if (target < 0 || target >= partners.length) return;
    const next = [...partners];
    const cur = next[index];
    const other = next[target];
    if (cur === undefined || other === undefined) return;
    next[index] = other;
    next[target] = cur;
    onPartnersChange(next);
  };

  const removePartner = (index: number) => {
    onPartnersChange(partners.filter((_, i) => i !== index));
  };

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
            data-tooltip="Add up to 6 preferred 2v2 friends in priority order. Strictly mutual: you can only pair with someone who also lists you (never pulled from random 2v2). Highest mutual rank matches first."
          >
            Preferred 2v2 partners (up to {MAX_PREFERRED_PARTNERS}, in priority order — must be mutual)
          </label>
          {partners.length > 0 && (
            <ol className="pulse-partner-list">
              {partners.map((p, idx) => (
                <li key={p} className="pulse-partner-item">
                  <span className="pulse-partner-rank">#{idx + 1}</span>
                  <span className="pulse-partner-name">{p}</span>
                  <div className="pulse-partner-actions">
                    <button
                      type="button"
                      className="btn-quiet btn-compact"
                      disabled={disabled || idx === 0}
                      aria-label={`Move ${p} up`}
                      onClick={() => movePartner(idx, -1)}
                    >
                      ↑
                    </button>
                    <button
                      type="button"
                      className="btn-quiet btn-compact"
                      disabled={disabled || idx === partners.length - 1}
                      aria-label={`Move ${p} down`}
                      onClick={() => movePartner(idx, 1)}
                    >
                      ↓
                    </button>
                    <button
                      type="button"
                      className="btn-quiet btn-compact"
                      disabled={disabled}
                      aria-label={`Remove ${p}`}
                      onClick={() => removePartner(idx)}
                    >
                      ×
                    </button>
                  </div>
                </li>
              ))}
            </ol>
          )}
          {partners.length < MAX_PREFERRED_PARTNERS && (
            <div className="pulse-partner-add">
              <PlayerSearch
                id={`${baseId}-partner`}
                players={knownPlayers}
                value={draftPartner}
                onChange={setDraftPartner}
                onFocus={() => setPartnerFocus(true)}
              />
              <button
                type="button"
                className="btn-quiet btn-compact"
                disabled={disabled || draftPartner.trim() === ''}
                onClick={() => addPartner(draftPartner)}
              >
                Add partner
              </button>
            </div>
          )}
          {partnerHint && <span className="pulse-mode-detail">{partnerHint}</span>}
        </div>
      )}
    </>
  );
}
