/** Reusable preference-ordered TTA Pulse mode selector with fixed 2v2 partner search, shared by /pulse and /account. */
import { useId, useState } from 'react';
import Inset from '@ttac/shared/Inset';
import MoveButtons from '@ttac/shared/MoveButtons';
import {
  PULSE_MODES,
  modeLabel,
  moveMode,
  toggleMode,
  type PulsePreferenceMode,
} from '../lib/pulse';
import PlayerSearch from './PlayerSearch';
import usePlayerSearch from './usePlayerSearch';
import './PulsePage.css';

interface Props {
  apiUrl: string;
  modes: readonly PulsePreferenceMode[];
  partner: string;
  disabled?: boolean;
  partnerHint?: string | null;
  onModesChange: (next: PulsePreferenceMode[]) => void;
  onPartnerChange: (next: string) => void;
}

export default function PulseModePicker({
  apiUrl,
  modes,
  partner,
  disabled = false,
  partnerHint,
  onModesChange,
  onPartnerChange,
}: Props) {
  const baseId = useId();
  const [partnerFocus, setPartnerFocus] = useState(false);
  const knownPlayers = usePlayerSearch(apiUrl, partnerFocus || partner.length > 0);

  return (
    <>
      <div className="pulse-mode-list">
        {PULSE_MODES.map((m) => {
          const checked = modes.includes(m.id);
          const inputId = `${baseId}-mode-${m.id}`;
          return (
            <Inset key={m.id}>
              <div className="pulse-mode-row">
                <div className="pulse-mode-label">
                  <input
                    id={inputId}
                    type="checkbox"
                    checked={checked}
                    disabled={disabled}
                    onChange={() => onModesChange(toggleMode(modes, m.id))}
                  />
                  <span className="pulse-mode-text">
                    <label htmlFor={inputId}>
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
                      onMove={(step) => onModesChange(moveMode(modes, idx, step))}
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
          <label htmlFor={`${baseId}-partner`}>Fixed 2v2 partner (must also select you)</label>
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
