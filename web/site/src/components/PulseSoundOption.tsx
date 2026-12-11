/** Shared toggle and preview button for the TTA Pulse ready-check sound notification. */
import { playReadyCheckSound, unlockReadySound } from '../lib/pulse-sound';

interface Props {
  enabled: boolean;
  onChange: (enabled: boolean) => void;
}

export default function PulseSoundOption({ enabled, onChange }: Props) {
  return (
    <div className="pulse-sound-option">
      <label
        className="pulse-sound-toggle"
        title="Play a short chime when the ready-check window opens while you are queued. Saved in this browser."
      >
        <input
          type="checkbox"
          checked={enabled}
          onChange={(e) => {
            const next = e.target.checked;
            if (next) unlockReadySound();
            onChange(next);
          }}
        />
        <span>Ready-check sound notification</span>
      </label>
      {enabled && (
        <button
          type="button"
          className="btn-quiet"
          title="Play a preview of the ready-check chime and ensure audio is enabled in this browser tab."
          onClick={() => {
            unlockReadySound();
            playReadyCheckSound();
          }}
        >
          Test sound
        </button>
      )}
    </div>
  );
}
