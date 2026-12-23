/** Shared toggle and preview button for the TTA Pulse ready-check sound notification. */
import { tr } from '@ttac/shared/i18n';
import CheckOption from './CheckOption';
import { playReadyCheckSound, unlockReadySound } from '../lib/pulse-sound';

interface Props {
  enabled: boolean;
  onChange: (enabled: boolean) => void;
}

export default function PulseSoundOption({ enabled, onChange }: Props) {
  return (
    <div className="pulse-sound-option">
      <CheckOption
        label={tr('Ready-check sound notification')}
        help={tr("Repeat a short chime while the ready-check window is open until you click I'm Ready or leave the queue. Saved in this browser.")}
        checked={enabled}
        onChange={(next) => {
          if (next) unlockReadySound();
          onChange(next);
        }}
      />
      {enabled && (
        <button
          type="button"
          className="btn-quiet"
          onClick={() => {
            unlockReadySound();
            playReadyCheckSound();
          }}
        >
          {tr('Test sound')}
        </button>
      )}
    </div>
  );
}
