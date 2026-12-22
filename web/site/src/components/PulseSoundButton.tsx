/** The lobby's sound button: says whether the ready-check chime is on, and turns it on or off, or lets the browser play it. */
import { useEffect, useState } from 'react';
import { setReadySoundEnabled, soundAllowed, soundButton, unlockReadySound } from '../lib/pulse-sound';

/** PulseSoundButton shows the chime's state for enabled, telling onChange when the player turns it on or off. */
export default function PulseSoundButton({ enabled, onChange }: { enabled: boolean; onChange: (enabled: boolean) => void }) {
  const [allowed, setAllowed] = useState(() => soundAllowed());
  useEffect(() => {
    if (allowed) return undefined;
    const touched = () => setAllowed(soundAllowed());
    window.addEventListener('pointerdown', touched);
    window.addEventListener('keydown', touched);
    return () => {
      window.removeEventListener('pointerdown', touched);
      window.removeEventListener('keydown', touched);
    };
  }, [allowed]);
  const shows = soundButton(enabled, allowed);
  const turn = (on: boolean) => {
    if (on) unlockReadySound();
    setReadySoundEnabled(on);
    onChange(on);
  };
  if (shows === 'blocked') {
    return (
      <span className="pulse-sound-blocked">
        <button
          type="button"
          className="btn-antique"
          onClick={() => {
            unlockReadySound();
            setAllowed(true);
          }}
        >
          🔇 Tap to allow sound
        </button>
        <span className="pulse-mode-detail">Your browser blocks the ready-check chime until you touch this page.</span>
      </span>
    );
  }
  return (
    <button type="button" className="btn-quiet" aria-pressed={shows === 'on'} onClick={() => turn(shows === 'off')}>
      {shows === 'on' ? '🔔 Sound on' : '🔕 Sound off'}
    </button>
  );
}
