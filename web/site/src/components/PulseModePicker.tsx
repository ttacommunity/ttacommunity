/** Reusable tiered TTA Pulse mode selector (Off / Preferred / Fallback) with hover tooltips and fixed 2v2 partner search. */
import { tr } from '@ttac/shared/i18n';
import { ColumnNote } from '@ttac/shared/Tip';
import { useId, useState } from 'react';
import Inset from '@ttac/shared/Inset';
import MoveButtons from '@ttac/shared/MoveButtons';
import PlayerLink from './PlayerLink';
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
    label: tr('Off'),
    tooltip: tr('Do not match me into this mode.'),
  },
  {
    value: 'preferred',
    label: tr('Preferred'),
    tooltip:
      tr('Top-choice mode. Multiple Preferred modes are treated equally — the matchmaker chooses randomly among them based on pool fit and ratings.'),
  },
  {
    value: 'fallback',
    label: tr('Fallback'),
    tooltip: tr('Backup mode used only when none of your Preferred modes can form a good match.'),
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
                <div className="pulse-mode-text">
                  <strong>
                    {m.label}
                    <ColumnNote note={m.tooltip} label={tr('About {mode}', { mode: m.label })} />
                  </strong>
                  <span className="pulse-mode-detail">{m.detail}</span>
                </div>
                <Segmented
                  label={tr('{mode} preference', { mode: m.label })}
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
          <label htmlFor={`${baseId}-partner`}>{tr('Preferred 2v2 partners (up to {count}, in priority order — must be mutual)', { count: MAX_PREFERRED_PARTNERS })}</label>
          {partners.length > 0 && (
            <ol className="pulse-partner-list">
              {partners.map((p, idx) => (
                <li key={p}>
                  <Inset form="row">
                    <span>
                      <span className="pulse-partner-rank">#{idx + 1}</span> <PlayerLink name={p} ranking="pulse" />
                    </span>
                    {!disabled && <MoveButtons index={idx} count={partners.length} what={p} onMove={(step) => movePartner(idx, step)} />}
                    <button
                      type="button"
                      className="btn-icon btn-compact"
                      disabled={disabled}
                      aria-label={tr('Remove {name}', { name: p })}
                      onClick={() => removePartner(idx)}
                    >
                      ×
                    </button>
                  </Inset>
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
                {tr('Add partner')}
              </button>
            </div>
          )}
          {partnerHint && <span className="pulse-mode-detail">{partnerHint}</span>}
        </div>
      )}
    </>
  );
}
